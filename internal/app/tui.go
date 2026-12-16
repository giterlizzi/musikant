package app

import (
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/giterlizzi/musikant/internal/score"
	"github.com/giterlizzi/musikant/internal/synth"
)

// screen shows what musikant is playing, on stderr: stdout is the sound. It
// is drawn with the escape sequences every terminal knows (ANSI), on the
// alternate screen, which gives the terminal back as it was at the end.
type screen struct {
	out      *os.File
	drawn    time.Time
	messages []string // the last ones, without "musikant: "
	partial  string   // a message not ended yet
}

// redraw is how often the screen changes: 20 times a second.
const redraw = 50 * time.Millisecond

// keptMessages is how many messages the screen keeps.
const keptMessages = 50

// Escape sequences.
const (
	reverse = "\x1b[7m"
	bold    = "\x1b[1m"
	dim     = "\x1b[2m"
	plain   = "\x1b[0m"
	alert   = "\x1b[1;37;41m" // bold white on red
)

func openScreen(out *os.File) (*screen, error) {
	if !term.IsTerminal(int(out.Fd())) {
		return nil, fmt.Errorf("--tui draws on stderr: it must be a terminal")
	}
	if err := enableVT(out); err != nil {
		return nil, err
	}
	fmt.Fprint(out, "\x1b[?1049h\x1b[?25l") // alternate screen, no cursor
	return &screen{out: out}, nil
}

// close gives the terminal back and writes the last messages there, so
// that an error stays in sight.
func (s *screen) close() {
	fmt.Fprint(s.out, "\x1b[?25h\x1b[?1049l")
	for _, m := range s.messages[max(0, len(s.messages)-5):] {
		fmt.Fprintf(s.out, "musikant: %s\r\n", m)
	}
}

// Write takes the messages of musikant, one per line.
func (s *screen) Write(p []byte) (int, error) {
	text := s.partial + string(p)
	lines := strings.Split(text, "\n")
	s.partial = lines[len(lines)-1]
	for _, l := range lines[:len(lines)-1] {
		s.messages = append(s.messages, strings.TrimPrefix(strings.TrimRight(l, "\r"), "musikant: "))
	}
	s.messages = s.messages[max(0, len(s.messages)-keptMessages):]
	s.drawn = time.Time{} // a message is shown at once
	return len(p), nil
}

// show draws v, unless the screen changed less than redraw ago.
func (s *screen) show(v view) {
	if time.Since(s.drawn) < redraw {
		return
	}
	s.drawn = time.Now()
	width, height, err := term.GetSize(int(s.out.Fd()))
	if err != nil {
		width, height = 80, 24
	}
	v.messages = s.messages
	lines := draw(v, width, height)
	io.WriteString(s.out, "\x1b[H"+strings.Join(lines, "\x1b[K\r\n")+"\x1b[K\x1b[J")
}

// view is what the screen shows.
type view struct {
	path, title string
	version     string  // of musikant
	artist      string  // and the year: "Nessuno, 2026"
	tempo       float64 // as it plays: the song's times speed
	speed       float64 // 1 at the tempo written; 0 counts as 1
	paused      bool    // the song stands still
	click       bool    // the metronome is on
	help        bool    // the keys in place of the song
	pos, length float64 // seconds; length 0: the song has no rounds
	loop        bool    // the section playing in a loop
	once        bool    // the song ends after the last section
	level       float64 // the peak of the sound, 0..1
	clipped     bool    // the sound clipped a moment ago
	load        float64 // the time of computing over the time of the sound
	parts       []score.Part
	tracks      []score.Playing         // where the tracks are
	chosen      string                  // the track Tab chose, for mute and solo
	muted       map[string]bool         // voices muted
	soloed      map[string]bool         // voices alone
	silent      func(voice string) bool // whether the mixer silences a voice; nil: none does
	source      []string                // the lines of the song
	cover       []string                // the drawing of "cover"; nil: none

	voice      string // the voice of the keys; "" without keys
	voiceOK    bool
	channels   []string         // the MIDI channels with another voice: "2 bass"
	voices     []string         // the voices the keys can play, as musikant voices numbers them; nil without keys
	channelsOf map[string][]int // the MIDI channels played besides 1, by voice
	recording  bool             // a take is being recorded
	octave     int
	gate       float64
	lit        map[int]bool // keys sounding: semitones above the c of the lower row
	played     []int        // the last notes of the keys, oldest first
	failed     string       // the error of the last version saved; "" if good
	messages   []string
}

