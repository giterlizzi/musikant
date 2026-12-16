// Package app is the musikant program: the command line, playing a song
// on stdout or to a WAV, and the live modes with the screen and the keys.
// The main package at the root of the module only calls Main.
package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/giterlizzi/musikant/internal/score"
	"github.com/giterlizzi/musikant/internal/sink"
	"github.com/giterlizzi/musikant/internal/synth"
	"github.com/giterlizzi/musikant/stdlib"
)

const sampleRate = 44100

// allVoices, given to --keys, plays every voice of the song: a voice
// with this name is still there with Page Up and Page Down.
const allVoices = "all"

// liveOptions are what play does with a loop, the keyboard and the screen.
type liveOptions struct {
	voices []string // the voices of the keys, one per MIDI channel; none for no keys
	gate   float64
	tui    bool
	midi   string // the device of a MIDI keyboard; "" for none
	loop   bool   // play in a loop, reloading: --watch, --tui or --keys
	once   bool   // the loop plays the song once: --once

	midiOut   string  // the device the MIDI voices play on; "" for none
	midiDelay float64 // milliseconds the MIDI notes go later than the guess, or earlier
}

// run plays a song on stdout: once, or with live options in a loop,
// reloading it.
func run(in string, libDirs []string, live *liveOptions) error {
	// Binary audio on a terminal is only garbage: ask for a pipe instead.
	info, err := os.Stdout.Stat()
	if err == nil && info.Mode()&os.ModeCharDevice != 0 {
		return errors.New("stdout is a terminal: use -o song.wav or pipe into a player such as aplay")
	}
	pcm := sink.NewPCM(os.Stdout)
	if live != nil && live.loop {
		return playLive(in, libDirs, pcm, *live)
	}
	song, err := load(in, libDirs)
	if err != nil {
		return err
	}
	s, err := newStream(song, 0)
	if err != nil {
		return err
	}
	if live == nil || live.midiOut == "" {
		if msg := noMIDIOut(song); msg != "" {
			fmt.Fprintf(os.Stderr, "musikant: %s\n", msg)
		}
		return play(s, pcm)
	}
	// Written as fast as the player takes it: the pipe and the player
	// fill up at once, and what is written is heard from the start on.
	out, f, err := openMIDIOut(live.midiOut, midiDelay(0, live.midiDelay))
	if err != nil {
		return err
	}
	defer f.Close()
	defer out.close()
	return playMIDI(s, newMIDIVoices(song), out, pcm)
}

// playMIDI is play, with the MIDI voices sent to out as their sound is
// heard; at the end it waits for the last of them.
func playMIDI(s *synth.Stream, voices *midiVoices, out *midiSender, pcm sink.Sink) error {
	out.begin()
	out.send(voices.programs(0)...)
	block := make([]int16, 2*synth.BlockFrames)
	pos := 0
	never := func(string) bool { return false }
	for {
		n := s.Next(block)
		if n == 0 { // the notes that end with the song end here
			out.send(voices.cut(pos)...)
			time.Sleep(time.Until(out.due(pos)) + 10*time.Millisecond)
			return nil
		}
		out.send(voices.play(pos, n, pos, never)...)
		if err := pcm.Write(block[:2*n]); err != nil {
			return err
		}
		pos += n
	}
}

// midiDelay is how much later than it is written the sound is heard: the
// buffer of the player, less what the writing is ahead of the clock
// (lead frames), and the milliseconds of --midi-delay.
func midiDelay(lead int, ms float64) time.Duration {
	frames := max(0, playerFrames-lead)
	return time.Duration(frames)*time.Second/sampleRate + time.Duration(ms*float64(time.Millisecond))
}

