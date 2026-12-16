// Package score reads a .mus file and turns it into events.
package score

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/giterlizzi/musikant/internal/synth"
)

// Pattern is a sequence of steps: from a "pattern" line, steps of the same
// length (an eighth note, unless written otherwise); from a "phrase" line,
// free durations.
type Pattern []Step

// Track plays a sequence of patterns and phrases on a voice, repetitions
// already expanded.
type Track struct {
	Voice    string
	Patterns []string
}

// Auto is one automation ramp, in steps. Ramps on the same parameter
// follow each other: the first starts at the beginning of the song, or of
// the section it belongs to.
type Auto struct {
	Voice    string // or master
	Param    string // "lp", "q", "hp", "vol", "pan", "send" or "vowel"
	From, To float64
	Steps    int
	After    int // steps of wait before the ramp, holding the value
}

// master is the name for the volume of the whole mix in "auto master.vol":
// no voice can have it.
const master = "master"

// newVoiceName checks the name of a new voice.
func (s *Score) newVoiceName(name string) error {
	if name == master {
		return fmt.Errorf("%q is reserved for the volume of the mix, as in \"auto master.vol\"", name)
	}
	if _, ok := s.Voices[name]; ok {
		return fmt.Errorf("voice %q already defined", name)
	}
	return nil
}

// Section is a group of tracks that start together and last the same.
type Section struct {
	Tracks []Track
	Autos  []Auto
	Ticks  int // length
}

type Score struct {
	// What the song says about itself, a line each: "title", "artist"...
	Title, Artist, Album, Year, Genre, Description, Copyright string

	Tempo float64 // beats per minute

	// Swing delays every second step of a grid of SwingTicks: in each
	// pair, the first step lasts Swing of the pair (0.5 to 0.75), the
	// second the rest. 0 means no swing.
	Swing      float64
	SwingTicks int

	Reverb *synth.Reverb // the room; nil for the default one

	Voices   map[string]synth.Voice
	Origins  map[string]Origin   // where each voice is defined
	Effects  map[string][]Effect // per voice, in order; nil if none
	LFOs     []LFO               // one per voice and parameter at most
	Patterns map[string]Pattern

	// A song is either tracks and automation outside sections, all starting
	// at time zero, or sections played in the order of the arrangement.
	Tracks      []Track
	Autos       []Auto
	Sections    map[string]Section
	Arrangement []string // section names, repetitions already expanded

	Cover []string // the drawing of "cover", a line each; nil without one

	Files []string // every file read: the song, its libraries, the WAVs
}

// Origin is where a voice is defined, and what its comment says: the
// comment at the end of its line, or else the comment lines just above
// it, without the headings that start with "---".
type Origin struct {
	File    string
	Line    int
	Comment string
}

// Parse reads a score from memory. name is used in error messages, which
// have the form "name:line: message", and to find the files it includes.
func Parse(name string, r io.Reader) (*Score, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return newLoader(os.ReadFile, nil).load(name, data)
}

// fields splits a line and drops the comment. A comment starts with a word
// beginning with '#': a '#' inside a word is a sharp, as in "c#4".
func fields(line string) []string {
	f := strings.Fields(line)
	for i, w := range f {
		if strings.HasPrefix(w, "#") {
			return f[:i]
		}
	}
	return f
}

// tempo N
func (s *Score) parseTempo(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: tempo N")
	}
	bpm, err := number("tempo", args[0])
	if err != nil {
		return err
	}
	if bpm <= 0 {
		return fmt.Errorf("tempo must be positive, got %s", args[0])
	}
	s.Tempo = bpm
	return nil
}

// swing PERCENT [STEP]
// PERCENT is the share of each pair of steps given to the first: 50 is
// straight, 66 is a triplet feel. STEP is 8 (eighths) or 16.
func (s *Score) parseSwing(args []string) error {
	if len(args) != 1 && len(args) != 2 {
		return fmt.Errorf("usage: swing PERCENT [STEP]")
	}
	pct, err := number("swing", args[0])
	if err != nil {
		return err
	}
	if pct < 50 || pct > 75 {
		return fmt.Errorf("swing must be between 50 and 75, got %s", args[0])
	}
	step := ticksPerStep
	if len(args) == 2 {
		switch args[1] {
		case "8":
		case "16":
			step = ticksPerStep / 2
		default:
			return fmt.Errorf("invalid swing step %q: use 8 or 16", args[1])
		}
	}
	s.Swing, s.SwingTicks = pct/100, step
	if pct == 50 {
		s.Swing = 0
	}
	return nil
}

