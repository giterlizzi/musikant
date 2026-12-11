package synth

import (
	"math"
	"sort"
)

// The vocoder makes a voice (the carrier) speak with the words of a
// recording (the modulator). Both are split into the same bands; the
// level of each band of the recording, followed over time, becomes the
// volume of that band of the voice. The recording itself is never heard.

const (
	vocoderLow     = 100.0  // Hz, center of the lowest band
	vocoderHigh    = 8000.0 // Hz, center of the highest band
	vocoderAttack  = 0.005  // seconds for a band's level to rise
	vocoderRelease = 0.03   // seconds for it to fall
)

// vocoderGain brings the voice back to about its own level while the
// recording speaks, with 16 bands: a band lets through only its part of
// the voice, at the level of the recording in that band. More bands are
// narrower and let less through: measured, the level falls by about 2 dB
// each time the bands double, so the gain grows with bands^0.35.
const vocoderGain = 32

// vocoderStage replaces the carrier with the carrier spoken by e.Modulator,
// which starts again from the beginning at every time in e.Starts.
type vocoderStage struct {
	rate     float64
	mod      modulator
	freqs    []float64 // center of each band
	q        float64
	up, down float64 // how fast a band's level follows the recording
	fm, fc   []band  // the bands of the recording and of the carrier
	levels   []float64
	gain     float64
}

func newVocoder(e Effect, rate int) *vocoderStage {
	r := float64(rate)
	n := e.Bands
	ratio := math.Pow(vocoderHigh/vocoderLow, 1/float64(n-1)) // between neighbor bands
	s := &vocoderStage{
		rate:   r,
		mod:    newModulator(e, r),
		q:      math.Sqrt(ratio) / (ratio - 1), // bands that just touch
		up:     1 - math.Exp(-1/(vocoderAttack*r)),
		down:   1 - math.Exp(-1/(vocoderRelease*r)),
		fm:     make([]band, n),
		fc:     make([]band, n),
		levels: make([]float64, n),
		gain:   vocoderGain * math.Pow(float64(n)/16, 0.35),
	}
	for b := range n {
		s.freqs = append(s.freqs, vocoderLow*math.Pow(ratio, float64(b)))
	}
	return s
}

func (s *vocoderStage) process(bus []float64, start int) {
	for i, x := range bus {
		mod := s.mod.at(start + i)
		y := 0.0
		for b, freq := range s.freqs {
			m := math.Abs(s.fm[b].pass(mod, freq, s.q, s.rate))
			if m > s.levels[b] {
				s.levels[b] += s.up * (m - s.levels[b])
			} else {
				s.levels[b] += s.down * (m - s.levels[b])
			}
			y += s.fc[b].pass(x, freq, s.q, s.rate) * s.levels[b]
		}
		bus[i] = y * s.gain
	}
}

// band is a band-pass of the vocoder: two in a row, so that a band lets
// little through of its neighbors' frequencies.
type band struct {
	first, second svf
}

// pass filters one sample; the gain is 1 at the center.
func (b *band) pass(x, freq, q, rate float64) float64 {
	low, high := b.first.process(x, freq, q, rate)
	x = x - low - high
	low, high = b.second.process(x, freq, q, rate)
	return x - low - high
}

// modulator lays the recording on the timeline of the song: it starts at
// every time in Starts, cutting the one before, and is silent elsewhere.
// It is scaled to a peak of 1, so how loud the file was saved does not
// matter, and resampled to the rate of the song.
type modulator struct {
	samples []float64
	peak    float64
	firsts  []int   // the frame of each start
	step    float64 // file samples per song sample
}

func newModulator(e Effect, rate float64) modulator {
	peak := 0.0
	for _, x := range e.Modulator {
		peak = max(peak, math.Abs(x))
	}
	m := modulator{samples: e.Modulator, peak: peak, step: float64(e.ModRate) / rate}
	if peak == 0 {
		return m // silent: no starts
	}
	for _, start := range e.Starts {
		m.firsts = append(m.firsts, int(math.Round(start*rate)))
	}
	return m
}

// at gives the recording at frame n of the song.
func (m modulator) at(n int) float64 {
	// The last start at or before n: it lasts until the next one.
	k := sort.SearchInts(m.firsts, n+1) - 1
	if k < 0 {
		return 0
	}
	return at(m.samples, float64(n-m.firsts[k])*m.step) / m.peak
}
