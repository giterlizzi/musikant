package score

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// semitones from C within an octave.
var semitones = map[byte]int{'c': 0, 'd': 2, 'e': 4, 'f': 5, 'g': 7, 'a': 9, 'b': 11}

// parseNote turns "a4", "c#4", "bb3" into a MIDI note number (c4 = 60,
// a4 = 69): Scientific Pitch Notation, with "#" for sharp and "b" for flat.
func parseNote(s string) (int, error) {
	if len(s) < 2 {
		return 0, fmt.Errorf("invalid note %q", s)
	}
	semi, ok := semitones[s[0]]
	if !ok {
		return 0, fmt.Errorf("invalid note %q", s)
	}
	rest := s[1:]
	switch rest[0] {
	case '#':
		semi++
		rest = rest[1:]
	case 'b':
		semi--
		rest = rest[1:]
	}
	octave, err := strconv.Atoi(rest)
	if err != nil || octave < 0 || octave > 9 {
		return 0, fmt.Errorf("invalid note %q", s)
	}
	n := (octave+1)*12 + semi
	if n < lowestNote || n > highestNote {
		return 0, fmt.Errorf("note %q is outside c0..b9", s)
	}
	return n, nil
}

// chords are the chords by name, with their intervals in semitones from
// the root: "c4'maj7" is c4+e4+g4+b4. The names are those of stdlib/chords;
// the alias is the lead-sheet symbol, where it differs ("c4'm7").
var chords = []chord{
	{"maj", "", []int{0, 4, 7}},
	{"min", "m", []int{0, 3, 7}},
	{"dim", "", []int{0, 3, 6}},
	{"aug", "", []int{0, 4, 8}},
	{"sus2", "", []int{0, 2, 7}},
	{"sus4", "", []int{0, 5, 7}},
	{"maj6", "6", []int{0, 4, 7, 9}},
	{"min6", "m6", []int{0, 3, 7, 9}},
	{"dom7", "7", []int{0, 4, 7, 10}},
	{"maj7", "", []int{0, 4, 7, 11}},
	{"min7", "m7", []int{0, 3, 7, 10}},
	{"m7b5", "", []int{0, 3, 6, 10}},
	{"dim7", "", []int{0, 3, 6, 9}},
	{"add9", "", []int{0, 4, 7, 14}},
	{"dom9", "9", []int{0, 4, 7, 10, 14}},
	{"maj9", "", []int{0, 4, 7, 11, 14}},
	{"min9", "m9", []int{0, 3, 7, 10, 14}},
	{"power", "5", []int{0, 7, 12}},
}

type chord struct {
	name      string
	alias     string
	intervals []int
}

// parseNotes reads a note, or a chord by name: a root and the name after
// an apostrophe, as in TidalCycles ("a3'min").
func parseNotes(s string) ([]int, error) {
	root, name, found := strings.Cut(s, "'")
	note, err := parseNote(root)
	if err != nil || !found {
		return []int{note}, err
	}
	k := slices.IndexFunc(chords, func(c chord) bool {
		return name == c.name || (c.alias != "" && name == c.alias)
	})
	if k < 0 {
		return nil, fmt.Errorf("unknown chord %q in %q: one of %s", name, s, strings.Join(chordNames(), ", "))
	}
	notes := make([]int, len(chords[k].intervals))
	for i, n := range chords[k].intervals {
		notes[i] = note + n
		if notes[i] > highestNote {
			return nil, fmt.Errorf("chord %q goes past b9", s)
		}
	}
	return notes, nil
}

// chordNames are the names of the chords, in the order of the table, each
// with its alias: "min/m".
func chordNames() []string {
	var names []string
	for _, c := range chords {
		if c.alias != "" {
			names = append(names, c.name+"/"+c.alias)
		} else {
			names = append(names, c.name)
		}
	}
	return names
}
