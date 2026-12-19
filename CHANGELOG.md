# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.3.0] - 2026-12-19

### Added

- `play --keys VOICE --midi DEVICE` also plays the voice from a MIDI
  keyboard, real or virtual (Linux: the ALSA raw MIDI device, such as
  `/dev/snd/midiC1D0`). Notes last as long as the keys are held and
  follow their velocity.
- `musikant voices song.mus` lists the voices a song can play, with the
  libraries it uses: sound, whether a track plays them, where they are
  defined and the first sentence of their comment. Completion of `--keys`
  shows the same comment next to each voice.
- `--keys` takes a list of voices, `--keys bass,lead`: with `--midi`
  each MIDI channel plays one, and a program change gives a channel any
  voice of the song, numbered as `musikant voices` lists them. `--keys
  all`, or `--midi` without `--keys`, readies every voice of the song;
  Page Up and Page Down change the voice of the computer keyboard, and
  `--tui` lists the voices on the right, with the one playing marked.
- `*`, with `--keys` or `--midi`, records what you play and writes it as
  phrases in `song.takes.mus`: sixteenths, rests, ties and bar lines, at
  the tempo of the song even when played slower.
- `-o song.mid` writes the notes of the song as a Standard MIDI File: a
  track per voice, the drums on channel 10 as General MIDI drums.
- `vintage/sid`, voices modelled on the sound chip of the Commodore 64:
  pulse leads with a moving width, triangle, filtered basses, noise drums,
  falling toms, and one-beat arpeggio patterns that play a chord with one
  voice. Two original examples use them, `raster-time` and `title-screen`.
- `voice NAME midi CHANNEL [gm PROGRAM]` is a voice played by an
  instrument outside. `play --midi-out DEVICE` sends it the notes in time
  with the sound (`--midi-delay` moves them), with the keys that play it,
  and silences the channels on jumps, pauses and at the end.
- `vintage/tape` has a cello, brass, vibes and a male choir, and every
  tape voice wavers with flutter as well as wow.
- A take of a percussion voice is written with `x`, whatever key played
  it: a rhythm tapped on the keys becomes a drum pattern.
- `gm PROGRAM` on any voice: the General MIDI program of its track in a
  MIDI file, and of its channel with `--midi-out`.
- `play --once` plays the song once with `--tui`, `--keys` or `--watch`,
  then quits after the tails: for a video of the screen.
- Ready-made binaries for Linux, macOS and Windows (amd64 and arm64) on
  the GitHub releases page, built with GoReleaser when a tag is pushed.

### Fixed

- `--tui` showed the end of the song for a moment at the start, before
  the first sound was heard.

## [0.2.1] - 2026-12-12

### Fixed

- `go install github.com/giterlizzi/musikant@latest` installs musikant: the
  command is now at the root of the module, its code in `internal/app`.

## [0.2.0] - 2026-12-12

### Added

- Commands: `play [--watch] [--tui] [--keys VOICE [--gate S]]` for the
  loop, the screen and the keyboard, `version`, and `completion` for bash,
  zsh, fish and PowerShell, which also completes the voices of the song
  after `--keys`.
- `musikant` without arguments lists the commands.

### Changed

- Without a command, musikant plays a song on stdout or writes it to a WAV
  with `-o`, as before, so shebang lines keep working. The modes that were
  flags are now flags of `play`, with two dashes: `-watch`, `-tui`, `-keys`
  and `-gate` become `play --watch`, `play --tui`, `play --keys` and
  `play --gate`; `-version` becomes `musikant version` or `--version`.

### Fixed

- With the loop on, jumping to a section whose start falls just after a
  frame (at 116 BPM, for example) no longer loops the section before it.

## [0.1.0] - 2026-12-11

### Added

- The musikscript format: voices, patterns, phrases with durations and
  bar checks, tracks, sections and arrangement, macros, includes with
  prefixes, chords by name, transforms, swing, automation and LFOs, song
  metadata and cover.
- Synthesis without samples: band-limited oscillators, multi-partial
  instruments with two-operator FM, resonant filters (12 and 24 dB),
  filter envelope, formant filter, vocoder, glide and pitch bend, echo,
  chorus, phaser and a shared reverb.
- A standard library of voices, instruments and one-bar patterns, built
  into the binary.
- Real time: the sound comes out while it is computed; `-watch` reloads
  the song while it plays, `-keys` plays a voice from the computer
  keyboard, `-tui` shows the song, the sections, the tracks and the level,
  with sections, loop, pause, speed, metronome and mixer on the keyboard.

[Unreleased]: https://github.com/giterlizzi/musikant/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/giterlizzi/musikant/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/giterlizzi/musikant/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/giterlizzi/musikant/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/giterlizzi/musikant/releases/tag/v0.1.0
