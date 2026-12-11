package score

import (
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

func TestAnalogOptions(t *testing.T) {
	input := "voice b square adsr 0 0 1 0 lp 300 slope 24 pw 0.3 pwm 0.5 0.2\n" +
		"instrument i\n  partial square\n  partial sine fm 2.5 fmratio 14 fmdecay 0.3\n  adsr 0 0 1 0\n" +
		"  pwm 1 0.1\n  slope 24\n  lp 800\nend\n" +
		"voice v saw adsr 0 0 1 0 lp 500\nset v slope 24\n" +
		"voice w saw adsr 0 0 1 0 vibrato 5 20 0.4 vol 0.5\nvoice z sine adsr 0 0 1 0 vibrato 6 10\n" +
		"instrument y\n  partial saw\n  adsr 0 0 1 0\n  vibrato 4 15\nend\nset z vibrato 3 8 1\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	b := s.Voices["b"]
	if b.Slope != 24 || b.PW != 0.3 || b.PWMRate != 0.5 || b.PWMDepth != 0.2 {
		t.Errorf("b: slope %d pw %v pwm %v %v", b.Slope, b.PW, b.PWMRate, b.PWMDepth)
	}
	i := s.Voices["i"]
	want := synth.Partial{Wave: "sine", Ratio: 1, Gain: 1, FM: 2.5, FMRatio: 14, FMDecay: 0.3}
	if i.Slope != 24 || i.PWMRate != 1 || i.Partials[1] != want {
		t.Errorf("i: slope %d pwm %v partial %+v", i.Slope, i.PWMRate, i.Partials[1])
	}
	if w := s.Voices["w"]; w.VibratoRate != 5 || w.VibratoDepth != 20 || w.VibratoDelay != 0.4 || w.Vol != 0.5 {
		t.Errorf("w: vibrato %v %v %v vol %v", w.VibratoRate, w.VibratoDepth, w.VibratoDelay, w.Vol)
	}
	if z := s.Voices["z"]; z.VibratoRate != 3 || z.VibratoDepth != 8 || z.VibratoDelay != 1 {
		t.Errorf("set z vibrato: %v %v %v", z.VibratoRate, z.VibratoDepth, z.VibratoDelay)
	}
	if y := s.Voices["y"]; y.VibratoRate != 4 || y.VibratoDepth != 15 {
		t.Errorf("y: vibrato %v %v", y.VibratoRate, y.VibratoDepth)
	}
	if s.Voices["v"].Slope != 24 {
		t.Error("set v slope 24 not applied")
	}
}

func TestAnalogErrors(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"voice v saw adsr 0 0 1 0 slope 24", "test.mus:1: slope without lp"},
		{"voice v saw adsr 0 0 1 0 lp 300 slope 18", "test.mus:1: slope must be 12 or 24"},
		{"voice v saw adsr 0 0 1 0 pw 0.3", "test.mus:1: pw and pwm need a square wave"},
		{"voice v square adsr 0 0 1 0 pw 1", "test.mus:1: pw must be between 0.05 and 0.95"},
		{"voice v square adsr 0 0 1 0 pwm 1", "test.mus:1: usage: pwm HZ DEPTH"},
		{"voice v square adsr 0 0 1 0 pwm 1 0.6", "test.mus:1: pwm depth must be between 0 and 0.45"},
		{"voice v square adsr 0 0 1 0 pwm 0 0.2", "test.mus:1: pwm rate must be between 0 and 50"},
		{"voice v saw adsr 0 0 1 0\nset v pw 0.3", "test.mus:2: pw and pwm need a square wave"},
		{"instrument i\n  partial sine fmratio 2\n", "test.mus:2: fmratio and fmdecay need fm"},
		{"instrument i\n  partial sine fm 30\n", "test.mus:2: fm must be at most 20"},
		{"instrument i\n  partial sine\n  adsr 0 0 1 0\n  pw 0.3\nend\n", `test.mus:5: instrument "i": pw and pwm need a square wave`},
		{"instrument i\n  partial sine\n  adsr 0 0 1 0\n  slope 24\nend\n", `test.mus:5: instrument "i": slope without lp`},
		{"slope 24\n", "test.mus:1: slope outside an instrument"},
		{"voice v kick adsr 0 0 1 0 vibrato 5 20", `test.mus:1: vibrato needs a pitched waveform, not "kick"`},
		{"voice v noise adsr 0 0 1 0\nset v vibrato 5 20", `test.mus:2: vibrato needs a pitched waveform, not "noise"`},
		{"voice v saw adsr 0 0 1 0 vibrato 5", "test.mus:1: usage: vibrato HZ CENTS [DELAY]"},
		{"voice v saw adsr 0 0 1 0 vibrato 30 10", "test.mus:1: vibrato rate must be between 0 and 20"},
		{"voice v saw adsr 0 0 1 0 vibrato 5 300", "test.mus:1: vibrato depth must be between 0 and 200"},
		{"voice v saw adsr 0 0 1 0 vibrato 5 20 -1", "test.mus:1: vibrato delay must be between 0 and 10"},
		{"instrument i\n  partial saw\n  vibrato 5\n", "test.mus:3: usage: vibrato HZ CENTS [DELAY]"},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}
}
