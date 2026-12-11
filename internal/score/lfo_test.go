package score

import (
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

func TestLFO(t *testing.T) {
	input := "tempo 120\nvoice a saw adsr 0 0 1 0 lp 500\nvoice b saw adsr 0 0 1 0\n" +
		"lfo a.lp 1.5 every 16\nlfo b.pan 0.5 every 4 triangle\nlfo b.vol 0.2 every 2 square\n" +
		"lfo b.vol 0.3 every 8\n" + // takes the place of the line before
		"voice c like a\nlfo c.lp 0 every 1\n" // like copies it, depth 0 takes it away
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	voices := s.SynthVoices()
	// At tempo 120 a step, an eighth, is 0.25 s.
	if got, want := voices["a"].CutoffLFO, (synth.LFO{Shape: "sine", Depth: 1.5, Period: 4, Min: 20, Max: 20000}); got != want {
		t.Errorf("a.lp: %+v, want %+v", got, want)
	}
	if got, want := voices["b"].PanLFO, (synth.LFO{Shape: "triangle", Depth: 0.5, Period: 1, Min: -1, Max: 1}); got != want {
		t.Errorf("b.pan: %+v, want %+v", got, want)
	}
	if got := voices["b"].VolLFO; got.Shape != "sine" || got.Depth != 0.3 || got.Period != 2 {
		t.Errorf("b.vol: %+v, want the second line", got)
	}
	if got := voices["c"].CutoffLFO; got.Period != 0 {
		t.Errorf("c.lp: %+v, want none", got)
	}
	if len(s.LFOs) != 3 {
		t.Errorf("%d lfo lines, want 3", len(s.LFOs))
	}
}

func TestLFOInALibrary(t *testing.T) {
	files := map[string]string{
		"brano.mus": "use suoni as s\n",
		"suoni.mus": voice("a") + "lfo a.lp 1 every 8\n",
	}
	s, err := Load("brano.mus", memory(files), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.LFOs) != 1 || s.LFOs[0].Voice != "s.a" {
		t.Errorf("lfos: %+v", s.LFOs)
	}
}

func TestLFOErrors(t *testing.T) {
	v := "voice v saw adsr 0 0 1 0\n"
	tests := []struct {
		input string
		want  string
	}{
		{v + "lfo v.vol 0.5", "test.mus:2: usage: lfo VOICE.PARAM DEPTH every N"},
		{v + "lfo v.vol 0.5 over 4", "test.mus:2: usage: lfo VOICE.PARAM DEPTH every N"},
		{v + "lfo vol 0.5 every 4", "test.mus:2: usage: lfo VOICE.PARAM DEPTH every N"},
		{v + "lfo w.vol 0.5 every 4", `test.mus:2: voice "w" not defined`},
		{v + "lfo v.glide 0.5 every 4", `test.mus:2: parameter "glide" cannot be moved by an lfo`},
		{v + "lfo v.lp 1 every 4", `test.mus:2: voice "v" has no lp`},
		{v + "lfo v.vol -1 every 4", "test.mus:2: lfo depth cannot be negative"},
		{"voice v saw adsr 0 0 1 0 lp 300\nlfo v.lp 12 every 4", "test.mus:2: lfo depth on lp is in octaves: at most 10"},
		{v + "lfo v.vol 0.5 every 0", `test.mus:2: invalid number of steps "0"`},
		{v + "lfo v.vol 0.5 every 4 noise", `test.mus:2: unknown lfo shape "noise"`},
		{v + "section s\n  lfo v.vol 0.5 every 4\nend", "test.mus:3: lfo not allowed inside a section"},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}
}
