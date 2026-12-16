# The musikscript format (`.mus`)

A reference of the keywords the musikant parser accepts today. Each entry
says what the keyword does, which arguments it takes, the constraints the
parser checks, and gives an example. Planned features that are not
implemented yet are listed in a separate section at the end.

## General rules

- **One line, one thing.** The first word is the keyword, the others are
  its arguments, separated by spaces. Extra spaces and indentation do not
  matter.
- **Comments.** A word that starts with `#` starts a comment that runs to
  the end of the line. A `#` inside a word is a sharp (`c#4`), not a
  comment.
- **Shebang.** A first line `#!/usr/bin/env musikant` is a comment like any
  other: with the file executable, `./song.mus | aplay -f S16_LE -r 44100 -c 2`
  works. To pass options: `#!/usr/bin/env -S musikant -o song.wav`.
- **Order.** Things must be defined before they are used: voices and
  patterns before tracks, sections before the arrangement, macros before
  their calls.
- **Errors.** Every error gives the file and the line number, with the
  chain of includes (`included from …`) and of macros (`in macro … called
  at …`).
- **Language.** Keywords and error messages are in English; the names and
  comments the author writes are free.

## Notes, durations, velocity

These rules apply inside `pattern` and `phrase`.

| Written | Meaning |
|---|---|
| `a4`, `c#3`, `bb3` | A note, in scientific pitch notation: a lowercase letter `a`–`g`, an optional `#` (sharp) or `b` (flat), then the octave from 0 to 9. `a4` = 440 Hz, `c4` = middle C = MIDI note 60. `cb4` is `b3`, `b#3` is `c4`. Notes go from `c0` to `b9`. |
| `c4+e4+g4` | A chord: notes played together. |
| `c4'maj7`, `a3'm` | A chord by name: the root, an apostrophe and the name, as in TidalCycles. `c4'maj7` is `c4+e4+g4+b4`. It joins other notes with `+`: `c2+c4'maj7` puts a bass note under the chord. The names are in the table below. |
| `x` | A drum hit at its default pitch: kick a1, snare f#3, hihat a6. Only for drum voices, and never inside a chord. |
| `!N` | Velocity from 1 to 9, linear: amplitude N/9. Without `!N` it is 9. Not allowed on rests. |
| `-` | A rest in a `pattern`. |
| `r` | A rest in a `phrase`. |
| `:N`, `:N.`, `:Nt` | Duration, only in a `phrase` (in a `pattern` it goes after the name, see below): 1 whole, 2 half, 4 quarter (the beat of `tempo`), 8 eighth, 16, 32. A dot adds half; `t` is a triplet, two thirds of the value (three `:8t` last one quarter). Dot and triplet together are not allowed. A duration holds for the elements that follow until another one comes, dot and triplet included, as in LilyPond: `c4:8 d4 e4` are three eighths. A first note without a duration is a quarter. |
| `~` | A tie to the next note, only in a `phrase`. The next note must have the same notes and no velocity. |
| `\|` | A bar line, only in a `phrase`, as a word on its own. The parser checks that one whole bar of 4/4 (or more than one) has passed since the previous bar line (or the start), and if not, says how much is missing or left over (`bar check 3: 1/16 missing in the bar`). It makes no sound: it helps reading and finds mistakes. A tie can cross it. |

The suffixes come in the order `note[:duration[.|t]][!velocity][~]`, for
example `e4:8.!6~` or `a3'min:2!7`. A phrase written bar by bar, with
durations that hold until they change:

```
phrase theme  r:8 eb5:16 f5 g5 f5 eb5 g5~ g5:8 eb5:16 f5 g5 f5 eb5 g5~ | g5:2 f5:4 eb5 |
```

Internally, time is counted in integer ticks, 192 per whole note.

Chords by name, with the intervals from the root in semitones. The names
are also the phrases of `stdlib/chords`. Where the lead-sheet symbol is
different, it works too (alias): `a3'm7` is `a3'min7`, `g3'7` is
`g3'dom7`.

| Name | Alias | Intervals | | Name | Alias | Intervals |
|---|---|---|---|---|---|---|
| `maj` | | 0 4 7 | | `min7` | `m7` | 0 3 7 10 |
| `min` | `m` | 0 3 7 | | `m7b5` | | 0 3 6 10 |
| `dim` | | 0 3 6 | | `dim7` | | 0 3 6 9 |
| `aug` | | 0 4 8 | | `add9` | | 0 4 7 14 |
| `sus2` | | 0 2 7 | | `dom9` | `9` | 0 4 7 10 14 |
| `sus4` | | 0 5 7 | | `maj9` | | 0 4 7 11 14 |
| `maj6` | `6` | 0 4 7 9 | | `min9` | `m9` | 0 3 7 10 14 |
| `min6` | `m6` | 0 3 7 9 | | `power` | `5` | 0 7 12 |
| `dom7` | `7` | 0 4 7 10 | | | | |
| `maj7` | | 0 4 7 11 | | | | |

A chord cannot go above `b9`, and cannot be part of a pitch bend. A major
chord is always written `maj`: on a lead sheet the letter alone (`C`) is
enough, but here a root alone is a note. `M` and `M7` are not aliases,
because they are easy to confuse with `m` and `m7`.

### How it maps to other formats

musikant does not invent a notation where a common one exists: pitches
use scientific pitch notation (the same as MIDI note numbers), durations
the reciprocal values of MML and LilyPond, chords the lead-sheet symbols.
For readers who know other formats, roughly:

| | musikant | MML | LilyPond | ABC | Strudel |
|---|---|---|---|---|---|
| Middle C | `c4` | `o4 c` | `c'` | `C` | `c4` |
| Sharp, flat | `c#4`, `bb4` | `c+`, `b-` | `cis'`, `bes'` | `^C`, `_B` | `c#4`, `bb4` |
| Eighth note | `c4:8` | `c8` | `c'8` | depends on `L:` | — |
| Dotted eighth | `c4:8.` | `c8.` | `c'8.` | — | — |
| Eighth-note triplet | `c4:8t` ×3 | — | `\tuplet 3/2 { … }` | `(3` | — |
| Rest | `r` (phrase), `-` (pattern) | `r` | `r` | `z` | `~` |
| Tie | `~` | `&` | `~` | `-` | — |
| Duration that carries over | `c4:8 d4 e4` | no (`l8` instead) | `c'8 d' e'` | no (`L:` instead) | — |
| Bar line | `\|` (checked) | — | `\|` (checked) | `\|` | — |
| Chord | `c4+e4+g4` | — | `<c' e' g'>` | `[CEG]` | `[c4,e4,g4]` |
| Chord by name | `c4'm7` | — | `c:m7` (in `\chordmode`) | `"Cm7"` | — |

Watch out for `~`: in Strudel and TidalCycles it is a rest, here (as in
LilyPond) it is a tie. The velocity `!1`…`!9` is specific to musikant (MIDI
uses 0 to 127). There is no standard for the structure of a song (voices,
tracks, sections): every text-based tool has its own. The standard way to
move a song elsewhere is a MIDI file: `musikant -o song.mid` writes one.

## Song keywords

### `title`, `artist`, `album`, `year`, `genre`, `description`, `copyright`

The song metadata: each one takes the rest of the line. They go only in
the song, not in included files; if a field appears more than once, the
last line wins. A `#` at the start of a word starts a comment here too.