// Room is the reverb of the song.
func (s *Score) Room() synth.Reverb {
	if s.Reverb == nil {
		return synth.DefaultReverb
	}
	return *s.Reverb
}

// reverb [size S] [damp D]
func (s *Score) parseReverb(args []string) error {
	if len(args)%2 != 0 {
		return fmt.Errorf("usage: reverb [size S] [damp D]")
	}
	r := synth.DefaultReverb
	for i := 0; i < len(args); i += 2 {
		x, err := number(args[i], args[i+1])
		if err != nil {
			return err
		}
		if x < 0 || x > 1 {
			return fmt.Errorf("%s must be between 0 and 1, got %s", args[i], args[i+1])
		}
		switch args[i] {
		case "size":
			r.Size = x
		case "damp":
			r.Damp = x
		default:
			return fmt.Errorf("unknown reverb option %q: use size or damp", args[i])
		}
	}
	s.Reverb = &r
	return nil
}

// set VOICE option VALUE...
// It changes the options of a voice already defined, also one from a
// library, for the whole song.
func (s *Score) parseSet(args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: set VOICE option VALUE...")
	}
	v, ok := s.Voices[args[0]]
	if !ok {
		return fmt.Errorf("voice %q not defined", args[0])
	}
	// glide cannot be set: the tracks already read were checked for
	// chords against the voice as it was.
	given := map[string]bool{}
	if err := readOptions(&v, args[1:], given, "", true); err != nil {
		return err
	}
	if err := checkVoice(&v, given); err != nil {
		return err
	}
	s.Voices[args[0]] = v
	return nil
}

// voice NAME WAVE adsr A D S R [option VALUE]...
func (s *Score) parseVoice(args []string) error {
	if len(args) >= 2 && args[1] == "midi" {
		return s.parseMIDIVoice(args)
	}
	if len(args) < 7 || args[2] != "adsr" {
		if len(args) >= 3 && args[1] == "like" {
			return s.parseLike(args)
		}
		return fmt.Errorf("usage: voice NAME WAVE adsr A D S R %s, or voice NAME like VOICE [option VALUE]..., or voice NAME midi CHANNEL [gm PROGRAM]", optionsUsage())
	}
	if args[1] == "like" {
		return s.parseLike(args)
	}
	name, wave := args[0], args[1]
	if err := s.newVoiceName(name); err != nil {
		return err
	}
	if !synth.IsWave(wave) {
		return fmt.Errorf("unknown waveform %q", wave)
	}

	v := synth.Voice{Wave: wave}
	given := map[string]bool{}
	if err := readOptions(&v, args[2:], given, "", false); err != nil {
		return err
	}
	if err := checkVoice(&v, given); err != nil {
		return err
	}
	s.Voices[name] = v
	return nil
}

// voice NAME midi CHANNEL [gm PROGRAM]
// A voice that an instrument outside plays, on a MIDI channel: a synth
// or a DAW with play --midi-out, the instrument of a track in a MIDI file.
func (s *Score) parseMIDIVoice(args []string) error {
	const usage = "usage: voice NAME midi CHANNEL [gm PROGRAM]"
	if len(args) < 3 {
		return fmt.Errorf(usage)
	}
	name := args[0]
	if err := s.newVoiceName(name); err != nil {
		return err
	}
	channel, err := strconv.Atoi(args[2])
	if err != nil || channel < 1 || channel > 16 {
		return fmt.Errorf("a MIDI channel goes from 1 to 16, got %s", args[2])
	}
	v := synth.Voice{Channel: channel}
	given := map[string]bool{}
	if err := readOptions(&v, args[3:], given, "", false); err != nil {
		return err
	}
	if err := checkVoice(&v, given); err != nil {
		return err
	}
	s.Voices[name] = v
	return nil
}

// voice NAME like VOICE [option VALUE]...
// A copy of a voice already defined, with its effects, and with some
// options changed.
func (s *Score) parseLike(args []string) error {
	name, other := args[0], args[2]
	if err := s.newVoiceName(name); err != nil {
		return err
	}
	v, ok := s.Voices[other]
	if !ok {
		return fmt.Errorf("voice %q not defined", other)
	}
	v.Partials = slices.Clone(v.Partials)
	given := map[string]bool{}
	if err := readOptions(&v, args[3:], given, "", false); err != nil {
		return err
	}
	if err := checkVoice(&v, given); err != nil {
		return err
	}
	s.Voices[name] = v
	if fx := s.Effects[other]; fx != nil {
		s.Effects[name] = slices.Clone(fx)
	}
	for _, l := range s.LFOs {
		if l.Voice == other {
			l.Voice = name
			s.LFOs = append(s.LFOs, l)
		}
	}
	return nil
}

