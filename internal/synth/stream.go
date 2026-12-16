package synth

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"sync"
)

// BlockFrames is a good size for the blocks of a Stream: 1024 frames, 23
// ms at 44100 Hz. Any size gives the same bytes.
const BlockFrames = 1024

// Stream renders a song a block at a time, so that it can be heard while
// it is computed. The blocks join into exactly the bytes of Render.
type Stream struct {
	rate    int
	frames  int // the length of the song
	pos     int // the next frame
	voices  []*voiceStream
	room    Reverb
	rooms   []*roomChannel // left and right; none if no voice sends to the reverb
	live    map[string]*voiceStream
	master  []Ramp // the volume of the whole mix: 1 outside the ramps
	held    []held // the live notes held down, waiting for Release
	stopped bool   // StopAt cut the song: its length is what still sounds

	left, right, sends []float64
}

// held is a live note held down: the stream lasts while it is, a block
// at a time, but no longer than until.
type held struct {
	vs    *voiceStream
	note  int
	until float64 // seconds: its start and HoldLimit
}

// voiceStream is one voice of a Stream: its notes, then its chain.
type voiceStream struct {
	name  string
	v     Voice
	gain  float64 // 1, or less while it fades for a mute
	muted bool
	notes interface {
		fill(bus []float64, start int)
		add(e Event) // a note that starts at or after all the others
		// stopAt leaves out the notes that start at or after frame, and
		// gives when the notes kept end, release included (seconds).
		stopAt(frame int) float64
		// release ends the last note of that pitch still sounding at at
		// seconds: its release starts there.
		release(note int, at float64)
	}
	stages []stage
	bus    []float64
}

// NewStream prepares the song. It starts at frame from: the notes that
// begin before it are left out, and the rest plays at its own time, as in
// the whole song. From 0 it is the whole song.
func NewStream(events []Event, voices map[string]Voice, room Reverb, rate, from int) (*Stream, error) {
	length := 0.0
	reverb := false
	byVoice := map[string][]Event{}
	for _, e := range events {
		v, ok := voices[e.Voice]
		if !ok {
			return nil, fmt.Errorf("unknown voice %q", e.Voice)
		}
		length = max(length, e.Start+e.Dur+v.Release+v.tail())
		reverb = reverb || v.sends()
		if v.Channel == 0 && int(math.Round(e.Start*float64(rate))) >= from { // a MIDI voice sounds outside
			byVoice[e.Voice] = append(byVoice[e.Voice], e)
		}
	}
	if reverb {
		length += room.tail()
	}

	s := &Stream{rate: rate, frames: int(math.Ceil(length * float64(rate))), pos: from, room: room}
	if reverb {
		s.openRoom()
	}
	// Map order is random: sum the voices in a fixed order so the output
	// is the same bytes every time.
	names := make([]string, 0, len(byVoice))
	for name := range byVoice {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		s.voices = append(s.voices, newVoiceStream(name, voices[name], byVoice[name], rate, s.frames))
	}
	return s, nil
}

func newVoiceStream(name string, v Voice, events []Event, rate, frames int) *voiceStream {
	r := float64(rate)
	vs := &voiceStream{name: name, v: v, gain: 1, notes: newPolyPlayer(events, v, r, frames)}
	if v.Glide > 0 {
		vs.notes = newMonoPlayer(events, v, r, frames)
	}
	if v.HighCut > 0 {
		vs.stages = append(vs.stages, &highpassFilter{v: v, rate: r})
	}
	if v.Cutoff > 0 && v.FilterOctaves == 0 { // otherwise every note has its own
		vs.stages = append(vs.stages, &lowpassFilter{v: v, rate: r})
	}
	if v.Vowel > 0 {
		vs.stages = append(vs.stages, &formantFilter{v: v, rate: r})
	}
	for _, e := range v.Effects {
		vs.stages = append(vs.stages, e.newStage(rate))
	}
	return vs
}

func (s *Stream) openRoom() {
	s.rooms = []*roomChannel{s.room.channel(s.rate, 0), s.room.channel(s.rate, stereoSpread)}
}

