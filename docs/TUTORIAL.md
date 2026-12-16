# Getting started with musikant

musikant turns a text file, a score written in musikscript (`.mus`), into
sound. This guide builds a song one step at a time. Each step adds one
idea, and every file can be copied, saved and played as it is. The full
syntax reference is in [FORMAT.md](FORMAT.md).

## 1. Build and install

You need Go (the version in `go.mod`); Go fetches the few libraries
musikant uses by itself. The quickest way installs the latest release in
`$GOPATH/bin`, which should be in your PATH:

```
go install github.com/giterlizzi/musikant@latest
```

From the project directory:

```
go build -o musikant .     # the binary in the current directory
go install .               # or in $GOPATH/bin
```

With `make`, `make build` writes the binary to `bin/`, `make install`
copies it to `~/.local/bin`, and `make help` lists the other targets.

Run without arguments, or with `--help`, musikant lists its commands.
Without a command it plays a song or writes it to a WAV; `play` adds the
loop, the screen and the keyboard; `version` prints the version.
`musikant play --help` lists the flags of `play`.

## 2. How to listen

You can write a WAV file, which any player opens:

```
musikant -o song.wav song.mus
```

Or you can send the sound straight to a system player. On Linux:

```
musikant song.mus | aplay -f S16_LE -r 44100 -c 2
```

Without `-o`, musikant writes raw samples (16 bit, 44100 Hz, stereo) to
standard output. It refuses to do so when the output is a terminal, where
you would only see garbage.

