// Command musikant renders a .mus score to a WAV file, or to raw PCM on stdout.
// On stdout it plays while it computes: the first block is out at once.
//
//	musikant -o brano.wav brano.mus
//	musikant brano.mus | aplay -f S16_LE -r 44100 -c 2
//	musikant -I strumenti -o brano.wav brano.mus
//	musikant -watch brano.mus | aplay -f S16_LE -r 44100 -c 2
//	musikant -keys lead brano.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
//	musikant -tui -keys lead brano.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/giterlizzi/musikant/internal/score"
	"github.com/giterlizzi/musikant/internal/sink"
	"github.com/giterlizzi/musikant/internal/synth"
	"github.com/giterlizzi/musikant/stdlib"
)

const sampleRate = 44100

// dirList is a flag that can be repeated: -I a -I b.
type dirList []string

func (d *dirList) String() string { return strings.Join(*d, ", ") }

func (d *dirList) Set(dir string) error {
	*d = append(*d, dir)
	return nil
}

func main() {
	out := flag.String("o", "", "output WAV file (without it: raw PCM on stdout)")
	watching := flag.Bool("watch", false, "play on stdout in a loop, and reload the song when its files change")
	keys := flag.String("keys", "", "play `VOICE` with the keyboard of the PC, over the song (as -watch)")
	gate := flag.Float64("gate", 0.3, "how long a note of -keys lasts, in `seconds`")
	tui := flag.Bool("tui", false, "show the song playing, the keys and the messages on the terminal (as -watch)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	var libDirs dirList
	flag.Var(&libDirs, "I", "directory where `use` looks for files (repeatable)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: musikant [-I dir]... [-o song.wav | [-watch] [-tui] [-keys VOICE [-gate S]]] song.mus")
		fmt.Fprintln(os.Stderr, "       musikant -version")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("musikant", programVersion())
		return
	}
	live := *watching || *keys != "" || *tui
	if flag.NArg() != 1 || (live && *out != "") || *gate <= 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *out, live, liveOptions{voice: *keys, gate: *gate, tui: *tui}, libDirs); err != nil {
		fmt.Fprintln(os.Stderr, "musikant:", err)
		os.Exit(1)
	}
}

// liveOptions are what -watch does with the keyboard and the screen.
type liveOptions struct {
	voice string // the voice of the keys; "" for none
	gate  float64
	tui   bool
}

func run(in, out string, watching bool, live liveOptions, libDirs []string) error {
	if out != "" {
		return writeWAV(in, out, libDirs)
	}
	// Binary audio on a terminal is only garbage: ask for a pipe instead.
	info, err := os.Stdout.Stat()
	if err == nil && info.Mode()&os.ModeCharDevice != 0 {
		return errors.New("stdout is a terminal: use -o song.wav or pipe into a player such as aplay")
	}
	pcm := sink.NewPCM(os.Stdout)
	if watching {
		return playLive(in, libDirs, pcm, live)
	}
	s, err := stream(in, libDirs, 0)
	if err != nil {
		return err
	}
	return play(s, pcm)
}

// playLive is watch, with the keyboard and the screen if asked. The
// writing stays a few blocks ahead of the clock, so that a change is heard
// soon. With the keys the blocks are small and it stays just ahead, so
// that a key is heard at once: what is left is the buffer of the player.
func playLive(in string, libDirs []string, out sink.Sink, live liveOptions) error {
	opts := watchOptions{lead: 4 * synth.BlockFrames, voice: live.voice, gate: live.gate}
	var log io.Writer = os.Stderr
	if live.voice != "" || live.tui { // the screen needs Ctrl+C to quit cleanly
		keys, restore, err := readKeys()
		if err != nil {
			return err
		}
		defer restore()
		opts.keys, log = keys, rawLog{os.Stderr}
	}
	if live.voice != "" {
		opts.block, opts.lead = 256, 1024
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
