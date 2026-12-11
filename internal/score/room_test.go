package score

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

func TestReverb(t *testing.T) {
	tests := []struct {
		input string
		want  synth.Reverb
	}{
		{"", synth.DefaultReverb},
		{"reverb", synth.DefaultReverb},
		{"reverb size 0.9", synth.Reverb{Size: 0.9, Damp: 0.5}},
		{"reverb damp 0 size 1", synth.Reverb{Size: 1, Damp: 0}},
		{"reverb size 0.2\nreverb damp 0.8", synth.Reverb{Size: 0.7, Damp: 0.8}}, // the last line wins
	}
	for _, tt := range tests {
		s, err := Parse("test.mus", strings.NewReader(tt.input))
		if err != nil {
			t.Errorf("%q: %v", tt.input, err)
			continue
		}
		if got := s.Room(); got != tt.want {
			t.Errorf("%q: %+v, want %+v", tt.input, got, tt.want)
		}
	}
}

func TestSendAndSet(t *testing.T) {
	files := map[string]string{
		"brano.mus": "use lib\n" +
			"set arp vol 0.6 pan -0.3 send 0.25\n" +
			"set arp q 2\n" + // the lp comes from the library
			"set pad lp 900\n" + // a new lp gets the default q
			"auto arp.send 0.25 -> 0 over 4\n",
		"lib.mus": "voice arp saw adsr 0 0 1 0 lp 400 q 4\n" +
			"voice pad saw adsr 0 0 1 0 send 0.5\n",
	}
	s, err := Load("brano.mus", memory(files), nil)
	if err != nil {
		t.Fatal(err)
	}
	voices := s.SynthVoices()
	wantArp := synth.Voice{
		Wave: "saw", Sustain: 1, Cutoff: 400, Q: 2, Vol: 0.6, Pan: -0.3, Send: 0.25,
		SendAuto: []synth.Ramp{
			{Start: 0, End: 1, From: 0.25, To: 0},
			{Start: 1, End: math.Inf(1), From: 0, To: 0},
		},
	}
	if got := voices["arp"]; !reflect.DeepEqual(got, wantArp) {
		t.Errorf("arp:\n got  %+v\n want %+v", got, wantArp)
	}
	wantPad := synth.Voice{Wave: "saw", Sustain: 1, Send: 0.5, Cutoff: 900, Q: synth.DefaultQ}
	if got := voices["pad"]; !reflect.DeepEqual(got, wantPad) {
		t.Errorf("pad:\n got  %+v\n want %+v", got, wantPad)
	}
}

func TestRoomErrors(t *testing.T) {
	const voice = "voice v saw adsr 0 0 1 0\n"
	tests := []struct {
		input string
		want  string
	}{
		{"reverb size", "test.mus:1: usage: reverb [size S] [damp D]"},
		{"reverb size 2", "test.mus:1: size must be between 0 and 1, got 2"},
		{"reverb damp -1", "test.mus:1: damp must be between 0 and 1, got -1"},
		{"reverb wet 0.5", `test.mus:1: unknown reverb option "wet": use size or damp`},
		{"reverb size x", `test.mus:1: size: invalid number "x"`},
		{"voice v saw adsr 0 0 1 0 send 1.5", "test.mus:1: send must be between 0 and 1, got 1.5"},
		{voice + "auto v.send 0 -> 2 over 4", "test.mus:2: send must be between 0 and 1, got 2"},
		{"instrument i\n  send 2\n", "test.mus:2: send must be between 0 and 1, got 2"},
		{"set v vol 2", `test.mus:1: voice "v" not defined`},
		{voice + "set v", "test.mus:2: usage: set VOICE option VALUE..."},
		{voice + "set v vol", "test.mus:2: usage: set VOICE option VALUE..."},
		{voice + "set v q 2", "test.mus:2: q without lp"},
		{voice + "set v wobble 1", `test.mus:2: unknown voice option "wobble"`},
		{voice + "set v wave sine", `test.mus:2: unknown voice option "wave"`},
		{voice + "set v lp 0", "test.mus:2: lp must be positive, got 0"},
		{voice + "pattern p c4\nsection s\n  set v vol 1\n", "test.mus:4: set not allowed inside a section"},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}

	files := map[string]string{"brano.mus": "use lib\n", "lib.mus": "reverb size 1\n"}
	_, err := Load("brano.mus", memory(files), nil)
	if err == nil || !strings.HasPrefix(err.Error(), "lib.mus:1: reverb not allowed in an included file") {
		t.Errorf("reverb in a library: %v", err)
	}
}
