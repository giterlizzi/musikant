package score

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

// eighths builds a pattern of eighth-note steps at full velocity.
func eighths(notes ...[]int) Pattern {
	p := make(Pattern, len(notes))
	for i, n := range notes {
		p[i] = Step{Notes: n, Ticks: ticksPerStep, Velocity: 1}
	}
	return p
}

// n is a shorthand for the notes of a step.
func n(notes ...int) []int { return notes }

func TestParse(t *testing.T) {
	arp := synth.Voice{Wave: "saw", Attack: 0.005, Decay: 0.15, Sustain: 0.3, Release: 0.2}
	rests := eighths(nil, nil, nil, nil, nil, nil, nil, nil)

	tests := []struct {
		name  string
		input string
		want  *Score
	}{
		{
			name:  "empty file uses default tempo",
			input: "",
			want:  &Score{Tempo: 120, Voices: map[string]synth.Voice{}, Patterns: map[string]Pattern{}},
		},
		{
			name:  "tempo, comments and blank lines",
			input: "# intro\n\ntempo 112.5   # bpm\n",
			want:  &Score{Tempo: 112.5, Voices: map[string]synth.Voice{}, Patterns: map[string]Pattern{}},
		},
		{
			name:  "a shebang line is a comment, so a score can be run as a script",
			input: "#!/usr/bin/env musikant\ntempo 90\n",
			want:  &Score{Tempo: 90, Voices: map[string]synth.Voice{}, Patterns: map[string]Pattern{}},
		},
		{
			name:  "voice",
			input: "voice arp saw adsr 0.005 0.15 0.3 0.2",
			want:  &Score{Tempo: 120, Voices: map[string]synth.Voice{"arp": arp}, Patterns: map[string]Pattern{}},
		},
		{
			name:  "voice with filter, accepted but not applied",
			input: "voice pad saw adsr 1 0.5 0.8 2 lp 1200 q 0.6",
			want: &Score{Tempo: 120, Patterns: map[string]Pattern{}, Voices: map[string]synth.Voice{
				"pad": {Wave: "saw", Attack: 1, Decay: 0.5, Sustain: 0.8, Release: 2, Cutoff: 1200, Q: 0.6},
			}},
		},
		{
			name:  "noise with high-pass and low-pass, in any order",
			input: "voice vento noise adsr 2 0 1 3 hp 300 lp 2000",
			want: &Score{Tempo: 120, Patterns: map[string]Pattern{}, Voices: map[string]synth.Voice{
				"vento": {Wave: "noise", Attack: 2, Sustain: 1, Release: 3, Cutoff: 2000, Q: synth.DefaultQ, HighCut: 300},
			}},
		},
		{
			name:  "volume and position",
			input: "voice arp saw adsr 0 0 1 0 pan -1 vol 0.4",
			want: &Score{Tempo: 120, Patterns: map[string]Pattern{}, Voices: map[string]synth.Voice{
				"arp": {Wave: "saw", Sustain: 1, Vol: 0.4, Pan: -1},
			}},
		},
		{
			name:  "lp without q gets the default resonance",
			input: "voice pad saw adsr 1 0.5 0.8 2 lp 800",
			want: &Score{Tempo: 120, Patterns: map[string]Pattern{}, Voices: map[string]synth.Voice{
				"pad": {Wave: "saw", Attack: 1, Decay: 0.5, Sustain: 0.8, Release: 2, Cutoff: 800, Q: synth.DefaultQ},
			}},
		},
		{
			name: "automation",
			input: "voice pad saw adsr 1 0.5 0.8 2 lp 800 q 2\n" +
				"auto pad.lp 300 -> 3000 over 64\n" +
				"auto pad.q 1 -> 0.5 over 8",
			want: &Score{
				Tempo:    120,
				Patterns: map[string]Pattern{},
				Voices: map[string]synth.Voice{
					"pad": {Wave: "saw", Attack: 1, Decay: 0.5, Sustain: 0.8, Release: 2, Cutoff: 800, Q: 2},
				},
				Autos: []Auto{
					{Voice: "pad", Param: "lp", From: 300, To: 3000, Steps: 64},
					{Voice: "pad", Param: "q", From: 1, To: 0.5, Steps: 8},
				},
			},
		},
		{
			name:  "pattern with notes, sharps, rests and chords",
			input: "pattern p  a3 c#4 - a3+c4+e4 c0 b9 - g#4",
			want: &Score{Tempo: 120, Voices: map[string]synth.Voice{}, Patterns: map[string]Pattern{
				"p": eighths(n(57), n(61), nil, n(57, 60, 64), n(12), n(131), nil, n(68)),
			}},
		},
		{
			name:  "patterns of any length, with their own step",
			input: "pattern tre  c4 - e4\npattern s:16  c4 e4 g4 c5 g4\npattern t:8t  c4 - e4",
			want: &Score{Tempo: 120, Voices: map[string]synth.Voice{}, Patterns: map[string]Pattern{
				"tre": eighths(n(60), nil, n(64)),
				"s": {
					{Notes: n(60), Ticks: 12, Velocity: 1}, {Notes: n(64), Ticks: 12, Velocity: 1},
					{Notes: n(67), Ticks: 12, Velocity: 1}, {Notes: n(72), Ticks: 12, Velocity: 1},
					{Notes: n(67), Ticks: 12, Velocity: 1},
				},
				"t": {{Notes: n(60), Ticks: 16, Velocity: 1}, {Ticks: 16, Velocity: 1}, {Notes: n(64), Ticks: 16, Velocity: 1}},
			}},
		},
		{
			name: "drum voice with hits and a tuned hit",
			input: "voice k kick adsr 0 0.1 0 0.1\n" +
				"pattern p  x - - -  c2 - x -\n" +
				"track k p",
			want: &Score{
				Tempo:    120,
				Voices:   map[string]synth.Voice{"k": {Wave: "kick", Decay: 0.1, Release: 0.1}},
				Patterns: map[string]Pattern{"p": eighths(n(synth.Hit), nil, nil, nil, n(36), nil, n(synth.Hit), nil)},
				Tracks:   []Track{{Voice: "k", Patterns: []string{"p"}}},
			},
		},
		{
			name: "track with repetitions",
			input: "voice arp saw adsr 0.005 0.15 0.3 0.2\n" +
				"pattern r - - - - - - - -\n" +
				"track arp r*2 r",
			want: &Score{
				Tempo:    120,
				Voices:   map[string]synth.Voice{"arp": arp},
				Patterns: map[string]Pattern{"r": rests},
				Tracks:   []Track{{Voice: "arp", Patterns: []string{"r", "r", "r"}}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse("test.mus", strings.NewReader(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			if tt.want.Sections == nil {
				tt.want.Sections = map[string]Section{}
			}
			got.Origins = nil // TestOrigins
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	const voice = "voice arp saw adsr 0 0 1 0\n"
	const pattern = "pattern r - - - - - - - -\n"
	const filtered = "voice arp saw adsr 0 0 1 0 lp 500\n"

	tests := []struct {
		input string
		want  string
	}{
		{"suona forte", `test.mus:1: unknown directive "suona"`},
		{"tempo", "test.mus:1: usage: tempo N"},
		{"tempo veloce", `test.mus:1: tempo: invalid number "veloce"`},
		{"\n\ntempo 0", "test.mus:3: tempo must be positive"},
		{"voice arp saw", "test.mus:1: usage: voice"},
		{"voice arp saw env 0 0 1 0", "test.mus:1: usage: voice"},
		{"voice arp organ adsr 0 0 1 0", `test.mus:1: unknown waveform "organ"`},
		{"voice arp saw adsr 0 x 1 0", `test.mus:1: decay: invalid number "x"`},
		{"voice arp saw adsr -1 0 1 0", "test.mus:1: attack cannot be negative"},
		{"voice arp saw adsr 0 0 1.5 0", "test.mus:1: sustain must be between 0 and 1"},
		{"voice arp saw adsr 0 0 1 0 lp", "test.mus:1: usage: lp FREQ"},
		{"voice arp saw adsr 0 0 1 0 lp 0", "test.mus:1: lp must be positive"},
		{"voice arp saw adsr 0 0 1 0 bp 100", `test.mus:1: unknown voice option "bp"`},
		{"voice arp saw adsr 0 0 1 0 hp 0", "test.mus:1: hp must be positive, got 0"},
		{"voice arp saw adsr 0 0 1 0 hp 200 q 2", "test.mus:1: q without lp"},
		{"voice arp saw adsr 0 0 1 0 hp", "test.mus:1: usage: hp FREQ"},
		{voice + "auto arp.hp 100 -> 200 over 8", `test.mus:2: voice "arp" has no hp: no high-pass to automate`},
		{filtered + "auto arp.hp 100 -> 200 over 8", `test.mus:2: voice "arp" has no hp`},
		{"voice arp saw adsr 0 0 1 0 hp 50\nauto arp.lp 100 -> 200 over 8", `test.mus:2: voice "arp" has no lp`},
		{"voice arp saw adsr 0 0 1 0 lp 500 q 0", "test.mus:1: q must be positive"},
		{"voice arp saw adsr 0 0 1 0 q 2", "test.mus:1: q without lp"},
		{"auto arp.lp 1 -> 2 over 8", `test.mus:1: voice "arp" not defined`},
		{filtered + "auto arp.lp 1 -> 2", "test.mus:2: usage: auto"},
		{filtered + "auto arp.lp 1 2 over 8", "test.mus:2: usage: auto"},
		{filtered + "auto arp 1 -> 2 over 8", "test.mus:2: usage: auto"},
		{filtered + "auto arp.vel 1 -> 2 over 8", `test.mus:2: parameter "vel" cannot be automated`},
		{voice + "auto arp.vol 1 -> -0.5 over 8", "test.mus:2: vol cannot be negative, got -0.5"},
		{voice + "auto arp.pan 0 -> 1.5 over 8", "test.mus:2: pan must be between -1 (left) and 1 (right), got 1.5"},
		{"voice arp saw adsr 0 0 1 0 vol 0", "test.mus:1: vol must be positive, got 0"},
		{"voice arp saw adsr 0 0 1 0 vol -1", "test.mus:1: vol must be positive, got -1"},
		{"voice arp saw adsr 0 0 1 0 pan 1.1", "test.mus:1: pan must be between -1 (left) and 1 (right), got 1.1"},
		{voice + "auto arp.lp 1 -> 2 over 8", `test.mus:2: voice "arp" has no lp`},
		{filtered + "auto arp.lp 0 -> 2 over 8", "test.mus:2: lp must be positive"},
		{filtered + "auto arp.q 1 -> x over 8", `test.mus:2: q: invalid number "x"`},
		{filtered + "auto arp.lp 1 -> 2 over 0", `test.mus:2: invalid number of steps "0"`},
		{filtered + "auto arp.lp 1 -> 2 over 1.5", `test.mus:2: invalid number of steps "1.5"`},
		{voice + voice, `test.mus:2: voice "arp" already defined`},
		{"pattern", "test.mus:1: usage: pattern"},
		{"pattern p", "test.mus:1: usage: pattern"},
		{"pattern p:3 a4", `test.mus:1: invalid duration "3"`},
		{"pattern p:8t. a4", `test.mus:1: invalid duration "8t."`},
		{"pattern :16 a4", `test.mus:1: invalid name ""`},
		{"pattern p h4 - - - - - - -", `test.mus:1: invalid note "h4"`},
		{"pattern p a - - - - - - -", `test.mus:1: invalid note "a"`},
		{"pattern p a10 - - - - - - -", `test.mus:1: invalid note "a10"`},
		{"pattern p a4+ - - - - - - -", `test.mus:1: invalid note ""`},
		{pattern + pattern, `test.mus:2: name "r" already used by a pattern or a phrase`},
		{"pattern p x+c3 - - - - - - -", `test.mus:1: x cannot be part of a chord: "x+c3"`},
		{"pattern p c3+x - - - - - - -", `test.mus:1: x cannot be part of a chord: "c3+x"`},
		{voice + "pattern h x - x - x - x -\ntrack arp h", `test.mus:3: "h" uses x, but voice "arp" is not a drum`},
		{"track arp", "test.mus:1: usage: track"},
		{"track", "test.mus:1: usage: track"},
		{pattern + "track arp r", `test.mus:2: voice "arp" not defined`},
		{voice + "track arp r", `test.mus:2: no pattern or phrase named "r"`},
		{voice + pattern + "track arp r*0", `test.mus:3: invalid repetition in "r*0"`},
		{voice + pattern + "track arp r*x", `test.mus:3: invalid repetition in "r*x"`},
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

func TestSynthVoices(t *testing.T) {
	s := &Score{
		Tempo: 120, // a step is 0.25 s
		Voices: map[string]synth.Voice{
			"a": {Cutoff: 500, Q: 1},
			"b": {Cutoff: 800, Q: 1, HighCut: 100},
		},
		Autos: []Auto{
			{Voice: "b", Param: "hp", From: 100, To: 1000, Steps: 4},
			{Voice: "a", Param: "lp", From: 300, To: 3000, Steps: 8},
			{Voice: "a", Param: "q", From: 1, To: 4, Steps: 4},
			{Voice: "a", Param: "lp", From: 3000, To: 500, Steps: 4},
		},
	}
	want := map[string]synth.Voice{
		"a": {
			Cutoff: 500, Q: 1,
			CutoffAuto: []synth.Ramp{
				{Start: 0, End: 2, From: 300, To: 3000},
				{Start: 2, End: 3, From: 3000, To: 500},          // follows the first lp ramp
				{Start: 3, End: math.Inf(1), From: 500, To: 500}, // then holds
			},
			QAuto: []synth.Ramp{ // q has its own timeline
				{Start: 0, End: 1, From: 1, To: 4},
				{Start: 1, End: math.Inf(1), From: 4, To: 4},
			},
		},
		"b": {
			Cutoff: 800, Q: 1, HighCut: 100,
			HighCutAuto: []synth.Ramp{
				{Start: 0, End: 1, From: 100, To: 1000},
				{Start: 1, End: math.Inf(1), From: 1000, To: 1000},
			},
		},
	}
	if got := s.SynthVoices(); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if s.Voices["a"].CutoffAuto != nil {
		t.Error("SynthVoices modified the score")
	}
}

func TestEvents(t *testing.T) {
	s := &Score{
		Tempo:    120, // a step is 0.25 s
		Patterns: map[string]Pattern{"p": eighths(n(60), nil, n(60, 64), nil, nil, nil, nil, nil)},
		Tracks:   []Track{{Voice: "v", Patterns: []string{"p", "p"}}},
	}
	want := []synth.Event{
		{Note: 60, Start: 0, Dur: 0.25, Velocity: 1, Voice: "v"},
		{Note: 60, Start: 0.5, Dur: 0.25, Velocity: 1, Voice: "v"},
		{Note: 64, Start: 0.5, Dur: 0.25, Velocity: 1, Voice: "v"},
		{Note: 60, Start: 2, Dur: 0.25, Velocity: 1, Voice: "v"},
		{Note: 60, Start: 2.5, Dur: 0.25, Velocity: 1, Voice: "v"},
		{Note: 64, Start: 2.5, Dur: 0.25, Velocity: 1, Voice: "v"},
	}
	if got := s.Events(); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestAutoVolAndPan(t *testing.T) {
	// No filter needed; a fade can reach 0 and a pan can go negative.
	input := "tempo 120\nvoice v saw adsr 0 0 1 0\n" +
		"auto v.vol 1 -> 0 over 4\nauto v.pan -1 -> 0.5 over 8\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	v := s.SynthVoices()["v"]
	wantVol := []synth.Ramp{{Start: 0, End: 1, From: 1, To: 0}, {Start: 1, End: math.Inf(1), From: 0, To: 0}}
	wantPan := []synth.Ramp{{Start: 0, End: 2, From: -1, To: 0.5}, {Start: 2, End: math.Inf(1), From: 0.5, To: 0.5}}
	if !reflect.DeepEqual(v.VolAuto, wantVol) || !reflect.DeepEqual(v.PanAuto, wantPan) {
		t.Errorf("vol %+v\npan %+v\nwant vol %+v\npan %+v", v.VolAuto, v.PanAuto, wantVol, wantPan)
	}
}
