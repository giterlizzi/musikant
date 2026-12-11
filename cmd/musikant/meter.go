package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// meter follows the sound for the screen: how loud it is, whether it
// clipped, and how much of the time the computing takes.
type meter struct {
	peak   float64 // the level, 0..1: the last peak, falling by fallPerSecond
	clipAt int     // the frame written when the sound last clipped; -1: never
	load   float64 // the time spent computing a block over the time it lasts, averaged
}

// fallPerSecond is how fast the level falls after a peak: 20 dB a second,
// as the meters of the mixers, so that the eye can follow it.
const fallPerSecond = 0.1

// clipShown is how long, in frames, the screen says that the sound clipped:
// two seconds, enough to see it.
const clipShown = 2 * sampleRate

func newMeter() meter { return meter{clipAt: -1} }

// measure takes a block of frames, written when written frames had gone,
// that took spent to compute.
func (m *meter) measure(block []int16, written int, spent time.Duration) {
	frames := len(block) / 2
	if frames == 0 {
		return
	}
	top := 0
	for _, x := range block {
		top = max(top, abs(int(x)))
		if x == math.MaxInt16 || x == math.MinInt16 {
			m.clipAt = written // the sum was beyond the int16 range: it was cut
		}
	}
	m.peak = max(float64(top)/math.MaxInt16, m.peak*math.Pow(fallPerSecond, float64(frames)/sampleRate))
	lasts := time.Duration(frames) * time.Second / sampleRate
	m.load = 0.9*m.load + 0.1*spent.Seconds()/lasts.Seconds()
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// meterFloor is the quietest level the bar shows, in dB.
const meterFloor = -48.0

// heavyLoad is the load from which the screen warns: past 1 the sound
// cannot keep up, and the player stops for lack of it.
const heavyLoad = 0.8

// meterLine shows the level as a bar in dB, the clipping, and the load.
func meterLine(level float64, clipped bool, load float64) string {
	const bar = 24
	db := meterFloor
	if level > 0 {
		db = max(meterFloor, 20*math.Log10(level))
	}
	done := int(math.Round(bar * (db - meterFloor) / -meterFloor))
	line := "  level " + strings.Repeat("▮", done) + dim + strings.Repeat("·", bar-done) + plain
	if level > 0 {
		line += fmt.Sprintf(" %5.1f dB", db)
	} else {
		line += "    -∞ dB"
	}
	if clipped {
		line += "  " + alert + " CLIP " + plain
	}
	cpu := fmt.Sprintf("cpu %d%%", int(math.Round(100*load)))
	if load >= heavyLoad {
		cpu = alert + " " + cpu + " " + plain
	}
	return line + "  " + cpu
}
