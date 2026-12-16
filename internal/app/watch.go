package app

import (
	"fmt"
	"hash/fnv"
	"io"
	"maps"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/giterlizzi/musikant/internal/score"
	"github.com/giterlizzi/musikant/internal/sink"
	"github.com/giterlizzi/musikant/internal/synth"
	"github.com/giterlizzi/musikant/stdlib"
)

// checkFrames is how often watch looks at the files: about a fifth of a
// second of sound. The player sets the pace: it takes the sound as fast
// as it plays it, and writing waits for it.
const checkFrames = 8192

// fadeFrames is how long the old song fades out when the new one takes
// its place: 10 ms, so that the cut does not click.
const fadeFrames = 441

// watcher plays a song in a loop and reloads it when one of its files
// changes. A version with errors is reported and the last good one keeps
// playing; with no good version yet it plays silence.
//
// A round of the loop lasts as the song is written, to the frame, so the
// rhythm holds from one round to the next. What sounds past the end, the
// releases and the tails of the effects, goes on over the next round. With
// the loop of a section, a round is that section.
type watcher struct {
	path    string
	libDirs []string
	out     sink.Sink
	log     io.Writer

	files  []string
	loaded map[string]stamp // the files as they were at the last load
	last   map[string]stamp // the files at the last look

	asWritten *score.Score // the last good version, as written
	song      *score.Score // the same at the speed chosen: the one that plays
	speed     float64      // one of speeds
	stream    *synth.Stream
	pos       int           // the frame of the song the next block starts at
	from      int           // the frame where a round starts: 0, or the section in a loop
	end       int           // the frame where a round ends; 0: no rounds
	loop      bool          // a round is the section playing, not the song
	tail      *synth.Stream // the round before, still sounding
	quitAt    int           // once: the frame to quit at, the lead past the tails; 0: not yet

	paused   bool          // the song stands still at pos; the keys still play
	keysOnly *synth.Stream // the keys during a pause
	fadeIn   int           // frames left of the fade in after a pause
	click    bool          // the metronome is on
	help     bool          // the screen shows the keys

	watchOptions
	playable map[string]synth.Voice // the voices of the last good version, for the keys
	programs []string               // their names by program, from 1: as musikant voices lists them
	channels [16]string             // the voice of each MIDI channel; the PC keys play the first
	told     [16]bool               // the channels without a voice that were told so
	used     [16]bool               // the MIDI channels played, for the screen
	octave   int                    // of the c of the lower row of keys

	written  int               // frames written since the start
	pressed  map[int]int       // the notes of the keys, and the frame they end at; MIDI keys held: no end
	held     map[[2]int]string // the MIDI keys held, by channel and note: the voice they play
	take     *take             // the recording going on; nil: none
	midiOut  *midiVoices       // the MIDI voices of the song playing
	toldMIDI bool              // the MIDI voices without --midi-out were told so
	played   []int             // the last notes of the keys, oldest first
	failed   string            // the error of the last version saved; "" if it was good
	source   []string          // the text of the song as last saved, for the screen
	meter    meter             // the level and the load, for the screen

	// The mixer: by the name of the voice, so that it holds across the
	// sections, the rounds and the reloads.
	chosen string          // the track Enter and Backspace act on; "": none yet
	muted  map[string]bool // voices silenced with Enter
	soloed map[string]bool // voices alone, with Backspace: the others are silent
}

// watchOptions are what watch does beyond playing the song.
type watchOptions struct {
	block    int               // frames per block; 0: synth.BlockFrames
	pace     func(written int) // called after every block; nil: as fast as the player takes it
	keys     <-chan action     // the keyboard; nil: none
	midi     <-chan midiNote   // a MIDI keyboard; nil: none
	midiSink *midiSender       // where the MIDI voices play; nil: nowhere
	once     bool              // play the song once and quit, unless a section is in a loop
	voices   []string          // the voices of the keys, one per MIDI channel; none: they only quit
	all      bool              // the keys play every voice: channel N the Nth, as musikant voices numbers them
	gate     float64           // seconds a key's note lasts
	screen   *screen           // nil: messages only
	lead     int               // frames the writing is ahead of what is heard
}

