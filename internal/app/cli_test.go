package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// execute runs the command line with args, and gives what it wrote.
func execute(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out strings.Builder
	cmd := newCommand(&out, &out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestCommandLineVersion(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"--version"}} {
		out, err := execute(t, args...)
		if err != nil || out != "musikant "+programVersion()+"\n" {
			t.Errorf("%v: %q, %v", args, out, err)
		}
	}
}

func TestCommandLineWAV(t *testing.T) {
	// -o writes a WAV, as with a shebang line: musikant -o song.wav song.mus.
	dir := t.TempDir()
	song := filepath.Join(dir, "song.mus")
	if err := os.WriteFile(song, []byte("voice v saw adsr 0 0 1 0.1\npattern p c4\ntrack v p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wav := filepath.Join(dir, "song.wav")
	if _, err := execute(t, "-o", wav, song); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(wav); err != nil || !strings.HasPrefix(string(b), "RIFF") {
		t.Errorf("no WAV: %v", err)
	}
}

func TestCommandLineErrors(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"a.mus", "b.mus"}, "accepts at most 1 arg(s), received 2"},
		{[]string{"play"}, "accepts 1 arg(s), received 0"},
		{[]string{"-watch", "a.mus"}, "unknown shorthand flag: 'w' in -watch"}, // the old flags
		{[]string{"--watch", "a.mus"}, "unknown flag: --watch"},                // a flag of play
		{[]string{"play", "-o", "x.wav", "a.mus"}, "unknown shorthand flag: 'o'"},
		{[]string{"play", "--gate", "0", "a.mus"}, "--gate is a time in seconds"},
		{[]string{"-o", "x.wav", "missing.mus"}, "missing.mus"},
	} {
		_, err := execute(t, c.args...)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, want %q", c.args, err, c.want)
		}
	}
}

func TestCommandLineHelp(t *testing.T) {
	// Without arguments: the commands, as with --help.
	out, err := execute(t)
	if err != nil || !strings.Contains(out, "Available Commands:") || !strings.Contains(out, "play") {
		t.Errorf("%v:\n%s", err, out)
	}
}

func TestCompleteVoices(t *testing.T) {
	// --keys completes with the voices of the song on the line.
	song := filepath.Join(t.TempDir(), "song.mus")
	if err := os.WriteFile(song, []byte("voice lead saw adsr 0 0 1 0.1\nvoice bass saw adsr 0 0 1 0.1\nvoice lute saw adsr 0 0 1 0.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := execute(t, "__complete", "play", song, "--keys", "l")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "lead\nlute\n:4\n") {
		t.Errorf("completion:\n%s", out)
	}
	// The last voice of a list.
	out, err = execute(t, "__complete", "play", song, "--keys", "bass,l")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "bass,lead\nbass,lute\n:4\n") {
		t.Errorf("completion of a list:\n%s", out)
	}
}
