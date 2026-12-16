package score

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/giterlizzi/musikant/internal/synth"
)

// ReadFunc reads a file. The program passes os.ReadFile; tests pass a map.
// A missing file must give an error that matches fs.ErrNotExist.
type ReadFunc func(path string) ([]byte, error)

// loader reads a score and the files it includes with "use".
type loader struct {
	s       *Score
	read    ReadFunc
	libDirs []string
	stack   []string        // absolute paths of the files being read, outermost first
	names   []string        // the same files, as written, for messages
	done    map[string]bool // file+prefix already read, to read each once
	sec     *openSection    // between "section" and "end", nil elsewhere
	inst    *openInstrument // between "instrument" and "end", nil elsewhere
	mac     *openMacro      // between "macro" and its "end", nil elsewhere
	macros  map[string]macro
	calls   []string // macros being expanded, to stop recursion
	comment []string // the comment lines just read, for the next voice
}

func newLoader(read ReadFunc, libDirs []string) *loader {
	return &loader{
		s: &Score{
			Tempo:    120,
			Voices:   map[string]synth.Voice{},
			Origins:  map[string]Origin{},
			Patterns: map[string]Pattern{},
			Sections: map[string]Section{},
		},
		read:    read,
		libDirs: libDirs,
		done:    map[string]bool{},
		macros:  map[string]macro{},
	}
}

// Load reads a score from a file. Included files are looked up next to the
// file that includes them, then in libDirs, in order.
func Load(path string, read ReadFunc, libDirs []string) (*Score, error) {
	data, err := read(path)
	if err != nil {
		return nil, err
	}
	l := newLoader(read, libDirs)
	l.s.Files = []string{path}
	return l.load(path, data)
}

// load reads the song file and checks it as a whole.
func (l *loader) load(name string, data []byte) (*Score, error) {
	if err := l.parseFile(name, data, ""); err != nil {
		return nil, err
	}
	if err := l.finish(name); err != nil {
		return nil, err
	}
	return l.s, nil
}

// includedError is an error found inside an included file: the file that
// includes it adds where the inclusion happened.
type includedError struct {
	err error
}

func (e *includedError) Error() string { return e.err.Error() }