// playLive is watch, with the keyboard and the screen if asked. The
// writing stays a few blocks ahead of the clock, so that a change is heard
// soon. With the keys the blocks are small and it stays just ahead, so
// that a key is heard at once: what is left is the buffer of the player.
func playLive(in string, libDirs []string, out sink.Sink, live liveOptions) error {
	opts := watchOptions{lead: 4 * synth.BlockFrames, voices: live.voices, gate: live.gate, once: live.once}
	if slices.Equal(live.voices, []string{allVoices}) {
		opts.voices, opts.all = nil, true
	}
	var log io.Writer = os.Stderr
	if len(live.voices) > 0 || live.tui { // the screen needs Ctrl+C to quit cleanly
		keys, restore, err := readKeys()
		if err != nil {
			return err
		}
		defer restore()
		opts.keys, log = keys, rawLog{os.Stderr}
	}
	if len(live.voices) > 0 {
		opts.block, opts.lead = 256, 1024
	}
	if live.midi != "" {
		notes, err := readMIDI(live.midi)
		if err != nil {
			return err
		}
		opts.midi = notes
	}
	if live.midiOut != "" {
		out, f, err := openMIDIOut(live.midiOut, midiDelay(opts.lead, live.midiDelay))
		if err != nil {
			return err
		}
		defer f.Close()
		defer out.close()
		opts.midiSink = out
	}
	opts.pace = pacer(opts.lead)
	if live.tui {
		scr, err := openScreen(os.Stderr)
		if err != nil {
			return err
		}
		defer scr.close() // before restore: the terminal is still raw
		opts.screen, log = scr, scr
	}
	return watch(in, libDirs, out, log, opts)
}

// stream loads a score file and prepares to synthesize it from frame from.
func stream(path string, libDirs []string, from int) (*synth.Stream, error) {
	s, err := load(path, libDirs)
	if err != nil {
		return nil, err
	}
	return newStream(s, from)
}

// load reads a song. "use" looks for files next to the file that uses
// them, then in libDirs, then in the standard library.
func load(path string, libDirs []string) (*score.Score, error) {
	return score.Load(path, readFile, append(slices.Clone(libDirs), stdlib.Dir))
}

// readFile reads a file from the disk, or from the standard library.
func readFile(path string) ([]byte, error) {
	if stdlib.Is(path) {
		return stdlib.Read(path)
	}
	return os.ReadFile(path)
}

func newStream(s *score.Score, from int) (*synth.Stream, error) {
	st, err := synth.NewStream(s.Events(), s.SynthVoices(), s.Room(), sampleRate, from)
	if err != nil {
		return nil, err
	}
	st.SetMaster(s.Master())
	return st, nil
}

// render synthesizes a whole score file.
func render(path string, libDirs []string) ([]int16, error) {
	s, err := stream(path, libDirs, 0)
	if err != nil {
		return nil, err
	}
	var all []int16
	err = play(s, sinkFunc(func(samples []int16) error {
		all = append(all, samples...)
		return nil
	}))
	return all, err
}

// play writes the stream to the sink a block at a time.
func play(s *synth.Stream, out sink.Sink) error {
	block := make([]int16, 2*synth.BlockFrames)
	for {
		n := s.Next(block)
		if n == 0 {
			return nil
		}
		if err := out.Write(block[:2*n]); err != nil {
			return err
		}
	}
}

// sinkFunc makes a function a sink.
type sinkFunc func(samples []int16) error

func (f sinkFunc) Write(samples []int16) error { return f(samples) }

// riffCodes are the codes of the LIST INFO chunk of a WAV for the fields
// of a song.
var riffCodes = map[string]string{
	"title": "INAM", "artist": "IART", "album": "IPRD", "year": "ICRD",
	"genre": "IGNR", "description": "ICMT", "copyright": "ICOP",
}

func writeWAV(in, path string, libDirs []string) error {
	song, err := load(in, libDirs)
	if err != nil {
		return err
	}
	s, err := newStream(song, 0)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w, err := sink.NewWAV(f, sampleRate)
	if err != nil {
		return err
	}
	var tags []sink.Tag
	for _, i := range song.Infos() {
		tags = append(tags, sink.Tag{ID: riffCodes[i.Key], Text: i.Value})
	}
	w.SetInfo(tags)
	if err := play(s, w); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return f.Close()
}
