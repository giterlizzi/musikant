package sink

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestPCM(t *testing.T) {
	var buf bytes.Buffer
	if err := NewPCM(&buf).Write([]int16{1, -1, 256}); err != nil {
		t.Fatal(err)
	}
	want := []byte{0x01, 0x00, 0xff, 0xff, 0x00, 0x01}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Errorf("got %x, want %x", buf.Bytes(), want)
	}
}

func TestWAVFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.wav")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWAV(file, 44100)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Write([]int16{1, -1}); err != nil {
		t.Fatal(err)
	}
	if err := w.Write([]int16{256, 0}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	file.Close()

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := hex.DecodeString("" +
		"52494646" + "2c000000" + "57415645" + // RIFF, 36+8, WAVE
		"666d7420" + "10000000" + "0100" + "0200" + // fmt, 16, PCM, stereo
		"44ac0000" + "10b10200" + "0400" + "1000" + // 44100, 176400, 4, 16
		"64617461" + "08000000" + // data, 8
		"0100" + "ffff" + "0001" + "0000") // 1, -1, 256, 0
	if !bytes.Equal(got, want) {
		t.Errorf("got\n%x\nwant\n%x", got, want)
	}
}

func TestWAVInfo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.wav")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWAV(file, 44100)
	if err != nil {
		t.Fatal(err)
	}
	w.SetInfo([]Tag{{"INAM", "Onde"}, {"ICRD", "2026"}})
	if err := w.Write([]int16{1, -1}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	file.Close()

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := hex.DecodeString("" +
		"52494646" + "50000000" + "57415645" + // RIFF, 36+4+40, WAVE
		"666d7420" + "10000000" + "0100" + "0200" +
		"44ac0000" + "10b10200" + "0400" + "1000" +
		"64617461" + "04000000" + "0100" + "ffff" + // data, 4: 1, -1
		"4c495354" + "20000000" + "494e464f" + // LIST, 32, INFO
		"494e414d" + "05000000" + "4f6e646500" + "00" + // INAM, 5, "Onde\0", pad
		"49435244" + "05000000" + "3230323600" + "00") // ICRD, 5, "2026\0", pad
	if !bytes.Equal(got, want) {
		t.Errorf("got\n%x\nwant\n%x", got, want)
	}
}
