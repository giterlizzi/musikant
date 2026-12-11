package score

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

// head defines a voice with a filter and two patterns of 8 steps.
const head = "voice v saw adsr 0 0 1 0 lp 500\n" +
	"voice w saw adsr 0 0 1 0\n" +
	"pattern a  c4 - - -  - - - -\n" +
	"pattern b  e4 - - -  - - - -\n"

func TestSections(t *testing.T) {
	input := head +
		"title  Una prova,  con spazi\n" +
		"section intro\n" +
		"  track v  a\n" +
		"  track w  b\n" +
		"end\n" +
		"section tema   # a comment\n" +
		"  track v  a b\n" +
		"end\n" +
		"arrangement intro tema*2 intro\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != "Una prova, con spazi" {
		t.Errorf("title = %q", s.Title)
	}
	want := map[string]Section{
		"intro": {Tracks: []Track{{"v", []string{"a"}}, {"w", []string{"b"}}}, Ticks: 192},
		"tema":  {Tracks: []Track{{"v", []string{"a", "b"}}}, Ticks: 384},
	}
	if !reflect.DeepEqual(s.Sections, want) {
		t.Errorf("sections:\n got  %+v\n want %+v", s.Sections, want)
	}
	if got := []string{"intro", "tema", "tema", "intro"}; !reflect.DeepEqual(s.Arrangement, got) {
		t.Errorf("arrangement = %v", s.Arrangement)
	}

	// tempo 120: a step is 0.25 s, intro lasts 2 s, tema 4 s
	var starts []float64
	for _, e := range s.Events() {
		starts = append(starts, e.Start)
	}
	wantStarts := []float64{
		0, 0, // intro: v and w
		2, 4, // tema
		6, 8, // tema again
		10, 10, // intro again
	}
	if !reflect.DeepEqual(starts, wantStarts) {
		t.Errorf("event starts = %v, want %v", starts, wantStarts)
	}
}

func TestSectionAutomation(t *testing.T) {
	input := head +
		"section uno\n" +
		"  track v  a a\n" +
		"  auto v.lp 300 -> 600 over 4\n" +
		"  auto v.lp 600 -> 900 over 4\n" +
		"end\n" +
		"section due\n" +
		"  track v  a\n" +
		"end\n" +
		"arrangement uno due uno\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	// uno lasts 4 s, due 2 s. In uno the ramps start with the section and
	// hold to its end; in due, without automation, lp is the voice's 500.
	want := []synth.Ramp{
		{Start: 0, End: 1, From: 300, To: 600},
		{Start: 1, End: 2, From: 600, To: 900},
		{Start: 2, End: 4, From: 900, To: 900},
		{Start: 6, End: 7, From: 300, To: 600},
		{Start: 7, End: 8, From: 600, To: 900},
		{Start: 8, End: 10, From: 900, To: 900},
	}
	if got := s.SynthVoices()["v"].CutoffAuto; !reflect.DeepEqual(got, want) {
		t.Errorf("ramps:\n got  %+v\n want %+v", got, want)
	}
}

