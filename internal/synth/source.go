package synth

import (
	"math"
	"math/rand/v2"
)

// Hit is the note of an "x" step: the drum plays its default pitch.
const Hit = -1

// defaultNote is the pitch of each drum when struck with "x".
var defaultNote = map[string]int{
	"kick":  33, // a1, 55 Hz
	"snare": 54, // f#3, 185 Hz
	"hihat": 93, // a6, 1760 Hz: high-pass at 4x, about 7 kHz
	"noise": 69, // white noise has no pitch: every note sounds the same
}

const (
	kickDrop      = 0.04 // seconds for the kick pitch to fall by a factor e
	hihatCutoff   = 4    // hi-hat high-pass cutoff, as a multiple of the note
	hihatGain     = 0.5  // filtered noise peaks above 1 otherwise
	snareNoiseMix = 0.5  // share of noise in the snare, the rest is tone
)

// shapes are the periodic waveforms: phase 0..1 to a value in -1..1, for
// an oscillator whose phase moves by step at each sample (0: the naive
// shape, as drawn).
var shapes = map[string]func(phase, step float64) float64{
	"saw":      saw,
	"sine":     sine,
	"square":   square,
	"triangle": triangle,
}

// IsWave reports whether wave is a known waveform.
func IsWave(wave string) bool {
	return IsPeriodic(wave) || IsDrum(wave)
}

// IsPeriodic reports whether wave is a pitched periodic waveform, the kind
// an instrument's partials are made of.
func IsPeriodic(wave string) bool {
	_, ok := shapes[wave]
	return ok
}

// IsDrum reports whether wave is a percussion sound, which accepts Hit.
func IsDrum(wave string) bool {
	_, ok := defaultNote[wave]
	return ok
}

func noteFreq(note int) float64 {
	return 440 * math.Pow(2, float64(note-69)/12)
}

// newSource returns the sample generator of one note: each call gives the
// next sample. seed only matters for the sounds made of noise.
func newSource(wave string, note int, rate float64, seed uint64) func() float64 {
	if note == Hit {
		note = defaultNote[wave]
	}
	return waveSource(wave, noteFreq(note), rate, seed)
}

// waveSource is newSource with the frequency already known.
func waveSource(wave string, freq, rate float64, seed uint64) func() float64 {
	switch wave {
	case "kick":
		return kick(freq, rate)
	case "snare":
		return snare(freq, rate, seed)
	case "hihat":
		return hihat(freq, rate, seed)
	case "noise":
		return whiteNoise(seed)
	default:
		return periodic(shapes[wave], freq, rate)
	}
}

// periodic plays a waveform shape at freq.
func periodic(shape func(phase, step float64) float64, freq, rate float64) func() float64 {
	phase := 0.0
	return func() float64 {
		x := shape(phase, freq/rate)
		phase = advance(phase, freq/rate)
		return x
	}
}

// kick is a sine that starts two octaves up and falls to freq.
func kick(freq, rate float64) func() float64 {
	phase, t := 0.0, 0.0
	return func() float64 {
		x := math.Sin(2 * math.Pi * phase)
		f := freq * (1 + 3*math.Exp(-t/kickDrop))
		phase = advance(phase, f/rate)
		t += 1 / rate
		return x
	}
}

// snare mixes a sine with white noise.
func snare(freq, rate float64, seed uint64) func() float64 {
	noise := whiteNoise(seed)
	phase := 0.0
	return func() float64 {
		tone := math.Sin(2 * math.Pi * phase)
		phase = advance(phase, freq/rate)
		return (1-snareNoiseMix)*tone + snareNoiseMix*noise()
	}
}

// hihat is white noise through a high-pass filter.
func hihat(freq, rate float64, seed uint64) func() float64 {
	noise := whiteNoise(seed)
	var f svf
	return func() float64 {
		_, high := f.process(noise(), hihatCutoff*freq, DefaultQ, rate)
		return hihatGain * high
	}
}

// whiteNoise is uniform noise in -1..1, the same sequence for the same seed.
func whiteNoise(seed uint64) func() float64 {
	r := rand.New(rand.NewPCG(seed, 0))
	return func() float64 {
		return 2*r.Float64() - 1
	}
}

// advance moves a phase in 0..1 forward by step, wrapping around.
func advance(phase, step float64) float64 {
	phase += step
	return phase - math.Floor(phase)
}

// saw goes from -1 to 1 in a period, then jumps back.
func saw(phase, step float64) float64 {
	return 2*phase - 1 - blep(phase, step)
}

func sine(phase, _ float64) float64 {
	return math.Sin(2 * math.Pi * phase)
}

func square(phase, step float64) float64 {
	return pulse(phase, 0.5, step)
}

// pulse is a square wave high for a share width of the period. Its mean
// is taken away, as the coupling of an analog synth does: without, a
// narrow pulse would carry a constant offset.
func pulse(phase, width, step float64) float64 {
	x := -1.0
	if phase < width {
		x = 1
	}
	x += blep(phase, step) - blep(advance(phase, 1-width), step)
	return x - (2*width - 1)
}

// triangle goes from -1 up to 1 at half period and back. It has no jumps,
// and its harmonics fall fast: it needs no blep.
func triangle(phase, _ float64) float64 {
	return 1 - 4*math.Abs(phase-0.5)
}

// blep smooths a jump of the waveform from 1 to -1 at phase 0: drawn as
// it is, a jump has harmonics up to infinity, which fold back below
// Nyquist as notes out of tune (aliasing). PolyBLEP (Välimäki, 2007)
// spreads the jump over the sample before it and the one after: cheap,
// and the folding falls by tens of dB.
func blep(phase, step float64) float64 {
	switch {
	case phase < step:
		t := phase / step
		return t + t - t*t - 1
	case phase > 1-step:
		t := (phase - 1) / step
		return t*t + t + t + 1
	}
	return 0
}