// draw gives the lines of the screen, each at most width columns.
func draw(v view, width, height int) []string {
	var top, bottom []string

	name := v.title
	if name == "" {
		name = v.path
	}
	program := bold + "musikant" + plain
	if v.version != "" {
		program += " " + dim + v.version + plain
	}
	head := fmt.Sprintf("%s  %s%s%s", program, bold, name, plain)
	if v.artist != "" {
		head += "  " + v.artist
	}
	top = append(top, head+"  "+dim+v.path+plain)
	if v.failed != "" {
		top = append(top, alert+" ERROR "+plain+" "+bold+v.failed+plain+dim+"  (playing the last good version)"+plain)
	}
	top = append(top, position(v, width), meterLine(v.level, v.clipped, v.load))
	part := partAt(v.parts, v.pos)
	if v.parts != nil {
		top = append(top, arrangement(v.parts, part))
	}
	if len(v.tracks) > 0 {
		top = append(top, rule(width, "tracks  Tab: choose  Enter: mute  Backspace: solo"))
		top = append(top, trackLines(v, width, max(minTracks, height/3))...)
	}
	top = append(top, rule(width, v.path))

	if v.voice != "" {
		status := fmt.Sprintf("keys: %s  octave %d  gate %g s  ↑↓: octave", v.voice, v.octave, v.gate)
		if len(v.channels) > 0 {
			status = fmt.Sprintf("keys: %s  MIDI %s  octave %d  gate %g s  ↑↓: octave",
				v.voice, strings.Join(v.channels, ", "), v.octave, v.gate)
		}
		if !v.voiceOK {
			status = fmt.Sprintf("keys: voice %q not in the song", v.voice)
		}
		if v.recording {
			status = plain + alert + " ● REC " + plain + dim + "  *: end the take  " + status
		}
		bottom = append(bottom, rule(width, status))
		bottom = append(bottom, keyboard(v.octave, v.lit)...)
		bottom = append(bottom, playedLine(v.played, width))
	}
	shown := min(3, len(v.messages))
	bottom = append(bottom, rule(width, "messages  ?: help  Ctrl+C: quit"))
	for _, m := range v.messages[len(v.messages)-shown:] {
		bottom = append(bottom, m)
	}
	for range 3 - shown {
		bottom = append(bottom, "")
	}

	rows := max(0, height-len(top)-len(bottom)-1) // the last line stays empty: no scrolling
	section := ""
	if part >= 0 {
		section = v.parts[part].Name
	}
	middle := source(v.source, section, errorLine(v.failed, v.path), rows)
	if v.help {
		middle = helpLines(rows)
	}
	lines := append(top, beside(middle, rightColumn(v, len(middle)), width)...)
	lines = append(lines, bottom...)
	for i, l := range lines {
		lines[i] = clip(l, width)
	}
	return lines[:min(len(lines), max(0, height-1))]
}

// byline is the artist and the year of a song, as far as it says them.
func byline(artist, year string) string {
	switch {
	case artist != "" && year != "":
		return artist + ", " + year
	case artist != "":
		return artist
	}
	return year
}

// position is the line with the time and the section playing.
func position(v view, width int) string {
	if v.length == 0 {
		return "▶ " + clock(v.pos)
	}
	state := "▶"
	if v.paused {
		state = reverse + " paused " + plain
	}
	line := fmt.Sprintf("%s %s / %s  bar %s  tempo %g", state, clock(v.pos), clock(v.length), barBeat(v.pos, v.tempo), v.tempo)
	if v.speed != 0 && v.speed != 1 {
		line += fmt.Sprintf(" %s %d%% %s", reverse, percent(v.speed), plain)
	}
	if v.click {
		line += " " + reverse + " click " + plain
	}
	if i := partAt(v.parts, v.pos); i >= 0 {
		p, next := v.parts[i], v.parts[(i+1)%len(v.parts)]
		then := "then " + next.Name
		if v.once && i == len(v.parts)-1 {
			then = "then the end"
		}
		if v.loop {
			then = reverse + " loop " + plain
		}
		line += fmt.Sprintf("  section %s%s%s %d/%d (bar %s), %s", bold, p.Name, plain, i+1, len(v.parts),
			barBeat(v.pos-p.Start, v.tempo), then)
	}
	// The progress bar only where it fits: bar and beat already say where
	// the song is.
	bar := min(40, width-utf8.RuneCountInString(stripEscapes(line))-4)
	if bar < 10 {
		return line
	}
	done := min(bar, int(float64(bar)*v.pos/v.length))
	return line + "  " + strings.Repeat("█", done) + dim + strings.Repeat("░", bar-done) + plain
}

