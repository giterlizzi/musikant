package synth

import "math"

// The formant filter makes a voice "say" a vowel: three band-pass filters
// in parallel, one for each formant, the resonances of the vocal tract
// that tell one vowel from another.

// Vowels are numbered along the path from the back of the mouth to the
// front: a ramp from u to i passes through o, a and e, as the tongue does.
// 0 means no formant filter.
var Vowels = map[string]float64{"u": 1, "o": 2, "a": 3, "e": 4, "i": 5}

type formant struct {
	freq, width, gain float64 // Hz, Hz, linear
}

// vowelFormants are the first three formants of a low male voice, from
// the classic tables of vowel acoustics, in the order of Vowels.
var vowelFormants = [][3]formant{
	{{350, 40, 1}, {600, 80, db(-20)}, {2400, 100, db(-32)}},  // u
	{{400, 40, 1}, {750, 80, db(-11)}, {2400, 100, db(-21)}},  // o
	{{600, 60, 1}, {1040, 70, db(-7)}, {2250, 110, db(-9)}},   // a
	{{400, 40, 1}, {1620, 80, db(-12)}, {2400, 100, db(-9)}},  // e
	{{250, 60, 1}, {1750, 90, db(-30)}, {2600, 100, db(-16)}}, // i
}

// The tables give the bandwidths of a sung voice. A synth tone through
// bands that narrow changes level by 20 dB from one note to another,
// according to whether a harmonic falls in the band: three times wider
// they still sound as vowels, and the change is near 12 dB.
const widthScale = 3

// formantGain brings a saw through the filter back to about the level it
// had without (measured over c2..c5, median 0.37), a little below so the
// notes that hit a formant do not stand out too much.
const formantGain = 2

func db(x float64) float64 { return math.Pow(10, x/20) }

// formantsAt gives the formants of a vowel number, between two vowels when
// it is not a whole number.
func formantsAt(vowel float64) [3]formant {
	vowel = min(max(vowel, 1), float64(len(vowelFormants)))
	i := min(int(vowel), len(vowelFormants)-1) // the vowel before, from 1
	frac := vowel - float64(i)
	a, b := vowelFormants[i-1], vowelFormants[i]
	var out [3]formant
	for k := range out {
		out[k] = formant{
			freq:  a[k].freq + (b[k].freq-a[k].freq)*frac,
			width: a[k].width + (b[k].width-a[k].width)*frac,
			gain:  a[k].gain + (b[k].gain-a[k].gain)*frac,
		}
	}
	return out
}

// formantFilter is the formant filter of a voice.
type formantFilter struct {
	v       Voice
	rate    float64
	filters [3]svf
}

func (s *formantFilter) process(bus []float64, start int) {
	r := s.rate
	for i, x := range bus {
		fs := formantsAt(value(s.v.Vowel, s.v.VowelAuto, s.v.VowelLFO, float64(start+i)/r, false))
		y := 0.0
		for k, f := range fs {
			low, high := s.filters[k].process(x, f.freq, f.freq/(f.width*widthScale), r)
			y += (x - low - high) * f.gain // the band-pass, 1 at its peak
		}
		bus[i] = y * formantGain
	}
}
