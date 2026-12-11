package synth

import (
	"math"
	"testing"
)

// mono renders events on a voice with glide into a bus of seconds long.
func mono(v Voice, seconds float64, events ...Event) []float64 {
	bus := make([]float64, int(seconds*testRate))
	renderMono(bus, events, v, testRate)
	return bus
}

// freqIn measures the frequency of bus between two times, in seconds.
func freqIn(bus []float64, from, to float64) float64 {
	part := bus[int(from*testRate):int(to*testRate)]
	return float64(crossings(part)) / 2 / (to - from)
}

func TestGlidePitch(t *testing.T) {
	v := Voice{Wave: "sine", Sustain: 1, Glide: 0.1}
	bus := mono(v, 1,
		Event{Note: 69, Start: 0, Dur: 0.5, Velocity: 1},   // a4, 440 Hz
		Event{Note: 81, Start: 0.5, Dur: 0.5, Velocity: 1}, // a5, 880 Hz
	)
	tests := []struct {
		from, to float64
		min, max float64
	}{
		{0, 0.1, 430, 450},    // the first note does not slide
		{0.3, 0.5, 435, 445},  // a4
		{0.5, 0.55, 460, 640}, // on the way up
		{0.7, 0.95, 875, 885}, // a5
	}
	for _, tt := range tests {
		if f := freqIn(bus, tt.from, tt.to); f < tt.min || f > tt.max {
			t.Errorf("%.2f-%.2f s: %.0f Hz, want between %v and %v", tt.from, tt.to, f, tt.min, tt.max)
		}
	}
}

func TestMonoPlaysOneNote(t *testing.T) {
	// Long releases: on a voice without glide these notes would pile up.
	v := Voice{Wave: "sine", Sustain: 1, Release: 2, Glide: 0.01}
	bus := mono(v, 3,
		Event{Note: 60, Start: 0, Dur: 0.1, Velocity: 1},
		Event{Note: 64, Start: 0.1, Dur: 0.1, Velocity: 1},
		Event{Note: 67, Start: 0.2, Dur: 0.1, Velocity: 1},
	)
	for i, x := range bus {
		if math.Abs(x) > 1 {
			t.Fatalf("sample %d = %v: notes overlap", i, x)
		}
	}
	// The last note keeps its release.
	if p := freqIn(bus, 0.5, 1.5); p < 385 || p > 400 {
		t.Errorf("release of the last note at %.0f Hz, want g4, 392 Hz", p)
	}
}

func TestMonoDoesNotClick(t *testing.T) {
	// The attack starts from the level the last note reached: the step
	// between two samples stays that of a smooth sine.
	v := Voice{Wave: "sine", Attack: 0.05, Sustain: 1, Release: 0.05, Glide: 0.05}
	bus := mono(v, 0.6,
		Event{Note: 69, Start: 0, Dur: 0.2, Velocity: 1},
		Event{Note: 72, Start: 0.2, Dur: 0.2, Velocity: 1},
	)
	limit := 2 * math.Pi * 600 / testRate // the steepest step of a 600 Hz sine
	for i := 1; i < len(bus); i++ {
		if d := math.Abs(bus[i] - bus[i-1]); d > limit {
			t.Fatalf("sample %d jumps by %.4f, more than %.4f", i, d, limit)
		}
	}
	// No dip between the two notes: the envelope does not restart from 0.
	if r := rms(bus[int(0.2*testRate):int(0.21*testRate)]); r < 0.6 {
		t.Errorf("rms at the second note = %.2f, want the sustain level", r)
	}
}

func TestMonoStrikesPartials(t *testing.T) {
	// Partials that decay fast start again with every note.
	v := Voice{Partials: []Partial{{Wave: "sine", Ratio: 1, Gain: 1, Decay: 0.02}}, Sustain: 1, Glide: 0.01}
	bus := mono(v, 0.4,
		Event{Note: 69, Start: 0, Dur: 0.2, Velocity: 1},
		Event{Note: 69, Start: 0.2, Dur: 0.2, Velocity: 1},
	)
	before := rms(bus[int(0.19*testRate):int(0.2*testRate)])
	after := rms(bus[int(0.2*testRate):int(0.21*testRate)])
	if after < 10*before {
		t.Errorf("rms before the second note %.4f, after %.4f: want a new strike", before, after)
	}
}

func TestRenderGlide(t *testing.T) {
	// Render plays a voice with glide on a monoPlayer.
	v := Voice{Wave: "saw", Sustain: 1, Glide: 0.05}
	events := []Event{
		{Note: 60, Start: 0, Dur: 0.5, Velocity: 1, Voice: "v"},
		{Note: 72, Start: 0.5, Dur: 0.5, Velocity: 1, Voice: "v"},
	}
	got, err := Render(events, map[string]Voice{"v": v}, DefaultReverb, testRate)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2*testRate {
		t.Errorf("len = %d, want one second of stereo", len(got))
	}
}
