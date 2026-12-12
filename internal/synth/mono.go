package synth

import (
	"cmp"
	"math"
	"slices"
)

// A voice with Glide plays one note at a time on one oscillator that never
// stops: each note cuts the one before, the pitch slides to the new note
// in Glide seconds, and the envelope starts again from where it is.

// glider is an oscillator whose pitch can change at every sample: the
// voice's waveform, or the partials of an instrument.
type glider struct {
	oscs   []*osc
	mults  []float64 // frequency of each partial as a multiple of the note's
	gains  []float64 // normalized to sum 1
	falls  []float64 // per-sample decay factor of each partial
	levels []float64 // current amplitude of each partial
	t      float64   // seconds since it began, for the pulse width
}

func newGlider(v Voice, rate float64) *glider {
	ps := v.parts()
	total := 0.0
	for _, p := range ps {
		total += math.Abs(p.Gain)
	}
	g := &glider{levels: make([]float64, len(ps))}
	for _, p := range ps {
		g.oscs = append(g.oscs, v.newOsc(p, rate))
		g.mults = append(g.mults, p.Ratio*math.Pow(2, p.Detune/1200))
		g.gains = append(g.gains, p.Gain/total)
		fall := 1.0
		if p.Decay > 0 {
			fall = math.Exp(-1 / (p.Decay * rate))
		}
		g.falls = append(g.falls, fall)
	}
	return g
}

// strike starts a note: the partials and the FM indexes start again, the
// phases go on, so a note that cuts another does not click.
func (g *glider) strike() {
	copy(g.levels, g.gains)
	for _, o := range g.oscs {
		if o.mod != nil {
			o.mod.strike()
		}
	}
}

// next gives the next sample at freq, which may change at every sample.
func (g *glider) next(freq, rate float64) float64 {
	x := 0.0
	for i, o := range g.oscs {
		f := freq * g.mults[i]
		y := o.next(f, g.t, rate)
		if f < rate/2 { // above Nyquist a partial would fold back
			x += y * g.levels[i]
		}
		g.levels[i] *= g.falls[i]
	}
	g.t += 1 / rate
	return x
}

// monoPlayer plays the notes of a voice with Glide, block by block.
type monoPlayer struct {
	v      Voice
	rate   float64
	frames int     // the length of the song
	events []Event // by start
	osc    *glider
	level  float64 // the envelope, where the last note left it
	lp     lowpass // the low-pass, for a voice with a filter envelope
	flevel float64 // the filter envelope, where the last note left it
	pitch  float64 // the pitch in semitones, where the last note left it

	k                int  // the note playing, or the next one
	started          bool // whether note k has begun
	n, first, end    int  // the next frame of note k, its first, its end
	from, startLevel float64
	startFilter      float64 // the filter envelope when note k began
}

func newMonoPlayer(events []Event, v Voice, rate float64, frames int) *monoPlayer {
	events = slices.Clone(events)
	slices.SortStableFunc(events, func(a, b Event) int { return cmp.Compare(a.Start, b.Start) })
	return &monoPlayer{v: v, rate: rate, frames: frames, events: events, osc: newGlider(v, rate)}
}

func (m *monoPlayer) add(e Event) {
	m.events = append(m.events, e)
	if m.started && m.k == len(m.events)-2 {
		m.end = min(m.end, int(math.Round(e.Start*m.rate))) // it cuts the note playing
	}
}

func (m *monoPlayer) stopAt(frame int) float64 {
	keep := slices.IndexFunc(m.events, func(e Event) bool { return int(math.Round(e.Start*m.rate)) >= frame })
	if keep < 0 {
		keep = len(m.events)
	}
	m.events = m.events[:keep]
	if m.started && m.k == len(m.events)-1 {
		// The note that would have cut it is gone: it rings to its end.
		e := m.events[m.k]
		m.end = m.first + int(math.Ceil((e.Dur+m.v.Release)*m.rate))
	}
	end := 0.0
	for _, e := range m.events[min(m.k, len(m.events)):] {
		end = max(end, e.Start+e.Dur+m.v.Release)
	}
	return end
}

func (m *monoPlayer) release(note int, at float64) {
	for i := len(m.events) - 1; i >= 0; i-- {
		e := &m.events[i]
		if e.Note != note || e.Start+e.Dur <= at {
			continue
		}
		e.Dur = max(0, at-e.Start)
		if m.started && m.k == i {
			m.end = min(m.end, m.first+int(math.Ceil((e.Dur+m.v.Release)*m.rate)))
		}
		return
	}
}

// fill adds the notes to bus, whose first sample is frame start.
func (m *monoPlayer) fill(bus []float64, start int) {
	r, v := m.rate, m.v
	stop := start + len(bus)
	for m.k < len(m.events) {
		e := m.events[m.k]
		if !m.started {
			m.first = int(math.Round(e.Start * r))
			if m.first >= stop {
				return // it begins in a later block
			}
			m.end = m.first + int(math.Ceil((e.Dur+v.Release)*r))
			if m.k+1 < len(m.events) {
				m.end = min(m.end, int(math.Round(m.events[m.k+1].Start*r))) // the next note cuts this one
			}
			m.from, m.startLevel, m.startFilter = m.pitch, m.level, m.flevel
			if m.k == 0 {
				m.from = float64(e.Note) // the first note has nothing to slide from
			}
			m.osc.strike()
			m.n, m.started = m.first, true
		}
		for ; m.n < m.end && m.n < m.frames && m.n < stop; m.n++ {
			t := float64(m.n-m.first) / r
			m.pitch = float64(e.Note)
			if t < v.Glide {
				m.pitch = m.from + (float64(e.Note)-m.from)*t/v.Glide
			}
			m.pitch += e.bend(t)
			m.level = monoEnvelope(v, t, e.Dur, m.startLevel)
			x := m.osc.next(pitchFreq(m.pitch+v.vibrato(t)), r)
			if v.FilterOctaves != 0 {
				m.flevel = v.FilterEnv.legato(t, e.Dur, m.startFilter)
				x = v.noteFilter(&m.lp, x, float64(m.n)/r, m.flevel, r)
			}
			bus[m.n-start] += x * m.level * e.Velocity
		}
		if m.n < m.end && m.n < m.frames {
			return // the block is full, the note goes on in the next one
		}
		m.k++
		m.started = false
	}
}

// pitchFreq is noteFreq for a pitch between two notes.
func pitchFreq(pitch float64) float64 {
	return 440 * math.Pow(2, (pitch-69)/12)
}