// parseFile reads the lines of one file. prefix is prepended to every name
// the file defines; a non-empty stack means the file is a library.
func (l *loader) parseFile(name string, data []byte, prefix string) error {
	key, err := filepath.Abs(name)
	if err != nil {
		return err
	}
	l.stack = append(l.stack, key)
	l.names = append(l.names, name)
	defer func() {
		l.stack = l.stack[:len(l.stack)-1]
		l.names = l.names[:len(l.names)-1]
	}()
	library := len(l.stack) > 1

	sc := bufio.NewScanner(bytes.NewReader(data))
	line := 0
	for sc.Scan() {
		line++
		if err := l.line(name, line, sc.Text(), prefix, library); err != nil {
			return err
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	// A block cannot span files: "use" is not allowed inside one.
	if l.mac != nil {
		return fmt.Errorf("%s:%d: macro %q without end", l.mac.file, l.mac.line, l.mac.name)
	}
	if l.inst != nil {
		return fmt.Errorf("%s:%d: instrument %q without end", l.inst.file, l.inst.line, l.inst.name)
	}
	return nil
}

// line runs one line of a file: part of a macro body, a macro call or a
// directive. The error it returns says where it happened.
func (l *loader) line(file string, line int, text, prefix string, library bool) error {
	var err error
	f := fields(text)
	switch {
	case l.mac != nil:
		err = l.macroLine(file, line, text)
	case len(f) == 0:
		l.readComment(text)
		return nil
	case isCall(f):
		return l.call(file, line, strings.Join(f, " "), prefix, library)
	default:
		comment := l.takeComment(text)
		err = l.directive(file, line, f, prefix, library)
		if err == nil && (f[0] == "voice" || f[0] == "instrument") {
			l.s.Origins[f[1]] = Origin{File: file, Line: line, Comment: comment} // f[1] has the prefix now
		}
	}

	if inc, ok := errors.AsType[*includedError](err); ok {
		return fmt.Errorf("%w (included from %s:%d)", inc.err, file, line)
	}
	if err != nil {
		return fmt.Errorf("%s:%d: %w", file, line, err)
	}
	return nil
}

// readComment keeps a line with only a comment for the voice that may
// follow; a blank line forgets the comment.
func (l *loader) readComment(text string) {
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		l.comment = nil
	case !strings.HasPrefix(strings.TrimLeft(text, "# "), "---"): // a heading
		l.comment = append(l.comment, strings.TrimSpace(strings.TrimLeft(text, "#")))
	}
}

// takeComment gives the comment of a line that is not only a comment:
// the one at its end, or else the lines just above it.
func (l *loader) takeComment(text string) string {
	above := strings.Join(slices.DeleteFunc(l.comment, func(s string) bool { return s == "" }), " ")
	l.comment = nil
	words := strings.Fields(text)
	for i, w := range words {
		if strings.HasPrefix(w, "#") {
			return strings.TrimSpace(strings.TrimLeft(strings.Join(words[i:], " "), "#"))
		}
	}
	return above
}

// songOnly are the directives that make a song play: an included file
// only defines things.
var songOnly = []string{"title", "artist", "album", "year", "genre", "description", "copyright", "cover", "tempo", "swing", "reverb", "track", "auto", "section", "arrangement"}

// instrumentOnly are the lines of an instrument block.
var instrumentOnly = append([]string{"partial"}, optionNames()...)

// directive runs one line of a file.
func (l *loader) directive(name string, line int, f []string, prefix string, library bool) error {
	if library && slices.Contains(songOnly, f[0]) {
		return fmt.Errorf("%s not allowed in an included file: it belongs in the song", f[0])
	}
	// "section" and "instrument" get through to explain the missing end.
	if l.sec != nil && !slices.Contains([]string{"track", "auto", "end", "section"}, f[0]) {
		return fmt.Errorf("%s not allowed inside a section: only track, auto and end", f[0])
	}
	if l.inst != nil {
		switch {
		case slices.Contains(instrumentOnly, f[0]):
			return l.instrumentLine(f)
		case f[0] == "end":
			if len(f) != 1 {
				return fmt.Errorf("usage: end")
			}
			return l.closeInstrument()
		case f[0] != "instrument":
			return fmt.Errorf("%s not allowed inside an instrument: only %s and end", f[0], strings.Join(instrumentOnly, ", "))
		}
	}
	if slices.Contains(instrumentOnly, f[0]) {
		return fmt.Errorf("%s outside an instrument", f[0])
	}
	switch f[0] {
	case "voice", "pattern", "phrase", "instrument", "fx", "set", "lfo":
		if len(f) > 1 {
			f[1] = prefix + f[1]
		}
	}
	if f[0] == "voice" && len(f) > 3 && f[2] == "like" {
		f[3] = prefix + f[3] // the voice copied is named as in this file
	}

	switch f[0] {
	case "instrument":
		return l.openInstrument(name, line, f[1:])
	case "macro":
		return l.openMacro(name, line, strings.Join(f, " "), prefix)
	case "cover":
		return l.parseCover(f[1:])
	case "title", "artist", "album", "year", "genre", "description", "copyright":
		return l.s.parseInfo(f[0], f[1:])
	case "section":
		return l.openSection(name, line, f[1:])
	case "end":
		return l.closeSection(f[1:])
	case "arrangement":
		return l.parseArrangement(f[1:])
	case "use":
		return l.include(name, f[1:], prefix)
	case "tempo":
		return l.s.parseTempo(f[1:])
	case "swing":
		return l.s.parseSwing(f[1:])
	case "voice":
		return l.s.parseVoice(f[1:])
	case "fx":
		if len(f) > 2 && f[2] == "vocoder" {
			return l.parseVocoder(f[1:])
		}
		return l.s.parseFx(f[1:])
	case "set":
		return l.s.parseSet(f[1:])
	case "lfo":
		return l.s.parseLFO(f[1:])
	case "reverb":
		return l.s.parseReverb(f[1:])
	case "pattern":
		return l.s.parsePattern(f[1:])
	case "phrase":
		return l.s.parsePhrase(f[1:])
	case "track":
		t, err := l.s.parseTrack(f[1:])
		if err != nil {
			return err
		}
		if l.sec != nil {
			l.sec.Tracks = append(l.sec.Tracks, t)
			return nil
		}
		if l.s.Arrangement != nil {
			return fmt.Errorf("track outside sections in a song with an arrangement")
		}
		l.s.Tracks = append(l.s.Tracks, t)
		return nil
	case "auto":
		a, err := l.s.parseAuto(f[1:])
		if err != nil {
			return err
		}
		if l.sec != nil {
			l.sec.Autos = append(l.sec.Autos, a)
			return nil
		}
		if l.s.Arrangement != nil {
			return fmt.Errorf("auto outside sections in a song with an arrangement")
		}
		l.s.Autos = append(l.s.Autos, a)
		return nil
	}
	return fmt.Errorf("unknown directive %q", f[0])
}

// use PATH [as PREFIX]
func (l *loader) include(from string, args []string, prefix string) error {
	if len(args) != 1 && (len(args) != 3 || args[1] != "as") {
		return fmt.Errorf("usage: use PATH [as PREFIX]")
	}
	if len(args) == 3 {
		if strings.Contains(args[2], ".") {
			return fmt.Errorf("invalid prefix %q: no dots allowed", args[2])
		}
		prefix += args[2] + "."
	}

	path, data, err := l.find(from, args[0])
	if err != nil {
		return err
	}
	key, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	for i, open := range l.stack {
		if open == key {
			chain := append(slices.Clone(l.names[i:]), path)
			return fmt.Errorf("circular include: %s", strings.Join(chain, " -> "))
		}
	}
	if l.done[key+"\x00"+prefix] {
		return nil
	}
	l.done[key+"\x00"+prefix] = true

	if err := l.parseFile(path, data, prefix); err != nil {
		return &includedError{err}
	}
	return nil
}

// find looks for an included file next to the including one, then in the
// library directories. Without an extension, ".mus" is added.
func (l *loader) find(from, target string) (string, []byte, error) {
	if filepath.Ext(target) == "" {
		target += ".mus"
	}
	candidates := []string{filepath.Join(filepath.Dir(from), target)}
	if filepath.IsAbs(target) {
		candidates = []string{target}
	} else {
		for _, dir := range l.libDirs {
			candidates = append(candidates, filepath.Join(dir, target))
		}
	}

	for _, path := range candidates {
		data, err := l.read(path)
		if err == nil {
			l.s.Files = append(l.s.Files, path)
			return path, data, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", nil, err
		}
	}
	return "", nil, fmt.Errorf("file %q not found, looked in: %s", target, strings.Join(candidates, ", "))
}
