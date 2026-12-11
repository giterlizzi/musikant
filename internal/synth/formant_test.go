package synth

import (
	"math"
	"testing"
)

// formantResponse is the level of a sine at freq through the formants of
// a vowel number.
func formantResponse(vowel, freq float64) float64 {
	bus := make([]float64, testRate/4)
	for i := range bus {
		bus[i] = math.Sin(2 * math.Pi * freq * float64(i) / testRate)
	}
	formants(bus, Voice{Vowel: vowel}, testRate)
	return rms(bus[testRate/8:])
}

func TestFormantPeaks(t *testing.T) {
	// The loudest frequency below 1200 Hz is the first formant.
	for name, want := range map[string]float64{"u": 350, "o": 400, "a": 600, "e": 400, "i": 250} {
		best, loudest := 0.0, 0.0
		for f := 150.0; f <= 1200; f += 25 {
			if r := formantResponse(Vowels[name], f); r > loudest {
				best, loudest = f, r
			}
		}
		if math.Abs(best-want) > 50 {
			t.Errorf("%s: loudest at %v Hz, want near %v", name, best, want)
		}
	}
}

func TestFormantsBetweenVowels(t *testing.T) {
	a, e := formantsAt(Vowels["a"]), formantsAt(Vowels["e"])
	mid := formantsAt((Vowels["a"] + Vowels["e"]) / 2)
	for k := range mid {
		if want := (a[k].freq + e[k].freq) / 2; math.Abs(mid[k].freq-want) > 1e-9 {
			t.Errorf("formant %d halfway from a to e at %v Hz, want %v", k+1, mid[k].freq, want)
		}
	}
	// Outside the vowels the filter stays at the last one.
	if formantsAt(9) != formantsAt(Vowels["i"]) || formantsAt(0.5) != formantsAt(Vowels["u"]) {
		t.Error("vowel numbers outside u..i must stay on u or i")
	}
}

func TestFormantRampIsBounded(t *testing.T) {
	// A saw sweeping from u to i stays finite and within a sane level.
	v := Voice{Wave: "saw", Sustain: 1, Vowel: Vowels["u"],
		VowelAuto: []Ramp{{Start: 0, End: 1, From: Vowels["u"], To: Vowels["i"]}}}
	for _, note := range []int{36, 48, 60, 72} {
		bus := make([]float64, testRate)
		renderNote(bus, Event{Note: note, Dur: 1, Velocity: 1}, v, testRate)
		formants(bus, v, testRate)
		for i, x := range bus {
			if math.IsNaN(x) || math.Abs(x) > 2.5 {
				t.Fatalf("note %d, sample %d = %v", note, i, x)
			}
		}
	}
}
