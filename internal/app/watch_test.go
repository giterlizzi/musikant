package app

import (
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/score"
	"github.com/giterlizzi/musikant/internal/synth"
)

// Two sections of one second each at 120: a is blocks 0-43, b 43-86.
const (
	songV1 = "tempo 120\nvoice v saw adsr 0 0 1 0.1\npattern p c3 - - -\npattern q e3 - - -\n" +
		"section a\n  track v p\nend\nsection b\n  track v q\nend\narrangement a b\n"
	songV2 = "tempo 120\nvoice v saw adsr 0 0 1 0.1\npattern p c3 - - -\npattern q e3 g3 - -\n" +
		"section a\n  track v p\nend\nsection b\n  track v q\nend\narrangement a b\n"
	ruined  = songV2 + "track\n"
	errStop = "stop"
)

// script is a sink that runs the test: on given blocks it rewrites the
// song, and it keeps every write.
type script struct {
	t      *testing.T
	path   string
	writes [][]int16
	edits  map[int]string // block -> new content of the song
	stop   int
}

func (s *script) Write(samples []int16) error {
	s.writes = append(s.writes, slices.Clone(samples))
	n := len(s.writes)
	if content, ok := s.edits[n]; ok {
		if err := os.WriteFile(s.path, []byte(content), 0o644); err != nil {
			s.t.Fatal(err)
		}
	}
	if n == s.stop {
		return errors.New(errStop)
	}
	return nil
}

func TestWatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(songV1), 0o644); err != nil {
		t.Fatal(err)
	}
	// Block 50 is in section b. The change is seen at the next look and
	// reloaded at the one after, when the file has stayed the same. Then
	// a version with an error: reported, and the old one goes on.
	out := &script{t: t, path: path, edits: map[int]string{50: songV2, 100: ruined}, stop: 140}
	var log strings.Builder
	err := watch(path, nil, out, &log, watchOptions{})
	if err == nil || err.Error() != errStop {
		t.Fatalf("watch ended with %v", err)
	}

	got := log.String()
	for _, want := range []string{
		"musikant: playing " + path + "\n",
		"musikant: reloaded, playing section \"b\" from 0:01\n",
		"brano.mus:12: usage: track VOICE pattern...",
		"musikant: still playing the last good version\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("log:\n%s\nwant it to contain %q", got, want)
		}
	}

	// After the fade out comes the new song from the start of b.
	fade := slices.IndexFunc(out.writes, func(w []int16) bool { return len(w) == 2*fadeFrames })
	if fade < 0 {
		t.Fatal("no fade out")
	}
	s, err := score.Parse(path, strings.NewReader(songV2))
	if err != nil {
		t.Fatal(err)
	}
	fresh, _ := newStream(s, sampleRate) // b starts at 1 s
	want := make([]int16, 2*synth.BlockFrames)
	fresh.Next(want)
	if !slices.Equal(out.writes[fade+1], want) {
		t.Error("after the reload the song does not go on from the start of b")
	}
	// The fade ends in silence.
	last := out.writes[fade][len(out.writes[fade])-2:]
	if last[0] != 0 || last[1] != 0 {
		t.Errorf("the fade ends at %v, want silence", last)
	}
}

func TestWatchStartsWithErrors(t *testing.T) {
	// A song with errors from the start plays silence until it is fixed.
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(ruined), 0o644); err != nil {
		t.Fatal(err)
	}
	out := &script{t: t, path: path, edits: map[int]string{10: songV1}, stop: 40}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{})
	if slices.ContainsFunc(out.writes[:10], func(w []int16) bool { return slices.ContainsFunc(w, func(x int16) bool { return x != 0 }) }) {
		t.Error("sound before the song was fixed")
	}
	if !strings.Contains(log.String(), "musikant: playing "+path) {
		t.Errorf("log:\n%s\nwant the fixed song to play", log.String())
	}
	if !slices.ContainsFunc(out.writes[10:], func(w []int16) bool { return slices.ContainsFunc(w, func(x int16) bool { return x != 0 }) }) {
		t.Error("silence after the song was fixed")
	}
}

