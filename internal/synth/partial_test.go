package synth

import (
	"math"
	"slices"
	"testing"
)

// take runs a source for n samples.
func take(next func() float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = next()
	}
	return out
}

func TestPeriodicPitch(t *testing.T) {
	for _, wave := range []string{"sine", "square", "triangle"} {
		// 100 Hz for one second: 200 sign changes.
		got := crossings(take(waveSource(wave, 100, testRate, 0), testRate))
		if got < 198 || got > 202 {
			t.Errorf("%s at 100 Hz: %d zero crossings, want about 200", wave, got)
		}
	}
}

func TestShapes(t *testing.T) {
	tests := []struct {
		wave  string
		phase float64
		want  float64
	}{
		{"sine", 0.25, 1}, {"sine", 0.75, -1},
		{"square", 0.1, 1}, {"square", 0.6, -1},
		{"triangle", 0, -1}, {"triangle", 0.25, 0}, {"triangle", 0.5, 1}, {"triangle", 0.75, 0},
	}
	for _, tt := range tests {
		if got := shapes[tt.wave](tt.phase, 0); math.Abs(got-tt.want) > 1e-12 {
			t.Errorf("%s(%v) = %v, want %v", tt.wave, tt.phase, got, tt.want)
		}
	}
}

func TestOnePartialIsThePlainWave(t *testing.T) {
	plain := Voice{Wave: "saw"}.noteSource(57, testRate, 0)
	inst := Voice{Partials: []Partial{{Wave: "saw", Ratio: 1, Gain: 1}}}.noteSource(57, testRate, 0)
	if !slices.Equal(take(plain, 1000), take(inst, 1000)) {
		t.Error("a single partial at ratio 1 and gain 1 differs from the plain waveform")
	}
}

func TestPartialsNormalized(t *testing.T) {
	// Five loud partials, all in phase at the start: still within -1..1.
	var ps []Partial
	for i := 1; i <= 5; i++ {
		ps = append(ps, Partial{Wave: "square", Ratio: float64(i), Gain: 3})
	}
	for i, x := range take(Voice{Partials: ps}.partials(110, testRate), testRate) {
		if math.Abs(x) > 1+1e-12 {
			t.Fatalf("sample %d = %v, beyond 1", i, x)
		}
	}
}

func TestPartialFrequency(t *testing.T) {
	tests := []struct {
		name string
		p    Partial
		want int // zero crossings in one second at a base of 100 Hz
	}{
		{"ratio 1", Partial{Wave: "sine", Ratio: 1, Gain: 1}, 200},
		{"inharmonic ratio", Partial{Wave: "sine", Ratio: 2.76, Gain: 1}, 552},
		{"an octave of detune", Partial{Wave: "sine", Ratio: 1, Detune: 1200, Gain: 1}, 400},
		{"an octave down", Partial{Wave: "sine", Ratio: 1, Detune: -1200, Gain: 1}, 100},
	}
	for _, tt := range tests {
		got := crossings(take(partials([]Partial{tt.p}, 100, testRate), testRate))
		if got < tt.want-2 || got > tt.want+2 {
			t.Errorf("%s: %d zero crossings, want about %d", tt.name, got, tt.want)
		}
	}
}

func TestPartialDecay(t *testing.T) {
	ps := []Partial{{Wave: "sine", Ratio: 1, Gain: 1, Decay: 0.1}}
	x := take(partials(ps, 100, testRate), testRate)
	peak := func(xs []float64) float64 {
		m := 0.0
		for _, v := range xs {
			m = max(m, math.Abs(v))
		}
		return m
	}
	// After 0.1 s the amplitude is 1/e, after 0.3 s 1/e³.
	at := func(sec float64) float64 {
		i := int(sec * testRate)
		return peak(x[i : i+testRate/100]) // one period at 100 Hz
	}
	if got := at(0.1); math.Abs(got-math.Exp(-1)) > 0.01 {
		t.Errorf("amplitude at 0.1 s = %.3f, want %.3f", got, math.Exp(-1))
	}
	if got := at(0.3); math.Abs(got-math.Exp(-3)) > 0.01 {
		t.Errorf("amplitude at 0.3 s = %.3f, want %.3f", got, math.Exp(-3))
	}
}

func TestPartialAboveNyquistIsSilent(t *testing.T) {
	ps := []Partial{
		{Wave: "sine", Ratio: 1, Gain: 1},
		{Wave: "sine", Ratio: 300, Gain: 1}, // 30 kHz at 100 Hz
	}
	want := take(partials(ps[:1], 100, testRate), 1000)
	for i := range want {
		want[i] /= 2 // the silent partial still counts in the normalization
	}
	got := take(partials(ps, 100, testRate), 1000)
	for i := range got {
		if math.Abs(got[i]-want[i]) > 1e-12 {
			t.Fatalf("sample %d = %v, want %v", i, got[i], want[i])
		}
	}
}
