package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// minSource is how many columns the text of the song keeps: the cover
// shows only if there is room for both.
const minSource = 48

// beside puts the art, the cover of the song, to the right of the lines,
// which keep the columns left, when there is room for both; the lines
// unchanged otherwise, and without a cover.
func beside(lines, art []string, width int) []string {
	if len(art) == 0 {
		return lines
	}
	artWidth := 0
	for _, a := range art {
		artWidth = max(artWidth, utf8.RuneCountInString(stripEscapes(a)))
	}
	left := width - artWidth - 3
	if left < minSource || len(lines) < len(art) {
		return lines
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		l = clip(l, left)
		out[i] = l
		if i < len(art) {
			pad := left - utf8.RuneCountInString(stripEscapes(l))
			out[i] = l + plain + strings.Repeat(" ", pad) + "   " + art[i]
		}
	}
	return out
}

// rightColumn is what stands to the right of the song, in rows lines at
// most: the voices of the keys, then the cover if there is room for it.
func rightColumn(v view, rows int) []string {
	if v.voices == nil {
		return v.cover
	}
	column := voicePanel(v, rows)
	if len(v.cover) > 0 && len(column)+1+len(v.cover) <= rows {
		column = append(append(column, ""), v.cover...)
	}
	return column
}

// voicePanel lists the voices the keys can play, numbered as their
// programs: the one of the PC keys, and of MIDI channel 1, in reverse,
// the other channels played beside their voices. A list longer than rows
// shows the part around the chosen voice.
func voicePanel(v view, rows int) []string {
	if rows < 2 {
		return nil
	}
	names := 0
	for _, name := range v.voices {
		names = max(names, utf8.RuneCountInString(name))
	}
	chosen := max(0, slices.Index(v.voices, v.voice))
	shown := min(len(v.voices), rows-1)
	first := max(0, min(chosen-shown/2, len(v.voices)-shown))
	lines := []string{dim + "voices  PgUp PgDn" + plain}
	for i, name := range v.voices[first : first+shown] {
		line := fmt.Sprintf("%3d %-*s ", first+i+1, names, name)
		if first+i == chosen && name == v.voice {
			line = reverse + line + plain
		}
		if ch := v.channelsOf[name]; len(ch) > 0 {
			nums := make([]string, len(ch))
			for j, c := range ch {
				nums[j] = strconv.Itoa(c)
			}
			line += " ch " + strings.Join(nums, ",")
		}
		lines = append(lines, line)
	}
	return lines
}
