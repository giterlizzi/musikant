package app

import (
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/giterlizzi/musikant/internal/score"
	"github.com/giterlizzi/musikant/internal/synth"
)

// voicesCommand lists the voices of a song, to choose one for --keys.
func voicesCommand(libDirs *[]string) *cobra.Command {
	return &cobra.Command{
		Use:   "voices song.mus",
		Short: "list the voices of a song: their sound, whether they play, where and what they are",
		Long: "voices lists every voice a song can play, its own and those of the files it\n" +
			"uses: the waveform or the partials, whether a track plays it, the file and line\n" +
			"of its definition, and the first sentence of its comment. The number is the\n" +
			"program that gives the voice to a channel of the MIDI keyboard of play --midi.",
		Example:           "  musikant voices song.mus",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: songFiles,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := load(args[0], *libDirs)
			if err != nil {
				return err
			}
			width := 0 // no limit, in a pipe
			if out := cmd.OutOrStdout(); out == os.Stdout && term.IsTerminal(int(os.Stdout.Fd())) {
				width, _, _ = term.GetSize(int(os.Stdout.Fd()))
			}
			listVoices(cmd.OutOrStdout(), s, width)
			return nil
		},
	}
}

// listVoices writes a line per voice, in columns. A comment longer than
// width is cut; width 0 keeps it whole.
func listVoices(w io.Writer, s *score.Score, width int) {
	playing := map[string]bool{}
	for _, e := range s.Events() {
		playing[e.Voice] = true
	}
	rows := [][]string{{"#", "VOICE", "SOUND", "PLAYS", "FROM", "ABOUT"}} // #: the program that chooses it on a MIDI keyboard
	for i, name := range slices.Sorted(maps.Keys(s.Voices)) {
		o := s.Origins[name]
		plays := "-"
		if playing[name] {
			plays = "yes"
		}
		rows = append(rows, []string{strconv.Itoa(i + 1), name, sound(s.Voices[name], s.Effects[name]), plays,
			fmt.Sprintf("%s:%d", o.File, o.Line), firstSentence(o.Comment)})
	}
	sizes := make([]int, len(rows[0])-1) // the last column is not padded
	for _, r := range rows {
		for i := range sizes {
			sizes[i] = max(sizes[i], utf8.RuneCountInString(r[i]))
		}
	}
	for _, r := range rows {
		var line strings.Builder
		for i, size := range sizes {
			line.WriteString(r[i] + strings.Repeat(" ", size-utf8.RuneCountInString(r[i])+2))
		}
		about := r[len(r)-1]
		if room := width - utf8.RuneCountInString(line.String()) - 1; width > 0 && utf8.RuneCountInString(about) > room {
			about = string([]rune(about)[:max(0, room-1)]) + "…"
		}
		fmt.Fprintln(w, strings.TrimRight(line.String()+about, " "))
	}
}

// sound says what a voice is made of: its waveform or its partials, or
// its MIDI channel; mono if it glides, its General MIDI program and its
// effects.
func sound(v synth.Voice, effects []score.Effect) string {
	parts := []string{v.Wave}
	if n := len(v.Partials); n > 0 {
		parts[0] = fmt.Sprintf("%d partials", n)
		if n == 1 {
			parts[0] = "1 partial"
		}
	}
	if v.Channel != 0 {
		parts[0] = fmt.Sprintf("MIDI channel %d", v.Channel)
	}
	if v.Program != 0 {
		parts = append(parts, fmt.Sprintf("gm %d", v.Program))
	}
	if v.Glide > 0 {
		parts = append(parts, "mono")
	}
	for _, e := range effects {
		parts = append(parts, e.Kind)
	}
	return strings.Join(parts, ", ")
}

// firstSentence is a comment up to the end of its first sentence.
func firstSentence(comment string) string {
	if i := strings.Index(comment, ". "); i >= 0 {
		return comment[:i+1]
	}
	return comment
}
