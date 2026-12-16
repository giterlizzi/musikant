package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/giterlizzi/musikant/internal/score"
	"github.com/giterlizzi/musikant/internal/synth"
)

var songText = strings.Split(`title Prova
tempo 120
voice v saw adsr 0 0 1 0
pattern a c3 e3 g3 c4
section uno
  track v a
end
section due
  track v a*2
end
macro m(nome)
  section $nome
    track v a
  end
end
m(tre)
# m(quattro) is a comment
arrangement uno due tre`, "\n")

func testView() view {
	return view{
		path: "prova.mus", version: "v1.2.0", title: "Prova", tempo: 120, pos: 3, length: 6,
		parts: []score.Part{{Name: "uno", Start: 0, End: 2}, {Name: "due", Start: 2, End: 6}},
		tracks: []score.Playing{
			{Voice: "v", Elements: []string{"a", "a"}, Element: 1, Steps: score.Pattern{
				{Notes: []int{48}}, {Notes: []int{52}}, {Notes: []int{55}}, {Notes: []int{60}}}, Step: 2},
			{Voice: "drums", Elements: []string{"b"}, Steps: score.Pattern{{Notes: []int{synth.Hit}}, {}}, Step: 1},
		},
		source: songText, voice: "v", voiceOK: true, octave: 3, gate: 0.3,
		lit: map[int]bool{0: true, 13: true}, played: []int{48, 61}, messages: []string{"playing prova.mus"},
	}
}

func TestDrawFits(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {40, 10}, {200, 60}, {10, 3}, {0, 0}} {
		width, height := size[0], size[1]
		lines := draw(testView(), width, height)
		if len(lines) > max(0, height-1) {
			t.Errorf("%dx%d: %d lines", width, height, len(lines))
		}
		for _, l := range lines {
			if n := utf8.RuneCountInString(stripEscapes(l)); n > width {
				t.Errorf("%dx%d: line of %d columns: %q", width, height, n, stripEscapes(l))
			}
		}
	}
}

func TestDrawTheEnd(t *testing.T) {
	// Played once, the last section is followed by the end, not the first.
	v := testView()
	v.once = true
	screen := strings.Join(draw(v, 100, 30), "\n")
	if !strings.Contains(screen, "2/2 (bar 1.3), then the end") {
		t.Errorf("screen:\n%s\nwant the end after the last section", screen)
	}
}

func TestDrawShowsTheSection(t *testing.T) {
	screen := strings.Join(draw(testView(), 100, 30), "\n")
	for _, want := range []string{
		reverse + "   8 section due",      // the section playing, in reverse
		reverse + "due" + plain,           // in the arrangement
		"0:03 / 0:06  bar 2.3  tempo 120", // 6 beats: the third of bar 2
		"section " + bold + "due" + plain + " 2/2 (bar 1.3), then uno",
		reverse + " z " + plain, // c3, the key pressed
		reverse + "2" + plain,   // c#4, a black key of the upper row
		bold + "musikant" + plain + " " + dim + "v1.2.0" + plain + "  " + bold + "Prova", // the version beside the name
		"keys: v  octave 3",
		"played: " + plain + bold + "c3 c#4" + plain, // to copy into the song
		"playing prova.mus",
		bold + "●" + plain + " v     a " + reverse + "a" + plain + " ", // it sounds; the second a plays
		"c3 e3 " + reverse + "g3" + plain + " c4",                      // its third step
		dim + "·" + plain + " drums " + reverse + "b" + plain,          // a rest: silent
		"x " + reverse + "-" + plain,
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("missing %q in:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, reverse+"   5 section uno") {
		t.Error("the section not playing is in reverse")
	}
}

func TestDrawMIDIChannels(t *testing.T) {
	v := testView()
	v.channels = []string{"2 bass", "3 pad"}
	if screen := strings.Join(draw(v, 100, 30), "\n"); !strings.Contains(screen, "keys: v  MIDI 2 bass, 3 pad  octave 3") {
		t.Errorf("screen:\n%s", screen)
	}
}

func TestVoicePanel(t *testing.T) {
	v := view{voice: "c", voices: []string{"a", "bass", "c", "d", "e"}, channelsOf: map[string][]int{"bass": {2, 4}}}
	want := []string{
		dim + "voices  PgUp PgDn" + plain,
		"  1 a    ",
		"  2 bass  ch 2,4",
		reverse + "  3 c    " + plain,
		"  4 d    ",
		"  5 e    ",
	}
	if got := voicePanel(v, 10); !slices.Equal(got, want) {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	// Three rows: the voices around the chosen one.
	if got := voicePanel(v, 3); !slices.Equal(got, []string{want[0], want[2], want[3]}) {
		t.Errorf("3 rows: %q", got)
	}
	v.voice = "e"
	if got := voicePanel(v, 3); !slices.Equal(got, []string{want[0], want[4], reverse + "  5 e    " + plain}) {
		t.Errorf("3 rows, the last: %q", got)
	}
	// A voice not in the song: none in reverse.
	v.voice = "x"
	if got := voicePanel(v, 10); slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, reverse) }) {
		t.Errorf("not in the song: %q", got)
	}
}

