package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/giterlizzi/musikant/internal/score"
)

// msgs writes messages as "frame:bytes" for the tests.
func msgs(ms []midiMsg) string {
	var parts []string
	for _, m := range ms {
		parts = append(parts, fmt.Sprintf("%d:% x", m.frame, m.data))
	}
	return strings.Join(parts, ", ")
}

func TestMIDIVoicesPlay(t *testing.T) {
	// Eighths at 120: 11025 frames each. The voice of oscillators stays
	// out of it.
	song, err := score.Parse("song.mus", strings.NewReader("tempo 120\nvoice piano midi 3 gm 5\nvoice lead saw adsr 0 0 1 0\n"+
		"pattern p c4 d4!5 - -\ntrack piano p\ntrack lead p\n"))
	if err != nil {
		t.Fatal(err)
	}
	m := newMIDIVoices(song)
	never := func(string) bool { return false }
	always := func(string) bool { return true }
	steps := []struct {
		got  []midiMsg
		want string
	}{
		{m.programs(0), "0:c2 04"},
		// Written from frame 100 of the output on.
		{m.play(0, 11025, 100, never), "100:92 3c 7f"},
		// At the same frame the off comes first; !5 is 71 of 127.
		{m.play(11025, 11025, 11125, never), "11125:82 3c 00, 11125:92 3e 47"},
		{m.play(22050, 1000, 22150, never), "22150:82 3e 00"},
		// A jump back: the notes start again from there.
		{m.play(0, 100, 30000, never), "30000:92 3c 7f"},
		// Muted: the note ends, and no other starts.
		{m.play(100, 11025, 30100, always), "30100:82 3c 00"},
		{m.play(11125, 100, 41125, always), ""},
	}
	for i, s := range steps {
		if got := msgs(s.got); got != s.want {
			t.Errorf("step %d: got %q, want %q", i, got, s.want)
		}
	}
	// A cut ends what sounds.
	m.play(0, 100, 50000, never)
	if got, want := msgs(m.cut(50100)), "50100:82 3c 00"; got != want {
		t.Errorf("cut: got %q, want %q", got, want)
	}
}

// syncBuffer is a buffer the sender writes to from its goroutine.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return bytes.Clone(b.buf.Bytes())
}

// waitFor waits until the sender wrote n bytes.
func waitFor(t *testing.T, b *syncBuffer, n int) {
	t.Helper()
	for range 200 {
		if len(b.bytes()) >= n {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("wrote % x, want %d bytes", b.bytes(), n)
}

func TestMIDISender(t *testing.T) {
	// Due long ago: sent at once, by frame whatever the order queued.
	var b syncBuffer
	s := newMIDISender(&b, -time.Hour)
	s.send(midiMsg{20, noteOff(1, 60)})
	s.send(midiMsg{10, noteOn(1, 60, 1)})
	waitFor(t, &b, 6)
	s.close() // All Notes Off on the channel played
	if got, want := b.bytes(), []byte{0x90, 60, 127, 0x80, 60, 0, 0xb0, 123, 0}; !bytes.Equal(got, want) {
		t.Errorf("wrote % x, want % x", got, want)
	}

	// Due in an hour: still waiting at the end, and dropped.
	var later syncBuffer
	s = newMIDISender(&later, time.Hour)
	s.send(midiMsg{0, noteOn(2, 60, 1)})
	time.Sleep(10 * time.Millisecond)
	s.close()
	if got, want := later.bytes(), []byte{0xb1, 123, 0}; !bytes.Equal(got, want) {
		t.Errorf("wrote % x, want % x", got, want)
	}
}

func TestWatchMIDIOut(t *testing.T) {
	// A round of a second: the note of the MIDI voice starts in each.
	path := filepath.Join(t.TempDir(), "song.mus")
	text := "tempo 120\nvoice piano midi 2 gm 5\npattern p c3 - - -\ntrack piano p\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	var b syncBuffer
	sender := newMIDISender(&b, -time.Hour)
	var log strings.Builder
	out := &script{t: t, path: path, stop: 60}
	if err := watch(path, nil, out, &log, watchOptions{midiSink: sender}); err == nil || err.Error() != errStop {
		t.Fatalf("watch ended with %v", err)
	}
	want := []byte{0xc1, 4, 0x91, 48, 127, 0x81, 48, 0, 0x91, 48, 127}
	waitFor(t, &b, len(want))
	sender.close()
	if got := b.bytes(); !bytes.HasPrefix(got, want) {
		t.Errorf("wrote % x, want it to start with % x", got, want)
	}
	if strings.Contains(log.String(), "without --midi-out") {
		t.Errorf("log:\n%s", log.String())
	}
	for i, w := range out.writes {
		if strings.Trim(fmt.Sprint(w), "[0 ]") != "" {
			t.Fatalf("block %d is not silent", i)
		}
	}

	// Without --midi-out the voice is silent, and the log says so.
	log.Reset()
	out = &script{t: t, path: path, stop: 2}
	watch(path, nil, out, &log, watchOptions{})
	if want := "musikant: MIDI voices without --midi-out, silent: piano\n"; !strings.Contains(log.String(), want) {
		t.Errorf("log:\n%s\nwant %q", log.String(), want)
	}
}

func TestWatchKeysOnAMIDIVoice(t *testing.T) {
	// The PC keys play the MIDI voice outside: an on, and the off a gate
	// later.
	path := filepath.Join(t.TempDir(), "song.mus")
	if err := os.WriteFile(path, []byte("tempo 120\nvoice piano midi 1\nvoice v sine adsr 0 0 1 0\npattern p c3 -\ntrack v p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	keys := make(chan action, 1)
	keys <- action{play: true, note: 0}
	var b syncBuffer
	sender := newMIDISender(&b, -time.Hour)
	out := &script{t: t, path: path, stop: 20}
	opts := watchOptions{midiSink: sender, keys: keys, voices: []string{"piano"}, gate: 0.1}
	if err := watch(path, nil, out, &bytes.Buffer{}, opts); err == nil || err.Error() != errStop {
		t.Fatalf("watch ended with %v", err)
	}
	want := []byte{0x90, 48, 102, 0x80, 48, 0} // keyVelocity, 0.8 of 127
	waitFor(t, &b, len(want))
	sender.close()
	if got := b.bytes(); !bytes.HasPrefix(got, want) {
		t.Errorf("wrote % x, want it to start with % x", got, want)
	}
}
