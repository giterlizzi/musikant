package score

import (
	"reflect"
	"strings"
	"testing"
)

func TestInfo(t *testing.T) {
	input := "copyright  (c) 2026 l'autore\ntitle Prima\ntitle  Onde   corte\nartist Nessuno\n" +
		"year 2026\ngenre Elettronica\ndescription Una prova, per la demo.\nalbum Studi\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	want := []Info{ // a fixed order; the last title counts, spaces become one
		{"title", "Onde corte"}, {"artist", "Nessuno"}, {"album", "Studi"}, {"year", "2026"},
		{"genre", "Elettronica"}, {"description", "Una prova, per la demo."}, {"copyright", "(c) 2026 l'autore"},
	}
	if got := s.Infos(); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if s, _ := Parse("test.mus", strings.NewReader("tempo 100\n")); s.Infos() != nil {
		t.Errorf("a song without fields: %q", s.Infos())
	}
}

func TestInfoErrors(t *testing.T) {
	tests := []struct {
		files map[string]string
		want  string
	}{
		{map[string]string{"brano.mus": "artist"}, "brano.mus:1: usage: artist TEXT"},
		{map[string]string{"brano.mus": "year 82"}, `brano.mus:1: year must be a number of four digits, as in "year 1982": got "82"`},
		{map[string]string{"brano.mus": "year duemila"}, `brano.mus:1: year must be a number of four digits`},
		{map[string]string{"brano.mus": "use lib", "lib.mus": "genre Pop"}, "lib.mus:1:"}, // only in the song
	}
	for _, tt := range tests {
		_, err := Load("brano.mus", memory(tt.files), nil)
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%v:\n got  %v\n want %q", tt.files, err, tt.want)
		}
	}
}
