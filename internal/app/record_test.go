package app

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/giterlizzi/musikant/internal/score"
)

// at is the frame of a tick at tempo 120, from the start of the song.
func at(tick float64) int { return int(math.Round(tick * 22050 / 48)) }

func TestTakePhrases(t *testing.T) {
	type n struct {
		voice   string
		note    int
		on, off float64 // ticks
	}
	tests := []struct {
		name   string
		notes  []n
		bar    int
		voices []string
		want   []string
	}{
		{"eighths, then a rest", []n{{"v", 60, 0, 24}, {"v", 62, 24, 48}, {"v", 67, 48, 72}, {"v", 60, 72, 120}},
			1, []string{"v"}, []string{"c4:8 d4 g4 c4:4 r:8 r:4 |"}},
		{"across the bar line: a tie", []n{{"v", 60, 144, 240}},
			1, []string{"v"}, []string{"r:2 r:4 c4~ | c4 r r:2 |"}},
		{"played a little off the grid", []n{{"v", 60, 2, 50}, {"v", 64, 4, 47}, {"v", 67, 95, 118}},
			1, []string{"v"}, []string{"c4+e4:4 r g4:8 r r:4 |"}},
		{"legato: a note ends where the next starts", []n{{"v", 60, 0, 60}, {"v", 62, 48, 96}},
			1, []string{"v"}, []string{"c4:4 d4 r:2 |"}},
		{"empty bars before are left out", []n{{"v", 61, 384 + 96, 384 + 192}},
			3, []string{"v"}, []string{"r:2 c#4 |"}},
		{"too short: a sixteenth", []n{{"v", 60, 0, 1}},
			1, []string{"v"}, []string{"c4:16 r r:8 r:4 r:2 |"}},
		{"two voices, the same bars", []n{{"b", 48, 192, 384}, {"a", 72, 400, 410}},
			2, []string{"b", "a"}, []string{"c3:1 | r |", "r:1 | r:16 c5 r:8 r:4 r:2 |"}},
		{"a percussion voice: x, whatever the keys", []n{{"k", 36, 0, 12}, {"k", 38, 1, 10}, {"k", 40, 48, 60}},
			1, []string{"k"}, []string{"x:16 r r:8 x:16 r r:8 r:2 |"}},
	}
	for _, tt := range tests {
		tk := &take{tempo: 120, drums: map[string]bool{"k": true}}
		for _, note := range tt.notes {
			tk.notes = append(tk.notes, takeNote{voice: note.voice, note: note.note, on: at(note.on), off: at(note.off)})
		}
		bar, voices, phrases := tk.phrases(0)
		if bar != tt.bar || !slices.Equal(voices, tt.voices) || !slices.Equal(phrases, tt.want) {
			t.Errorf("%s: bar %d %q %q, want bar %d %q %q", tt.name, bar, voices, phrases, tt.bar, tt.voices, tt.want)
		}
	}
}

func TestTakeMIDI(t *testing.T) {
	// The take begins at frame 1000 of what is written and at bar 2 of
	// the song: its times count from there. A key still down at the end
	// lasts until then.
	tk := &take{written: 1000, from: at(192), tempo: 120}
	tk.hold("v", 60, 1000)
	tk.hold("v", 64, 1000+at(48))
	tk.release("v", 60, 1000+at(48))
	if bar, _, phrases := tk.phrases(1000 + at(144)); bar != 2 || phrases[0] != "c4:4 e4:2 r:4 |" {
		t.Errorf("bar %d %q", bar, phrases)
	}
}

func TestTakeAtSpeed(t *testing.T) {
	// At half speed the tempo is 60: a quarter lasts a second, and is
	// still a quarter.
	tk := &take{tempo: 60}
	tk.play("v", 60, 0, sampleRate)
	if _, _, phrases := tk.phrases(0); phrases[0] != "c4:4 r r:2 |" {
		t.Errorf("%q", phrases)
	}
}

func TestWriteTake(t *testing.T) {
	// The takes go into song.takes.mus, numbered after those there, and
	// parse as phrases of the song.
	dir := t.TempDir()
	song := filepath.Join(dir, "song.mus")
	now := time.Date(2026, 12, 12, 20, 30, 0, 0, time.UTC)
	tk := &take{tempo: 120}
	tk.play("lead", 60, 0, at(24))
	tk.play("bass", 36, 0, at(192))
	if msg, err := writeTake(tk, 0, song, now); err != nil || msg != "take 1 in "+filepath.Join(dir, "song.takes.mus")+": take1-lead, take1-bass, from bar 1" {
		t.Fatalf("%q %v", msg, err)
	}
	tk = &take{tempo: 120}
	tk.play("lead", 62, 0, at(48))
	if _, err := writeTake(tk, 0, song, now); err != nil {
		t.Fatal(err)
	}
	if msg, err := writeTake(&take{tempo: 120}, 0, song, now); msg != "" || err != nil {
		t.Errorf("no notes: %q %v", msg, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "song.takes.mus"))
	if err != nil {
		t.Fatal(err)
	}
	want := "# take 1, 2026-12-12 20:30: from bar 1 at tempo 120\n" +
		"# track lead take1-lead\nphrase take1-lead  c4:8 r r:4 r:2 |\n" +
		"# track bass take1-bass\nphrase take1-bass  c2:1 |\n" +
		"\n# take 2, 2026-12-12 20:30: from bar 1 at tempo 120\n" +
		"# track lead take2\nphrase take2  d4:4 r r:2 |\n"
	if string(data) != want {
		t.Errorf("got\n%s\nwant\n%s", data, want)
	}
	text := "tempo 120\nvoice lead saw adsr 0 0 1 0.1\nvoice bass saw adsr 0 0 1 0.1\n" + string(data) +
		"track lead take1-lead take2\ntrack bass take1-bass*2\n"
	s, err := score.Parse(song, strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(s.Events()); got != 4 {
		t.Errorf("%d events, want 4", got)
	}
}
