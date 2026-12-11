package score

import (
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

func TestFilterEnvelope(t *testing.T) {
	input := "voice b saw adsr 0 0 1 0 lp 300 fenv 0.01 0.2 0.1 0.3 3 q 2\n" +
		"instrument i\n  partial saw\n  adsr 0 0 1 0\n  fenv 0 0.5 0 0 -2\n  lp 2000\nend\n" +
		"voice v saw adsr 0 0 1 0 lp 500\nset v fenv 0 0.1 0 0 1.5\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		voice   string
		env     synth.ADSR
		octaves float64
	}{
		{"b", synth.ADSR{Attack: 0.01, Decay: 0.2, Sustain: 0.1, Release: 0.3}, 3},
		{"i", synth.ADSR{Decay: 0.5}, -2},
		{"v", synth.ADSR{Decay: 0.1}, 1.5},
	}
	for _, tt := range tests {
		v := s.Voices[tt.voice]
		if v.FilterEnv != tt.env || v.FilterOctaves != tt.octaves {
			t.Errorf("%s: fenv %+v %v, want %+v %v", tt.voice, v.FilterEnv, v.FilterOctaves, tt.env, tt.octaves)
		}
	}
	if s.Voices["b"].Q != 2 {
		t.Errorf("q after fenv: %v", s.Voices["b"].Q)
	}
}

func TestFilterEnvelopeErrors(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"voice v saw adsr 0 0 1 0 fenv 0 0.1 0 0 2", "test.mus:1: fenv without lp"},
		{"voice v saw adsr 0 0 1 0 lp 300 fenv 0 0.1 0 0", "test.mus:1: usage: fenv A D S R OCTAVES"},
		{"voice v saw adsr 0 0 1 0 lp 300 fenv 0 0.1 0 0 0", "test.mus:1: fenv octaves must be between -10 and 10, not 0"},
		{"voice v saw adsr 0 0 1 0 lp 300 fenv 0 0.1 2 0 3", "test.mus:1: fenv: sustain must be between 0 and 1"},
		{"voice v saw adsr 0 0 1 0 lp 300 fenv 0 -1 0 0 3", "test.mus:1: fenv: decay cannot be negative"},
		{"instrument i\n  fenv 0 0.1 0 0\n", "test.mus:2: usage: fenv A D S R OCTAVES"},
		{"instrument i\n  partial saw\n  adsr 0 0 1 0\n  fenv 0 0.1 0 0 2\nend\n", `test.mus:5: instrument "i": fenv without lp`},
		{"fenv 0 0.1 0 0 2\n", "test.mus:1: fenv outside an instrument"},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}
}
