package app

// The command line. This is the only file that knows about cobra: the
// commands call run, playLive and the rest, which take plain values.

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// player is the command line that ends a playing command in the examples.
const player = "aplay -f S16_LE -r 44100 -c 2"

// newCommand is the command line of musikant, writing to stdout and
// stderr. Without a command it plays the song on stdout, or writes it
// to a WAV with -o: a song with a shebang line runs with either.
func newCommand(stdout, stderr io.Writer) *cobra.Command {
	var libDirs []string
	var out string
	root := &cobra.Command{
		Use:   "musikant [-o song.wav|song.mid] song.mus",
		Short: "a text-based synthesizer: it plays a musikscript song",
		Long: "musikant reads a song written in musikscript (.mus) and plays it as raw PCM\n" +
			"on stdout, for a player such as aplay or SoX, or writes it to a WAV file, or\n" +
			"its notes to a MIDI file.",
		Example: "  musikant song.mus | " + player + "\n" +
			"  musikant -o song.wav song.mus\n" +
			"  musikant -o song.mid song.mus\n" +
			"  musikant play --tui --keys lead song.mus | " + player + " -B 50000",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: songFiles,
		Version:           programVersion(),
		SilenceUsage:      true, // an error in the song is not an error in the command line
		SilenceErrors:     true, // main prints it, as "musikant: ..."
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			switch {
			case isMIDIFile(out):
				return writeMIDI(args[0], out, libDirs)
			case out != "":
				return writeWAV(args[0], out, libDirs)
			}
			return run(args[0], libDirs, nil)
		},
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetVersionTemplate("musikant {{.Version}}\n")
	root.Flags().StringVarP(&out, "output", "o", "", "write a WAV `file` instead of PCM on stdout; a MIDI file if it ends in .mid")
	root.PersistentFlags().StringArrayVarP(&libDirs, "include", "I", nil, "a `dir` where use looks for files (repeatable)")

	root.AddCommand(playCommand(&libDirs), voicesCommand(&libDirs), &cobra.Command{
		Use:   "version",
		Short: "print the version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintln(cmd.OutOrStdout(), "musikant", programVersion())
		},
	})
	return root
}

// playCommand plays a song on stdout, and with its flags reloads it,
// shows it and plays it from the keyboard.
func playCommand(libDirs *[]string) *cobra.Command {
	var watching bool
	var live liveOptions
	cmd := &cobra.Command{
		Use:   "play song.mus",
		Short: "play on stdout, reloading the song when it changes, with a screen and the keyboard",
		Long: "play plays the song on stdout. With --watch it plays in a loop and reloads the\n" +
			"song when one of its files changes; --tui and --keys do the same, with the\n" +
			"screen on the terminal and a voice played from the keyboard.",
		Example: "  musikant play --watch song.mus | " + player + "\n" +
			"  musikant play --tui --keys lead song.mus | " + player + " -B 50000\n" +
			"  musikant play --tui --once song.mus | " + player + " -B 50000\n" +
			"  musikant play --tui --keys lead --midi /dev/snd/midiC1D0 song.mus | " + player + " -B 50000\n" +
			"  musikant play --watch --midi-out /dev/snd/midiC1D0 song.mus | " + player + " -B 50000",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: songFiles,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkGate(live.gate); err != nil {
				return err
			}
			if live.midi != "" && len(live.voices) == 0 {
				live.voices = []string{allVoices}
			}
			live.loop = watching || len(live.voices) > 0 || live.tui
			return run(args[0], *libDirs, &live)
		},
	}
	cmd.Flags().BoolVarP(&watching, "watch", "w", false, "play in a loop, and reload the song when its files change")
	cmd.Flags().BoolVar(&live.tui, "tui", false, "show the song playing, the keys and the messages (with --watch)")
	cmd.Flags().BoolVar(&live.once, "once", false, "with --tui, --keys or --watch: play the song once, then quit")
	keyFlags(cmd, &live)
	return cmd
}

// keyFlags are the flags of the keyboard.
func keyFlags(cmd *cobra.Command, live *liveOptions) {
	cmd.Flags().StringSliceVarP(&live.voices, "keys", "k", nil,
		"play `VOICE` with the keyboard of the PC, over the song (with --watch); with --midi a list,\none voice per MIDI channel: lead,bass; all: every voice of the song")
	cmd.Flags().Float64Var(&live.gate, "gate", 0.3, "how long a note of --keys lasts, in `seconds`")
	cmd.Flags().StringVar(&live.midiOut, "midi-out", "", "play the MIDI voices of the song (voice NAME midi CHANNEL) on an instrument outside:\nthe `DEVICE` it listens on, such as /dev/snd/midiC1D0 on Linux")
	cmd.Flags().Float64Var(&live.midiDelay, "midi-delay", 0, "send the MIDI notes this many `ms` later (earlier if negative), to meet the sound of the player")
	cmd.Flags().StringVar(&live.midi, "midi", "", "play the voices of --keys (all if omitted) with a MIDI keyboard too: its `DEVICE`, such as /dev/snd/midiC1D0 on Linux")
	_ = cmd.RegisterFlagCompletionFunc("keys", songVoices)
}

func checkGate(gate float64) error {
	if gate <= 0 {
		return errors.New("--gate is a time in seconds, more than 0")
	}
	return nil
}

// songFiles completes the song: the .mus files.
func songFiles(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return []string{"mus"}, cobra.ShellCompDirectiveFilterFileExt
}

// songVoices completes --keys with the voices of the song, once it is
// on the line: the last of a list, lead,b.
func songVoices(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) == 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	dirs, _ := cmd.Flags().GetStringArray("include")
	s, err := load(args[0], dirs)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	cut := strings.LastIndex(toComplete, ",") + 1
	list, prefix := toComplete[:cut], toComplete[cut:]
	var names []string
	for _, name := range slices.Sorted(maps.Keys(s.Voices)) {
		if strings.HasPrefix(name, prefix) {
			names = append(names, list+name+"\t"+firstSentence(s.Origins[name].Comment)) // \t: the description
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// Main runs the command line with the arguments of the program, and exits
// with 1 on an error.
func Main() {
	if err := newCommand(os.Stdout, os.Stderr).Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "musikant:", err)
		os.Exit(1)
	}
}