- `year` is a four-digit year.
- With `-o` they go into the WAV file, in the standard `LIST`/`INFO` chunk
  of RIFF files, which players, file managers and `ffprobe` read:

  | Field | RIFF code | ID3 and Vorbis equivalent |
  |---|---|---|
  | `title` | `INAM` | title (TIT2, TITLE) |
  | `artist` | `IART` | artist (TPE1, ARTIST) |
  | `album` | `IPRD` | album (TALB, ALBUM) |
  | `year` | `ICRD` | year (TDRC, DATE) |
  | `genre` | `IGNR` | genre (TCON, GENRE) |
  | `description` | `ICMT` | comment (COMM, DESCRIPTION) |
  | `copyright` | `ICOP` | copyright (TCOP, COPYRIGHT) |

  A song with no fields gives a WAV with no INFO chunk; the samples never
  change. Raw PCM on stdout has no metadata.
- The TUI shows title, artist and year on its first line.

```
title        Sequence in A Minor
artist       First Last
year         2026
genre        Electronic
description  An arpeggio that opens and closes.
```

### `cover`

`cover FILE.txt`: a text drawing (ASCII art) that the TUI shows to the
right of the song, when the screen is wide enough for both (the song
keeps at least 48 columns). The file is looked up like a `use` (next to
the song, then in the `-I` directories) and is written with its
extension; tabs become four spaces. With `--watch` it reloads when it
changes. Only in the song; without `cover` the screen shows nothing
there.

```
cover  cover.txt
```

### `tempo`

`tempo N`: beats per minute, where a beat is a quarter note. N is a
positive number, decimals allowed. Without `tempo` it is 120. Only in the
song; if there is more than one line, the last wins.

```
tempo 112.5
```

### `reverb`

`reverb [size S] [damp D]`: describes the reverb room, one for the whole
song.

- **How it is used.** Each voice sends its share into it with `send` (in
  `voice`, `instrument`, `set` or `auto`). Voices without `send` stay dry;
  a song without `send` does not use the reverb.
- **`size`** (0–1, default 0.7): how long the room rings, from under a
  second to about 12 s.
- **`damp`** (0–1, default 0.5): how fast the highs die away. The higher
  it is, the darker the tail.
- **Level.** With `send 1` the reverb is as loud as the dry sound; values
  between 0.2 and 0.4 keep it in the background.
- **Sound.** It is a Freeverb reverb, stereo even for voices in the
  middle.
- **Song length.** The song lasts until the tail falls below -60 dB.
- **Where.** Only in the song, and optional; if there is more than one
  line, the last wins.

```
reverb  size 0.9 damp 0.3
```

### `swing`

`swing PERCENT [STEP]`: moves every second step later.

- In every pair of steps, the first lasts PERCENT of the pair and the
  second the rest. 50 is straight, 66 feels like triplets, 75 is the
  maximum.
- `STEP` is `8` (pairs of eighths, the default) or `16` (pairs of
  sixteenths).
- It applies to the notes of all tracks. A long note that covers a whole
  pair keeps its length.
- The grid starts again at the beginning of every section, so a section
  sounds the same wherever it is in the arrangement. A pair cut in half by
  the end of a section stays straight.
- Automations (`auto`) do not move.
- Only in the song; if there is more than one line, the last wins.

```
swing 58 16
```

### `voice`

`voice NAME WAVE adsr A D S R [lp FREQ] [q RESONANCE] [hp FREQ] [vol V] [pan P] [send S] [glide SECONDS] [vowel V] [fenv A D S R OCTAVES] [slope 12|24] [pw WIDTH] [pwm HZ DEPTH] [vibrato HZ CENTS [DELAY]] [gm PROGRAM]`:
defines a sound.

