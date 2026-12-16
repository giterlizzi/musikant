package score

import (
	"strings"
	"testing"
)

func TestMIDIVoice(t *testing.T) {
	s, err := Parse("test.mus", strings.NewReader("voice piano midi 3 gm 1\nvoice keys like piano gm 5\nvoice lead saw adsr 0 0 1 0 gm 81\n"+
		"set piano gm 2\npattern p c4 -\ntrack piano p\n"))
	if err != nil {
		t.Fatal(err)
	}
	if v := s.Voices["piano"]; v.Channel != 3 || v.Program != 2 {
		t.Errorf("piano: channel %d, program %d", v.Channel, v.Program)
	}
	if v := s.Voices["keys"]; v.Channel != 3 || v.Program != 5 {
		t.Errorf("keys: channel %d, program %d", v.Channel, v.Program)
	}
	if v := s.Voices["lead"]; v.Channel != 0 || v.Program != 81 {
		t.Errorf("lead: channel %d, program %d", v.Channel, v.Program)
	}
	if n := len(s.Events()); n != 1 {
		t.Errorf("%d events, want 1", n)
	}
}

func TestMIDIVoiceErrors(t *testing.T) {
	const piano = "voice piano midi 1\n"
	tests := []struct{ input, want string }{
		{"voice piano midi", "test.mus:1: usage: voice NAME midi CHANNEL [gm PROGRAM]"},
		{"voice piano midi 0", "test.mus:1: a MIDI channel goes from 1 to 16, got 0"},
		{"voice piano midi 17", "test.mus:1: a MIDI channel goes from 1 to 16, got 17"},
		{"voice piano midi 1 gm 0", "test.mus:1: gm is a General MIDI program, from 1 to 128, got 0"},
		{"voice piano midi 1 gm 129", "test.mus:1: gm is a General MIDI program, from 1 to 128, got 129"},
		{"voice piano midi 1 lp 300", "test.mus:1: lp on a MIDI voice: the instrument outside makes its sound, only gm applies"},
		{piano + "voice soft like piano vol 0.5", "test.mus:2: vol on a MIDI voice"},
		{piano + "set piano adsr 0 0 1 0", "test.mus:2: adsr on a MIDI voice"},
		{piano + "fx piano echo 8", `test.mus:2: effect on the MIDI voice "piano"`},
		{piano + "auto piano.vol 1 -> 0 over 8", "test.mus:2: piano.vol cannot be automated: piano is a MIDI voice"},
		{piano + "lfo piano.pan 0.5 every 8", "test.mus:2: piano.pan cannot be moved by an lfo: piano is a MIDI voice"},
		{piano + "pattern d x -\ntrack piano d", "test.mus:3:"},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%q: got %v, want %q", tt.input, err, tt.want)
		}
	}
}
