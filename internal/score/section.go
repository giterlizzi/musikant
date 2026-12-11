package score

import (
	"fmt"
	"strconv"
	"strings"
)

// openSection is the section being read, between "section" and "end".
type openSection struct {
	Section
	name string
	file string
	line int
}

// section NAME
func (l *loader) openSection(file string, line int, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: section NAME")
	}
	name := args[0]
	if l.sec != nil {
		return fmt.Errorf("section %q inside section %q: missing end", name, l.sec.name)
	}
	if _, ok := l.s.Sections[name]; ok {
		return fmt.Errorf("section %q already defined", name)
	}
	l.sec = &openSection{name: name, file: file, line: line}
	return nil
}

// end closes the open section: its tracks must all last the same, and its
// automation must fit inside it.
func (l *loader) closeSection(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: end")
	}
	sec := l.sec
	if sec == nil {
		return fmt.Errorf("end without section, instrument or macro")
	}
	l.sec = nil
	if len(sec.Tracks) == 0 {
		return fmt.Errorf("section %q is empty", sec.name)
	}

	sec.Ticks = l.s.trackTicks(sec.Tracks[0])
	same := true
	var lengths []string
	for _, t := range sec.Tracks {
		n := l.s.trackTicks(t)
		same = same && n == sec.Ticks
		lengths = append(lengths, t.Voice+" "+inEighths(n))
	}
	if !same {
		return fmt.Errorf("section %q: tracks of different length: %s", sec.name, strings.Join(lengths, ", "))
	}

	steps := map[string]int{} // per voice.param
	for _, a := range sec.Autos {
		key := a.Voice + "." + a.Param
		steps[key] += a.After + a.Steps
		if n := steps[key] * ticksPerStep; n > sec.Ticks {
			return fmt.Errorf("section %q: automation of %s lasts %s, the section %s",
				sec.name, key, inEighths(n), inEighths(sec.Ticks))
		}
	}

	l.s.Sections[sec.name] = sec.Section
	return nil
}

// inEighths describes a length for messages: "64 eighths", "62.5 eighths".
func inEighths(ticks int) string {
	return strconv.FormatFloat(float64(ticks)/ticksPerStep, 'f', -1, 64) + " eighths"
}

// arrangement section[*N]...
func (l *loader) parseArrangement(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: arrangement section...")
	}
	if l.s.Arrangement != nil {
		return fmt.Errorf("arrangement already defined")
	}
	if len(l.s.Tracks) > 0 || len(l.s.Autos) > 0 {
		return fmt.Errorf("arrangement in a song with track or auto outside sections")
	}
	var order []string
	for _, ref := range args {
		name, times, err := parseRepeat(ref)
		if err != nil {
			return err
		}
		if _, ok := l.s.Sections[name]; !ok {
			return fmt.Errorf("section %q not defined", name)
		}
		for range times {
			order = append(order, name)
		}
	}
	l.s.Arrangement = order
	return nil
}

// finish runs the checks that need the whole song.
func (l *loader) finish(name string) error {
	if l.sec != nil {
		return fmt.Errorf("%s:%d: section %q without end", l.sec.file, l.sec.line, l.sec.name)
	}
	if len(l.s.Sections) > 0 && l.s.Arrangement == nil {
		return fmt.Errorf("%s: sections defined but no arrangement", name)
	}
	return nil
}
