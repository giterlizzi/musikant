package app

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/giterlizzi/musikant/internal/synth"
)

// A take is what the keys play while recording, written down as phrases
// to copy into the song: one per voice, rounded to a grid of sixteenths,
// over whole bars of 4/4 counted from the start of the song, as the
// metronome and the screen count them.

// takeNote is a note played while recording. Its times are frames since
// the take began.
type takeNote struct {
	voice   string
	note    int
	on, off int
	held    bool // a MIDI key still down: off is not known yet
}

// take is a recording going on.
type take struct {
	written int             // the frames written when it began
	from    int             // the frame of the song where it began
	tempo   float64         // of the song as it plays: at a lower speed, lower
	drums   map[string]bool // the percussion voices: their notes are written x
	notes   []takeNote
}

// takeGrid is the shortest duration of a take, in ticks: a sixteenth.
const takeGrid = ticksPerWhole / 16

// ticksPerWhole is as in the phrases: 192 a bar of 4/4.
const ticksPerWhole = 192

// play records a note of the PC keys, which lasts gate frames.
func (t *take) play(voice string, note, at, gate int) {
	t.notes = append(t.notes, takeNote{voice: voice, note: note, on: at - t.written, off: at - t.written + gate})
}

// hold records a MIDI key going down.
func (t *take) hold(voice string, note, at int) {
	t.notes = append(t.notes, takeNote{voice: voice, note: note, on: at - t.written, held: true})
}

// release records a MIDI key coming up.
func (t *take) release(voice string, note, at int) {
	for i := len(t.notes) - 1; i >= 0; i-- {
		if n := &t.notes[i]; n.held && n.voice == voice && n.note == note {
			n.off, n.held = at-t.written, false
			return
		}
	}
}

// tick is the position of a frame of the take in the song, in ticks.
func (t *take) tick(frame int) float64 {
	return float64(t.from+frame) / sampleRate * t.tempo / 60 * ticksPerWhole / 4
}

// phrases writes the take ended at frame end: the first bar it starts at,
// counted from 1, and a phrase per voice, in the order the voices first
// played. All the phrases last the same whole bars: they play together.
func (t *take) phrases(end int) (bar int, voices []string, phrases []string) {
	type span struct {
		start, end int // ticks
		notes      []int
	}
	byVoice := map[string][]span{}
	first, last := math.MaxInt, 0
	for _, n := range t.notes {
		if n.held {
			n.off = end - t.written
		}
		note := n.note
		switch {
		case t.drums[n.voice]: // a hit, whatever key played it: x, as a drum machine writes it
			note = synth.Hit
		case note < 12 || note > 131: // c0 to b9
			continue
		}
		start := int(math.Round(t.tick(n.on)/takeGrid)) * takeGrid
		stop := max(start+takeGrid, int(math.Round(t.tick(n.off)/takeGrid))*takeGrid)
		spans := byVoice[n.voice]
		if len(spans) == 0 {
			voices = append(voices, n.voice)
		}
		// Notes that start together are a chord, as long as the longest.
		i := slices.IndexFunc(spans, func(s span) bool { return s.start == start })
		if i < 0 {
			spans = append(spans, span{start: start, end: stop})
			i = len(spans) - 1
		}
		spans[i].end = max(spans[i].end, stop)
		if !slices.Contains(spans[i].notes, note) {
			spans[i].notes = append(spans[i].notes, note)
		}
		byVoice[n.voice] = spans
		first, last = min(first, start), max(last, stop)
	}
	if len(voices) == 0 {
		return 0, nil, nil
	}
	from := first / ticksPerWhole * ticksPerWhole
	to := (last + ticksPerWhole - 1) / ticksPerWhole * ticksPerWhole
	for _, voice := range voices {
		spans := byVoice[voice]
		slices.SortFunc(spans, func(a, b span) int { return a.start - b.start })
		var w phraseWriter
		pos := from
		for i, s := range spans {
			if i+1 < len(spans) { // a note ends where the next one starts
				s.end = min(s.end, spans[i+1].start)
			}
			w.span(pos, s.start, nil)
			slices.Sort(s.notes)
			w.span(s.start, s.end, s.notes)
			pos = s.end
		}
		w.span(pos, to, nil)
		phrases = append(phrases, strings.Join(w.out, " "))
	}
	return from/ticksPerWhole + 1, voices, phrases
}

