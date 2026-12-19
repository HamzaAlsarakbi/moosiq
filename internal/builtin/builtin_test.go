package builtin_test

import (
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strings"
	"testing"

	"git.sarakbi-group.com/hamza/moosiq/internal/builtin"
	"git.sarakbi-group.com/hamza/moosiq/internal/store"
)

var validSpellingRe = regexp.MustCompile(`^[A-G](#{1,2}|b{1,2})?[0-8]$`)

func TestLoadBuiltinsIncludesPianoAndOudRepertoire(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load failed: %v", err)
	}
	if len(entries) != 15 {
		t.Fatalf("expected 15 built-in songs (5 piano + 10 oud), got %d", len(entries))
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

	if pianoCount != 5 {
		t.Fatalf("expected 5 piano built-ins, got %d", pianoCount)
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

func TestLoadIncludesMerryGoRoundOfLife(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load: %v", err)
	}

	var found *builtin.Entry
	for i := range entries {
		if entries[i].Song.Slug == "merry-go-round-of-life" {
			found = &entries[i]
			break
		}
	}
	if found == nil {
		t.Fatal("expected merry-go-round-of-life in builtin.Load()")
	}

	s := found.Song
	if s.TimeSig != "3/4" {
		t.Errorf("timeSig = %q, want 3/4", s.TimeSig)
	}
	if s.VFKey != "Gm" {
		t.Errorf("vfKey = %q, want Gm", s.VFKey)
	}
	if s.KeySig != "G minor" {
		t.Errorf("keySig = %q, want G minor", s.KeySig)
	}
	if s.Instrument != "piano" {
		t.Errorf("instrument = %q, want piano", s.Instrument)
	}
	if len(s.TempoMap) == 0 {
		t.Error("expected non-empty tempoMap")
	}
	if len(s.Dynamics) == 0 {
		t.Error("expected non-empty dynamics")
	}
	if len(s.Chords) == 0 {
		t.Error("expected non-empty chords")
	}
	if len(s.Pedals) == 0 {
		t.Error("expected non-empty pedals")
	}
	if len(s.Notes) == 0 {
		t.Fatal("expected non-empty notes")
	}

	maxBeat := float64(s.Bars * 3)
	for i, n := range s.Notes {
		if len(n) != 6 {
			t.Fatalf("note %d has %d fields, want 6", i, len(n))
		}
		start, ok := n[0].(float64)
		if !ok || start < 0 || start >= maxBeat {
			t.Fatalf("note %d start = %v, want [0, %v)", i, n[0], maxBeat)
		}
		dur, ok := n[1].(float64)
		if !ok || dur <= 0 {
			t.Fatalf("note %d dur = %v, want > 0", i, n[1])
		}
		midi, ok := n[2].(float64)
		if !ok || midi < 21 || midi > 108 {
			t.Fatalf("note %d midi = %v, want 21..108", i, n[2])
		}
		hand, ok := n[3].(float64)
		if !ok || (hand != 0 && hand != 1) {
			t.Fatalf("note %d hand = %v, want 0 or 1", i, n[3])
		}
		vel, ok := n[4].(float64)
		if !ok || vel < 1 || vel > 127 {
			t.Fatalf("note %d vel = %v, want 1..127", i, n[4])
		}
		sp, ok := n[5].(string)
		if !ok || !validSpellingRe.MatchString(sp) {
			t.Fatalf("note %d spelling = %v, want explicit pitch spelling", i, n[5])
		}
	}

	if _, err := store.ValidateSong(found.Raw); err != nil {
		t.Fatalf("ValidateSong(merry-go-round-of-life): %v", err)
	}
}

func TestValidateSongTimeSig(t *testing.T) {
	makePayload := func(timeSig string) []byte {
		m := map[string]any{
			"slug":       "test-waltz",
			"title":      "Test Waltz",
			"artist":     "Composer",
			"folder":     "Classical",
			"instrument": "piano",
			"source":     "Test",
			"keySig":     "G minor",
			"vfKey":      "Gm",
			"bpm":        120,
			"bars":       4,
			"notes":      [][]any{{0, 1, 67, 1, 88, "G4"}},
		}
		if timeSig != "" {
			m["timeSig"] = timeSig
		}
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}

	for _, valid := range []string{"", "4/4", "3/4", "6/8", "2/2", "10/8", "12/8"} {
		if _, err := store.ValidateSong(makePayload(valid)); err != nil {
			t.Errorf("ValidateSong(%q) unexpected error: %v", valid, err)
		}
	}

	for _, invalid := range []string{"0/4", "13/4", "3/5", "3/16", "invalid", "3/4/4", "-3/4"} {
		_, err := store.ValidateSong(makePayload(invalid))
		if !errors.Is(err, store.ErrInvalid) {
			t.Errorf("ValidateSong(%q) error = %v, want ErrInvalid", invalid, err)
		}
	}
}
