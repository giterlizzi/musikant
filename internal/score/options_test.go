package score

import (
	"strings"
	"testing"
)

func TestOptionTable(t *testing.T) {
	for _, o := range options {
		if o.min < 1 || o.max < o.min || o.read == nil {
			t.Errorf("%s: values %d..%d", o.name, o.min, o.max)
		}
	}
	if o, _ := findOption("vibrato"); o.min != 2 || o.max != 3 {
		t.Errorf("vibrato takes %d..%d values, want 2..3", o.min, o.max)
	}
}

func TestOptionsOnOneInstrumentLine(t *testing.T) {
	input := "instrument i\n  partial saw\n  adsr 0 0 1 0\n  hp 200  lp 4000 q 2  vibrato 5 10 vol 0.5\nend\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	v := s.Voices["i"]
	if v.HighCut != 200 || v.Cutoff != 4000 || v.Q != 2 || v.VibratoRate != 5 || v.VibratoDelay != 0 || v.Vol != 0.5 {
		t.Errorf("got %+v", v)
	}
}

func TestOptionErrors(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"voice v saw adsr 0 0 1 0 lp 500 lp 600", "test.mus:1: lp already given"},
		{"voice v saw adsr 0 0 1 0 pan 1 2", "test.mus:1: usage: pan P"},
		{"voice v saw adsr 0 0 1 0 fenv 0 0 1", "test.mus:1: usage: fenv A D S R OCTAVES"},
		{"voice v saw adsr 0 0 1 0 wobble 3", `test.mus:1: unknown voice option "wobble"`},
		{"voice v saw adsr 0 0 1 0\nset v glide 0.1", "test.mus:2: glide cannot be set"},
		{"voice v saw adsr 0 0 1 0", ""},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if tt.want == "" {
			if err != nil {
				t.Errorf("%q: %v", tt.input, err)
			}
			continue
		}
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}
}
