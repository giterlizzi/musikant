package synth

import (
	"math"
	"testing"
)

func TestEventBend(t *testing.T) {
	e := Event{Bend: 4, BendFrom: 1, BendTo: 2}
	for _, tt := range []struct{ t, want float64 }{
		{0, 0}, {1, 0}, {1.5, 2}, {2, 4}, {3, 4},
	} {
		if got := e.bend(tt.t); math.Abs(got-tt.want) > 1e-12 {
			t.Errorf("bend(%v) = %v, want %v", tt.t, got, tt.want)
		}
	}
	if got := (Event{}).bend(1); got != 0 {
		t.Errorf("no bend: %v, want 0", got)
	}
}

func TestRenderBend(t *testing.T) {
	// a4 held for a second, rising an octave between 0.25 and 0.5 s.
	e := Event{Note: 69, Dur: 1, Velocity: 1, Bend: 12, BendFrom: 0.25, BendTo: 0.5}
	for _, v := range []Voice{
		{Wave: "sine", Sustain: 1},
		{Partials: []Partial{{Wave: "sine", Ratio: 1, Gain: 1}}, Sustain: 1},
		{Wave: "sine", Sustain: 1, Glide: 0.01},
	} {
		bus := make([]float64, testRate)
		if v.Glide > 0 {
			renderMono(bus, []Event{e}, v, testRate)
		} else {
			renderNote(bus, e, v, testRate)
		}
		for _, w := range []struct{ from, to, min, max float64 }{
			{0.05, 0.25, 435, 445},
			{0.3, 0.45, 470, 860},
			{0.55, 0.95, 875, 885},
		} {
			if f := freqIn(bus, w.from, w.to); f < w.min || f > w.max {
				t.Errorf("%+v: %.2f-%.2f s at %.0f Hz, want between %v and %v", v, w.from, w.to, f, w.min, w.max)
			}
		}
	}
}