// stamp tells whether a file changed: an editor may save it in a few
// steps, or replace it, so its absence counts too. A small file is known
// by its content: changing c3 into d3 keeps the size, and many file
// systems keep the time of a change only to the second, or two. A large
// one, a WAV, by its size and time: reading it five times a second would
// cost too much.
type stamp struct {
	exists bool
	size   int64
	mod    int64  // large files only
	sum    uint64 // small files only: a hash of the content
}

// smallFile is the size up to which a file is known by its content.
const smallFile = 1 << 20

func watch(path string, libDirs []string, out sink.Sink, log io.Writer, opts watchOptions) error {
	w := &watcher{path: path, libDirs: libDirs, out: out, log: log, files: []string{path}, watchOptions: opts,
		octave: 3, speed: 1, pressed: map[int]int{}, held: map[[2]int]string{}, meter: newMeter(), muted: map[string]bool{}, soloed: map[string]bool{}}
	if w.block == 0 {
		w.block = synth.BlockFrames
	}
	for i := range w.channels { // a voice alone plays on every channel
		if len(w.voices) == 1 {
			w.channels[i] = w.voices[0]
		} else if i < len(w.voices) {
			w.channels[i] = w.voices[i]
		}
	}
	if err := w.reload(); err != nil {
		return err
	}
	if w.hasKeys() && w.screen == nil { // the screen draws the keys
		fmt.Fprintf(w.log, "musikant: "+keysHelp+"\n", w.octave, w.octave+1)
	}
	block := make([]int16, 2*w.block)
	tail := make([]int16, 2*w.block)
	for {
		if quit, err := w.readKeys(); quit || err != nil {
			return err
		}
		if w.end > 0 && w.pos >= w.end && w.once && !w.loop {
			// The end, once: the tails ring out, and what was written
			// is heard before quitting.
			if w.stream != nil {
				w.stream.StopAt(w.end)
				w.tail, w.stream = w.stream, nil
			}
			if w.tail == nil && w.quitAt == 0 {
				w.quitAt = w.pos + w.lead
			}
			if w.quitAt > 0 && w.pos >= w.quitAt {
				w.endTake()
				return nil
			}
		} else if w.end > 0 && w.pos >= w.end {
			// A new round, over the tail of this one: only the notes begun
			// ring on, not the section after a loop.
			w.stream.StopAt(w.end)
			w.tail = w.stream
			w.stream, _ = w.streamOf(w.song, w.from) // it played: it has no errors
			w.pos = w.from
		}
		if w.pos < w.end {
			w.quitAt = 0 // a jump back from the end
		}
		n := w.block
		if w.end > 0 && !w.paused && w.pos < w.end {
			n = min(n, w.end-w.pos) // a round ends at its frame
		}
		clear(block[:2*n]) // silence where the stream has nothing more
		began := time.Now()
		switch {
		case w.paused && w.keysOnly != nil:
			w.keysOnly.Next(block[:2*n])
		case !w.paused && w.stream != nil:
			if w.click {
				w.clicks(n)
			}
			w.stream.Next(block[:2*n])
			w.fadeInto(block[:2*n])
		}
		if w.tail != nil {
			k := w.tail.Next(tail[:2*n])
			for i := range 2 * k {
				block[i] = mix(block[i], tail[i])
			}
			if k == 0 {
				w.tail = nil
			}
		}
		w.meter.measure(block[:2*n], w.written, time.Since(began))
		w.sendMIDI(n)
		if err := w.out.Write(block[:2*n]); err != nil {
			return err
		}
		if !w.paused {
			w.pos += n
		}
		w.written += n
		if w.written/checkFrames != (w.written-n)/checkFrames {
			if err := w.check(); err != nil {
				return err
			}
		}
		if w.screen != nil {
			w.screen.show(w.view())
		}
		if w.pace != nil {
			w.pace(w.written)
		}
	}
}

