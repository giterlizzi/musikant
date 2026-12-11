package score

import (
	"strings"
	"testing"
)

func TestLike(t *testing.T) {
	input := "voice a saw adsr 0 0 1 0 lp 500 q 2 vol 0.5\nfx a echo 8\n" +
		"voice b like a lp 900 vibrato 5 10 adsr 0.1 0 1 0.5\nfx b chorus\n" +
		"instrument i\n  partial saw\n  partial sine ratio 2\n  adsr 0 0 1 0\nend\n" +
		"voice j like i\nset j vol 2\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	a, b := s.Voices["a"], s.Voices["b"]
	if b.Wave != "saw" || b.Cutoff != 900 || b.Q != 2 || b.Vol != 0.5 || b.VibratoRate != 5 || b.Attack != 0.1 || b.Release != 0.5 {
		t.Errorf("b: %+v", b)
	}
	if a.Cutoff != 500 || a.VibratoRate != 0 || a.Attack != 0 {
		t.Errorf("a changed: %+v", a)
	}
	if len(s.Effects["a"]) != 1 || len(s.Effects["b"]) != 2 {
		t.Errorf("effects: a %d, b %d; want 1 and 2", len(s.Effects["a"]), len(s.Effects["b"]))
	}
	if j := s.Voices["j"]; len(j.Partials) != 2 || j.Vol != 2 || s.Voices["i"].Vol != 0 {
		t.Errorf("j: %+v", j)
	}
}

func TestLikeInALibrary(t *testing.T) {
	files := map[string]string{
		"brano.mus": "use suoni as s\nvoice mia like s.b vol 0.3\n",
		"suoni.mus": voice("a") + "voice b like a lp 300\n",
	}
	s, err := Load("brano.mus", memory(files), nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := s.Voices["s.b"]; b.Cutoff != 300 {
		t.Errorf("s.b: lp %v", b.Cutoff)
	}
	if m := s.Voices["mia"]; m.Cutoff != 300 || m.Vol != 0.3 {
		t.Errorf("mia: lp %v vol %v", m.Cutoff, m.Vol)
	}
}

func TestLikeErrors(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"voice b like a", `test.mus:1: voice "a" not defined`},
		{"voice b like", "test.mus:1: usage: voice NAME WAVE adsr A D S R"},
		{voice("a") + "voice a like a", `test.mus:2: voice "a" already defined`},
		{voice("a") + "voice b like a q", "test.mus:2: usage: q RESONANCE"},
		{"voice a kick adsr 0 0 1 0\nvoice b like a glide 0.1", `test.mus:2: glide needs a pitched waveform, not "kick"`},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}
}
