# musikant

> *Ich bin der Musikant mit Taschenrechner in der Hand.*
>
> — Kraftwerk, "Taschenrechner" (*Computerwelt*, 1981)

musikant is a text-based sequencer and synthesizer written in Go. You write
a song in a plain text file, in the **musikscript** format (`.mus`), and
musikant renders it to a WAV file or plays it through a system audio player
while it computes; its notes also go to a MIDI file. It is built for loop- and sequencer-based electronic
music.

```
tempo 112

voice arp   saw   adsr 0.005 0.15 0.3 0.2   lp 600 q 0.6
voice pad   saw   adsr 1.5 0.5 0.8 2.0      lp 1200

pattern a1  a3 e4 a4 c5  a4 e4 c4 e4
pattern p1  a3+c4+e4 - - - - - - -

track arp  a1*2 a1*2
track pad  p1*2 p1*2
```

```
musikant song.mus | aplay -f S16_LE -r 44100 -c 2             # play
musikant -o song.wav song.mus                                 # write a WAV file
musikant -o song.mid song.mus                                 # write a MIDI file
musikant play --tui song.mus | aplay -f S16_LE -r 44100 -c 2  # screen, reload on save
```

On macOS and Windows, use `play` from SoX instead of `aplay`:
`musikant song.mus | play -t raw -e signed -b 16 -r 44100 -c 2 -`.

## Features

- **No samples.** Every sound comes from oscillators, filters and noise:
  voices, multi-partial instruments, two-operator FM, drum machines,
  per-voice effects, a shared reverb, a vocoder.
- **Deterministic output.** The same file always gives the same bytes.
- **Standard notation** where it exists: scientific pitch (`c4`, `bb3`),
  chord symbols (`c4'maj7`), durations and bar checks as in LilyPond.
- **Standard library** of voices, vintage instruments and one-bar patterns,
  built into the binary: `use drums`, `use vintage/808`, `use arps`.
- **Live coding.** `play --watch` reloads the song when a file changes and
  keeps playing the last good version if the new one has errors. `--keys`
  plays a voice from the computer keyboard, and `--midi` from a MIDI
  keyboard (Linux), one voice per channel, chosen with program changes;
  `--midi-out` plays the MIDI voices of the song on a synth or a DAW. `--tui` shows the song, the
  section and the step of every track, the level and the CPU load; from
  the keyboard you can jump between sections, loop one, slow down, pause,
  and mute or solo tracks.
- Few dependencies: the Go standard library, `golang.org/x` for the
  terminal, and Cobra for the command line. No cgo: it builds on Linux,
  macOS and Windows.

## Install

Download the archive for your system from the
[releases page](https://github.com/giterlizzi/musikant/releases), unpack
it and put `musikant` (`musikant.exe` on Windows) somewhere in your
`PATH`. The binaries need nothing else.

With Go 1.27 or later:

```
go install github.com/giterlizzi/musikant@latest   # into $GOPATH/bin
```

From a clone of the repository:

```
go install .                  # into $GOPATH/bin
make install                  # into ~/.local/bin
```

## Documentation

- [Tutorial](docs/TUTORIAL.md): a song built step by step.
- [musikscript reference](docs/FORMAT.md): every keyword.
- [Examples](examples/): original songs, to listen to and read; two of
  them play the Commodore 64 voices of `vintage/sid`.

## License

[MIT](LICENSE). This covers the standard library (`stdlib/`) and the
examples too: the songs you write with musikant, and the audio they
produce, are yours.
