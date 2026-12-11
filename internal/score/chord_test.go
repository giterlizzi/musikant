package score

import (
	"slices"
	"strings"
	"testing"
)

func TestChordsByName(t *testing.T) {
	tests := []struct {
		word string
		want []int
	}{
		{"c4'maj", []int{60, 64, 67}},
		{"a3'min", []int{57, 60, 64}},
		{"g3'dom7", []int{55, 59, 62, 65}},
		{"c3'power", []int{48, 55, 60}},
		{"c2+c4'maj7", []int{36, 60, 64, 67, 71}}, // a bass under the chord
		{"d#4'min9", []int{63, 66, 70, 73, 77}},
		// Lead-sheet aliases, and flats.
		{"a3'm", []int{57, 60, 64}},
		{"g3'7", []int{55, 59, 62, 65}},
		{"d4'm7", []int{62, 65, 69, 72}},
		{"c3'5", []int{48, 55, 60}},
		{"bb3'maj7", []int{58, 62, 65, 69}},
		{"eb4'm6", []int{63, 66, 70, 72}},
		{"bb3", []int{58}},
		{"g8'maj9", []int{115, 119, 122, 126, 129}}, // up to b9
	}
	for _, tt := range tests {
		for _, phrase := range []bool{false, true} {
			e, err := parseElement(tt.word, phrase)
			if err != nil {
				t.Errorf("%q: %v", tt.word, err)
				continue
			}
			if !slices.Equal(e.Notes, tt.want) {
				t.Errorf("%q: got %v, want %v", tt.word, e.Notes, tt.want)
			}
		}
	}
	// With duration, velocity and tie, in a phrase.
	e, err := parseElement("c4'maj:2!5~", true)
	if err != nil || len(e.Notes) != 3 || e.Ticks != 96 || !e.tie {
		t.Errorf("c4'maj:2!5~: %+v %v", e, err)
	}
}

func TestNotes(t *testing.T) {
	tests := []struct {
		word string
		want int // -1: an error
	}{
		{"c4", 60}, {"a4", 69}, {"b4", 71}, {"c#4", 61},
		{"bb4", 70}, {"eb3", 51}, {"db5", 73}, {"gb2", 42}, {"ab0", 20},
		{"cb4", 59}, {"fb4", 64}, {"b#3", 60}, {"e#4", 65}, // across the octave
		{"c0", 12}, {"b9", 131},
		{"cb0", -1}, {"b#9", -1}, // outside c0..b9
		{"h4", -1}, {"bbb4", -1}, {"c#b4", -1}, {"b", -1}, {"bb", -1},
	}
	for _, tt := range tests {
		got, err := parseNote(tt.word)
		if tt.want < 0 {
			if err == nil {
				t.Errorf("%q: got %d, want an error", tt.word, got)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("%q: got %d %v, want %d", tt.word, got, err, tt.want)
		}
	}
}

func TestChordErrors(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"pattern p c4'majj", `test.mus:1: unknown chord "majj" in "c4'majj": one of maj, min/m, dim, `},
		{"pattern p c4'", `test.mus:1: unknown chord "" in "c4'"`},
		{"pattern p x'maj", `test.mus:1: x cannot be part of a chord`},
		{"pattern p h4'maj", `test.mus:1: invalid note "h4"`},
		{"pattern p g9'maj", `test.mus:1: chord "g9'maj" goes past b9`},
		{"pattern p c4'M", `test.mus:1: unknown chord "M"`},
		{"pattern p cb0'maj", `test.mus:1: note "cb0" is outside c0..b9`},
		{"phrase p c4'maj>d4", `test.mus:1: a bend goes from one note to another, not from a chord`},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}
}
