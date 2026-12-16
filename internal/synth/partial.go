package synth

import "math"

// Partial is one oscillator of an instrument.
type Partial struct {
	Wave   string  // a periodic waveform
	Ratio  float64 // frequency as a multiple of the note's
	Detune float64 // cents, added on top of Ratio
	Gain   float64 // relative: the partials of a voice are scaled to sum 1
	Decay  float64 // seconds to fall by a factor e, on top of the ADSR; 0 = none

	// FM: a sine at FMRatio times the partial's frequency (0 means 1)
	// moves its phase by up to FM radians (the modulation index), falling
	// by a factor e in FMDecay seconds (0: it stays). FM 0: none.
	FM, FMRatio, FMDecay float64
}

// noteSource returns the sample generator of one note of v.
func (v Voice) noteSource(note int, rate float64, seed uint64) func() float64 {
	if len(v.Partials) == 0 && !v.pulsed() && v.VibratoRate == 0 {
		return newSource(v.Wave, note, rate, seed)
	}
	return v.partials(noteFreq(note), rate)
}

// parts are the partials of v: a voice without them is one partial.
func (v Voice) parts() []Partial {
	if len(v.Partials) == 0 {
		return []Partial{{Wave: v.Wave, Ratio: 1, Gain: 1}}
	}
	return v.Partials
}

// partials sums the partials of an instrument playing freq.
func (v Voice) partials(freq, rate float64) func() float64 {
	ps := v.parts()
	total := 0.0
	for _, p := range ps {
		total += math.Abs(p.Gain)
	}

	oscs := make([]*osc, len(ps))
	freqs := make([]float64, len(ps))
	levels := make([]float64, len(ps)) // current amplitude of each partial
	falls := make([]float64, len(ps))  // per-sample decay factor
	for i, p := range ps {
		f := freq * p.Ratio * math.Pow(2, p.Detune/1200)
		oscs[i], freqs[i] = v.newOsc(p, rate), f
		levels[i] = p.Gain / total
		if f >= rate/2 {
			levels[i] = 0 // above Nyquist it would fold back as a wrong note
		}
		falls[i] = 1
		if p.Decay > 0 {
			falls[i] = math.Exp(-1 / (p.Decay * rate))
		}
	}

	t := 0.0
	return func() float64 {
		x, bend := 0.0, 1.0
		if v.VibratoRate != 0 { // without vibrato the bend is 1: skip the exp
			bend = math.Exp2(v.vibrato(t) / 12)
		}
		for i, o := range oscs {
			x += o.next(freqs[i]*bend, t, rate) * levels[i]
			levels[i] *= falls[i]
		}
		t += 1 / rate
		return x
	}
}

// osc is the oscillator of a partial: a waveform, or a pulse whose width
// moves, with its phase moved by an FM modulator if it has one.
type osc struct {
	shape func(phase, step float64) float64
	width func(t float64) float64 // for a pulse; nil otherwise
	phase float64
	mod   *fmOperator // nil: no FM
}

func (v Voice) newOsc(p Partial, rate float64) *osc {
	o := &osc{shape: shapes[p.Wave]}
	if p.Wave == "square" && v.pulsed() {
		o.width = v.width
	}
	if p.FM != 0 {
		ratio := p.FMRatio
		if ratio == 0 {
			ratio = 1
		}
		o.mod = &fmOperator{ratio: ratio, peak: p.FM, index: p.FM, fall: 1}
		if p.FMDecay > 0 {
			o.mod.fall = math.Exp(-1 / (p.FMDecay * rate))
		}
	}
	return o
}

// next gives the sample of the oscillator playing freq, t seconds after
// the start of the note, and moves on.
func (o *osc) next(freq, t, rate float64) float64 {
	phase := o.phase
	if o.mod != nil {
		phase = advance(phase, o.mod.next(freq, rate))
	}
	var x float64
	if o.width != nil {
		x = pulse(phase, o.width(t), freq/rate)
	} else {
		x = o.shape(phase, freq/rate)
	}
	o.phase = advance(o.phase, freq/rate)
	return x
}

// fmOperator is the second operator of an FM pair: a sine that moves the
// phase of the oscillator.
type fmOperator struct {
	ratio, phase float64
	peak, index  float64 // the modulation index: at the start, and now
	fall         float64 // per-sample decay factor of the index
}

// next gives the phase offset, in cycles, for the oscillator at freq.
func (m *fmOperator) next(freq, rate float64) float64 {
	offset := m.index * math.Sin(2*math.Pi*m.phase) / (2 * math.Pi)
	m.phase = advance(m.phase, freq*m.ratio/rate)
	m.index *= m.fall
	return offset
}

// strike starts the index again, for a new note.
func (m *fmOperator) strike() { m.index = m.peak }

// vibrato is how far the vibrato moves the pitch t seconds after the start
// of a note, in semitones.
func (v *Voice) vibrato(t float64) float64 {
	if v.VibratoRate == 0 {
		return 0
	}
	depth := v.VibratoDepth / 100
	if t < v.VibratoDelay {
		depth *= t / v.VibratoDelay
	}
	return depth * math.Sin(2*math.Pi*v.VibratoRate*t)
}

// pulsed reports whether the square waves of v have a pulse width of
// their own.
func (v *Voice) pulsed() bool { return v.PW != 0 || v.PWMRate != 0 }

// width is the pulse width t seconds after the start of the note: PW,
// moved by an LFO that starts with the note.
func (v *Voice) width(t float64) float64 {
	w := v.PW
	if w == 0 {
		w = 0.5
	}
	w += v.PWMDepth * math.Sin(2*math.Pi*v.PWMRate*t)
	return max(minWidth, min(1-minWidth, w))
}

// minWidth keeps a pulse from vanishing at the edges of the LFO.
const minWidth = 0.02