// readKeys plays the keys pressed since the last block. It reports
// whether a key asked to quit.
func (w *watcher) readKeys() (quit bool, err error) {
	for {
		select {
		case a := <-w.keys:
			switch {
			case a.quit:
				w.endTake()
				return true, nil
			case a.section != 0:
				if err := w.jump(a.section); err != nil {
					return false, err
				}
			case a.loop:
				w.toggleLoop()
			case a.speed != 0:
				if err := w.changeSpeed(a.speed); err != nil {
					return false, err
				}
			case a.restart:
				if err := w.restart(); err != nil {
					return false, err
				}
			case a.pause:
				if err := w.togglePause(); err != nil {
					return false, err
				}
			case a.click:
				w.click = !w.click
				fmt.Fprintf(w.log, "musikant: metronome %s\n", map[bool]string{true: "on", false: "off"}[w.click])
			case a.help && (!a.play || !w.hasKeys()): // h plays, with the keys
				w.help = !w.help
			case a.track != 0:
				w.choose(a.track)
			case a.mute || a.solo:
				w.mix(a.solo)
			case a.voice != 0 && w.hasKeys():
				w.nextVoice(a.voice)
			case a.record && w.hasKeys():
				w.toggleRecord()
			case a.octave != 0:
				w.octave = max(0, min(7, w.octave+a.octave))
				if w.screen == nil { // the screen shows it
					fmt.Fprintf(w.log, "musikant: octave %d\n", w.octave)
				}
			case a.play && w.canPlay(w.channels[0]):
				note := 12*(w.octave+1) + a.note
				if c, ok := w.midiVoice(w.channels[0]); ok {
					w.midiSink.send(midiMsg{w.written, noteOn(c, note, keyVelocity)},
						midiMsg{w.written + int(w.gate*sampleRate), noteOff(c, note)})
				} else {
					w.keysStream().Play(liveName(w.channels[0]), note, keyVelocity, w.gate)
				}
				if w.take != nil {
					w.take.play(w.channels[0], note, w.written, int(w.gate*sampleRate))
				}
				w.pressed[note] = w.written + int(w.gate*sampleRate)
				w.remember(note)
			}
		case m, ok := <-w.midi:
			if !ok {
				w.midi = nil
				fmt.Fprintln(w.log, "musikant: the MIDI keyboard is gone")
				continue
			}
			w.playMIDI(m)
		default:
			return false, nil
		}
	}
}

// remember keeps a note played, for the screen.
func (w *watcher) remember(note int) {
	w.played = append(w.played, note)
	if len(w.played) > maxPlayed {
		w.played = w.played[1:]
	}
}

// playMIDI plays a key of the MIDI keyboard with the voice of its
// channel: the note sounds until the key comes up. The key may come up
// after the note went to the tail of a round, or into a pause: it is let
// go everywhere, with the voice it went down with.
func (w *watcher) playMIDI(m midiNote) {
	key := [2]int{m.channel, m.note}
	if m.down {
		w.used[m.channel] = true
	}
	switch {
	case m.program > 0:
		w.chooseProgram(m.channel, m.program)
	case !m.down:
		voice, ok := w.held[key]
		if !ok {
			return
		}
		for _, s := range []*synth.Stream{w.stream, w.tail, w.keysOnly} {
			if s != nil {
				s.Release(liveName(voice), m.note)
			}
		}
		if c, ok := w.midiVoice(voice); ok {
			w.midiSink.send(midiMsg{w.written, noteOff(c, m.note)})
		}
		if w.take != nil {
			w.take.release(voice, m.note, w.written)
		}
		delete(w.held, key)
		delete(w.pressed, m.note)
	case w.canPlay(w.channels[m.channel]):
		voice := w.channels[m.channel]
		if c, ok := w.midiVoice(voice); ok {
			w.midiSink.send(midiMsg{w.written, noteOn(c, m.note, float64(m.velocity)/127)})
		} else {
			w.keysStream().Hold(liveName(voice), m.note, keyVelocity*float64(m.velocity)/127)
		}
		w.held[key] = voice
		if w.take != nil {
			w.take.hold(voice, m.note, w.written)
		}
		w.pressed[m.note] = math.MaxInt
		w.remember(m.note)
	case m.down && w.channels[m.channel] == "" && !w.told[m.channel]:
		w.told[m.channel] = true
		fmt.Fprintf(w.log, "musikant: MIDI channel %d has no voice: a program change gives it one\n", m.channel+1)
	}
}

// chooseProgram gives a MIDI channel the voice of a program: the voices
// of the song by name, as musikant voices lists them.
func (w *watcher) chooseProgram(channel, program int) {
	if program > len(w.programs) {
		fmt.Fprintf(w.log, "musikant: program %d: the song has %d voices\n", program, len(w.programs))
		return
	}
	w.setVoice(channel, w.programs[program-1])
	fmt.Fprintf(w.log, "musikant: MIDI channel %d plays %s\n", channel+1, w.channels[channel])
}