func TestWatchLoop(t *testing.T) {
	// One second as written; the last note rings half a second past it.
	const song = "tempo 120\nvoice v saw adsr 0 0 1 0.5\npattern p c3 e3 g3 c4\ntrack v p\n"
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(song), 0o644); err != nil {
		t.Fatal(err)
	}
	out := &script{t: t, path: path, stop: 160} // more than three rounds
	watch(path, nil, out, &strings.Builder{}, watchOptions{})
	var got []int16
	for _, w := range out.writes {
		got = append(got, w...)
	}

	whole, err := render(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	end := 2 * sampleRate // one second of stereo
	if !slices.Equal(got[:end], whole[:end]) {
		t.Fatal("the first round differs from the song")
	}
	// The second round is the song again, with the tail of the first.
	for i := 0; i < len(whole)-end; i++ {
		if want := mix(whole[i], whole[end+i]); got[end+i] != want {
			t.Fatalf("second round, sample %d = %d, want %d", i, got[end+i], want)
		}
	}
	if !slices.Equal(got[2*end:3*end], got[end:2*end]) {
		t.Error("the third round differs from the second")
	}
}

func TestWatchOnce(t *testing.T) {
	// One second as written; the last note rings half a second past it.
	// Once: the song and its tail, then watch quits by itself.
	const song = "tempo 120\nvoice v saw adsr 0 0 1 0.5\npattern p c3 e3 g3 c4\ntrack v p\n"
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(song), 0o644); err != nil {
		t.Fatal(err)
	}
	out := &script{t: t, path: path, stop: 1000}
	lead := 2 * synth.BlockFrames
	opts := watchOptions{once: true, lead: lead}
	opts.pace = func(int) {}
	if err := watch(path, nil, out, &strings.Builder{}, opts); err != nil {
		t.Fatalf("watch ended with %v, want nil", err)
	}
	var got []int16
	for _, b := range out.writes {
		got = append(got, b...)
	}
	whole, err := render(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The lead is still in the player: the screen waits for it.
	if len(got) < len(whole)+2*lead {
		t.Fatalf("%d samples written, want the song (%d) and the lead (%d)", len(got), len(whole), 2*lead)
	}
	if !slices.Equal(got[:len(whole)], whole) {
		t.Error("the song played once differs from the song")
	}
	if slices.ContainsFunc(got[len(whole):], func(x int16) bool { return x != 0 }) {
		t.Error("sound after the tail: a second round")
	}
	// The tail is seen to be over a block after its last sound.
	if len(got) > len(whole)+2*lead+2*2*synth.BlockFrames {
		t.Errorf("%d samples written, more than two blocks past the song and the lead", len(got))
	}
}

func TestReloadRemembersTheError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "brano.mus")
	w := &watcher{path: path, out: &script{t: t}, log: io.Discard, files: []string{path},
		pressed: map[int]int{}, block: synth.BlockFrames}
	for _, step := range []struct {
		song, failed string
	}{
		{songV1, ""},
		{ruined, "brano.mus:12: usage: track VOICE pattern..."},
		{songV2, ""}, // fixed: the error goes away
	} {
		if err := os.WriteFile(path, []byte(step.song), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := w.reload(); err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(w.failed, step.failed) || (step.failed == "") != (w.failed == "") {
			t.Errorf("failed = %q, want %q", w.failed, step.failed)
		}
	}
}

