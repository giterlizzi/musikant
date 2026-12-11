package synth

import (
	"math"
	"testing"
)

const testRate = 44100

// steadyPeak filters one second of a sine and returns the peak of the
// second half, after the filter has settled.
func steadyPeak(freq, cutoff, q float64) float64 {
	var f svf
	peak := 0.0
	for i := range testRate {
		x := math.Sin(2 * math.Pi * freq * float64(i) / testRate)
		y := f.lowpass(x, cutoff, q, testRate)
		if i > testRate/2 {
			peak = max(peak, math.Abs(y))
		}
	}
	return peak
}

func TestLowpass(t *testing.T) {
	tests := []struct {
		name     string
		freq, q  float64
		min, max float64
	}{
		{"passes a decade below cutoff", 100, DefaultQ, 0.98, 1.01},
		{"-3 dB at cutoff", 1000, DefaultQ, 0.69, 0.72},
		{"-40 dB a decade above cutoff", 10000, DefaultQ, 0.005, 0.015},
		{"resonance peaks at cutoff", 1000, 8, 7.5, 8.5},
	}
	for _, tt := range tests {
		got := steadyPeak(tt.freq, 1000, tt.q)
		if got < tt.min || got > tt.max {
			t.Errorf("%s: peak = %.4f, want between %v and %v", tt.name, got, tt.min, tt.max)
		}
	}
}

func TestLowpassDC(t *testing.T) {
	var f svf
	y := 0.0
	for range testRate {
		y = f.lowpass(1, 1000, DefaultQ, testRate)
	}
	if math.Abs(y-1) > 1e-9 {
		t.Errorf("DC output = %v, want 1", y)
	}
}

func TestLowpassExtremes(t *testing.T) {
	for _, p := range []struct{ cutoff, q float64 }{
		{1e-3, DefaultQ}, {1e9, DefaultQ}, {1000, 1e-6}, {1000, 1e6}, {1e9, 1e6},
	} {
		var f svf
		for i := range testRate {
			y := f.lowpass(math.Sin(float64(i)), p.cutoff, p.q, testRate)
			if math.IsNaN(y) || math.IsInf(y, 0) {
				t.Fatalf("cutoff=%v q=%v: sample %d = %v", p.cutoff, p.q, i, y)
			}
		}
	}
}

func TestValue(t *testing.T) {
	ramps := []Ramp{
		{Start: 0, End: 2, From: 100, To: 400},
		{Start: 2, End: 4, From: 400, To: 200},
	}
	tests := []struct {
		name        string
		ramps       []Ramp
		t           float64
		exponential bool
		want        float64
	}{
		{"no ramps gives base", nil, 1, false, 50},
		{"start of first ramp", ramps, 0, false, 100},
		{"linear half way", ramps, 1, false, 250},
		{"exponential half way", ramps, 1, true, 200},
		{"second ramp starts where first ends", ramps, 2, false, 400},
		{"linear in second ramp", ramps, 3, false, 300},
		{"after the last ramp gives base", ramps, 10, true, 50},
		{"before a later ramp gives base", []Ramp{{Start: 1, End: 2, From: 1, To: 2}}, 0.5, false, 50},
		{"between ramps gives base", []Ramp{{0, 1, 1, 2}, {2, 3, 3, 4}}, 1.5, false, 50},
		{"a hold to infinity", []Ramp{{0, 1, 1, 2}, {1, math.Inf(1), 2, 2}}, 1e6, true, 2},
	}
	for _, tt := range tests {
		got := ramped(50, tt.ramps, tt.t, tt.exponential)
		if math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

// highpassPeak runs one second of a sine through a voice's high-pass and
// returns the peak of the second half.
func highpassPeak(freq float64, v Voice) float64 {
	bus := make([]float64, testRate)
	for i := range bus {
		bus[i] = math.Sin(2 * math.Pi * freq * float64(i) / testRate)
	}
	highpass(bus, v, testRate)
	peak := 0.0
	for _, y := range bus[testRate/2:] {
		peak = max(peak, math.Abs(y))
	}
	return peak
}

func TestHighpass(t *testing.T) {
	v := Voice{HighCut: 1000}
	tests := []struct {
		name     string
		freq     float64
		min, max float64
	}{
		{"-40 dB a decade below cutoff", 100, 0.005, 0.015},
		{"-3 dB at cutoff", 1000, 0.69, 0.72},
		{"passes a decade above cutoff", 10000, 0.98, 1.02},
	}
	for _, tt := range tests {
		got := highpassPeak(tt.freq, v)
		if got < tt.min || got > tt.max {
			t.Errorf("%s: peak = %.4f, want between %v and %v", tt.name, got, tt.min, tt.max)
		}
	}

	// DC goes away.
	bus := make([]float64, testRate)
	for i := range bus {
		bus[i] = 1
	}
	highpass(bus, v, testRate)
	if y := bus[len(bus)-1]; math.Abs(y) > 1e-6 {
		t.Errorf("DC output = %v, want 0", y)
	}

	// Automation: from the start the cutoff is 10 kHz, so a 1 kHz tone is
	// cut, though the voice says 100 Hz.
	auto := Voice{HighCut: 100, HighCutAuto: []Ramp{{Start: 0, End: math.Inf(1), From: 10000, To: 10000}}}
	if got := highpassPeak(1000, auto); got > 0.02 {
		t.Errorf("automated high-pass: peak = %.4f, want below 0.02", got)
	}
}