// parseADSR reads the four values after "adsr".
func parseADSR(v *synth.Voice, args []string) error {
	adsr := []*float64{&v.Attack, &v.Decay, &v.Sustain, &v.Release}
	for i, label := range []string{"attack", "decay", "sustain", "release"} {
		x, err := number(label, args[i])
		if err != nil {
			return err
		}
		if x < 0 {
			return fmt.Errorf("%s cannot be negative, got %s", label, args[i])
		}
		*adsr[i] = x
	}
	if v.Sustain > 1 {
		return fmt.Errorf("sustain must be between 0 and 1, got %s", args[2])
	}
	return nil
}

// parseVibrato reads the values after "vibrato": its rate, its depth in
// cents and, if given, the seconds it takes to grow to full depth.
func parseVibrato(v *synth.Voice, args []string) error {
	var x [3]float64
	for i, name := range []string{"vibrato rate", "vibrato depth", "vibrato delay"}[:len(args)] {
		var err error
		if x[i], err = number(name, args[i]); err != nil {
			return err
		}
	}
	if x[0] <= 0 || x[0] > 20 {
		return fmt.Errorf("vibrato rate must be between 0 and 20 Hz, got %s", args[0])
	}
	if x[1] <= 0 || x[1] > 200 {
		return fmt.Errorf("vibrato depth must be between 0 and 200 cents, got %s", args[1])
	}
	if x[2] < 0 || x[2] > 10 {
		return fmt.Errorf("vibrato delay must be between 0 and 10 seconds, got %s", args[2])
	}
	v.VibratoRate, v.VibratoDepth, v.VibratoDelay = x[0], x[1], x[2]
	return nil
}

// parsePWM reads the two values after "pwm": the rate of the LFO that
// moves the pulse width, and how far it moves it.
func parsePWM(v *synth.Voice, args []string) error {
	rate, err := number("pwm rate", args[0])
	if err != nil {
		return err
	}
	depth, err := number("pwm depth", args[1])
	if err != nil {
		return err
	}
	if rate <= 0 || rate > 50 {
		return fmt.Errorf("pwm rate must be between 0 and 50 Hz, got %s", args[0])
	}
	if depth <= 0 || depth > 0.45 {
		return fmt.Errorf("pwm depth must be between 0 and 0.45, got %s", args[1])
	}
	v.PWMRate, v.PWMDepth = rate, depth
	return nil
}

// parseFilterEnv reads the five values after "fenv": an ADSR and the
// octaves the cutoff moves at its peak.
func parseFilterEnv(v *synth.Voice, args []string) error {
	var adsr synth.Voice
	if err := parseADSR(&adsr, args[:4]); err != nil {
		return fmt.Errorf("fenv: %v", err)
	}
	octaves, err := number("octaves", args[4])
	if err != nil {
		return err
	}
	if octaves == 0 || octaves < -10 || octaves > 10 {
		return fmt.Errorf("fenv octaves must be between -10 and 10, not 0, got %s", args[4])
	}
	v.FilterEnv = synth.ADSR{Attack: adsr.Attack, Decay: adsr.Decay, Sustain: adsr.Sustain, Release: adsr.Release}
	v.FilterOctaves = octaves
	return nil
}

// pattern NAME[:STEP] step...
// A step is "-" (rest), "x" (a drum hit at its own pitch), a note or a
// chord of notes joined by "+", optionally followed by "!velocity". All
// steps last STEP, a duration as in phrases: an eighth note if omitted.
func (s *Score) parsePattern(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: pattern NAME[:STEP] step...")
	}
	name, words := args[0], args[1:]
	ticks := ticksPerStep
	if before, step, found := strings.Cut(name, ":"); found {
		t, err := parseDuration(step)
		if err != nil {
			return err
		}
		name, ticks = before, t
	}
	if err := s.newPatternName(name); err != nil {
		return err
	}

	p := make(Pattern, len(words))
	for i, w := range words {
		e, err := parseElement(w, false)
		if err != nil {
			return err
		}
		p[i] = e.Step
		p[i].Ticks = ticks
	}
	s.Patterns[name] = p
	return nil
}

