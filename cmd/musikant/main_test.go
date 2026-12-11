package main

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/giterlizzi/musikant/internal/synth"
	"github.com/giterlizzi/musikant/stdlib"
)

// Every example must parse, make sound and never clip in the mix.
func TestExamples(t *testing.T) {
	files, err := filepath.Glob("../../examples/*.mus")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no examples found")
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			samples, err := render(path, nil)
			if err != nil {
				t.Fatal(err)
			}
			peak := 0
			for i, s := range samples {
				if s == math.MaxInt16 || s == -math.MaxInt16 {
					t.Fatalf("sample %d clips", i)
				}
				peak = max(peak, abs(int(s)))
			}
			if peak == 0 {
				t.Error("silence")
			}
		})
	}
}

// Every file of the standard library loads, and every voice in it makes
// sound without clipping.
func TestLibraries(t *testing.T) {
	files := stdlib.Files()
	if len(files) == 0 {
		t.Fatal("no libraries")
	}
	for _, name := range files {
		t.Run(name, func(t *testing.T) {
			s, err := load(stdlib.Dir+"/"+name, nil)
			if err != nil {
				t.Fatal(err)
			}
			// The patterns of chords, arps and beats last a bar of 4/4.
			if slices.Contains([]string{"chords.mus", "arps.mus", "beats.mus"}, name) {
				for p, steps := range s.Patterns {
					ticks := 0
					for _, st := range steps {
						ticks += st.Ticks
					}
					if ticks != 192 {
						t.Errorf("pattern %s lasts %d ticks, not a bar (192)", p, ticks)
					}
				}
				if len(s.Patterns) == 0 {
					t.Error("no patterns")
				}
			}
			for name, v := range s.SynthVoices() {
				note := 60
				if v.Partials == nil && synth.IsDrum(v.Wave) {
					note = synth.Hit
				}
				events := []synth.Event{{Note: note, Dur: 0.5, Velocity: 1, Voice: name}}
				samples, err := synth.Render(events, map[string]synth.Voice{name: v}, s.Room(), sampleRate)
				if err != nil {
					t.Fatal(err)
				}
				peak := 0
				for _, x := range samples {
					peak = max(peak, abs(int(x)))
				}
				if peak == 0 || peak >= math.MaxInt16 {
					t.Errorf("%s: peak %d", name, peak)
				}
			}
		})
	}
}

// "use" finds the standard library with no -I; a file next to the song
// comes first.
func TestUseStandardLibrary(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "song.mus")
	write := func(path, text string) {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(song, "use drums  as d\nuse beats  as bt\nuse chords\nuse pads\n"+
		"track d.kick bt.house-kick\ntrack warm maj(+2)\n")
	s, err := load(song, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Voices["d.kick"]; !ok {
		t.Errorf("no d.kick: %v", s.Voices)
	}
	if want := filepath.Join(stdlib.Dir, "drums.mus"); !slices.Contains(s.Files, want) {
		t.Errorf("files %v, want %s among them", s.Files, want)
	}

	write(filepath.Join(dir, "drums.mus"), "voice kick kick adsr 0 0.5 0 0.5\n")
	if s, err = load(song, nil); err != nil {
		t.Fatal(err)
	}
	if s.Voices["d.kick"].Decay != 0.5 {
		t.Error("the drums.mus next to the song does not come first")
	}
	if _, ok := s.Voices["d.snare"]; ok {
		t.Error("the standard drums were read too")
	}
}
