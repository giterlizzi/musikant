package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestMeter(t *testing.T) {
	m := newMeter()
	half := make([]int16, 2*sampleRate/10) // a tenth of a second
	half[7] = math.MaxInt16 / 2
	m.measure(half, 0, 0)
	if math.Abs(m.peak-0.5) > 0.001 || m.clipAt != -1 {
		t.Fatalf("peak %g, clip at %d: want 0.5 and no clipping", m.peak, m.clipAt)
	}
	// Ten tenths of silence: a second, 20 dB lower.
	silence := make([]int16, 2*sampleRate/10)
	for range 10 {
		m.measure(silence, 0, 0)
	}
	if math.Abs(m.peak-0.05) > 0.001 {
		t.Errorf("after a second of silence the peak is %g, want 0.05 (20 dB lower)", m.peak)
	}
	cut := make([]int16, 20)
	cut[3] = math.MinInt16
	m.measure(cut, 5000, 0)
	if m.clipAt != 5000 || m.peak < 1 {
		t.Errorf("clip at %d, peak %g: want 5000 and 1", m.clipAt, m.peak)
	}
	// A block of 1024 frames, 23 ms, computed in 23 ms: the load goes towards 1.
	m = newMeter()
	block := make([]int16, 2*1024)
	for range 100 {
		m.measure(block, 0, time.Duration(1024)*time.Second/sampleRate)
	}
	if math.Abs(m.load-1) > 0.001 {
		t.Errorf("load %g, want 1", m.load)
	}
}

func TestMeterLine(t *testing.T) {
	for _, tt := range []struct {
		level   float64
		clipped bool
		load    float64
		want    []string
		not     []string
	}{
		{1, false, 0.12, []string{strings.Repeat("▮", 24), "0.0 dB", "cpu 12%"}, []string{"CLIP", alert}},
		{0.5, true, 0.3, []string{strings.Repeat("▮", 21) + dim, " -6.0 dB", alert + " CLIP ", "cpu 30%"}, nil},
		{0, false, 0.95, []string{"-∞ dB", alert + " cpu 95% "}, []string{"▮"}},
	} {
		line := meterLine(tt.level, tt.clipped, tt.load)
		for _, w := range tt.want {
			if !strings.Contains(line, w) {
				t.Errorf("level %g: %q lacks %q", tt.level, line, w)
			}
		}
		for _, w := range tt.not {
			if strings.Contains(line, w) {
				t.Errorf("level %g: %q has %q", tt.level, line, w)
			}
		}
	}
}
