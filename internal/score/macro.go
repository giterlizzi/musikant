package score

import (
	"fmt"
	"slices"
	"strings"
)

// macro is a block of lines with parameters, expanded where it is called.
type macro struct {
	params []string
	body   []bodyLine
}

// bodyLine is one line of a macro body, without its comment, and where it
// was written, for messages.
type bodyLine struct {
	file string
	line int
	text string
}

// openMacro is the macro being read, between "macro" and its "end".
type openMacro struct {
	name  string
	file  string
	line  int
	depth int // sections and instruments open in the body
	macro
}

// keywords cannot be macro names: a call would look like a directive.
var keywords = append([]string{
	"title", "artist", "album", "year", "genre", "description", "copyright", "cover", "tempo", "swing", "reverb", "voice", "fx", "set", "pattern", "phrase", "track", "auto", "lfo", "use",
	"section", "arrangement", "instrument", "end", "macro",
}, instrumentOnly...)

// macro NAME(param, ...)
func (l *loader) openMacro(file string, line int, text, prefix string) error {
	name, params, err := splitCall(strings.TrimPrefix(text, "macro "))
	if err != nil {
		return fmt.Errorf("usage: macro NAME(param, ...)")
	}
	switch {
	case name == "" || strings.ContainsAny(name, ". "):
		return fmt.Errorf("invalid macro name %q", name)
	case slices.Contains(keywords, name):
		return fmt.Errorf("invalid macro name %q: it is a keyword", name)
	}
	for i, p := range params {
		if !isIdent(p) {
			return fmt.Errorf("invalid parameter %q: use letters, digits and _", p)
		}
		if slices.Contains(params[:i], p) {
			return fmt.Errorf("parameter %q repeated", p)
		}
	}
	name = prefix + name
	if _, ok := l.macros[name]; ok {
		return fmt.Errorf("macro %q already defined", name)
	}
	l.mac = &openMacro{name: name, file: file, line: line, macro: macro{params: params}}
	return nil
}

// macroLine collects a line of the body. The macro ends at the first "end"
// that does not close a section or an instrument opened in the body.
func (l *loader) macroLine(file string, line int, text string) error {
	f := fields(text)
	if len(f) == 0 {
		return nil
	}
	m := l.mac
	switch f[0] {
	case "macro":
		return fmt.Errorf("macro inside macro %q: missing end", m.name)
	case "section", "instrument":
		m.depth++
	case "end":
		if m.depth == 0 {
			if len(f) != 1 {
				return fmt.Errorf("usage: end")
			}
			return l.closeMacro()
		}
		m.depth--
	}
	text = strings.Join(f, " ")
	// Expanding the parameters as themselves finds the unknown ones now,
	// rather than at every call.
	if _, err := expand(text, m.params, m.params); err != nil {
		return fmt.Errorf("%w in macro %q", err, m.name)
	}
	m.body = append(m.body, bodyLine{file: file, line: line, text: text})
	return nil
}

func (l *loader) closeMacro() error {
	m := l.mac
	l.mac = nil
	if len(m.body) == 0 {
		return fmt.Errorf("macro %q is empty", m.name)
	}
	l.macros[m.name] = m.macro
	return nil
}

// call expands a macro call. Its lines run as if written in place of the
// call; the names they use are those of the calling file. The error it
// returns already says where it happened.
func (l *loader) call(file string, line int, text, prefix string, library bool) error {
	name, args, err := splitCall(text)
	if err == nil {
		err = l.checkCall(prefix+name, args)
	}
	if err != nil {
		return fmt.Errorf("%s:%d: %w", file, line, err)
	}
	name = prefix + name
	m := l.macros[name]

	l.calls = append(l.calls, name)
	defer func() { l.calls = l.calls[:len(l.calls)-1] }()
	for _, b := range m.body {
		text, err := expand(b.text, m.params, args)
		if err == nil {
			err = l.line(b.file, b.line, text, prefix, library)
		}
		if err != nil {
			return fmt.Errorf("%w (in macro %s called at %s:%d)", err, name, file, line)
		}
	}
	return nil
}

func (l *loader) checkCall(name string, args []string) error {
	m, ok := l.macros[name]
	switch {
	case !ok:
		return fmt.Errorf("unknown macro %q", name)
	case slices.Contains(l.calls, name):
		return fmt.Errorf("macro %q calls itself", name)
	case len(args) != len(m.params):
		return fmt.Errorf("macro %q takes %d arguments, got %d", name, len(m.params), len(args))
	}
	return nil
}

// isCall tells a macro call from a directive: the first word has a "(".
func isCall(f []string) bool {
	return strings.Contains(f[0], "(")
}

// splitCall splits "name(a, b c, d(+2,rev))" into the name and the
// arguments, trimmed. Commas inside parentheses belong to the argument.
func splitCall(text string) (string, []string, error) {
	open := strings.Index(text, "(")
	if open < 0 || !strings.HasSuffix(text, ")") {
		return "", nil, fmt.Errorf("invalid macro call %q: use NAME(arg, ...)", text)
	}
	name, inner := text[:open], text[open+1:len(text)-1]
	if strings.TrimSpace(inner) == "" {
		return name, nil, nil
	}
	var args []string
	depth, start := 0, 0
	for i, c := range inner {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				args = append(args, inner[start:i])
				start = i + 1
			}
		}
	}
	args = append(args, inner[start:])
	for i, a := range args {
		args[i] = strings.TrimSpace(a)
		if args[i] == "" {
			return "", nil, fmt.Errorf("empty argument in %q", text)
		}
	}
	return name, args, nil
}

// expand replaces every $param in text with its argument.
func expand(text string, params, args []string) (string, error) {
	var b strings.Builder
	for {
		dollar := strings.Index(text, "$")
		if dollar < 0 {
			b.WriteString(text)
			return b.String(), nil
		}
		b.WriteString(text[:dollar])
		text = text[dollar+1:]
		end := 0
		for end < len(text) && isIdentChar(text[end]) {
			end++
		}
		i := slices.Index(params, text[:end])
		if i < 0 {
			return "", fmt.Errorf("unknown parameter $%s", text[:end])
		}
		b.WriteString(args[i])
		text = text[end:]
	}
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if !isIdentChar(s[i]) {
			return false
		}
	}
	return true
}

func isIdentChar(c byte) bool {
	return c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}
