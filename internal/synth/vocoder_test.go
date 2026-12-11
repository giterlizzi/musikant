package synth

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

// wavBytes builds a 16-bit PCM WAV; extra chunks go before the data.
func wavBytes(channels, rate int, frames [][]int16, extra ...string) []byte {
	var data []byte
	for _, f := range frames {
		for _, x := range f {
			data = binary.LittleEndian.AppendUint16(data, uint16(x))
		}
	}
	chunk := func(id string, body []byte) []byte {
		out := append([]byte(id), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...)
		out = append(out, body...)
		if len(body)%2 == 1 {
			out = append(out, 0)
		}
		return out
	}
	format := binary.LittleEndian.AppendUint16(nil, 1)
	format = binary.LittleEndian.AppendUint16(format, uint16(channels))
	format = binary.LittleEndian.AppendUint32(format, uint32(rate))
	format = binary.LittleEndian.AppendUint32(format, uint32(rate*channels*2))
	format = binary.LittleEndian.AppendUint16(format, uint16(channels*2))
	format = binary.LittleEndian.AppendUint16(format, 16)

	body := append([]byte("WAVE"), chunk("fmt ", format)...)
	for _, e := range extra {
		body = append(body, chunk(e[:4], []byte(e[4:]))...)
	}
	body = append(body, chunk("data", data)...)
	return append(append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...), body...)
}

func TestReadWAV(t *testing.T) {
	mono := wavBytes(1, 22050, [][]int16{{16384}, {-32768}})
	snd, err := ReadWAV(mono)
	if err != nil {
		t.Fatal(err)
	}
	if snd.Rate != 22050 || len(snd.Samples) != 2 || snd.Samples[0] != 0.5 || snd.Samples[1] != -1 {
		t.Errorf("mono = %+v, want 22050 Hz [0.5 -1]", snd)
	}

	// Stereo is mixed down; a chunk of odd size before the data is skipped
	// with its pad byte.
	stereo := wavBytes(2, 44100, [][]int16{{16384, 0}, {-16384, -16384}}, "LISTabc")
	snd, err = ReadWAV(stereo)
	if err != nil {
		t.Fatal(err)
	}
	if len(snd.Samples) != 2 || snd.Samples[0] != 0.25 || snd.Samples[1] != -0.5 {
		t.Errorf("stereo samples = %v, want [0.25 -0.5]", snd.Samples)
	}
}

func TestReadWAVErrors(t *testing.T) {
	good := wavBytes(1, 44100, [][]int16{{1}})
	set16 := func(at int, v uint16) []byte {
		b := append([]byte(nil), good...)
		binary.LittleEndian.PutUint16(b[at:], v)
		return b
	}
	tests := []struct {
		data []byte
		want string
	}{
		{[]byte("hello"), "not a WAV file"},
		{set16(20, 3), "WAV not PCM (format 3)"},       // float
		{set16(34, 24), "WAV with 24 bits per sample"}, // bits
		{set16(22, 6), "WAV with 6 channels"},          // channels
		{wavBytes(1, 44100, nil), "WAV without samples"},
	}
	for _, tt := range tests {
		if _, err := ReadWAV(tt.data); err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("got %v, want %q", err, tt.want)
		}
	}
}

func TestModulationStarts(t *testing.T) {
	// A file of one second at half the rate, laid at 1 s and 1.5 s: silent
	// before, restarting at 1.5 s, silent after its end at 2.5 s.
	file := make([]float64, testRate/2)
	for i := range file {
		file[i] = 0.5 + 0.5*float64(i)/float64(len(file)) // a ramp from 0.5 to 1
	}
	e := Effect{Modulator: file, ModRate: testRate / 2, Starts: []float64{1, 1.5}}
	mod := modulation(e, 3*testRate, testRate)
	at := func(sec float64) float64 { return mod[int(sec*testRate)] }
	for _, tt := range []struct{ sec, want float64 }{
		{0.5, 0}, {1, 0.5}, {1.25, 0.625}, {1.5, 0.5}, {2.4, 0.95}, {2.6, 0},
	} {
		// Scaled to a peak of 1: the file peaks just below 1.
		if got := at(tt.sec); math.Abs(got-tt.want) > 0.01 {
			t.Errorf("at %v s: %.3f, want %.3f", tt.sec, got, tt.want)
		}
	}
}

func TestVocoder(t *testing.T) {
	carrier := func() []float64 {
		bus := make([]float64, testRate)
		renderNote(bus, Event{Note: 40, Dur: 1, Velocity: 1}, Voice{Wave: "saw", Sustain: 1}, testRate) // 82 Hz
		return bus
	}

	// A silent recording silences the voice.
	bus := carrier()
	vocoder(bus, Effect{Bands: 16, Modulator: make([]float64, testRate), ModRate: testRate, Starts: []float64{0}}, testRate)
	if r := rms(bus); r != 0 {
		t.Errorf("silent modulator: rms %v, want 0", r)
	}

	// A recording of a 1 kHz whistle leaves the harmonics of the voice
	// around 1 kHz.
	whistle := make([]float64, testRate)
	for i := range whistle {
		whistle[i] = math.Sin(2 * math.Pi * 1000 * float64(i) / testRate)
	}
	bus = carrier()
	vocoder(bus, Effect{Bands: 16, Modulator: whistle, ModRate: testRate, Starts: []float64{0}}, testRate)
	f0 := noteFreq(40)
	low, high := amplitudeAt(bus[testRate/5:], 4*f0), amplitudeAt(bus[testRate/5:], 12*f0)
	// Without the vocoder the 4th harmonic of a saw is 3 times the 12th.
	if high < 3*low {
		t.Errorf("harmonic 12 (%.0f Hz) at %.4f, harmonic 4 (%.0f Hz) at %.4f: want the one near 1 kHz far louder",
			12*f0, high, 4*f0, low)
	}
	for i, x := range bus {
		if math.IsNaN(x) || math.Abs(x) > 10 {
			t.Fatalf("sample %d = %v", i, x)
		}
	}
}

// amplitudeAt measures the amplitude of the frequency freq in xs.
func amplitudeAt(xs []float64, freq float64) float64 {
	var re, im float64
	for i, x := range xs {
		phase := 2 * math.Pi * freq * float64(i) / testRate
		re += x * math.Cos(phase)
		im += x * math.Sin(phase)
	}
	return 2 * math.Hypot(re, im) / float64(len(xs))
}