func TestWatchSectionLoop(t *testing.T) {
	// Space in section a: a plays in a loop, and the round before rings
	// on with its tail only, not with section b.
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(songV1), 0o644); err != nil {
		t.Fatal(err)
	}
	keys := make(chan action, 16)
	out := &keyScript{t: t, path: path, stop: 140, keys: keys, press: map[int][]action{10: {{loop: true}}}}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{keys: keys})
	if !strings.Contains(log.String(), `musikant: section "a" in a loop`) {
		t.Errorf("log:\n%s", log.String())
	}
	var got []int16
	for _, w := range out.writes {
		got = append(got, w...)
	}

	// Section a alone, as a song: what each round should be.
	alone := filepath.Join(t.TempDir(), "a.mus")
	if err := os.WriteFile(alone, []byte(strings.Replace(songV1, "arrangement a b", "arrangement a", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	whole, err := render(alone, nil)
	if err != nil {
		t.Fatal(err)
	}
	end := 2 * sampleRate // a lasts one second
	whole = append(whole, make([]int16, max(0, 2*end-len(whole)))...)
	if !slices.Equal(got[:end], whole[:end]) {
		t.Fatal("the first round differs from section a")
	}
	for _, round := range []int{1, 2} {
		start := round * end
		for i := range end {
			if want := mix(whole[i], whole[end+i]); got[start+i] != want {
				t.Fatalf("round %d, sample %d = %d, want a again over the tail of a (%d)", round+1, i, got[start+i], want)
			}
		}
	}
}

func TestWatchJump(t *testing.T) {
	// The right arrow in a goes to the start of b, the left arrow back to a.
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(songV1), 0o644); err != nil {
		t.Fatal(err)
	}
	keys := make(chan action, 16)
	out := &keyScript{t: t, path: path, stop: 60, keys: keys,
		press: map[int][]action{10: {{section: 1}}, 30: {{section: -1}}}}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{keys: keys})
	if !strings.Contains(log.String(), `musikant: section "b"`) || !strings.Contains(log.String(), `musikant: section "a"`) {
		t.Errorf("log:\n%s", log.String())
	}
	s, err := score.Parse(path, strings.NewReader(songV1))
	if err != nil {
		t.Fatal(err)
	}
	for _, jump := range []struct {
		after int // the block the key was pressed in
		from  int // the frame the song goes on from
	}{{10, sampleRate}, {30, 0}} {
		// The key is read before the next block: the fade out, then the section.
		if len(out.writes[jump.after]) != 2*fadeFrames {
			t.Fatalf("after block %d: no fade out", jump.after)
		}
		fresh, _ := newStream(s, jump.from)
		want := make([]int16, 2*synth.BlockFrames)
		fresh.Next(want)
		if !slices.Equal(out.writes[jump.after+1], want) {
			t.Errorf("after block %d the song does not go on from frame %d", jump.after, jump.from)
		}
	}
}

func TestWatchSpeed(t *testing.T) {
	// In b (block 50), - slows the song to 75%: b starts again, at its
	// place in the slower song. In b again (block 70), + goes back to the
	// tempo written; at block 90 + has nothing faster.
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(songV1), 0o644); err != nil {
		t.Fatal(err)
	}
	keys := make(chan action, 16)
	out := &keyScript{t: t, path: path, stop: 100, keys: keys,
		press: map[int][]action{50: {{speed: -1}}, 70: {{speed: 1}}, 90: {{speed: 1}}}}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{keys: keys})
	for _, want := range []string{"musikant: speed 75%, tempo 90", "musikant: speed 100%, tempo 120", "musikant: already at 100%"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("no %q in the log:\n%s", want, log.String())
		}
	}
	s, err := score.Parse(path, strings.NewReader(songV1))
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct {
		after int     // the block the key was pressed in
		speed float64 // the speed after it
		from  int     // the frame the song goes on from: the start of b
	}{{50, 0.75, sampleRate * 4 / 3}, {70, 1, sampleRate}} {
		if len(out.writes[change.after]) != 2*fadeFrames {
			t.Fatalf("after block %d: no fade out", change.after)
		}
		fresh, _ := newStream(atSpeed(s, change.speed), change.from)
		want := make([]int16, 2*synth.BlockFrames)
		fresh.Next(want)
		if !slices.Equal(out.writes[change.after+1], want) {
			t.Errorf("after block %d the song does not go on at %g from frame %d", change.after, change.speed, change.from)
		}
	}
}

