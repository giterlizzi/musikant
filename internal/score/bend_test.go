package score

import (
	"strings"
	"testing"
)

func TestBend(t *testing.T) {
	tests := []struct {
		phrase string
		want   Step
	}{
		{"a4>c5:2", Step{Notes: []int{69}, Ticks: 96, Velocity: 1, Bend: 3, BendFrom: 0, BendTo: 96}},
		{"c5>a4!6", Step{Notes: []int{72}, Ticks: 48, Velocity: 6.0 / 9, Bend: -3, BendFrom: 0, BendTo: 48}},
		{"c5:4~ c5>d5:8~ d5:2", Step{Notes: []int{72}, Ticks: 168, Velocity: 1, Bend: 2, BendFrom: 48, BendTo: 72}},
	}
	for _, tt := range tests {
		s, err := Parse("test.mus", strings.NewReader("phrase f "+tt.phrase))
		if err != nil {
			t.Errorf("%q: %v", tt.phrase, err)
			continue
		}
		p := s.Patterns["f"]
		if len(p) != 1 {
			t.Errorf("%q: %d steps, want 1", tt.phrase, len(p))
			continue
		}
		got := p[0]
		if got.Notes[0] != tt.want.Notes[0] || got.Ticks != tt.want.Ticks || got.Bend != tt.want.Bend ||
			got.BendFrom != tt.want.BendFrom || got.BendTo != tt.want.BendTo {
			t.Errorf("%q = %+v, want %+v", tt.phrase, got, tt.want)
		}
	}
}

func TestBendTransforms(t *testing.T) {
	input := "voice v saw adsr 0 0 1 0\nphrase f c4:4~ c4>d4:4\ntrack v f(+12,x2,rev)\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	got := s.Patterns["f(+12,x2,rev)"][0]
	if got.Notes[0] != 72 || got.Bend != 2 || got.BendFrom != 96 || got.BendTo != 192 {
		t.Errorf("transformed bend = %+v, want c5 +2 from 96 to 192", got)
	}
	events := s.Events()
	if len(events) != 1 || events[0].Bend != 2 {
		t.Fatalf("events = %+v, want one bend of 2", events)
	}
	// Two quarters at 120 bpm: 1 s; the bend takes the second half of the x2 note.
	if e := events[0]; e.BendFrom != 1 || e.BendTo != 2 {
		t.Errorf("bend from %v to %v s, want 1 to 2", e.BendFrom, e.BendTo)
	}
}

func TestBendErrors(t *testing.T) {
	const v = "voice v saw adsr 0 0 1 0\n"
	tests := []struct {
		input string
		want  string
	}{
		{"pattern p c4>d4", `test.mus:1: bends are only allowed in phrases: "c4>d4"`},
		{"phrase f c4+e4>d4", `test.mus:1: a bend goes from one note to another, not from a chord: "c4+e4>d4"`},
		{"phrase f c4>c4", `test.mus:1: a bend needs two different notes: "c4>c4"`},
		{"phrase f c4>h4", "test.mus:1: "},
		{"phrase f c4>d4~ c4", `test.mus:1: tie between different notes: "c4"`},
		{"phrase f c4>d4~ d4>e4", `test.mus:1: a tied note bends only once: "d4>e4"`},
		{"voice k kick adsr 0 0 1 0\nphrase f c4>d4\ntrack k f", `test.mus:3: "f" has a bend, but voice "k" has no pitch to bend`},
		{v + "phrase f a9>b9\ntrack v f(+2)", `test.mus:3: "f(+2)": transposing by +2 goes past the notes c0..b9`},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}
}
