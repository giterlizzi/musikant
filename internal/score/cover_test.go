package score

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestCover(t *testing.T) {
	files := map[string]string{
		"brano.mus":      "cover arte/disco.txt\n",
		"arte/disco.txt": "  /\\\\\r\n\t( o )   \n  \\\\/\n\n\n",
	}
	s, err := Load("brano.mus", memory(files), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`  /\\`, "    ( o )", `  \\/`} // tabs to spaces, no trailing blanks
	if !reflect.DeepEqual(s.Cover, want) {
		t.Errorf("cover %q, want %q", s.Cover, want)
	}
	if !slices.Contains(s.Files, "arte/disco.txt") {
		t.Errorf("files %v: the cover is missing, -watch would not see it change", s.Files)
	}
}

func TestCoverErrors(t *testing.T) {
	tests := []struct {
		files map[string]string
		want  string
	}{
		{map[string]string{"brano.mus": "cover"}, "brano.mus:1: usage: cover FILE.txt"},
		{map[string]string{"brano.mus": "cover disco"}, `brano.mus:1: cover needs a text file with its extension`},
		{map[string]string{"brano.mus": "cover disco.txt"}, `brano.mus:1: file "disco.txt" not found`},
		{map[string]string{"brano.mus": "cover disco.txt", "disco.txt": "\n \n"}, "brano.mus:1: disco.txt: the cover is empty"},
		{map[string]string{"brano.mus": "cover disco.txt", "disco.txt": "\xff\xfe"}, "brano.mus:1: disco.txt: not a text file"},
		{map[string]string{"brano.mus": "use lib", "lib.mus": "cover disco.txt"}, "lib.mus:1:"}, // only in the song
	}
	for _, tt := range tests {
		_, err := Load("brano.mus", memory(tt.files), nil)
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%v:\n got  %v\n want %q", tt.files, err, tt.want)
		}
	}
}