func TestWatchRestart(t *testing.T) {
	// Home in b (block 50) goes back to the start of b.
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(songV1), 0o644); err != nil {
		t.Fatal(err)
	}
	keys := make(chan action, 16)
	out := &keyScript{t: t, path: path, stop: 60, keys: keys, press: map[int][]action{50: {{restart: true}}}}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{keys: keys})
	if !strings.Contains(log.String(), `musikant: section "b" from its start`) {
		t.Errorf("log:\n%s", log.String())
	}
	s, _ := score.Parse(path, strings.NewReader(songV1))
	if len(out.writes[50]) != 2*fadeFrames {
		t.Fatal("no fade out")
	}
	fresh, _ := newStream(s, sampleRate)
	want := make([]int16, 2*synth.BlockFrames)
	fresh.Next(want)
	if !slices.Equal(out.writes[51], want) {
		t.Error("the song does not go on from the start of b")
	}
}

func TestWatchPause(t *testing.T) {
	// A note of two seconds. End after block 10 pauses: the song fades out
	// and stands still, but a key still plays. End after block 20 lets the
	// song go on where it stopped, fading in.
	const song = "tempo 120\nvoice v saw adsr 0 0 1 0.1\nphrase long c3:1\ntrack v long\n"
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(song), 0o644); err != nil {
		t.Fatal(err)
	}
	keys := make(chan action, 16)
	out := &keyScript{t: t, path: path, stop: 30, keys: keys,
		press: map[int][]action{10: {{pause: true}}, 12: {{note: 0, play: true}}, 20: {{pause: true}}}}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{keys: keys, voices: []string{"v"}, gate: 0.05})
	if !strings.Contains(log.String(), "musikant: paused") || !strings.Contains(log.String(), "musikant: playing again") {
		t.Errorf("log:\n%s", log.String())
	}
	if len(out.writes[10]) != 2*fadeFrames {
		t.Fatal("no fade out")
	}
	// The key plays in block 12, and with its release it is over by 19.
	if loud(out.writes[11]) || !loud(out.writes[12]) || loud(out.writes[19]) {
		t.Errorf("in the pause, loud: %v %v %v", loud(out.writes[11]), loud(out.writes[12]), loud(out.writes[19]))
	}
	// The song as it was: ten blocks and the fade, then the block that
	// fades in.
	s, _ := score.Parse(path, strings.NewReader(song))
	ref, _ := newStream(s, 0)
	block := make([]int16, 2*synth.BlockFrames)
	for range 10 {
		ref.Next(block)
	}
	ref.Next(make([]int16, 2*fadeFrames))
	ref.Next(block)
	for i := range fadeFrames {
		gain := float64(i) / fadeFrames
		block[2*i] = int16(math.Round(float64(block[2*i]) * gain))
		block[2*i+1] = int16(math.Round(float64(block[2*i+1]) * gain))
	}
	if !slices.Equal(out.writes[20], block) {
		t.Error("the song does not go on where it stopped")
	}
}

// midiScript sends notes of a MIDI keyboard after some blocks, and keys
// of the PC.
type midiScript struct {
	script
	notes   chan midiNote
	press   map[int][]midiNote // after block n
	keys    chan action
	actions map[int][]action // after block n
}

func (m *midiScript) Write(samples []int16) error {
	err := m.script.Write(samples)
	for _, n := range m.press[len(m.writes)] {
		m.notes <- n
	}
	for _, a := range m.actions[len(m.writes)] {
		m.keys <- a
	}
	return err
}

func TestWatchMIDI(t *testing.T) {
	// A song of rests. A key goes down after block 2 and up after block
	// 12: the note sounds all that time, longer than the gate of the PC
	// keys, and its release of 50 ms (2205 frames) ends in block 14.
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte("tempo 120\nvoice v saw adsr 0 0 1 0.05\nphrase rest r:1 r\ntrack v rest\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	notes := make(chan midiNote, 16)
	out := &midiScript{t: t, path: path, stop: 20, notes: notes,
		press: map[int][]midiNote{2: {{note: 60, velocity: 127, down: true}}, 12: {{note: 60}}}}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{midi: notes, voices: []string{"v"}, gate: 0.05})
	for i, b := range out.writes {
		if want := i >= 2 && i <= 14; loud(b) != want {
			t.Errorf("block %d: loud %v, want %v", i, loud(b), want)
		}
	}
}

