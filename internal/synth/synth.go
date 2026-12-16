// Package synth turns events into samples. It knows nothing about the
// syntax that produced the events.
package synth

import (
	"math"
)

// Event is the only contract between the musical side and the audio engine.
// Start and Dur are in seconds; Dur is the time the note is held, the
// release of the envelope comes after it.
type Event struct {
	Note     int // MIDI note number, 69 = A4 = 440 Hz
	Start    float64
	Dur      float64
	Velocity float64 // 0..1
	Voice    string

	// Bend moves the note by Bend semitones, linearly, between BendFrom
	// and BendTo seconds after its start; then it stays there, release
	// included. Bend 0: no bend.
	Bend             float64
	BendFrom, BendTo float64
}

// bend is how far the note has moved t seconds after its start.
func (e Event) bend(t float64) float64 {
	switch {
	case e.Bend == 0 || t <= e.BendFrom:
		return 0
	case t >= e.BendTo:
		return e.Bend
	}
	return e.Bend * (t - e.BendFrom) / (e.BendTo - e.BendFrom)
}

// Voice is a timbre: one waveform, or the partials of an instrument.
type Voice struct {
	Wave     string // used when there are no partials
	Partials []Partial
	Attack   float64 // seconds
	Decay    float64 // seconds
	Sustain  float64 // level 0..1
	Release  float64 // seconds

	Cutoff     float64 // low-pass cutoff in Hz, 0 = no filter
	Q          float64 // resonance, used only with a filter
	CutoffAuto []Ramp
	QAuto      []Ramp
	CutoffLFO  LFO
	QLFO       LFO

	HighCut     float64 // high-pass cutoff in Hz, 0 = none; no resonance
	HighCutAuto []Ramp
	HighCutLFO  LFO

	Vol     float64 // volume factor; 0 means not given, that is 1
	Pan     float64 // -1 left, 0 center, 1 right
	VolAuto []Ramp
	PanAuto []Ramp
	VolLFO  LFO
	PanLFO  LFO

	Effects []Effect // in order, after the filters

	Send     float64 // 0..1: how much of the voice goes into the reverb
	SendAuto []Ramp
	SendLFO  LFO

	Glide float64 // seconds; above 0 the voice plays one note at a time

	Vowel     float64 // formant filter, a number from Vowels; 0 = none
	VowelAuto []Ramp
	VowelLFO  LFO

	// FilterEnv moves the low-pass of every note: at its peak the cutoff
	// is FilterOctaves above Cutoff (below, if negative). 0 = none, and
	// the voice has one low-pass for all its notes.
	FilterEnv     ADSR
	FilterOctaves float64

	Slope int // of the low-pass, dB per octave: 12, or 24; 0 means 12

	// The pulse width of the square waves: PW (0 means 0.5, a square),
	// moved by PWMDepth by an LFO at PWMRate Hz that starts with the note.
	PW, PWMRate, PWMDepth float64

	// Vibrato moves the pitch by up to VibratoDepth cents, VibratoRate
	// times a second, from the start of each note; it grows from nothing
	// to full in VibratoDelay seconds. VibratoRate 0: none.
	VibratoRate, VibratoDepth, VibratoDelay float64

	// Channel, 1 to 16, makes it a MIDI voice: an instrument outside
	// plays its notes, and the stream leaves it silent. 0: oscillators.
	Channel int
	// Program is the General MIDI program, 1 to 128, of the instrument
	// that plays the voice in a MIDI file or outside; 0: none.
	Program int
}

// sends reports whether the voice ever reaches the reverb.
func (v Voice) sends() bool {
	return v.Send > 0 || v.SendAuto != nil || v.SendLFO.Period != 0
}

// tail is how long the voice's effects ring after its last note ends.
func (v Voice) tail() float64 {
	t := 0.0
	for _, e := range v.Effects {
		t += e.tail() // effects in a chain add up their tails
	}
	return t
}

// gain keeps a few overlapping notes inside the int16 range, with headroom
// for the peak a resonant filter adds.
const gain = 0.2