func TestDrawVoicePanel(t *testing.T) {
	v := testView()
	v.voices = []string{"drums", "v"}
	screen := strings.Join(draw(v, 100, 30), "\n")
	if !strings.Contains(screen, "voices  PgUp PgDn") || !strings.Contains(screen, reverse+"  2 v     "+plain) {
		t.Errorf("screen:\n%s", screen)
	}
	if screen := strings.Join(draw(v, 60, 30), "\n"); strings.Contains(screen, "PgUp PgDn") {
		t.Errorf("no room for the panel:\n%s", screen)
	}
}

func TestDrawWithoutKeysAndSections(t *testing.T) {
	v := view{path: "x.mus", source: []string{"voice v saw adsr 0 0 1 0"}}
	screen := strings.Join(draw(v, 80, 20), "\n")
	if strings.Contains(screen, "keys:") || !strings.Contains(screen, "▶ 0:00") || strings.Contains(screen, "loop") {
		t.Errorf("screen:\n%s", screen)
	}
}

func TestSectionLines(t *testing.T) {
	tests := []struct {
		name        string
		first, last int
	}{
		{"uno", 4, 6},
		{"due", 7, 9},
		{"tre", 15, 15},
		{"quattro", -1, -1},
		{"nome", -1, -1},
		{"cinque", -1, -1},
		{"", -1, -1},
	}
	for _, tt := range tests {
		if first, last := sectionLines(songText, tt.name); first != tt.first || last != tt.last {
			t.Errorf("%q: %d %d, want %d %d", tt.name, first, last, tt.first, tt.last)
		}
	}
}

