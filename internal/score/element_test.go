package score

import (
	"reflect"
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

func TestParseElement(t *testing.T) {
	tests := []struct {
		word   string
		phrase bool
		want   element
	}{
		// patterns: an eighth note, no durations
		{"c4", false, element{Step: Step{Notes: n(60), Ticks: 24, Velocity: 1}}},
		{"-", false, element{Step: Step{Ticks: 24, Velocity: 1}}},
		{"x!6", false, element{Step: Step{Notes: n(synth.Hit), Ticks: 24, Velocity: 6.0 / 9}, hasVel: true}},
		{"a3+c4!9", false, element{Step: Step{Notes: n(57, 60), Ticks: 24, Velocity: 1}, hasVel: true}},

		// phrases: a quarter note unless written
		{"c4", true, element{Step: Step{Notes: n(60), Ticks: 48, Velocity: 1}}},
		{"r", true, element{Step: Step{Ticks: 48, Velocity: 1}}},
		{"r:2", true, element{Step: Step{Ticks: 96, Velocity: 1}}},
		{"e4:1", true, element{Step: Step{Notes: n(64), Ticks: 192, Velocity: 1}}},
		{"e4:2.", true, element{Step: Step{Notes: n(64), Ticks: 144, Velocity: 1}}},
		{"e4:8", true, element{Step: Step{Notes: n(64), Ticks: 24, Velocity: 1}}},
		{"e4:16", true, element{Step: Step{Notes: n(64), Ticks: 12, Velocity: 1}}},
		{"e4:32.", true, element{Step: Step{Notes: n(64), Ticks: 9, Velocity: 1}}},
		{"c#5!1", true, element{Step: Step{Notes: n(73), Ticks: 48, Velocity: 1.0 / 9}, hasVel: true}},
		{"a3+c4+e4:4.!5~", true, element{Step: Step{Notes: n(57, 60, 64), Ticks: 72, Velocity: 5.0 / 9}, tie: true, hasVel: true}},
		{"e4:8t", true, element{Step: Step{Notes: n(64), Ticks: 16, Velocity: 1}}},
		{"e4:4t~", true, element{Step: Step{Notes: n(64), Ticks: 32, Velocity: 1}, tie: true}},
		{"r:32t", true, element{Step: Step{Ticks: 4, Velocity: 1}}},
		{"x:8!3", true, element{Step: Step{Notes: n(synth.Hit), Ticks: 24, Velocity: 3.0 / 9}, hasVel: true}},
	}
	for _, tt := range tests {
		got, err := parseElement(tt.word, tt.phrase)
		if err != nil {
			t.Errorf("%q: %v", tt.word, err)
			continue
		}
		tt.want.hasDur = strings.Contains(tt.word, ":")
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%q:\n got  %+v\n want %+v", tt.word, got, tt.want)
		}
	}
}

func TestParseElementErrors(t *testing.T) {
	tests := []struct {
		word   string
		phrase bool
		want   string
	}{
		{"c4:4", false, `durations are not allowed in patterns: the step length goes after the name, as in "pattern p:16": "c4:4"`},
		{"c4~", false, `ties are not allowed in patterns: "c4~"`},
		{"r", false, `invalid note "r"`},
		{"-", true, `invalid note "-"`},
		{"-!5", false, `velocity on a rest: "-!5"`},
		{"r~", true, `tie on a rest: "r~"`},
		{"c4:3", true, `invalid duration "3"`},
		{"c4:64", true, `invalid duration "64"`},
		{"c4:", true, `invalid duration ""`},
		{"c4:4..", true, `invalid duration "4.."`},
		{"c4:8t.", true, `invalid duration "8t."`},
		{"c4:8.t", true, `invalid duration "8.t"`},
		{"c4:t", true, `invalid duration "t"`},
		{"c4!0", true, `invalid velocity "0"`},
		{"c4!10", true, `invalid velocity "10"`},
		{"c4!", true, `invalid velocity ""`},
		{"c4!5:4", true, `invalid velocity "5:4"`}, // fixed order: duration, then velocity
		{"c4~:4", true, `invalid note "c4~"`},      // the tie goes last
		{"x+c4:2", true, `x cannot be part of a chord: "x+c4:2"`},
	}
	for _, tt := range tests {
		_, err := parseElement(tt.word, tt.phrase)
		if err == nil {
			t.Errorf("%q: want error %q, got none", tt.word, tt.want)
			continue
		}
		if !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %q\n want %q", tt.word, err, tt.want)
		}
	}
}

