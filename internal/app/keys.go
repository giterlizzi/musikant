package app

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

// The keyboard of the PC as a piano keyboard, the layout of the trackers:
// two rows of white keys with the black ones above them. The letters are
// in the same places on the Italian and the English layouts.
//
//	 s d   g h j     l           2 3   5 6 7   9 0
//	z x c v b n m , .           q w e r t y u i o p
//	c3 ...         c4 d4        c4 ...            e5
var keyNotes = map[byte]int{
	'z': 0, 's': 1, 'x': 2, 'd': 3, 'c': 4, 'v': 5, 'g': 6, 'b': 7, 'h': 8, 'n': 9, 'j': 10, 'm': 11,
	',': 12, 'l': 13, '.': 14,
	'q': 12, '2': 13, 'w': 14, '3': 15, 'e': 16, 'r': 17, '5': 18, 't': 19, '6': 20, 'y': 21, '7': 22, 'u': 23,
	'i': 24, '9': 25, 'o': 26, '0': 27, 'p': 28,
}

// keysHelp is printed when the keyboard starts playing.
const keysHelp = "keys: z s x d c v g b h n j m , l . from c%d, q 2 w 3 e r 5 t 6 y 7 u i 9 o 0 p from c%d;" +
	" arrows up and down change octave; Page Up and Page Down change voice; * records a take; " + controlsHelp

// controlsHelp is what the keys that are not notes do.
const controlsHelp = "arrows left and right change section; space loops the section; Home goes back to its start;" +
	" End pauses; - and + change the speed; k is the metronome;" +
	" Tab chooses a track, Enter mutes it, Backspace solos it; ? or F1 shows the help; Ctrl+C quits"

// action is what a key does.
type action struct {
	note    int // semitones above the c of the lower row, if play
	play    bool
	octave  int  // +1 or -1
	section int  // +1 or -1: the next or the section before
	loop    bool // the section playing in a loop, or no more
	speed   int  // +1 or -1: faster or slower
	restart bool // back to the start of the section heard
	pause   bool // pause, or play again
	click   bool // the metronome on or off
	help    bool // the help on the screen, or no more
	track   int  // +1 or -1: the next or the track before, to mute or solo
	voice   int  // +1 or -1: the keys play the next voice of the song, or the one before
	record  bool // record what the keys play, or end the take
	mute    bool // the track chosen, muted or back
	solo    bool // the track chosen, alone or no more
	quit    bool
}

// parseKeys reads the bytes a terminal in raw mode sends for the keys
// pressed. A terminal sends nothing when a key is let go: the notes have
// a fixed length, and a key held down repeats.
func parseKeys(buf []byte) []action {
	var out []action
	for i := 0; i < len(buf); i++ {
		b := buf[i]
		switch {
		case b == 3 || b == 4: // Ctrl+C, Ctrl+D
			out = append(out, action{quit: true})
		case b == 0x1b && i+2 < len(buf) && (buf[i+1] == '[' || buf[i+1] == 'O'):
			// An arrow: ESC [ A, or ESC O A in some terminals. Home and
			// End are ESC [ H and ESC [ F, or ESC [ 1 ~ and ESC [ 4 ~ (7
			// and 8 in some terminals). F1 is ESC O P, ESC [ 1 1 ~, or
			// ESC [ [ A on the Linux console.
			j := i + 2
			code := 0
			for j < len(buf) && buf[j] >= '0' && buf[j] <= '9' {
				code = 10*code + int(buf[j]-'0')
				j++
			}
			if j == len(buf) {
				j-- // cut short: skip it
			}
			final := buf[j]
			if final == '~' {
				switch code {
				case 5: // Page Up
					final = 'U'
				case 6: // Page Down
					final = 'V'
				case 1, 7:
					final = 'H'
				case 4, 8:
					final = 'F'
				case 11:
					final = 'P'
				}
			}
			if final == '[' && j+1 < len(buf) { // the Linux console: F1 to F5
				j++
				if buf[j] == 'A' {
					final = 'P'
				}
			}
			switch final {
			case 'P':
				out = append(out, action{help: true})
			case 'H':
				out = append(out, action{restart: true})
			case 'F':
				out = append(out, action{pause: true})
			case 'A':
				out = append(out, action{octave: 1})
			case 'B':
				out = append(out, action{octave: -1})
			case 'C':
				out = append(out, action{section: 1})
			case 'D':
				out = append(out, action{section: -1})
			case 'U':
				out = append(out, action{voice: -1})
			case 'V':
				out = append(out, action{voice: 1})
			case 'Z': // Shift+Tab
				out = append(out, action{track: -1})
			}
			i = j
		case b == ' ':
			out = append(out, action{loop: true})
		case b == '-':
			out = append(out, action{speed: -1})
		case b == '+' || b == '=': // + is shifted = on many layouts
			out = append(out, action{speed: 1})
		case b == 'k' || b == 'K':
			out = append(out, action{click: true})
		case b == '*':
			out = append(out, action{record: true})
		case b == '?':
			out = append(out, action{help: true})
		case b == '\t':
			out = append(out, action{track: 1})
		case b == '\r' || b == '\n': // Enter: raw mode sends \r
			out = append(out, action{mute: true})
		case b == 0x7f || b == 0x08: // Backspace, as DEL or as Ctrl+H
			out = append(out, action{solo: true})
		default:
			if n, ok := keyNotes[strings.ToLower(string(b))[0]]; ok {
				// h is a note, and the help when the keys play no voice.
				out = append(out, action{note: n, play: true, help: b == 'h' || b == 'H'})
			}
		}
	}
	return out
}

// readKeys puts the terminal in raw mode and sends what the keys do. The
// function it returns gives the terminal back as it was.
func readKeys() (<-chan action, func(), error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return nil, nil, fmt.Errorf("--keys and --tui read the keyboard: stdin must be a terminal")
	}
	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil, nil, err
	}
	keys := make(chan action, 64)
	go func() {
		buf := make([]byte, 64)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				keys <- action{quit: true}
				return
			}
			for _, a := range parseKeys(buf[:n]) {
				keys <- a
			}
		}
	}()
	return keys, func() { term.Restore(fd, state) }, nil
}

// rawLog writes messages on a terminal in raw mode, where a new line
// does not go back to the start of the line by itself.
type rawLog struct{ w io.Writer }

func (r rawLog) Write(p []byte) (int, error) {
	_, err := r.w.Write([]byte(strings.ReplaceAll(string(p), "\n", "\r\n")))
	return len(p), err
}

// pacer keeps the writing at most lead frames ahead of the clock. Without
// it the pipe to the player fills up, and a key, or a change to the song,
// is heard only after what is in the pipe: a third of a second.
func pacer(lead int) func(written int) {
	start := time.Now()
	return func(written int) {
		ahead := time.Duration(written-lead) * time.Second / sampleRate
		if wait := ahead - time.Since(start); wait > 0 {
			time.Sleep(wait)
		}
	}
}
