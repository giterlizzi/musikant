package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMIDIParser(t *testing.T) {
	down := func(note, velocity int) midiNote { return midiNote{note: note, velocity: velocity, down: true} }
	up := func(note int) midiNote { return midiNote{note: note} }
	on := func(channel int, m midiNote) midiNote { m.channel = channel; return m }
	tests := []struct {
		name  string
		bytes []byte
		want  []midiNote
	}{
		{"note on and off", []byte{0x90, 60, 100, 0x80, 60, 64}, []midiNote{down(60, 100), up(60)}},
		{"channels", []byte{0x93, 61, 1, 0x8f, 61, 0}, []midiNote{on(3, down(61, 1)), on(15, up(61))}},
		{"program change", []byte{0xc1, 0, 0xc1, 127, 0x91, 60, 90}, []midiNote{{channel: 1, program: 1}, {channel: 1, program: 128}, on(1, down(60, 90))}},
		{"velocity 0 is off", []byte{0x90, 62, 0}, []midiNote{up(62)}},
		{"running status", []byte{0x90, 60, 90, 64, 80, 60, 0}, []midiNote{down(60, 90), down(64, 80), up(60)}},
		{"clock in the middle", []byte{0x90, 60, 0xf8, 90}, []midiNote{down(60, 90)}},
		{"other messages", []byte{0xb0, 7, 100, 0xd0, 5, 0xe0, 0, 64, 0x90, 60, 90}, []midiNote{down(60, 90)}},
		{"sysex", []byte{0xf0, 0x7e, 60, 90, 0xf7, 0x90, 60, 90}, []midiNote{down(60, 90)}},
		{"data before a status", []byte{60, 90, 0x90, 60, 90}, []midiNote{down(60, 90)}},
	}
	for _, tt := range tests {
		var p midiParser
		var got []midiNote
		for _, b := range tt.bytes {
			if m, ok := p.feed(b); ok {
				got = append(got, m)
			}
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestReadMIDI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "midi")
	if err := os.WriteFile(path, []byte{0x90, 60, 100, 0x80, 60, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	notes, err := readMIDI(path)
	if err != nil {
		t.Fatal(err)
	}
	var got []midiNote
	for m := range notes {
		got = append(got, m)
	}
	if want := []midiNote{{note: 60, velocity: 100, down: true}, {note: 60}}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if _, err := readMIDI(filepath.Join(t.TempDir(), "none")); err == nil {
		t.Error("a device that is not there: no error")
	}
}
