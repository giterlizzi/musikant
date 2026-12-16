// Package smf writes Standard MIDI Files, the files every sequencer,
// notation program and DAW reads. It knows notes, channels and the tempo:
// nothing of the sound.
package smf

import (
	"bufio"
	"cmp"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"slices"
)

// PPQ is the resolution of the file: ticks per quarter note.
const PPQ = 480

// Song is what goes into a file.
type Song struct {
	Title     string  // the name of the first track; "" for none
	Copyright string  // "" for none
	Tempo     float64 // beats per minute
	Tracks    []Track
}

// Track is the notes of a part, all on one channel.
type Track struct {
	Name    string
	Channel int // 0 to 15: 9 is the drums of General MIDI
	Program int // 1 to 128, the instrument of General MIDI, given at the start; 0: none
	Notes   []Note
}

// Note is a key held from tick Start to tick End.
type Note struct {
	Key        int // 0 to 127: 60 is c4
	Velocity   int // 1 to 127
	Start, End int
}

// Write writes a song as a file of format 1: a first track with the
// tempo, then a track for each part.
func Write(w io.Writer, s Song) error {
	if s.Tempo <= 0 {
		return fmt.Errorf("tempo %g", s.Tempo)
	}
	bw := bufio.NewWriter(w)
	header := []byte{'M', 'T', 'h', 'd', 0, 0, 0, 6, 0, 1}
	header = binary.BigEndian.AppendUint16(header, uint16(len(s.Tracks)+1))
	header = binary.BigEndian.AppendUint16(header, PPQ)
	bw.Write(header)

	var first track
	if s.Title != "" {
		first.meta(0, 0x03, []byte(s.Title))
	}
	if s.Copyright != "" {
		first.meta(0, 0x02, []byte(s.Copyright))
	}
	micros := uint32(math.Round(60e6 / s.Tempo)) // a quarter, in microseconds
	first.meta(0, 0x51, []byte{byte(micros >> 16), byte(micros >> 8), byte(micros)})
	first.meta(0, 0x58, []byte{4, 2, 24, 8}) // 4/4
	first.end(0)
	first.writeTo(bw)

	for _, t := range s.Tracks {
		if t.Channel < 0 || t.Channel > 15 {
			return fmt.Errorf("track %q: channel %d", t.Name, t.Channel)
		}
		if t.Program < 0 || t.Program > 128 {
			return fmt.Errorf("track %q: program %d", t.Name, t.Program)
		}
		var tr track
		tr.meta(0, 0x03, []byte(t.Name))
		if t.Program > 0 {
			tr.event(0, 0xc0|byte(t.Channel), byte(t.Program-1))
		}
		last := 0
		for _, e := range events(t) {
			if e.key < 0 || e.key > 127 {
				return fmt.Errorf("track %q: note %d out of the MIDI range", t.Name, e.key)
			}
			status := byte(0x80) // note off
			if e.on {
				status = 0x90
			}
			tr.event(e.tick, status|byte(t.Channel), byte(e.key), byte(e.velocity))
			last = max(last, e.tick)
		}
		tr.end(last)
		tr.writeTo(bw)
	}
	return bw.Flush()
}

// event is a note on or off in a track.
type event struct {
	tick     int
	on       bool
	key      int
	velocity int
}

// events are the notes of a track as ons and offs in time order: at the
// same tick the offs come first, so that a note played again is struck
// again.
func events(t Track) []event {
	var out []event
	for _, n := range t.Notes {
		out = append(out, event{n.Start, true, n.Key, max(1, min(127, n.Velocity))}, event{max(n.End, n.Start), false, n.Key, 0})
	}
	slices.SortStableFunc(out, func(a, b event) int {
		if a.tick != b.tick {
			return a.tick - b.tick
		}
		if a.on != b.on {
			if a.on {
				return 1
			}
			return -1
		}
		return cmp.Compare(a.key, b.key)
	})
	return out
}

// track is the bytes of a track being written: events, each after the
// time since the one before.
type track struct {
	data []byte
	tick int // of the last event
}

func (t *track) delta(tick int) {
	t.data = appendVar(t.data, uint32(tick-t.tick))
	t.tick = tick
}

func (t *track) event(tick int, b ...byte) {
	t.delta(tick)
	t.data = append(t.data, b...)
}

func (t *track) meta(tick int, kind byte, data []byte) {
	t.event(tick, 0xff, kind)
	t.data = appendVar(t.data, uint32(len(data)))
	t.data = append(t.data, data...)
}

func (t *track) end(tick int) { t.meta(tick, 0x2f, nil) }

func (t *track) writeTo(w *bufio.Writer) {
	w.WriteString("MTrk")
	w.Write(binary.BigEndian.AppendUint32(nil, uint32(len(t.data))))
	w.Write(t.data)
}

// appendVar appends a number as MIDI writes it: seven bits a byte, the
// highest first, the top bit set on all bytes but the last.
func appendVar(b []byte, n uint32) []byte {
	var buf [5]byte
	i := len(buf) - 1
	buf[i] = byte(n & 0x7f)
	for n >>= 7; n > 0; n >>= 7 {
		i--
		buf[i] = byte(n&0x7f) | 0x80
	}
	return append(b, buf[i:]...)
}
