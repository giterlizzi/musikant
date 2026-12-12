package score

import (
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"testing"
)

// memory reads files from a map, keyed by clean relative paths.
func memory(files map[string]string) ReadFunc {
	return func(path string) ([]byte, error) {
		content, ok := files[filepath.Clean(path)]
		if !ok {
			return nil, fmt.Errorf("%s: %w", path, fs.ErrNotExist)
		}
		return []byte(content), nil
	}
}

func voice(name string) string {
	return "voice " + name + " saw adsr 0 0 1 0 lp 500\n"
}

const rests = " - - - - - - - -\n"

func TestLoad(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string
		libDirs  []string
		voices   []string
		patterns []string
	}{
		{
			name: "next to the including file",
			files: map[string]string{
				"brano.mus": "use suoni.mus\n",
				"suoni.mus": voice("arp") + "pattern p" + rests + "phrase f c4\n",
			},
			voices:   []string{"arp"},
			patterns: []string{"f", "p"},
		},
		{
			name: "extension added, subdirectories relative to the includer",
			files: map[string]string{
				"brani/brano.mus":     "use ../lib/tutto\n",
				"lib/tutto.mus":       "use sotto/basso\n",
				"lib/sotto/basso.mus": voice("basso"),
			},
			voices: []string{"basso"},
		},
		{
			name: "library directories, searched in order after the includer's",
			files: map[string]string{
				"brano.mus": "use a\nuse b\n",
				"uno/a.mus": voice("a1"),
				"due/a.mus": voice("a2"),
				"due/b.mus": voice("b2"),
			},
			libDirs: []string{"uno", "due"},
			voices:  []string{"a1", "b2"},
		},
		{
			name: "the includer's directory wins over library directories",
			files: map[string]string{
				"brano.mus": "use a\n",
				"a.mus":     voice("vicino"),
				"lib/a.mus": voice("libreria"),
			},
			libDirs: []string{"lib"},
			voices:  []string{"vicino"},
		},
		{
			name: "a file included twice is read once",
			files: map[string]string{
				"brano.mus": "use a\nuse b\nuse base\n",
				"a.mus":     "use base\n" + voice("a"),
				"b.mus":     "use ./base.mus\n" + voice("b"),
				"base.mus":  voice("base"),
			},
			voices: []string{"a", "b", "base"},
		},
		{
			name: "prefixes rename definitions and compose",
			files: map[string]string{
				"brano.mus": "use kit as k\nuse kit as j\n" +
					"track k.kick k.p k.x.p\n" +
					"auto k.kick.lp 500 -> 900 over 8\n",
				"kit.mus":  voice("kick") + "pattern p" + rests + "use base as x\n",
				"base.mus": "pattern p" + rests,
			},
			voices:   []string{"j.kick", "k.kick"},
			patterns: []string{"j.p", "j.x.p", "k.p", "k.x.p"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			main := "brano.mus"
			if _, ok := tt.files[main]; !ok {
				main = "brani/brano.mus"
			}
			s, err := Load(main, memory(tt.files), tt.libDirs)
			if err != nil {
				t.Fatal(err)
			}
			if got := slices.Sorted(maps.Keys(s.Voices)); !slices.Equal(got, tt.voices) {
				t.Errorf("voices = %v, want %v", got, tt.voices)
			}
			if got := slices.Sorted(maps.Keys(s.Patterns)); !slices.Equal(got, tt.patterns) {
				t.Errorf("patterns = %v, want %v", got, tt.patterns)
			}
		})
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		libDirs []string
		want    string
	}{
		{
			name:  "usage",
			files: map[string]string{"brano.mus": "use\n"},
			want:  "brano.mus:1: usage: use PATH [as PREFIX]",
		},
		{
			name:  "usage with a wrong keyword",
			files: map[string]string{"brano.mus": "use a con b\n"},
			want:  "brano.mus:1: usage: use PATH [as PREFIX]",
		},
		{
			name:  "prefix with a dot",
			files: map[string]string{"brano.mus": "use a as b.c\n"},
			want:  `brano.mus:1: invalid prefix "b.c": no dots allowed`,
		},
		{
			name:    "not found lists where it looked",
			files:   map[string]string{"brano.mus": "\nuse campane\n"},
			libDirs: []string{"lib"},
			want:    `brano.mus:2: file "campane.mus" not found, looked in: campane.mus, lib/campane.mus`,
		},
		{
			name: "cycle",
			files: map[string]string{
				"brano.mus": "use a\n",
				"a.mus":     "use b\n",
				"b.mus":     "use a\n",
			},
			want: "b.mus:1: circular include: a.mus -> b.mus -> a.mus (included from a.mus:1) (included from brano.mus:1)",
		},
		{
			name:  "including itself",
			files: map[string]string{"brano.mus": "use brano\n"},
			want:  "brano.mus:1: circular include: brano.mus -> brano.mus",
		},
		{
			name: "error inside an included file shows the chain",
			files: map[string]string{
				"brano.mus":        "tempo 100\nuse kit/tutto\n",
				"kit/tutto.mus":    "use batteria\n",
				"kit/batteria.mus": "\n\nvoice t tamburo adsr 0 0 1 0\n",
			},
			want: `kit/batteria.mus:3: unknown waveform "tamburo" (included from kit/tutto.mus:1) (included from brano.mus:2)`,
		},
		{
			name:  "tempo in a library",
			files: map[string]string{"brano.mus": "use a\n", "a.mus": "tempo 90\n"},
			want:  "a.mus:1: tempo not allowed in an included file: it belongs in the song (included from brano.mus:1)",
		},
		{
			name:  "track in a library",
			files: map[string]string{"brano.mus": "use a\n", "a.mus": voice("v") + "pattern p" + rests + "track v p\n"},
			want:  "a.mus:3: track not allowed in an included file: it belongs in the song (included from brano.mus:1)",
		},
		{
			name:  "auto in a library",
			files: map[string]string{"brano.mus": "use a\n", "a.mus": voice("v") + "auto v.lp 1 -> 2 over 8\n"},
			want:  "a.mus:2: auto not allowed in an included file: it belongs in the song (included from brano.mus:1)",
		},
		{
			name:  "same name from two libraries",
			files: map[string]string{"brano.mus": "use a\nuse b\n", "a.mus": voice("v"), "b.mus": voice("v")},
			want:  `b.mus:1: voice "v" already defined (included from brano.mus:2)`,
		},
		{
			name:  "a prefixed name needs its prefix",
			files: map[string]string{"brano.mus": "use a as x\ntrack v p\n", "a.mus": voice("v")},
			want:  `brano.mus:2: voice "v" not defined`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load("brano.mus", memory(tt.files), tt.libDirs)
			if err == nil {
				t.Fatalf("want error %q, got none", tt.want)
			}
			if err.Error() != tt.want {
				t.Errorf("\n got  %q\n want %q", err, tt.want)
			}
		})
	}
}

