package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListVoices(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "song.mus")
	text := "# A lead. It sings.\nvoice lead saw adsr 0 0 1 0.1  glide 0.05\nfx lead echo 8\n" +
		"voice pad square adsr 0 0 1 0.1   # a very long comment about the pad\n" +
		"pattern p c4\ntrack lead p\n"
	if err := os.WriteFile(song, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := load(song, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	listVoices(&out, s, 0)
	want := "#  VOICE  SOUND            PLAYS  FROM          ABOUT\n" +
		"1  lead   saw, mono, echo  yes    " + song + ":2  A lead.\n" +
		"2  pad    square           -      " + song + ":4  a very long comment about the pad\n"
	want = strings.ReplaceAll(want, "FROM          ", "FROM"+strings.Repeat(" ", len(song)+2+2-4))
	if out.String() != want {
		t.Errorf("got\n%s\nwant\n%s", out.String(), want)
	}
	// On a narrow terminal the comment is cut.
	out.Reset()
	listVoices(&out, s, 48+len(song)) // room for 9 characters of comment
	if last := strings.Split(strings.TrimSpace(out.String()), "\n")[2]; !strings.HasSuffix(last, "…") || len([]rune(last)) != 48+len(song)-1 {
		t.Errorf("cut to %d: %q", 48+len(song), last)
	}
}
