package score

import (
	"fmt"
	"strconv"
	"strings"
)

// parseInfo reads a line about the song: "title TEXT", "artist TEXT",
// "album", "year", "genre", "description", "copyright". The text is the
// rest of the line; the year is a number of four digits. If the lines are
// more than one, the last counts.
func (s *Score) parseInfo(key string, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: %s TEXT", key)
	}
	text := strings.Join(args, " ")
	field := map[string]*string{
		"title": &s.Title, "artist": &s.Artist, "album": &s.Album, "year": &s.Year,
		"genre": &s.Genre, "description": &s.Description, "copyright": &s.Copyright,
	}[key]
	if key == "year" {
		if n, err := strconv.Atoi(text); err != nil || len(text) != 4 || n < 1 {
			return fmt.Errorf("year must be a number of four digits, as in \"year 1982\": got %q", text)
		}
	}
	*field = text
	return nil
}

// Info is a field about the song, for the metadata of a file.
type Info struct {
	Key, Value string // Key is the keyword: "title", "artist"...
}

// Infos gives the fields the song has, in a fixed order.
func (s *Score) Infos() []Info {
	var out []Info
	for _, f := range []Info{
		{"title", s.Title}, {"artist", s.Artist}, {"album", s.Album}, {"year", s.Year},
		{"genre", s.Genre}, {"description", s.Description}, {"copyright", s.Copyright},
	} {
		if f.Value != "" {
			out = append(out, f)
		}
	}
	return out
}