func TestWatchMIDIChannels(t *testing.T) {
	// --keys a,b: channel 1 plays a, all on the left, channel 2 b, all on
	// the right; channel 3 has no voice. A program change gives channel 1
	// the second voice of the song, b, while its key is held: that note
	// ends with a, the next one is b.
	path := filepath.Join(t.TempDir(), "brano.mus")
	song := "tempo 120\nvoice a saw adsr 0 0 1 0.05 pan -1\nvoice b saw adsr 0 0 1 0.05 pan 1\n" +
		"phrase rest r:1 r\ntrack a rest\n"
	if err := os.WriteFile(path, []byte(song), 0o644); err != nil {
		t.Fatal(err)
	}
	notes := make(chan midiNote, 16)
	out := &midiScript{t: t, path: path, stop: 20, notes: notes, press: map[int][]midiNote{
		2:  {{channel: 0, note: 60, velocity: 100, down: true}, {channel: 1, note: 64, velocity: 100, down: true}},
		6:  {{channel: 2, note: 67, velocity: 100, down: true}, {channel: 0, program: 2}, {channel: 0, program: 3}},
		8:  {{channel: 0, note: 60}},
		10: {{channel: 0, note: 62, velocity: 100, down: true}, {channel: 1, note: 64}},
		14: {{channel: 0, note: 62}},
	}}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{midi: notes, voices: []string{"a", "b"}, gate: 0.05})
	for i, b := range out.writes {
		if want := i >= 2 && i <= 10; side(b, 0) != want {
			t.Errorf("block %d: left %v, want %v", i, side(b, 0), want)
		}
		if want := i >= 2 && i <= 16; side(b, 1) != want {
			t.Errorf("block %d: right %v, want %v", i, side(b, 1), want)
		}
	}
	for _, msg := range []string{"musikant: MIDI channel 1 plays b", "musikant: program 3: the song has 2 voices",
		"musikant: MIDI channel 3 has no voice: a program change gives it one"} {
		if !strings.Contains(log.String(), msg) {
			t.Errorf("no %q in the log:\n%s", msg, log.String())
		}
	}
}

func TestWatchAllVoices(t *testing.T) {
	// --keys all: channel 1 plays a (left), channel 2 b (right): the voices
	// of the song by name. Page Down after block 8 gives the PC keys, and
	// channel 1, the next voice, b: a key of the PC then sounds on the right.
	path := filepath.Join(t.TempDir(), "brano.mus")
	song := "tempo 120\nvoice b saw adsr 0 0 1 0.05 pan 1\nvoice a saw adsr 0 0 1 0.05 pan -1\n"
	if err := os.WriteFile(path, []byte(song), 0o644); err != nil {
		t.Fatal(err)
	}
	out := &midiScript{t: t, path: path, stop: 20,
		notes: make(chan midiNote, 16), keys: make(chan action, 16),
		press: map[int][]midiNote{
			2: {{channel: 0, note: 60, velocity: 100, down: true}, {channel: 1, note: 64, velocity: 100, down: true}},
			4: {{channel: 0, note: 60}, {channel: 1, note: 64}},
		},
		actions: map[int][]action{8: {{voice: 1}, {note: 0, play: true}}},
	}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{midi: out.notes, keys: out.keys, all: true, gate: 0.05})
	for i, b := range out.writes {
		if want := i >= 2 && i <= 6; side(b, 0) != want {
			t.Errorf("block %d: left %v, want %v", i, side(b, 0), want)
		}
		if want := i >= 2 && i <= 6 || i == 8; i <= 8 && side(b, 1) != want {
			t.Errorf("block %d: right %v, want %v", i, side(b, 1), want)
		}
	}
	if !strings.Contains(log.String(), "musikant: the keys play b") {
		t.Errorf("log:\n%s", log.String())
	}
}

// side tells whether a block sounds on the left (ch 0) or the right (1).
func side(b []int16, ch int) bool {
	for i := ch; i < len(b); i += 2 {
		if b[i] != 0 {
			return true
		}
	}
	return false
}

