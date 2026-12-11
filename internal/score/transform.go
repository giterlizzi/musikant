package score

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/giterlizzi/musikant/internal/synth"
)

// Notes go from c0 to b9, as parseNote reads them.
const (
	lowestNote  = 12
	highestNote = 131
)

// pattern returns the pattern a track reference names: "a1", or "a1(+7,rev)"
// with transformations applied left to right. A transformed pattern is
// stored under the reference as written, so the rest of the program sees
// it as any other pattern.
func (s *Score) pattern(ref string) (Pattern, error) {
	if p, ok := s.Patterns[ref]; ok {
		return p, nil
	}
	name, list, found := strings.Cut(ref, "(")
	if !found {
		return nil, fmt.Errorf("no pattern or phrase named %q", ref)
	}
	if !strings.HasSuffix(list, ")") {
		return nil, fmt.Errorf("missing ) in %q", ref)
	}
	p, ok := s.Patterns[name]
	if !ok {
		return nil, fmt.Errorf("no pattern or phrase named %q", name)
	}
	for _, t := range strings.Split(strings.TrimSuffix(list, ")"), ",") {
		var err error
		if p, err = transform(p, t); err != nil {
			return nil, fmt.Errorf("%q: %w", ref, err)
		}
	}
	s.Patterns[ref] = p
	return p, nil
}

// transform applies one transformation: "+N" or "-N" (transpose by N
// semitones), "rev" (reverse) or "xN" (every duration N times longer).
func transform(p Pattern, t string) (Pattern, error) {
	switch {
	case t == "rev":
		return reverse(p), nil
	case strings.HasPrefix(t, "+") || strings.HasPrefix(t, "-"):
		n, err := strconv.Atoi(t)
		if err != nil {
			return nil, fmt.Errorf("invalid transposition %q", t)
		}
		return transpose(p, n)
	case strings.HasPrefix(t, "x"):
		n, err := strconv.Atoi(t[1:])
		if err != nil || n < 2 {
			return nil, fmt.Errorf("invalid stretch %q: use x2, x3...", t)
		}
		return stretch(p, n), nil
	}
	return nil, fmt.Errorf("unknown transformation %q: use +N, -N, rev or xN", t)
}

// transpose moves every note by n semitones. Drum hits ("x") stay as they
// are: they have no pitch of their own.
func transpose(p Pattern, n int) (Pattern, error) {
	out := make(Pattern, len(p))
	for i, step := range p {
		out[i] = step
		out[i].Notes = slices.Clone(step.Notes) // a rest stays nil
		for j, note := range out[i].Notes {
			if note == synth.Hit {
				continue
			}
			note += n
			// A bend moves with its note: where it arrives must fit too.
			arrival := note + step.Bend
			if note < lowestNote || note > highestNote || arrival < lowestNote || arrival > highestNote {
				return nil, fmt.Errorf("transposing by %+d goes past the notes c0..b9", n)
			}
			out[i].Notes[j] = note
		}
	}
	return out, nil
}

// reverse plays the steps backwards, each with its own length and velocity.
func reverse(p Pattern) Pattern {
	out := slices.Clone(p)
	slices.Reverse(out)
	return out
}

// stretch makes every step n times longer, bends included.
func stretch(p Pattern, n int) Pattern {
	out := slices.Clone(p)
	for i := range out {
		out[i].Ticks *= n
		out[i].BendFrom *= n
		out[i].BendTo *= n
	}
	return out
}
