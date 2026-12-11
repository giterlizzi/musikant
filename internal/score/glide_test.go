package score

import (
	"strings"
	"testing"
)

func TestGlide(t *testing.T) {
	input := "voice lead saw adsr 0 0 1 0 glide 0.08\n" +
		"instrument org\n  partial sine\n  adsr 0 0 1 0\n  glide 0.2\nend\n" +
		"phrase f c4 e4 g4\n" +
		"track lead f f(+5)\n" +
		"track org f\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if g := s.Voices["lead"].Glide; g != 0.08 {
		t.Errorf("lead glide = %v, want 0.08", g)
	}
	if g := s.Voices["org"].Glide; g != 0.2 {
		t.Errorf("org glide = %v, want 0.2", g)
	}
}

func TestGlideErrors(t *testing.T) {
	const lead = "voice lead saw adsr 0 0 1 0 glide 0.1\n"
	tests := []struct {
		input string
		want  string
	}{
		{"voice v saw adsr 0 0 1 0 glide 0", "test.mus:1: glide must be positive, got 0"},
		{"voice v saw adsr 0 0 1 0 glide", "test.mus:1: usage: glide SECONDS"},
		{"voice v kick adsr 0 0 1 0 glide 0.1", `test.mus:1: glide needs a pitched waveform, not "kick"`},
		{"voice v noise adsr 0 0 1 0 glide 0.1", `test.mus:1: glide needs a pitched waveform, not "noise"`},
		{lead + "pattern p c4+e4 d4\ntrack lead p", `test.mus:3: "p" has a chord, but voice "lead" has glide: it plays one note at a time`},
		{lead + "phrase f c4 d4+f4:2\ntrack lead f(+2)", `test.mus:3: "f(+2)" has a chord, but voice "lead"`},
		{lead + "set lead glide 0.2", "test.mus:2: glide cannot be set: give it where the voice is defined"},
		{"voice v saw adsr 0 0 1 0\nset v vol 0.5 glide 0.2", "test.mus:2: glide cannot be set"},
		{"instrument i\n  glide\n", "test.mus:2: usage: glide SECONDS"},
		{"instrument i\n  glide 0.1\n  glide 0.2\n", `test.mus:3: instrument "i": glide already given`},
		{"glide 0.1\n", "test.mus:1: glide outside an instrument"},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}
}
