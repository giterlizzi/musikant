package app

import (
	"fmt"
	"os"
)

// A MIDI keyboard, real or virtual, sends a message when a key goes down
// and one when it comes up: the notes last as long as the keys are held.
// It is read from a file of MIDI bytes: on Linux the raw device of ALSA,
// /dev/snd/midiC1D0, or a port of snd-virmidi joined to a virtual keyboard
// with aconnect. The notes count, and the program changes, which choose
// the voice a channel plays; the rest is left out.

// midiNote is a key of a MIDI keyboard, down or up, or a program change.
type midiNote struct {
	channel  int // 0 to 15: the keyboards show 1 to 16
	note     int // MIDI number: 60 is c4
	velocity int // 1 to 127 when down
	down     bool
	program  int // a program change: 1 to 128, as the keyboards show it; 0 for a key
}

// midiParser reads MIDI bytes one at a time. It keeps the status of the
// last message: a keyboard may send it once for many notes (running
// status).
type midiParser struct {
	status byte // 0: none, the bytes that come are left out
	data   [2]byte
	n      int // data bytes read of the message
}

// feed reads a byte, and gives a note when it ends one.
func (p *midiParser) feed(b byte) (midiNote, bool) {
	switch {
	case b >= 0xf8: // real time, the clock and the like: anywhere, alone
		return midiNote{}, false
	case b >= 0xf0: // system: sysex and the rest, left out
		p.status = 0
		return midiNote{}, false
	case b >= 0x80:
		p.status, p.n = b, 0
		return midiNote{}, false
	case p.status == 0:
		return midiNote{}, false
	}
	p.data[p.n] = b
	p.n++
	need := 2
	if kind := p.status & 0xf0; kind == 0xc0 || kind == 0xd0 { // program, pressure
		need = 1
	}
	if p.n < need {
		return midiNote{}, false
	}
	p.n = 0
	channel := int(p.status & 0x0f)
	switch p.status & 0xf0 {
	case 0x90:
		// A note on with velocity 0 is a note off.
		return midiNote{channel: channel, note: int(p.data[0]), velocity: int(p.data[1]), down: p.data[1] > 0}, true
	case 0x80:
		return midiNote{channel: channel, note: int(p.data[0])}, true
	case 0xc0:
		return midiNote{channel: channel, program: int(p.data[0]) + 1}, true
	}
	return midiNote{}, false
}

// readMIDI reads the notes of a MIDI device. The channel closes if the
// device goes away.
func readMIDI(path string) (<-chan midiNote, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("--midi: %w", err)
	}
	notes := make(chan midiNote, 64)
	go func() {
		defer close(notes)
		defer f.Close()
		var p midiParser
		buf := make([]byte, 64)
		for {
			n, err := f.Read(buf)
			for _, b := range buf[:n] {
				if m, ok := p.feed(b); ok {
					notes <- m
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return notes, nil
}
