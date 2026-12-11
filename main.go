// Command musikant renders a .mus score to a WAV file, or to raw PCM on stdout.
// On stdout it plays while it computes: the first block is out at once.
//
//	musikant -o song.wav song.mus
//	musikant song.mus | aplay -f S16_LE -r 44100 -c 2
//	musikant -I instruments -o song.wav song.mus
//	musikant play --watch song.mus | aplay -f S16_LE -r 44100 -c 2
//	musikant play --tui --keys lead song.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
//
// Install it with
//
//	go install github.com/giterlizzi/musikant@latest
package main

import "github.com/giterlizzi/musikant/internal/app"

func main() { app.Main() }
