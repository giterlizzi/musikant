package synth

import (
	"slices"
	"testing"
)

// drain gives the rest of a stream.
func drain(s *Stream) []int16 {
	var out []int16
	block := make([]int16, 2*BlockFrames)
	for {
		n := s.Next(block)
		if n == 0 {
			return out
		}
		out = append(out, block[:2*n]...)
	}
}

func TestLiveNoteIsLikeAWrittenOne(t *testing.T) {
	for name, v := range map[string]Voice{
		"poly":   {Wave: "saw", Attack: 0.01, Sustain: 0.7, Release: 0.2, Cutoff: 900, Q: 2},
		"reverb": {Wave: "triangle", Sustain: 1, Release: 0.1, Send: 0.5},
		"echo":   {Wave: "square", Sustain: 1, Release: 0.1, Effects: []Effect{{Kind: "echo", Time: 0.1, Feedback: 0.3, Mix: 0.3}}},
	} {
		// A song with no notes, and one played live at its start.
		s, err := NewStream(nil, nil, DefaultReverb, testRate, 0)
		if err != nil {
			t.Fatal(err)
		}
		s.AddLive("live", v)
		s.Play("live", 60, 0.8, 0.3)
		want, _ := Render([]Event{{Note: 60, Dur: 0.3, Velocity: 0.8, Voice: "live"}}, map[string]Voice{"live": v}, DefaultReverb, testRate)
		if got := drain(s); !slices.Equal(got, want) {
			t.Errorf("%s: the live note (%d samples) differs from the written one (%d)", name, len(got), len(want))
		}
	}
}

func TestPlayAtIsToTheFrame(t *testing.T) {
	// Clicks placed inside a block, as a metronome does, sound where
	// written notes at those times would.
	v := Voice{Wave: "sine", Decay: 0.03, Release: 0.01}
	s, _ := NewStream(nil, nil, DefaultReverb, testRate, 0)
	s.AddLive("click", v)
	var events []Event
	for _, start := range []float64{0.013, 0.25, 0.5007} {
		s.PlayAt("click", 96, 0.6, start, 0.02)
		events = append(events, Event{Note: 96, Start: start, Dur: 0.02, Velocity: 0.6, Voice: "click"})
	}
	want, _ := Render(events, map[string]Voice{"click": v}, DefaultReverb, testRate)
	if got := drain(s); !slices.Equal(got, want) {
		t.Errorf("clicks: %d samples, written: %d, or they differ", len(got), len(want))
	}
}

func TestLiveGlideCutsTheNotePlaying(t *testing.T) {
	v := Voice{Wave: "saw", Sustain: 1, Release: 0.3, Glide: 0.05}
	s, _ := NewStream(nil, nil, DefaultReverb, testRate, 0)
	s.AddLive("lead", v)
	s.Play("lead", 60, 1, 0.5)
	first := make([]int16, 2*testRate/10) // 0.1 s, then the second key
	s.Next(first)
	s.Play("lead", 67, 1, 0.5)
	got := append(first, drain(s)...)

	want, _ := Render([]Event{
		{Note: 60, Start: 0, Dur: 0.5, Velocity: 1, Voice: "lead"},
		{Note: 67, Start: 0.1, Dur: 0.5, Velocity: 1, Voice: "lead"},
	}, map[string]Voice{"lead": v}, DefaultReverb, testRate)
	if !slices.Equal(got, want) {
		t.Errorf("live glide: %d samples, written: %d, or they differ", len(got), len(want))
	}
}

func TestLiveOverASong(t *testing.T) {
	// The live voice adds to the song and makes it last longer.
	song := []Event{{Note: 48, Dur: 0.2, Velocity: 1, Voice: "bass"}}
	voices := map[string]Voice{"bass": {Wave: "sine", Sustain: 1, Release: 0.05}}
	s, _ := NewStream(song, voices, DefaultReverb, testRate, 0)
	before := s.Frames()
	s.AddLive("bass", voices["bass"]) // the same voice as a track: its own notes
	s.Play("bass", 72, 1, 1)
	if s.Frames() <= before {
		t.Errorf("frames = %d, want more than %d", s.Frames(), before)
	}
	s.Play("nobody", 60, 1, 1) // not a live voice: nothing happens
	if got := len(drain(s)); got != 2*s.Frames() {
		t.Errorf("%d samples, want %d", got, 2*s.Frames())
	}
}
