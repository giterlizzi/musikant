package app

import (
	"cmp"
	"container/heap"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"os/signal"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/giterlizzi/musikant/internal/score"
	"github.com/giterlizzi/musikant/internal/synth"
)

// MIDI out: the voices of a song written "voice NAME midi CHANNEL" are
// played by an instrument outside, a synth, a DAW or a keyboard, through
// a MIDI device; so are the keys that play them. A note leaves when the
// sound of the same moment is heard: musikant writes the sound ahead of
// the player, so every message waits for its time.

// playerFrames is the buffer of the player that the examples give,
// aplay -B 50000: 50 ms. The sound written is heard that much later,
// less what the writing is already ahead of the clock.
const playerFrames = sampleRate / 20

// midiMsg is a message, sent when the frame of the output it belongs to
// is heard: the frames written since the start.
type midiMsg struct {
	frame int
	data  []byte
}

func noteOn(channel, key int, velocity float64) []byte {
	v := max(1, min(127, int(math.Round(velocity*127))))
	return []byte{0x90 | byte(channel-1), byte(key), byte(v)}
}

func noteOff(channel, key int) []byte { return []byte{0x80 | byte(channel-1), byte(key), 0} }

// midiVoices plays the MIDI voices of a song a block at a time, as the
// stream plays the others: it turns their notes into messages.
type midiVoices struct {
	song     *score.Score
	voices   map[string]synth.Voice // the MIDI voices of the song
	events   []synth.Event          // their notes, by start
	starts   []int                  // the frame of each start
	next     int                    // the first note not started yet
	pos      int                    // the frame of the song expected next; -1: none
	sounding []sounding
}

// sounding is a note started and not ended yet.
type sounding struct {
	voice        string
	channel, key int
	end          int // the frame of the song it ends at
}

// newMIDIVoices prepares the MIDI voices of a song; with none, the
// result plays nothing.
func newMIDIVoices(song *score.Score) *midiVoices {
	m := &midiVoices{song: song, voices: midiVoicesOf(song), pos: -1}
	for _, e := range song.Events() {
		// A note above g9 has no MIDI number: it cannot be sent.
		if _, ok := m.voices[e.Voice]; ok && e.Note <= 127 {
			m.events = append(m.events, e)
		}
	}
	slices.SortStableFunc(m.events, func(a, b synth.Event) int { return cmp.Compare(a.Start, b.Start) })
	for _, e := range m.events {
		m.starts = append(m.starts, frame(e.Start))
	}
	return m
}

// noMIDIOut says which voices of a song are silent without --midi-out;
// "" if none.
func noMIDIOut(song *score.Score) string {
	names := slices.Sorted(maps.Keys(midiVoicesOf(song)))
	if len(names) == 0 {
		return ""
	}
	return fmt.Sprintf("MIDI voices without --midi-out, silent: %s", strings.Join(names, ", "))
}

// midiVoicesOf are the MIDI voices of a song.
func midiVoicesOf(song *score.Score) map[string]synth.Voice {
	voices := map[string]synth.Voice{}
	if song == nil {
		return voices
	}
	for name, v := range song.Voices {
		if v.Channel != 0 {
			voices[name] = v
		}
	}
	return voices
}

// programs gives each channel of a MIDI voice its General MIDI program,
// at frame out of the output. In the order of the names: two voices on a
// channel, the last one wins.
func (m *midiVoices) programs(out int) []midiMsg {
	var msgs []midiMsg
	for _, name := range slices.Sorted(maps.Keys(m.voices)) {
		if v := m.voices[name]; v.Program != 0 {
			msgs = append(msgs, midiMsg{out, []byte{0xc0 | byte(v.Channel-1), byte(v.Program - 1)}})
		}
	}
	return msgs
}

// play gives the messages of the frames pos to pos+n of the song,
// written at frame out of the output. A pos other than where the last
// block ended is a jump: the notes sounding end first. silent tells the
// voices the mixer silences: their notes end, and no new one starts.
func (m *midiVoices) play(pos, n, out int, silent func(voice string) bool) []midiMsg {
	var msgs []midiMsg
	if pos != m.pos {
		msgs = m.cut(out)
		m.next = sort.SearchInts(m.starts, pos)
	}
	at := func(f int) int { return out + max(0, f-pos) }
	for m.next < len(m.events) && m.starts[m.next] < pos+n {
		e, start := m.events[m.next], m.starts[m.next]
		m.next++
		if silent(e.Voice) {
			continue
		}
		c := m.voices[e.Voice].Channel
		msgs = append(msgs, midiMsg{at(start), noteOn(c, e.Note, e.Velocity)})
		m.sounding = append(m.sounding, sounding{e.Voice, c, e.Note, frame(e.Start + e.Dur)})
	}
	m.sounding = slices.DeleteFunc(m.sounding, func(s sounding) bool {
		switch {
		case silent(s.voice):
			msgs = append(msgs, midiMsg{out, noteOff(s.channel, s.key)})
		case s.end < pos+n:
			msgs = append(msgs, midiMsg{at(s.end), noteOff(s.channel, s.key)})
		default:
			return false
		}
		return true
	})
	m.pos = pos + n
	sortMsgs(msgs)
	return msgs
}

