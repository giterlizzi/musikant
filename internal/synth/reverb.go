package synth

import "math"

// Reverb is the room shared by all voices: each voice sends part of its
// sound into it (Voice.Send), and it answers in stereo.
type Reverb struct {
	Size float64 // 0..1: how long the room rings
	Damp float64 // 0..1: how quickly the high frequencies die
}

// DefaultReverb is the room of a song that does not describe one.
var DefaultReverb = Reverb{Size: 0.7, Damp: 0.5}

// The reverb is Freeverb (Jezar at Dreampoint, public domain): eight comb
// filters in parallel, then four allpass filters in series, per channel.
// The delays are in samples at 44100 Hz; the right channel is a little
// longer, so the two sides differ and the sound opens up.
var (
	combDelays    = []int{1116, 1188, 1277, 1356, 1422, 1491, 1557, 1617}
	allpassDelays = []int{556, 441, 341, 225}
)

const (
	stereoSpread = 23
	reverbInput  = 0.015 // Freeverb's fixed input gain
	// reverbOutput makes a voice with send 1 about as loud in the room as
	// dry, measured on sustained notes and on short ones.
	reverbOutput = 2.4
)

func (r Reverb) feedback() float64 { return 0.7 + 0.28*r.Size }

// tail is how long the room rings after its input stops: the time for the
// longest comb to fall by 60 dB.
func (r Reverb) tail() float64 {
	loops := math.Log(0.001) / math.Log(r.feedback())
	return min(maxTail, loops*float64(combDelays[len(combDelays)-1])/44100)
}

// process runs the room over its input, the sum of all sends, and
// returns the two channels.
// roomChannel is one channel of the reverb, with the state of its filters.
type roomChannel struct {
	combs          []comb
	allpasses      []allpassFilter
	feedback, damp float64
}

func (r Reverb) channel(rate, spread int) *roomChannel {
	scale := float64(rate) / 44100
	delay := func(n int) int { return max(1, int(math.Round(float64(n+spread)*scale))) }
	c := &roomChannel{
		combs:     make([]comb, len(combDelays)),
		allpasses: make([]allpassFilter, len(allpassDelays)),
		feedback:  r.feedback(),
		damp:      0.4 * r.Damp,
	}
	for i, n := range combDelays {
		c.combs[i].buf = make([]float64, delay(n))
	}
	for i, n := range allpassDelays {
		c.allpasses[i].buf = make([]float64, delay(n))
	}
	return c
}

// add adds the answer of the room to in to out.
func (c *roomChannel) add(in, out []float64) {
	for i, x := range in {
		x *= reverbInput
		y := 0.0
		for k := range c.combs {
			y += c.combs[k].process(x, c.feedback, c.damp)
		}
		for k := range c.allpasses {
			y = c.allpasses[k].process(y)
		}
		out[i] += reverbOutput * y
	}
}

// comb is a delay line fed back into itself through a low-pass: each pass
// round the loop is quieter and darker, like a sound bouncing in a room.
type comb struct {
	buf   []float64
	i     int
	store float64 // the low-pass state
}

func (c *comb) process(x, feedback, damp float64) float64 {
	y := c.buf[c.i]
	c.store = y*(1-damp) + c.store*damp
	c.buf[c.i] = x + c.store*feedback
	if c.i++; c.i == len(c.buf) { // not %: a division per sample costs
		c.i = 0
	}
	return y
}

// allpassFilter smears the echoes of the combs into a smooth tail.
type allpassFilter struct {
	buf []float64
	i   int
}

func (a *allpassFilter) process(x float64) float64 {
	b := a.buf[a.i]
	a.buf[a.i] = x + 0.5*b
	if a.i++; a.i == len(a.buf) {
		a.i = 0
	}
	return b - x
}
