package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/score"
	"github.com/giterlizzi/musikant/internal/smf"
)

func TestMIDISong(t *testing.T) {
	// Eighths at 120: 240 ticks each. The kick goes to channel 10 and its
	// x to the bass drum of General MIDI; a note on it keeps its number.
	// A voice that does not play has no track.
	text := "title T\ncopyright C\ntempo 120\n" +
		"voice lead saw adsr 0 0 1 0.1\nvoice k kick adsr 0 0 1 0.1\nvoice quiet sine adsr 0 0 1 0.1\n" +
		"pattern m c4!9 - e4!5 -\npattern d x - a1 -\n" +
		"track lead m\ntrack k d\n"
	s, err := score.Parse("song.mus", strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	want := smf.Song{Title: "T", Copyright: "C", Tempo: 120, Tracks: []smf.Track{
		{Name: "k", Channel: 9, Notes: []smf.Note{{Key: 36, Velocity: 127, Start: 0, End: 240}, {Key: 33, Velocity: 127, Start: 480, End: 720}}},
		{Name: "lead", Channel: 0, Notes: []smf.Note{{Key: 60, Velocity: 127, Start: 0, End: 240}, {Key: 64, Velocity: 71, Start: 480, End: 720}}},
	}}
	got := midiSong(s)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got\n%+v\nwant\n%+v", got, want)
	}
}

func TestMIDIChannels(t *testing.T) {
	// Seventeen voices with a pitch: channels 1 to 9, 11 to 16, then 1
	// and 2 again; 10 is for the drums.
	var b strings.Builder
	b.WriteString("tempo 120\npattern p c4\n")
	for i := range 17 {
		fmt.Fprintf(&b, "voice v%02d saw adsr 0 0 1 0.1\ntrack v%02d p\n", i, i)
	}
	s, err := score.Parse("song.mus", strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	var channels []int
	for _, tr := range midiSong(s).Tracks {
		channels = append(channels, tr.Channel)
	}
	if want := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 10, 11, 12, 13, 14, 15, 0, 1}; !slices.Equal(channels, want) {
		t.Errorf("channels %v, want %v", channels, want)
	}
}

func TestOutputMIDI(t *testing.T) {
	// -o song.mid writes a MIDI file, not a WAV.
	dir := t.TempDir()
	song := filepath.Join(dir, "song.mus")
	if err := os.WriteFile(song, []byte("voice v saw adsr 0 0 1 0.1\npattern p c4\ntrack v p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"song.mid", "SONG.MIDI"} {
		out := filepath.Join(dir, name)
		if _, err := execute(t, "-o", out, song); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(out)
		if err != nil || !bytes.HasPrefix(data, []byte("MThd")) {
			t.Errorf("%s: %v % x", name, err, data[:min(8, len(data))])
		}
	}
}

// A MIDI voice keeps its channel, and no other voice takes it; gm is the
// program of the track.
func TestMIDISongChannelsAndPrograms(t *testing.T) {
	s, err := score.Parse("song.mus", strings.NewReader("tempo 120\nvoice a saw adsr 0 0 1 0 gm 81\nvoice b midi 1 gm 1\n"+
		"pattern p c4\ntrack a p\ntrack b p\n"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][2]int{}
	for _, tr := range midiSong(s).Tracks {
		got[tr.Name] = [2]int{tr.Channel, tr.Program}
	}
	if want := map[string][2]int{"a": {1, 81}, "b": {0, 1}}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("channel and program: got %v, want %v", got, want)
	}
}
