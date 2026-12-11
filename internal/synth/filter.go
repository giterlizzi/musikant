package synth

import "math"

// DefaultQ is the resonance of a filter declared without q: no peak.
const DefaultQ = math.Sqrt2 / 2

// svf is a 12 dB/octave state variable filter in the TPT form
// (Zavalishin, Simper). It stays stable when cutoff and Q change at every
// sample, which is what automation does.
type svf struct {
	ic1, ic2 float64

	// The coefficients of the last cutoff and q: they cost a tan(), and
	// they change only when the filter moves.
	cutoff, q, rate float64
	k, a1, a2, a3   float64
}

// lowpass filters one sample.
func (f *svf) lowpass(x, cutoff, q, rate float64) float64 {
	low, _ := f.process(x, cutoff, q, rate)
	return low
}

// process filters one sample and returns the low-pass and high-pass outputs.
func (f *svf) process(x, cutoff, q, rate float64) (low, high float64) {
	if cutoff != f.cutoff || q != f.q || rate != f.rate {
		f.cutoff, f.q, f.rate = cutoff, q, rate
		// tan() blows up at Nyquist: stay safely below it.
		g := math.Tan(math.Pi * min(cutoff, 0.45*rate) / rate)
		f.k = 1 / q
		f.a1 = 1 / (1 + g*(g+f.k))
		f.a2 = g * f.a1
		f.a3 = g * f.a2
	}

	v3 := x - f.ic2
	v1 := f.a1*f.ic1 + f.a2*v3
	v2 := f.ic2 + f.a2*f.ic1 + f.a3*v3
	f.ic1 = flush(2*v1 - f.ic1)
	f.ic2 = flush(2*v2 - f.ic2)
	return v2, x - f.k*v1 - v2
}

// controlFrames is how often the automation of a voice's filters (auto,
// lfo) and the sweep of the phaser are worked out again: every 16 frames,
// 0.36 ms at 44100 Hz, as the control rate of the digital synths. Each time
// costs an exp and a tan; in between the value holds. They move slowly, and
// the difference is below -88 dB. The points are counted from the start of
// the song, so the bytes do not depend on the size of the blocks.
const controlFrames = 16

// controlPoint is the last control frame at or before frame n.
func controlPoint(n int) int { return n - n%controlFrames }

// lowpass is the low-pass of a voice: one svf, 12 dB/octave, or two in a
// row, 24 dB/octave, as the ladder filters of the analog synths.
type lowpass struct {
	a, b svf
}

// The q of the two stages of a 4-pole Butterworth: together they are flat
// up to the cutoff. The resonance asked for goes on the second.
const (
	butterworth1 = 0.5412
	butterworth2 = 1.3066
)

// run filters one sample; slope is that of the voice.
func (f *lowpass) run(x, cutoff, q float64, slope int, rate float64) float64 {
	if slope != 24 {
		return f.a.lowpass(x, cutoff, q, rate)
	}
	x = f.a.lowpass(x, cutoff, butterworth1, rate)
	return f.b.lowpass(x, cutoff, q*butterworth2/DefaultQ, rate)
}

// Ramp moves a parameter from From to To between Start and End (seconds).
// End may be +Inf, with From equal to To, to hold a value to the end.
type Ramp struct {
	Start, End float64
	From, To   float64
}

// value gives a parameter at time t: inside a ramp it follows the ramp,
// elsewhere it is base; then the LFO moves it. Ramps must be sorted and must not overlap.
// Exponential interpolation suits frequencies, which the ear hears on a
// log scale; it needs From and To above zero.
func value(base float64, ramps []Ramp, lfo LFO, t float64, exponential bool) float64 {
	return lfo.apply(ramped(base, ramps, t, exponential), t, exponential)
}

// ramped is value without the LFO.
func ramped(base float64, ramps []Ramp, t float64, exponential bool) float64 {
	for _, r := range ramps {
		if t < r.Start {
			break
		}
		if t < r.End {
			frac := (t - r.Start) / (r.End - r.Start)
			if exponential {
				return r.From * math.Pow(r.To/r.From, frac)
			}
			return r.From + (r.To-r.From)*frac
		}
	}
	return base
}

// LFO moves a parameter around its value, in cycles of Period seconds
// counted from the start of the song, with the shape of a waveform (sine,
// triangle, saw, square). Depth is how far: octaves for a frequency, the
// unit of the parameter otherwise. The result stays within Min and Max.
// Period 0: none.
type LFO struct {
	Shape         string
	Depth, Period float64
	Min, Max      float64
}

// lfoEdge is how long, in seconds, a jump of the LFO lasts.
const lfoEdge = 0.003

func (l LFO) apply(x, t float64, exponential bool) float64 {
	if l.Period == 0 {
		return x
	}
	phase := t / l.Period
	// The jumps of square and saw are smoothed over lfoEdge, as the
	// oscillators smooth theirs: a jump in a sound is a click.
	m := l.Depth * shapes[l.Shape](phase-math.Floor(phase), min(0.5, lfoEdge/l.Period))
	if exponential {
		x *= math.Exp2(m)
	} else {
		x += m
	}
	return max(l.Min, min(l.Max, x))
}

// flush turns a state that has decayed to nothing into zero. In silence a
// filter's state keeps shrinking towards the smallest numbers a float can
// hold (denormals), and arithmetic on those is many times slower. Below
// 1e-30 a state is 600 dB under full scale: it can never be heard.
func flush(x float64) float64 {
	if math.Abs(x) < 1e-30 {
		return 0
	}
	return x
}