func TestWatchRecord(t *testing.T) {
	// Blocks of an eighth at tempo 120. * after block 1 starts the take;
	// a MIDI key goes down after block 2, on the second beat, and up after
	// block 4: a quarter. * after block 6 writes the take.
	dir := t.TempDir()
	path := filepath.Join(dir, "brano.mus")
	if err := os.WriteFile(path, []byte("tempo 120\nvoice v saw adsr 0 0 1 0.05\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := &midiScript{t: t, path: path, stop: 10,
		notes: make(chan midiNote, 16), keys: make(chan action, 16),
		press:   map[int][]midiNote{2: {{note: 60, velocity: 100, down: true}}, 4: {{note: 60}}},
		actions: map[int][]action{1: {{record: true}}, 6: {{record: true}}},
	}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{midi: out.notes, keys: out.keys, voices: []string{"v"}, block: 11025})
	data, err := os.ReadFile(filepath.Join(dir, "brano.takes.mus"))
	if err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	if !strings.HasSuffix(string(data), "# track v take1\nphrase take1  r:4 c4 r:2 |\n") {
		t.Errorf("takes:\n%s", data)
	}
	if !strings.Contains(log.String(), "musikant: recording") || !strings.Contains(log.String(), "take 1 in ") {
		t.Errorf("log:\n%s", log.String())
	}
}

func TestWatchMetronome(t *testing.T) {
	// k after the first block: a click on every beat after it, to the frame.
	// At 120 a beat is 22050 frames; the clicks are what differs from the
	// song without them.
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(songV1), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(press map[int][]action) []int16 {
		keys := make(chan action, 16)
		out := &keyScript{t: t, path: path, stop: 60, keys: keys, press: press}
		watch(path, nil, out, io.Discard, watchOptions{keys: keys})
		return slices.Concat(out.writes...)
	}
	with, without := run(map[int][]action{1: {{click: true}}}), run(nil)
	// A click lasts 40 ms: a difference more than 2000 frames after the
	// start of the last one is a new click.
	var onsets []int
	for f := range min(len(with), len(without)) / 2 {
		if with[2*f] != without[2*f] && (len(onsets) == 0 || f-onsets[len(onsets)-1] > 2000) {
			onsets = append(onsets, f)
		}
	}
	// A sine starts from zero: the first sample of a click is 0, the
	// difference shows one frame after the beat.
	if !slices.Equal(onsets, []int{22050 + 1, 44100 + 1}) {
		t.Errorf("clicks seen at frames %v, want 22051 and 44101", onsets)
	}
}

func TestAtSpeed(t *testing.T) {
	s, err := score.Parse("brano.mus", strings.NewReader(songV1))
	if err != nil {
		t.Fatal(err)
	}
	if atSpeed(s, 1) != s {
		t.Error("at full speed the song is not the same")
	}
	half := atSpeed(s, 0.5)
	if half.Tempo != 60 || s.Tempo != 120 {
		t.Errorf("tempo %g, and %g for the song written", half.Tempo, s.Tempo)
	}
	if half.Length() != 2*s.Length() {
		t.Errorf("length %g at half speed, %g written", half.Length(), s.Length())
	}
	// The pitch stays: the same notes, at twice the times.
	a, b := s.Events(), half.Events()
	if len(a) != len(b) {
		t.Fatalf("%d events at half speed, %d written", len(b), len(a))
	}
	for i := range a {
		if a[i].Note != b[i].Note || 2*a[i].Start != b[i].Start || 2*a[i].Dur != b[i].Dur {
			t.Errorf("event %d: %+v at half speed, %+v written", i, b[i], a[i])
		}
	}
}

func TestWatchControlsWithoutSections(t *testing.T) {
	const song = "tempo 120\nvoice v saw adsr 0 0 1 0.1\npattern p c3 e3 g3 c4\ntrack v p\n"
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(song), 0o644); err != nil {
		t.Fatal(err)
	}
	keys := make(chan action, 16)
	out := &keyScript{t: t, path: path, stop: 20, keys: keys,
		press: map[int][]action{5: {{section: 1}, {loop: true}}}}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{keys: keys})
	for _, want := range []string{"musikant: the song has no sections\n", "the song has no sections: it already plays in a loop"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("log:\n%s\nwant %q", log.String(), want)
		}
	}
}

