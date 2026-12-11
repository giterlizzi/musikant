package score

import (
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

func TestVowel(t *testing.T) {
	input := "voice coro saw adsr 0 0 1 0 vowel a\n" +
		"instrument robot\n  partial square\n  adsr 0 0 1 0\n  vowel o\nend\n" +
		"voice v saw adsr 0 0 1 0\nset v vowel i\n" +
		"pattern p c3 - - -\n" +
		"track coro p*2\n" +
		"auto coro.vowel a -> u over 4\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"coro": "a", "robot": "o", "v": "i"} {
		if got := s.Voices[name].Vowel; got != synth.Vowels[want] {
			t.Errorf("%s vowel = %v, want %s", name, got, want)
		}
	}
	ramps := s.SynthVoices()["coro"].VowelAuto
	if len(ramps) == 0 || ramps[0].From != synth.Vowels["a"] || ramps[0].To != synth.Vowels["u"] {
		t.Errorf("coro ramps = %+v, want a -> u first", ramps)
	}
}

func TestVowelErrors(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"voice v saw adsr 0 0 1 0 vowel y", `test.mus:1: unknown vowel "y": use a, e, i, o or u`},
		{"voice v saw adsr 0 0 1 0 vowel", "test.mus:1: usage: vowel V"},
		{"voice v saw adsr 0 0 1 0\npattern p c3\ntrack v p\nauto v.vowel a -> i over 1", `test.mus:4: voice "v" has no vowel: no formant filter to automate`},
		{"voice v saw adsr 0 0 1 0 vowel a\npattern p c3\ntrack v p\nauto v.vowel a -> x over 1", `test.mus:4: unknown vowel "x"`},
		{"instrument i\n  vowel\n", "test.mus:2: usage: vowel V"},
		{"instrument i\n  vowel a\n  vowel e\n", `test.mus:3: instrument "i": vowel already given`},
		{"vowel a\n", "test.mus:1: vowel outside an instrument"},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}
}
