package synth

import (
	"math"
	"slices"
	"testing"
)

// everything is a short song that goes through every part of the engine.
func everything() ([]Event, map[string]Voice) {
	whistle := make([]float64, 8000)
	for i := range whistle {
		whistle[i] = math.Sin(2 * math.Pi * 700 * float64(i) / 8000)
	}
	ramp := []Ramp{{Start: 0.2, End: 1.2, From: 300, To: 3000}}
	voices := map[string]Voice{
		"poly": {Wave: "saw", Attack: 0.01, Sustain: 0.7, Release: 0.3, Cutoff: 800, Q: 2, CutoffAuto: ramp,
			Effects: []Effect{{Kind: "chorus", Rate: 0.8, Depth: 3, Mix: 0.5}, {Kind: "echo", Time: 0.13, Feedback: 0.5, Mix: 0.4}},
			Send:    0.5, Pan: -0.3},
		"mono": {Wave: "square", Sustain: 0.8, Release: 0.2, Glide: 0.05, HighCut: 200, Cutoff: 2000, Q: 1,
			FilterEnv: ADSR{Attack: 0.05, Decay: 0.1, Sustain: 0.3, Release: 0.1}, FilterOctaves: -1, Vowel: Vowels["u"],
			VowelAuto: []Ramp{{Start: 0, End: 1, From: Vowels["u"], To: Vowels["i"]}},
			Effects:   []Effect{{Kind: "phaser", Rate: 0.5, Depth: 0.8, Feedback: 0.5, Mix: 0.5}},
			PanAuto:   []Ramp{{Start: 0, End: 1.5, From: -1, To: 1}}},
		"organ": {Partials: []Partial{{Wave: "sine", Ratio: 1, Gain: 1}, {Wave: "triangle", Ratio: 2, Gain: 0.5, Decay: 0.3}},
			Sustain: 1, Release: 0.1, Effects: []Effect{{Kind: "vocoder", Bands: 12, Modulator: whistle, ModRate: 8000, Starts: []float64{0.1, 0.9}}}},
		"pluck": {Wave: "saw", Decay: 0.2, Sustain: 0.5, Release: 0.1, Cutoff: 300, Q: 3, CutoffAuto: ramp,
			FilterEnv: ADSR{Attack: 0.01, Decay: 0.15, Release: 0.1}, FilterOctaves: 3},
		"analog": {Partials: []Partial{{Wave: "square", Ratio: 1, Gain: 1}, {Wave: "sine", Ratio: 1, Gain: 1, FM: 3, FMRatio: 3.5, FMDecay: 0.2}},
			Sustain: 0.8, Release: 0.2, Cutoff: 900, Q: 2, Slope: 24, PW: 0.3, PWMRate: 2, PWMDepth: 0.2,
			VibratoRate: 5, VibratoDepth: 30, VibratoDelay: 0.1,
			CutoffLFO: LFO{Shape: "sine", Depth: 1, Period: 0.7, Min: 20, Max: 20000},
			PanLFO:    LFO{Shape: "triangle", Depth: 0.8, Period: 0.5, Min: -1, Max: 1},
			SendLFO:   LFO{Shape: "saw", Depth: 0.3, Period: 0.3, Max: 1}, VolLFO: LFO{Shape: "square", Depth: 0.2, Period: 0.25, Max: 2},
			FilterEnv: ADSR{Decay: 0.2}, FilterOctaves: 2},
		"drum": {Wave: "snare", Decay: 0.1, Release: 0.05, SendAuto: []Ramp{{Start: 0, End: 1, From: 0, To: 1}}},
	}
	var events []Event
	for i, n := range []int{57, 60, 64, 67, 72} { // overlapping notes
		events = append(events, Event{Note: n, Start: 0.05 * float64(i), Dur: 0.6, Velocity: 0.8, Voice: "poly"})
	}
	events = append(events, Event{Note: 69, Start: 0.7, Dur: 0.4, Velocity: 1, Voice: "poly", Bend: 2, BendFrom: 0.1, BendTo: 0.3})
	for i, n := range []int{48, 55, 53, 60} {
		events = append(events, Event{Note: n, Start: 0.25 * float64(i), Dur: 0.3, Velocity: 1, Voice: "mono"})
	}
	events = append(events, Event{Note: 60, Start: 0, Dur: 1.4, Velocity: 1, Voice: "organ"})
	for i, n := range []int{60, 64, 67} {
		events = append(events, Event{Note: n, Start: 0.1 + 0.3*float64(i), Dur: 0.4, Velocity: 0.7, Voice: "analog"})
	}
	for i, n := range []int{36, 43, 36, 48} {
		events = append(events, Event{Note: n, Start: 0.15 + 0.2*float64(i), Dur: 0.25, Velocity: 1, Voice: "pluck"})
	}
	for i := range 6 {
		events = append(events, Event{Note: Hit, Start: 0.2 * float64(i), Dur: 0.1, Velocity: 0.7, Voice: "drum"})
	}
	return events, voices
}