// barBeat is the bar and the beat at t seconds, counted from 1 in 4/4 as
// the bar lines of phrases are: "21.3" is the third beat of bar 21. The
// tempo is fixed for the whole song, and swing does not move the beats.
func barBeat(t, tempo float64) string {
	// The nanobeat absorbs rounding: the screen at the start of a beat
	// shows that beat, not the end of the one before.
	beats := int(math.Floor(t*tempo/60 + 1e-9))
	beats = max(0, beats)
	return fmt.Sprintf("%d.%d", beats/4+1, beats%4+1)
}

// helpKeys are the keys of --tui and --keys, for the help.
var helpKeys = [][2]string{
	{"←  →", "the section before or after"},
	{"space", "loop the section heard, or no more"},
	{"Home", "back to the start of the section"},
	{"End", "pause, or play again (the keys still play)"},
	{"-  +", "speed: 50%, 75%, 100% of the tempo"},
	{"k", "metronome"},
	{"Tab", "choose a track (Shift+Tab: back)"},
	{"Enter", "mute the track chosen, or no more"},
	{"Backspace", "solo the track chosen, or no more"},
	{"↑  ↓", "octave of the keys (with --keys)"},
	{"PgUp PgDn", "voice of the keys and of MIDI channel 1"},
	{"*", "record what the keys play, as phrases in song.takes.mus"},
	{"?  F1", "this help, or the song again (h too, without --keys)"},
	{"Ctrl+C", "quit"},
}

// helpLines are the keys, in rows lines, in place of the song.
func helpLines(rows int) []string {
	lines := []string{bold + "  keys" + plain}
	for _, k := range helpKeys {
		lines = append(lines, fmt.Sprintf("  %s%-10s%s %s", bold, k[0], plain, k[1]))
	}
	for len(lines) < rows {
		lines = append(lines, "")
	}
	return lines[:max(0, rows)]
}

// partAt is the index of the part playing at t, -1 if none.
func partAt(parts []score.Part, t float64) int {
	for i, p := range parts {
		if p.Start <= t && t < p.End {
			return i
		}
	}
	return -1
}

// arrangement lists the parts, the one playing in reverse.
func arrangement(parts []score.Part, playing int) string {
	words := make([]string, len(parts))
	for i, p := range parts {
		words[i] = p.Name
		if i == playing {
			words[i] = reverse + p.Name + plain
		}
	}
	return "  " + strings.Join(words, " ")
}

// minTracks is how many lines the tracks have at least; on a tall terminal
// they have a third of it.
const minTracks = 8

// trackLines shows where every track is: its patterns, and the steps of
// the one playing, with the step that sounds in reverse. The track chosen
// has ▸; a muted one M, one alone S; a silent one is dim.
//
// They take at most most lines. When they do not fit, the lines show the
// ones around the track chosen, so that Tab reaches them all, and a line
// above and one below count the others.
func trackLines(v view, width, most int) []string {
	first, last := shownTracks(v.tracks, v.chosen, most)
	tracks := v.tracks[first:last]
	name := 0
	for _, p := range tracks {
		name = max(name, utf8.RuneCountInString(p.Voice))
	}
	room := max(0, width-name-6)
	elements := make([]string, len(tracks))
	column := 0 // where the steps start: the same for all
	for i, p := range tracks {
		elements[i] = window(p.Elements, p.Element, room/3)
		column = max(column, utf8.RuneCountInString(stripEscapes(elements[i])))
	}
	var lines []string
	if first > 0 {
		lines = append(lines, fmt.Sprintf("  … %d above", first))
	}
	for i, p := range tracks {
		steps := make([]string, len(p.Steps))
		for j, st := range p.Steps {
			steps[j] = stepName(st)
		}
		cursor, flag := " ", " "
		if p.Voice == v.chosen {
			cursor = "▸"
		}
		switch {
		case v.soloed[p.Voice]:
			flag = bold + "S" + plain
		case v.muted[p.Voice]:
			flag = "M"
		}
		voice := fmt.Sprintf("%-*s", name, p.Voice)
		light := dim + "·" + plain
		if p.Step < len(p.Steps) && len(p.Steps[p.Step].Notes) > 0 {
			light = bold + "●" + plain // the step playing has notes
		}
		if v.silent != nil && v.silent(p.Voice) {
			voice, light = dim+voice+plain, dim+"·"+plain
		}
		pad := strings.Repeat(" ", column-utf8.RuneCountInString(stripEscapes(elements[i])))
		lines = append(lines, fmt.Sprintf("%s%s %s %s %s%s %s│%s %s", cursor, flag, light, voice,
			elements[i], pad, dim, plain, window(steps, p.Step, max(0, room-column-3))))
	}
	if last < len(v.tracks) {
		lines = append(lines, fmt.Sprintf("  … %d more", len(v.tracks)-last))
	}
	return lines
}