func TestSectionErrors(t *testing.T) {
	sec := "section s\n  track v a\nend\n"
	tests := []struct {
		input string
		want  string
	}{
		{"section\n", "test.mus:1: usage: section NAME"},
		{"section a b\n", "test.mus:1: usage: section NAME"},
		{"end\n", "test.mus:1: end without section, instrument or macro"},
		{"section s\nend x\n", "test.mus:2: usage: end"},
		{"section s\nend\n", `test.mus:2: section "s" is empty`},
		{head + "section s\n  track v a\n", `test.mus:5: section "s" without end`},
		{head + "section s\n  section t\n", `test.mus:6: section "t" inside section "s": missing end`},
		{head + sec + "section s\n", `test.mus:8: section "s" already defined`},
		{head + "section s\n  pattern c - - - - - - - -\n", `test.mus:6: pattern not allowed inside a section: only track, auto and end`},
		{head + "section s\n  tempo 90\n", `test.mus:6: tempo not allowed inside a section`},
		{head + "section s\n  arrangement s\n", `test.mus:6: arrangement not allowed inside a section`},
		{
			head + "phrase f c4:8 c4:4\nsection s\n  track v a\n  track w f\nend\n",
			`test.mus:9: section "s": tracks of different length: v 8 eighths, w 3 eighths`,
		},
		{
			head + "phrase f c4:16\nsection s\n  track v a\n  track w f\nend\n",
			`test.mus:9: section "s": tracks of different length: v 8 eighths, w 0.5 eighths`,
		},
		{
			head + "section s\n  track v a\n  auto v.lp 1 -> 2 over 6\n  auto v.lp 2 -> 1 over 4\nend\n",
			`test.mus:9: section "s": automation of v.lp lasts 10 eighths, the section 8 eighths`,
		},
		{head + sec, "test.mus: sections defined but no arrangement"},
		{head + sec + "arrangement\n", "test.mus:8: usage: arrangement section..."},
		{head + sec + "arrangement t\n", `test.mus:8: section "t" not defined`},
		{head + sec + "arrangement s*0\n", `test.mus:8: invalid repetition in "s*0"`},
		{head + sec + "arrangement s\narrangement s\n", "test.mus:9: arrangement already defined"},
		{head + "track v a\n" + sec + "arrangement s\n", "test.mus:9: arrangement in a song with track or auto outside sections"},
		{head + "auto v.lp 1 -> 2 over 8\n" + sec + "arrangement s\n", "test.mus:9: arrangement in a song with track or auto outside sections"},
		{head + sec + "arrangement s\ntrack v a\n", "test.mus:9: track outside sections in a song with an arrangement"},
		{head + sec + "arrangement s\nauto v.lp 1 -> 2 over 8\n", "test.mus:9: auto outside sections in a song with an arrangement"},
		{"title\n", "test.mus:1: usage: title TEXT"},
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

func TestSectionsInLibrary(t *testing.T) {
	for _, d := range []string{"title x", "section s", "arrangement s"} {
		files := map[string]string{"brano.mus": "use lib\n", "lib.mus": d + "\n"}
		_, err := Load("brano.mus", memory(files), nil)
		word := strings.Fields(d)[0]
		want := "lib.mus:1: " + word + " not allowed in an included file: it belongs in the song (included from brano.mus:1)"
		if err == nil || err.Error() != want {
			t.Errorf("%q in a library:\n got  %v\n want %q", d, err, want)
		}
	}
}

func TestSectionAt(t *testing.T) {
	input := "tempo 120\nvoice v saw adsr 0 0 1 0\npattern p c3 - - -\n" +
		"section a\n  track v p\nend\nsection b\n  track v p*2\nend\n" +
		"arrangement a b a\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	// At 120 a step is a quarter of a second: a lasts 1 s, b 2 s.
	tests := []struct {
		t     float64
		name  string
		start float64
	}{
		{0, "a", 0}, {0.9, "a", 0}, {1, "b", 1}, {2.9, "b", 1}, {3.5, "a", 3}, {4, "", 0},
	}
	for _, tt := range tests {
		if name, start := s.SectionAt(tt.t); name != tt.name || start != tt.start {
			t.Errorf("SectionAt(%v) = %q %v, want %q %v", tt.t, name, start, tt.name, tt.start)
		}
	}
	if got := s.Length(); got != 4 {
		t.Errorf("length = %v s, want 4", got)
	}
	plain, _ := Parse("test.mus", strings.NewReader("tempo 120\nvoice v saw adsr 0 0 1 0\npattern p c3\npattern q c3 - - - - -\ntrack v p\ntrack v q\n"))
	if got := plain.Length(); got != 1.5 {
		t.Errorf("length without sections = %v s, want the longest track, 1.5", got)
	}
	if name, start := plain.SectionAt(0.1); name != "" || start != 0 {
		t.Errorf("without sections: %q %v, want \"\" 0", name, start)
	}
}

func TestParts(t *testing.T) {
	input := "tempo 120\nvoice v saw adsr 0 0 1 0\npattern a c3 c3 c3 c3 c3 c3 c3 c3\n" +
		"section uno\n  track v a\nend\nsection due\n  track v a*2\nend\narrangement uno due*2 uno\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	want := []Part{{"uno", 0, 2}, {"due", 2, 6}, {"due", 6, 10}, {"uno", 10, 12}}
	if got := s.Parts(); !slices.Equal(got, want) {
		t.Errorf("parts = %v, want %v", got, want)
	}
}

func TestPlayingAt(t *testing.T) {
	input := "tempo 120\nvoice v saw adsr 0 0 1 0\nvoice w saw adsr 0 0 1 0\n" +
		"pattern a c3 d3 e3 f3\npattern b g3 - - -\nphrase f c4:2 d4:4 e4:4\n" +
		"section uno\n  track v a b(+2)\n  track w f\nend\n" +
		"section due\n  track v b*4\n  track w f f\nend\narrangement uno due\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	// An eighth lasts 0.25 s: uno lasts 2 s, due 4 s.
	tests := []struct {
		t    float64
		want string // voice element step, for every track
	}{
		{0, "v a 0, w f 0"},
		{0.6, "v a 2, w f 0"},
		{1.1, "v b(+2) 0, w f 1"},
		{1.9, "v b(+2) 3, w f 2"},
		{2, "v b 0, w f 0"},
		{5.5, "v b 2, w f 2"},
		{6, ""},
	}
	for _, tt := range tests {
		var got []string
		for _, p := range s.PlayingAt(tt.t) {
			got = append(got, fmt.Sprintf("%s %s %d", p.Voice, p.Elements[p.Element], p.Step))
		}
		if g := strings.Join(got, ", "); g != tt.want {
			t.Errorf("at %v: %q, want %q", tt.t, g, tt.want)
		}
	}
	if p := s.PlayingAt(1.1)[0]; p.Steps[0].Notes[0] != 57 { // g3 + 2 = a3
		t.Errorf("transformed steps: %v", p.Steps[0].Notes)
	}
}
