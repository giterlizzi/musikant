package score

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
)

// tinyWAV is a mono 16-bit WAV of four samples at 8000 Hz.
func tinyWAV() string {
	format := []byte{1, 0, 1, 0}                             // PCM, mono
	format = binary.LittleEndian.AppendUint32(format, 8000)  // rate
	format = binary.LittleEndian.AppendUint32(format, 16000) // bytes per second
	format = append(format, 2, 0, 16, 0)                     // block, bits
	data := []byte{0, 0x40, 0, 0xc0, 0, 0x20, 0, 0}          // 0.5 -0.5 0.25 0
	body := []byte("WAVEfmt ")
	body = binary.LittleEndian.AppendUint32(body, uint32(len(format)))
	body = append(body, format...)
	body = append(body, "data"...)
	body = binary.LittleEndian.AppendUint32(body, uint32(len(data)))
	body = append(body, data...)
	head := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body)))
	return string(append(head, body...))
}

func TestVocoderFx(t *testing.T) {
	files := map[string]string{
		"brano.mus": "tempo 120\nuse lib/voci as v\n" +
			"pattern p c3 - - -\n" +
			"section a\n  track v.coro p\nend\n" +
			"section b\n  track v.altra p\nend\n" +
			"arrangement a b a*2\n",
		"lib/voci.mus":       "voice coro saw adsr 0 0 1 0\nvoice altra saw adsr 0 0 1 0\nfx coro vocoder suoni/voce.wav bands 24\n",
		"lib/suoni/voce.wav": tinyWAV(),
	}
	s, err := Load("brano.mus", memory(files), nil)
	if err != nil {
		t.Fatal(err)
	}
	fx := s.SynthVoices()["v.coro"].Effects
	if len(fx) != 1 || fx[0].Kind != "vocoder" {
		t.Fatalf("effects = %+v, want one vocoder", fx)
	}
	e := fx[0]
	if e.Bands != 24 || e.ModRate != 8000 || !slices.Equal(e.Modulator, []float64{0.5, -0.5, 0.25, 0}) {
		t.Errorf("vocoder = bands %d, %d Hz, %v", e.Bands, e.ModRate, e.Modulator)
	}
	// Each section lasts four eighths, one second at 120: the voice plays
	// in a at 0 s, then a again at 2 s and 3 s.
	if want := []float64{0, 2, 3}; !slices.Equal(e.Starts, want) {
		t.Errorf("starts = %v, want %v", e.Starts, want)
	}
}

func TestVocoderWithoutSections(t *testing.T) {
	files := map[string]string{
		"brano.mus": "voice v saw adsr 0 0 1 0\nfx v vocoder voce.wav\npattern p c3\ntrack v p\n",
		"voce.wav":  tinyWAV(),
	}
	s, err := Load("brano.mus", memory(files), nil)
	if err != nil {
		t.Fatal(err)
	}
	e := s.SynthVoices()["v"].Effects[0]
	if e.Bands != 16 || !slices.Equal(e.Starts, []float64{0}) {
		t.Errorf("bands %d, starts %v; want 16 and [0]", e.Bands, e.Starts)
	}
}

func TestVocoderErrors(t *testing.T) {
	const v = "voice v saw adsr 0 0 1 0\n"
	tests := []struct {
		line string
		want string
	}{
		{"fx v vocoder", "brano.mus:2: usage: fx VOICE vocoder FILE.wav [bands N]"},
		{"fx v vocoder voce.wav bands", "brano.mus:2: usage: fx VOICE vocoder FILE.wav [bands N]"},
		{"fx w vocoder voce.wav", `brano.mus:2: voice "w" not defined`},
		{"fx v vocoder voce", `brano.mus:2: vocoder needs a .wav file, got "voce"`},
		{"fx v vocoder voce.wav bands 4", "brano.mus:2: bands must be a whole number from 8 to 32, got 4"},
		{"fx v vocoder voce.wav bands 1.5", "brano.mus:2: bands must be a whole number from 8 to 32, got 1.5"},
		{"fx v vocoder voce.wav mix 1", `brano.mus:2: unknown vocoder option "mix"`},
		{"fx v vocoder manca.wav", `brano.mus:2: file "manca.wav" not found`},
		{"fx v vocoder rotto.wav", "brano.mus:2: rotto.wav: not a WAV file"},
	}
	for _, tt := range tests {
		files := map[string]string{"brano.mus": v + tt.line + "\n", "voce.wav": tinyWAV(), "rotto.wav": "ciao"}
		_, err := Load("brano.mus", memory(files), nil)
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%q:\n got  %v\n want %q", tt.line, err, tt.want)
		}
	}
}
