package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

func TestParseKeys(t *testing.T) {
	note := func(n int) action { return action{note: n, play: true} }
	tests := []struct {
		in   string
		want []action
	}{
		{"z", []action{note(0)}},
		{"szq,", []action{note(1), note(0), note(12), note(12)}},
		{"P", []action{note(28)}}, // caps lock
		{"\x1b[A\x1b[B", []action{{octave: 1}, {octave: -1}}},
		{"\x1bOAm", []action{{octave: 1}, note(11)}},
		{"a!", nil}, // not keys of the piano
		{"\x1b[C\x1b[D \x1bOC", []action{{section: 1}, {section: -1}, {loop: true}, {section: 1}}},
		{"\t\x1b[Z\r\x7f\x08", []action{{track: 1}, {track: -1}, {mute: true}, {solo: true}, {solo: true}}},
		{"-+=", []action{{speed: -1}, {speed: 1}, {speed: 1}}},
		{"\x1b[H\x1b[F\x1bOH\x1bOF", []action{{restart: true}, {pause: true}, {restart: true}, {pause: true}}},
		{"\x1b[1~\x1b[4~\x1b[7~\x1b[8~", []action{{restart: true}, {pause: true}, {restart: true}, {pause: true}}},
		{"\x1b[5~\x1b[6~z", []action{{voice: -1}, {voice: 1}, note(0)}}, // Page Up, Page Down
		{"\x1b[2~z", []action{note(0)}}, // Insert: nothing, and the key after it plays
		{"\x1b[1", nil},                 // cut short
		{"kK?", []action{{click: true}, {click: true}, {help: true}}},
		{"*", []action{{record: true}}},
		{"\x1bOP\x1b[11~\x1b[[A", []action{{help: true}, {help: true}, {help: true}}},
		{"\x1b[[Bz", []action{note(0)}}, // F2 on the Linux console: nothing
		{"hH", []action{{note: 8, play: true, help: true}, {note: 8, play: true, help: true}}},
		{"x\x03", []action{note(2), {quit: true}}},
		{"\x04", []action{{quit: true}}},
	}
	for _, tt := range tests {
		if got := parseKeys([]byte(tt.in)); !slices.Equal(got, tt.want) {
			t.Errorf("%q: %v, want %v", tt.in, got, tt.want)
		}
	}
}

// keyScript feeds the keyboard: before the write of a given block it sends
// what the keys do.
type keyScript struct {
	script
	keys  chan action
	press map[int][]action // block -> keys
}

func (k *keyScript) Write(samples []int16) error {
	err := k.script.Write(samples)
	for _, a := range k.press[len(k.writes)] {
		k.keys <- a
	}
	return err
}

func loud(w []int16) bool { return slices.ContainsFunc(w, func(x int16) bool { return x != 0 }) }

func TestKeysWithoutASong(t *testing.T) {
	// A file with only a voice: silence, until a key plays it.
	path := filepath.Join(t.TempDir(), "voci.mus")
	if err := os.WriteFile(path, []byte("voice lead saw adsr 0 0 1 0.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	keys := make(chan action, 16)
	out := &keyScript{script: script{t: t, path: path, stop: 60}, keys: keys,
		press: map[int][]action{10: {{note: 9, play: true}}, 30: {{octave: 1}, {quit: true}}}}
	var log strings.Builder
	err := watch(path, nil, out, &log, watchOptions{keys: keys, voices: []string{"lead"}, gate: 0.05})
	if err != nil {
		t.Fatalf("watch: %v", err)
	}
	if slices.ContainsFunc(out.writes[:10], loud) {
		t.Error("sound before the key")
	}
	if !loud(out.writes[10]) {
		t.Error("the key is not heard in the next block")
	}
	if len(out.writes) != 30 {
		t.Errorf("%d blocks, want the quit key to stop at 30", len(out.writes))
	}
	if !strings.Contains(log.String(), "musikant: octave 4\n") || !strings.Contains(log.String(), "from c3") {
		t.Errorf("log:\n%s", log.String())
	}

	// The key is a3 (the 10th key from c3), as written in a song.
	want, _ := synth.Render([]synth.Event{{Note: 57, Dur: 0.05, Velocity: keyVelocity, Voice: "lead"}},
		map[string]synth.Voice{"lead": {Wave: "saw", Sustain: 1, Release: 0.1}}, synth.DefaultReverb, sampleRate)
	var got []int16
	for _, w := range out.writes[10:] {
		got = append(got, w...)
	}
	if !slices.Equal(got[:len(want)], want) {
		t.Error("the key does not sound as the note written in a song")
	}
}

func TestKeysOverASong(t *testing.T) {
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(songV1), 0o644); err != nil {
		t.Fatal(err)
	}
	keys := make(chan action, 16)
	run := func(press map[int][]action) [][]int16 {
		out := &keyScript{script: script{t: t, path: path, stop: 40}, keys: keys, press: press}
		watch(path, nil, out, &strings.Builder{}, watchOptions{keys: keys, voices: []string{"v"}, gate: 0.2})
		return out.writes
	}
	alone, played := run(nil), run(map[int][]action{20: {{note: 7, play: true}}})
	if !slices.EqualFunc(alone[:20], played[:20], slices.Equal) {
		t.Error("the song changed before the key")
	}
	if slices.EqualFunc(alone[20:], played[20:], slices.Equal) {
		t.Error("the key is not heard over the song")
	}
}

func TestKeysVoiceFollowsTheSong(t *testing.T) {
	// A version without the voice of the keys: reported, the keys are
	// silent; the song goes on.
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(songV1), 0o644); err != nil {
		t.Fatal(err)
	}
	keys := make(chan action, 16)
	out := &keyScript{script: script{t: t, path: path, stop: 40, edits: map[int]string{1: strings.ReplaceAll(songV1, " v ", " w ") + "\n"}}, keys: keys}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{keys: keys, voices: []string{"v"}, gate: 0.2})
	if !strings.Contains(log.String(), `musikant: voice "v" not defined: the keys are silent`) {
		t.Errorf("log:\n%s", log.String())
	}
}
