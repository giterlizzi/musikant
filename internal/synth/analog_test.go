package synth

import (
	"math"
	"testing"
)

// gainAt is how much a low-pass of v lets through of a sine at freq, in dB.
func gainAt(v Voice, freq float64) float64 {
	in := make([]float64, testRate)
	for i := range in {
		in[i] = math.Sin(2 * math.Pi * freq * float64(i) / testRate)
	}
	out := append([]float64(nil), in...)
	(&lowpassFilter{v: v, rate: testRate}).process(out, 0)
	half := testRate / 2 // past the start of the filter
	return 20 * math.Log10(rms(out[half:])/rms(in[half:]))
}

func TestSlope24(t *testing.T) {
	for _, slope := range []int{12, 24} {
		v := Voice{Cutoff: 500, Q: DefaultQ, Slope: slope}
		pass, stop := gainAt(v, 125), gainAt(v, 2000) // two octaves below and above
		if math.Abs(pass) > 0.5 {
			t.Errorf("slope %d: %.1f dB two octaves below the cutoff, want flat", slope, pass)
		}
		want := -2 * float64(slope) // dB per octave, two octaves
		if math.Abs(stop-want) > 3 {
			t.Errorf("slope %d: %.1f dB two octaves above the cutoff, want about %.0f", slope, stop, want)
		}
	}
	// The resonance makes a peak at the cutoff with both slopes.
	for _, slope := range []int{12, 24} {
		if g := gainAt(Voice{Cutoff: 500, Q: 4, Slope: slope}, 500); g < 6 {
			t.Errorf("slope %d, q 4: %.1f dB at the cutoff, want a peak", slope, g)
		}
	}
}

func TestFM(t *testing.T) {
	plain := take(partials([]Partial{{Wave: "sine", Ratio: 1, Gain: 1}}, 200, testRate), testRate)
	fm := take(partials([]Partial{{Wave: "sine", Ratio: 1, Gain: 1, FM: 2, FMRatio: 1}}, 200, testRate), testRate)
	if a := amplitudeAt(plain, 400); a > 0.01 {
		t.Errorf("a sine has %.3f at the octave", a)
	}
	if a := amplitudeAt(fm, 400); a < 0.2 {
		t.Errorf("with FM index 2: %.3f at the octave, want sidebands", a)
	}
	// The index falls with fmdecay: the sidebands go, the sine stays.
	falling := take(partials([]Partial{{Wave: "sine", Ratio: 1, Gain: 1, FM: 3, FMRatio: 1, FMDecay: 0.05}}, 200, testRate), testRate)
	early, late := amplitudeAt(falling[:testRate/10], 400), amplitudeAt(falling[testRate/2:], 400)
	if early < 0.2 || late > 0.01 {
		t.Errorf("fmdecay: %.3f at the octave early, %.3f late", early, late)
	}
}

func TestPulseWidth(t *testing.T) {
	duty := func(xs []float64) float64 {
		high := 0
		for _, x := range xs {
			if x > 0 {
				high++
			}
		}
		return float64(high) / float64(len(xs))
	}
	mean := func(xs []float64) float64 {
		sum := 0.0
		for _, x := range xs {
			sum += x
		}
		return sum / float64(len(xs))
	}
	square := take(Voice{Wave: "square"}.noteSource(57, testRate, 0), testRate)
	half := take(Voice{Wave: "square", PW: 0.5}.noteSource(57, testRate, 0), testRate)
	for i := range square {
		if square[i] != half[i] {
			t.Fatalf("pw 0.5 differs from a square at %d", i)
		}
	}
	narrow := take(Voice{Wave: "square", PW: 0.2}.noteSource(57, testRate, 0), testRate)
	if d := duty(narrow); math.Abs(d-0.2) > 0.01 {
		t.Errorf("pw 0.2: high for %.3f of the time", d)
	}
	if m := mean(narrow); math.Abs(m) > 0.01 {
		t.Errorf("pw 0.2: mean %.3f, want none", m)
	}
	// With the LFO the width moves: narrow, then wide, in a cycle of 1 s.
	moving := take(Voice{Wave: "square", PWMRate: 1, PWMDepth: 0.3}.noteSource(57, testRate, 0), testRate)
	first, third := duty(moving[testRate/5:testRate/3]), duty(moving[2*testRate/3:4*testRate/5])
	if first < 0.65 || third > 0.35 {
		t.Errorf("pwm: high %.2f in the first quarter, %.2f in the third", first, third)
	}
}

