package builtin_test

import (
	"math"
	"strings"
	"testing"

	"git.sarakbi-group.com/hamza/moosiq/internal/builtin"
	"git.sarakbi-group.com/hamza/moosiq/internal/store"
)

func TestLoadBuiltinsIncludesPianoAndOudRepertoire(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load failed: %v", err)
	}
	if len(entries) != 14 {
		t.Fatalf("expected 14 built-in songs (4 piano + 10 oud), got %d", len(entries))
	}

	pianoCount := 0
	oudCount := 0
	bySlug := map[string]builtin.Entry{}
	for _, e := range entries {
		validated, err := store.ValidateSong(e.Raw)
		if err != nil {
			t.Fatalf("builtin %s failed ValidateSong: %v", e.Song.Slug, err)
		}
		if len(validated.Notes) == 0 {
			t.Fatalf("builtin %s has no notes", e.Song.Slug)
		}
		bySlug[e.Song.Slug] = e
		switch e.Song.Instrument {
		case "piano":
			pianoCount++
		case "oud":
			oudCount++
			if e.Song.TimeSig == "" {
				t.Fatalf("oud builtin %s missing timeSig", e.Song.Slug)
			}
			if e.Song.Maqam == "" {
				t.Fatalf("oud builtin %s missing maqam", e.Song.Slug)
			}
			for i, tuple := range e.Song.Notes {
				if len(tuple) < 6 {
					t.Fatalf("oud builtin %s note %d has %d elements, want >= 6", e.Song.Slug, i, len(tuple))
				}
				midi, ok := tuple[2].(float64)
				if !ok {
					t.Fatalf("oud builtin %s note %d midi is not numeric: %#v", e.Song.Slug, i, tuple[2])
				}
				if midi < 36 || midi > 72 {
					t.Fatalf("oud builtin %s note %d midi %.2f outside Arabic oud range [36, 72]", e.Song.Slug, i, midi)
				}
				if math.Abs(midi*2-math.Round(midi*2)) > 1e-6 {
					t.Fatalf("oud builtin %s note %d midi %.3f not quantized to 0.5 semitone steps", e.Song.Slug, i, midi)
				}
			}
		default:
			t.Fatalf("builtin %s has unexpected instrument %q", e.Song.Slug, e.Song.Instrument)
		}
	}

	if pianoCount != 4 {
		t.Fatalf("expected 4 piano built-ins, got %d", pianoCount)
	}
	if oudCount != 10 {
		t.Fatalf("expected 10 oud built-ins, got %d", oudCount)
	}

	// Verify quarter-tone maqam songs actually contain fractional .5 MIDI values and d/+ spellings.
	quarterSlugs := []string{"al-rozana", "maqam-bayati-drill", "maqam-rast-drill", "maqam-sikah-drill"}
	for _, slug := range quarterSlugs {
		e, ok := bySlug[slug]
		if !ok {
			t.Fatalf("missing expected oud built-in %s", slug)
		}
		hasQuarterMidi := false
		hasQuarterSpelling := false
		for _, tuple := range e.Song.Notes {
			midi, _ := tuple[2].(float64)
			if math.Abs(midi-math.Floor(midi)-0.5) < 1e-6 {
				hasQuarterMidi = true
			}
			sp, _ := tuple[5].(string)
			if strings.Contains(sp, "d") || strings.Contains(sp, "+") {
				hasQuarterSpelling = true
			}
		}
		if !hasQuarterMidi || !hasQuarterSpelling {
			t.Fatalf("quarter-tone song %s must contain .5 MIDI and d/+ spellings (midi=%v, sp=%v)", slug, hasQuarterMidi, hasQuarterSpelling)
		}
	}
}