// nextVoice gives the PC keys, and MIDI channel 1, the voice of the song
// after theirs (step 1) or before it (-1), round the list of musikant
// voices.
func (w *watcher) nextVoice(step int) {
	if len(w.programs) == 0 {
		return
	}
	i := slices.Index(w.programs, w.channels[0]) // -1 if none: step 1 gives the first
	if i < 0 && step < 0 {
		i = 0
	}
	n := len(w.programs)
	w.setVoice(0, w.programs[(i+step+n)%n])
	fmt.Fprintf(w.log, "musikant: the keys play %s\n", w.channels[0])
}

// setVoice gives a MIDI channel a voice; channel 0 is the PC keys too.
func (w *watcher) setVoice(channel int, voice string) {
	w.channels[channel] = voice
	for _, s := range []*synth.Stream{w.stream, w.keysOnly} {
		if s != nil {
			w.addLive(s)
		}
	}
}

// toggleRecord starts recording what the keys play, or ends the take
// and writes it beside the song.
func (w *watcher) toggleRecord() {
	if w.take != nil {
		w.endTake()
		return
	}
	if w.song == nil {
		return
	}
	w.take = &take{written: w.written, from: w.pos, tempo: w.song.Tempo, drums: map[string]bool{}}
	for name, v := range w.playable {
		w.take.drums[name] = len(v.Partials) == 0 && synth.IsDrum(v.Wave)
	}
	fmt.Fprintf(w.log, "musikant: recording; * again ends the take and writes it in %s\n", takesFile(w.path))
}

// endTake writes the take going on, if any.
func (w *watcher) endTake() {
	t := w.take
	if t == nil {
		return
	}
	w.take = nil
	msg, err := writeTake(t, w.written, w.path, time.Now())
	switch {
	case err != nil:
		fmt.Fprintf(w.log, "musikant: the take is lost: %v\n", err)
	case msg == "":
		fmt.Fprintln(w.log, "musikant: nothing recorded")
	default:
		fmt.Fprintf(w.log, "musikant: %s\n", msg)
	}
}

// hasKeys tells whether the keys play voices, or only quit.
func (w *watcher) hasKeys() bool { return w.all || len(w.voices) > 0 }

// canPlay tells whether the keys can play a voice now: a MIDI voice
// needs somewhere to go.
func (w *watcher) canPlay(voice string) bool {
	v, ok := w.playable[voice]
	return ok && w.stream != nil && (v.Channel == 0 || w.midiSink != nil)
}

// addLive adds to a stream the voices the keys play.
func (w *watcher) addLive(s *synth.Stream) {
	for _, voice := range w.channels {
		if v, ok := w.playable[voice]; ok {
			s.AddLive(liveName(voice), v)
		}
	}
}

// jump goes to the start of the section after the one heard (step 1) or
// before it (-1), round the arrangement; a loop moves with it.
func (w *watcher) jump(step int) error {
	if w.song == nil {
		return nil
	}
	parts := w.song.Parts()
	if len(parts) == 0 {
		fmt.Fprintln(w.log, "musikant: the song has no sections")
		return nil
	}
	i := partAt(parts, float64(w.heard())/sampleRate)
	if i < 0 {
		i = len(parts) - 1 // in the tail, past the last one
	}
	i = (i + step + len(parts)) % len(parts)
	start := frame(parts[i].Start)
	next, err := w.streamOf(w.song, start)
	if err != nil {
		return nil // it cannot happen: the song played
	}
	if err := w.fadeOut(); err != nil {
		return err
	}
	w.stream, w.tail, w.pos = next, nil, start
	w.setRound(start)
	fmt.Fprintf(w.log, "musikant: section %q\n", parts[i].Name)
	return nil
}

// speeds are the speeds of --tui and --keys, slowest first: a passage too
// fast to follow by ear is heard at half or three quarters of its tempo.
var speeds = []float64{0.5, 0.75, 1}

// atSpeed is the song with its tempo times speed. The notes keep their
// pitch: only the times change, and with them the echoes and the LFOs,
// which follow the tempo. The reverb and the vocoder WAV do not.
func atSpeed(song *score.Score, speed float64) *score.Score {
	if speed == 1 {
		return song
	}
	slower := *song
	slower.Tempo *= speed
	return &slower
}