- `WAVE`: `saw`, `sine`, `square`, `triangle`, or, for drums and noise,
  `kick`, `snare`, `hihat`, `noise` (see [Waveforms](#waveforms)).
- `adsr A D S R` is required. Attack, decay and release are in seconds,
  sustain is a level from 0 to 1. No value can be negative.
- `lp FREQ` is optional: a resonant 12 dB/octave low-pass filter, with
  the cutoff in Hz, positive.
- `q RESONANCE` is optional, positive, and requires `lp`. Without `q` it
  is 0.707, no peak.
- `hp FREQ` is optional: a 12 dB/octave high-pass filter, without
  resonance, with the cutoff in Hz, positive. It removes the low end. The
  sound goes through `hp` first and then `lp`, so together they make a
  band-pass.
- `vol V` is optional: the volume of the voice, a positive linear factor.
  Without `vol` it is 1; `vol 0.5` is half, `vol 2` twice as loud. Use it
  to balance the voices.
- `pan P` is optional: the stereo position, from -1 (hard left) to 1
  (hard right). Without `pan` it is 0, the middle.
  - The pan law is constant power, so a moving voice keeps the same
    perceived loudness.
  - In the middle the voice is the same on both channels; hard to one
    side, that channel is 3 dB louder and the other is silent.
- `send S` is optional: how much of the voice goes into the reverb, from
  0 to 1 (see [`reverb`](#reverb)). Without `send` it is 0 and the voice
  stays dry. The share is taken after `vol` and before `pan`.
- `glide SECONDS` is optional and makes the voice monophonic.
  - A single oscillator always plays: every note cuts the previous one,
    and the pitch slides from the old note to the new one in that many
    seconds (portamento).
  - The envelope restarts from its current level, not from zero, so notes
    join without clicks.
  - The first note does not slide. After a rest, the note still slides
    from the last one played, as on monophonic synthesizers.
  - Only for pitched waves (`saw`, `sine`, `square`, `triangle`) and for
    `instrument`s; the partials restart on every note.
  - The tracks of a voice with glide cannot have chords: the error names
    the pattern and the line.
- `vowel V` is optional: a formant filter that makes the sound "say" the
  vowel `a`, `e`, `i`, `o` or `u`.
  - It is three band-pass filters in parallel, on the first three
    formants of the vowel (the resonances of the mouth that tell one
    vowel from another), applied after `hp` and `lp`.
  - It works on any wave: on `saw` and `square`, rich in harmonics, it is
    clearest; on `noise` it becomes a whisper.
  - The level is set for a `saw`, but it changes a little with the note:
    when the fundamental falls on a formant the note comes out louder, as
    in a real voice.
  - The vowel changes over time with `auto` (see [`auto`](#auto)).
- `fenv A D S R OCTAVES` is optional: the filter envelope, the "wow" of
  analog synthesizers. It requires `lp`.
  - Every note has its own low-pass. On every note the cutoff starts at
    `lp`, rises to `lp` × 2^OCTAVES in A seconds, falls in D seconds to
    level S (from 0 to 1, a fraction of OCTAVES) and, after the note is
    released, goes back to `lp` in R seconds.
  - With negative OCTAVES the filter closes instead of opening. OCTAVES
    goes from -10 to 10 and cannot be 0.
  - With `fenv`, the value of `lp` is the starting point: usually lower
    than for a voice without an envelope. `q` and automations of `lp` and
    `q` work as usual.
  - `hp` stays one per voice and works after the note filters.
  - A voice with `glide` has a single filter, as on monophonic
    synthesizers; its envelope restarts from its current level.
- `slope 24` is optional and requires `lp`: the low-pass becomes
  24 dB/octave, like the ladder filters of analog synthesizers (Moog,
  Roland), darker and firmer. It is two filters in series, tuned so that
  without resonance the passband stays flat; `q` sets the resonance as
  usual. `slope 12`, or no slope, is the usual filter.
- `pw WIDTH` and `pwm HZ DEPTH` are optional and apply to the `square`
  waves of the voice (its wave, or its `square` partials).
  - `pw` is the pulse width, the part of the period where the wave is
    high: from 0.05 to 0.95; 0.5 is the usual square. The narrower the
    pulse, the thinner and more nasal the sound.
  - `pwm` moves the width with an LFO at HZ cycles per second (up to 50),
    by DEPTH up and down (up to 0.45): the "breathing" sound of a Juno or
    an SH-101. The LFO restarts on every note.
  - The DC offset of the pulse is removed, as the AC coupling of an
    analog synthesizer does: a narrow pulse does not shift the zero line.
- `vibrato HZ CENTS [DELAY]` is optional: the pitch wavers HZ times per
  second (up to 20), by CENTS up and down (up to 200; 100 cents are a
  semitone).
  - The vibrato starts with every note. With DELAY it grows from nothing
    to full over that many seconds, as a violinist or a flautist adds it
    after the attack; without it, it is full at once.
  - Typical values: `vibrato 5.5 15 0.6` for a lead, `vibrato 0.7 8` for
    tape wow.
  - Only for pitched waves (not `kick`, `snare`, `hihat`, `noise`); it
    adds to `glide` and to pitch bends.
- `gm PROGRAM` (1 to 128) is the General MIDI instrument that plays the
  voice outside musikant: the program change of its track in a MIDI file
  (`-o song.mid`), and of its channel with `--midi-out`. It does not
  change the sound musikant makes: 1 is the piano, 81 the square lead,
  as numbered in the General MIDI list.
- The options `lp`, `q`, `hp`, `vol`, `pan`, `send`, `glide`, `vowel`,
  `fenv`, `slope`, `pw`, `pwm`, `vibrato` and `gm` come in any order,
  each one once.
- Two voices with the same name are an error. So is an `instrument` with
  the name of a voice.

**`voice NAME midi CHANNEL [gm PROGRAM]`** defines a MIDI voice: an
instrument outside musikant plays it, a synth, a DAW or a keyboard with
sounds of its own, listening on MIDI channel CHANNEL (1 to 16).

```
voice piano  midi 1 gm 1      # a General MIDI piano on channel 1
voice drums  midi 10          # the drums of General MIDI: c2 is the kick (36)
```

- Its tracks are written as any other, with notes; `x` needs a
  percussion waveform, so on channel 10 write the drums as notes.
- musikant makes no sound for it: `play --midi-out DEVICE` sends its
  notes to the instrument, as they would sound; in a MIDI file it keeps
  its channel. In a WAV, or without `--midi-out`, it is silent, and
  `play` says so.
- Only `gm` applies: options of the sound (`adsr`, `lp`, `vol`…), `fx`,
  `auto` and `lfo` on it are errors. `like` copies it, `set` changes its
  `gm`.
- Pitch bends play their first note.

**`voice NAME like VOICE [option VALUE]...`** defines a voice by copying
another one, already defined, and changing only the options written
after it:

```
use leads as ld
voice mine  like ld.solo  lp 1400 vibrato 6 25 vol 0.6
```

- It copies the whole sound (waveform or partials, `adsr`, options) and
  the effects (`fx`) the voice has at that point in the file. `fx` and
  `set` lines written later apply only to the voice they name.
- After `like`, all the options of `voice` are allowed, `adsr A D S R`
  included, with the same rules. The waveform cannot change.
- It also works with `instrument`s and in libraries, where the copied name
  gets the file's prefix like the others.

```
voice arp    saw    adsr 0.005 0.15 0.3 0.2   lp 600 q 0.6
voice kick   kick   adsr 0 0.10 0 0.15
voice wind   noise  adsr 3 0 1 4             hp 400 lp 900 q 3
voice hh     hihat  adsr 0 0.02 0 0.03        pan 0.5 vol 0.7
voice pad    saw    adsr 1.5 0.5 0.8 2        lp 1200 send 0.4
voice acid   saw    adsr 0.003 0.15 0.4 0.05  lp 500 q 5 glide 0.04
voice robot  square adsr 0.01 0.1 0.8 0.1     vowel o
voice bass   saw    adsr 0.003 0.3 0.5 0.1    lp 250 q 2.5 fenv 0.003 0.25 0.2 0.1 3
```

### `set`

`set VOICE option VALUE...`: changes the options of a voice already
defined.

- **Options.** The same as `voice`: `adsr`, `lp`, `q`, `hp`, `vol`,
  `pan`, `send`, `vowel`, `fenv`, `slope`, `pw`, `pwm`, `vibrato`, with
  the same rules. The waveform and `glide` cannot change: glide changes
  how the voice plays chords, and the tracks already read were checked
  without it. For a different voice, use `voice ... like`.
- **What it is for.** Mostly for adjusting library voices from the song:
  volume, position, reverb, filter.
- **How long.** The change holds for the whole song, wherever the line
  is. To change a value over time, use `auto`.
- **`q` and `lp`.** `q` requires an `lp`, given now or already in the
  voice. A new `lp` on a voice without `q` gets the default resonance.
- **Where.** In the song or in a library, never inside a `section` or an
  `instrument`. Several lines on the same voice add up: the last one wins
  for each option.

```
set strings  pan -0.4 send 0.3 vol 0.8
set a.arp    q 2
```

### `fx`

`fx VOICE EFFECT [option VALUE]...`: adds an effect to a voice.

- **Where it acts.** The effect works on the sound of the voice after the
  filters (`hp`, `lp`) and before `vol` and `pan`.
- **Several effects.** A voice can have as many as it needs, of the same
  type too: they apply in the order they are written.
- **Where.** In the song or in a library, never inside a `section` or an
  `instrument`. The voice must already be defined, and can come from a
  library: `fx strings chorus` puts a chorus on the library strings. In a
  library, the `use` prefix applies here too.
- **Mono effects.** The effects are mono; panning comes after them.
- **Song length.** The song gets as long as the effect tails need: an
  echo plays until it falls below -60 dB, 60 s at most.

| Effect | Options (defaults) | Sound |
|---|---|---|
| `echo TIME` | `feedback` 0.4 (0–0.95), `mix` 0.3 (0–1) | Repeats every TIME, a duration as in phrases (`8.` dotted eighth, `4`, `16`, `8t`), which follows the `tempo` of the song. Each repeat is `feedback` times the previous one; `mix` is the volume of the first. The original sound stays at full level. |
| `chorus` | `rate` 0.8 Hz, `depth` 3 ms (up to 10), `mix` 0.5 | Three copies of the sound, delayed by about 12 ms and slowly modulated: the "ensemble" sound of string machines. |
| `phaser` | `rate` 0.4 Hz, `depth` 0.8 (0–1), `feedback` 0.5 (0–0.95), `mix` 0.5 | Four allpass filters sweeping between 200 and 4000 Hz: mixed with the original, they cut moving notches. |
| `vocoder FILE.wav` | `bands` 16 (8–32, integer) | The voice "speaks" with the words of a recording: see below. |

`rate` is the speed of the modulation (LFO), in Hz. LFOs start at the
beginning of the song, not of each section: a phase jump would be heard
as a click.

**Vocoder.** `fx VOICE vocoder FILE.wav [bands N]` makes the voice (the
carrier) play with the words of a WAV file (the modulator).

- **How it works.** The recording and the voice are split into the same N
  bands, between 100 and 8000 Hz. The level of each band of the recording
  becomes the volume of the same band of the voice. The recording itself
  is never heard: where it is silent, the voice is silent too.
- **The carrier.** It works best with held chords and sounds rich in
  harmonics (`saw`, `square`, several detuned partials); the notes set
  the pitch of the words.
- **The file.** A 16-bit PCM WAV, mono or stereo (mixed to mono), at any
  sample rate. It is looked up like the files of `use`: next to the file
  that has the `fx` line, then in the `-I` directories. The level it was
  saved at does not matter: musikant normalizes it to its peak.
- **When it speaks.** The recording starts again at the beginning of
  every section where the voice has a track; in a song without sections
  it starts once, at the beginning. If it is longer than the section, the
  next section cuts it.
- **`bands`.** Fewer bands sound more robotic and less clear; more bands
  are clearer. The volume stays about the same as the voice without the
  vocoder.
- **The one exception.** This is the only place where musikant reads a
  recorded sound.

```
fx arp      echo 8.  feedback 0.45  mix 0.35
fx strings  chorus   depth 4
fx lead     phaser   rate 0.25
fx choir    vocoder  speech.wav  bands 20
```

### `pattern`

`pattern NAME[:STEP] step...`: a sequence of steps of equal length, as
many as needed (at least one).

- The step length goes after the name, written like phrase durations:
  `:16` for sixteenths, `:8t` for eighth-note triplets, `:4` for quarters.
  Without it, a step is an eighth.
- A step is a rest `-`, a note, a chord or `x`, with an optional `!N`.
  Durations on single steps and ties (`~`) are not allowed.
- Patterns and phrases share one namespace: a name already used is an
  error, and a name cannot contain `(` or `:`.

```
pattern a1       a3 e4 a4 c5  a4 e4 c4 e4
pattern beat     x - x!5 -  x - x!5 x!3
pattern seven    d2 - d3 d2 - c3 a1                 # one bar of 7/8
pattern seq:16   d3 a3 d4 a3  f4 a3 d4 a3  e4 a3 d4 a3  c4 a3 d4 a3
```

### `phrase`

`phrase NAME element...`: like a pattern, but of any length and with
durations and ties (see [Notes, durations, velocity](#notes-durations-velocity)).

- The rest is `r`.
- Ties are resolved at once: two tied notes become one longer note.
- A tie to a rest or to different notes is an error, and so is a last
  note tied to nothing.
- **Pitch bend.** `c4>e4` in place of the notes is a single note that
  starts on c4 and slides to e4 while it plays.
  - The pitch moves linearly, in semitones, over the whole duration of
    the element: `a4>c5:2` slides over a half note.
  - Ties choose when: in `c5:4~ c5>d5:8~ d5:2` the note holds c5, rises
    over an eighth and holds d5. A tie after a bend goes to the target
    note, and a tied note bends only once.
  - The release stays on the target note.
  - Only in phrases, between two different notes, without chords. The
    voice must have a pitch: no drums and no `noise`. It also works on
    voices with `glide`.
  - Transforms carry it with the note: `+N` moves start and target, `xN`
    stretches the bend too, `rev` keeps it inside its note.

```
phrase theme  e4:8 g4 a4:2 r:4 | b4:2~ b4:8 a4:4!6 g4:8~ | g4:1 |
phrase pad    a3+c4+e4:1!4~ a3+c4+e4
phrase scream a4>c5:2 c5:4~ c5>d5:8~ d5:2
```

### `track`

`track VOICE reference...`: plays patterns and phrases in sequence on a
voice.

- `*N` repeats the reference N times (N ≥ 1): `a1*4`.
- Transforms can go in parentheses right after the name. They are
  separated by commas, without spaces, and apply from left to right. `*N`
  goes last: `b1(+5,rev)*2`.

  | Transform | Effect |
  |---|---|
  | `+N`, `-N` | Transpose by N semitones. `x` hits do not move; notes must stay between c0 and b9. |
  | `rev` | The steps backwards, each with its own duration and velocity. |
  | `xN` | Every duration N times longer, with N ≥ 2. |

- The voice, patterns and phrases must already be defined.
- A pattern with `x` can only be used on a drum voice, after a transform
  too.
- Outside sections, all tracks start at zero. Inside a `section`, they
  start with the section.
- Only in the song.

```
track arp   a1*2 a1(+5)*2 a1(-2,rev)
track kick  beat*8
track lead  theme(x2)
```

### `auto`

`auto VOICE.PARAM FROM -> TO over N [after M]`: a ramp on a voice
parameter, N steps (eighths) long. `master.vol` is the volume of the
whole mix.

- `PARAM` is one of:
  - `lp`: low-pass cutoff, interpolated exponentially;
  - `q`: resonance, interpolated linearly;
  - `hp`: high-pass cutoff, interpolated exponentially;
  - `vol`: volume, interpolated linearly. It can reach 0, for fades;
  - `pan`: position from -1 to 1, interpolated linearly;
  - `send`: reverb share from 0 to 1, interpolated linearly;
  - `vowel`: the vowel of the formant filter, written as a letter
    (`auto choir.vowel a -> o over 16`). The formants move linearly along
    the row u, o, a, e, i, from the back of the mouth to the front: a
    ramp `u -> i` goes through o, a and e, as the tongue does.

  For `lp` and `q` the voice must have `lp`, for `hp` it must have `hp`,
  for `vowel` it must have `vowel`. `vol`, `pan` and `send` work on any
  voice.
- `FROM` and `TO` are positive for `lp`, `q` and `hp`. N is an integer
  ≥ 1.
- Ramps on the same parameter follow each other: the first starts at the
  beginning of the song or section, each of the others where the
  previous one ends.
- Outside sections, after the last ramp the value stays put until the
  end.
- In a section:
  - the ramps must fit inside the section;
  - after the last ramp the value stays put until the end of the section;
  - outside the ramps the parameter goes back to the value of the voice,
    so a section always sounds the same.
- `after M` waits M steps before the ramp, holding the value of the
  previous ramp (or of the voice, if it is the first). So a fade at the
  end of a 64-eighth section is written
  `auto pad.vol 0.5 -> 0 over 16 after 48`, with no flat ramp in front.
  The wait counts toward the length of the ramps of a section.
- **`master.vol`** is the overall volume, like the master fader of a
  mixer: it acts on the whole sound, reverb and echoes included, after
  the mix. It is 1 outside ramps, follows the same rules as the others
  (sections included) and has only `vol`. If it has a value at the end of
  the last section of the arrangement, it keeps that value for the tails
  after the end of the song: a final fade goes all the way to silence.
  `master` cannot be used as a voice name.

  ```
  auto master.vol  1 -> 0 over 16 after 48   # fade over the last two bars
  ```
- The voice is split from the parameter at the last dot, so prefixes
  work: `b.arp.lp`.
- Only in the song.

```
auto arp.lp    300 -> 3000 over 32
auto arp.lp    3000 -> 300 over 32
auto arp.q     0.7 -> 4 over 64
auto wind.hp   400 -> 900 over 32
auto hh.pan    0.5 -> -0.5 over 32
auto sea.vol   3 -> 0 over 32
auto pad.send  0.4 -> 1 over 16
```

### `lfo`

`lfo VOICE.PARAM DEPTH every N [sine|triangle|saw|square]`: moves a
parameter back and forth, in cycles of N steps, for the whole song. It
is the movement of sequencer music: a filter that opens and closes by
itself, a sound that moves from side to side, a pad chopped in rhythm.

- **Parameters.** The same as `auto`, with the same requirements: `lp`,
  `q` (the voice must have `lp`), `hp` (it must have `hp`), `vol`, `pan`,
  `send`, `vowel` (it must have `vowel`).
- **Depth.** For `lp` and `hp` it is in octaves, up to 10:
  `lfo arp.lp 1.5 every 32` moves the cutoff from 1.5 octaves below to
  1.5 octaves above its value. For the others it is in the unit of the
  parameter: `lfo hh.pan 0.6 every 16` goes from -0.6 to 0.6. The result
  stays within the limits of the parameter (`pan` between -1 and 1,
  `send` between 0 and 1, `vol` not below 0, `lp` and `hp` between 20 Hz
  and 20 kHz, vowels between u and i).
- **Cycle.** N pattern steps, that is eighths, as in `auto`: it follows
  the `tempo`. The cycle starts at the beginning of the song and does not
  restart with sections.
- **Shape.** `sine` if omitted; `triangle` rises and falls in straight
  lines; `saw` rises and drops at once; `square` jumps between the two
  extremes. The jumps of `saw` and `square` take 3 ms, so they do not
  click.
- **With `auto`.** The LFO moves around the current value: during a
  ramp, around the ramp.
- **Several lines.** One LFO per parameter: a new line on the same
  parameter replaces the previous one, and a `DEPTH` of 0 removes it
  (useful on a library voice). `voice ... like` copies the LFOs too.
- **Where.** In the song or in a library, like `fx` and `set`; never
  inside a `section` or an `instrument`.

```
lfo arp.lp      1.5 every 64            # the filter breathes over eight bars
lfo hh.pan      0.6 every 16 triangle   # the hi-hat comes and goes
lfo pad.vol     0.5 every 1 square      # pad chopped in eighths ("trance gate")
lfo choir.vowel 1 every 32              # the vowel sways
```

### `section` … `end`

`section NAME` opens a block of `track` and `auto` lines that start
together; `end` closes it. The indentation is only for reading.

- Only `track`, `auto`, macro calls that produce those lines, and `end`
  go inside.
- A section cannot be empty, and all its tracks must have the same
  length. The error message lists the lengths in eighths.
- Two sections with the same name are an error, and so is a section left
  open at the end of the file.
- A section alone does not play: it needs an `arrangement`. Defining
  sections without an arrangement is an error.
- Only in the song.

```
section intro
  track arp  a1*4
  auto  arp.lp 300 -> 1200 over 32
end
```

### `arrangement`

`arrangement section[*N]...`: the order in which the sections play, on a
single line. `*N` repeats a section.

- The sections must already be defined.
- A song uses either sections and an arrangement, or `track` and `auto`
  outside sections, never both.
- Only in the song.

```
arrangement  intro theme*2 bridge theme
```

## Reusable definitions

### `use`

`use PATH [as PREFIX]`: includes a file of definitions.

- **What can be included.** An included file can contain `voice`,
  `instrument`, `pattern`, `phrase`, `macro`, macro calls and other
  `use` lines. It cannot contain `title`, `tempo`, `track`, `auto`,
  `section` or `arrangement`.
- **Where it looks.** First next to the including file, then in the
  directories given with `-I`, in order, and last in the standard library
  (see [Standard library](#standard-library)). Without an extension,
  `.mus` is added; an absolute path is used as it is.
- **Prefix.** `PREFIX` (without dots) renames everything the file
  defines: `use drums as d` gives `d.kick`. Prefixes compose in nested
  includes (`a.b.name`).
- **Reads and cycles.** The same file with the same prefix is read only
  once. A circular include is an error and shows the chain.

```
use analog             # arp, bass, pad
use drums  as d        # d.kick, d.snare, d.hat, ...
use ../shared/mine     # a file of mine, next to the song
```

### Standard library

The `stdlib/` directory is built into the program: `use` finds it from
any directory, after the files next to the song and the `-I`
directories. A file with the same name next to the song wins.

| File | Contents |
|---|---|
| `bass` | voices: `sub`, `acid`, `fat`, `pluck`, `reese`, `pulse` |
| `leads` | voices: `sawlead`, `squarelead`, `solo`, `chip`, `flute`, `brass` |
| `pads` | voices: `warm`, `stringmachine`, `glass`, `choir`, `sweep`, `space` |
| `keys` | voices: `epiano`, `clav`, `harpsichord`, `vibes`, `marimba`, `musicbox` |
| `drums` | voices: `kick`, `snare`, `hat`, `openhat`, `clap`, `tom`, `rim`, `shaker`, `crash`, `boom`, `cowbell` |
| `analog` | voices: `arp`, `bass`, `pad` |
| `strings`, `organ`, `bells` | the instruments of the same name |
| `textures` | noise voices: `sea`, `wind`, `foam` |
| `voices` | `choir`, `robot` |
| `chords` | chords in C, one bar, with the same names as `c4'maj`: `maj`, `min`, `dim`, `aug`, `sus2`, `sus4`, `maj6`, `min6`, `dom7`, `maj7`, `min7`, `m7b5`, `dim7`, `add9`, `dom9`, `maj9`, `min9`, `power`; repeated `maj8`, `min8`, `maj-off`, `min-off` |
| `arps` | arpeggios and bass lines in C, one bar: `up-maj`, `up-min`, `down-maj`, `down-min`, `updown-maj`, `updown-min`, `alberti-maj`, `alberti-min`, `pulse`, `octaves`, `gallop`, `berlin`, `acid` |
| `beats` | one-bar beats in sixteenths, with `x`: `kick4`, `backbeat`, `hat8`, `hat16`, `offbeat`, `rest`, `house-kick`/`-clap`/`-hat`/`-shaker`, `motorik-`, `electro-`, `synthpop-`, `break-`, `half-` (`kick`, `snare`, `hat`), `fill-snare`, `fill-tom`, `crash1` |
| `vintage/808`, `vintage/909`, `vintage/drums80s` | drum machines modelled on the Roland TR-808, the TR-909 and the digital ones of the '80s (with the gated snare) |
| `vintage/monosynths` | `ladderbass`, `ladderlead` (Minimoog), `duolead` (ARP Odyssey), `screamer` (Korg MS-20), `bass101` (Roland SH-101), `acid303` (Roland TB-303) |
| `vintage/polysynths` | `poly5brass` (Prophet-5), `junopad` (Juno-60), `jupiterstrings` (Jupiter-8), `obbrass` (Oberheim OB-Xa), `cs80` (Yamaha CS-80), `fmpiano`, `fmbell`, `fmbass` (Yamaha DX7) |
| `vintage/la` | `lapad`, `labells`, `lapluck`, `lavoice`, `labass`: the "LA" synthesis of the Roland D-50 |
| `vintage/organs` | `jazz`, `fullorgan`, `mellow` (Hammond drawbars), `combo` (Farfisa, Vox) |
| `vintage/tape` | `tapeflute`, `tapestrings`, `tapecello`, `tapebrass`, `tapevibes`, `tapechoir`, `tapemalechoir` (Mellotron, with the wow and flutter of the tape) |
| `vintage/sampler80s` | `orchhit`, `choiraah`, `choirooh`, `breathflute`, `breath` (Fairlight, Emulator) |
| `vintage/sid` | `pulselead`, `slidelead`, `trilead`, `pulsebass`, `sawbass`, `chiparp`, `pwmpad`, `ringbell`, `chipkick`, `chipsnare`, `chiphat`, `droptom`, and the fast arpeggios of one beat `arp-maj`, `arp-min`, `arp-sus4`, `arp-dim`, `arp-7`, `arp-maj7`, `arp-m7`, `arp-oct` (Commodore 64 SID) |

- **Names.** In English or in electronic-music jargon. The voices in
  `vintage/` imitate well-known instruments: brand names stay in the
  comments ("modelled on"), the voice names are the jargon ones (`808`,
  `ladderbass`).
- **No samples.** Even the machines that played samples (Fairlight,
  LinnDrum, Mellotron, the attack of the D-50) are rebuilt from
  oscillators: the character is there, an exact copy is not.
- **Patterns.** Those in `chords`, `arps` and `beats` last one bar of 4/4
  and are written in C (root c4, bass lines in c2): transpose them with
  `(+N)`; for example `ch.min(-3)` is A minor.
- **Levels.** The voices are balanced against each other: they mix
  without touching `vol`.

```
use chords  as ch
use beats   as bt
use drums   as d
use pads    as pd

track pd.warm   ch.min(-3) ch.maj(+5) ch.maj ch.maj(-5)
track d.kick    bt.house-kick*4
```

### `instrument` … `end`

`instrument NAME` opens a sound made of several partials, then used like
a `voice` in `track`, `auto` and libraries. Lines of the block:

- **`partial WAVE [ratio R] [detune CENTS] [gain G] [decay SECONDS] [fm INDEX] [fmratio R] [fmdecay SECONDS]`**:
  at least one.
  - `WAVE` is periodic: `saw`, `sine`, `square` or `triangle`. Drums are
    not allowed.
  - `ratio` is the multiple of the note frequency, positive, 1 if
    omitted.
  - `detune` is the detuning in cents, negative too, 0 if omitted.
  - `gain` is the relative volume, positive, 1 if omitted. The gains are
    normalized to sum to 1.
  - `decay` is an exponential decay of the partial, in seconds, on top of
    the ADSR. If omitted, there is no decay.
  - Partials above Nyquist (22 kHz) are silent.
  - `fm` adds an FM modulator to the partial, like a pair of operators
    on a Yamaha DX7: a sine wave that shifts its phase. `INDEX` (from 0 to
    20) is how far it shifts it, in radians: 0 is the plain partial, 1–2
    makes it richer, above 5 it turns metallic.
  - `fmratio` is the frequency of the modulator as a multiple of the
    partial's (1 if omitted). Integer ratios give harmonic sounds,
    non-integer ones (3.5, 1.41) bells and metals.
  - `fmdecay` makes the index fall by a factor of e in that many seconds:
    the sound starts bright and softens, like DX7 electric pianos and
    basses. Without `fmdecay` the index stays fixed.
  - `fmratio` and `fmdecay` require `fm`.
- **The options of `voice`**: `adsr A D S R` required, then `lp`, `q`,
  `hp`, `vol`, `pan`, `send`, `glide`, `vowel`, `fenv`, `slope`, `pw`,
  `pwm`, `vibrato` optional, with the same rules as `voice`.
  - One or more per line (`hp 200  lp 4000 q 2`), each one once in the
    whole block.
  - They are checked against each other at the end of the block, so the
    order is free: `q`, `fenv` and `slope` require `lp`, written before or
    after; `pw` and `pwm` require a `square` partial.
- **`end`** closes the block.

Outside an `instrument`, the lines `partial`, `adsr`, `lp`, `q`, `hp`,
`vol`, `pan`, `send`, `glide`, `vowel`, `fenv`, `slope`, `pw`, `pwm` and
`vibrato` are an error. A block cannot open inside another, and a block
left open at the end of the file is an error.

```
instrument bell
  partial sine  ratio 1                 decay 2.0
  partial sine  ratio 2.76  gain 0.5    decay 0.8
  partial sine  ratio 5.40  gain 0.25   decay 0.3
  adsr 0.002 0 1 2.5
end

instrument strings
  partial saw  detune -8
  partial saw
  partial saw  detune 8
  adsr 0.4 0.3 0.8 0.8
  lp 2500
end
```

### `macro` … `end`

`macro NAME(par, ...)` opens a block of lines with parameters. The call
`NAME(arg, ...)` takes a whole line and expands the block in its place.

- **Definition.**
  - The name cannot be a keyword or contain `.` or spaces.
  - Parameters are made of letters, digits and `_`, with no repeats.
  - In the body, every `$par` must be a declared parameter. This is
    checked at definition time, and `$` in comments does not count.
  - The body can contain whole `section` and `instrument` blocks, but not
    another `macro`. It ends at the first `end` that does not close one of
    those blocks.
  - An empty body, a redefined macro or a macro left open at the end of
    the file are errors.
- **Call.**
  - Arguments are separated by commas, and the spaces around them are
    removed. An argument can contain spaces. Commas inside parentheses
    stay in the argument, as in `a1(+2,rev)`. An empty argument is an
    error, and the number of arguments must match the number of
    parameters.
  - Every `$par` is replaced by the text of its argument. The resulting
    lines are read as if they were written in place of the call, with the
    rules and names of that point: for example, a macro of `track` lines
    can be called inside a `section`.
  - A macro can call other macros already defined, but not itself, not
    even indirectly.
- **Libraries.** Macros can be defined in included files too. The `use`
  prefix applies to them as well (`b.chord(...)`), and a library calls its
  own macros without the prefix.

```
macro chord(name, r, t, f)
  pattern $name    $r $t $f $t  $r $t $f $t
  phrase  p-$name  $r+$t+$f:1!4
end

macro verse(name, a, b)
  section $name
    track arp  $a $b
    track pad  p-$a p-$b
  end
end

chord(am, a3, c4, e4)
chord(f, f3, a3, c4)
verse(v1, am, f)
verse(v2, f(+2), am)
```

### `end`

`end` closes the open `section`, `instrument` or `macro` block and takes
no arguments. An `end` with no open block is an error.

## Waveforms

| Wave | Kind | Sound |
|---|---|---|
| `saw` | periodic | Sawtooth: bright. Band-limited (PolyBLEP): clean on high notes too. |
| `sine` | periodic | A pure sine. |
| `square` | periodic | Square: hollow. Band-limited like `saw`; `pw` and `pwm` turn it into a pulse. |
| `triangle` | periodic | Triangle: soft. |
| `kick` | drum | A sine that falls two octaves. `x` = a1. |
| `snare` | drum | Tone plus noise. `x` = f#3. |
| `hihat` | drum | High-passed noise. `x` = a6. |
| `noise` | noise | White noise. Written like a drum (`x`), but the note does not matter: `hp` and `lp` give the colour, `auto` the movement. It cannot be a partial. |

There are no recorded samples. The noise uses the position of the note
as its seed: every hit is different, but the output stays deterministic.
A note in place of `x` tunes the drum: `kick` with `c2` plays a higher
kick.

## Command line

```
musikant [-I dir]... [-o song.wav|song.mid] song.mus
musikant play [--watch] [--tui] [--once] [--keys VOICE[,VOICE...]|all] [--gate S] [--midi DEVICE]
              [--midi-out DEVICE [--midi-delay MS]] song.mus
musikant voices song.mus
musikant version
musikant completion bash|zsh|fish|powershell
```

Flags of one letter take one dash (`-o`, `-I`), long flags two
(`--watch`). `musikant help COMMAND`, or `--help` after it, lists the
flags of a command. A song with a shebang line runs with the first form:
`#!/usr/bin/env -S musikant -o song.wav` writes the WAV.

- `-o FILE` (`--output`) writes a stereo WAV. Without `-o`, musikant writes raw PCM to
  stdout (int16 little-endian, 44100 Hz, stereo), and refuses to when
  stdout is a terminal. The sound comes out while it is computed, one
  block at a time: the player starts at once, even with a long song.
- `-o FILE.mid` (or `.midi`) writes the notes as a Standard MIDI File
  instead, to open in a sequencer, a notation program or a DAW:
  - Format 1, 480 ticks per quarter. The first track has the `title` as
    its name, the `copyright`, the `tempo` and a 4/4 time signature.
  - Then a track for each voice that plays, named after it, in the
    order of the names. A MIDI voice keeps its channel. The other voices
    with a pitch take the channels left, from 1 to 16 without 10, in
    turn, and start again when there are more voices than channels; the
    percussion voices (`kick`, `snare`, `hihat`, `noise`) all go on
    channel 10, the drums of General MIDI.
  - A voice with `gm` starts its track with that program change.
  - An `x` becomes the General MIDI drum of its sound: bass drum (36),
    snare (38), closed hi-hat (42), hand clap (39) for `noise`. A
    percussion note written with a pitch keeps its number. Each voice
    has its own track, so a sequencer can give it another drum.
  - The notes are the ones that sound: sections, arrangement, repeats,
    transforms and swing as in the audio. The velocity `!N` becomes
    N/9 of 127.
  - The sound is not in the file: no timbre (without `gm`, choose the
    instruments in the program that opens it), filters, effects,
    automations, pitch bends or glide. A note above g9, the highest of
    MIDI, is an error.
- `play` plays the song on stdout, as without a command; its flags add
  the loop, the screen and the keyboard.
- `play --watch` (`-w`) plays the song on stdout in a loop and reloads it when one of
  its files changes: the song, the libraries of `use`, the vocoder WAVs.
  - It restarts from the beginning of the section that was playing (in a
    song without sections, from the beginning), after a 10 ms fade.
  - A loop lasts exactly as long as the written song, to the sample, so
    the rhythm holds from one loop to the next. Releases, echoes and
    reverb that run past the end play over the start of the next loop.
  - A version with errors is reported on stderr, and the last good
    version keeps playing. If the song has errors from the start,
    musikant plays silence until it is fixed.
  - The file is checked about five times a second. Between saving and
    hearing it there is less than a second, depending on the player's
    buffer.
- `play --once`, with `--watch`, `--tui` or `--keys`, plays the song once
  instead of in a loop: at the end the tails ring out and musikant quits.
  The screen stays on the last section, which shows `then the end`. A
  section in a loop (space) still repeats until the loop is turned off.
  It is the way to record a video of the screen (`docs/demo/`).
- `play --tui` does what `--watch` does and shows what is playing in the
  terminal. It needs a terminal both for the keyboard (Ctrl+C quits) and
  for stderr, where the screen is drawn: stdout stays for the audio.
  - At the top: the version of musikant, title, tempo, position in the
    loop, the current and the next section, and the arrangement with the
    part that is playing. The position is also given as bar and beat,
    from the start of the song and of the section: `bar 21.3` is the
    third beat of bar 21, counted in 4/4 like the bar lines of phrases.
    A progress bar follows when the terminal is wide enough.
  - The level: the peak of the sound in dB (the bar goes from -48 to
    0 dB and falls 20 dB per second, as on mixers), a red `CLIP` for two
    seconds when the sum goes beyond 16 bits and gets clipped, and
    `cpu`: computing time relative to playing time. From 80% it is red;
    above 100% the computation cannot keep up and the player drops out.
  - Below, one line per track: a light, `●` when the step playing has
    notes and `·` on a rest, the voice, its patterns and phrases with
    the playing one highlighted, and the steps of that one with the
    playing step highlighted. The notes are the ones that play, after
    transforms: `theme(+12)` shows the notes an octave up. The tracks take
    up to a third of the screen (at least eight lines); when they do not
    all fit, the list follows the track chosen with Tab and counts the
    hidden ones above and below.
  - The screen follows what you hear, not what musikant has already
    computed; it runs ahead only by the player's buffer, small with
    `-B 50000`.
  - In the middle, the song file. The playing section is highlighted:
    the `section` … `end` block or, for a section made by a macro, the
    line of the call whose first argument is the section name
    (`verse(intro, ...)`).
  - With `--keys`: the voice, the octave, the gate and the keyboard.
  - When a save has errors, the middle shows the file as saved, with the
    error line in red and in view (if the error is in the song and not in
    a file it uses).
  - At the bottom, the latest messages: reloads, and errors with file and
    line. On exit, the last ones stay in the terminal.
  - With `--tui` and with `--keys`, the keyboard also controls the loop, in
    a song with sections. The left and right arrows jump to the start of
    the section before or after the one you hear (wrapping around the
    arrangement), with the same 10 ms fade as a reload. Space loops the
    section you hear until you press it again; the position line shows
    `loop` in place of the next section. The loop follows jumps and
    reloads. At the end of each loop, the notes already started play to
    the end, with the effect tails, but the next section does not start.
  - `-` and `+` (or `=`) change the speed: 100%, 75% or 50% of the
    `tempo` written, to hear a fast passage slowly. The notes keep their
    pitch, and the echoes and LFOs slow down with the song; the reverb
    and the vocoder recording do not. The song plays again from the
    start of the section heard, and the position line shows the tempo
    that plays, the speed, and bars and beats of the slower song. The
    speed holds across reloads. It also works in a song without
    sections, from the beginning.
  - Home goes back to the start of the section heard (of the song,
    without sections). End pauses: the song fades out in 10 ms and stands
    still, the position line shows `paused`, and the keys of `--keys` still
    play, to find a note by ear. End again goes on from the same point,
    fading in. A jump, a change of speed, Home or a reload plays again.
  - `k` turns the metronome on or off: a click on every beat of the tempo
    that plays, higher on the first beat of each bar of 4/4, counted from
    the start of the song like the bars of the position line, which shows
    `click` while it is on. It is not part of the song: no `-o`, no mixer.
  - `?` or F1 shows the keys in place of the song, and again shows the
    song. Without `--keys`, `h` does the same; with `--keys` it is a note.
  - The mixer: Tab and Shift+Tab choose a track of the section you hear
    (marked with `▸`), Enter mutes or unmutes it (`M`), Backspace solos it
    or takes it out of solo (`S`). Several tracks can be soloed together,
    and then the others are silent. Silenced tracks are grey. Muting
    applies to the voice, with its echoes and its reverb send (the tail
    already in the room finishes), and fades in 5 ms; it holds in the
    other sections, in the next loops and after a reload. The keyboard
    voice cannot be silenced.
  - On Windows it needs a terminal that reads ANSI sequences, such as
    Windows Terminal or the console of Windows 10 and later.
- `--keys VOICE` (`-k`) does what `--watch` does, and also plays VOICE
  from the computer keyboard, over the song. It needs a terminal: keys
  are read as soon as they are pressed, without Enter.
  - The layout is the tracker one: the row `z s x d c v g b h n j m , l .`
    starts at c3, the row `q 2 w 3 e r 5 t 6 y 7 u i 9 o 0 p` at c4.
  - The up and down arrows move both rows by an octave. Page Up and Page
    Down give the keys the voice before or after theirs, among all the
    voices of the song in the order of `musikant voices`.
  - `--keys all` starts from the first voice of the song: no need to know
    the names. A voice called `all` is then reached with Page Down.
  - The other keys
    that are not notes (arrows, space, Home, End, `-`, `+`, `k`, `?`, F1,
    Tab, Enter, Backspace) do what they do with `--tui`. Ctrl+C quits.
  - The terminal does not report when a key is released: every note
    lasts `--gate` seconds (0.3 if omitted), and a held key repeats the
    note. A voice with `glide` joins overlapping notes.
  - VOICE is a voice of the song, with its filters, effects and reverb;
    it can play in the tracks too. The file can hold only voices, without
    tracks: then musikant plays silence and the keys.
  - Keys play at velocity 0.8.
  - `*` records what the keys play, from the PC and from MIDI, on every
    voice; `*` again ends the take and appends it to `song.takes.mus`,
    beside the song, as phrases to copy or to `use`:

    ```
    # take 2, 2026-12-12 20:31: from bar 5 at tempo 135
    # track lead take2
    phrase take2  r:4 c4:8 d4 g4 c4:4.~ | c4:8 r r:4 r:2 |
    ```

    Times are rounded to sixteenths, in bars of 4/4 counted from the
    start of the song, as the metronome and the screen count them: turn
    on the metronome (`k`) to play in time. The take starts at the first
    bar with a note and ends at the end of the last one; a note across a
    bar line is tied, rests fill up to the beat, and a duration is
    written only when it changes. Notes that start together are a
    chord; a note ends where the next one of its voice starts. A
    percussion voice (`kick`, `snare`, `hihat`, `noise`) is written with
    `x`, whatever key played it, as on a drum machine: tap a rhythm on
    any key. Played
    slower (`-`), the take is written at the tempo of the song. With
    more voices there is a phrase for each (`take2-bass`, `take2-lead`),
    all over the same bars. The keys of the PC give notes of `--gate`
    seconds, a MIDI keyboard the time the keys are held. Velocities are
    not written. Jumping, pausing, changing speed, going back with Home,
    a reload and Ctrl+C end the take. With `--tui` a red `REC` shows it
    is recording.
  - With `--tui` the keyboard is on screen and the keys that play light
    up. To the right of the song, when there is room, the voices the
    keys can play, numbered as their programs: the one of the keys (and
    of MIDI channel 1) in reverse, the other MIDI channels played beside
    their voice (`ch 2`). The cover, if any, goes under it when it fits.
  - Latency: musikant stays 23 ms ahead of the clock; the rest is the
    player's buffer, which should be small: `aplay -B 50000` (50 ms). If
    you hear dropouts, make the buffer larger.
- `--midi DEVICE`, with `--keys`, also plays the voice from a MIDI
  keyboard, real or virtual. A MIDI keyboard reports when a key is
  released, so a note lasts as long as its key is held (at most 60 s),
  and its velocity (1 to 127) sets how loud it plays, up to 0.8.
  - With one voice, `--keys lead`, every channel plays it. With a list,
    `--keys lead,bass,pad`, MIDI channel 1 plays the first voice, channel
    2 the second and so on; the computer keyboard plays the voice of
    channel 1, and channels past the list are silent: the first note on
    one of them says so among the messages. A keyboard with a
    split, or two keyboards on two channels, plays two voices at once.
  - Without `--keys`, or with `--keys all`, channel N starts with voice N
    of `musikant voices`, the one program N would give it.
  - A program change on a channel gives it another voice: program N is
    the voice numbered N by `musikant voices`, among all the voices of the
    song (programs are counted from 1, as keyboards show them). A note
    held while the program changes ends with the voice it started with.
    Page Up and Page Down change the voice of channel 1 as well.
    `--tui` shows the voices of the channels played, besides channel 1.
  - Other messages (controllers, pitch bend, pressure) are ignored.
  - DEVICE is a file of raw MIDI bytes. On Linux it is the ALSA raw MIDI
    device of the keyboard, such as `/dev/snd/midiC1D0`. For a virtual
    keyboard, such as VMPK, load the `snd-virmidi` module, which makes
    virtual MIDI ports as files, and join the keyboard to one of them
    with `aconnect`:

    ```
    sudo modprobe snd-virmidi
    aconnect -l                       # find VMPK and the VirMIDI port
    aconnect VMPK:0 VirMIDI:0         # names, or the numbers it lists
    musikant play --tui --keys lead --midi /dev/snd/midiC1D0 song.mus | aplay ...
    ```

  - Windows and macOS have no such files yet: there `--midi` is not
    available.
- `--midi-out DEVICE` sends the MIDI voices of the song (`voice NAME midi
  CHANNEL`) to an instrument outside, with or without `--watch`:
  - Each note leaves when its sound would be heard: musikant writes the
    sound ahead of the player and keeps the notes waiting for their time.
    It counts on the buffer of `aplay -B 50000` (50 ms). With another
    player, or an instrument slow to answer, move them with
    `--midi-delay MS`: later if they come before the sound, earlier
    (negative) if after.
  - At the start, and when the song is reloaded, every channel of a voice
    with `gm` gets its program change.
  - Jumps, pauses, mutes, a reload and the end of a round end the notes
    sounding; at the end, and on Ctrl+C, every channel played gets All
    Notes Off (controller 123).
  - The keys (`--keys`, `--midi`) play a MIDI voice outside too: from
    the MIDI keyboard with its velocity, from the computer keyboard for
    `--gate` seconds. A take records them as the others.
  - DEVICE is a raw MIDI device, as for `--midi`. To play into a synth,
    a DAW or VMPK on Linux, join a VirMIDI port to it with `aconnect`:

    ```
    sudo modprobe snd-virmidi
    fluidsynth -a pulseaudio -m alsa_seq /usr/share/soundfonts/default.sf2 &   # or LMMS, VMPK...
    aconnect -l                       # find VirMIDI and the synth
    aconnect 20:0 128:0               # VirMIDI 1-0 to the synth: the numbers it lists
    musikant play --midi-out /dev/snd/midiC1D0 song.mus | aplay ... -B 50000
    ```

    A port joined both ways makes a loop: do not join the synth back to
    the port of `--midi`.
- `-I DIR` (`--include`) adds a directory where `use` looks for files,
  for every command. It can be repeated.
- `musikant voices song.mus` lists the voices the song can play, its own
  and those of the files it uses, one per line, in alphabetical order:
  the number of the program that chooses it with `--midi`, the waveform,
  the number of partials or the MIDI channel (with `mono` for a voice
  with `glide`, its `gm` and its effects), whether a track plays it, the file and line where it is
  defined, and the first sentence of its comment. The comment is the one
  at the end of the line, or else the comment lines just above it,
  without blank lines in between; lines starting with `---` are headings
  and are left out. On a terminal the comment is cut to its width.
- `musikant version`, or `musikant --version`, prints the version. It is
  a semantic version that Go stamps into the binary. `go install …@v1.2.0` gives `v1.2.0`. A
  build in a git checkout (`go build`, `go install`, `make`) gives the
  tag of the commit, such as `v1.2.0`, or after it a pseudo-version such
  as `v1.2.1-0.20261211002819-d175a33ccee3`, with `+dirty` when there are
  uncommitted changes. Without git it is `dev`.
- `musikant completion SHELL` prints the completion script of bash, zsh,
  fish or PowerShell: commands, flags, `.mus` files, and the voices of
  the song after `--keys` (also after a comma, `--keys lead,`), with their comment where the shell shows it.
  For bash:
  `musikant completion bash > ~/.local/share/bash-completion/completions/musikant`.

```
musikant song.mus | aplay -f S16_LE -r 44100 -c 2
musikant -I sounds -o song.wav song.mus
musikant -o song.mid song.mus
musikant play --watch song.mus | aplay -f S16_LE -r 44100 -c 2
musikant play --keys lead song.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
musikant play --tui --keys lead song.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
musikant play --keys lead --midi /dev/snd/midiC1D0 song.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
musikant play --keys bass,lead --midi /dev/snd/midiC1D0 song.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
musikant play --tui --midi /dev/snd/midiC1D0 song.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
musikant play --watch --midi-out /dev/snd/midiC1D0 song.mus | aplay -f S16_LE -r 44100 -c 2 -B 50000
```

The player is an external program, so musikant works on any system:

| System | Player | Command |
|---|---|---|
| Linux | `aplay` (ALSA, usually installed) | `musikant song.mus \| aplay -f S16_LE -r 44100 -c 2` |
| Linux, macOS, Windows | `play` from [SoX](https://sox.sourceforge.net) | `musikant song.mus \| play -t raw -r 44100 -e signed -b 16 -c 2 -` |

On Windows, use the pipe from the Command Prompt (`cmd`): older versions
of PowerShell turn the bytes into text. With `-o`, any WAV player will
do.

## Planned, not implemented yet

The parser does not accept any of the following today: using them gives
an error. The syntax of each one is settled when it is implemented, so
there are no examples here.

- **Built-in audio output**, as an alternative to the pipe to an external
  player. It will be part of the command line too.
