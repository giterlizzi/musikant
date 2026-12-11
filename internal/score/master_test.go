package score

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
)

func TestAutoAfter(t *testing.T) {
	// At tempo 120 a step (an eighth) is 0.25 s. A wait before the first
	// ramp leaves the voice at its own value; a wait between two ramps
	// holds the end of the first.
	input := "tempo 120\nvoice v saw adsr 0 0 1 0  vol 0.8\n" +
		"auto v.vol 0.8 -> 0.4 over 2 after 4\n" +
		"auto v.vol 0.4 -> 0 over 2 after 2\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	want := []synth.Ramp{
		{Start: 1, End: 1.5, From: 0.8, To: 0.4},
		{Start: 1.5, End: 2, From: 0.4, To: 0.4}, // the wait
		{Start: 2, End: 2.5, From: 0.4, To: 0},
		{Start: 2.5, End: math.Inf(1), From: 0, To: 0},
	}
	if got := s.SynthVoices()["v"].VolAuto; !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestMaster(t *testing.T) {
	// The master is not a voice: its ramps come from Master, and in a
	// section they end with it.
	input := "tempo 120\nvoice v saw adsr 0 0 1 0\n" +
		"pattern p8 c4 c4 c4 c4 c4 c4 c4 c4\n" +
		"section a\n  track v p8\n  auto master.vol 1 -> 0 over 2 after 6\nend\n" +
		"section b\n  track v p8\nend\n" +
		"arrangement a b\n"
	s, err := Parse("test.mus", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.SynthVoices()[master]; ok {
		t.Error("master among the voices")
	}
	want := []synth.Ramp{
		{Start: 1.5, End: 2, From: 1, To: 0},
		{Start: 2, End: 2, From: 0, To: 0}, // the hold ends with the section
	}
	if got := s.Master(); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}

	// In the last section the value holds for the tails, after the song.
	s, err = Parse("test.mus", strings.NewReader(strings.Replace(input, "arrangement a b", "arrangement b a", 1)))
	if err != nil {
		t.Fatal(err)
	}
	want = []synth.Ramp{
		{Start: 3.5, End: 4, From: 1, To: 0},
		{Start: 4, End: math.Inf(1), From: 0, To: 0},
	}
	if got := s.Master(); !reflect.DeepEqual(got, want) {
		t.Errorf("last section:\ngot  %+v\nwant %+v", got, want)
	}

	// Without master ramps there are none.
	s, err = Parse("test.mus", strings.NewReader("tempo 120\nvoice v saw adsr 0 0 1 0\nauto v.vol 1 -> 0 over 2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Master(); got != nil {
		t.Errorf("got %+v, want none", got)
	}
}

func TestAutoAfterAndMasterErrors(t *testing.T) {
	v := "voice v saw adsr 0 0 1 0\n"
	tests := []struct {
		input string
		want  string
	}{
		{v + "auto v.vol 1 -> 0 over 2 after", "test.mus:2: usage: auto VOICE.PARAM FROM -> TO over N [after M]"},
		{v + "auto v.vol 1 -> 0 over 2 later 4", "test.mus:2: usage: auto"},
		{v + "auto v.vol 1 -> 0 over 2 after 0", `test.mus:2: invalid number of steps "0"`},
		{"auto master.pan 1 -> 0 over 2", `test.mus:1: the master has only vol, not "pan"`},
		{"voice master saw adsr 0 0 1 0", `test.mus:1: "master" is reserved for the volume of the mix`},
		{v + "voice master like v", `test.mus:2: "master" is reserved`},
		{"instrument master\n  partial sine\n  adsr 0 0 1 0\nend", `test.mus:1: "master" is reserved`},
		{v + "pattern p c4\nsection a\n  track v p\n  auto v.vol 1 -> 0 over 1 after 1\nend",
			`test.mus:6: section "a": automation of v.vol lasts 2 eighths, the section 1 eighths`},
	}
	for _, tt := range tests {
		_, err := Parse("test.mus", strings.NewReader(tt.input))
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.input, err, tt.want)
		}
	}
}