// changeSpeed goes to the next speed up (step 1) or down (-1), and plays
// again from the start of the section heard, as a reload does.
func (w *watcher) changeSpeed(step int) error {
	if w.song == nil {
		return nil
	}
	i := slices.Index(speeds, w.speed) + step
	if i < 0 || i >= len(speeds) {
		fmt.Fprintf(w.log, "musikant: already at %d%%\n", percent(w.speed))
		return nil
	}
	_, start := w.song.SectionAt(float64(w.heard()) / sampleRate)
	song := atSpeed(w.asWritten, speeds[i])
	// The same section starts later in a slower song: its time in beats
	// stays, its time in seconds grows.
	from := frame(start * w.speed / speeds[i])
	next, err := w.streamOf(song, from)
	if err != nil {
		return nil // it cannot happen: the song played
	}
	if err := w.fadeOut(); err != nil {
		return err
	}
	w.speed, w.song, w.stream, w.tail, w.pos = speeds[i], song, next, nil, from
	w.setRound(from)
	fmt.Fprintf(w.log, "musikant: speed %d%%, tempo %g\n", percent(w.speed), w.song.Tempo)
	return nil
}

// percent is a speed as the screen writes it.
func percent(speed float64) int { return int(math.Round(speed * 100)) }

// restart goes back to the start of the section heard, or of the song
// without sections.
func (w *watcher) restart() error {
	if w.song == nil {
		return nil
	}
	name, start := w.song.SectionAt(float64(w.heard()) / sampleRate)
	from := frame(start)
	next, err := w.streamOf(w.song, from)
	if err != nil {
		return nil // it cannot happen: the song played
	}
	if err := w.fadeOut(); err != nil {
		return err
	}
	w.stream, w.tail, w.pos = next, nil, from
	w.setRound(from)
	if name == "" {
		fmt.Fprintln(w.log, "musikant: from the beginning")
	} else {
		fmt.Fprintf(w.log, "musikant: section %q from its start\n", name)
	}
	return nil
}

// togglePause stops the song where it is heard, with a short fade, or
// lets it go on from there. In the pause the keys still play, to find a
// note by ear. A jump, a change of speed or a reload plays again.
func (w *watcher) togglePause() error {
	if w.song == nil {
		return nil
	}
	if w.paused {
		w.paused, w.fadeIn = false, fadeFrames
		w.tail, w.keysOnly = w.keysOnly, nil // the keys ring on
		fmt.Fprintln(w.log, "musikant: playing again")
		return nil
	}
	if err := w.fadeOut(); err != nil {
		return err
	}
	w.paused, w.tail = true, nil
	fmt.Fprintln(w.log, "musikant: paused")
	return nil
}

// keysStream is where the keys play: the song, or in a pause a stream of
// their own, since the song stands still.
func (w *watcher) keysStream() *synth.Stream {
	if !w.paused {
		return w.stream
	}
	if w.keysOnly == nil {
		w.keysOnly, _ = synth.NewStream(nil, nil, w.song.Room(), sampleRate, 0) // no notes: no error
		w.addLive(w.keysOnly)
	}
	return w.keysOnly
}

// fadeInto raises the song from silence after a pause, as fadeOut lowers
// it: the note cut in the middle does not click.
func (w *watcher) fadeInto(block []int16) {
	for i := 0; w.fadeIn > 0 && 2*i < len(block); i++ {
		gain := 1 - float64(w.fadeIn)/fadeFrames
		block[2*i] = int16(math.Round(float64(block[2*i]) * gain))
		block[2*i+1] = int16(math.Round(float64(block[2*i+1]) * gain))
		w.fadeIn--
	}
}

// The metronome: a click on every beat of the tempo that plays, higher on
// the first beat of each bar of 4/4, counted from the start of the song as
// the screen counts bars.
const (
	clickName  = "click " // a live voice, like the keys: no name of the song has a space
	clickVoice = "voice click sine adsr 0 0.03 0 0.01"
)

// metronome is the voice of the clicks.
var metronome = func() synth.Voice {
	s, err := score.Parse("metronome", strings.NewReader(clickVoice))
	if err != nil {
		panic(err) // written above: it parses
	}
	return s.SynthVoices()["click"]
}()

