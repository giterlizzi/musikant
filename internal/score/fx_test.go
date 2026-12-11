package score

import (
	"reflect"
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

func TestFx(t *testing.T) {
	input := "tempo 120\n" + // a quarter is 0.5 s
		"voice arp saw adsr 0 0 1 0\n" +
		"fx arp echo 8.\n" +
		"fx arp chorus\n" +
		"fx arp phaser rate 0.2 depth 0.5 feedback 0 mix 1\n" +
		"fx arp echo 4 mix 0.5 feedback 0.6\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	want := []synth.Effect{
		{Kind: "echo", Time: 0.375, Feedback: 0.4, Mix: 0.3}, // a dotted eighth
		{Kind: "chorus", Rate: 0.8, Depth: 3, Mix: 0.5},
		{Kind: "phaser", Rate: 0.2, Depth: 0.5, Feedback: 0, Mix: 1},
		{Kind: "echo", Time: 0.5, Feedback: 0.6, Mix: 0.5},
	}
	if got := s.SynthVoices()["arp"].Effects; !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if s.Voices["arp"].Effects != nil {
		t.Error("SynthVoices modified the score")
	}

	// The echo follows the tempo, wherever the tempo line is.
	s, err = Parse("test.mus", strings.NewReader("voice v saw adsr 0 0 1 0\nfx v echo 4\ntempo 60\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.SynthVoices()["v"].Effects[0].Time; got != 1 {
		t.Errorf("echo at tempo 60: %v s, want 1", got)
	}
}

func TestFxInLibrary(t *testing.T) {
	files := map[string]string{
		"brano.mus": "use lib as l\nfx l.pad echo 4\n",
		"lib.mus":   "voice pad saw adsr 0 0 1 0\nfx pad chorus\n", // its own voice, without prefix
	}
	s, err := Load("brano.mus", memory(files), nil)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, e := range s.SynthVoices()["l.pad"].Effects {
		kinds = append(kinds, e.Kind)
	}
	if want := []string{"chorus", "echo"}; !reflect.DeepEqual(kinds, want) {
		t.Errorf("effects %v, want %v", kinds, want)
	}
}

func TestFxErrors(t *testing.T) {
	const voice = "voice v saw adsr 0 0 1 0\n"
	tests := []struct {
		input string
		want  string
	}{
		{"fx v", "test.mus:1: usage: fx VOICE"},
		{"fx v echo 4", `test.mus:1: voice "v" not defined`},
		{voice + "fx v reverb", `test.mus:2: unknown effect "reverb": use echo, chorus, phaser or vocoder`},
		{voice + "fx v echo", "test.mus:2: usage: fx VOICE echo TIME"},
		{voice + "fx v echo 3", `test.mus:2: invalid duration "3"`},
		{voice + "fx v echo mix 0.5", `test.mus:2: invalid duration "mix"`},
		{voice + "fx v echo 8 mix", `test.mus:2: missing value for "mix"`},
		{voice + "fx v echo 8 rate 2", `test.mus:2: unknown echo option "rate"`},
		{voice + "fx v echo 8 mix 1.5", "test.mus:2: mix must be between 0 and 1, got 1.5"},
		{voice + "fx v echo 8 feedback 1", "test.mus:2: feedback must be between 0 and 0.95, got 1"},
		{voice + "fx v chorus feedback 0.5", `test.mus:2: unknown chorus option "feedback"`},
		{voice + "fx v chorus depth 20", "test.mus:2: chorus depth must be between 0 and 10 ms, got 20"},
		{voice + "fx v chorus rate 0", "test.mus:2: rate must be positive, got 0"},
		{voice + "fx v phaser depth 2", "test.mus:2: phaser depth must be between 0 and 1, got 2"},
		{voice + "fx v phaser rate x", `test.mus:2: rate: invalid number "x"`},
		{voice + "pattern p c4\nsection s\n  fx v chorus\n", "test.mus:4: fx not allowed inside a section"},
		{"instrument i\n  fx i chorus\n", "test.mus:2: fx not allowed inside an instrument"},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}
}
