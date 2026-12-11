package synth

import (
	"math"
	"slices"
	"testing"
)

// samples takes n samples from a fresh source.
func samples(wave string, note int, seed uint64, n int) []float64 {
	next := newSource(wave, note, testRate, seed)
	out := make([]float64, n)
	for i := range out {
		out[i] = next()
	}
	return out
}

func TestSourcesInRange(t *testing.T) {
	for _, wave := range []string{"saw", "sine", "square", "triangle", "kick", "snare", "hihat", "noise"} {
		for _, note := range []int{Hit, 12, 60, 120} {
			if note == Hit && !IsDrum(wave) {
				continue
			}
			for i, x := range samples(wave, note, 1, testRate) {
				if math.IsNaN(x) || math.Abs(x) > 1 {
					t.Fatalf("%s note %d: sample %d = %v", wave, note, i, x)
				}
			}
		}
	}
}

// crossings counts the sign changes in xs.
func crossings(xs []float64) int {
	n := 0
	for i := 1; i < len(xs); i++ {
		if (xs[i-1] < 0) != (xs[i] < 0) {
			n++
		}
	}
	return n
}

func TestKickFallsInPitch(t *testing.T) {
	x := samples("kick", Hit, 0, testRate/2)
	window := testRate / 25 // 40 ms
	early := crossings(x[:window])
	late := crossings(x[len(x)-window:])
	if early < 2*late {
		t.Errorf("zero crossings early = %d, late = %d: want the pitch to fall", early, late)
	}
	// After the drop the kick sits on its note: 55 Hz is 4.4 crossings in 40 ms.
	if late < 3 || late > 6 {
		t.Errorf("late zero crossings = %d, want about 4", late)
	}
}

// roughness is the mean step between samples over the mean level: high
// for bright sounds, low for dull ones.
func roughness(xs []float64) float64 {
	diff, level := 0.0, 0.0
	for i := 1; i < len(xs); i++ {
		diff += math.Abs(xs[i] - xs[i-1])
		level += math.Abs(xs[i])
	}
	return diff / level
}

func TestHihatIsBright(t *testing.T) {
	hh := roughness(samples("hihat", Hit, 0, testRate/10))
	kick := roughness(samples("kick", Hit, 0, testRate/10))
	if hh < 1 || kick > 0.1 {
		t.Errorf("roughness hi-hat = %.3f (want > 1), kick = %.3f (want < 0.1)", hh, kick)
	}
	low := roughness(samples("hihat", 69, 0, testRate/10)) // two octaves lower
	if low >= hh {
		t.Errorf("a lower note should make the hi-hat duller: %.3f >= %.3f", low, hh)
	}
}

func TestNoiseHasNoPitch(t *testing.T) {
	if !slices.Equal(samples("noise", 40, 7, 1000), samples("noise", 90, 7, 1000)) {
		t.Error("noise: two notes with the same seed sound different")
	}
	if !IsDrum("noise") || IsPeriodic("noise") {
		t.Error("noise accepts x like a drum and cannot be a partial")
	}
}

func TestNoiseSeed(t *testing.T) {
	for _, wave := range []string{"snare", "hihat", "noise"} {
		a := samples(wave, Hit, 1, 1000)
		if !slices.Equal(a, samples(wave, Hit, 1, 1000)) {
			t.Errorf("%s: same seed gives different noise", wave)
		}
		if slices.Equal(a, samples(wave, Hit, 2, 1000)) {
			t.Errorf("%s: different seeds give the same noise", wave)
		}
	}
}