// clicks places the clicks of the next n frames in the song.
func (w *watcher) clicks(n int) {
	beat := 60 / w.song.Tempo * sampleRate // frames, not rounded: no drift
	for k := int(float64(w.pos) / beat); ; k++ {
		at := int(math.Round(float64(k) * beat))
		if at >= w.pos+n {
			return
		}
		if at < w.pos {
			continue
		}
		note, velocity := 89, 0.35 // f6
		if k%4 == 0 {
			note, velocity = 96, 0.5 // c7, the first beat of the bar
		}
		w.stream.PlayAt(clickName, note, velocity, float64(at)/sampleRate, 0.02)
	}
}

// toggleLoop plays the section heard in a loop, or the whole song again.
func (w *watcher) toggleLoop() {
	if w.song == nil {
		return
	}
	if w.song.Parts() == nil {
		fmt.Fprintln(w.log, "musikant: the song has no sections: it already plays in a loop")
		return
	}
	w.loop = !w.loop
	w.setRound(w.heard())
	if w.loop {
		name, _ := w.song.SectionAt(float64(w.from) / sampleRate)
		fmt.Fprintf(w.log, "musikant: section %q in a loop\n", name)
	} else {
		fmt.Fprintln(w.log, "musikant: the whole song again")
	}
}

// choose moves the choice to the next track of the section heard (step 1),
// or to the one before (-1), in the order of the screen.
func (w *watcher) choose(step int) {
	if w.song == nil {
		return
	}
	var names []string
	for _, p := range w.song.PlayingAt(float64(w.heard()) / sampleRate) {
		names = append(names, p.Voice)
	}
	if len(names) == 0 {
		fmt.Fprintln(w.log, "musikant: no tracks play here")
		return
	}
	i := slices.Index(names, w.chosen) // -1 if none: then the first, or the last
	if i < 0 && step < 0 {
		i = 0
	}
	w.chosen = names[(i+step+len(names))%len(names)]
}

// mix mutes the track chosen, or gives it back; with solo it puts it
// alone, or no more. Several tracks can be alone together, as in a mixer.
func (w *watcher) mix(solo bool) {
	if w.chosen == "" {
		fmt.Fprintln(w.log, "musikant: Tab chooses a track first")
		return
	}
	set, what := w.muted, "muted"
	if solo {
		set, what = w.soloed, "alone"
	}
	if set[w.chosen] {
		delete(set, w.chosen)
		fmt.Fprintf(w.log, "musikant: %s no more %s\n", w.chosen, what)
	} else {
		set[w.chosen] = true
		fmt.Fprintf(w.log, "musikant: %s %s\n", w.chosen, what)
	}
	for _, s := range []*synth.Stream{w.stream, w.tail} {
		w.applyMix(s)
	}
}

// silent tells whether the mixer silences a voice.
func (w *watcher) silent(voice string) bool {
	return w.muted[voice] || (len(w.soloed) > 0 && !w.soloed[voice])
}

// applyMix sets the mutes of a stream of the song as the mixer says.
func (w *watcher) applyMix(s *synth.Stream) {
	if s == nil || w.song == nil {
		return
	}
	for name := range w.song.SynthVoices() {
		s.Mute(name, w.silent(name))
	}
}

// setRound sets where a round starts and ends: the song, or with the loop
// the section that plays at frame at.
func (w *watcher) setRound(at int) {
	w.from, w.end = 0, frame(w.song.Length())
	if !w.loop {
		return
	}
	// The start of a section, rounded to a frame, can be a hair before
	// it: half a frame later is safely in it.
	parts := w.song.Parts()
	if i := partAt(parts, (float64(at)+0.5)/sampleRate); i >= 0 {
		w.from, w.end = frame(parts[i].Start), frame(parts[i].End)
	}
}

// heard is the frame of the song that is heard: what is written is lead
// frames ahead. Across the end of a round, it is still in the round before.
func (w *watcher) heard() int {
	h := w.pos - w.lead
	if h < w.from && w.end > 0 && w.written >= w.lead { // not before the first round
		h += w.end - w.from
	}
	if w.end > 0 && w.pos > w.end { // the tails at the end, once
		h = min(h, w.end)
	}
	return max(0, h)
}

// frame is the frame of a time in seconds.
func frame(seconds float64) int { return int(math.Round(seconds * sampleRate)) }

// maxPlayed is how many of the last notes of the keys the screen keeps,
// to copy them into the song.
const maxPlayed = 16

// liveName is the name in the stream of a voice the keys play; the song
// cannot have it, names have no spaces.
func liveName(voice string) string { return "keys " + voice }

