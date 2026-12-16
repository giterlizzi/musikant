package score

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/giterlizzi/musikant/internal/synth"
)

// Effect is an effect on a voice, as written. The time of an echo is in
// ticks, so that it follows the tempo; it becomes seconds in SynthVoices.
type Effect struct {
	synth.Effect
	Ticks int // echo only
}

// The defaults of each effect, and the options it accepts.
var effects = map[string]struct {
	defaults synth.Effect
	options  []string
}{
	"echo":   {synth.Effect{Kind: "echo", Feedback: 0.4, Mix: 0.3}, []string{"feedback", "mix"}},
	"chorus": {synth.Effect{Kind: "chorus", Rate: 0.8, Depth: 3, Mix: 0.5}, []string{"rate", "depth", "mix"}},
	"phaser": {synth.Effect{Kind: "phaser", Rate: 0.4, Depth: 0.8, Feedback: 0.5, Mix: 0.5}, []string{"rate", "depth", "feedback", "mix"}},
}

// fx VOICE vocoder FILE [bands N]: see parseVocoder, which reads the file.
// fx VOICE echo TIME [feedback F] [mix M]
// fx VOICE chorus [rate HZ] [depth MS] [mix M]
// fx VOICE phaser [rate HZ] [depth D] [feedback F] [mix M]
// A voice can have several effects: they run in the order written.
func (s *Score) parseFx(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: fx VOICE echo|chorus|phaser|vocoder [option VALUE]...")
	}
	name, kind := args[0], args[1]
	if v, ok := s.Voices[name]; !ok {
		return fmt.Errorf("voice %q not defined", name)
	} else if v.Channel != 0 {
		return fmt.Errorf("effect on the MIDI voice %q: the instrument outside makes its sound", name)
	}
	spec, ok := effects[kind]
	if !ok {
		return fmt.Errorf("unknown effect %q: use echo, chorus, phaser or vocoder", kind)
	}
	e := Effect{Effect: spec.defaults}
	opts := args[2:]
	if kind == "echo" {
		if len(opts) == 0 {
			return fmt.Errorf("usage: fx VOICE echo TIME [feedback F] [mix M]")
		}
		t, err := parseDuration(opts[0])
		if err != nil {
			return err
		}
		e.Ticks, opts = t, opts[1:]
	}

	for len(opts) > 0 {
		key := opts[0]
		if !slices.Contains(spec.options, key) {
			return fmt.Errorf("unknown %s option %q", kind, key)
		}
		if len(opts) < 2 {
			return fmt.Errorf("missing value for %q", key)
		}
		x, err := effectOption(kind, key, opts[1])
		if err != nil {
			return err
		}
		opts = opts[2:]
		switch key {
		case "feedback":
			e.Feedback = x
		case "mix":
			e.Mix = x
		case "rate":
			e.Rate = x
		case "depth":
			e.Depth = x
		}
	}
	if s.Effects == nil {
		s.Effects = map[string][]Effect{}
	}
	s.Effects[name] = append(s.Effects[name], e)
	return nil
}

// parseVocoder reads "fx VOICE vocoder FILE [bands N]". The file is looked
// for like a use: next to the file being read, then in the -I folders.
func (l *loader) parseVocoder(args []string) error {
	const usage = "usage: fx VOICE vocoder FILE.wav [bands N]"
	if len(args) != 3 && len(args) != 5 {
		return fmt.Errorf(usage)
	}
	name, file := args[0], args[2]
	if v, ok := l.s.Voices[name]; !ok {
		return fmt.Errorf("voice %q not defined", name)
	} else if v.Channel != 0 {
		return fmt.Errorf("effect on the MIDI voice %q: the instrument outside makes its sound", name)
	}
	if !strings.EqualFold(filepath.Ext(file), ".wav") {
		return fmt.Errorf("vocoder needs a .wav file, got %q", file)
	}
	e := Effect{Kind: "vocoder", Bands: 16}
	if len(args) == 5 {
		n, err := strconv.Atoi(args[4])
		switch {
		case args[3] != "bands":
			return fmt.Errorf("unknown vocoder option %q", args[3])
		case err != nil || n < 8 || n > 32:
			return fmt.Errorf("bands must be a whole number from 8 to 32, got %s", args[4])
		}
		e.Bands = n
	}

	path, data, err := l.find(l.names[len(l.names)-1], file)
	if err != nil {
		return err
	}
	snd, err := synth.ReadWAV(data)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	e.Modulator, e.ModRate = snd.Samples, snd.Rate
	if l.s.Effects == nil {
		l.s.Effects = map[string][]Effect{}
	}
	l.s.Effects[name] = append(l.s.Effects[name], e)
	return nil
}

// effectOption reads and checks one option value.
func effectOption(kind, key, val string) (float64, error) {
	x, err := number(key, val)
	if err != nil {
		return 0, err
	}
	switch {
	case key == "mix" && (x < 0 || x > 1):
		return 0, fmt.Errorf("mix must be between 0 and 1, got %s", val)
	case key == "feedback" && (x < 0 || x > 0.95):
		return 0, fmt.Errorf("feedback must be between 0 and 0.95, got %s", val)
	case key == "rate" && x <= 0:
		return 0, fmt.Errorf("rate must be positive, got %s", val)
	case key == "depth" && kind == "chorus" && (x <= 0 || x > 10):
		return 0, fmt.Errorf("chorus depth must be between 0 and 10 ms, got %s", val)
	case key == "depth" && kind == "phaser" && (x <= 0 || x > 1):
		return 0, fmt.Errorf("phaser depth must be between 0 and 1, got %s", val)
	}
	return x, nil
}