// phrase NAME element...
// An element is a pattern step with a duration (":4", ":8.") and a tie
// ("~"), and "r" as the rest. A duration lasts until the next one, as in
// LilyPond; the first is a quarter note. "|" is a bar check: the phrase
// must have reached a whole number of bars. Ties are resolved here: tied
// elements become one longer step.
func (s *Score) parsePhrase(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: phrase NAME element...")
	}
	name, words := args[0], args[1:]
	if err := s.newPatternName(name); err != nil {
		return err
	}

	var p Pattern
	tied := false       // the previous element ends with "~"
	dur := ticksPerBeat // the duration of an element without one
	bar, bars := 0, 0   // ticks since the last bar line, bar lines so far
	for _, w := range words {
		if w == "|" {
			bars++
			if err := barCheck(bar, bars); err != nil {
				return err
			}
			bar = 0
			continue
		}
		e, err := parseElement(w, true)
		if err != nil {
			return err
		}
		if e.hasDur {
			dur = e.Ticks
		} else {
			e.Ticks = dur
			if e.Bend != 0 {
				e.BendTo = dur
			}
		}
		bar += e.Ticks
		if !tied {
			p = append(p, e.Step)
			tied = e.tie
			continue
		}
		prev := &p[len(p)-1]
		switch {
		case len(e.Notes) == 0:
			return fmt.Errorf("tie into a rest: %q", w)
		case !slices.Equal(prev.endNotes(), e.Notes):
			return fmt.Errorf("tie between different notes: %q", w)
		case e.hasVel:
			return fmt.Errorf("velocity on tied note %q: the first note's velocity applies", w)
		case prev.Bend != 0 && e.Bend != 0:
			return fmt.Errorf("a tied note bends only once: %q", w)
		}
		if e.Bend != 0 { // the bend happens in this part of the tied note
			prev.Bend, prev.BendFrom, prev.BendTo = e.Bend, prev.Ticks, prev.Ticks+e.Ticks
		}
		prev.Ticks += e.Ticks
		tied = e.tie
	}
	if tied {
		return fmt.Errorf("phrase %q: tie without a following note", name)
	}
	s.Patterns[name] = p
	return nil
}

// barCheck checks the bar line number n of a phrase, reached after ticks
// since the previous one: one bar (a whole note, in 4/4) or a few.
func barCheck(ticks, n int) error {
	switch {
	case ticks == 0:
		return fmt.Errorf("bar check %d: empty bar", n)
	case ticks < ticksPerWhole:
		return fmt.Errorf("bar check %d: %s missing in the bar", n, fraction(ticksPerWhole-ticks))
	case ticks%ticksPerWhole != 0:
		return fmt.Errorf("bar check %d: %s too much in the bar", n, fraction(ticks%ticksPerWhole))
	}
	return nil
}

// fraction writes ticks as a fraction of a whole note: 12 is "1/16".
func fraction(ticks int) string {
	a, b := ticks, ticksPerWhole
	for b != 0 {
		a, b = b, a%b
	}
	return fmt.Sprintf("%d/%d", ticks/a, ticksPerWhole/a)
}

// newPatternName checks the name of a new pattern or phrase. "(" is kept
// for the transformations of a track.
func (s *Score) newPatternName(name string) error {
	if name == "" || strings.Contains(name, "(") {
		return fmt.Errorf("invalid name %q: no ( allowed", name)
	}
	if _, ok := s.Patterns[name]; ok {
		return fmt.Errorf("name %q already used by a pattern or a phrase", name)
	}
	return nil
}

func (p Pattern) hasBend() bool {
	return slices.ContainsFunc(p, func(step Step) bool { return step.Bend != 0 })
}

func (p Pattern) hasChord() bool {
	return slices.ContainsFunc(p, func(step Step) bool { return len(step.Notes) > 1 })
}

func (p Pattern) hasHit() bool {
	for _, step := range p {
		if slices.Contains(step.Notes, synth.Hit) {
			return true
		}
	}
	return false
}

// ticks is the length of a pattern or a phrase.
func (p Pattern) ticks() int {
	n := 0
	for _, step := range p {
		n += step.Ticks
	}
	return n
}

