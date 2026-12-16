package score

import (
	"fmt"
	"slices"

	"github.com/giterlizzi/musikant/internal/synth"
)

// openInstrument is the instrument being read, between "instrument" and
// "end".
type openInstrument struct {
	voice synth.Voice
	name  string
	file  string
	line  int
	given map[string]bool // adsr and the options: each once
}

// instrument NAME
func (l *loader) openInstrument(file string, line int, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: instrument NAME")
	}
	name := args[0]
	if l.inst != nil {
		return fmt.Errorf("instrument %q inside instrument %q: missing end", name, l.inst.name)
	}
	if err := l.s.newVoiceName(name); err != nil {
		return err
	}
	l.inst = &openInstrument{name: name, file: file, line: line, given: map[string]bool{}}
	return nil
}

// instrumentLine reads a line inside an instrument: a partial, the adsr or
// voice options. Everything but partial comes at most once.
func (l *loader) instrumentLine(f []string) error {
	in := l.inst
	if f[0] == "partial" {
		p, err := parsePartial(f[1:])
		if err != nil {
			return err
		}
		in.voice.Partials = append(in.voice.Partials, p)
		return nil
	}

	// The other lines are voice options, adsr included, more than one on
	// a line if wanted; they are checked against each other at the end.
	return readOptions(&in.voice, f, in.given, fmt.Sprintf("instrument %q: ", in.name), false)
}

// partial WAVE [ratio R] [detune CENTS] [gain G] [decay SECONDS] [fm INDEX] [fmratio R] [fmdecay SECONDS]
func parsePartial(args []string) (synth.Partial, error) {
	p := synth.Partial{Ratio: 1, Gain: 1}
	if len(args) == 0 || len(args)%2 == 0 {
		return p, fmt.Errorf("usage: partial WAVE [ratio R] [detune CENTS] [gain G] [decay SECONDS] [fm INDEX] [fmratio R] [fmdecay SECONDS]")
	}
	p.Wave = args[0]
	if synth.IsDrum(p.Wave) {
		return p, fmt.Errorf("drums cannot be partials: %q", p.Wave)
	}
	if !synth.IsPeriodic(p.Wave) {
		return p, fmt.Errorf("unknown waveform %q", p.Wave)
	}

	opts := args[1:]
	for len(opts) > 0 {
		key, val := opts[0], opts[1]
		opts = opts[2:]
		var err error
		switch key {
		case "ratio":
			p.Ratio, err = positive(key, val)
		case "detune":
			p.Detune, err = number(key, val)
		case "gain":
			p.Gain, err = positive(key, val)
		case "decay":
			p.Decay, err = positive(key, val)
		case "fm":
			p.FM, err = positive(key, val)
			if err == nil && p.FM > 20 {
				err = fmt.Errorf("fm must be at most 20, got %s", val)
			}
		case "fmratio":
			p.FMRatio, err = positive(key, val)
		case "fmdecay":
			p.FMDecay, err = positive(key, val)
		default:
			err = fmt.Errorf("unknown partial option %q", key)
		}
		if err != nil {
			return p, err
		}
	}
	if p.FM == 0 && (slices.Contains(args, "fmratio") || slices.Contains(args, "fmdecay")) {
		return p, fmt.Errorf("fmratio and fmdecay need fm: the modulation index")
	}
	return p, nil
}

// closeInstrument turns the instrument into a voice.
func (l *loader) closeInstrument() error {
	in := l.inst
	l.inst = nil
	if len(in.voice.Partials) == 0 {
		return fmt.Errorf("instrument %q has no partial", in.name)
	}
	if !in.given["adsr"] {
		return fmt.Errorf("instrument %q has no adsr", in.name)
	}
	if err := checkVoice(&in.voice, in.given); err != nil {
		return fmt.Errorf("instrument %q: %v", in.name, err)
	}
	l.s.Voices[in.name] = in.voice
	return nil
}