func TestLoadFiles(t *testing.T) {
	files := map[string]string{
		"brano.mus": "use lib/a\nvoice v saw adsr 0 0 1 0\npattern p c3\ntrack v p\n",
		"lib/a.mus": "use b\n",
		"lib/b.mus": "",
	}
	s, err := Load("brano.mus", memory(files), nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"brano.mus", "lib/a.mus", "lib/b.mus"}; !slices.Equal(s.Files, want) {
		t.Errorf("files = %v, want %v", s.Files, want)
	}
}

func TestOrigins(t *testing.T) {
	files := map[string]string{
		"brano.mus": `# The song: this comment is far from any voice.

# --- Leads ---------------
# A bright lead,
# for the theme.
voice lead saw adsr 0 0 1 0
voice plain saw adsr 0 0 1 0
voice short like lead lp 900   # the same, darker

# Forgotten by the blank line.

instrument bell
  partial sine
  adsr 0 1 0 1
end
use lib as l
`,
		"lib.mus": "# A bass.\nvoice bass saw adsr 0 0 1 0\n",
	}
	s, err := Load("brano.mus", memory(files), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Origin{
		"lead":   {"brano.mus", 6, "A bright lead, for the theme."},
		"plain":  {"brano.mus", 7, ""},
		"short":  {"brano.mus", 8, "the same, darker"},
		"bell":   {"brano.mus", 12, ""},
		"l.bass": {"lib.mus", 2, "A bass."},
	}
	if !maps.Equal(s.Origins, want) {
		t.Errorf("got  %v\nwant %v", s.Origins, want)
	}
}
