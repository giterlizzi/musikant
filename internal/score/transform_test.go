package score

import (
	"reflect"
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

func TestTransform(t *testing.T) {
	// c4 = 60. A phrase with free lengths and velocities, so that reverse
	// and stretch are seen to keep them with their step.
	p := Pattern{
		{Notes: n(60), Ticks: 48, Velocity: 1},
		{Notes: n(64, 67), Ticks: 24, Velocity: 0.5},
		{Notes: nil, Ticks: 12, Velocity: 1},
		{Notes: n(synth.Hit), Ticks: 12, Velocity: 1},
	}
	tests := []struct {
		t    string
		want Pattern
	}{
		{"+7", Pattern{
			{Notes: n(67), Ticks: 48, Velocity: 1},
			{Notes: n(71, 74), Ticks: 24, Velocity: 0.5},
			{Notes: nil, Ticks: 12, Velocity: 1},
			{Notes: n(synth.Hit), Ticks: 12, Velocity: 1},
		}},
		{"-12", Pattern{
			{Notes: n(48), Ticks: 48, Velocity: 1},
			{Notes: n(52, 55), Ticks: 24, Velocity: 0.5},
			{Notes: nil, Ticks: 12, Velocity: 1},
			{Notes: n(synth.Hit), Ticks: 12, Velocity: 1},
		}},
		{"rev", Pattern{
			{Notes: n(synth.Hit), Ticks: 12, Velocity: 1},
			{Notes: nil, Ticks: 12, Velocity: 1},
			{Notes: n(64, 67), Ticks: 24, Velocity: 0.5},
			{Notes: n(60), Ticks: 48, Velocity: 1},
		}},
		{"x3", Pattern{
			{Notes: n(60), Ticks: 144, Velocity: 1},
			{Notes: n(64, 67), Ticks: 72, Velocity: 0.5},
			{Notes: nil, Ticks: 36, Velocity: 1},
			{Notes: n(synth.Hit), Ticks: 36, Velocity: 1},
		}},
	}
	for _, tt := range tests {
		before := clonePattern(p)
		got, err := transform(p, tt.t)
		if err != nil {
			t.Errorf("%s: %v", tt.t, err)
			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\n got  %v\n want %v", tt.t, got, tt.want)
		}
		if !reflect.DeepEqual(p, before) {
			t.Errorf("%s changed the original pattern", tt.t)
		}
	}
}

func clonePattern(p Pattern) Pattern {
	out := make(Pattern, len(p))
	for i, step := range p {
		out[i] = step
		out[i].Notes = append([]int(nil), step.Notes...)
	}
	return out
}

func TestTransformInTrack(t *testing.T) {
	const head = "voice arp saw adsr 0 0 1 0\n" +
		"pattern a c4 - e4 - g4 - - -\n" +
		"phrase f c4:2 r:8 e4:8!5\n"
	tests := []struct {
		name  string
		track string
		want  Pattern // the last pattern of the track
		len   int     // patterns in the track
	}{
		{"transpose", "a(+2)", eighths(n(62), nil, n(66), nil, n(69), nil, nil, nil), 1},
		{"reverse", "a(rev)", eighths(nil, nil, nil, n(67), nil, n(64), nil, n(60)), 1},
		{"left to right", "a(rev,-12)", eighths(nil, nil, nil, n(55), nil, n(52), nil, n(48)), 1},
		{"with repetition", "a a(+12)*2", eighths(n(72), nil, n(76), nil, n(79), nil, nil, nil), 3},
		{"stretch a phrase", "f(x2)", Pattern{
			{Notes: n(60), Ticks: 192, Velocity: 1},
			{Ticks: 48, Velocity: 1},
			{Notes: n(64), Ticks: 48, Velocity: 5.0 / 9},
		}, 1},
	}
	for _, tt := range tests {
		s, err := Parse("test.mus", strings.NewReader(head+"track arp "+tt.track))
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		names := s.Tracks[0].Patterns
		if len(names) != tt.len {
			t.Errorf("%s: %d patterns in the track, want %d", tt.name, len(names), tt.len)
			continue
		}
		if got := s.Patterns[names[len(names)-1]]; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\n got  %v\n want %v", tt.name, got, tt.want)
		}
	}

	// The original pattern is untouched by a transformation of it.
	s, err := Parse("test.mus", strings.NewReader(head+"track arp a(+5) a"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := s.Patterns["a"], eighths(n(60), nil, n(64), nil, n(67), nil, nil, nil); !reflect.DeepEqual(got, want) {
		t.Errorf("original changed:\n got  %v\n want %v", got, want)
	}
}

func TestTransformErrors(t *testing.T) {
	const head = "voice arp saw adsr 0 0 1 0\n" +
		"voice k kick adsr 0 0 1 0\n" +
		"pattern a c4 - e4 - g4 - - -\n" +
		"pattern h x - - - b9 - - -\n"
	tests := []struct {
		track string
		want  string
	}{
		{"arp b(+1)", `test.mus:5: no pattern or phrase named "b"`},
		{"arp a(+7", `test.mus:5: missing ) in "a(+7"`},
		{"arp a(+7)x", `test.mus:5: missing ) in "a(+7)x"`},
		{"arp a()", `test.mus:5: "a()": unknown transformation ""`},
		{"arp a(+7,)", `test.mus:5: "a(+7,)": unknown transformation ""`},
		{"arp a(+)", `test.mus:5: "a(+)": invalid transposition "+"`},
		{"arp a(+1.5)", `test.mus:5: "a(+1.5)": invalid transposition "+1.5"`},
		{"arp a(7)", `test.mus:5: "a(7)": unknown transformation "7"`},
		{"arp a(foo)", `test.mus:5: "a(foo)": unknown transformation "foo"`},
		{"arp a(x1)", `test.mus:5: "a(x1)": invalid stretch "x1"`},
		{"arp a(x)", `test.mus:5: "a(x)": invalid stretch "x"`},
		{"arp a(x-2)", `test.mus:5: "a(x-2)": invalid stretch "x-2"`},
		{"arp a*2(+7)", `test.mus:5: invalid repetition in "a*2(+7)"`},
		{"arp a(+70)", `test.mus:5: "a(+70)": transposing by +70 goes past the notes c0..b9`},
		{"arp a(-49)", `test.mus:5: "a(-49)": transposing by -49 goes past the notes c0..b9`},
		{"k h(+1)", `test.mus:5: "h(+1)": transposing by +1 goes past the notes c0..b9`},
		{"arp h(-1)", `test.mus:5: "h(-1)" uses x, but voice "arp" is not a drum`},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(head+"track "+tt.track))
		if err == nil {
			t.Errorf("%q: want error %q, got none", tt.track, tt.want)
			continue
		}
		if !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %q\n want %q", tt.track, err, tt.want)
		}
	}

	for _, def := range []string{"pattern a(1) - - - - - - - -", "phrase a(1) c4"} {
		_, err := Parse("test.mus", strings.NewReader(def))
		want := `test.mus:1: invalid name "a(1)": no ( allowed`
		if err == nil || err.Error() != want {
			t.Errorf("%q: got %v, want %q", def, err, want)
		}
	}
}