// phraseWriter writes the elements of a phrase. A duration is written
// when it changes, as in LilyPond, and on the first element.
type phraseWriter struct {
	out  []string
	last string // the last duration written
}

// duration is a length of a phrase: its ticks and how it is written.
type duration struct {
	ticks int
	name  string
}

// durations are the lengths of a phrase, longest first.
var durations = []duration{
	{192, "1"}, {144, "2."}, {96, "2"}, {72, "4."}, {48, "4"}, {36, "8."}, {24, "8"}, {18, "16."}, {12, "16"}, {9, "32."}, {6, "32"},
}

// span writes the notes from tick start to end, a rest without notes. A
// span across a bar line is cut there, with a tie, and the bar checked.
// A note is written with the longest durations first, even off the beat;
// a rest fills up to the beat as written music does: r:8 r:4, not r:4.
func (w *phraseWriter) span(start, end int, notes []int) {
	name := "r"
	if len(notes) > 0 {
		names := make([]string, len(notes))
		for i, n := range notes {
			names[i] = noteName(n)
		}
		name = strings.Join(names, "+")
	}
	for start < end {
		cut := min(end, (start/ticksPerWhole+1)*ticksPerWhole)
		for left := cut - start; left > 0; {
			i := slices.IndexFunc(durations, func(d duration) bool { return d.ticks <= left && (notes != nil || restFits(d, start)) })
			d := durations[i]
			left -= d.ticks
			start += d.ticks
			element := name
			if d.name != w.last {
				element += ":" + d.name
				w.last = d.name
			}
			if len(notes) > 0 && start < end {
				element += "~"
			}
			w.out = append(w.out, element)
		}
		if start%ticksPerWhole == 0 {
			w.out = append(w.out, "|")
		}
	}
}

// restFits tells whether a rest of length d may start at tick: one with
// no dot, on a multiple of its length.
func restFits(d duration, tick int) bool {
	return !strings.HasSuffix(d.name, ".") && tick%d.ticks == 0
}

// takesFile is where the takes of a song go: song.takes.mus beside it.
func takesFile(song string) string {
	return strings.TrimSuffix(song, ".mus") + ".takes.mus"
}

// takeName finds the takes already in a file.
var takeName = regexp.MustCompile(`(?m)^phrase\s+take(\d+)`)

// nextTake is the number of the next take in a file: one more than the
// highest there.
func nextTake(text string) int {
	n := 0
	for _, m := range takeName.FindAllStringSubmatch(text, -1) {
		k, _ := strconv.Atoi(m[1])
		n = max(n, k)
	}
	return n + 1
}

// writeTake adds the take ended at frame end to the file of the takes of
// the song. It tells what it wrote; "" if no note was played.
func writeTake(t *take, end int, song string, now time.Time) (string, error) {
	bar, voices, phrases := t.phrases(end)
	if len(phrases) == 0 {
		return "", nil
	}
	path := takesFile(song)
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	n := nextTake(string(old))
	var b strings.Builder
	if len(old) > 0 {
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "# take %d, %s: from bar %d at tempo %g\n", n, now.Format("2006-01-02 15:04"), bar, t.tempo)
	var names []string
	for i, voice := range voices {
		name := fmt.Sprintf("take%d", n)
		if len(voices) > 1 {
			name += "-" + voice
		}
		fmt.Fprintf(&b, "# track %s %s\nphrase %s  %s\n", voice, name, name, phrases[i])
		names = append(names, name)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(b.String()); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return fmt.Sprintf("take %d in %s: %s, from bar %d", n, path, strings.Join(names, ", "), bar), nil
}
