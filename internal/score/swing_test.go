package score

import (
	"math"
	"strings"
	"testing"
)

func TestSwing(t *testing.T) {
	// tempo 120: an eighth is 0.25 s, a pair of eighths 0.5 s.
	const head = "tempo 120\nvoice v saw adsr 0 0 1 0\n"
	type span struct{ start, dur float64 }
	tests := []struct {
		name  string
		input string
		want  []span
	}{
		{
			name:  "no swing, as before",
			input: "pattern p c4 c4 c4 c4\ntrack v p",
			want:  []span{{0, 0.25}, {0.25, 0.25}, {0.5, 0.25}, {0.75, 0.25}},
		},
		{
			name:  "swing 50 is straight",
			input: "swing 50\npattern p c4 c4\ntrack v p",
			want:  []span{{0, 0.25}, {0.25, 0.25}},
		},
		{
			name:  "swing 60 on eighths: 0.3 + 0.2 in every pair",
			input: "swing 60\npattern p c4 c4 c4 c4\ntrack v p",
			want:  []span{{0, 0.3}, {0.3, 0.2}, {0.5, 0.3}, {0.8, 0.2}},
		},
		{
			name:  "a note over a whole pair keeps its length",
			input: "swing 66\nphrase f c4 c4:8 c4:8\ntrack v f",
			want:  []span{{0, 0.5}, {0.5, 0.33}, {0.83, 0.17}},
		},
		{
			name:  "swing on sixteenths",
			input: "swing 75 16\npattern p:16 c4 c4 c4 c4\ntrack v p",
			want:  []span{{0, 0.1875}, {0.1875, 0.0625}, {0.25, 0.1875}, {0.4375, 0.0625}},
		},
		{
			name: "every section starts the grid again",
			input: "swing 60\npattern tre c4 c4 c4\npattern due c4 c4\n" +
				"section a\n track v tre\nend\nsection b\n track v due\nend\narrangement a b",
			// b starts at 0.75 s, on the second eighth of a pair, but swings
			// as if it were the first.
			want: []span{{0, 0.3}, {0.3, 0.2}, {0.5, 0.25}, {0.75, 0.3}, {1.05, 0.2}},
		},
	}
	for _, tt := range tests {
		s, err := Parse("test.mus", strings.NewReader(head+tt.input))
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		events := s.Events()
		if len(events) != len(tt.want) {
			t.Errorf("%s: %d events, want %d", tt.name, len(events), len(tt.want))
			continue
		}
		for i, e := range events {
			w := tt.want[i]
			if math.Abs(e.Start-w.start) > 1e-9 || math.Abs(e.Dur-w.dur) > 1e-9 {
				t.Errorf("%s: event %d at %.4f for %.4f, want %.4f for %.4f",
					tt.name, i, e.Start, e.Dur, w.start, w.dur)
			}
		}
	}
}

func TestSwingErrors(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"swing", "test.mus:1: usage: swing PERCENT [STEP]"},
		{"swing 60 8 x", "test.mus:1: usage: swing PERCENT [STEP]"},
		{"swing molto", `test.mus:1: swing: invalid number "molto"`},
		{"swing 49", "test.mus:1: swing must be between 50 and 75, got 49"},
		{"swing 80", "test.mus:1: swing must be between 50 and 75, got 80"},
		{"swing 60 4", `test.mus:1: invalid swing step "4": use 8 or 16`},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}

	files := map[string]string{"brano.mus": "use lib\n", "lib.mus": "swing 60\n"}
	_, err := Load("brano.mus", memory(files), nil)
	want := "lib.mus:1: swing not allowed in an included file: it belongs in the song (included from brano.mus:1)"
	if err == nil || err.Error() != want {
		t.Errorf("swing in a library:\n got  %v\n want %q", err, want)
	}
}
