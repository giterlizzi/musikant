package synth

import (
	"encoding/binary"
	"fmt"
)

// Sound is a recording read from a WAV file, mixed down to mono, with
// samples between -1 and 1.
type Sound struct {
	Samples []float64
	Rate    int
}

// ReadWAV reads a 16-bit PCM WAV file, mono or stereo, at any rate.
func ReadWAV(data []byte) (Sound, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return Sound{}, fmt.Errorf("not a WAV file")
	}
	var channels, bits int
	var snd Sound
	var pcm []byte
	// After the header come chunks: a 4-byte id, a 4-byte size, the data
	// and a pad byte when the size is odd. Only fmt and data matter.
	for rest := data[12:]; len(rest) >= 8; {
		id, size := string(rest[:4]), int(binary.LittleEndian.Uint32(rest[4:8]))
		body := rest[8:]
		if size > len(body) {
			size = len(body) // a truncated file: keep what is there
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return Sound{}, fmt.Errorf("WAV format chunk too short")
			}
			if format := binary.LittleEndian.Uint16(body); format != 1 {
				return Sound{}, fmt.Errorf("WAV not PCM (format %d): save it as 16-bit PCM", format)
			}
			channels = int(binary.LittleEndian.Uint16(body[2:]))
			snd.Rate = int(binary.LittleEndian.Uint32(body[4:]))
			bits = int(binary.LittleEndian.Uint16(body[14:]))
		case "data":
			pcm = body[:size]
		}
		rest = body[min(len(body), size+size%2):]
	}

	switch {
	case snd.Rate == 0:
		return Sound{}, fmt.Errorf("WAV without a format chunk")
	case bits != 16:
		return Sound{}, fmt.Errorf("WAV with %d bits per sample: save it as 16-bit PCM", bits)
	case channels != 1 && channels != 2:
		return Sound{}, fmt.Errorf("WAV with %d channels: only mono and stereo", channels)
	case len(pcm) == 0:
		return Sound{}, fmt.Errorf("WAV without samples")
	}
	frames := len(pcm) / (2 * channels)
	snd.Samples = make([]float64, frames)
	for i := range frames {
		sum := 0.0
		for c := range channels {
			sum += float64(int16(binary.LittleEndian.Uint16(pcm[2*(i*channels+c):])))
		}
		snd.Samples[i] = sum / float64(channels) / 32768
	}
	return snd, nil
}