func TestStreamBlocksGiveTheSameBytes(t *testing.T) {
	events, voices := everything()
	want, err := Render(events, voices, DefaultReverb, testRate)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{7, 100, 3001, len(want)} {
		s, err := NewStream(events, voices, DefaultReverb, testRate, 0)
		if err != nil {
			t.Fatal(err)
		}
		var got []int16
		block := make([]int16, 2*size)
		for {
			n := s.Next(block)
			if n == 0 {
				break
			}
			got = append(got, block[:2*n]...)
		}
		if !slices.Equal(got, want) {
			t.Errorf("blocks of %d frames: the samples differ from Render", size)
		}
	}
}

func TestStreamFrom(t *testing.T) {
	// Starting at 0.5 s leaves out the notes that begin before it; the
	// rest plays at its time, as in the whole song.
	events, voices := everything()
	from := testRate / 2
	s, err := NewStream(events, voices, DefaultReverb, testRate, from)
	if err != nil {
		t.Fatal(err)
	}
	if s.Pos() != from {
		t.Errorf("pos = %d, want %d", s.Pos(), from)
	}
	whole, _ := NewStream(events, voices, DefaultReverb, testRate, 0)
	if s.Frames() != whole.Frames() {
		t.Errorf("frames = %d, want the length of the song, %d", s.Frames(), whole.Frames())
	}

	var later []Event
	for _, e := range events {
		if e.Start >= 0.5 {
			later = append(later, e)
		}
	}
	// The same notes rendered as a song of their own, from its beginning.
	only, _ := NewStream(later, voices, DefaultReverb, testRate, 0)
	skip := make([]int16, 2*from)
	only.Next(skip)
	a, b := make([]int16, 2*testRate), make([]int16, 2*testRate)
	na, nb := s.Next(a), only.Next(b)
	if na != nb || !slices.Equal(a[:2*na], b[:2*nb]) {
		t.Error("the stream from 0.5 s differs from the later notes alone")
	}
}

func TestStreamMaster(t *testing.T) {
	// The master volume scales the whole mix, reverb included: half way
	// at half, silent at the end of the ramp, and the same bytes in blocks
	// of any size.
	events, voices := everything()
	all := func(size int, master []Ramp) []int16 {
		s, err := NewStream(events, voices, DefaultReverb, testRate, 0)
		if err != nil {
			t.Fatal(err)
		}
		s.SetMaster(master)
		var out []int16
		block := make([]int16, 2*size)
		for n := s.Next(block); n > 0; n = s.Next(block) {
			out = append(out, block[:2*n]...)
		}
		return out
	}
	plain := all(BlockFrames, nil)
	fade := []Ramp{{Start: 0.5, End: 1, From: 1, To: 0}, {Start: 1, End: math.Inf(1), From: 0, To: 0}}
	faded := all(BlockFrames, fade)
	if !slices.Equal(all(333, fade), faded) {
		t.Error("blocks of 333 frames: the samples differ")
	}
	for i := range faded {
		frame := i / 2
		t0 := float64(frame) / testRate
		switch {
		case t0 < 0.5 && faded[i] != plain[i]:
			t.Fatalf("frame %d, before the ramp: %d, want %d", frame, faded[i], plain[i])
		case t0 >= 1 && faded[i] != 0:
			t.Fatalf("frame %d, after the ramp: %d, want silence", frame, faded[i])
		}
	}
	mid := 2 * (testRate * 3 / 4) // from 0.75 s, gain 0.5 and going down
	for i := mid; i < mid+200; i++ {
		g := 1 - (float64(i/2)/testRate-0.5)/0.5
		if want := float64(plain[i]) * g; math.Abs(float64(faded[i])-want) > 1 {
			t.Fatalf("sample %d: %d, want about %.1f", i, faded[i], want)
		}
	}
}

