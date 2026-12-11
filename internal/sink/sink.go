// Package sink holds the destinations of the rendered samples.
package sink

import (
	"encoding/binary"
	"io"
)

// Sink receives stereo int16 samples, interleaved: left, right, left...
type Sink interface {
	Write(samples []int16) error
}

// PCM writes raw little-endian samples, for example to stdout for aplay.
type PCM struct {
	w io.Writer
}

func NewPCM(w io.Writer) *PCM {
	return &PCM{w: w}
}

func (p *PCM) Write(samples []int16) error {
	return binary.Write(p.w, binary.LittleEndian, samples)
}

// WAVFile writes a stereo 16 bit PCM WAV. The sizes in the header are only
// known at the end, so Close goes back and rewrites the header.
type WAVFile struct {
	w     io.WriteSeeker
	rate  int
	bytes int
	info  []Tag
	extra int // bytes after the samples: the LIST INFO chunk
}

// Tag is a field of the metadata of a WAV, its LIST INFO chunk: ID is the
// RIFF code, "INAM" for the title, "IART" for the artist...
type Tag struct {
	ID, Text string
}

// SetInfo gives the metadata that Close writes after the samples.
func (f *WAVFile) SetInfo(tags []Tag) { f.info = tags }

// NewWAV writes a provisional header to w and returns the sink.
func NewWAV(w io.WriteSeeker, rate int) (*WAVFile, error) {
	f := &WAVFile{w: w, rate: rate}
	if err := f.writeHeader(); err != nil {
		return nil, err
	}
	return f, nil
}

func (f *WAVFile) Write(samples []int16) error {
	if err := binary.Write(f.w, binary.LittleEndian, samples); err != nil {
		return err
	}
	f.bytes += 2 * len(samples)
	return nil
}

// Close writes the metadata, if any, and rewrites the header with the
// final sizes. It does not close w.
func (f *WAVFile) Close() error {
	if chunk := infoChunk(f.info); chunk != nil {
		if _, err := f.w.Seek(int64(44+f.bytes), io.SeekStart); err != nil {
			return err
		}
		if _, err := f.w.Write(chunk); err != nil {
			return err
		}
		f.extra = len(chunk)
	}
	if _, err := f.w.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return f.writeHeader()
}

// infoChunk is the LIST INFO chunk of the tags: each text ends with a
// zero byte, and a chunk of odd size gets one more. nil without tags.
func infoChunk(tags []Tag) []byte {
	if len(tags) == 0 {
		return nil
	}
	body := []byte("INFO")
	for _, t := range tags {
		text := append([]byte(t.Text), 0)
		body = append(body, t.ID...)
		body = binary.LittleEndian.AppendUint32(body, uint32(len(text)))
		body = append(body, text...)
		if len(text)%2 == 1 {
			body = append(body, 0)
		}
	}
	chunk := []byte("LIST")
	chunk = binary.LittleEndian.AppendUint32(chunk, uint32(len(body)))
	return append(chunk, body...)
}

func (f *WAVFile) writeHeader() error {
	const (
		channels      = 2
		bitsPerSample = 16
		blockAlign    = channels * bitsPerSample / 8
	)
	header := []any{
		[4]byte{'R', 'I', 'F', 'F'},
		uint32(36 + f.bytes + f.extra),
		[4]byte{'W', 'A', 'V', 'E'},
		[4]byte{'f', 'm', 't', ' '},
		uint32(16), // size of the fmt chunk
		uint16(1),  // PCM
		uint16(channels),
		uint32(f.rate),
		uint32(f.rate * blockAlign), // bytes per second
		uint16(blockAlign),
		uint16(bitsPerSample),
		[4]byte{'d', 'a', 't', 'a'},
		uint32(f.bytes),
	}
	for _, v := range header {
		if err := binary.Write(f.w, binary.LittleEndian, v); err != nil {
			return err
		}
	}
	return nil
}