func TestClip(t *testing.T) {
	tests := []struct {
		in    string
		width int
		want  string
	}{
		{"abc", 5, "abc"},
		{"abcdef", 3, "abc" + plain},
		{reverse + "abc" + plain + "de", 4, reverse + "abc" + plain + "d" + plain},
		{"██░░", 2, "██" + plain},
	}
	for _, tt := range tests {
		if got := clip(tt.in, tt.width); got != tt.want {
			t.Errorf("clip(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
		}
	}
}

func TestScreenMessages(t *testing.T) {
	var s screen
	s.Write([]byte("musikant: one\nmusikant: tw"))
	s.Write([]byte("o\n"))
	if len(s.messages) != 2 || s.messages[0] != "one" || s.messages[1] != "two" {
		t.Errorf("messages = %q", s.messages)
	}
}

func TestWindow(t *testing.T) {
	words := []string{"aa", "bb", "cc", "dd", "ee", "ff"}
	tests := []struct {
		cur, width int
		want       string
	}{
		{1, 40, "aa [bb] cc dd ee ff"},
		{4, 12, "… cc dd [ee] f"},
		{0, 6, "[aa] bb "},
	}
	for _, tt := range tests {
		got := strings.NewReplacer(reverse, "[", plain, "]").Replace(window(words, tt.cur, tt.width))
		got = strings.TrimSuffix(got, "]") // clip ends with plain
		want := strings.TrimSuffix(tt.want, "]")
		if got != want {
			t.Errorf("window(%d, %d) = %q, want %q", tt.cur, tt.width, got, want)
		}
	}
}

func TestStepName(t *testing.T) {
	tests := []struct {
		step score.Step
		want string
	}{
		{score.Step{}, "-"},
		{score.Step{Notes: []int{60}}, "c4"},
		{score.Step{Notes: []int{61, 64, 68}}, "c#4+e4+g#4"},
		{score.Step{Notes: []int{synth.Hit}}, "x"},
		{score.Step{Notes: []int{60}, Bend: 4}, "c4>e4"},
		{score.Step{Notes: []int{12}}, "c0"},
	}
	for _, tt := range tests {
		if got := stepName(tt.step); got != tt.want {
			t.Errorf("%+v: %q, want %q", tt.step, got, tt.want)
		}
	}
}

func TestTrackLinesManyTracks(t *testing.T) {
	var tracks []score.Playing
	for i := range 12 {
		tracks = append(tracks, score.Playing{Voice: fmt.Sprint("v", i), Elements: []string{"a"}, Steps: score.Pattern{{}}})
	}
	// 24 rows: eight lines for the tracks, seven tracks and the count.
	v := view{path: "x.mus", length: 1, tracks: tracks}
	screen := stripEscapes(strings.Join(draw(v, 80, 24), "\n"))
	if !strings.Contains(screen, "· v6 ") || strings.Contains(screen, "· v7 ") || !strings.Contains(screen, "… 5 more") {
		t.Errorf("screen:\n%s", screen)
	}
	// The track chosen is in sight, the hidden ones counted.
	v.chosen = "v9"
	screen = stripEscapes(strings.Join(draw(v, 80, 24), "\n"))
	if !strings.Contains(screen, "▸  · v9 ") || !strings.Contains(screen, "… 5 above") || strings.Contains(screen, "more") {
		t.Errorf("screen:\n%s", screen)
	}
	// 60 rows: a third of them, all twelve.
	screen = stripEscapes(strings.Join(draw(v, 80, 60), "\n"))
	if !strings.Contains(screen, "· v11 ") || strings.Contains(screen, "…") {
		t.Errorf("screen:\n%s", screen)
	}
}

func TestShownTracks(t *testing.T) {
	var tracks []score.Playing
	for i := range 12 {
		tracks = append(tracks, score.Playing{Voice: fmt.Sprint("v", i)})
	}
	for _, tt := range []struct {
		chosen      string
		most        int
		first, last int
	}{
		{"", 20, 0, 12},   // they fit
		{"", 8, 0, 7},     // none chosen: from the top, one line for the count
		{"v2", 8, 0, 7},   // near the top
		{"v6", 8, 3, 9},   // in the middle: a line above, a line below
		{"v11", 8, 5, 12}, // the last: one line for those above
	} {
		first, last := shownTracks(tracks, tt.chosen, tt.most)
		if first != tt.first || last != tt.last {
			t.Errorf("%q in %d lines: %d-%d, want %d-%d", tt.chosen, tt.most, first, last, tt.first, tt.last)
		}
		lines := last - first
		if first > 0 {
			lines++
		}
		if last < len(tracks) {
			lines++
		}
		if lines > tt.most {
			t.Errorf("%q: %d lines, more than %d", tt.chosen, lines, tt.most)
		}
	}
}

func TestDrawCover(t *testing.T) {
	v := testView()
	plainScreen := strings.Join(draw(v, 100, 30), "\n")
	v.cover = []string{"  /\\", " (kl)", "  \\/"}
	screen := stripEscapes(strings.Join(draw(v, 100, 30), "\n"))
	if !strings.Contains(screen, "(kl)") {
		t.Errorf("cover not shown:\n%s", screen)
	}
	// Not enough room for the song and the cover: the song wins.
	if narrow := stripEscapes(strings.Join(draw(v, 50, 30), "\n")); strings.Contains(narrow, "(kl)") {
		t.Errorf("cover on a narrow screen:\n%s", narrow)
	}
	// Without a cover the screen is as it was.
	v.cover = nil
	if got := strings.Join(draw(v, 100, 30), "\n"); got != plainScreen {
		t.Error("the screen changed without a cover")
	}
}

func TestDrawByline(t *testing.T) {
	v := testView()
	v.title, v.artist = "Onde corte", byline("Nessuno", "2026")
	head := stripEscapes(draw(v, 100, 30)[0])
	if !strings.HasPrefix(head, "musikant v1.2.0  Onde corte  Nessuno, 2026  prova.mus") {
		t.Errorf("first line %q", head)
	}
	for _, tt := range [][3]string{{"A", "", "A"}, {"", "1982", "1982"}, {"", "", ""}} {
		if got := byline(tt[0], tt[1]); got != tt[2] {
			t.Errorf("byline(%q, %q) = %q, want %q", tt[0], tt[1], got, tt[2])
		}
	}
}

func TestPlayedLine(t *testing.T) {
	notes := []int{60, 62, 64, 65, 67, 69, 71, 72}
	tests := []struct {
		notes []int
		width int
		want  string
	}{
		{notes, 80, " played: c4 d4 e4 f4 g4 a4 b4 c5"},
		{notes, 20, " played: a4 b4 c5"}, // the newest ones
		{notes, 5, " played: "},
		{nil, 80, " played: the notes you play, to copy into the song"},
	}
	for _, tt := range tests {
		if got := stripEscapes(playedLine(tt.notes, tt.width)); got != tt.want {
			t.Errorf("%v, %d: got %q, want %q", tt.notes, tt.width, got, tt.want)
		}
	}
}

func TestDrawFailed(t *testing.T) {
	v := testView()
	if screen := stripEscapes(strings.Join(draw(v, 100, 30), "\n")); strings.Contains(screen, "ERROR") {
		t.Errorf("an error without one:\n%s", screen)
	}
	v.failed = "prova.mus:7: bar check 1: 1/8 too much in the bar"
	lines := draw(v, 100, 30)
	want := alert + " ERROR " + plain + " " + bold + v.failed + plain
	if !strings.HasPrefix(lines[1], want) {
		t.Errorf("second line %q, want it to start with %q", lines[1], want)
	}
	if got := stripEscapes(lines[1]); !strings.HasSuffix(got, "(playing the last good version)") {
		t.Errorf("second line %q", got)
	}
}

func TestDrawLoop(t *testing.T) {
	v := testView()
	screen := strings.Join(draw(v, 100, 30), "\n")
	if !strings.Contains(screen, "2/2 (bar 1.3), then uno") || !strings.Contains(screen, "messages  ?: help  Ctrl+C: quit") {
		t.Errorf("without the loop:\n%s", screen)
	}
	v.loop = true
	screen = strings.Join(draw(v, 100, 30), "\n")
	if !strings.Contains(screen, "2/2 (bar 1.3), "+reverse+" loop "+plain) {
		t.Errorf("with the loop:\n%s", screen)
	}
}

func TestErrorLine(t *testing.T) {
	for _, tt := range []struct {
		failed, path string
		want         int
	}{
		{"prova.mus:7: bar check 1: 1/8 too much", "prova.mus", 6},
		{"/a/b/prova.mus:12: usage: track VOICE pattern...", "/a/b/prova.mus", 11},
		{"lib.mus:3: unknown directive", "prova.mus", -1}, // in a file the song uses
		{"prova.mus: no such file", "prova.mus", -1},
		{"", "prova.mus", -1},
	} {
		if got := errorLine(tt.failed, tt.path); got != tt.want {
			t.Errorf("%q: %d, want %d", tt.failed, got, tt.want)
		}
	}
}

func TestDrawShowsTheErrorLine(t *testing.T) {
	// The error at line 16, far below the section playing: in sight, in red.
	v := testView()
	v.pos = 0.5 // section uno, at the top
	v.failed = "prova.mus:16: unknown voice"
	screen := strings.Join(draw(v, 100, 22), "\n")
	if want := alert + "  16 m(tre)" + plain; !strings.Contains(screen, want) {
		t.Errorf("screen:\n%s\nwant %q", screen, want)
	}
}

func TestDrawMixer(t *testing.T) {
	v := testView()
	v.chosen = "drums"
	v.soloed = map[string]bool{"drums": true}
	v.muted = map[string]bool{"v": true}
	v.silent = func(voice string) bool { return voice != "drums" }
	screen := strings.Join(draw(v, 100, 30), "\n")
	for _, want := range []string{
		" M " + dim + "·" + plain + " " + dim + "v    " + plain,                        // muted, and silent
		"▸" + bold + "S" + plain + " " + dim + "·" + plain + " drums " + reverse + "b", // chosen, alone, heard
		"Tab: choose  Enter: mute  Backspace: solo",
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("missing %q in:\n%s", want, screen)
		}
	}
}

