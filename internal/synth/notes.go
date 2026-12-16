package synth

import (
	"cmp"
	"math"
	"slices"
)

// polyPlayer plays the notes of a voice block by block; any number can
// sound together.
type polyPlayer struct {
	v       Voice
	rate    float64
	frames  int
	added   int     // how many notes it has had: the order of the next one
	pending []*note // not begun yet, by first frame
	playing []*note // by order: notes add up in the order of the events,
	// so that the sum, and the bytes, do not depend on the blocks
}

// note is a note of a polyPlayer.
type note struct {
	e          Event
	order      int // its place among the voice's events
	first, end int // frames
	n          int // the next frame to play
	osc        func(t float64) float64
	lp         lowpass // its own low-pass, for a voice with a filter envelope
}

func newPolyPlayer(events []Event, v Voice, rate float64, frames int) *polyPlayer {
	p := &polyPlayer{v: v, rate: rate, frames: frames}
	for i, e := range events {
		first := int(math.Round(e.Start * rate))
		end := min(frames, first+int(math.Ceil((e.Dur+v.Release)*rate)))
		p.pending = append(p.pending, &note{e: e, order: i, first: first, end: end, n: first})
	}
	slices.SortStableFunc(p.pending, func(a, b *note) int { return cmp.Compare(a.first, b.first) })
	p.added = len(events)
	return p
}

func (p *polyPlayer) add(e Event) {
	first := int(math.Round(e.Start * p.rate))
	end := min(p.frames, first+int(math.Ceil((e.Dur+p.v.Release)*p.rate)))
	p.pending = append(p.pending, &note{e: e, order: p.added, first: first, end: end, n: first})
	p.added++
}

func (p *polyPlayer) stopAt(frame int) float64 {
	p.pending = slices.DeleteFunc(p.pending, func(n *note) bool { return n.first >= frame })
	end := 0.0
	for _, n := range slices.Concat(p.playing, p.pending) {
		end = max(end, n.e.Start+n.e.Dur+p.v.Release)
	}
	return end
}

func (p *polyPlayer) release(pitch int, at float64) {
	var last *note
	for _, n := range slices.Concat(p.playing, p.pending) {
		if n.e.Note == pitch && n.e.Start+n.e.Dur > at && (last == nil || n.order > last.order) {
			last = n
		}
	}
	if last != nil {
		last.e.Dur = max(0, at-last.e.Start)
		last.end = min(p.frames, last.first+int(math.Ceil((last.e.Dur+p.v.Release)*p.rate)))
	}
}

// fill adds the notes to bus, whose first sample is frame start.
func (p *polyPlayer) fill(bus []float64, start int) {
	stop := start + len(bus)
	for len(p.pending) > 0 && p.pending[0].first < stop {
		n := p.pending[0]
		p.pending = p.pending[1:]
		n.osc = p.oscillator(n)
		i, _ := slices.BinarySearchFunc(p.playing, n.order, func(m *note, order int) int { return cmp.Compare(m.order, order) })
		p.playing = slices.Insert(p.playing, i, n)
	}
	for _, n := range p.playing {
		for ; n.n < n.end && n.n < stop; n.n++ {
			t := float64(n.n-n.first) / p.rate
			x := n.osc(t)
			if p.v.FilterOctaves != 0 {
				x = p.v.noteFilter(&n.lp, x, float64(n.n)/p.rate, p.v.FilterEnv.level(t, n.e.Dur), p.rate)
			}
			bus[n.n-start] += x * envelope(&p.v, t, n.e.Dur) * n.e.Velocity
		}
	}
	p.playing = slices.DeleteFunc(p.playing, func(n *note) bool { return n.n >= n.end })
}

// oscillator gives the samples of a note one after the other, t seconds
// from its start.
func (p *polyPlayer) oscillator(n *note) func(t float64) float64 {
	e := n.e
	if e.Bend != 0 {
		osc := newGlider(p.v, p.rate)
		osc.strike()
		return func(t float64) float64 {
			return osc.next(pitchFreq(float64(e.Note)+e.bend(t)+p.v.vibrato(t)), p.rate)
		}
	}
	// The seed comes from the position: every drum hit has its own noise,
	// and the same file still gives the same bytes.
	next := p.v.noteSource(e.Note, p.rate, uint64(n.first))
	return func(float64) float64 { return next() }
}

// noteFilter runs the low-pass of one note: at time now (seconds from the
// start of the song, for the automation) its filter envelope is at level,
// which moves the cutoff by FilterOctaves times level. It works out the
// cutoff at every sample, not at the control frames: a filter envelope can
// open in 2 ms, and a cutoff held for 16 frames changes its attack.
func (v *Voice) noteFilter(f *lowpass, x, now, level, rate float64) float64 {
	cutoff := value(v.Cutoff, v.CutoffAuto, v.CutoffLFO, now, true) * math.Exp2(v.FilterOctaves*level)
	q := value(v.Q, v.QAuto, v.QLFO, now, false)
	return f.run(x, cutoff, q, v.Slope, rate)
}