func TestParsePhrase(t *testing.T) {
	tests := []struct {
		input string
		want  Pattern
	}{
		{"phrase f  c4 d4:8 r:8", Pattern{
			{Notes: n(60), Ticks: 48, Velocity: 1},
			{Notes: n(62), Ticks: 24, Velocity: 1},
			{Ticks: 24, Velocity: 1},
		}},
		{"phrase f  a4:2~ a4:8", Pattern{ // a tie makes one step
			{Notes: n(69), Ticks: 120, Velocity: 1},
		}},
		{"phrase f  a4!4~ a4~ a4:16 b4", Pattern{ // a chain of ties keeps the first velocity
			{Notes: n(69), Ticks: 108, Velocity: 4.0 / 9},
			{Notes: n(71), Ticks: 12, Velocity: 1}, // the :16 lasts
		}},
		// A duration lasts until the next one, rests and bends included.
		{"phrase f  c4:8 d4 r e4:2. f4 g4:16 a4>b4", Pattern{
			{Notes: n(60), Ticks: 24, Velocity: 1},
			{Notes: n(62), Ticks: 24, Velocity: 1},
			{Ticks: 24, Velocity: 1},
			{Notes: n(64), Ticks: 144, Velocity: 1},
			{Notes: n(65), Ticks: 144, Velocity: 1},
			{Notes: n(67), Ticks: 12, Velocity: 1},
			{Notes: n(69), Ticks: 12, Velocity: 1, Bend: 2, BendTo: 12},
		}},
		{"phrase f  c4:8t d4 e4 f4:4", Pattern{ // a triplet lasts too
			{Notes: n(60), Ticks: 16, Velocity: 1},
			{Notes: n(62), Ticks: 16, Velocity: 1},
			{Notes: n(64), Ticks: 16, Velocity: 1},
			{Notes: n(65), Ticks: 48, Velocity: 1},
		}},
		// Bar lines are checked and leave no trace.
		{"phrase f  c4:2 d4 | e4:1 | f4:8 g4:8~ g4:2 a4:4 |", Pattern{
			{Notes: n(60), Ticks: 96, Velocity: 1},
			{Notes: n(62), Ticks: 96, Velocity: 1},
			{Notes: n(64), Ticks: 192, Velocity: 1},
			{Notes: n(65), Ticks: 24, Velocity: 1},
			{Notes: n(67), Ticks: 120, Velocity: 1},
			{Notes: n(69), Ticks: 48, Velocity: 1},
		}},
		{"phrase f  c4:1 d4 |", Pattern{ // a check can cover several bars
			{Notes: n(60), Ticks: 192, Velocity: 1},
			{Notes: n(62), Ticks: 192, Velocity: 1},
		}},
		{"phrase f  a3+e4:1~ a3+e4:2", Pattern{
			{Notes: n(57, 64), Ticks: 288, Velocity: 1},
		}},
	}
	for _, tt := range tests {
		s, err := Parse("test.mus", strings.NewReader(tt.input))
		if err != nil {
			t.Errorf("%q: %v", tt.input, err)
			continue
		}
		if got := s.Patterns["f"]; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%q:\n got  %+v\n want %+v", tt.input, got, tt.want)
		}
	}
}

func TestParsePhraseErrors(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"phrase f", "test.mus:1: usage: phrase"},
		{"phrase f c4:5", `test.mus:1: invalid duration "5"`},
		{"phrase f c4~", `test.mus:1: phrase "f": tie without a following note`},
		{"phrase f c4~ r", `test.mus:1: tie into a rest: "r"`},
		{"phrase f c4~ d4", `test.mus:1: tie between different notes: "d4"`},
		{"phrase f c4+e4~ c4", `test.mus:1: tie between different notes: "c4"`},
		{"phrase f c4~ c4!5", `test.mus:1: velocity on tied note "c4!5"`},
		{"pattern f - - - - - - - -\nphrase f c4", `test.mus:2: name "f" already used by a pattern or a phrase`},
		{"phrase f c4\npattern f - - - - - - - -", `test.mus:2: name "f" already used by a pattern or a phrase`},
		{"phrase f c4:2 d4:4 |", `test.mus:1: bar check 1: 1/4 missing in the bar`},
		{"phrase f c4:1 | d4:16 e4:4 |", `test.mus:1: bar check 2: 11/16 missing in the bar`},
		{"phrase f c4:1 d4:16 |", `test.mus:1: bar check 1: 1/16 too much in the bar`},
		{"phrase f c4:8t d4 e4 f4:2 g4:8t |", `test.mus:1: bar check 1: 1/6 missing in the bar`},
		{"phrase f c4:1 d4:8t |", `test.mus:1: bar check 1: 1/12 too much in the bar`},
		{"phrase f c4:1 | |", `test.mus:1: bar check 2: empty bar`},
		{"phrase f c4 c4 c4 |c4", `test.mus:1: invalid note "|c4"`}, // the bar line is a word of its own
		{"voice v saw adsr 0 0 1 0\nphrase f x\ntrack v f", `test.mus:3: "f" uses x, but voice "v" is not a drum`},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil {
			t.Errorf("%q: want error %q, got none", tt.input, tt.want)
			continue
		}
		if !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %q\n want %q", tt.input, err, tt.want)
		}
	}
}

func TestEventsWithPhrases(t *testing.T) {
	s := &Score{
		Tempo: 120, // a quarter is 0.5 s, an eighth 0.25 s
		Patterns: map[string]Pattern{
			"p": eighths(n(36), nil, nil, nil, nil, nil, nil, nil),
			"f": {
				{Notes: n(60), Ticks: 72, Velocity: 1},       // dotted quarter
				{Ticks: 24, Velocity: 1},                     // eighth rest
				{Notes: n(64, 67), Ticks: 96, Velocity: 0.5}, // half note chord
			},
		},
		Tracks: []Track{{Voice: "v", Patterns: []string{"p", "f"}}},
	}
	want := []synth.Event{
		{Note: 36, Start: 0, Dur: 0.25, Velocity: 1, Voice: "v"},
		{Note: 60, Start: 2, Dur: 0.75, Velocity: 1, Voice: "v"},
		{Note: 64, Start: 3, Dur: 1, Velocity: 0.5, Voice: "v"},
		{Note: 67, Start: 3, Dur: 1, Velocity: 0.5, Voice: "v"},
	}
	if got := s.Events(); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