func TestBarBeat(t *testing.T) {
	tests := []struct {
		t, tempo float64
		want     string
	}{
		{0, 120, "1.1"},
		{0.49, 120, "1.1"},
		{0.5, 120, "1.2"},
		{1.9999999999, 120, "2.1"}, // rounding at the start of a bar
		{2, 120, "2.1"},
		{10.5, 120, "6.2"},
		{60, 90, "23.3"}, // 90 beats: 22 bars and 2 beats
		{-0.1, 120, "1.1"},
	}
	for _, tt := range tests {
		if got := barBeat(tt.t, tt.tempo); got != tt.want {
			t.Errorf("barBeat(%g, %g) = %q, want %q", tt.t, tt.tempo, got, tt.want)
		}
	}
}

func TestDrawStates(t *testing.T) {
	v := testView()
	v.paused, v.click, v.speed = true, true, 0.5
	screen := strings.Join(draw(v, 120, 30), "\n")
	for _, want := range []string{
		reverse + " paused " + plain + " 0:03 / 0:06",
		"tempo 120 " + reverse + " 50% " + plain + " " + reverse + " click " + plain,
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("missing %q in:\n%s", want, screen)
		}
	}
	// The help takes the place of the song.
	v.help = true
	screen = stripEscapes(strings.Join(draw(v, 120, 30), "\n"))
	if !strings.Contains(screen, "End        pause, or play again") || strings.Contains(screen, "arrangement uno due tre") {
		t.Errorf("help:\n%s", screen)
	}
	if lines := draw(v, 120, 30); len(lines) != 29 {
		t.Errorf("%d lines with the help, not 29", len(lines))
	}
}
