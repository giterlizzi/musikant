package score

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// parseCover reads "cover FILE": a drawing in text, ASCII art, that the
// screen of --tui shows next to the song. The file is looked for like a
// use, and needs its extension (".txt"). Tabs become four spaces.
func (l *loader) parseCover(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: cover FILE.txt")
	}
	file := args[0]
	if filepath.Ext(file) == "" {
		return fmt.Errorf("cover needs a text file with its extension, as in \"cover disco.txt\": got %q", file)
	}
	path, data, err := l.find(l.names[len(l.names)-1], file)
	if err != nil {
		return err
	}
	if !utf8.Valid(data) {
		return fmt.Errorf("%s: not a text file (UTF-8)", path)
	}
	text := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\t", "    ")
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		lines = append(lines, strings.TrimRight(line, " "))
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return fmt.Errorf("%s: the cover is empty", path)
	}
	l.s.Cover = lines
	return nil
}
