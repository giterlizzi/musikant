package score

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/giterlizzi/musikant/internal/synth"
)

// LFO is an "lfo" line: it moves a parameter of a voice in cycles of Steps
// steps, for the whole song.
type LFO struct {
	Voice, Param string
	Shape        string
	Depth        float64
	Steps        int
}

// lfoRange is where each parameter stays, however deep the LFO.
var lfoRange = map[string][2]float64{
	"lp": {20, 20000}, "hp": {20, 20000}, "q": {0.1, 40},
	"vol": {0, 10}, "pan": {-1, 1}, "send": {0, 1}, "vowel": {1, 5},
}

// lfo VOICE.PARAM DEPTH every N [sine|triangle|saw|square]
// A later line on the same parameter takes the place of the earlier one;
// depth 0 takes the LFO away.
func (s *Score) parseLFO(args []string) error {
	const usage = "usage: lfo VOICE.PARAM DEPTH every N [sine|triangle|saw|square]"
	if (len(args) != 4 && len(args) != 5) || args[2] != "every" {
		return fmt.Errorf(usage)
	}
	dot := strings.LastIndex(args[0], ".")
	if dot < 0 {
		return fmt.Errorf(usage)
	}
	l := LFO{Voice: args[0][:dot], Param: args[0][dot+1:], Shape: "sine"}
	if err := s.automatable(l.Voice, l.Param, "moved by an lfo"); err != nil {
		return err
	}
	depth, err := number("lfo depth", args[1])
	if err != nil {
		return err
	}
	if depth < 0 {
		return fmt.Errorf("lfo depth cannot be negative, got %s", args[1])
	}
	if (l.Param == "lp" || l.Param == "hp") && depth > 10 {
		return fmt.Errorf("lfo depth on %s is in octaves: at most 10, got %s", l.Param, args[1])
	}
	l.Depth = depth
	if l.Steps, err = strconv.Atoi(args[3]); err != nil || l.Steps < 1 {
		return fmt.Errorf("invalid number of steps %q", args[3])
	}
	if len(args) == 5 {
		if !slices.Contains([]string{"sine", "triangle", "saw", "square"}, args[4]) {
			return fmt.Errorf("unknown lfo shape %q: use sine, triangle, saw or square", args[4])
		}
		l.Shape = args[4]
	}
	s.LFOs = slices.DeleteFunc(s.LFOs, func(o LFO) bool { return o.Voice == l.Voice && o.Param == l.Param })
	if l.Depth > 0 {
		s.LFOs = append(s.LFOs, l)
	}
	return nil
}

// automatable checks that a parameter of a voice can move: by an "auto"
// or an "lfo" (what), whose stage must exist in the voice.
func (s *Score) automatable(voice, param, what string) error {
	v, ok := s.Voices[voice]
	if !ok {
		return fmt.Errorf("voice %q not defined", voice)
	}
	switch {
	case v.Channel != 0:
		return fmt.Errorf("%s.%s cannot be %s: %s is a MIDI voice, the instrument outside makes its sound", voice, param, what, voice)
	case !slices.Contains([]string{"lp", "q", "hp", "vol", "pan", "send", "vowel"}, param):
		return fmt.Errorf("parameter %q cannot be %s: use lp, q, hp, vol, pan, send or vowel", param, what)
	case param == "vowel" && v.Vowel == 0:
		return fmt.Errorf("voice %q has no vowel: no formant filter to automate", voice)
	case param == "hp" && v.HighCut == 0:
		return fmt.Errorf("voice %q has no hp: no high-pass to automate", voice)
	case (param == "lp" || param == "q") && v.Cutoff == 0:
		return fmt.Errorf("voice %q has no lp: no filter to automate", voice)
	}
	return nil
}

// addLFOs gives the voices their LFOs, now that the tempo is known.
func (s *Score) addLFOs(voices map[string]synth.Voice) {
	for _, l := range s.LFOs {
		v := voices[l.Voice]
		r := lfoRange[l.Param]
		lfo := synth.LFO{Shape: l.Shape, Depth: l.Depth, Period: s.seconds(l.Steps * ticksPerStep), Min: r[0], Max: r[1]}
		switch l.Param {
		case "lp":
			v.CutoffLFO = lfo
		case "q":
			v.QLFO = lfo
		case "hp":
			v.HighCutLFO = lfo
		case "vol":
			v.VolLFO = lfo
		case "pan":
			v.PanLFO = lfo
		case "send":
			v.SendLFO = lfo
		case "vowel":
			v.VowelLFO = lfo
		}
		voices[l.Voice] = v
	}
}