// AddLive adds a voice for notes played live, with Play. It is mixed
// after the voices of the song, with its own notes: the song may play the
// same voice in its tracks. A name already added keeps its voice, and
// the notes it is playing.
func (s *Stream) AddLive(name string, v Voice) {
	if s.live == nil {
		s.live = map[string]*voiceStream{}
	}
	if _, ok := s.live[name]; ok || v.Channel != 0 { // a MIDI voice sounds outside
		return
	}
	vs := newVoiceStream(name, v, nil, s.rate, math.MaxInt)
	s.live[name] = vs
	s.voices = append(s.voices, vs)
	if v.sends() && s.rooms == nil {
		s.openRoom()
	}
}

// Play starts a note of a live voice at the next frame. The song gets
// longer if the note, with its release and its tails, goes past the end.
func (s *Stream) Play(name string, note int, velocity, dur float64) {
	s.PlayAt(name, note, velocity, float64(s.pos)/float64(s.rate), dur)
}

// PlayAt starts a note of a live voice at start seconds, not before the
// next frame: a metronome places its clicks to the frame. The notes of a
// voice must come in the order of their start.
func (s *Stream) PlayAt(name string, note int, velocity, start, dur float64) {
	vs, ok := s.live[name]
	if !ok {
		return
	}
	r := float64(s.rate)
	start = max(start, float64(s.pos)/r)
	vs.notes.add(Event{Note: note, Start: start, Dur: dur, Velocity: velocity, Voice: name})
	s.reach(vs, start+dur)
}

// reach makes the song last until a note of vs that ends at end seconds
// has rung out, with its release and its tails.
func (s *Stream) reach(vs *voiceStream, end float64) {
	end += vs.v.Release + vs.v.tail()
	if s.rooms != nil {
		end += s.room.tail()
	}
	s.frames = max(s.frames, int(math.Ceil(end*float64(s.rate))))
}

// HoldLimit is how long a held note lasts at most, if Release never comes:
// a key whose release was lost does not ring for ever.
const HoldLimit = 60.0

// Hold starts a note of a live voice at the next frame and holds it until
// Release, as a key of a MIDI keyboard does. While it is held the song
// lasts a block at a time: it ends as if the note had been written as
// long as it was held.
func (s *Stream) Hold(name string, note int, velocity float64) {
	vs, ok := s.live[name]
	if !ok {
		return
	}
	start := float64(s.pos) / float64(s.rate)
	vs.notes.add(Event{Note: note, Start: start, Dur: HoldLimit, Velocity: velocity, Voice: name})
	s.held = append(s.held, held{vs: vs, note: note, until: start + HoldLimit})
	s.reach(vs, start)
}

// Release lets go of a note started with Hold: its release starts at the
// next frame, as if it had been written that long. A note not held is
// left alone.
func (s *Stream) Release(name string, note int) {
	i := slices.IndexFunc(s.held, func(h held) bool { return h.vs.name == name && h.note == note })
	if i < 0 {
		return
	}
	s.held = slices.Delete(s.held, i, i+1)
	s.live[name].notes.release(note, float64(s.pos)/float64(s.rate))
	if s.stopped { // its length counted the note held to the limit
		s.StopAt(math.MaxInt)
	}
}

// StopAt leaves out the notes that would start at or after frame: the
// ones begun ring to their end, with the tails of the effects and of the
// room, and then the stream ends. The loop of a section uses it, so that
// the round before does not play the next section under the new round.
func (s *Stream) StopAt(frame int) {
	s.stopped = true
	frame = max(frame, s.pos) // what has begun goes on
	length := 0.0
	for _, vs := range s.voices {
		if end := vs.notes.stopAt(frame); end > 0 {
			length = max(length, end+vs.v.tail())
		}
	}
	if s.rooms != nil {
		length += s.room.tail()
	}
	s.frames = max(s.pos, min(s.frames, int(math.Ceil(length*float64(s.rate)))))
}

