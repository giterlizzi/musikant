package synth

import (
	"math"
	"slices"
	"testing"
)

// impulse is a bus of n samples with a single 1 at the start.
func impulse(n int) []float64 {
	bus := make([]float64, n)
	bus[0] = 1
	return bus
}

func TestEcho(t *testing.T) {
	bus := impulse(40)
	Effect{Kind: "echo", Time: 0.01, Feedback: 0.5, Mix: 0.3}.apply(bus, 1000)
	want := map[int]float64{0: 1, 10: 0.3, 20: 0.15, 30: 0.075}
	for i, x := range bus {
		if math.Abs(x-want[i]) > 1e-12 {
			t.Errorf("sample %d = %v, want %v", i, x, want[i])
		}
	}
}

func TestEchoTail(t *testing.T) {
	e := Effect{Kind: "echo", Time: 0.25, Feedback: 0.4, Mix: 0.3}
	// Repeats 0.3, 0.12, ...: the 8th, 0.3*0.4^7 = 0.0005, is below -60 dB.
	if got := e.tail(); got != 2 {
		t.Errorf("tail = %v, want 2", got)
	}
	if got := (Effect{Kind: "echo", Time: 1, Feedback: 0.999, Mix: 1}).tail(); got != maxTail {
		t.Errorf("long feedback: tail = %v, want the cap %v", got, maxTail)
	}

	// The song lasts until the echoes die away.
	v := Voice{Wave: "sine", Sustain: 1, Effects: []Effect{e}}
	got, err := Render([]Event{{Note: 69, Dur: 0.5, Velocity: 1, Voice: "v"}}, map[string]Voice{"v": v}, DefaultReverb, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if frames := len(got) / 2; frames != 2500 {
		t.Errorf("frames = %d, want 2500: the note and 2 s of echoes", frames)
	}
}

// sineBus is one second of a sine at freq.
func sineBus(freq float64) []float64 {
	bus := make([]float64, testRate)
	for i := range bus {
		bus[i] = math.Sin(2 * math.Pi * freq * float64(i) / testRate)
	}
	return bus
}

func rms(xs []float64) float64 {
	sum := 0.0
	for _, x := range xs {
		sum += x * x
	}
	return math.Sqrt(sum / float64(len(xs)))
}

func TestEffectsWithoutMixChangeNothing(t *testing.T) {
	for _, e := range []Effect{
		{Kind: "echo", Time: 0.1, Feedback: 0.5},
		{Kind: "chorus", Rate: 0.8, Depth: 3},
		{Kind: "phaser", Rate: 0.4, Depth: 0.8, Feedback: 0.5},
	} {
		bus := sineBus(440)
		e.apply(bus, testRate)
		if !slices.Equal(bus, sineBus(440)) {
			t.Errorf("%s with mix 0 changed the sound", e.Kind)
		}
	}
}

func TestEffectsStayBounded(t *testing.T) {
	for _, e := range []Effect{
		{Kind: "echo", Time: 0.01, Feedback: 0.95, Mix: 1},
		{Kind: "chorus", Rate: 5, Depth: 10, Mix: 1},
		{Kind: "phaser", Rate: 3, Depth: 1, Feedback: 0.9, Mix: 1},
	} {
		bus := sineBus(220)
		e.apply(bus, testRate)
		for i, x := range bus {
			// An echo with feedback adds up; nothing should run away.
			if math.IsNaN(x) || math.Abs(x) > 25 {
				t.Fatalf("%s: sample %d = %v", e.Kind, i, x)
			}
		}
	}
}

func TestChorusDelay(t *testing.T) {
	// Without depth the three copies are one, 12 ms late.
	bus := impulse(testRate / 10)
	Effect{Kind: "chorus", Mix: 1}.apply(bus, testRate)
	late := int(math.Floor(chorusDelay / 1000 * float64(testRate))) // 529.2: between two samples
	for i, x := range bus {
		if i != late && i != late+1 && math.Abs(x) > 1e-9 {
			t.Fatalf("sample %d = %v, want silence outside the delay", i, x)
		}
	}
	if sum := bus[late] + bus[late+1]; math.Abs(sum-1) > 1e-9 {
		t.Errorf("delayed impulse = %v, want 1", sum)
	}
}

func TestPhaserKeepsLoudness(t *testing.T) {
	// An allpass changes the phase only: alone, the phaser keeps a tone's
	// loudness wherever the sweep is.
	wet := sineBus(1000)
	Effect{Kind: "phaser", Rate: 0.5, Depth: 1, Mix: 1}.apply(wet, testRate)
	if got := rms(wet[testRate/10:]); math.Abs(got-math.Sqrt2/2) > 0.03 {
		t.Errorf("rms = %.3f, want about %.3f", got, math.Sqrt2/2)
	}

	// Mixed with the dry sound, it cancels some frequencies: the loudness
	// of a tone moves as the sweep passes.
	mixed := sineBus(1000)
	Effect{Kind: "phaser", Rate: 1, Depth: 1, Mix: 0.5}.apply(mixed, testRate)
	low, high := math.Inf(1), 0.0
	for start := testRate / 10; start+testRate/50 <= testRate; start += testRate / 50 {
		r := rms(mixed[start : start+testRate/50])
		low, high = min(low, r), max(high, r)
	}
	if low > 0.2 || high < 0.6 {
		t.Errorf("loudness goes from %.3f to %.3f, want a deep notch and a full tone", low, high)
	}
}
