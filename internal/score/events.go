package score

import (
	"math"
	"slices"

	"github.com/giterlizzi/musikant/internal/synth"
)

// stepDur is the length of a step (an eighth note) in seconds.
func (s *Score) stepDur() float64 {
	return 60 / s.Tempo / 2
}

// seconds converts ticks to seconds. It goes through steps so that a
// whole number of steps gives exactly the same time as before ticks existed.
func (s *Score) seconds(ticks int) float64 {
	return s.at(float64(ticks))
}

// at converts a time in ticks, possibly between two ticks, to seconds.
func (s *Score) at(ticks float64) float64 {
	return ticks / ticksPerStep * s.stepDur()
}

// span is the start and the length in seconds of something that lasts
// ticks from pos, in a part of the song from base to end (forever outside
// sections). The swing grid starts at base, so a section swings the same
// wherever it plays.
func (s *Score) span(base, end, pos, ticks int) (start, dur float64) {
	if s.Swing == 0 {
		return s.seconds(pos), s.seconds(ticks)
	}
	start = s.swung(base, end, pos)
	return start, s.swung(base, end, pos+ticks) - start
}

// swung is the time of pos with swing. Each pair of swing steps keeps its
// length; inside it, the first step stretches and the second shrinks, and
// the times in between move in proportion, so legato stays legato. A pair
// cut by the end of its part stays straight: swung, its first step would
// spill into what comes next.
func (s *Score) swung(base, end, pos int) float64 {
	step := s.SwingTicks
	pair := 2 * step
	n, p := (pos-base)/pair, (pos-base)%pair
	if end != forever && base+(n+1)*pair > end {
		return s.seconds(pos)
	}
	first := s.Swing * float64(pair) // length of the first step, swung

	var x float64
	if p <= step {
		x = float64(p) / float64(step) * first
	} else {
		x = first + float64(p-step)/float64(step)*(float64(pair)-first)
	}
	return s.at(float64(base+n*pair) + x)
}

// Events expands the song into events: the tracks outside sections from
// time zero, or the sections one after the other, in arrangement order.
func (s *Score) Events() []synth.Event {
	if s.Arrangement == nil {
		return s.trackEvents(s.Tracks, 0, forever)
	}
	var events []synth.Event
	start := 0
	for _, name := range s.Arrangement {
		sec := s.Sections[name]
		events = append(events, s.trackEvents(sec.Tracks, start, start+sec.Ticks)...)
		start += sec.Ticks
	}
	return events
}

// trackEvents expands tracks that all begin at start, in ticks, in a part
// of the song that lasts until end.
func (s *Score) trackEvents(tracks []Track, start, end int) []synth.Event {
	var events []synth.Event
	for _, t := range tracks {
		pos := start
		for _, name := range t.Patterns {
			for _, step := range s.Patterns[name] {
				begin, dur := s.span(start, end, pos, step.Ticks)
				for _, n := range step.Notes {
					e := synth.Event{
						Note:     n,
						Start:    begin,
						Dur:      dur,
						Velocity: step.Velocity,
						Voice:    t.Voice,
					}
					if step.Bend != 0 {
						_, e.BendFrom = s.span(start, end, pos, step.BendFrom)
						_, e.BendTo = s.span(start, end, pos, step.BendTo)
						e.Bend = float64(step.Bend)
					}
					events = append(events, e)
				}
				pos += step.Ticks
			}
		}
	}
	return events
}

// forever marks the end of the part outside sections: there, after its
// last ramp a parameter holds its value to the end of the song, and swing
// runs to the last note.
const forever = -1

// SynthVoices returns the voices with their effects, and with their
// automation turned into ramps in seconds. Outside sections the ramps
// start at time zero; in a section they start with the section, and the
// parameters go back to the values of the voice when the section ends.
// Length is how long the song lasts as written, in seconds: the whole
// arrangement, or the longest track. The sound can go on after it, with
// the releases and the tails of the effects.
func (s *Score) Length() float64 {
	ticks := 0
	if s.Arrangement == nil {
		for _, t := range s.Tracks {
			ticks = max(ticks, s.trackTicks(t))
		}
	}
	for _, name := range s.Arrangement {
		ticks += s.Sections[name].Ticks
	}
	return s.seconds(ticks)
}