func TestStreamStopAt(t *testing.T) {
	// Stopped at 0.5 s, halfway through, the stream is the song of the
	// notes that begin before it: they ring to their end, with their tails.
	events, voices := everything()
	stop := testRate / 2
	var earlier []Event
	for _, e := range events {
		if int(math.Round(e.Start*testRate)) < stop {
			earlier = append(earlier, e)
		}
	}
	want, err := Render(earlier, voices, DefaultReverb, testRate)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewStream(events, voices, DefaultReverb, testRate, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []int16
	block := make([]int16, 2*1000)
	for {
		if s.Pos() == stop-stop%1000 {
			s.StopAt(stop) // a little before the frame, as the watcher does at the end of a round
		}
		n := s.Next(block)
		if n == 0 {
			break
		}
		got = append(got, block[:2*n]...)
	}
	if len(got) != len(want) {
		t.Fatalf("%d frames, want %d", len(got)/2, len(want)/2)
	}
	if !slices.Equal(got, want) {
		t.Error("the stopped stream differs from the notes before the stop alone")
	}
}

func TestStreamMute(t *testing.T) {
	// A voice muted for a while: silent after a fade of 5 ms, then back,
	// and the other voices as they were.
	// Without its send: the room keeps ringing with what a voice sent it
	// before the mute, as in a mixer, and that is not what this measures.
	events, voices := everything()
	poly := voices["poly"]
	poly.Send = 0
	voices["poly"] = poly
	others := slices.DeleteFunc(slices.Clone(events), func(e Event) bool { return e.Voice == "poly" })
	both, _ := NewStream(events, voices, DefaultReverb, testRate, 0)
	rest, _ := NewStream(others, voices, DefaultReverb, testRate, 0)
	const block = 400
	a, b := make([]int16, 2*block), make([]int16, 2*block)
	fade := int(math.Ceil(muteFade * testRate))
	for k := 0; ; k++ {
		switch k {
		case 2:
			both.Mute("poly", true)
		case 4:
			both.Mute("poly", false)
		}
		na, nb := both.Next(a), rest.Next(b)
		if na == 0 || nb == 0 {
			break
		}
		if k == 2 || k == 3 {
			// Muted: from the end of the fade, only the other voices.
			from := 0
			if k == 2 {
				from = fade
			}
			if !slices.Equal(a[2*from:2*na], b[2*from:2*nb]) {
				t.Fatalf("block %d: the muted voice is heard", k)
			}
		}
		if k == 4 && slices.Equal(a[:2*na], b[:2*nb]) {
			t.Fatal("block 4: the voice is not back")
		}
	}
}

// A MIDI voice is played outside: the stream has its notes and leaves it
// silent, and its live notes too.
func TestStreamMIDIVoiceIsSilent(t *testing.T) {
	voices := map[string]Voice{"piano": {Channel: 1}}
	events := []Event{{Note: 60, Start: 0, Dur: 0.1, Velocity: 1, Voice: "piano"}}
	s, err := NewStream(events, voices, Reverb{}, 1000, 0)
	if err != nil {
		t.Fatal(err)
	}
	s.AddLive("keys piano", voices["piano"])
	s.Play("keys piano", 60, 1, 0.05)
	out := make([]int16, 2*s.Frames())
	s.Next(out)
	if s.Frames() == 0 {
		t.Error("no length: the notes of a MIDI voice are part of the song")
	}
	for i, x := range out {
		if x != 0 {
			t.Fatalf("sample %d is %d", i, x)
		}
	}
}
