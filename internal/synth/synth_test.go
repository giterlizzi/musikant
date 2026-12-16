package synth

import (
	"math"
	"testing"
)

func TestEnvelope(t *testing.T) {
	v := Voice{Attack: 0.1, Decay: 0.1, Sustain: 0.5, Release: 0.2}
	tests := []struct {
		t, gate, want float64
	}{
		{0, 1, 0},
		{0.05, 1, 0.5},     // half way through attack
		{0.1, 1, 1},        // peak
		{0.15, 1, 0.75},    // half way through decay
		{0.5, 1, 0.5},      // sustain
		{1.1, 1, 0.25},     // half way through release
		{1.2, 1, 0},        // end of release
		{0.15, 0.05, 0.25}, // released half way through attack, half way through release
		{0.15, 0.1, 0.75},  // released at the peak, a quarter into release
	}
	for _, tt := range tests {
		got := envelope(&v, tt.t, tt.gate)
		if math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("envelope(t=%v, gate=%v) = %v, want %v", tt.t, tt.gate, got, tt.want)
		}
	}
}

func TestEnvelopeZeroTimes(t *testing.T) {
	v := Voice{Sustain: 0.3}
	if got := envelope(&v, 0, 1); got != 0.3 {
		t.Errorf("held with zero attack and decay = %v, want 0.3", got)
	}
	if got := envelope(&v, 1, 1); got != 0 {
		t.Errorf("after release with zero release time = %v, want 0", got)
	}
}

func TestRender(t *testing.T) {
	voices := map[string]Voice{"v": {Wave: "saw", Attack: 0.01, Decay: 0.1, Sustain: 0.5, Release: 0.1}}
	// A three-note chord: the loudest case a step can produce.
	var events []Event
	for _, n := range []int{57, 60, 64} {
		events = append(events, Event{Note: n, Start: 0.5, Dur: 0.25, Velocity: 1, Voice: "v"})
	}

	got, err := Render(events, voices, DefaultReverb, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2*850 {
		t.Errorf("len = %d, want 2*850: stereo", len(got))
	}
	for i, s := range got {
		if i%2 == 0 && s != got[i+1] {
			t.Fatalf("frame %d: left %d, right %d; a voice in the center is the same on both", i/2, s, got[i+1])
		}
		if i < 2*500 && s != 0 {
			t.Fatalf("sample %d = %d before the first note", i, s)
		}
		if s == math.MaxInt16 || s == -math.MaxInt16 {
			t.Fatalf("sample %d clips", i)
		}
	}
	if last := got[len(got)-1]; math.Abs(float64(last)) > 1000 {
		t.Errorf("last sample = %d, want close to silence", last)
	}
}

func TestRenderMixesVoices(t *testing.T) {
	voices := map[string]Voice{
		"alto":  {Wave: "saw", Attack: 0.01, Sustain: 1, Release: 0.05},
		"basso": {Wave: "saw", Attack: 0.02, Decay: 0.1, Sustain: 0.4, Release: 0.2},
	}
	a := Event{Note: 72, Start: 0, Dur: 0.3, Velocity: 1, Voice: "alto"}
	b := Event{Note: 36, Start: 0.1, Dur: 0.3, Velocity: 1, Voice: "basso"}

	both, err := Render([]Event{a, b}, voices, DefaultReverb, 1000)
	if err != nil {
		t.Fatal(err)
	}
	onlyA, _ := Render([]Event{a}, voices, DefaultReverb, 1000)
	onlyB, _ := Render([]Event{b}, voices, DefaultReverb, 1000)

	if len(both) != len(onlyB) {
		t.Fatalf("len = %d, want %d (the longer voice)", len(both), len(onlyB))
	}
	for i := range both {
		sum := int(onlyB[i])
		if i < len(onlyA) {
			sum += int(onlyA[i])
		}
		// Each render rounds on its own, so allow one unit of difference.
		if d := int(both[i]) - sum; d < -1 || d > 1 {
			t.Fatalf("sample %d = %d, want %d", i, both[i], sum)
		}
	}
}

func TestRenderUnknownVoice(t *testing.T) {
	_, err := Render([]Event{{Voice: "x", Dur: 1}}, nil, DefaultReverb, 1000)
	if err == nil {
		t.Fatal("want error for unknown voice")
	}
}

func TestPanGains(t *testing.T) {
	tests := []struct {
		pan         float64
		left, right float64
	}{
		{0, 1, 1},
		{-1, math.Sqrt2, 0},
		{1, 0, math.Sqrt2},
	}
	for _, tt := range tests {
		l, r := panGains(tt.pan)
		if math.Abs(l-tt.left) > 1e-12 || math.Abs(r-tt.right) > 1e-12 {
			t.Errorf("pan %v: %v, %v, want %v, %v", tt.pan, l, r, tt.left, tt.right)
		}
	}
	// Constant power: the loudness stays the same as the voice moves.
	for pan := -1.0; pan <= 1; pan += 0.125 {
		l, r := panGains(pan)
		if p := l*l + r*r; math.Abs(p-2) > 1e-12 {
			t.Errorf("pan %v: power %v, want 2", pan, p)
		}
	}
}

// channels renders one note with v and splits the channels.
func channels(t *testing.T, v Voice) (left, right []int16) {
	t.Helper()
	v.Wave, v.Sustain = "sine", 1
	got, err := Render([]Event{{Note: 69, Dur: 1, Velocity: 1, Voice: "v"}}, map[string]Voice{"v": v}, DefaultReverb, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(got); i += 2 {
		left = append(left, got[i])
		right = append(right, got[i+1])
	}
	return left, right
}

func peak(xs []int16) int {
	p := 0
	for _, x := range xs {
		p = max(p, abs(int(x)))
	}
	return p
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func TestVolAndPan(t *testing.T) {
	l, _ := channels(t, Voice{})
	full := peak(l)

	l, r := channels(t, Voice{Vol: 0.5})
	if p := peak(l); abs(p-full/2) > 1 || peak(r) != p {
		t.Errorf("vol 0.5: peaks %d and %d, want %d", p, peak(r), full/2)
	}

	l, r = channels(t, Voice{Pan: -1})
	if peak(r) != 0 || abs(peak(l)-int(float64(full)*math.Sqrt2)) > 3 { // full is rounded
		t.Errorf("pan -1: left %d, right %d, want %d and 0", peak(l), peak(r), int(float64(full)*math.Sqrt2))
	}

	// Automation: a fade to 0 over the first half second, then silence.
	l, _ = channels(t, Voice{VolAuto: []Ramp{
		{Start: 0, End: 0.5, From: 1, To: 0},
		{Start: 0.5, End: math.Inf(1), From: 0, To: 0},
	}})
	if p := peak(l[500:]); p != 0 {
		t.Errorf("after the fade: peak %d, want 0", p)
	}
	if p := peak(l[:250]); p < full/2 {
		t.Errorf("early in the fade: peak %d, want more than %d", p, full/2)
	}

	// Pan automation from left to right.
	l, r = channels(t, Voice{PanAuto: []Ramp{{Start: 0, End: 1, From: -1, To: 1}}})
	if peak(r[:100]) > full/4 || peak(l[900:1000]) > full/4 {
		t.Errorf("pan ramp: right at the start %d, left at the end %d, want both small", peak(r[:100]), peak(l[900:1000]))
	}
}