// keyVelocity leaves room for the song under what the keys play.
const keyVelocity = 0.8

// streamOf prepares a song from frame from, with the voice of the keys.
func (w *watcher) streamOf(song *score.Score, from int) (*synth.Stream, error) {
	s, err := newStream(song, from)
	if err != nil {
		return nil, err
	}
	w.addLive(s)
	s.AddLive(clickName, metronome)
	for name := range song.SynthVoices() { // the mixer holds for the new stream
		s.Mute(name, w.silent(name))
	}
	return s, nil
}

// mix adds two samples, holding the sum inside the int16 range.
func mix(a, b int16) int16 {
	return int16(max(math.MinInt16, min(math.MaxInt16, int(a)+int(b))))
}

// check reloads the song when its files changed, and have stayed the same
// since the last look: the save is over.
func (w *watcher) check() error {
	if w.midiSink != nil {
		if err := w.midiSink.failed(); err != nil {
			fmt.Fprintf(w.log, "musikant: the MIDI out is gone: %v\n", err)
		}
	}
	now := stamps(w.files)
	stable := maps.Equal(now, w.last)
	w.last = now
	if !stable || maps.Equal(now, w.loaded) {
		return nil
	}
	return w.reload()
}

// reload reads the song again and goes on from the start of the section
// that was playing.
func (w *watcher) reload() error {
	s, err := load(w.path, w.libDirs)
	w.readSource() // as saved: with an error, the screen shows where it is
	if err != nil {
		w.failed = err.Error()
		fmt.Fprintf(w.log, "musikant: %v\n", err)
		if w.song != nil {
			fmt.Fprintln(w.log, "musikant: still playing the last good version")
		}
		w.loaded = stamps(w.files) // not again until the next change
		w.last = w.loaded
		return nil
	}

	played := atSpeed(s, w.speed)
	at := float64(w.pos) / sampleRate
	section, start := played.SectionAt(at)
	from := int(math.Round(start * sampleRate))
	w.playable, w.programs = s.SynthVoices(), slices.Sorted(maps.Keys(s.Voices))
	if w.all && w.song == nil { // the first load: channel N plays program N
		for i := range min(len(w.channels), len(w.programs)) {
			w.channels[i] = w.programs[i]
		}
	}
	for _, voice := range w.voices {
		if _, ok := w.playable[voice]; !ok {
			fmt.Fprintf(w.log, "musikant: voice %q not defined: the keys are silent with it\n", voice)
		}
	}
	if w.midiSink == nil && !w.toldMIDI {
		if msg := noMIDIOut(s); msg != "" {
			fmt.Fprintf(w.log, "musikant: %s\n", msg)
			w.toldMIDI = true
		}
	}
	next, err := w.streamOf(played, from)
	if err != nil {
		w.failed = err.Error()
		fmt.Fprintf(w.log, "musikant: %v\n", err)
		return nil
	}
	w.failed = ""
	if err := w.fadeOut(); err != nil {
		return err
	}

	switch {
	case w.song == nil:
		fmt.Fprintf(w.log, "musikant: playing %s\n", w.path)
	case section == "":
		fmt.Fprintf(w.log, "musikant: reloaded, playing from the beginning\n")
	default:
		fmt.Fprintf(w.log, "musikant: reloaded, playing section %q from %s\n", section, clock(start))
	}
	w.asWritten, w.song, w.stream, w.tail = s, played, next, nil
	w.pos = from
	w.setRound(from)
	w.files = s.Files
	w.loaded = stamps(w.files)
	w.last = w.loaded
	return nil
}

// readSource reads the text of the song, for the screen.
func (w *watcher) readSource() {
	if data, err := os.ReadFile(w.path); err == nil {
		w.source = strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	}
}

