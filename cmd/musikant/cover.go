package main

import (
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