// SetMaster sets the ramps of the volume of the whole mix, applied after
// the reverb. Outside the ramps the volume is 1.
func (s *Stream) SetMaster(ramps []Ramp) { s.master = ramps }

// Frames is the length of the song.
func (s *Stream) Frames() int { return s.frames }

// Pos is the next frame the stream will give.
func (s *Stream) Pos() int { return s.pos }

// Next fills out with the next frames, interleaved left and right, as
// many as fit and as are left. It returns how many frames it wrote: 0 at
// the end of the song.
func (s *Stream) Next(out []int16) int {
	r := float64(s.rate)
	s.held = slices.DeleteFunc(s.held, func(h held) bool { return h.until <= float64(s.pos)/r })
	for _, h := range s.held {
		s.reach(h.vs, min(h.until, float64(s.pos+len(out)/2)/r))
	}
	n := min(len(out)/2, s.frames-s.pos)
	if n <= 0 {
		return 0
	}
	s.left = resize(s.left, n)
	s.right = resize(s.right, n)
	var sends []float64
	if s.rooms != nil {
		s.sends = resize(s.sends, n)
		sends = s.sends
	}
	// Each voice computes its own bus, with its own state: they run side
	// by side, one per core. The mix then adds them in their fixed order,
	// as before, so the sums and the bytes are the same.
	var wg sync.WaitGroup
	for _, vs := range s.voices {
		wg.Go(func() {
			vs.bus = resize(vs.bus, n)
			vs.notes.fill(vs.bus, s.pos)
			for _, st := range vs.stages {
				st.process(vs.bus, s.pos)
			}
			vs.fade(s.rate)
		})
	}
	wg.Wait()
	for _, vs := range s.voices {
		place(vs.bus, vs.v, s.rate, s.pos, s.left, s.right, sends)
	}
	if s.rooms != nil {
		// The two channels of the room share nothing but the sends, which
		// they only read.
		wg.Go(func() { s.rooms[0].add(sends, s.left) })
		s.rooms[1].add(sends, s.right)
		wg.Wait()
	}
	if s.master != nil {
		r := float64(s.rate)
		for i := range n {
			g := ramped(1, s.master, float64(s.pos+i)/r, false)
			s.left[i] *= g
			s.right[i] *= g
		}
	}
	for i := range n {
		out[2*i] = toInt16(s.left[i])
		out[2*i+1] = toInt16(s.right[i])
	}
	s.pos += n
	return n
}

// Mute silences a voice of the song, or gives it back, from the next
// block: its sound, its echoes and what it sends to the reverb, as the
// mute of a mixer. It fades in muteFade, so that it does not click; the
// notes go on underneath, and come back where they are. Before the first
// block there is no fade: the voice starts muted. A voice that the stream
// does not play is left as it is.
func (s *Stream) Mute(name string, muted bool) {
	for _, vs := range s.voices {
		if vs.name == name {
			vs.muted = muted
			if vs.bus == nil { // not heard yet: no fade, it starts so
				vs.gain = 1
				if muted {
					vs.gain = 0
				}
			}
		}
	}
}

// muteFade is how long a mute takes to fade, in seconds: 5 ms.
const muteFade = 0.005

// fade applies the mute to the bus. A voice never muted is left alone:
// its bytes stay the same.
func (vs *voiceStream) fade(rate int) {
	target := 1.0
	if vs.muted {
		target = 0
	}
	if vs.gain == target {
		if target == 0 {
			clear(vs.bus)
		}
		return
	}
	step := 1 / (muteFade * float64(rate))
	for i := range vs.bus {
		if vs.gain < target {
			vs.gain = min(target, vs.gain+step)
		} else if vs.gain > target {
			vs.gain = max(target, vs.gain-step)
		}
		vs.bus[i] *= vs.gain
	}
}

// resize gives a buffer of n zeros, reusing buf when it is big enough.
func resize(buf []float64, n int) []float64 {
	if cap(buf) < n {
		return make([]float64, n)
	}
	buf = buf[:n]
	clear(buf)
	return buf
}