// FM and pulse width work on a mono voice too, which keeps its
// oscillators across the notes.
func TestFMAndPulseMono(t *testing.T) {
	v := Voice{Partials: []Partial{{Wave: "square", Ratio: 1, Gain: 1}, {Wave: "sine", Ratio: 1, Gain: 1, FM: 2, FMRatio: 2, FMDecay: 0.1}},
		Sustain: 1, Release: 0.05, Glide: 0.05, PWMRate: 3, PWMDepth: 0.3}
	bus := make([]float64, testRate)
	renderMono(bus, []Event{{Note: 45, Dur: 0.3, Velocity: 1}, {Note: 52, Start: 0.3, Dur: 0.3, Velocity: 1}}, v, testRate)
	loud := 0.0
	for i, x := range bus {
		if math.IsNaN(x) || math.Abs(x) > 1.5 {
			t.Fatalf("frame %d: %v", i, x)
		}
		loud = max(loud, math.Abs(x))
	}
	if loud < 0.3 {
		t.Errorf("peak %.2f: too quiet", loud)
	}
}

// A high saw drawn naively folds its harmonics back as notes out of tune;
// the blep takes most of them away.
func TestBandLimited(t *testing.T) {
	f := noteFreq(96)        // c7, 2093 Hz
	alias := testRate - 21*f // the 21st harmonic, folded back: about 147 Hz
	naive := func(phase, _ float64) float64 { return saw(phase, 0) }
	for _, tt := range []struct {
		name  string
		shape func(phase, step float64) float64
		most  float64
	}{
		{"naive", naive, 1},
		{"blep", saw, 0.003},
	} {
		x := take(periodic(tt.shape, f, testRate), testRate)
		a := amplitudeAt(x, alias)
		t.Logf("%s: %.4f at %.0f Hz", tt.name, a, alias)
		if a > tt.most {
			t.Errorf("%s: %.4f at %.0f Hz, the folded 21st harmonic", tt.name, a, alias)
		}
	}
}

func TestVibrato(t *testing.T) {
	// The pitch of a sine with vibrato, measured from the time between
	// zero crossings, swings by the depth around the note.
	v := Voice{Wave: "sine", VibratoRate: 2, VibratoDepth: 50, VibratoDelay: 0.5}
	x := take(v.noteSource(69, testRate, 0), 2*testRate)
	pitch := func(from, to int) (low, high float64) {
		low, high, last := 1e9, 0.0, -1.0
		for i := from; i < to; i++ {
			if x[i-1] < 0 && x[i] >= 0 {
				at := float64(i-1) + x[i-1]/(x[i-1]-x[i]) // between the samples
				if last >= 0 {
					f := testRate / (at - last)
					low, high = min(low, f), max(high, f)
				}
				last = at
			}
		}
		return low, high
	}
	cents := func(f float64) float64 { return 1200 * math.Log2(f/440) }
	low, high := pitch(1, testRate/10) // the delay: almost still
	if cents(high) > 12 || cents(low) < -12 {
		t.Errorf("first 0.1 s: %.0f..%.0f cents, want almost none", cents(low), cents(high))
	}
	low, high = pitch(testRate, 2*testRate) // full depth
	if math.Abs(cents(high)-50) > 8 || math.Abs(cents(low)+50) > 8 {
		t.Errorf("second 1: %.0f..%.0f cents, want about ±50", cents(low), cents(high))
	}
}

func TestLFO(t *testing.T) {
	sine := LFO{Shape: "sine", Depth: 1, Period: 4, Min: 20, Max: 20000}
	tests := []struct {
		name string
		lfo  LFO
		x, t float64
		exp  bool
		want float64
	}{
		{"none", LFO{}, 500, 1, true, 500},
		{"start", sine, 500, 0, true, 500},
		{"a quarter: an octave up", sine, 500, 1, true, 1000},
		{"three quarters: an octave down", sine, 500, 3, true, 250},
		{"next cycle", sine, 500, 5, true, 1000},
		{"clamped", sine, 15000, 1, true, 20000},
		{"linear", LFO{Shape: "sine", Depth: 0.3, Period: 2, Min: -1, Max: 1}, 0, 0.5, false, 0.3},
		{"linear clamped", LFO{Shape: "sine", Depth: 0.5, Period: 2, Min: -1, Max: 1}, 0.8, 0.5, false, 1},
		{"square", LFO{Shape: "square", Depth: 0.5, Period: 1, Min: 0, Max: 2}, 1, 0.7, false, 0.5},
		{"saw", LFO{Shape: "saw", Depth: 1, Period: 1, Max: 10}, 1, 0.75, false, 1.5},
	}
	for _, tt := range tests {
		if got := tt.lfo.apply(tt.x, tt.t, tt.exp); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

// A square LFO on the volume jumps, but not in one sample: that would click.
func TestLFOEdges(t *testing.T) {
	l := LFO{Shape: "square", Depth: 0.5, Period: 0.25, Min: 0, Max: 2}
	biggest := 0.0
	for i := 1; i < testRate; i++ {
		a, b := l.apply(1, float64(i-1)/testRate, false), l.apply(1, float64(i)/testRate, false)
		biggest = max(biggest, math.Abs(b-a))
	}
	if biggest > 0.1 {
		t.Errorf("a jump of %.2f in one sample, want it spread over a few ms", biggest)
	}
}
