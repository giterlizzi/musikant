package score

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/giterlizzi/musikant/internal/synth"
)

// option is an option of a voice: a word and its values. The same table
// reads a voice line, a "set" line and the lines of an instrument.
type option struct {
	name     string
	values   string // for the usage, e.g. "HZ CENTS [DELAY]": a value in [] may be left out
	min, max int    // how many values
	noSet    bool   // not changed by "set": the tracks already read depend on it
	read     func(v *synth.Voice, args []string) error
}

var options = []option{
	{name: "adsr", values: "A D S R", read: parseADSR},
	{name: "lp", values: "FREQ", read: func(v *synth.Voice, a []string) (err error) {
		v.Cutoff, err = positive("lp", a[0])
		return err
	}},
	{name: "q", values: "RESONANCE", read: func(v *synth.Voice, a []string) (err error) {
		v.Q, err = positive("q", a[0])
		return err
	}},
	{name: "hp", values: "FREQ", read: func(v *synth.Voice, a []string) (err error) {
		v.HighCut, err = positive("hp", a[0])
		return err
	}},
	{name: "vol", values: "V", read: func(v *synth.Voice, a []string) (err error) {
		v.Vol, err = positive("vol", a[0])
		return err
	}},
	{name: "pan", values: "P", read: func(v *synth.Voice, a []string) (err error) {
		v.Pan, err = between("pan", a[0], -1, 1, "pan must be between -1 (left) and 1 (right)")
		return err
	}},
	{name: "send", values: "S", read: func(v *synth.Voice, a []string) (err error) {
		v.Send, err = between("send", a[0], 0, 1, "")
		return err
	}},
	{name: "glide", values: "SECONDS", noSet: true, read: func(v *synth.Voice, a []string) (err error) {
		v.Glide, err = positive("glide", a[0])
		return err
	}},
	{name: "vowel", values: "V", read: func(v *synth.Voice, a []string) (err error) {
		v.Vowel, err = vowel(a[0])
		return err
	}},
	{name: "fenv", values: "A D S R OCTAVES", read: parseFilterEnv},
	{name: "slope", values: "12|24", read: func(v *synth.Voice, a []string) error {
		x, err := number("slope", a[0])
		if err == nil && x != 12 && x != 24 {
			err = fmt.Errorf("slope must be 12 or 24 (dB per octave), got %s", a[0])
		}
		v.Slope = int(x)
		return err
	}},
	{name: "pw", values: "WIDTH", read: func(v *synth.Voice, a []string) (err error) {
		v.PW, err = between("pw", a[0], 0.05, 0.95, "")
		return err
	}},
	{name: "pwm", values: "HZ DEPTH", read: parsePWM},
	{name: "vibrato", values: "HZ CENTS [DELAY]", read: parseVibrato},
	{name: "gm", values: "PROGRAM", read: func(v *synth.Voice, a []string) error {
		n, err := strconv.Atoi(a[0])
		if err != nil || n < 1 || n > 128 {
			return fmt.Errorf("gm is a General MIDI program, from 1 to 128, got %s", a[0])
		}
		v.Program = n
		return nil
	}},
}

func init() {
	// The number of values comes from the usage.
	for i := range options {
		o := &options[i]
		words := strings.Fields(o.values)
		o.max = len(words)
		o.min = len(slices.DeleteFunc(words, func(w string) bool { return strings.HasPrefix(w, "[") }))
	}
}

// optionNames are the words of the options, in the order of the table.
func optionNames() []string {
	var names []string
	for _, o := range options {
		names = append(names, o.name)
	}
	return names
}

func findOption(name string) (option, bool) {
	i := slices.IndexFunc(options, func(o option) bool { return o.name == name })
	if i < 0 {
		return option{}, false
	}
	return options[i], true
}

// optionsUsage is "[lp FREQ] [q RESONANCE] ...", for the usage of voice:
// all the options but adsr, which a voice must have.
func optionsUsage() string {
	var parts []string
	for _, o := range options[1:] {
		parts = append(parts, "["+o.name+" "+o.values+"]")
	}
	return strings.Join(parts, " ")
}

// readOptions reads options and their values, in any order. An optional
// value is taken when the next word is a number: no option is named
// with one. given collects the options read, which come once each; owner
// names what they belong to in that error ("" for a voice line).
func readOptions(v *synth.Voice, opts []string, given map[string]bool, owner string, set bool) error {
	var last option
	for len(opts) > 0 {
		key := opts[0]
		o, ok := findOption(key)
		if !ok && isNumber(key) && last.name != "" {
			return fmt.Errorf("usage: %s %s", last.name, last.values) // a value too many
		}
		if !ok {
			return fmt.Errorf("unknown voice option %q", key)
		}
		last = o
		if set && o.noSet {
			return fmt.Errorf("%s cannot be set: give it where the voice is defined", key)
		}
		if given[key] {
			return fmt.Errorf("%s%s already given", owner, key)
		}
		given[key] = true
		n := 0
		for n < o.max && 1+n < len(opts) && (n < o.min || isNumber(opts[1+n])) {
			n++
		}
		if n < o.min {
			return fmt.Errorf("usage: %s %s", key, o.values)
		}
		if err := o.read(v, opts[1:1+n]); err != nil {
			return err
		}
		opts = opts[1+n:]
	}
	return nil
}

// checkVoice checks the options of a complete voice against each other,
// and gives q its default. given are the options read last: a MIDI voice
// takes only gm, the sound is made outside.
func checkVoice(v *synth.Voice, given map[string]bool) error {
	if v.Channel != 0 {
		for _, o := range options {
			if given[o.name] && o.name != "gm" {
				return fmt.Errorf("%s on a MIDI voice: the instrument outside makes its sound, only gm applies", o.name)
			}
		}
		return nil
	}
	if v.Cutoff == 0 {
		switch {
		case v.Q != 0:
			return fmt.Errorf("q without lp: resonance belongs to the filter")
		case v.Slope != 0:
			return fmt.Errorf("slope without lp: it is the slope of the low-pass")
		case v.FilterOctaves != 0:
			return fmt.Errorf("fenv without lp: the envelope moves the filter")
		}
	}
	if v.Cutoff != 0 && v.Q == 0 {
		v.Q = synth.DefaultQ
	}
	pitched := len(v.Partials) > 0 || synth.IsPeriodic(v.Wave)
	if v.Glide > 0 && !pitched {
		return fmt.Errorf("glide needs a pitched waveform, not %q", v.Wave)
	}
	if v.VibratoRate != 0 && !pitched {
		return fmt.Errorf("vibrato needs a pitched waveform, not %q", v.Wave)
	}
	square := v.Wave == "square" || slices.ContainsFunc(v.Partials, func(p synth.Partial) bool { return p.Wave == "square" })
	if (v.PW != 0 || v.PWMRate != 0) && !square {
		return fmt.Errorf("pw and pwm need a square wave")
	}
	return nil
}

// between reads a number from lo to hi; msg replaces the usual error.
func between(what, s string, lo, hi float64, msg string) (float64, error) {
	x, err := number(what, s)
	if err != nil {
		return 0, err
	}
	if x < lo || x > hi {
		if msg == "" {
			msg = fmt.Sprintf("%s must be between %v and %v", what, lo, hi)
		}
		return 0, fmt.Errorf("%s, got %s", msg, s)
	}
	return x, nil
}

// isNumber reports whether s reads as a number.
func isNumber(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}
