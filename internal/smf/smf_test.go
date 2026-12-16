package smf

import (
	"bytes"
	"testing"
)

func TestAppendVar(t *testing.T) {
	tests := []struct {
		n    uint32
		want []byte
	}{
		{0, []byte{0x00}},
		{0x7f, []byte{0x7f}},
		{0x80, []byte{0x81, 0x00}},
		{480, []byte{0x83, 0x60}},
		{0x3fff, []byte{0xff, 0x7f}},
		{0x4000, []byte{0x81, 0x80, 0x00}},
		{0x0fffffff, []byte{0xff, 0xff, 0xff, 0x7f}},
	}
	for _, tt := range tests {
		if got := appendVar(nil, tt.n); !bytes.Equal(got, tt.want) {
			t.Errorf("%#x: % x, want % x", tt.n, got, tt.want)
		}
	}
}

func TestWrite(t *testing.T) {
	// Two quarters, the second struck as the first ends: its off comes
	// first.
	s := Song{Title: "T", Tempo: 120, Tracks: []Track{{Name: "v", Channel: 0, Notes: []Note{
		{Key: 64, Velocity: 9, Start: 480, End: 960},
		{Key: 60, Velocity: 100, Start: 0, End: 480},
	}}}}
	var b bytes.Buffer
	if err := Write(&b, s); err != nil {
		t.Fatal(err)
	}
	want := []byte{
		'M', 'T', 'h', 'd', 0, 0, 0, 6, 0, 1, 0, 2, 0x01, 0xe0,
		'M', 'T', 'r', 'k', 0, 0, 0, 24,
		0, 0xff, 0x03, 1, 'T',
		0, 0xff, 0x51, 3, 0x07, 0xa1, 0x20, // 500000 µs: 120 a minute
		0, 0xff, 0x58, 4, 4, 2, 24, 8,
		0, 0xff, 0x2f, 0,
		'M', 'T', 'r', 'k', 0, 0, 0, 27,
		0, 0xff, 0x03, 1, 'v',
		0, 0x90, 60, 100,
		0x83, 0x60, 0x80, 60, 0,
		0, 0x90, 64, 9,
		0x83, 0x60, 0x80, 64, 0,
		0, 0xff, 0x2f, 0,
	}
	if !bytes.Equal(b.Bytes(), want) {
		t.Errorf("got\n% x\nwant\n% x", b.Bytes(), want)
	}
}

func TestWriteErrors(t *testing.T) {
	for _, s := range []Song{
		{Tempo: 0},
		{Tempo: 120, Tracks: []Track{{Name: "v", Channel: 16}}},
		{Tempo: 120, Tracks: []Track{{Name: "v", Notes: []Note{{Key: 128, Velocity: 1}}}}},
	} {
		if err := Write(&bytes.Buffer{}, s); err == nil {
			t.Errorf("%+v: no error", s)
		}
	}
}

// A program goes at the start of its track, after the name: 0xc0 with
// the channel, then the program counted from 0.
func TestWriteProgram(t *testing.T) {
	var b bytes.Buffer
	s := Song{Tempo: 120, Tracks: []Track{{Name: "p", Channel: 2, Program: 5, Notes: []Note{{Key: 60, Velocity: 100, Start: 0, End: 480}}}}}
	if err := Write(&b, s); err != nil {
		t.Fatal(err)
	}
	if want := []byte{0xff, 0x03, 1, 'p', 0, 0xc2, 4, 0, 0x92, 60, 100}; !bytes.Contains(b.Bytes(), want) {
		t.Errorf("% x\nhas no % x", b.Bytes(), want)
	}
	if err := Write(&bytes.Buffer{}, Song{Tempo: 120, Tracks: []Track{{Name: "p", Program: 129}}}); err == nil {
		t.Error("program 129: no error")
	}
}
