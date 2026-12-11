package synth

import (
	"math"
	"slices"
	"testing"
)

func TestReverbTail(t *testing.T) {
	small, big := Reverb{Size: 0}, Reverb{Size: 1}
	if small.tail() >= big.tail() {
		t.Errorf("a bigger room should ring longer: %v >= %v", small.tail(), big.tail())
	}
	// Size 1: feedback 0.98, the longest comb is 1617 samples.
	want := math.Log(0.001) / math.Log(0.98) * 1617 / 44100
	if got := big.tail(); math.Abs(got-want) > 1e-9 {
		t.Errorf("tail = %v, want %v", got, want)
	}
}

func TestReverbResponse(t *testing.T) {
	room := DefaultReverb
	in := impulse(int((room.tail() + 0.5) * testRate))
	left, right := room.process(in, testRate)

	if slices.Equal(left, right) {
		t.Error("the two channels are the same: no stereo")
	}
	// Nothing comes out before the shortest comb, 1116 samples.
	for i, x := range left[:1100] {
		if x != 0 {
			t.Fatalf("sample %d = %v before the first reflection", i, x)
		}
	}
	// The tail dies away: the last tenth is 60 dB below the start.
	start := rms(left[:testRate/10])
	end := rms(left[len(left)-testRate/10:])
	if end > start/1000 {
		t.Errorf("rms at the end %.2g, at the start %.2g: want 60 dB less", end, start)
	}
	// Same input, same output.
	again, _ := room.process(in, testRate)
	if !slices.Equal(left, again) {
		t.Error("the reverb is not deterministic")
	}
}

func TestRenderSends(t *testing.T) {
	note := []Event{{Note: 69, Dur: 0.5, Velocity: 1, Voice: "v"}}
	dry := Voice{Wave: "sine", Sustain: 1}
	wet := dry
	wet.Send = 0.5

	a, _ := Render(note, map[string]Voice{"v": dry}, DefaultReverb, testRate)
	b, _ := Render(note, map[string]Voice{"v": wet}, DefaultReverb, testRate)
	if len(a) != 2*testRate/2 {
		t.Errorf("without send: %d samples, want the note only", len(a))
	}
	if frames, want := len(b)/2, int(math.Ceil((0.5+DefaultReverb.tail())*testRate)); frames != want {
		t.Errorf("with send: %d frames, want %d: the note and the room's tail", frames, want)
	}

	// Automation: a send that is 0 throughout adds a silent room.
	off := dry
	off.SendAuto = []Ramp{{Start: 0, End: math.Inf(1), From: 0, To: 0}}
	c, _ := Render(note, map[string]Voice{"v": off}, DefaultReverb, testRate)
	if !slices.Equal(c[:len(a)], a) || slices.ContainsFunc(c[len(a):], func(x int16) bool { return x != 0 }) {
		t.Error("send 0 changed the sound")
	}
}