// shownTracks is the tracks that fit in most lines, from first to last
// (excluded), with the one chosen among them; each side with hidden tracks
// takes a line to count them.
func shownTracks(tracks []score.Playing, chosen string, most int) (first, last int) {
	n := len(tracks)
	if n <= most {
		return 0, n
	}
	c := max(0, slices.IndexFunc(tracks, func(p score.Playing) bool { return p.Voice == chosen }))
	size := most - 1 // a line for the hidden ones below, or above
	first = max(0, min(c-size/2, n-size))
	if first > 0 && first+size < n { // hidden on both sides: one line less
		size--
		first = max(0, min(c-size/2, n-size))
	}
	return first, first + size
}

// window joins words with a space, the word cur in reverse. When they do
// not fit in width columns, it leaves out the first ones, so that cur
// stays in sight; "…" says so.
func window(words []string, cur, width int) string {
	from := 0
	for from < cur && utf8.RuneCountInString(strings.Join(words[from:cur+1], " ")) > width-2 {
		from++
	}
	shown := slices.Clone(words[from:])
	shown[cur-from] = reverse + shown[cur-from] + plain
	text := strings.Join(shown, " ")
	if from > 0 {
		text = "… " + text
	}
	return clip(text, width)
}

// stepName writes a step as in a pattern: a note, a chord, "x", "-",
// a bend "c4>e4".
func stepName(st score.Step) string {
	if len(st.Notes) == 0 {
		return "-"
	}
	names := make([]string, len(st.Notes))
	for i, n := range st.Notes {
		names[i] = noteName(n)
	}
	text := strings.Join(names, "+")
	if st.Bend != 0 {
		text += ">" + noteName(st.Notes[0]+st.Bend)
	}
	return text
}

// noteName is the name of a note number: 60 is c4.
func noteName(n int) string {
	if n == synth.Hit {
		return "x"
	}
	return fmt.Sprint(noteNames[n%12], n/12-1)
}

// rule is a line across the screen with a label.
func rule(width int, label string) string {
	head := "── " + label + " "
	return dim + head + strings.Repeat("─", max(0, width-utf8.RuneCountInString(head))) + plain
}

// source shows rows lines of the song: from the section playing, in
// reverse, or from the top. A line with an error is in red, and in sight.
func source(lines []string, section string, errLine, rows int) []string {
	first, last := sectionLines(lines, section)
	start := 0
	switch {
	case errLine >= 0:
		start = max(0, min(errLine-rows/2, len(lines)-rows))
	case first >= 0:
		start = max(0, min(first-1, len(lines)-rows))
	}
	out := make([]string, 0, rows)
	for i := start; i < len(lines) && len(out) < rows; i++ {
		text := strings.ReplaceAll(lines[i], "\t", "    ")
		switch {
		case i == errLine:
			out = append(out, fmt.Sprintf("%s%4d %s%s", alert, i+1, text, plain))
		case first <= i && i <= last:
			out = append(out, fmt.Sprintf("%s%4d %s%s", reverse, i+1, text, plain))
		default:
			out = append(out, fmt.Sprintf("%s%4d%s %s", dim, i+1, plain, text))
		}
	}
	for len(out) < rows {
		out = append(out, "")
	}
	return out
}