// cut ends the notes sounding, at frame out of the output.
func (m *midiVoices) cut(out int) []midiMsg {
	var msgs []midiMsg
	for _, s := range m.sounding {
		msgs = append(msgs, midiMsg{out, noteOff(s.channel, s.key)})
	}
	m.sounding, m.pos = nil, -1
	return msgs
}

// sortMsgs puts messages in time order; at the same frame the offs come
// before the ons, so that a note played again is struck again.
func sortMsgs(msgs []midiMsg) {
	slices.SortStableFunc(msgs, func(a, b midiMsg) int {
		if a.frame != b.frame {
			return a.frame - b.frame
		}
		return rank(a) - rank(b)
	})
}

func rank(m midiMsg) int {
	if m.data[0]&0xf0 == 0x90 {
		return 1
	}
	return 0
}

// midiSender sends the messages to the device, each when its frame is
// heard: the output started at start, and what is written is heard
// delay later.
type midiSender struct {
	w     io.Writer
	delay time.Duration

	mu     sync.Mutex
	start  time.Time
	queue  msgQueue
	seq    int      // messages queued so far: the order among equal frames
	used   [16]bool // the channels played, for the notes off at the end
	err    error    // the first write that failed
	wake   chan struct{}
	done   chan struct{}
	ended  chan struct{}
	closed sync.Once
}

// openMIDIOut opens a MIDI device to write to: on Linux the raw device
// of ALSA, as --midi reads it.
func openMIDIOut(path string, delay time.Duration) (*midiSender, io.Closer, error) {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("--midi-out: %w", err)
	}
	s := newMIDISender(f, delay)
	// Ctrl+C without the keys, or a kill, ends musikant at once: the
	// notes held outside would ring on.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		s.close()
		os.Exit(130)
	}()
	return s, f, nil
}

func newMIDISender(w io.Writer, delay time.Duration) *midiSender {
	s := &midiSender{w: w, delay: delay, wake: make(chan struct{}, 1), done: make(chan struct{}), ended: make(chan struct{})}
	go s.run()
	return s
}

// begin marks the start of the output: the first block is being
// written. Only the first call counts.
func (s *midiSender) begin() {
	s.mu.Lock()
	if s.start.IsZero() {
		s.start = time.Now()
	}
	s.mu.Unlock()
}

// send queues messages.
func (s *midiSender) send(msgs ...midiMsg) {
	if len(msgs) == 0 {
		return
	}
	s.mu.Lock()
	if s.start.IsZero() {
		s.start = time.Now()
	}
	for _, m := range msgs {
		if m.data[0]&0xf0 == 0x90 {
			s.used[m.data[0]&0x0f] = true
		}
		heap.Push(&s.queue, queued{m, s.seq})
		s.seq++
	}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// due is when a frame of the output is heard.
func (s *midiSender) due(frame int) time.Time {
	return s.start.Add(time.Duration(frame)*time.Second/sampleRate + s.delay)
}

func (s *midiSender) run() {
	defer close(s.ended)
	timer := time.NewTimer(time.Hour)
	for {
		s.mu.Lock()
		var wait time.Duration = time.Hour
		var ready []byte
		if len(s.queue) > 0 {
			if wait = time.Until(s.due(s.queue[0].frame)); wait <= 0 {
				ready = heap.Pop(&s.queue).(queued).data
			}
		}
		s.mu.Unlock()
		if ready != nil {
			if _, err := s.w.Write(ready); err != nil {
				s.mu.Lock()
				s.err, s.queue = err, nil
				s.mu.Unlock()
				return
			}
			continue
		}
		timer.Reset(wait)
		select {
		case <-timer.C:
		case <-s.wake:
			timer.Stop()
		case <-s.done:
			return
		}
	}
}

// failed gives the error of a write that failed, once.
func (s *midiSender) failed() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.err
	s.err = nil
	return err
}

// close drops what is still queued and silences the channels played:
// All Notes Off, controller 123.
func (s *midiSender) close() {
	s.closed.Do(func() {
		close(s.done)
		<-s.ended
		s.mu.Lock()
		defer s.mu.Unlock()
		for c, used := range s.used {
			if used {
				s.w.Write([]byte{0xb0 | byte(c), 123, 0})
			}
		}
	})
}

// queued is a message in the queue, by frame, then in the order sent.
type queued struct {
	midiMsg
	seq int
}

type msgQueue []queued

func (q msgQueue) Len() int { return len(q) }
func (q msgQueue) Less(i, j int) bool {
	if q[i].frame != q[j].frame {
		return q[i].frame < q[j].frame
	}
	return q[i].seq < q[j].seq
}
func (q msgQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *msgQueue) Push(x any)   { *q = append(*q, x.(queued)) }
func (q *msgQueue) Pop() any {
	old := *q
	x := old[len(old)-1]
	*q = old[:len(old)-1]
	return x
}
