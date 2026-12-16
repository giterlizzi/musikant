package score

import (
	"reflect"
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

func TestInstrument(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  synth.Voice
	}{
		{
			name: "partials with defaults and options",
			input: "instrument campane\n" +
				"  partial sine\n" +
				"  partial sine  ratio 2.76  gain 0.5  decay 2\n" +
				"  partial saw   detune -7.5\n" +
				"  adsr 0.001 0 1 1.5\n" +
				"end\n",
			want: synth.Voice{
				Partials: []synth.Partial{
					{Wave: "sine", Ratio: 1, Gain: 1},
					{Wave: "sine", Ratio: 2.76, Gain: 0.5, Decay: 2},
					{Wave: "saw", Ratio: 1, Gain: 1, Detune: -7.5},
				},
				Attack: 0.001, Sustain: 1, Release: 1.5,
			},
		},
		{
			name: "filter, before or after adsr",
			input: "instrument archi\n" +
				"  lp 2500 q 0.8\n" +
				"  partial triangle\n" +
				"  adsr 0.4 0.3 0.8 0.8\n" +
				"end\n",
			want: synth.Voice{
				Partials: []synth.Partial{{Wave: "triangle", Ratio: 1, Gain: 1}},
				Attack:   0.4, Decay: 0.3, Sustain: 0.8, Release: 0.8,
				Cutoff: 2500, Q: 0.8,
			},
		},
		{
			name:  "high-pass and low-pass make a band",
			input: "instrument b\npartial saw\nhp 300\nadsr 0 0 1 0\nlp 900\nend\n",
			want: synth.Voice{
				Partials: []synth.Partial{{Wave: "saw", Ratio: 1, Gain: 1}},
				Sustain:  1, Cutoff: 900, Q: synth.DefaultQ, HighCut: 300,
			},
		},
		{
			name:  "volume and position",
			input: "instrument p\npartial sine\nadsr 0 0 1 0\nvol 0.5\npan -0.3\nend\n",
			want: synth.Voice{
				Partials: []synth.Partial{{Wave: "sine", Ratio: 1, Gain: 1}},
				Sustain:  1, Vol: 0.5, Pan: -0.3,
			},
		},
		{
			name:  "lp without q gets the default resonance",
			input: "instrument o\npartial square\nadsr 0 0 1 0\nlp 900\nend\n",
			want: synth.Voice{
				Partials: []synth.Partial{{Wave: "square", Ratio: 1, Gain: 1}},
				Sustain:  1, Cutoff: 900, Q: synth.DefaultQ,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Parse("test.mus", strings.NewReader(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			if len(s.Voices) != 1 {
				t.Fatalf("voices = %v", s.Voices)
			}
			for _, got := range s.Voices {
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("\n got  %+v\n want %+v", got, tt.want)
				}
			}
		})
	}
}

func TestInstrumentInUse(t *testing.T) {
	files := map[string]string{
		"brano.mus": "use lib as l\n" +
			"pattern p  c4 - - -  - - - -\n" +
			"track l.organo p\n" +
			"auto l.organo.lp 500 -> 900 over 8\n",
		"lib.mus": "instrument organo\n  partial sine\n  adsr 0 0 1 0\n  lp 700\nend\n",
	}
	s, err := Load("brano.mus", memory(files), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Voices["l.organo"]; !ok {
		t.Errorf("voices = %v, want l.organo", s.Voices)
	}
}

func TestInstrumentErrors(t *testing.T) {
	ok := "instrument i\n  partial sine\n  adsr 0 0 1 0\nend\n"
	tests := []struct {
		input string
		want  string
	}{
		{"instrument\n", "test.mus:1: usage: instrument NAME"},
		{"instrument i\n  partial\n", "test.mus:2: usage: partial WAVE"},
		{"instrument i\n  partial sine ratio\n", "test.mus:2: usage: partial WAVE"},
		{"instrument i\n  partial organ\n", `test.mus:2: unknown waveform "organ"`},
		{"instrument i\n  partial kick\n", `test.mus:2: drums cannot be partials: "kick"`},
		{"instrument i\n  partial sine ratio 0\n", "test.mus:2: ratio must be positive, got 0"},
		{"instrument i\n  partial sine gain -1\n", "test.mus:2: gain must be positive, got -1"},
		{"instrument i\n  partial sine decay 0\n", "test.mus:2: decay must be positive, got 0"},
		{"instrument i\n  partial sine detune x\n", `test.mus:2: detune: invalid number "x"`},
		{"instrument i\n  partial sine pan 1\n", `test.mus:2: unknown partial option "pan"`},
		{"instrument i\n  adsr 0 0 1\n", "test.mus:2: usage: adsr A D S R"},
		{"instrument i\n  adsr 0 0 2 0\n", "test.mus:2: sustain must be between 0 and 1"},
		{"instrument i\n  adsr 0 0 1 0\n  adsr 0 0 1 0\n", `test.mus:3: instrument "i": adsr already given`},
		{"instrument i\n  lp 500\n  lp 600\n", `test.mus:3: instrument "i": lp already given`},
		{"instrument i\n  lp 500 q 0\n", "test.mus:2: q must be positive"},
		{"instrument i\n  lp 500 hp 3\n  hp 4\n", `test.mus:3: instrument "i": hp already given`},
		{"instrument i\n  hp\n", "test.mus:2: usage: hp FREQ"},
		{"instrument i\n  partial saw\n  adsr 0 0 1 0\n  hp 200 q 2\nend\n", `test.mus:5: instrument "i": q without lp`},
		{"instrument i\n  hp 0\n", "test.mus:2: hp must be positive, got 0"},
		{"instrument i\n  hp 100\n  hp 200\n", `test.mus:3: instrument "i": hp already given`},
		{"instrument i\n  vol\n", "test.mus:2: usage: vol V"},
		{"instrument i\n  vol 0\n", "test.mus:2: vol must be positive, got 0"},
		{"instrument i\n  pan 1 2\n", "test.mus:2: usage: pan P"},
		{"instrument i\n  pan -2\n", "test.mus:2: pan must be between -1 (left) and 1 (right), got -2"},
		{"instrument i\n  pan 0.5\n  pan 0.5\n", `test.mus:3: instrument "i": pan already given`},
		{"vol 1\n", "test.mus:1: vol outside an instrument"},
		{"instrument i\nend\n", `test.mus:2: instrument "i" has no partial`},
		{"instrument i\n  partial sine\nend\n", `test.mus:3: instrument "i" has no adsr`},
		{"instrument i\n  partial sine\nend x\n", "test.mus:3: usage: end"},
		{"\ninstrument i\n  partial sine\n", `test.mus:2: instrument "i" without end`},
		{"instrument i\n  instrument j\n", `test.mus:2: instrument "j" inside instrument "i": missing end`},
		{"instrument i\n  tempo 90\n", "test.mus:2: tempo not allowed inside an instrument: only partial, adsr, lp, q, hp, vol, pan, send, glide, vowel, fenv, slope, pw, pwm, vibrato, gm and end"},
		{"instrument i\n  voice v saw adsr 0 0 1 0\n", "test.mus:2: voice not allowed inside an instrument"},
		{"partial sine\n", "test.mus:1: partial outside an instrument"},
		{"adsr 0 0 1 0\n", "test.mus:1: adsr outside an instrument"},
		{ok + ok, `test.mus:5: voice "i" already defined`},
		{"voice i saw adsr 0 0 1 0\n" + ok, `test.mus:2: voice "i" already defined`},
		{ok + "voice i saw adsr 0 0 1 0\n", `test.mus:5: voice "i" already defined`},
		{ok + "section s\n  instrument j\n", "test.mus:6: instrument not allowed inside a section"},
		{ok + "pattern h  x - - -  - - - -\ntrack i h\n", `test.mus:6: "h" uses x, but voice "i" is not a drum`},
		{ok + "auto i.lp 1 -> 2 over 8\n", `test.mus:5: voice "i" has no lp`},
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

func TestInstrumentUnclosedInLibrary(t *testing.T) {
	files := map[string]string{
		"brano.mus": "use lib\n",
		"lib.mus":   "instrument i\n  partial sine\n  adsr 0 0 1 0\n",
	}
	_, err := Load("brano.mus", memory(files), nil)
	want := `lib.mus:1: instrument "i" without end (included from brano.mus:1)`
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
}