// Render mixes all events into stereo int16 samples at the given rate,
// interleaved: left, right, left... It is the whole of a Stream.
func Render(events []Event, voices map[string]Voice, room Reverb, rate int) ([]int16, error) {
	s, err := NewStream(events, voices, room, rate, 0)
	if err != nil {
		return nil, err
	}
	out := make([]int16, 2*s.Frames())
	for done := 0; done < len(out); {
		done += 2 * s.Next(out[done:min(len(out), done+2*BlockFrames)])
	}
	return out, nil
}

func toInt16(x float64) int16 {
	x = max(-1, min(1, x*gain))
	return int16(math.Round(x * math.MaxInt16))
}

// place adds a voice's bus to the two channels, with its volume and its
// position, and to the reverb input, following their automation. The send
// comes after the volume and before the pan.
func place(bus []float64, v Voice, rate, start int, left, right, sends []float64) {
	vol := v.Vol
	if vol == 0 {
		vol = 1
	}
	if vol == 1 && v.Pan == 0 && v.VolAuto == nil && v.PanAuto == nil && !v.sends() &&
		v.VolLFO.Period == 0 && v.PanLFO.Period == 0 {
		// The common case, and exactly the mono mix of before.
		for i, x := range bus {
			left[i] += x
			right[i] += x
		}
		return
	}
	if v.VolAuto == nil && v.PanAuto == nil && v.SendAuto == nil &&
		v.VolLFO.Period == 0 && v.PanLFO.Period == 0 && v.SendLFO.Period == 0 {
		// Nothing moves: the gains are the same for every sample, and
		// working them out once (a cosine and a sine) gives the same bytes.
		l, rr := panGains(v.Pan)
		for i, x := range bus {
			x *= vol
			left[i] += l * x
			right[i] += rr * x
			if sends != nil {
				sends[i] += v.Send * x
			}
		}
		return
	}
	r := float64(rate)
	for i, x := range bus {
		t := float64(start+i) / r
		x *= value(vol, v.VolAuto, v.VolLFO, t, false)
		l, rr := panGains(value(v.Pan, v.PanAuto, v.PanLFO, t, false))
		left[i] += l * x
		right[i] += rr * x
		if sends != nil {
			sends[i] += value(v.Send, v.SendAuto, v.SendLFO, t, false) * x
		}
	}
}

// panGains is a constant power pan law, scaled so that the center leaves
// both channels as they are: a voice keeps its loudness as it moves, and a
// voice at one side is 3 dB louder in that channel.
func panGains(pan float64) (left, right float64) {
	if pan == 0 {
		return 1, 1
	}
	angle := (pan + 1) * math.Pi / 4
	return math.Sqrt2 * math.Cos(angle), math.Sqrt2 * math.Sin(angle)
}

// filter runs the voice's low-pass over the whole bus, following the
// automation of cutoff and resonance.
type lowpassFilter struct {
	v    Voice
	rate float64
	f    lowpass
}

func (s *lowpassFilter) process(bus []float64, start int) {
	r := s.rate
	var cutoff, q float64
	for i, x := range bus {
		if n := start + i; i == 0 || n%controlFrames == 0 {
			t := float64(controlPoint(n)) / r
			cutoff = value(s.v.Cutoff, s.v.CutoffAuto, s.v.CutoffLFO, t, true)
			q = value(s.v.Q, s.v.QAuto, s.v.QLFO, t, false)
		}
		bus[i] = s.f.run(x, cutoff, q, s.v.Slope, r)
	}
}

// highpass runs the voice's high-pass over the whole bus, following its
// automation. It comes before the low-pass: together they make a band.
type highpassFilter struct {
	v    Voice
	rate float64
	f    svf
}

func (s *highpassFilter) process(bus []float64, start int) {
	r := s.rate
	var cutoff float64
	for i, x := range bus {
		if n := start + i; i == 0 || n%controlFrames == 0 {
			cutoff = value(s.v.HighCut, s.v.HighCutAuto, s.v.HighCutLFO, float64(controlPoint(n))/r, true)
		}
		_, bus[i] = s.f.process(x, cutoff, DefaultQ, r)
	}
}