// track VOICE pattern[*N]...
// Voice, patterns and phrases must be defined before the track that uses
// them.
func (s *Score) parseTrack(args []string) (Track, error) {
	if len(args) < 2 {
		return Track{}, fmt.Errorf("usage: track VOICE pattern...")
	}
	t := Track{Voice: args[0]}
	v, ok := s.Voices[t.Voice]
	if !ok {
		return t, fmt.Errorf("voice %q not defined", t.Voice)
	}
	for _, ref := range args[1:] {
		name, times, err := parseRepeat(ref)
		if err != nil {
			return t, err
		}
		p, err := s.pattern(name)
		if err != nil {
			return t, err
		}
		if !synth.IsDrum(v.Wave) && p.hasHit() {
			return t, fmt.Errorf("%q uses x, but voice %q is not a drum", name, t.Voice)
		}
		if v.Partials == nil && !synth.IsPeriodic(v.Wave) && p.hasBend() {
			return t, fmt.Errorf("%q has a bend, but voice %q has no pitch to bend", name, t.Voice)
		}
		if v.Glide > 0 && p.hasChord() {
			return t, fmt.Errorf("%q has a chord, but voice %q has glide: it plays one note at a time", name, t.Voice)
		}
		for range times {
			t.Patterns = append(t.Patterns, name)
		}
	}
	return t, nil
}

// ticks is the length of a track.
func (s *Score) trackTicks(t Track) int {
	n := 0
	for _, name := range t.Patterns {
		n += s.Patterns[name].ticks()
	}
	return n
}

// auto VOICE.PARAM FROM -> TO over N [after M]
// The voice must be defined before; N and M count steps (eighth notes).
// "master.vol" is the volume of the whole mix.
func (s *Score) parseAuto(args []string) (Auto, error) {
	const usage = "usage: auto VOICE.PARAM FROM -> TO over N [after M]"
	var a Auto
	if (len(args) != 6 && len(args) != 8) || args[2] != "->" || args[4] != "over" {
		return a, fmt.Errorf(usage)
	}
	if len(args) == 8 {
		if args[6] != "after" {
			return a, fmt.Errorf(usage)
		}
		n, err := strconv.Atoi(args[7])
		if err != nil || n < 1 {
			return a, fmt.Errorf("invalid number of steps %q", args[7])
		}
		a.After = n
	}
	// Split on the last dot: a voice from a prefixed include has dots too.
	dot := strings.LastIndex(args[0], ".")
	if dot < 0 {
		return a, fmt.Errorf(usage)
	}
	a.Voice, a.Param = args[0][:dot], args[0][dot+1:]
	if a.Voice == master {
		if a.Param != "vol" {
			return a, fmt.Errorf("the master has only vol, not %q", a.Param)
		}
	} else if err := s.automatable(a.Voice, a.Param, "automated"); err != nil {
		return a, err
	}

	var err error
	if a.From, err = autoValue(a.Param, args[1]); err != nil {
		return a, err
	}
	if a.To, err = autoValue(a.Param, args[3]); err != nil {
		return a, err
	}
	a.Steps, err = strconv.Atoi(args[5])
	if err != nil || a.Steps < 1 {
		return a, fmt.Errorf("invalid number of steps %q", args[5])
	}
	return a, nil
}

// autoValue reads one end of a ramp. Frequencies and resonance must be
// positive; a volume can fade down to 0; a position goes from -1 to 1.
// vowel reads a vowel of the formant filter.
func vowel(s string) (float64, error) {
	n, ok := synth.Vowels[s]
	if !ok {
		return 0, fmt.Errorf("unknown vowel %q: use a, e, i, o or u", s)
	}
	return n, nil
}

func autoValue(param, s string) (float64, error) {
	switch param {
	case "vowel":
		return vowel(s)
	case "vol":
		x, err := number(param, s)
		if err == nil && x < 0 {
			err = fmt.Errorf("vol cannot be negative, got %s", s)
		}
		return x, err
	case "pan":
		x, err := number(param, s)
		if err == nil && (x < -1 || x > 1) {
			err = fmt.Errorf("pan must be between -1 (left) and 1 (right), got %s", s)
		}
		return x, err
	case "send":
		x, err := number(param, s)
		if err == nil && (x < 0 || x > 1) {
			err = fmt.Errorf("send must be between 0 and 1, got %s", s)
		}
		return x, err
	}
	return positive(param, s)
}

func positive(what, s string) (float64, error) {
	x, err := number(what, s)
	if err != nil {
		return 0, err
	}
	if x <= 0 {
		return 0, fmt.Errorf("%s must be positive, got %s", what, s)
	}
	return x, nil
}

// parseRepeat splits "a1*2" into ("a1", 2); without "*" the count is 1.
func parseRepeat(ref string) (string, int, error) {
	name, count, found := strings.Cut(ref, "*")
	if !found {
		return name, 1, nil
	}
	n, err := strconv.Atoi(count)
	if err != nil || n < 1 {
		return "", 0, fmt.Errorf("invalid repetition in %q", ref)
	}
	return name, n, nil
}

func number(what, s string) (float64, error) {
	x, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid number %q", what, s)
	}
	return x, nil
}
