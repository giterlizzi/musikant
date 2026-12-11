package score

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/giterlizzi/musikant/internal/synth"
)

// Time inside a score is counted in integer ticks, so that sums never
// drift. 192 per whole note leaves room for triplets later.
const (
	ticksPerWhole = 192
	ticksPerStep  = ticksPerWhole / 8 // a pattern step is an eighth note
	ticksPerBeat  = ticksPerWhole / 4 // the beat of "tempo" is a quarter note
)

// Step is something played for a while: notes together, or a rest when
// Notes is empty.
type Step struct {
	Notes    []int
	Ticks    int
	Velocity float64 // 0..1

	// A bend moves a single note by Bend semitones, between BendFrom and
	// BendTo ticks from the start of the step. Bend 0: no bend.
	Bend             int
	BendFrom, BendTo int
}

// endNotes are the notes the step arrives at: those of a tie that follows
// must be the same.
func (s Step) endNotes() []int {
	if s.Bend == 0 {
		return s.Notes
	}
	return []int{s.Notes[0] + s.Bend}
}

// element is one written word of a pattern or a phrase, before ties are
// resolved.
type element struct {
	Step
	tie    bool // ends with "~": joins the next element
	hasVel bool // velocity written explicitly
	hasDur bool // duration written explicitly
}

// parseElement reads "notes[:dur[.]][!vel][~]". In a pattern there are no
// durations, no ties and no bends, and the rest is "-"; in a phrase the
// rest is "r", and a bend "c4>e4" takes the place of the notes.
func parseElement(w string, phrase bool) (element, error) {
	e := element{Step: Step{Ticks: ticksPerStep, Velocity: 1}}
	if phrase {
		e.Ticks = ticksPerBeat
	}
	body := w

	if strings.HasSuffix(body, "~") {
		if !phrase {
			return e, fmt.Errorf("ties are not allowed in patterns: %q", w)
		}
		e.tie = true
		body = strings.TrimSuffix(body, "~")
	}
	if before, vel, found := strings.Cut(body, "!"); found {
		v, err := parseVelocity(vel)
		if err != nil {
			return e, err
		}
		e.Velocity, e.hasVel = v, true
		body = before
	}
	if before, dur, found := strings.Cut(body, ":"); found {
		if !phrase {
			return e, fmt.Errorf("durations are not allowed in patterns: the step length goes after the name, as in \"pattern p:16\": %q", w)
		}
		t, err := parseDuration(dur)
		if err != nil {
			return e, err
		}
		e.Ticks, e.hasDur = t, true
		body = before
	}

	rest := "-"
	if phrase {
		rest = "r"
	}
	if body == rest {
		if e.hasVel {
			return e, fmt.Errorf("velocity on a rest: %q", w)
		}
		if e.tie {
			return e, fmt.Errorf("tie on a rest: %q", w)
		}
		return e, nil
	}
	if body == "x" {
		e.Notes = []int{synth.Hit}
		return e, nil
	}
	if from, to, found := strings.Cut(body, ">"); found {
		if !phrase {
			return e, fmt.Errorf("bends are only allowed in phrases: %q", w)
		}
		return parseBend(e, from, to, w)
	}
	for _, n := range strings.Split(body, "+") {
		if n == "x" || strings.HasPrefix(n, "x'") {
			return e, fmt.Errorf("x cannot be part of a chord: %q", w)
		}
		notes, err := parseNotes(n)
		if err != nil {
			return e, err
		}
		e.Notes = append(e.Notes, notes...)
	}
	return e, nil
}

// parseBend reads the notes of a bend: it goes from one note to another
// over the whole element.
func parseBend(e element, from, to, w string) (element, error) {
	if strings.ContainsAny(from, "+'") || strings.ContainsAny(to, "+'") {
		return e, fmt.Errorf("a bend goes from one note to another, not from a chord: %q", w)
	}
	a, err := parseNote(from)
	if err != nil {
		return e, err
	}
	b, err := parseNote(to)
	if err != nil {
		return e, err
	}
	if a == b {
		return e, fmt.Errorf("a bend needs two different notes: %q", w)
	}
	e.Notes = []int{a}
	e.Bend, e.BendFrom, e.BendTo = b-a, 0, e.Ticks
	return e, nil
}

// parseDuration reads a note value: "4" a quarter, "8." a dotted eighth,
// "8t" an eighth of a triplet (three in the time of two).
func parseDuration(s string) (int, error) {
	invalid := fmt.Errorf("invalid duration %q: use 1, 2, 4, 8, 16 or 32, with . or t", s)
	value, dotted := strings.CutSuffix(s, ".")
	value, triplet := strings.CutSuffix(value, "t")
	if dotted && triplet {
		return 0, invalid
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, invalid
	}
	switch n {
	case 1, 2, 4, 8, 16, 32:
	default:
		return 0, invalid
	}
	ticks := ticksPerWhole / n
	switch {
	case dotted:
		ticks += ticks / 2
	case triplet:
		ticks = ticks * 2 / 3
	}
	return ticks, nil
}

// parseVelocity reads a digit from 1 to 9; 9 is full volume.
func parseVelocity(s string) (float64, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 9 {
		return 0, fmt.Errorf("invalid velocity %q: use a digit from 1 to 9", s)
	}
	return float64(n) / 9, nil
}