// view is the state of the watcher, for the screen.
func (w *watcher) view() view {
	// What is heard is lead frames behind what is written; across the end
	// of a round, it is still in the round before.
	v := view{path: w.path, version: programVersion(), pos: float64(w.heard()) / sampleRate, loop: w.loop, once: w.once,
		source: w.source, voice: w.channels[0], octave: w.octave, gate: w.gate, lit: map[int]bool{},
		played: w.played, failed: w.failed,
		chosen: w.chosen, silent: w.silent, muted: w.muted, soloed: w.soloed,
		level: w.meter.peak, clipped: w.meter.clipAt >= 0 && w.written-w.meter.clipAt < clipShown, load: w.meter.load}
	_, v.voiceOK = w.playable[v.voice]
	v.channelsOf, v.recording = map[string][]int{}, w.take != nil
	if w.hasKeys() {
		v.voices = w.programs
	}
	for i, voice := range w.channels[1:] {
		if w.used[i+1] && voice != "" {
			v.channels = append(v.channels, fmt.Sprintf("%d %s", i+2, voice))
			v.channelsOf[voice] = append(v.channelsOf[voice], i+2)
		}
	}
	if w.song != nil {
		v.title, v.tempo, v.parts = w.song.Title, w.song.Tempo, w.song.Parts()
		v.speed = w.speed
		v.paused, v.click, v.help = w.paused, w.click, w.help
		v.length = w.song.Length()
		v.cover = w.song.Cover
		v.artist = byline(w.song.Artist, w.song.Year)
		v.tracks = w.song.PlayingAt(v.pos)
	}
	for note, end := range w.pressed {
		if end <= w.written {
			delete(w.pressed, note)
			continue
		}
		v.lit[note-12*(w.octave+1)] = true
	}
	return v
}

// fadeOut plays a few more milliseconds of the old song, fading to
// silence. The tail of the round before goes with it.
func (w *watcher) fadeOut() error {
	w.endTake() // what follows is not where the take was going
	sounding := []*synth.Stream{w.stream, w.tail}
	if w.paused { // the song stands still: only the keys sound
		sounding = []*synth.Stream{w.keysOnly, w.tail}
		w.paused, w.keysOnly, w.fadeIn = false, nil, 0
	}
	if sounding[0] == nil {
		return nil
	}
	block := make([]int16, 2*fadeFrames) // silence past the end of the song
	part := make([]int16, 2*fadeFrames)
	for _, s := range sounding {
		if s == nil {
			continue
		}
		clear(part)
		for i := range 2 * s.Next(part) {
			block[i] = mix(block[i], part[i])
		}
	}
	for i := range fadeFrames {
		gain := 1 - float64(i+1)/fadeFrames
		block[2*i] = int16(math.Round(float64(block[2*i]) * gain))
		block[2*i+1] = int16(math.Round(float64(block[2*i+1]) * gain))
	}
	w.written += fadeFrames // the MIDI out counts the frames heard
	return w.out.Write(block)
}

// sendMIDI sends the notes of the MIDI voices in the n frames about to
// be written; a new version of the song, or the speed, gives the
// channels their programs again. In a pause they are silent.
func (w *watcher) sendMIDI(n int) {
	if w.midiSink == nil {
		return
	}
	w.midiSink.begin()
	var msgs []midiMsg
	if w.midiOut == nil || w.midiOut.song != w.song {
		if w.midiOut != nil {
			msgs = w.midiOut.cut(w.written)
		}
		w.midiOut = newMIDIVoices(w.song)
		msgs = append(msgs, w.midiOut.programs(w.written)...)
	}
	if w.paused || w.stream == nil {
		msgs = append(msgs, w.midiOut.cut(w.written)...)
	} else {
		msgs = append(msgs, w.midiOut.play(w.pos, n, w.written, w.silent)...)
	}
	w.midiSink.send(msgs...)
}

// midiVoice tells whether a voice of the keys is a MIDI voice, and its
// channel.
func (w *watcher) midiVoice(voice string) (channel int, ok bool) {
	c := w.playable[voice].Channel
	return c, c != 0
}

func stamps(files []string) map[string]stamp {
	out := make(map[string]stamp, len(files))
	for _, f := range files {
		if stdlib.Is(f) {
			continue // inside the program: it does not change while it plays
		}
		info, err := os.Stat(f)
		if err != nil {
			out[f] = stamp{}
			continue
		}
		st := stamp{exists: true, size: info.Size(), mod: info.ModTime().UnixNano()}
		if st.size <= smallFile {
			data, err := os.ReadFile(f)
			if err != nil {
				out[f] = stamp{}
				continue
			}
			h := fnv.New64a()
			h.Write(data)
			st.mod, st.sum = 0, h.Sum64()
		}
		out[f] = st
	}
	return out
}

// clock writes seconds as minutes and seconds, 1:05.
func clock(seconds float64) string {
	s := int(math.Round(seconds))
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
