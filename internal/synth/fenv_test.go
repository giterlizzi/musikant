package synth

import (
	"math"
	"testing"
)

// brightness is the RMS of the first difference of a part of bus: it grows
// with the high harmonics the filter lets through.
func brightness(bus []float64, from, to float64, rate int) float64 {
	sum := 0.0
	a, b := int(from*float64(rate)), int(to*float64(rate))
	for i := a + 1; i < b; i++ {
		d := bus[i] - bus[i-1]
		sum += d * d
	}
	return math.Sqrt(sum / float64(b-a-1))
}

func TestFilterEnvelopeOpensAndCloses(t *testing.T) {
	tests := []struct {
		name    string
		octaves float64
		cutoff  float64
	}{
		{"opens", 4, 200},
		{"closes", -4, 3200},
	}
	for _, tt := range tests {
		v := Voice{Wave: "saw", Sustain: 1, Release: 0.05, Cutoff: tt.cutoff, Q: DefaultQ,
			FilterEnv: ADSR{Decay: 0.2}, FilterOctaves: tt.octaves}
		bus := make([]float64, testRate)
		renderNote(bus, Event{Note: 45, Dur: 0.8, Velocity: 1}, v, testRate)
		early, late := brightness(bus, 0.01, 0.05, testRate), brightness(bus, 0.5, 0.6, testRate)
		if tt.octaves > 0 && early < 3*late || tt.octaves < 0 && late < 3*early {
			t.Errorf("%s: brightness early %.4f, late %.4f", tt.name, early, late)
		}
	}
}

// The filter envelope of a note starts with the note: a note that begins
// while another holds is as bright as a note alone.
func TestFilterEnvelopePerNote(t *testing.T) {
	v := Voice{Wave: "saw", Sustain: 1, Release: 0.05, Cutoff: 200, Q: 2,
		FilterEnv: ADSR{Decay: 0.1}, FilterOctaves: 4}
	first := Event{Note: 45, Dur: 1, Velocity: 0.5}
	second := Event{Note: 52, Start: 0.5, Dur: 0.4, Velocity: 0.5}
	together, alone := make([]float64, testRate), make([]float64, testRate)
	newPolyPlayer([]Event{first, second}, v, testRate, len(together)).fill(together, 0)
	renderNote(alone, first, v, testRate)
	renderNote(alone, second, v, testRate)
	for i := range together {
		if math.Abs(together[i]-alone[i]) > 1e-12 {
			t.Fatalf("frame %d: %v together, %v alone", i, together[i], alone[i])
		}
	}
}

// A mono voice keeps one filter: a note that cuts another starts its
// filter envelope where the other left it, without a jump.
func TestFilterEnvelopeMono(t *testing.T) {
	v := Voice{Wave: "saw", Sustain: 1, Release: 0.05, Glide: 0.05, Cutoff: 300, Q: DefaultQ,
		FilterEnv: ADSR{Attack: 0.05, Decay: 0.1, Sustain: 0.5, Release: 0.1}, FilterOctaves: 3}
	bus := make([]float64, testRate)
	renderMono(bus, []Event{{Note: 45, Dur: 0.3, Velocity: 1}, {Note: 52, Start: 0.3, Dur: 0.3, Velocity: 1}}, v, testRate)
	for i := 1; i < len(bus); i++ {
		if math.IsNaN(bus[i]) || math.Abs(bus[i]) > 1.5 {
			t.Fatalf("frame %d: %v", i, bus[i])
		}
	}
	cut := int(0.3 * testRate)
	if d := math.Abs(bus[cut] - bus[cut-1]); d > 0.2 {
		t.Errorf("jump of %.3f where the second note begins", d)
	}
}