func TestWatchMixer(t *testing.T) {
	// Two voices; muting a, or putting b alone, leaves the song without a:
	// after a fade, and in the rounds after too.
	const duo = "tempo 120\nvoice a saw adsr 0 0 1 0.1\nvoice b square adsr 0 0 1 0.1\n" +
		"pattern p c3 e3 g3 c4\nsection s\n  track a p\n  track b p(+7)\nend\narrangement s\n"
	dir := t.TempDir()
	path, without := filepath.Join(dir, "duo.mus"), filepath.Join(dir, "senza.mus")
	if err := os.WriteFile(path, []byte(duo), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(without, []byte(strings.Replace(duo, "  track a p\n", "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	const blocks = 120 // nearly three rounds of a second
	plain := &script{t: t, path: without, stop: blocks}
	watch(without, nil, plain, &strings.Builder{}, watchOptions{})

	for _, tt := range []struct {
		name  string
		press []action
		log   string
	}{
		{"mute a", []action{{track: 1}, {mute: true}}, "musikant: a muted\n"},
		{"solo b", []action{{track: -1}, {solo: true}}, "musikant: b alone\n"},
	} {
		keys := make(chan action, 16)
		out := &keyScript{t: t, path: path, stop: blocks, keys: keys, press: map[int][]action{10: tt.press}}
		var log strings.Builder
		watch(path, nil, out, &log, watchOptions{keys: keys})
		if !strings.Contains(log.String(), tt.log) {
			t.Errorf("%s: log:\n%s", tt.name, log.String())
		}
		if slices.EqualFunc(out.writes[:11], plain.writes[:11], slices.Equal) {
			t.Errorf("%s: a silent before the key", tt.name)
		}
		// The key is read before block 11, which fades: from 12 on, without a.
		for i := 12; i < blocks; i++ {
			if !slices.Equal(out.writes[i], plain.writes[i]) {
				t.Fatalf("%s: block %d differs from the song without a", tt.name, i)
			}
		}
	}
}

func TestWatchMixerNeedsATrack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "brano.mus")
	if err := os.WriteFile(path, []byte(songV1), 0o644); err != nil {
		t.Fatal(err)
	}
	keys := make(chan action, 16)
	out := &keyScript{t: t, path: path, stop: 20, keys: keys, press: map[int][]action{5: {{mute: true}}}}
	var log strings.Builder
	watch(path, nil, out, &log, watchOptions{keys: keys})
	if !strings.Contains(log.String(), "musikant: Tab chooses a track first") {
		t.Errorf("log:\n%s", log.String())
	}
}

func TestSetRoundAtARoundedStart(t *testing.T) {
	// At 116 a section of four bars starts at 12.4137931 s: frame 547448,
	// which is 12.4137868 s, a hair before it. The round is that section.
	const song = "tempo 116\nvoice v saw adsr 0 0 1 0.1\npattern p c3 - - - - - - -\n" +
		"section a\n  track v p*6\nend\nsection b\n  track v p*4\nend\narrangement a b\n"
	s, err := score.Parse("brano.mus", strings.NewReader(song))
	if err != nil {
		t.Fatal(err)
	}
	start := frame(s.Parts()[1].Start)
	if float64(start)/sampleRate >= s.Parts()[1].Start {
		t.Fatalf("frame %d is not before the start: the test proves nothing", start)
	}
	w := &watcher{song: s, loop: true}
	w.setRound(start)
	if w.from != start || w.end != frame(s.Parts()[1].End) {
		t.Errorf("round %d-%d, want b from %d", w.from, w.end, start)
	}
}

func TestHeard(t *testing.T) {
	for _, c := range []struct {
		name string
		w    watcher
		want int
	}{
		{"the start: nothing heard yet", watcher{pos: 1024, end: 44100, written: 1024, lead: 4096}, 0},
		{"a new round: the end of the one before", watcher{pos: 1024, end: 44100, written: 50000, lead: 4096}, 41028},
		{"the tails at the end, once", watcher{pos: 50000, end: 44100, written: 50000, lead: 4096}, 44100},
	} {
		if got := c.w.heard(); got != c.want {
			t.Errorf("%s: heard %d, want %d", c.name, got, c.want)
		}
	}
}