On macOS and Windows, or on Linux without `aplay`, use `play` from
[SoX](https://sox.sourceforge.net):

```
musikant song.mus | play -t raw -r 44100 -e signed -b 16 -c 2 -
```

On Windows, use the Command Prompt (`cmd`): older versions of PowerShell
corrupt the bytes that go through a pipe.

The examples below use `aplay`. Without it, use `play`, or write a WAV
with `-o` and open it.

With a name ending in `.mid`, `-o` writes a MIDI file instead: the notes
of every voice, on a track each, to open in a sequencer, in MuseScore or
in a DAW. The sound stays in musikant: there you choose new instruments,
or `gm 1` on a voice (`gm 81`…) gives its track a General MIDI one.

### Compose while listening

With `play --watch`, musikant plays the song in a loop and reloads it
every time you save the file:

```
musikant play --watch song.mus | aplay -f S16_LE -r 44100 -c 2
```

Keep the editor on one side and the terminal on the other. On every save
the song restarts from the beginning of the section that was playing, with
your changes. If the file has an error, musikant prints it and keeps
playing the last good version. Ctrl+C stops it.

### Play from the keyboard

With `--keys` you play a voice from the computer keyboard, over the song
playing in a loop:

```
musikant play --keys lead song.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
```

The row `z x c v b n m` holds the white keys from c3, with the black keys
above it (`s d g h j`). The row `q w e r t y u i o p` continues from c4,
with the black keys on the numbers. The up and down arrows change octave.

A terminal does not report when you release a key, so every note lasts the
same time; `--gate 0.5` makes it longer. `-B 50000` keeps the `aplay` buffer
small so that the sound comes out at once. If you hear dropouts, try
`-B 100000`. To play with no song, a file with a single `voice` line is
enough.

To choose a voice to play, `musikant voices song.mus` lists them all,
with the libraries the song uses: what they are made of, whether a track
plays them, the comment written above them, and the program number
that picks them from a MIDI keyboard.

With a MIDI keyboard, real or virtual, the notes last as long as you hold
the keys, and play louder or softer with the velocity. On Linux add
`--midi` with the device of the keyboard:

```
musikant play --keys lead --midi /dev/snd/midiC1D0 song.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
```

With a list of voices each MIDI channel plays one: `--keys bass,lead`
puts `bass` on channel 1 and `lead` on channel 2. Set a split on the
keyboard, the left hand on channel 1 and the right on channel 2, and you
play both. The program change of the keyboard picks any voice of the song
for its channel, by the number `musikant voices` shows.

You need not name the voices at all: without `--keys`, `--midi` gives
channel 1 the first voice of the song, channel 2 the second and so on.
`--keys all` does the same for the computer keyboard. Page Up and Page
Down then go through the voices, for the computer keyboard and channel 1.

To write down what you play, press `*`, play, and press `*` again: the
notes go to `song.takes.mus`, next to the song, as a `phrase` with its
durations rounded to sixteenths, rests, ties and bar lines. Turn on the
metronome with `k` first, and slow down with `-` if the passage is fast:
the phrase is written at the real tempo.

`docs/FORMAT.md` explains how to join a virtual keyboard, such as VMPK, to
a device.

### Play an instrument outside

A voice can be played by another instrument: a synth with sounds of its
own, a DAW such as LMMS, FluidSynth. Write it with its MIDI channel, and
`gm` for a General MIDI instrument:

```
voice piano  midi 1 gm 1
```

Its tracks are written as any other. `play --midi-out` with the device
the instrument listens on sends it the notes as the song plays, in time
with the sound of the other voices; the keys play it too:

```
musikant play --watch --midi-out /dev/snd/midiC1D0 song.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
```

In a WAV the voice is silent; in a MIDI file it keeps its channel.

### See what is playing

With `--tui` the terminal becomes a screen. The current section and the
arrangement are at the top, then one line per track with the pattern and
the step it is playing. The song itself is in the middle, with the playing
section highlighted, and the keyboard and the messages are at the bottom.
With `--keys`, the keys you play light up.

The position line gives the bar and the beat, from the start of the song
and of the section (`bar 21.3` is the third beat of bar 21), so you can
find in the file the bar you are hearing.

When you save a song with an error, the error stays at the top in red
until you save a good version, and the wrong line is red in the file.
Meanwhile the last good version keeps playing. Below the position there is
the level of the sound; if a red `CLIP` appears, lower some `vol`.

Below the keyboard, the `played:` line holds the last notes you played,
written as in a song (`f4 g4 a#4 c5`). To transcribe by ear, find the notes
on the keyboard and copy them into a phrase.

You do not need to change the arrangement to work on one part of the song.
The left and right arrows jump to the previous or next section, and space
loops the section you are hearing until you press it again. With the loop
and `--watch` together, you fix a bar, save, and hear it at once. When a
passage is too fast to follow, `-` slows the song to 75% and then 50% of
its tempo without changing the pitch, and `+` brings it back. Home goes
back to the start of the section, End pauses and plays again (the keys
still play in the pause), and `k` turns on a metronome. The light at the
start of each track is on when the track has a note in the step playing.
`?` or F1 lists all the keys.

To hear a track alone, or the song without a track, use the mixer: Tab
chooses a track, Enter mutes it, Backspace solos it. Press them again to
undo.

```
musikant play --tui --keys lead song.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
```

Ctrl+C quits and restores the terminal.

## 3. The first note

Save this text as `first.mus`:

```
tempo 100

voice synth  saw  adsr 0.01 0.1 0.6 0.2

pattern rise  c4 - e4 - g4 - c5 -

track synth  rise
```

```
musikant first.mus | aplay -f S16_LE -r 44100 -c 2
```

Each line does one thing, and its first word says which.

`tempo 100` sets 100 beats per minute, where a beat is a quarter note.

`voice` defines a sound and gives it a name, here `synth`. `saw` is the
waveform, a bright sawtooth. `adsr` is the envelope: 0.01 s of attack,
0.1 s of decay, sustain at 60% of the volume and 0.2 s of release.

`pattern rise` is a sequence of eight steps, each an eighth note long.
`c4` is middle C and `e4` the E above it. `-` is a rest: the previous note
stops and the step is silent. This pattern has eight steps, but a pattern
can have as many as it needs (see step 12).

`track synth rise` plays the pattern `rise` with the voice `synth`.

Notes are written as a lowercase letter and an octave: `a4` is the A at
440 Hz, `c4` middle C, `c#4` C sharp, `bb3` B flat. This is scientific
pitch notation, the same one MIDI note numbers follow.

## 4. Repeat and chain

```
tempo 100

voice synth  saw  adsr 0.01 0.1 0.6 0.2

pattern rise  c4 - e4 - g4 - c5 -
pattern fall  a4 - g4 - e4 - c4 -

track synth  rise*2 fall rise
```

A `track` plays its patterns one after the other, and `*2` repeats a
pattern twice. This track is four patterns long: rise, rise, fall, rise.

## 5. Chords and dynamics

```
tempo 100

voice synth  saw  adsr 0.01 0.1 0.6 0.2

pattern rise    c4 - e4!6 - g4!6 - c5 -
pattern chords  c4+e4+g4 - - -  a3+c4+f4!6 - - -

track synth  rise chords
```

`+` joins notes into a chord: `c4+e4+g4` is C major. A chord can also be
written by name, with the root, an apostrophe and the name: `c4'maj` is
`c4+e4+g4`, and `a3'min7` is `a3+c4+e4+g4`. The names are `maj`, `min`,
`dim`, `aug`, `sus2`, `sus4`, `maj6`, `min6`, `dom7`, `maj7`, `min7`,
`m7b5`, `dim7`, `add9`, `dom9`, `maj9`, `min9` and `power`, and the table
with their intervals is in [FORMAT.md](FORMAT.md). Lead-sheet symbols work
too, so `a3'm7` is `a3'min7` and `g3'7` is `g3'dom7`. A named chord can be
joined to other notes: `c2+c4'maj` puts a bass note under it.

`!N` after a step is the velocity, how loud the note plays, from 1 (soft)
to 9 (full). Without `!N` it is 9. Here the middle notes of `rise` are
softer, and so is the second chord.

## 6. More voices, and drums

```
tempo 100

voice synth  saw   adsr 0.01 0.1 0.6 0.2    pan -0.3 vol 0.8
voice bass   saw   adsr 0.005 0.2 0.5 0.1   lp 400
voice kick   kick  adsr 0 0.1 0 0.15
voice hh     hihat adsr 0 0.02 0 0.03       pan 0.5

pattern rise     c4 - e4!6 - g4!6 - c5 -
pattern fall     a4 - g4 - e4 - c4 -
pattern b-c      c2 - c2 c3  c2 - g1 -
pattern b-f      f1 - f1 f2  f1 - g1 -
pattern beat     x - - -  x - - x!5
pattern closed   x x!4 x x!4  x x!4 x x!4

track synth  rise fall rise fall
track bass   b-c b-f b-c b-f
track kick   beat*4
track hh     closed*4
```

Every `track` starts at the beginning, so several tracks play together.
`beat*4` and `closed*4` last as long as the four bars of the melody.

The bass has a low-pass filter: `lp 400` removes the frequencies above
400 Hz and makes the sound darker.

Drums are waveforms like the others: `kick`, `snare` and `hihat`. In their
patterns `x` is a hit and `x!4` a soft hit.

The output is stereo. `pan` moves a voice from left (-1) to right (1);
without it the voice is in the middle. Here the melody sits a little to
the left and the hi-hat to the right. `vol` sets the volume of a voice:
`vol 0.8` is a little softer, `vol 2` twice as loud. Use it to balance the
voices. Both can move over time with `auto`, like the filter in the next
step: `auto hh.pan 0.5 -> -0.5 over 32` moves the hi-hat from right to
left, and `auto synth.vol 0.8 -> 0 over 16` fades the melody out.

## 7. The opening filter

```
tempo 100

voice arp  saw  adsr 0.003 0.12 0.25 0.08  lp 300 q 4

pattern figure  c3 g3 c4 g3  e4 g3 c4 g3

track arp  figure*8

auto arp.lp  300 -> 3000 over 32
auto arp.lp  3000 -> 300 over 32
```

`q 4` makes the filter resonant. It boosts the frequencies near the cutoff
and gives the "acid" sound of analog sequencers.

`auto arp.lp 300 -> 3000 over 32` moves the cutoff from 300 to 3000 Hz
over 32 steps (eighth notes). Ramps on the same parameter follow each
other, so the second one starts when the first ends and closes the filter
again. `q` can be automated in the same way.

A ramp goes from one value to another once. For a filter that opens and
closes by itself, forever, use `lfo`:

```
lfo arp.lp  1.5 every 32
```

The cutoff swings 1.5 octaves above and below its value, in a cycle of 32
steps (four bars). `lfo` also works on `q`, `hp`, `vol`, `pan`, `send` and
`vowel`, and with the shapes `triangle`, `saw` and `square`:
`lfo arp.pan 0.6 every 16 triangle` moves the arpeggio from side to side.

`auto` moves the filter over the song. For the "wow" on every note that
analog basses have, there is the filter envelope:

```
tempo 112

voice bass  saw  adsr 0.003 0.3 0.5 0.1  lp 250 q 2.5  fenv 0.003 0.25 0.2 0.1 3

pattern line  c2 c2 c3 c2  g1 g1 a#1 c2

track bass  line*4
```

`fenv 0.003 0.25 0.2 0.1 3` is a second ADSR that moves the filter cutoff
instead of the volume. On every note the cutoff rises 3 octaves, from 250
to 2000 Hz, falls back to a fifth of that jump in 0.25 seconds, and stays
there while the note plays. Every note has its own filter, so in a chord
each note opens on its own. A negative number of octaves closes the filter
instead. A ramp on `lp` still works: it moves the point the envelope
starts from.

The same filter, moved slowly, also colours a sound without notes. Here is
some wind:

```
tempo 60

voice wind  noise  adsr 3 0 1 4  hp 400 lp 900 q 3

phrase gust  x:1~ x:1~ x:1

track wind  gust

auto wind.lp  500 -> 2500 over 12
auto wind.lp  2500 -> 600 over 12
```

`noise` is white noise. It has no pitch, so you write `x` in place of a
note. `hp 400` is a high-pass filter, which removes the low end; together
with `lp 900` it lets only a band through, and `q 3` narrows the band
until it is close to a whistle. The movement comes from the ramp on `lp`,
as for the arpeggio. The standard library already has `sea`, `wind` and
`foam` in `textures` (see step 9).

Another filter makes a sound talk. `vowel` makes it say a vowel:

```
tempo 100

voice talk  saw  adsr 0.01 0.1 0.8 0.2  vowel u

pattern figure  c3 c3 g3 c3  c4 c3 g3 a#2

track talk  figure*4
auto  talk.vowel u -> i over 16
auto  talk.vowel i -> a over 16
```

`vowel u` passes the sound through the resonances of a mouth saying "u".
The vowels are `a`, `e`, `i`, `o` and `u`. A ramp goes from one vowel to
the next through the ones in between, in the order u, o, a, e, i, so this
one says "u-o-a-e-i" and then goes back to "a", like a machine voice. The
`voices` library has a ready-made `choir` and `robot`.

## 8. Melodies with free durations: `phrase`

All the steps of a pattern have the same length. A melody needs a
`phrase`, where every note has its own duration:

```
tempo 100

voice lead  triangle  adsr 0.02 0.1 0.8 0.3

phrase tune  e4:8 g4 a4:2 r:4 | c5:2~ c5:8 b4!6 a4!6 g4 | e4:1 |

track lead  tune
```

`:8` is an eighth note, `:4` a quarter, `:2` a half and `:1` a whole note.
A duration holds until it changes, as in LilyPond: `e4:8 g4` are two
eighths, and so are `b4!6 a4!6 g4` after `c5:8`. A first note without a
duration is a quarter. A dot adds half, so `a4:4.` is a dotted quarter. A
rest is `r`, with its duration: `r:4`.

`|` is a bar line. It makes no sound: musikant checks that every bar (in
4/4) is full, and if one is not, it says which bar and how much is missing
or left over. Change `a4:2` to `a4:4` and you get
`bar check 1: 1/4 missing in the bar`.

`~` ties a note to the next one, which must be the same note: `c5:2~ c5:8`
sounds as one note, a half plus an eighth long. Velocity works as in
patterns.

A `phrase` goes in a `track` like a pattern. The voice here is `triangle`,
softer than `saw`.

Add `glide 0.12` at the end of the `voice` line and listen again: each
note now slides from the previous one, as on monophonic synthesizers
(portamento). A voice with `glide` plays one note at a time, so its tracks
cannot have chords.

A note can also bend while it plays. Change the phrase to this:

```
phrase tune  e4:8 g4 a4>b4:2 r:4 | c5:2~ c5:8 b4!6 a4!6 g4 | e4:2~ e4>d4 |
```

`a4>b4:2` starts on A and rises to B over the whole half note. At the end,
`e4:2~ e4>d4` holds E for a half note and then falls to D during the next
one: the tie chooses when the note bends.

## 9. The standard library

Writing the same voices for every song gets old. musikant has a standard
library, the `stdlib/` directory, with ready-made voices, instruments,
chords, arpeggios and beats, and `use` includes it. The library is built
into the program, so it works from any directory, with no options:

```
tempo 100

use analog                 # arp, bass, pad
use drums  as d            # d.kick, d.snare, d.hat, ...

pattern figure  c3 g3 c4 g3  e4 g3 c4 g3
pattern b-c     c2 - c2 c3  c2 - g1 -
pattern beat    x - - -  x - - x!5

track arp      figure*4
track bass     b-c*4
track d.kick   beat*4
```

```
musikant second.mus | aplay -f S16_LE -r 44100 -c 2
```

`use` looks first next to the file that includes it, then in the
directories given with `-I`, and last in the standard library, so a
`drums.mus` of yours next to the song wins over the library's. The `.mus`
extension can be left out. `as d` puts a prefix on the names: the voices
of `drums` become `d.kick`, `d.snare`, `d.hat`, and do not clash with the
names in the song.

The `chords`, `arps` and `beats` libraries hold one-bar patterns written in
C. Transpose them with `(+N)` and repeat them with `*N`:

```
tempo 122

use pads    as pd
use bass    as bs
use drums   as d
use chords  as ch
use arps    as ar
use beats   as bt

track pd.warm    ch.min(-3) ch.maj(+5) ch.maj ch.maj(-5)       # Am, F, C, G
track bs.pulse   ar.pulse(+9) ar.pulse(+5) ar.pulse ar.pulse(+7)
track d.kick     bt.house-kick*4
track d.clap     bt.house-clap*4
track d.openhat  bt.house-hat*4
```

The libraries in `stdlib/`:

| File | Contents |
|---|---|
| `bass` | `sub`, `acid` (monophonic, resonant filter), `fat`, `pluck`, `reese`, `pulse` |
| `leads` | `sawlead`, `squarelead`, `solo` (glide and echo), `chip`, `flute`, `brass` |
| `pads` | `warm`, `stringmachine`, `glass`, `choir`, `sweep` (the filter opens), `space` |
| `keys` | `epiano`, `clav`, `harpsichord`, `vibes`, `marimba`, `musicbox` |
| `drums` | `kick`, `snare`, `hat`, `openhat`, `clap`, `tom`, `rim`, `shaker`, `crash`, `boom`, `cowbell` |
| `analog` | `arp`, `bass`, `pad`: sequencer voices |
| `strings`, `organ`, `bells` | multi-partial instruments |
| `textures` | noises: `sea`, `wind`, `foam` |
| `voices` | `choir` and `robot`, with the formant filter |
| `chords` | one-bar chords in C, with the same names as `c4'maj`: `maj`, `min`, `dim`, `aug`, `sus2`, `sus4`, `maj6`, `min6`, `dom7`, `maj7`, `min7`, `m7b5`, `dim7`, `add9`, `dom9`, `maj9`, `min9`, `power`; repeated: `maj8`, `min8`, `maj-off`, `min-off` |
| `arps` | arpeggios `up-`, `down-`, `updown-`, `alberti-` (`maj` or `min`); bass lines `pulse`, `octaves`, `gallop`; sequences `berlin` and `acid` |
| `beats` | `kick4`, `backbeat`, `hat8`, `hat16`, `offbeat`, `rest`; the styles `house-`, `motorik-`, `electro-`, `synthpop-`, `break-`, `half-` (with `kick`, `snare` or `clap`, `hat`); `fill-snare`, `fill-tom`, `crash1` |
| `vintage/808`, `vintage/909`, `vintage/drums80s` | drum machines modelled on the Roland TR-808, the TR-909 and the digital ones of the '80s (with the gated snare) |
| `vintage/monosynths` | `ladderbass`, `ladderlead` (Minimoog), `duolead` (ARP Odyssey), `screamer` (Korg MS-20), `bass101` (Roland SH-101), `acid303` (Roland TB-303) |
| `vintage/polysynths` | `poly5brass` (Prophet-5), `junopad` (Juno-60), `jupiterstrings` (Jupiter-8), `obbrass` (Oberheim OB-Xa), `cs80` (Yamaha CS-80), `fmpiano`, `fmbell`, `fmbass` (Yamaha DX7) |
| `vintage/la` | `lapad`, `labells`, `lapluck`, `lavoice`, `labass`: the "LA" synthesis of the Roland D-50 |
| `vintage/organs` | `jazz`, `fullorgan`, `mellow` (Hammond drawbars), `combo` (Farfisa, Vox) |
| `vintage/tape` | `tapeflute`, `tapestrings`, `tapecello`, `tapebrass`, `tapevibes`, `tapechoir`, `tapemalechoir` (Mellotron, with the wow and flutter of the tape) |
| `vintage/sampler80s` | `orchhit`, `choiraah`, `choirooh`, `breathflute`, `breath` (Fairlight, Emulator) |
| `vintage/sid` | `pulselead`, `slidelead`, `trilead`, `pulsebass`, `sawbass`, `chiparp`, `pwmpad`, `ringbell`, `chipkick`, `chipsnare`, `chiphat`, `droptom`, and the fast arpeggios of one beat `arp-maj`, `arp-min`, `arp-sus4`, `arp-dim`, `arp-7`, `arp-maj7`, `arp-m7`, `arp-oct` (Commodore 64 SID) |

You can try any sound from the keyboard before you use it, without
writing anything:

```
musikant play --keys ladderbass stdlib/vintage/monosynths.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
```

To adjust a library sound, `set` changes a voice for the whole song, and
`like` makes a new voice from an existing one, changing only what you
write and leaving the original as it is:

```
use leads as ld
set ld.solo  vol 0.6                                # the library voice
voice dark  like ld.solo  lp 500 vibrato 4 25 0.8   # a darker copy
```

When a song has two similar voices, the one written with `like` is shorter
and shows at once how it differs.

## 10. Sections and arrangement

A real song has an intro, a theme, a reprise. Sections give each part a
name, and the arrangement puts them in order:

```
title  First Song
tempo  100

use analog              # arp, bass, pad
use drums  as d         # d.kick, d.snare, d.hat

pattern figure  c3 g3 c4 g3  e4 g3 c4 g3
pattern b-c     c2 - c2 c3  c2 - g1 -
pattern beat    x - - -  x - - x!5
pattern back    - - x -  - - x -
phrase  chord   c3+e3+g3:1!4

section intro
  track arp      figure*4
  auto  arp.lp   300 -> 1500 over 32
end

section theme
  track arp      figure*4
  track bass     b-c*4
  track pad      chord*4
  track d.kick   beat*4
  track d.snare  back*4
end

arrangement  intro theme*2 intro
```

`section NAME` … `end` groups the tracks and automations that start
together; the indentation is only there to help reading. The tracks of a
section must all have the same length, and when they do not, musikant
tells you how long each one is. Automations hold only inside their
section: here `intro` opens the filter, and when it comes back at the end
it opens it again from the start.

To end with a fade, use `master.vol`, the volume of the whole song.
`auto master.vol 1 -> 0 over 16 after 16` in a section of 32 eighths waits
16 eighths, then fades over the other 16, echo and reverb tails included.
`after N` works with any `auto`.

`arrangement` sets the order of the sections, and `*2` repeats one. A
section can be used as many times as you like.

`title` gives the song a title. `artist`, `album`, `year`, `genre`,
`description` and `copyright` are written the same way. With `-o` they go
into the WAV file, where players show them.

A song is either made of sections with an `arrangement`, or has its tracks
outside sections as in the earlier steps. The two do not mix.

## 11. Variations without rewriting: transforms

```
title  First Song
tempo  100

use analog
use drums  as d

pattern figure  c3 g3 c4 g3  e4 g3 c4 g3
pattern b-c     c2 - c2 c3  c2 - g1 -
pattern beat    x - - -  x - - x!5
phrase  chord   c3+e3+g3:1!4

section theme
  track arp      figure figure(+5) figure(-2) figure(rev)
  track bass     b-c b-c(+5) b-c(-2) b-c
  track pad      chord chord(+5) chord(-2) chord
  track d.kick   beat*4
end

section slow
  track arp      figure(x2) figure(+5,x2)
  track bass     b-c*4
end

arrangement  theme slow theme
```

Inside a `track`, parentheses after a name transform the pattern:

| Written | Effect |
|---|---|
| `figure(+5)` | A fourth up (5 semitones). |
| `figure(-2)` | A whole tone down. |
| `figure(rev)` | Backwards. |
| `figure(x2)` | Every note twice as long: half speed. |
| `figure(+5,x2)` | Several transforms, applied from left to right. |

They combine with `*N`, which goes last: `figure(+5)*2`. The original
pattern does not change.

## 12. Sixteenths, triplets, swing and other meters

```
tempo 96
swing 60 16

use analog
use drums  as d

voice lead  triangle  adsr 0.02 0.1 0.8 0.3

# A waltz: every pattern and phrase lasts one bar of 3/4.
pattern figure:16  c3 g3 c4 g3  e4 g3 c4 g3  d4 g3 c4 g3
pattern six        c2 - c3 - g1 -
pattern beat       x - - - x!5 -
pattern hat:16     x x!4 x x!4  x x!4 x x!4  x x!4 x x!4
phrase  tune       g4:8t a4:8t g4:8t e4:4 c4

track arp     figure*4
track bass    six*4
track d.kick  beat*4
track d.hat   hat*4
track lead    tune*4
```

A pattern does not need eight steps: `six` has six, one bar of 3/4 in
eighths. For 7/8, a pattern of seven eighths is enough.

The step length can go after the name. `figure:16` has sixteenth-note
steps, so the sequence runs twice as fast without doubling the `tempo`.
The step is written like the durations of phrases: `:16`, `:4`, `:8t`.
`:8t` is a triplet eighth, and three of them last as long as a quarter.

`swing 60 16` lengthens the first sixteenth of every pair to 60% of the
pair and shortens the second, for a looser, less mechanical feel.
`swing 60` without the 16 works on eighths; 50 is straight.

## 13. Hand-made instruments

A `voice` has one oscillator. An `instrument` adds up several, called
partials:

```
tempo 80

instrument glass
  partial sine  ratio 1                decay 1.5
  partial sine  ratio 3     gain 0.4   decay 0.6
  partial sine  ratio 4.2   gain 0.2   decay 0.3
  adsr 0.002 0 1 1.5
end

phrase chimes  e5 g5 b5:2  a5:4 g5:8 e5:8 d5:2  e5:1

track glass  chimes
```

Each `partial` here is a sine wave. `ratio` is its frequency as a multiple
of the note's; non-integer ratios, such as 4.2, give the metallic sound of
a bell. `gain` is the relative volume of the partial, and `decay` is how
many seconds it takes to die away, so here the high partials fade first.

An `instrument` is used like a `voice`. The standard library has many
ready-made ones: `bells`, `organ`, `strings`, and those in `keys` and
`pads` (see step 9).

Three more options come from vintage synthesizers:

```
tempo 100

# FM as on the DX7: a modulator 14 times higher makes the metallic
# "tine", which dies away fast.
instrument epiano
  partial sine  fm 1.2  fmdecay 1.0  decay 1.8
  partial sine  gain 0.5  fm 2.5  fmratio 14  fmdecay 0.06
  adsr 0.002 1.5 0.2 0.4
end

# A breathing pulse (PWM) and a 24 dB filter, as on a Juno.
voice pad  square  adsr 0.4 0.5 0.8 1.5  pwm 0.6 0.3  lp 1800 slope 24

# A vibrato that comes in after the attack, as on a violin.
voice solo  saw  adsr 0.05 0.3 0.7 0.4  lp 1500  vibrato 5.5 15 0.6

phrase chords  c4+e4+g4:1 a3+c4+e4:1
phrase tune    e5:2 d5:4 c5:4 a4:1

track epiano  chords
track pad     chords
track solo    tune
```

`fm INDEX` shifts the phase of a partial with a sine wave. `fmratio` sets
how high that sine is and `fmdecay` how fast the effect dies away;
non-integer ratios give bells. `pwm HZ DEPTH` widens and narrows the pulse
of a `square` wave with an LFO, and `pw` sets a fixed width. `slope 24`
makes the low-pass steeper, like Moog and Roland filters. `vibrato HZ
CENTS DELAY` makes the pitch waver, and the delay brings it in after the
attack so that short notes stay steady.

## 14. Effects: echo, chorus, phaser, reverb

```
tempo 100
reverb size 0.8

use analog
use strings

set arp      vol 0.7 pan -0.3
set strings  send 0.4

fx arp      echo 8.  feedback 0.45  mix 0.35
fx strings  chorus

pattern figure:16  c3 g3 c4 g3  e4 g3 c4 g3  c3 g3 c4 g3  e4 g3 d4 g3
phrase  chord      c3+e3+g3:1!5

track arp      figure*4
track strings  chord*4
```

An `fx` line adds an effect to a voice, library voices included.

`echo 8.` repeats the sound after a dotted eighth. On a sequence of
sixteenths it makes a second rhythm that locks into the first. `feedback`
sets how much softer each repeat is than the one before, `mix` is the
volume of the first repeat, and the echo time follows the `tempo` of the
song.

`chorus` layers three slightly delayed, slowly moving copies over the
sound, and the strings become wide, as on string machines. `phaser`, not
used here, cuts slowly moving notches into the sound; many '70s pads have
it.

There is one reverb for the whole song, like a room where all the voices
play. `reverb size 0.8` describes the room: the larger `size`, the longer
the tail. Each voice chooses how much to send into it with `send`, from 0
to 1. Here the strings go in and the arpeggio does not.

`set` changes the options of a voice already defined. Here it turns the
arpeggio down, moves it to the left, and sends the strings into the
reverb. It takes the same options as `voice`.

The vocoder makes a voice speak with the words of a recording. You need a
WAV file of a voice: record your own (16 bit, mono or stereo, any sample
rate) and put it next to the song as `speech.wav`.

```
tempo 120

voice robot  saw  adsr 0.01 0 1 0.3  vol 0.5
fx    robot  vocoder speech.wav

phrase chords  a2+e3+a3+c4:1 f2+c3+f3+a3:1

track robot  chords*2
```

The chords give the pitch and the recording gives the words; where the
recording is silent, the voice is silent too. In a song with sections the
recording starts again in every section where the voice plays.

Each effect has options and defaults, listed in [FORMAT.md](FORMAT.md).
Echo and reverb make the song longer, because musikant waits for the
tails to die away.

## 15. Macros: write once, use many times

When many lines look alike, a macro writes them:

```
title  First Song
tempo  100

use analog
use drums  as d

# chord(name, bass, root, third, fifth)
macro chord(name, b, r, t, f)
  pattern $name    $r $f $t $f  $r $f $t $f
  pattern b-$name  $b - $b - $b - $b -
  phrase  p-$name  $r+$t+$f:1!4
end

chord(c, c2, c3, e3, g3)
chord(a, a1, a2, c3, e3)
chord(f, f1, f2, a2, c3)
chord(g, g1, g2, b2, d3)

pattern beat  x - - -  x - - x!5

# verse(name, four chords)
macro verse(name, c1, c2, c3, c4)
  section $name
    track arp     $c1 $c2 $c3 $c4
    track bass    b-$c1 b-$c2 b-$c3 b-$c4
    track pad     p-$c1 p-$c2 p-$c3 p-$c4
    track d.kick  beat*4
  end
end

verse(one, c, a, f, g)
verse(two, f, g, c, c)

arrangement  one one two one
```

`macro NAME(parameters)` … `end` defines a template, and inside it `$name`
is replaced by the value passed in. A line like `chord(c, c2, c3, e3, g3)`
expands the macro, and the lines it produces count as if they were
written there. Each chord here makes three definitions: the arpeggio `c`,
the bass `b-c` and the pad `p-c`.

A macro can also make whole sections, as `verse` does, and the song comes
down to a list of chords and verses. When a line inside a macro is wrong,
the error shows both the line in the body and the call.

## 16. A song that plays itself

Add this as the first line of the file:

```
#!/usr/bin/env musikant
```

For musikant it is a comment. For the shell it says which program reads
the file:

```
chmod +x song.mus
./song.mus | aplay -f S16_LE -r 44100 -c 2
```

It works if `musikant` is in your PATH (`go install github.com/giterlizzi/musikant@latest`). To
pass options, for example to always write a WAV:

```
#!/usr/bin/env -S musikant -o song.wav
```

## 17. When something goes wrong

Errors show the file and the line. A note that does not exist (in
musikant, B is `b`, not `h`) gives:

```
musikant: first.mus:5: invalid note "h4"
```

and a misspelled name:

```
musikant: first.mus:7: no pattern or phrase named "rsie"
```

If the sound is distorted, many voices are probably playing loud
together: the mix goes over the maximum and you hear crackling
(clipping). Lower the volume of the loudest voices with `vol`, or their
velocity, for example with `!6`. An arpeggio with a resonant filter is
often the first culprit. In the TUI a red `CLIP` tells you when it
happens.

[FORMAT.md](FORMAT.md) is the complete reference, with every keyword, its
arguments and its constraints. [`examples/`](../examples/) has complete
songs to read and change; `musikant play --tui examples/demo.mus | aplay …` is a
good place to start.
