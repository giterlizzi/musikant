package app

import (
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/giterlizzi/musikant/internal/score"
	"github.com/giterlizzi/musikant/internal/smf"
	"github.com/giterlizzi/musikant/internal/synth"
)

// A song becomes a MIDI file to open in a sequencer, a notation program
// or a DAW: the notes of each voice on a track of their own, with the
// velocities, the swing and the arrangement as they sound. The sound
// itself stays behind: timbres, filters, effects, automations and bends.

// gmDrums are the drums of General MIDI that the hits of the percussion
// sounds become, on channel 10: x plays them, a note keeps its number.
var gmDrums = map[string]int{
	"kick":  36, // bass drum 1
	"snare": 38, // acoustic snare
	"hihat": 42, // closed hi-hat
	"noise": 39, // hand clap
}

// drumChannel is channel 10 of General MIDI, counted from 0.
const drumChannel = 9

// isMIDIFile tells whether -o asks for a MIDI file: .mid or .midi.
func isMIDIFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".mid" || ext == ".midi"
}

// midiSong makes a song a MIDI file: a track per voice that plays, in
// the order of their names. The voices with a pitch take the channels in
// turn, round them past the fifteenth; the drums are all on channel 10.
func midiSong(s *score.Score) smf.Song {
	byVoice := map[string][]synth.Event{}
	for _, e := range s.Events() {
		byVoice[e.Voice] = append(byVoice[e.Voice], e)
	}
	tick := func(seconds float64) int { return int(math.Round(seconds * s.Tempo / 60 * smf.PPQ)) }
	voices := s.SynthVoices()
	song := smf.Song{Title: s.Title, Copyright: s.Copyright, Tempo: s.Tempo}
	pitched := 0
	for _, name := range slices.Sorted(maps.Keys(byVoice)) {
		v := voices[name]
		drum := len(v.Partials) == 0 && synth.IsDrum(v.Wave)
		t := smf.Track{Name: name, Channel: drumChannel}
		if !drum {
			t.Channel = pitched % 15
			if t.Channel >= drumChannel {
				t.Channel++
			}
			pitched++
		}
		for _, e := range byVoice[name] {
			key := e.Note
			if key == synth.Hit {
				key = gmDrums[v.Wave]
			}
			t.Notes = append(t.Notes, smf.Note{Key: key, Velocity: int(math.Round(e.Velocity * 127)),
				Start: tick(e.Start), End: tick(e.Start + e.Dur)})
		}
		song.Tracks = append(song.Tracks, t)
	}
	return song
}

// writeMIDI writes a song as a MIDI file.
func writeMIDI(in, path string, libDirs []string) error {
	s, err := load(in, libDirs)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := smf.Write(f, midiSong(s)); err != nil {
		return err
	}
	return f.Close()
}
