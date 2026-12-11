package synth

// The engine works block by block. These helpers run one stage over a
// whole buffer, as one block, for the tests of each stage.

func (e Effect) apply(bus []float64, rate int) { e.newStage(rate).process(bus, 0) }

func renderNote(bus []float64, e Event, v Voice, rate int) {
	newPolyPlayer([]Event{e}, v, float64(rate), len(bus)).fill(bus, 0)
}

func renderMono(bus []float64, events []Event, v Voice, rate int) {
	newMonoPlayer(events, v, float64(rate), len(bus)).fill(bus, 0)
}

func highpass(bus []float64, v Voice, rate int) {
	(&highpassFilter{v: v, rate: float64(rate)}).process(bus, 0)
}

func formants(bus []float64, v Voice, rate int) {
	(&formantFilter{v: v, rate: float64(rate)}).process(bus, 0)
}

func vocoder(bus []float64, e Effect, rate int) { newVocoder(e, rate).process(bus, 0) }

func modulation(e Effect, frames int, rate float64) []float64 {
	m := newModulator(e, rate)
	out := make([]float64, frames)
	for i := range out {
		out[i] = m.at(i)
	}
	return out
}

func (r Reverb) process(in []float64, rate int) (left, right []float64) {
	left, right = make([]float64, len(in)), make([]float64, len(in))
	r.channel(rate, 0).add(in, left)
	r.channel(rate, stereoSpread).add(in, right)
	return left, right
}

// partials plays partials as an instrument with no other options.
func partials(ps []Partial, freq, rate float64) func() float64 {
	return Voice{Partials: ps}.partials(freq, rate)
}
