package synth

import "math"

// Effect is one effect on a voice's bus, after the filters and before the
// volume and the pan. Which fields count depends on Kind.
type Effect struct {
	Kind     string  // "echo", "chorus", "phaser" or "vocoder"
	Time     float64 // echo: seconds between repeats
	Feedback float64 // echo, phaser: how much of the output goes back in
	Mix      float64 // how much of the effect is heard, 0..1
	Rate     float64 // chorus, phaser: speed of the LFO in Hz
	Depth    float64 // chorus: swing of the delay in ms; phaser: width of the sweep, 0..1

	// vocoder only
	Bands     int       // number of bands
	Modulator []float64 // the recording, mono
	ModRate   int       // its sample rate
	Starts    []float64 // seconds: where the recording starts again
}

// maxTail caps the time an effect may ring after the last note.
const maxTail = 60.0

// tail is how long the effect keeps sounding after its input stops.
func (e Effect) tail() float64 {
	switch e.Kind {
	case "echo":
		if e.Feedback == 0 || e.Mix == 0 {
			return e.Time
		}
		// The k-th repeat is Mix * Feedback^(k-1): stop below -60 dB.
		repeats := 1 + math.Log(0.001/e.Mix)/math.Log(e.Feedback)
		return min(maxTail, math.Ceil(max(1, repeats))*e.Time)
	case "chorus":
		return (chorusDelay + e.Depth) / 1000
	case "vocoder":
		return 0 // it only shapes the voice, which has its own release
	}
	return 0.1 // the phaser rings briefly through its feedback
}

// stage is a step of a voice's chain that works one block at a time and
// keeps what it needs between blocks. start is the frame of bus[0], from
// the beginning of the song: LFOs and ramps follow the song's clock.
type stage interface {
	process(bus []float64, start int)
}

// newStage prepares the effect for a song at rate.
func (e Effect) newStage(rate int) stage {
	switch e.Kind {
	case "echo":
		return newEcho(e, rate)
	case "chorus":
		return newChorus(e, rate)
	case "phaser":
		return &phaser{e: e, rate: float64(rate)}
	}
	return newVocoder(e, rate)
}

// lfo is a slow sine, from -1 to 1, running from the start of the song.
func lfo(rate, t, phase float64) float64 {
	return math.Sin(2 * math.Pi * (rate*t + phase))
}

// echo adds repeats every Time seconds, each Feedback times the one before.
// The delay line holds the input plus what is already echoing.
type echo struct {
	e    Effect
	line []float64 // what entered the delay line, the last Time seconds
	i    int       // where the next sample goes in line
}

func newEcho(e Effect, rate int) *echo {
	d := max(1, int(math.Round(e.Time*float64(rate))))
	return &echo{e: e, line: make([]float64, d)}
}

func (s *echo) process(bus []float64, start int) {
	for i, x := range bus {
		delayed := s.line[s.i] // entered Time seconds ago; silence at first
		s.line[s.i] = x + s.e.Feedback*delayed
		s.i = (s.i + 1) % len(s.line)
		bus[i] = x + s.e.Mix*delayed
	}
}

// chorusDelay is the center of the chorus delay, in ms: short enough to
// sound like one instrument, long enough not to color it like a flanger.
const chorusDelay = 12.0

// chorusPhases are the LFO phases of the three copies, a third apart.
var chorusPhases = [...]float64{0, 1.0 / 3, 2.0 / 3}

// chorus mixes three copies of the sound, each delayed by a time that the
// LFO swings, a third of a cycle apart from each other: the "ensemble" of
// the string machines.
type chorus struct {
	e    Effect
	rate float64
	dry  history
}

func newChorus(e Effect, rate int) *chorus {
	longest := (chorusDelay + e.Depth) / 1000 * float64(rate)
	return &chorus{e: e, rate: float64(rate), dry: newHistory(int(longest) + 4)}
}

func (s *chorus) process(bus []float64, start int) {
	for i, x := range bus {
		n := start + i
		s.dry.put(n, x)
		t := float64(n) / s.rate
		wet := 0.0
		for _, phase := range chorusPhases {
			ms := chorusDelay + s.e.Depth*lfo(s.e.Rate, t, phase)
			wet += s.dry.at(float64(n)-ms/1000*s.rate) / 3
		}
		bus[i] = (1-s.e.Mix)*x + s.e.Mix*wet
	}
}

// history keeps the last samples of a signal, by their frame in the song;
// before the first one it reads silence.
type history struct {
	buf  []float64
	mask int // len(buf) - 1: the size is a power of two, so n&mask is n%size without a division
}

func newHistory(size int) history {
	n := 1
	for n < size {
		n *= 2
	}
	return history{buf: make([]float64, n), mask: n - 1}
}

func (h history) put(n int, x float64) { h.buf[n&h.mask] = x }

// at reads between two frames, by linear interpolation. Only frames as
// far back as the size of the history can be read.
func (h history) at(pos float64) float64 {
	i := int(math.Floor(pos))
	frac := pos - float64(i)
	return (1-frac)*h.sample(i) + frac*h.sample(i+1)
}

func (h history) sample(n int) float64 {
	if n < 0 {
		return 0
	}
	return h.buf[n&h.mask]
}

// at reads xs at a position between two samples, by linear interpolation.
// Outside xs it reads silence.
func at(xs []float64, pos float64) float64 {
	i := int(math.Floor(pos))
	frac := pos - float64(i)
	return (1-frac)*sample(xs, i) + frac*sample(xs, i+1)
}

func sample(xs []float64, i int) float64 {
	if i < 0 || i >= len(xs) {
		return 0
	}
	return xs[i]
}

// The phaser sweeps between these frequencies, in Hz.
const (
	phaserLow  = 200.0
	phaserHigh = 4000.0
)

// phaser runs the sound through four allpass filters whose frequency the
// LFO sweeps; mixed with the dry sound, they dig moving notches.
type phaser struct {
	e    Effect
	rate float64
	z    [4]float64 // the state of each allpass
	last float64    // the output of the last sample, fed back
}

func (s *phaser) process(bus []float64, start int) {
	r := s.rate
	var a float64
	for i, x := range bus {
		if n := start + i; i == 0 || n%controlFrames == 0 {
			t := float64(controlPoint(n)) / r
			sweep := (1 + lfo(s.e.Rate, t, 0)) / 2 * s.e.Depth // 0..Depth
			f := phaserLow * math.Pow(phaserHigh/phaserLow, sweep)
			g := math.Tan(math.Pi * f / r)
			a = (g - 1) / (g + 1)
		}

		y := x + s.e.Feedback*s.last
		for k := range s.z {
			out := a*y + s.z[k]
			s.z[k] = y - a*out
			y = out
		}
		s.last = y
		bus[i] = (1-s.e.Mix)*x + s.e.Mix*y
	}
}