// Part is a section in its place in the arrangement.
type Part struct {
	Name       string
	Start, End float64 // seconds
}

// Parts gives the arrangement in time: nil for a song without sections.
func (s *Score) Parts() []Part {
	var parts []Part
	pos := 0
	for _, name := range s.Arrangement {
		end := pos + s.Sections[name].Ticks
		parts = append(parts, Part{Name: name, Start: s.seconds(pos), End: s.seconds(end)})
		pos = end
	}
	return parts
}

// SectionAt gives the section of the arrangement that plays at t seconds,
// and when it starts. A song without sections, or a time past its last
// section, gives "" and 0.
func (s *Score) SectionAt(t float64) (name string, start float64) {
	pos := 0
	for _, sec := range s.Arrangement {
		begin, end := s.seconds(pos), s.seconds(pos+s.Sections[sec].Ticks)
		if begin <= t && t < end {
			return sec, begin
		}
		pos += s.Sections[sec].Ticks
	}
	return "", 0
}

// trackStarts gives the times, in seconds, where the tracks of a voice
// start: the beginning of the song, or of every section that plays it.
func (s *Score) trackStarts(voice string) []float64 {
	if s.Arrangement == nil {
		return []float64{0}
	}
	var starts []float64
	start := 0
	for _, name := range s.Arrangement {
		sec := s.Sections[name]
		if slices.ContainsFunc(sec.Tracks, func(t Track) bool { return t.Voice == voice }) {
			starts = append(starts, s.seconds(start))
		}
		start += sec.Ticks
	}
	return starts
}

func (s *Score) SynthVoices() map[string]synth.Voice {
	voices := make(map[string]synth.Voice, len(s.Voices))
	for name, v := range s.Voices {
		for _, e := range s.Effects[name] {
			fx := e.Effect
			if fx.Kind == "echo" {
				fx.Time = s.seconds(e.Ticks) // follows the tempo
			}
			if fx.Kind == "vocoder" {
				fx.Starts = s.trackStarts(name)
			}
			v.Effects = append(v.Effects, fx)
		}
		voices[name] = v
	}
	s.addLFOs(voices)
	s.eachAutos(func(autos []Auto, start, end int) {
		s.addRamps(voices, autos, start, end)
	})
	delete(voices, master)
	return voices
}

// Master gives the ramps of the volume of the whole mix, from
// "auto master.vol": its value is 1 outside them. A value reached at the
// end of the last section holds for the tails.
func (s *Score) Master() []synth.Ramp {
	voices := map[string]synth.Voice{}
	s.eachAutos(func(autos []Auto, start, end int) {
		var mine []Auto
		for _, a := range autos {
			if a.Voice == master {
				mine = append(mine, a)
			}
		}
		s.addRamps(voices, mine, start, end)
	})
	ramps := voices[master].VolAuto
	// After the last section the master holds: the releases and the tails
	// of the effects fade with the song.
	if n := len(ramps); n > 0 && ramps[n-1].End == s.Length() {
		ramps[n-1].End = math.Inf(1)
	}
	return ramps
}

// eachAutos calls f with the automation outside sections, from the start
// of the song to forever, or with that of every section in the
// arrangement, from its start to its end, in ticks.
func (s *Score) eachAutos(f func(autos []Auto, start, end int)) {
	if s.Arrangement == nil {
		f(s.Autos, 0, forever)
		return
	}
	start := 0
	for _, name := range s.Arrangement {
		sec := s.Sections[name]
		f(sec.Autos, start, start+sec.Ticks)
		start += sec.Ticks
	}
}