// errorLine is the line, from 0, of an error in the song itself, as
// "brano.mus:12: ..."; -1 if the error is elsewhere, in a file it uses.
func errorLine(failed, path string) int {
	rest, ok := strings.CutPrefix(failed, path+":")
	if !ok {
		return -1
	}
	num, _, _ := strings.Cut(rest, ":")
	n, err := strconv.Atoi(num)
	if err != nil || n < 1 {
		return -1
	}
	return n - 1
}

// sectionLines finds a section in the text of the song: the lines, from
// 0, of "section NAME" and of its "end". A section made by a macro is the
// line of the call that has its name as first argument, "strofa(intro,
// ...)". -1, -1 if it is in neither form.
func sectionLines(lines []string, name string) (first, last int) {
	if name == "" {
		return -1, -1
	}
	for i, l := range lines {
		f := strings.Fields(l)
		if len(f) >= 2 && f[0] == "section" && f[1] == name {
			for j := i + 1; j < len(lines); j++ {
				if g := strings.Fields(lines[j]); len(g) > 0 && g[0] == "end" {
					return i, j
				}
			}
			return i, len(lines) - 1
		}
	}
	for i, l := range lines {
		_, args, ok := strings.Cut(l, "(")
		if !ok || len(fields(l)) == 0 || fields(l)[0] == "macro" {
			continue
		}
		arg, _, _ := strings.Cut(args, ",")
		arg, _, _ = strings.Cut(arg, ")")
		if strings.TrimSpace(arg) == name {
			return i, i
		}
	}
	return -1, -1
}

// fields splits a line without its comment.
func fields(line string) []string {
	line, _, _ = strings.Cut(line, "#")
	return strings.Fields(line)
}

// keyboard draws the keys of the PC as a piano keyboard: the black keys,
// the white keys, and the notes under them. A key that sounds is in
// reverse. From c4 on it shows the upper row, which goes further.
func keyboard(octave int, lit map[int]bool) []string {
	const lowerRow, upperRow = "zsxdcvgbhnjm", "q2w3er5t6y7ui9o0p"
	key := func(n int) string {
		if n < 12 {
			return lowerRow[n : n+1]
		}
		return upperRow[n-12 : n-11]
	}
	mark := func(n int, s string) string {
		if lit[n] {
			return reverse + s + plain
		}
		return s
	}
	// A white key takes three columns and a space; a black one sits on
	// that space.
	black, white, names := " ", " ", " "
	for n := range len(upperRow) + 12 {
		if isBlack(n) {
			continue
		}
		white += mark(n, " "+key(n)+" ") + " "
		label := noteNames[n%12]
		if n%12 == 0 {
			label += fmt.Sprint(octave + n/12)
		}
		names += fmt.Sprintf("%-4s", label)
		black += "   "
		if n+1 < len(upperRow)+12 && isBlack(n+1) {
			black += mark(n+1, key(n+1))
		} else {
			black += " "
		}
	}
	return []string{black, white, dim + names + plain}
}

// playedLine is the last notes of the keys, written as in a song, to
// copy them: the newest ones, as many as the width holds.
func playedLine(notes []int, width int) string {
	const label = " played: "
	if len(notes) == 0 {
		return dim + label + "the notes you play, to copy into the song" + plain
	}
	line := ""
	for _, note := range slices.Backward(notes) {
		next := noteName(note) + " " + line
		if len(label)+len(next) > width {
			break
		}
		line = next
	}
	return dim + label + plain + bold + strings.TrimSpace(line) + plain
}

func isBlack(semitone int) bool {
	switch semitone % 12 {
	case 1, 3, 6, 8, 10:
		return true
	}
	return false
}

var noteNames = [12]string{"c", "c#", "d", "d#", "e", "f", "f#", "g", "g#", "a", "a#", "b"}

// clip cuts a line to width columns; escape sequences take none.
func clip(s string, width int) string {
	var b strings.Builder
	cols, escape := 0, false
	for _, r := range s {
		switch {
		case escape:
			escape = r != 'm'
		case r == 0x1b:
			escape = true
		default:
			if cols == width {
				return b.String() + plain
			}
			cols++
		}
		b.WriteRune(r)
	}
	return b.String()
}

// stripEscapes leaves the text of a line, without escape sequences.
func stripEscapes(s string) string {
	var b strings.Builder
	escape := false
	for _, r := range s {
		switch {
		case escape:
			escape = r != 'm'
		case r == 0x1b:
			escape = true
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