// addRamps turns autos into ramps from start, in ticks. Ramps on the same
// parameter follow each other; a wait ("after") holds the value of the
// ramp before, or that of the voice before the first ramp. After the last
// ramp the value holds until end, or forever.
func (s *Score) addRamps(voices map[string]synth.Voice, autos []Auto, start, end int) {
	type key struct{ voice, param string }
	pos := map[key]int{} // where the next ramp starts, in ticks
	last := map[key]float64{}
	var order []key // first appearance, to add the holds in a fixed order

	for _, a := range autos {
		k := key{a.Voice, a.Param}
		from, ok := pos[k]
		if !ok {
			from = start
			order = append(order, k)
		}
		if a.After > 0 {
			wait := from + a.After*ticksPerStep
			if ok { // outside the ramps the voice has its own value already
				addRamp(voices, a.Voice, a.Param, synth.Ramp{
					Start: s.seconds(from), End: s.seconds(wait), From: last[k], To: last[k],
				})
			}
			from = wait
		}
		to := from + a.Steps*ticksPerStep
		pos[k], last[k] = to, a.To
		addRamp(voices, a.Voice, a.Param, synth.Ramp{
			Start: s.seconds(from), End: s.seconds(to), From: a.From, To: a.To,
		})
	}

	for _, k := range order {
		hold := synth.Ramp{Start: s.seconds(pos[k]), End: math.Inf(1), From: last[k], To: last[k]}
		if end != forever {
			hold.End = s.seconds(end)
		}
		addRamp(voices, k.voice, k.param, hold)
	}
}

func addRamp(voices map[string]synth.Voice, voice, param string, r synth.Ramp) {
	v := voices[voice]
	switch param {
	case "lp":
		v.CutoffAuto = append(v.CutoffAuto, r)
	case "q":
		v.QAuto = append(v.QAuto, r)
	case "hp":
		v.HighCutAuto = append(v.HighCutAuto, r)
	case "vol":
		v.VolAuto = append(v.VolAuto, r)
	case "pan":
		v.PanAuto = append(v.PanAuto, r)
	case "send":
		v.SendAuto = append(v.SendAuto, r)
	case "vowel":
		v.VowelAuto = append(v.VowelAuto, r)
	}
	voices[voice] = v
}

// Playing is where a track is at a moment of the song.
type Playing struct {
	Voice    string
	Elements []string // the patterns and phrases of the track, as written
	Element  int      // the one playing, an index in Elements
	Steps    Pattern  // its steps, transformed
	Step     int      // the one playing, an index in Steps
}

// PlayingAt gives, for every track that plays at t seconds, the element
// and the step playing: the tracks of the section, or those outside
// sections. A track that has ended is not there.
func (s *Score) PlayingAt(t float64) []Playing {
	tracks, start, end := s.Tracks, 0, forever
	if s.Arrangement != nil {
		tracks = nil
		pos := 0
		for _, name := range s.Arrangement {
			sec := s.Sections[name]
			if s.seconds(pos) <= t && t < s.seconds(pos+sec.Ticks) {
				tracks, start, end = sec.Tracks, pos, pos+sec.Ticks
				break
			}
			pos += sec.Ticks
		}
	}
	var out []Playing
	for _, tr := range tracks {
		if p, ok := s.playing(tr, start, end, t); ok {
			out = append(out, p)
		}
	}
	return out
}

// playing finds the step of a track that sounds at t, with the same
// times as trackEvents.
func (s *Score) playing(tr Track, start, end int, t float64) (Playing, bool) {
	pos := start
	for i, name := range tr.Patterns {
		steps := s.Patterns[name]
		for j, step := range steps {
			begin, dur := s.span(start, end, pos, step.Ticks)
			if begin <= t && t < begin+dur {
				return Playing{Voice: tr.Voice, Elements: tr.Patterns, Element: i, Steps: steps, Step: j}, true
			}
			pos += step.Ticks
		}
	}
	return Playing{}, false
}
