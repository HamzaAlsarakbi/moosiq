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
	if len(entries) != 39 {
		t.Fatalf("expected 39 built-in songs (29 piano + 10 oud), got %d", len(entries))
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

	if pianoCount != 29 {
		t.Fatalf("expected 29 piano built-ins, got %d", pianoCount)
	}
	if oudCount != 10 {
		t.Fatalf("expected 10 oud built-ins, got %d", oudCount)
	}

	pianoCourseSlugs := []string{
		"piano-five-finger-c",
		"piano-finger-independence",
		"piano-thumb-under-crossing",
		"piano-c-major-scale-arp",
		"piano-g-major-scale-arp",
		"piano-a-d-minor-scales",
		"piano-triads-inversions-c",
		"piano-voice-leading-cadences",
		"piano-broken-chord-accompaniment",
		"piano-rhythm-subdivisions",
		"piano-hand-independence-ostinato",
		"piano-two-hand-coordination-etude",
	}
	validVFKeys := map[string]bool{
		"C": true, "G": true, "D": true, "A": true, "E": true,
		"F": true, "Bb": true, "Eb": true,
		"Am": true, "Em": true, "Bm": true, "F#m": true, "C#m": true,
		"Dm": true, "Gm": true, "Cm": true,
	}
	timeSigBeats := map[string]float64{
		"4/4": 4,
		"3/4": 3,
		"2/4": 2,
	}
	slugIdx := map[string]int{}
	for idx, e := range entries {
		slugIdx[e.Song.Slug] = idx
	}
	prevIdx := -1
	for _, slug := range pianoCourseSlugs {
		e, ok := bySlug[slug]
		if !ok {
			t.Fatalf("missing expected piano course built-in %s", slug)
		}
		if slugIdx[slug] <= prevIdx {
			t.Fatalf("piano course built-in %s out of deterministic order (idx=%d <= prev=%d)", slug, slugIdx[slug], prevIdx)
		}
		prevIdx = slugIdx[slug]
		if e.Song.Instrument != "piano" {
			t.Fatalf("piano course %s has instrument %q, want piano", slug, e.Song.Instrument)
		}
		if e.Song.Folder != "Piano Courses" {
			t.Fatalf("piano course %s has folder %q, want %q", slug, e.Song.Folder, "Piano Courses")
		}
		if !validVFKeys[e.Song.VFKey] {
			t.Fatalf("piano course %s has invalid vfKey %q", slug, e.Song.VFKey)
		}
		bpb, ok := timeSigBeats[e.Song.TimeSig]
		if !ok {
			t.Fatalf("piano course %s has unexpected timeSig %q", slug, e.Song.TimeSig)
		}
		totalBeats := float64(e.Song.Bars) * bpb
		hasLH, hasRH := false, false
		for i, tuple := range e.Song.Notes {
			if len(tuple) < 6 {
				t.Fatalf("piano course %s note %d has %d elements, want >= 6", slug, i, len(tuple))
			}
			start, okS := tuple[0].(float64)
			dur, okD := tuple[1].(float64)
			midi, okM := tuple[2].(float64)
			hand, okH := tuple[3].(float64)
			sp, okSp := tuple[5].(string)
			if !okS || !okD || !okM || !okH || !okSp {
				t.Fatalf("piano course %s note %d has invalid field types: %#v", slug, i, tuple)
			}
			if start < -1e-6 || dur <= 0 || start+dur > totalBeats+1e-6 {
				t.Fatalf("piano course %s note %d [%.3f..%.3f] out of range [0, %.1f]", slug, i, start, start+dur, totalBeats)
			}
			if math.Abs(midi-math.Round(midi)) > 1e-6 || midi < 21 || midi > 108 {
				t.Fatalf("piano course %s note %d midi %.3f not integer in [21, 108]", slug, i, midi)
			}
			if midi < 43 || midi > 84 {
				t.Fatalf("piano course %s note %d midi %.0f outside compact iPad range [43, 84]", slug, i, midi)
			}
			if hand == 0 {
				hasLH = true
			} else if hand == 1 {
				hasRH = true
			} else {
				t.Fatalf("piano course %s note %d hand %.0f must be 0 or 1", slug, i, hand)
			}
			if strings.TrimSpace(sp) == "" {
				t.Fatalf("piano course %s note %d missing explicit spelling", slug, i)
			}
		}
		if !hasLH || !hasRH {
			t.Fatalf("piano course %s must include both hands (lh=%v, rh=%v)", slug, hasLH, hasRH)
		}
		if slug == "piano-two-hand-coordination-etude" {
			if e.Song.TimeSig != "3/4" || totalBeats != 24 {
				t.Fatalf("lesson 12 expected 3/4 with 24 total beats, got %s / %.1f", e.Song.TimeSig, totalBeats)
			}
			for _, ch := range e.Song.Chords {
				if math.Mod(ch.Beat, 3) != 0 {
					t.Fatalf("lesson 12 chord %q at beat %.2f not aligned to multiple of 3", ch.Label, ch.Beat)
				}
			}
		}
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

func spellingToMIDI(sp string) (int, bool) {
	if !validSpellingRe.MatchString(sp) {
		return 0, false
	}
	letterPC := map[byte]int{'C': 0, 'D': 2, 'E': 4, 'F': 5, 'G': 7, 'A': 9, 'B': 11}
	pc := letterPC[sp[0]]
	oct := int(sp[len(sp)-1] - '0')
	for _, ch := range sp[1 : len(sp)-1] {
		switch ch {
		case '#':
			pc++
		case 'b':
			pc--
		}
	}
	return (oct+1)*12 + pc, true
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
		t.Fatal("expected non-empty tempoMap")
	}
	if len(s.Dynamics) == 0 {
		t.Fatal("expected non-empty dynamics")
	}
	if len(s.Chords) == 0 {
		t.Fatal("expected non-empty chords")
	}
	if len(s.Pedals) == 0 {
		t.Fatal("expected non-empty pedals")
	}
	if len(s.Notes) == 0 {
		t.Fatal("expected non-empty notes")
	}

	maxBeat := float64(s.Bars * 3)

	// TempoMap: strictly increasing beats within [0, maxBeat], BPM in [24, 300].
	for i, pt := range s.TempoMap {
		if len(pt) != 2 {
			t.Fatalf("tempoMap[%d] len = %d, want 2", i, len(pt))
		}
		if pt[0] < 0 || pt[0] > maxBeat {
			t.Fatalf("tempoMap[%d] beat = %v, want [0, %v]", i, pt[0], maxBeat)
		}
		if pt[1] < 24 || pt[1] > 300 {
			t.Fatalf("tempoMap[%d] bpm = %v, want [24, 300]", i, pt[1])
		}
		if i > 0 && pt[0] <= s.TempoMap[i-1][0] {
			t.Fatalf("tempoMap[%d] beat %v not strictly greater than previous %v", i, pt[0], s.TempoMap[i-1][0])
		}
	}

	// Pedals: sorted, non-overlapping, within [0, maxBeat].
	for i, p := range s.Pedals {
		if p.Start < 0 || p.Start >= p.End || p.End > maxBeat {
			t.Fatalf("pedals[%d] = [%v, %v], want 0 <= start < end <= %v", i, p.Start, p.End, maxBeat)
		}
		if i > 0 && p.Start < s.Pedals[i-1].End {
			t.Fatalf("pedals[%d] start %v overlaps previous end %v", i, p.Start, s.Pedals[i-1].End)
		}
	}

	// Dynamics: sorted by beat in [0, maxBeat), non-empty mark and touch.
	for i, d := range s.Dynamics {
		if d.Beat < 0 || d.Beat >= maxBeat {
			t.Fatalf("dynamics[%d] beat = %v, want [0, %v)", i, d.Beat, maxBeat)
		}
		if strings.TrimSpace(d.Mark) == "" || strings.TrimSpace(d.Touch) == "" {
			t.Fatalf("dynamics[%d] missing mark or touch: %+v", i, d)
		}
		if i > 0 && d.Beat < s.Dynamics[i-1].Beat {
			t.Fatalf("dynamics[%d] beat %v out of order (prev %v)", i, d.Beat, s.Dynamics[i-1].Beat)
		}
	}

	// Chords: sorted by beat in [0, maxBeat), non-empty label, aligned to 3/4 downbeats.
	for i, ch := range s.Chords {
		if ch.Beat < 0 || ch.Beat >= maxBeat {
			t.Fatalf("chords[%d] beat = %v, want [0, %v)", i, ch.Beat, maxBeat)
		}
		if strings.TrimSpace(ch.Label) == "" {
			t.Fatalf("chords[%d] empty label", i)
		}
		if math.Abs(math.Mod(ch.Beat, 3)) > 1e-6 {
			t.Fatalf("chords[%d] beat %v not aligned to 3/4 downbeat", i, ch.Beat)
		}
		if i > 0 && ch.Beat < s.Chords[i-1].Beat {
			t.Fatalf("chords[%d] beat %v out of order (prev %v)", i, ch.Beat, s.Chords[i-1].Beat)
		}
	}

	minVel, maxVel := 127.0, 0.0
	var lhVelSum, rhVelSum float64
	var lhCount, rhCount int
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
		if !ok || midi < 21 || midi > 108 || math.Abs(midi-math.Round(midi)) > 1e-6 {
			t.Fatalf("note %d midi = %v, want integer 21..108", i, n[2])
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
		if spMIDI, ok := spellingToMIDI(sp); !ok || spMIDI != int(math.Round(midi)) {
			t.Fatalf("note %d spelling %q -> MIDI %d, want %d", i, sp, spMIDI, int(math.Round(midi)))
		}
		if vel < minVel {
			minVel = vel
		}
		if vel > maxVel {
			maxVel = vel
		}
		if hand == 0 {
			lhVelSum += vel
			lhCount++
		} else {
			rhVelSum += vel
			rhCount++
		}
	}

	if lhCount == 0 || rhCount == 0 {
		t.Fatalf("expected both hands present (lh=%d, rh=%d)", lhCount, rhCount)
	}
	if maxVel-minVel < 30 {
		t.Errorf("dynamic velocity range too narrow: min=%.0f max=%.0f (want >= 30)", minVel, maxVel)
	}
	lhAvg, rhAvg := lhVelSum/float64(lhCount), rhVelSum/float64(rhCount)
	if rhAvg <= lhAvg {
		t.Errorf("expected RH avg velocity (%.1f) > LH avg velocity (%.1f)", rhAvg, lhAvg)
	}

	// Integrate playback duration using StudioView.svelte's cosine-eased tempoMap.
	bpmAt := func(b float64) float64 {
		m := s.TempoMap
		if b <= m[0][0] {
			return m[0][1]
		}
		if b >= m[len(m)-1][0] {
			return m[len(m)-1][1]
		}
		for i := 0; i < len(m)-1; i++ {
			b0, t0 := m[i][0], m[i][1]
			b1, t1 := m[i+1][0], m[i+1][1]
			if b >= b0 && b <= b1 {
				u := (b - b0) / (b1 - b0)
				ease := (1 - math.Cos(u*math.Pi)) / 2
				return t0 + (t1-t0)*ease
			}
		}
		return s.BPM
	}
	const step = 0.05
	var totalSec float64
	for b := 0.0; b < maxBeat; b += step {
		db := math.Min(step, maxBeat-b)
		totalSec += db * 60.0 / bpmAt(b+db*0.5)
	}
	// YouTube video is 216.6s total: 0:00-0:04.3 fade-in, 0:04.3-3:26.8 (202.5s)
	// piano performance, and 3:27.5-3:36.6 channel end-screen card.
	if math.Abs(totalSec-202.5) > 10.0 {
		t.Errorf("integrated playback duration = %.1fs, want 202.5s ± 10s", totalSec)
	}

	if _, err := store.ValidateSong(found.Raw); err != nil {
		t.Fatalf("ValidateSong(merry-go-round-of-life): %v", err)
	}
}

func TestLoadIncludesInfinityMasafetAman(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load: %v", err)
	}

	var found *builtin.Entry
	for i := range entries {
		if entries[i].Song.Slug == "infinity-masafet-aman-outro" {
			found = &entries[i]
			break
		}
	}
	if found == nil {
		t.Fatal("expected infinity-masafet-aman-outro in builtin.Load()")
	}

	s := found.Song
	if s.Title != "Infinity (Masafet Aman Outro)" {
		t.Errorf("title = %q, want %q", s.Title, "Infinity (Masafet Aman Outro)")
	}
	if s.Artist != "Iyad Rimawi" {
		t.Errorf("artist = %q, want %q", s.Artist, "Iyad Rimawi")
	}
	if s.Folder != "Film & Anime" {
		t.Errorf("folder = %q, want %q", s.Folder, "Film & Anime")
	}
	if s.Instrument != "piano" {
		t.Errorf("instrument = %q, want piano", s.Instrument)
	}
	if s.TimeSig != "4/4" {
		t.Errorf("timeSig = %q, want 4/4", s.TimeSig)
	}
	if s.VFKey != "Em" {
		t.Errorf("vfKey = %q, want Em", s.VFKey)
	}
	if s.KeySig != "E minor" {
		t.Errorf("keySig = %q, want E minor", s.KeySig)
	}
	if len(s.TempoMap) == 0 {
		t.Fatal("expected non-empty tempoMap")
	}
	if len(s.Dynamics) == 0 {
		t.Fatal("expected non-empty dynamics")
	}
	if len(s.Chords) == 0 {
		t.Fatal("expected non-empty chords")
	}
	if len(s.Pedals) == 0 {
		t.Fatal("expected non-empty pedals")
	}
	if len(s.Notes) == 0 {
		t.Fatal("expected non-empty notes")
	}

	maxBeat := float64(s.Bars * 4)

	for i, pt := range s.TempoMap {
		if len(pt) != 2 {
			t.Fatalf("tempoMap[%d] len = %d, want 2", i, len(pt))
		}
		if pt[0] < 0 || pt[0] > maxBeat {
			t.Fatalf("tempoMap[%d] beat = %v, want [0, %v]", i, pt[0], maxBeat)
		}
		if pt[1] < 24 || pt[1] > 300 {
			t.Fatalf("tempoMap[%d] bpm = %v, want [24, 300]", i, pt[1])
		}
		if i > 0 && pt[0] <= s.TempoMap[i-1][0] {
			t.Fatalf("tempoMap[%d] beat %v not strictly greater than previous %v", i, pt[0], s.TempoMap[i-1][0])
		}
	}

	for i, p := range s.Pedals {
		if p.Start < 0 || p.Start >= p.End || p.End > maxBeat {
			t.Fatalf("pedals[%d] = [%v, %v], want 0 <= start < end <= %v", i, p.Start, p.End, maxBeat)
		}
		if i > 0 && p.Start < s.Pedals[i-1].End {
			t.Fatalf("pedals[%d] start %v overlaps previous end %v", i, p.Start, s.Pedals[i-1].End)
		}
	}

	for i, d := range s.Dynamics {
		if d.Beat < 0 || d.Beat >= maxBeat {
			t.Fatalf("dynamics[%d] beat = %v, want [0, %v)", i, d.Beat, maxBeat)
		}
		if strings.TrimSpace(d.Mark) == "" || strings.TrimSpace(d.Touch) == "" {
			t.Fatalf("dynamics[%d] missing mark or touch: %+v", i, d)
		}
		if i > 0 && d.Beat < s.Dynamics[i-1].Beat {
			t.Fatalf("dynamics[%d] beat %v out of order (prev %v)", i, d.Beat, s.Dynamics[i-1].Beat)
		}
	}

	for i, ch := range s.Chords {
		if ch.Beat < 0 || ch.Beat >= maxBeat {
			t.Fatalf("chords[%d] beat = %v, want [0, %v)", i, ch.Beat, maxBeat)
		}
		if strings.TrimSpace(ch.Label) == "" {
			t.Fatalf("chords[%d] empty label", i)
		}
		if math.Abs(math.Mod(ch.Beat, 4)) > 1e-6 {
			t.Fatalf("chords[%d] beat %v not aligned to 4/4 downbeat", i, ch.Beat)
		}
		if i > 0 && ch.Beat < s.Chords[i-1].Beat {
			t.Fatalf("chords[%d] beat %v out of order (prev %v)", i, ch.Beat, s.Chords[i-1].Beat)
		}
	}

	type parsedNote struct {
		start float64
		end   float64
		midi  int
		hand  int
	}
	var parsed []parsedNote
	minVel, maxVel := 127.0, 0.0
	var lhVelSum, rhVelSum float64
	var lhCount, rhCount int
	for i, n := range s.Notes {
		if len(n) != 6 {
			t.Fatalf("note %d has %d fields, want 6", i, len(n))
		}
		start, ok := n[0].(float64)
		if !ok || start < 0 || start >= maxBeat {
			t.Fatalf("note %d start = %v, want [0, %v)", i, n[0], maxBeat)
		}
		dur, ok := n[1].(float64)
		if !ok || dur <= 0 || start+dur > maxBeat+1e-6 {
			t.Fatalf("note %d [%.4f..%.4f] invalid duration", i, start, start+dur)
		}
		midi, ok := n[2].(float64)
		if !ok || midi < 21 || midi > 108 || math.Abs(midi-math.Round(midi)) > 1e-6 {
			t.Fatalf("note %d midi = %v, want integer 21..108", i, n[2])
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
		if spMIDI, ok := spellingToMIDI(sp); !ok || spMIDI != int(math.Round(midi)) {
			t.Fatalf("note %d spelling %q -> MIDI %d, want %d", i, sp, spMIDI, int(math.Round(midi)))
		}
		if vel < minVel {
			minVel = vel
		}
		if vel > maxVel {
			maxVel = vel
		}
		if hand == 0 {
			lhVelSum += vel
			lhCount++
		} else {
			rhVelSum += vel
			rhCount++
		}
		parsed = append(parsed, parsedNote{start: start, end: start + dur, midi: int(math.Round(midi)), hand: int(hand)})
	}

	if lhCount == 0 || rhCount == 0 {
		t.Fatalf("expected both hands present (lh=%d, rh=%d)", lhCount, rhCount)
	}
	if maxVel-minVel < 30 {
		t.Errorf("dynamic velocity range too narrow: min=%.0f max=%.0f (want >= 30)", minVel, maxVel)
	}
	lhAvg, rhAvg := lhVelSum/float64(lhCount), rhVelSum/float64(rhCount)
	if rhAvg <= lhAvg {
		t.Errorf("expected RH avg velocity (%.1f) > LH avg velocity (%.1f)", rhAvg, lhAvg)
	}

	// Playability: no overlapping same-pitch or non-simultaneous same-hand notes, and no split chords (<0.15 beat).
	for i := 0; i < len(parsed); i++ {
		for j := i + 1; j < len(parsed); j++ {
			a, b := parsed[i], parsed[j]
			if b.start < a.start {
				a, b = b, a
			}
			if a.midi == b.midi && a.end > b.start+1e-4 {
				t.Fatalf("same-pitch overlap on MIDI %d: [%.4f..%.4f] vs [%.4f..%.4f]", a.midi, a.start, a.end, b.start, b.end)
			}
			if a.hand == b.hand && math.Abs(b.start-a.start) > 1e-4 {
				if a.end > b.start+1e-4 {
					t.Fatalf("same-hand overlap (hand %d): [%.4f..%.4f] midi %d vs [%.4f..%.4f] midi %d", a.hand, a.start, a.end, a.midi, b.start, b.end, b.midi)
				}
				if b.start-a.start < 0.15 {
					t.Fatalf("split chord (hand %d): starts %.4f and %.4f (delta %.4f < 0.15)", a.hand, a.start, b.start, b.start-a.start)
				}
			}
		}
	}

	// Integrate playback duration using StudioView.svelte's cosine-eased tempoMap.
	bpmAt := func(b float64) float64 {
		m := s.TempoMap
		if b <= m[0][0] {
			return m[0][1]
		}
		if b >= m[len(m)-1][0] {
			return m[len(m)-1][1]
		}
		for i := 0; i < len(m)-1; i++ {
			b0, t0 := m[i][0], m[i][1]
			b1, t1 := m[i+1][0], m[i+1][1]
			if b >= b0 && b <= b1 {
				u := (b - b0) / (b1 - b0)
				ease := (1 - math.Cos(u*math.Pi)) / 2
				return t0 + (t1-t0)*ease
			}
		}
		return s.BPM
	}
	const step = 0.05
	var totalSec float64
	for b := 0.0; b < maxBeat; b += step {
		db := math.Min(step, maxBeat-b)
		totalSec += db * 60.0 / bpmAt(b+db*0.5)
	}
	// Performance duration is ~139.5s (2:19.5), matching the existing arrangement's 2:19 runtime.
	if math.Abs(totalSec-139.5) > 10.0 {
		t.Errorf("integrated playback duration = %.1fs, want 139.5s ± 10s", totalSec)
	}

	if _, err := store.ValidateSong(found.Raw); err != nil {
		t.Fatalf("ValidateSong(infinity-masafet-aman-outro): %v", err)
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

	for _, valid := range []string{"", "4/4", "3/4", "3/8", "6/8", "2/2", "10/8", "12/8"} {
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

func TestLoadIncludesFurElise(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load: %v", err)
	}

	var found *builtin.Entry
	foundIdx := -1
	for i := range entries {
		if entries[i].Song.Slug == "fur-elise" {
			found = &entries[i]
			foundIdx = i
			break
		}
	}
	if found == nil {
		t.Fatal("expected fur-elise in builtin.Load()")
	}
	if foundIdx != 1 {
		t.Errorf("fur-elise index = %d, want 1 (right after moonlight-sonata-1)", foundIdx)
	}

	s := found.Song
	if s.TimeSig != "3/8" {
		t.Errorf("timeSig = %q, want 3/8", s.TimeSig)
	}
	if s.VFKey != "Am" {
		t.Errorf("vfKey = %q, want Am", s.VFKey)
	}
	if s.KeySig != "A minor" {
		t.Errorf("keySig = %q, want A minor", s.KeySig)
	}
	if s.Instrument != "piano" {
		t.Errorf("instrument = %q, want piano", s.Instrument)
	}
	if s.Bars < 100 {
		t.Errorf("bars = %d, want >= 100", s.Bars)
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

	maxBeat := float64(s.Bars) * 1.5
	hasLH, hasRH := false, false
	firstStart := math.Inf(1)
	for i, n := range s.Notes {
		if len(n) != 6 {
			t.Fatalf("note %d has %d fields, want 6", i, len(n))
		}
		start, ok := n[0].(float64)
		if !ok || start < 0 || start >= maxBeat {
			t.Fatalf("note %d start = %v, want [0, %v)", i, n[0], maxBeat)
		}
		if start < firstStart {
			firstStart = start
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
		if hand == 0 {
			hasLH = true
		} else {
			hasRH = true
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
	if !hasLH || !hasRH {
		t.Fatalf("fur-elise must include both hands (lh=%v, rh=%v)", hasLH, hasRH)
	}
	if math.Abs(firstStart-1.0) > 1e-6 {
		t.Errorf("first pickup note start = %.3f, want 1.0 (quarter rest before E5-D#5 pickup)", firstStart)
	}

	if _, err := store.ValidateSong(found.Raw); err != nil {
		t.Fatalf("ValidateSong(fur-elise): %v", err)
	}
}

func TestLoadIncludesLoveMeAgain(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load: %v", err)
	}

	var found *builtin.Entry
	foundIdx := -1
	for i := range entries {
		if entries[i].Song.Slug == "love-me-again" {
			found = &entries[i]
			foundIdx = i
			break
		}
	}
	if found == nil {
		t.Fatal("expected love-me-again in builtin.Load()")
	}
	if foundIdx != 7 {
		t.Errorf("love-me-again index = %d, want 7 (right after nuvole-bianche)", foundIdx)
	}

	s := found.Song
	if s.TimeSig != "4/4" {
		t.Errorf("timeSig = %q, want 4/4", s.TimeSig)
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
	if s.Folder != "Pop Covers" {
		t.Errorf("folder = %q, want Pop Covers", s.Folder)
	}
	if len(s.TempoMap) == 0 {
		t.Fatal("expected non-empty tempoMap")
	}
	if len(s.Dynamics) == 0 {
		t.Fatal("expected non-empty dynamics")
	}
	if len(s.Chords) == 0 {
		t.Fatal("expected non-empty chords")
	}
	if len(s.Pedals) == 0 {
		t.Fatal("expected non-empty pedals")
	}
	if len(s.Notes) == 0 {
		t.Fatal("expected non-empty notes")
	}

	maxBeat := float64(s.Bars * 4)

	for i, pt := range s.TempoMap {
		if len(pt) != 2 {
			t.Fatalf("tempoMap[%d] len = %d, want 2", i, len(pt))
		}
		if pt[0] < 0 || pt[0] > maxBeat {
			t.Fatalf("tempoMap[%d] beat = %v, want [0, %v]", i, pt[0], maxBeat)
		}
		if pt[1] < 24 || pt[1] > 300 {
			t.Fatalf("tempoMap[%d] bpm = %v, want [24, 300]", i, pt[1])
		}
		if i > 0 && pt[0] <= s.TempoMap[i-1][0] {
			t.Fatalf("tempoMap[%d] beat %v not strictly greater than previous %v", i, pt[0], s.TempoMap[i-1][0])
		}
	}

	for i, p := range s.Pedals {
		if p.Start < 0 || p.Start >= p.End || p.End > maxBeat {
			t.Fatalf("pedals[%d] = [%v, %v], want 0 <= start < end <= %v", i, p.Start, p.End, maxBeat)
		}
		if i > 0 && p.Start < s.Pedals[i-1].End {
			t.Fatalf("pedals[%d] start %v overlaps previous end %v", i, p.Start, s.Pedals[i-1].End)
		}
	}

	for i, d := range s.Dynamics {
		if d.Beat < 0 || d.Beat >= maxBeat {
			t.Fatalf("dynamics[%d] beat = %v, want [0, %v)", i, d.Beat, maxBeat)
		}
		if strings.TrimSpace(d.Mark) == "" || strings.TrimSpace(d.Touch) == "" {
			t.Fatalf("dynamics[%d] missing mark or touch: %+v", i, d)
		}
		if i > 0 && d.Beat < s.Dynamics[i-1].Beat {
			t.Fatalf("dynamics[%d] beat %v out of order (prev %v)", i, d.Beat, s.Dynamics[i-1].Beat)
		}
	}

	for i, ch := range s.Chords {
		if ch.Beat < 0 || ch.Beat >= maxBeat {
			t.Fatalf("chords[%d] beat = %v, want [0, %v)", i, ch.Beat, maxBeat)
		}
		if strings.TrimSpace(ch.Label) == "" {
			t.Fatalf("chords[%d] empty label", i)
		}
		if math.Abs(math.Mod(ch.Beat, 4)) > 1e-6 {
			t.Fatalf("chords[%d] beat %v not aligned to 4/4 downbeat", i, ch.Beat)
		}
		if i > 0 && ch.Beat < s.Chords[i-1].Beat {
			t.Fatalf("chords[%d] beat %v out of order (prev %v)", i, ch.Beat, s.Chords[i-1].Beat)
		}
	}

	minVel, maxVel := 127.0, 0.0
	var lhVelSum, rhVelSum float64
	var lhCount, rhCount int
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
		if !ok || midi < 21 || midi > 108 || math.Abs(midi-math.Round(midi)) > 1e-6 {
			t.Fatalf("note %d midi = %v, want integer 21..108", i, n[2])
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
		if spMIDI, ok := spellingToMIDI(sp); !ok || spMIDI != int(math.Round(midi)) {
			t.Fatalf("note %d spelling %q -> MIDI %d, want %d", i, sp, spMIDI, int(math.Round(midi)))
		}
		if vel < minVel {
			minVel = vel
		}
		if vel > maxVel {
			maxVel = vel
		}
		if hand == 0 {
			lhVelSum += vel
			lhCount++
		} else {
			rhVelSum += vel
			rhCount++
		}
	}

	if lhCount == 0 || rhCount == 0 {
		t.Fatalf("expected both hands present (lh=%d, rh=%d)", lhCount, rhCount)
	}
	if maxVel-minVel < 30 {
		t.Errorf("dynamic velocity range too narrow: min=%.0f max=%.0f (want >= 30)", minVel, maxVel)
	}
	lhAvg, rhAvg := lhVelSum/float64(lhCount), rhVelSum/float64(rhCount)
	if rhAvg <= lhAvg {
		t.Errorf("expected RH avg velocity (%.1f) > LH avg velocity (%.1f)", rhAvg, lhAvg)
	}

	bpmAt := func(b float64) float64 {
		m := s.TempoMap
		if b <= m[0][0] {
			return m[0][1]
		}
		if b >= m[len(m)-1][0] {
			return m[len(m)-1][1]
		}
		for i := 0; i < len(m)-1; i++ {
			b0, t0 := m[i][0], m[i][1]
			b1, t1 := m[i+1][0], m[i+1][1]
			if b >= b0 && b <= b1 {
				u := (b - b0) / (b1 - b0)
				ease := (1 - math.Cos(u*math.Pi)) / 2
				return t0 + (t1-t0)*ease
			}
		}
		return s.BPM
	}
	const step = 0.05
	var totalSec float64
	for b := 0.0; b < maxBeat; b += step {
		db := math.Min(step, maxBeat-b)
		totalSec += db * 60.0 / bpmAt(b+db*0.5)
	}
	// Reference video is 151.3s total: 0:00-0:03.5 intro fade-in, 0:03.5-2:20.2 (136.7s)
	// piano performance, and 2:21.5-2:31.3 channel end-screen card.
	if math.Abs(totalSec-136.7) > 10.0 {
		t.Errorf("integrated playback duration = %.1fs, want 136.7s ± 10s", totalSec)
	}

	if _, err := store.ValidateSong(found.Raw); err != nil {
		t.Fatalf("ValidateSong(love-me-again): %v", err)
	}
}

func TestLoadIncludesRiedingViolinConcertoOp35(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load: %v", err)
	}

	type wantMvt struct {
		slug        string
		idx         int
		timeSig     string
		beatsPerBar float64
		vfKey       string
		keySig      string
		bars        int
		minSec      float64
		maxSec      float64
	}
	wants := []wantMvt{
		{
			slug:        "rieding-violin-concerto-op35-1",
			idx:         8,
			timeSig:     "4/4",
			beatsPerBar: 4,
			vfKey:       "Bm",
			keySig:      "B minor",
			bars:        84,
			minSec:      155,
			maxSec:      215,
		},
		{
			slug:        "rieding-violin-concerto-op35-2",
			idx:         9,
			timeSig:     "6/8",
			beatsPerBar: 3,
			vfKey:       "G",
			keySig:      "G major",
			bars:        50,
			minSec:      105,
			maxSec:      160,
		},
		{
			slug:        "rieding-violin-concerto-op35-3",
			idx:         10,
			timeSig:     "4/4",
			beatsPerBar: 4,
			vfKey:       "Bm",
			keySig:      "B minor",
			bars:        92,
			minSec:      170,
			maxSec:      230,
		},
	}

	byIdx := map[string]int{}
	bySlug := map[string]builtin.Entry{}
	for i, e := range entries {
		byIdx[e.Song.Slug] = i
		bySlug[e.Song.Slug] = e
	}

	for _, w := range wants {
		t.Run(w.slug, func(t *testing.T) {
			found, ok := bySlug[w.slug]
			if !ok {
				t.Fatalf("expected %s in builtin.Load()", w.slug)
			}
			if gotIdx := byIdx[w.slug]; gotIdx != w.idx {
				t.Errorf("index = %d, want %d", gotIdx, w.idx)
			}

			s := found.Song
			if s.TimeSig != w.timeSig {
				t.Errorf("timeSig = %q, want %q", s.TimeSig, w.timeSig)
			}
			if s.VFKey != w.vfKey {
				t.Errorf("vfKey = %q, want %q", s.VFKey, w.vfKey)
			}
			if s.KeySig != w.keySig {
				t.Errorf("keySig = %q, want %q", s.KeySig, w.keySig)
			}
			if s.Instrument != "piano" {
				t.Errorf("instrument = %q, want piano", s.Instrument)
			}
			if s.Folder != "Classical" {
				t.Errorf("folder = %q, want Classical", s.Folder)
			}
			if s.Bars != w.bars {
				t.Errorf("bars = %d, want %d", s.Bars, w.bars)
			}
			if len(s.TempoMap) == 0 {
				t.Fatal("expected non-empty tempoMap")
			}
			if len(s.Dynamics) == 0 {
				t.Fatal("expected non-empty dynamics")
			}
			if len(s.Chords) == 0 {
				t.Fatal("expected non-empty chords")
			}
			if len(s.Pedals) == 0 {
				t.Fatal("expected non-empty pedals")
			}
			if len(s.Notes) == 0 {
				t.Fatal("expected non-empty notes")
			}

			maxBeat := float64(s.Bars) * w.beatsPerBar

			for i, pt := range s.TempoMap {
				if len(pt) != 2 {
					t.Fatalf("tempoMap[%d] len = %d, want 2", i, len(pt))
				}
				if pt[0] < 0 || pt[0] > maxBeat {
					t.Fatalf("tempoMap[%d] beat = %v, want [0, %v]", i, pt[0], maxBeat)
				}
				if pt[1] < 24 || pt[1] > 300 {
					t.Fatalf("tempoMap[%d] bpm = %v, want [24, 300]", i, pt[1])
				}
				if i > 0 && pt[0] <= s.TempoMap[i-1][0] {
					t.Fatalf("tempoMap[%d] beat %v not strictly greater than previous %v", i, pt[0], s.TempoMap[i-1][0])
				}
			}

			for i, p := range s.Pedals {
				if p.Start < 0 || p.Start >= p.End || p.End > maxBeat {
					t.Fatalf("pedals[%d] = [%v, %v], want 0 <= start < end <= %v", i, p.Start, p.End, maxBeat)
				}
				if i > 0 && p.Start < s.Pedals[i-1].End {
					t.Fatalf("pedals[%d] start %v overlaps previous end %v", i, p.Start, s.Pedals[i-1].End)
				}
			}

			for i, d := range s.Dynamics {
				if d.Beat < 0 || d.Beat >= maxBeat {
					t.Fatalf("dynamics[%d] beat = %v, want [0, %v)", i, d.Beat, maxBeat)
				}
				if strings.TrimSpace(d.Mark) == "" || strings.TrimSpace(d.Touch) == "" {
					t.Fatalf("dynamics[%d] missing mark or touch: %+v", i, d)
				}
				if i > 0 && d.Beat < s.Dynamics[i-1].Beat {
					t.Fatalf("dynamics[%d] beat %v out of order (prev %v)", i, d.Beat, s.Dynamics[i-1].Beat)
				}
			}

			for i, ch := range s.Chords {
				if ch.Beat < 0 || ch.Beat >= maxBeat {
					t.Fatalf("chords[%d] beat = %v, want [0, %v)", i, ch.Beat, maxBeat)
				}
				if strings.TrimSpace(ch.Label) == "" {
					t.Fatalf("chords[%d] empty label", i)
				}
				if math.Abs(math.Mod(ch.Beat, w.beatsPerBar)) > 1e-6 {
					t.Fatalf("chords[%d] beat %v not aligned to %s downbeat", i, ch.Beat, w.timeSig)
				}
				if i > 0 && ch.Beat < s.Chords[i-1].Beat {
					t.Fatalf("chords[%d] beat %v out of order (prev %v)", i, ch.Beat, s.Chords[i-1].Beat)
				}
			}

			minVel, maxVel := 127.0, 0.0
			var lhVelSum, rhVelSum float64
			var lhCount, rhCount int
			type handNote struct {
				start float64
				midi  int
			}
			byHand := [2][]handNote{}
			for i, n := range s.Notes {
				if len(n) != 6 {
					t.Fatalf("note %d has %d fields, want 6", i, len(n))
				}
				start, ok := n[0].(float64)
				if !ok || start < 0 || start >= maxBeat {
					t.Fatalf("note %d start = %v, want [0, %v)", i, n[0], maxBeat)
				}
				dur, ok := n[1].(float64)
				if !ok || dur <= 0 || start+dur > maxBeat+0.5 {
					t.Fatalf("note %d dur = %v (start=%v, maxBeat=%v) out of bounds", i, n[1], start, maxBeat)
				}
				midi, ok := n[2].(float64)
				if !ok || midi < 21 || midi > 108 || math.Abs(midi-math.Round(midi)) > 1e-6 {
					t.Fatalf("note %d midi = %v, want integer 21..108", i, n[2])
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
				if spMIDI, ok := spellingToMIDI(sp); !ok || spMIDI != int(math.Round(midi)) {
					t.Fatalf("note %d spelling %q -> MIDI %d, want %d", i, sp, spMIDI, int(math.Round(midi)))
				}
				if vel < minVel {
					minVel = vel
				}
				if vel > maxVel {
					maxVel = vel
				}
				hIdx := int(hand)
				byHand[hIdx] = append(byHand[hIdx], handNote{start: start, midi: int(math.Round(midi))})
				if hIdx == 0 {
					lhVelSum += vel
					lhCount++
				} else {
					rhVelSum += vel
					rhCount++
				}
			}

			if lhCount == 0 || rhCount == 0 {
				t.Fatalf("expected both hands present (lh=%d, rh=%d)", lhCount, rhCount)
			}
			if maxVel-minVel < 30 {
				t.Errorf("dynamic velocity range too narrow: min=%.0f max=%.0f (want >= 30)", minVel, maxVel)
			}
			lhAvg, rhAvg := lhVelSum/float64(lhCount), rhVelSum/float64(rhCount)
			if rhAvg <= lhAvg {
				t.Errorf("expected RH avg velocity (%.1f) > LH avg velocity (%.1f)", rhAvg, lhAvg)
			}

			// Split-chord and playable span checks per hand.
			for h := 0; h < 2; h++ {
				notes := byHand[h]
				byOnset := map[int][]int{}
				onsets := []float64{}
				for _, hn := range notes {
					key := int(math.Round(hn.start * 10000))
					if _, exists := byOnset[key]; !exists {
						onsets = append(onsets, hn.start)
					}
					byOnset[key] = append(byOnset[key], hn.midi)
				}
				for i := 0; i < len(onsets); i++ {
					for j := i + 1; j < len(onsets); j++ {
						diff := math.Abs(onsets[i] - onsets[j])
						if diff > 1e-6 && diff < 0.04 {
							t.Fatalf("hand %d split-chord onset %.4f vs %.4f (diff %.4f beats)", h, onsets[i], onsets[j], diff)
						}
					}
				}
				for key, midis := range byOnset {
					if len(midis) < 2 {
						continue
					}
					lo, hi := midis[0], midis[0]
					for _, m := range midis[1:] {
						if m < lo {
							lo = m
						}
						if m > hi {
							hi = m
						}
					}
					if hi-lo > 16 {
						t.Errorf("hand %d chord at beat %.3f spans %d semitones (max 16)", h, float64(key)/10000.0, hi-lo)
					}
				}
			}

			// Integrated playback duration using StudioView's cosine-eased tempoMap.
			bpmAt := func(b float64) float64 {
				m := s.TempoMap
				if b <= m[0][0] {
					return m[0][1]
				}
				if b >= m[len(m)-1][0] {
					return m[len(m)-1][1]
				}
				for i := 0; i < len(m)-1; i++ {
					b0, t0 := m[i][0], m[i][1]
					b1, t1 := m[i+1][0], m[i+1][1]
					if b >= b0 && b <= b1 {
						u := (b - b0) / (b1 - b0)
						ease := (1 - math.Cos(u*math.Pi)) / 2
						return t0 + (t1-t0)*ease
					}
				}
				return s.BPM
			}
			const step = 0.05
			var totalSec float64
			for b := 0.0; b < maxBeat; b += step {
				db := math.Min(step, maxBeat-b)
				totalSec += db * 60.0 / bpmAt(b+db*0.5)
			}
			if totalSec < w.minSec || totalSec > w.maxSec {
				t.Errorf("integrated playback duration = %.1fs, want [%.0fs, %.0fs]", totalSec, w.minSec, w.maxSec)
			}

			if _, err := store.ValidateSong(found.Raw); err != nil {
				t.Fatalf("ValidateSong(%s): %v", w.slug, err)
			}
		})
	}
}

func TestLoadIncludesWeMalo(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load: %v", err)
	}

	var found *builtin.Entry
	foundIdx := -1
	for i := range entries {
		if entries[i].Song.Slug == "we-malo" {
			found = &entries[i]
			foundIdx = i
			break
		}
	}
	if found == nil {
		t.Fatal("expected we-malo in builtin.Load()")
	}
	if foundIdx != 13 {
		t.Errorf("we-malo index = %d, want 13 (right after someone-like-you)", foundIdx)
	}

	s := found.Song
	if s.Title != "We Malo" {
		t.Errorf("title = %q, want %q", s.Title, "We Malo")
	}
	if s.Artist != "Amr Diab · Pianist Areej" {
		t.Errorf("artist = %q, want %q", s.Artist, "Amr Diab · Pianist Areej")
	}
	if s.Folder != "Pop Covers" {
		t.Errorf("folder = %q, want %q", s.Folder, "Pop Covers")
	}
	if s.Instrument != "piano" {
		t.Errorf("instrument = %q, want piano", s.Instrument)
	}
	if s.TimeSig != "4/4" {
		t.Errorf("timeSig = %q, want 4/4", s.TimeSig)
	}
	if s.VFKey != "Em" {
		t.Errorf("vfKey = %q, want Em", s.VFKey)
	}
	if s.KeySig != "E minor" {
		t.Errorf("keySig = %q, want E minor", s.KeySig)
	}
	if len(s.TempoMap) == 0 {
		t.Fatal("expected non-empty tempoMap")
	}
	if len(s.Dynamics) == 0 {
		t.Fatal("expected non-empty dynamics")
	}
	if len(s.Chords) == 0 {
		t.Fatal("expected non-empty chords")
	}
	if len(s.Pedals) == 0 {
		t.Fatal("expected non-empty pedals")
	}
	if len(s.Notes) == 0 {
		t.Fatal("expected non-empty notes")
	}

	maxBeat := float64(s.Bars * 4)

	for i, pt := range s.TempoMap {
		if len(pt) != 2 {
			t.Fatalf("tempoMap[%d] len = %d, want 2", i, len(pt))
		}
		if pt[0] < 0 || pt[0] > maxBeat {
			t.Fatalf("tempoMap[%d] beat = %v, want [0, %v]", i, pt[0], maxBeat)
		}
		if pt[1] < 24 || pt[1] > 300 {
			t.Fatalf("tempoMap[%d] bpm = %v, want [24, 300]", i, pt[1])
		}
		if i > 0 && pt[0] <= s.TempoMap[i-1][0] {
			t.Fatalf("tempoMap[%d] beat %v not strictly greater than previous %v", i, pt[0], s.TempoMap[i-1][0])
		}
	}

	var chordChanges []float64
	for i, ch := range s.Chords {
		if ch.Beat < 0 || ch.Beat >= maxBeat {
			t.Fatalf("chords[%d] beat = %v, want [0, %v)", i, ch.Beat, maxBeat)
		}
		if strings.TrimSpace(ch.Label) == "" {
			t.Fatalf("chords[%d] empty label", i)
		}
		if math.Abs(math.Mod(ch.Beat, 4)) > 1e-6 {
			t.Fatalf("chords[%d] beat %v not aligned to 4/4 downbeat", i, ch.Beat)
		}
		if i > 0 && ch.Beat <= s.Chords[i-1].Beat {
			t.Fatalf("chords[%d] beat %v out of order (prev %v)", i, ch.Beat, s.Chords[i-1].Beat)
		}
		if i > 0 && ch.Label != s.Chords[i-1].Label {
			chordChanges = append(chordChanges, ch.Beat)
		}
	}

	for i, p := range s.Pedals {
		if p.Start < 0 || p.Start >= p.End || p.End > maxBeat {
			t.Fatalf("pedals[%d] = [%v, %v], want 0 <= start < end <= %v", i, p.Start, p.End, maxBeat)
		}
		if i > 0 && p.Start < s.Pedals[i-1].End {
			t.Fatalf("pedals[%d] start %v overlaps previous end %v", i, p.Start, s.Pedals[i-1].End)
		}
		for _, cb := range chordChanges {
			if p.Start < cb-1e-6 && p.End > cb+1e-6 {
				t.Fatalf("pedals[%d] [%v, %v] crosses chord change at beat %v", i, p.Start, p.End, cb)
			}
		}
	}

	for i, d := range s.Dynamics {
		if d.Beat < 0 || d.Beat >= maxBeat {
			t.Fatalf("dynamics[%d] beat = %v, want [0, %v)", i, d.Beat, maxBeat)
		}
		if strings.TrimSpace(d.Mark) == "" || strings.TrimSpace(d.Touch) == "" {
			t.Fatalf("dynamics[%d] missing mark or touch: %+v", i, d)
		}
		if i > 0 && d.Beat <= s.Dynamics[i-1].Beat {
			t.Fatalf("dynamics[%d] beat %v out of order (prev %v)", i, d.Beat, s.Dynamics[i-1].Beat)
		}
	}

	type parsedNote struct {
		start float64
		end   float64
		midi  int
		hand  int
	}
	var parsed []parsedNote
	minVel, maxVel := 127.0, 0.0
	var lhVelSum, rhVelSum float64
	var lhCount, rhCount int
	byOnset := map[int][]parsedNote{}
	onsetKeys := []int{}
	for i, n := range s.Notes {
		if len(n) != 6 {
			t.Fatalf("note %d has %d fields, want 6", i, len(n))
		}
		start, ok := n[0].(float64)
		if !ok || start < 0 || start >= maxBeat {
			t.Fatalf("note %d start = %v, want [0, %v)", i, n[0], maxBeat)
		}
		dur, ok := n[1].(float64)
		if !ok || dur <= 0 || start+dur > maxBeat+1e-6 {
			t.Fatalf("note %d [%.4f..%.4f] invalid duration", i, start, start+dur)
		}
		midi, ok := n[2].(float64)
		if !ok || midi < 21 || midi > 108 || math.Abs(midi-math.Round(midi)) > 1e-6 {
			t.Fatalf("note %d midi = %v, want integer 21..108", i, n[2])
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
		if spMIDI, ok := spellingToMIDI(sp); !ok || spMIDI != int(math.Round(midi)) {
			t.Fatalf("note %d spelling %q -> MIDI %d, want %d", i, sp, spMIDI, int(math.Round(midi)))
		}
		if vel < minVel {
			minVel = vel
		}
		if vel > maxVel {
			maxVel = vel
		}
		if hand == 0 {
			lhVelSum += vel
			lhCount++
		} else {
			rhVelSum += vel
			rhCount++
		}
		pn := parsedNote{start: start, end: start + dur, midi: int(math.Round(midi)), hand: int(hand)}
		parsed = append(parsed, pn)
		key := int(math.Round(start * 10000))
		if _, exists := byOnset[key]; !exists {
			onsetKeys = append(onsetKeys, key)
		}
		byOnset[key] = append(byOnset[key], pn)
	}

	if lhCount == 0 || rhCount == 0 {
		t.Fatalf("expected both hands present (lh=%d, rh=%d)", lhCount, rhCount)
	}
	if maxVel-minVel < 30 {
		t.Errorf("dynamic velocity range too narrow: min=%.0f max=%.0f (want >= 30)", minVel, maxVel)
	}
	lhAvg, rhAvg := lhVelSum/float64(lhCount), rhVelSum/float64(rhCount)
	if rhAvg <= lhAvg {
		t.Errorf("expected RH avg velocity (%.1f) > LH avg velocity (%.1f)", rhAvg, lhAvg)
	}

	// Playability: zero same-pitch overlaps, zero same-hand overlaps, zero micro-staggered chords (<0.08 beat).
	for i := 0; i < len(parsed); i++ {
		for j := i + 1; j < len(parsed); j++ {
			a, b := parsed[i], parsed[j]
			if b.start < a.start {
				a, b = b, a
			}
			if a.midi == b.midi && a.end > b.start+1e-6 {
				t.Fatalf("same-pitch overlap on MIDI %d: [%.4f..%.4f] vs [%.4f..%.4f]", a.midi, a.start, a.end, b.start, b.end)
			}
			if a.hand == b.hand && math.Abs(b.start-a.start) > 1e-6 && a.end > b.start+1e-6 {
				t.Fatalf("same-hand overlap (hand %d): [%.4f..%.4f] midi %d vs [%.4f..%.4f] midi %d", a.hand, a.start, a.end, a.midi, b.start, b.end, b.midi)
			}
		}
	}
	for i := 0; i < len(onsetKeys); i++ {
		for j := i + 1; j < len(onsetKeys); j++ {
			diff := math.Abs(float64(onsetKeys[i]-onsetKeys[j])) / 10000.0
			if diff > 1e-6 && diff < 0.08-1e-6 {
				t.Fatalf("micro-staggered chord onsets %.4f and %.4f (delta %.4f < 0.08)", float64(onsetKeys[i])/10000.0, float64(onsetKeys[j])/10000.0, diff)
			}
		}
	}
	for key, grp := range byOnset {
		var lhMin, lhMax, rhMin, rhMax int
		hasLH, hasRH := false, false
		for _, pn := range grp {
			if pn.hand == 0 {
				if !hasLH || pn.midi < lhMin {
					lhMin = pn.midi
				}
				if !hasLH || pn.midi > lhMax {
					lhMax = pn.midi
				}
				hasLH = true
			} else {
				if !hasRH || pn.midi < rhMin {
					rhMin = pn.midi
				}
				if !hasRH || pn.midi > rhMax {
					rhMax = pn.midi
				}
				hasRH = true
			}
		}
		if hasLH && lhMax-lhMin > 12 {
			t.Errorf("LH chord at beat %.4f spans %d semitones (max 12)", float64(key)/10000.0, lhMax-lhMin)
		}
		if hasRH && rhMax-rhMin > 12 {
			t.Errorf("RH chord at beat %.4f spans %d semitones (max 12)", float64(key)/10000.0, rhMax-rhMin)
		}
		if hasLH && hasRH && lhMax >= rhMin {
			t.Errorf("hand crossing at beat %.4f: LH max %d >= RH min %d", float64(key)/10000.0, lhMax, rhMin)
		}
	}

	// Integrate playback duration using StudioView's cosine-eased tempoMap.
	bpmAt := func(b float64) float64 {
		m := s.TempoMap
		if b <= m[0][0] {
			return m[0][1]
		}
		if b >= m[len(m)-1][0] {
			return m[len(m)-1][1]
		}
		for i := 0; i < len(m)-1; i++ {
			b0, t0 := m[i][0], m[i][1]
			b1, t1 := m[i+1][0], m[i+1][1]
			if b >= b0 && b <= b1 {
				u := (b - b0) / (b1 - b0)
				ease := (1 - math.Cos(u*math.Pi)) / 2
				return t0 + (t1-t0)*ease
			}
		}
		return s.BPM
	}
	const step = 0.05
	var totalSec float64
	for b := 0.0; b < maxBeat; b += step {
		db := math.Min(step, maxBeat-b)
		totalSec += db * 60.0 / bpmAt(b+db*0.5)
	}
	if math.Abs(totalSec-121.5) > 10.0 {
		t.Errorf("integrated playback duration = %.1fs, want 121.5s ± 10s", totalSec)
	}

	if _, err := store.ValidateSong(found.Raw); err != nil {
		t.Fatalf("ValidateSong(we-malo): %v", err)
	}
}

func TestLoadIncludesSomeoneLikeYou(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load: %v", err)
	}

	byIdx := map[string]int{}
	bySlug := map[string]builtin.Entry{}
	for i, e := range entries {
		byIdx[e.Song.Slug] = i
		bySlug[e.Song.Slug] = e
	}

	found, ok := bySlug["someone-like-you"]
	if !ok {
		t.Fatalf("expected someone-like-you in builtin.Load()")
	}
	if byIdx["someone-like-you"] <= byIdx["rieding-violin-concerto-op35-3"] || byIdx["someone-like-you"] >= byIdx["al-rozana"] {
		t.Errorf("someone-like-you index = %d, want between rieding-violin-concerto-op35-3 (%d) and al-rozana (%d)",
			byIdx["someone-like-you"], byIdx["rieding-violin-concerto-op35-3"], byIdx["al-rozana"])
	}

	s := found.Song
	if s.Title != "Someone Like You" {
		t.Errorf("title = %q, want %q", s.Title, "Someone Like You")
	}
	if !strings.Contains(s.Artist, "Adele") {
		t.Errorf("artist = %q, want to contain Adele", s.Artist)
	}
	if s.Folder != "Pop Covers" {
		t.Errorf("folder = %q, want Pop Covers", s.Folder)
	}
	if s.Instrument != "piano" {
		t.Errorf("instrument = %q, want piano", s.Instrument)
	}
	if s.TimeSig != "4/4" {
		t.Errorf("timeSig = %q, want 4/4", s.TimeSig)
	}
	if s.VFKey != "A" {
		t.Errorf("vfKey = %q, want A", s.VFKey)
	}
	if s.KeySig != "A major" {
		t.Errorf("keySig = %q, want A major", s.KeySig)
	}
	if s.Bars < 72 {
		t.Errorf("bars = %d, want >= 72", s.Bars)
	}
	if len(s.TempoMap) == 0 || len(s.Pedals) == 0 || len(s.Dynamics) == 0 || len(s.Chords) == 0 || len(s.Notes) == 0 {
		t.Fatalf("expected non-empty tempoMap/pedals/dynamics/chords/notes")
	}

	maxBeat := float64(s.Bars) * 4.0

	for i, pt := range s.TempoMap {
		if len(pt) != 2 || pt[0] < 0 || pt[0] > maxBeat || pt[1] < 24 || pt[1] > 300 {
			t.Fatalf("tempoMap[%d] invalid: %v", i, pt)
		}
		if i > 0 && pt[0] <= s.TempoMap[i-1][0] {
			t.Fatalf("tempoMap[%d] beat %v not strictly increasing (prev %v)", i, pt[0], s.TempoMap[i-1][0])
		}
	}

	var chordChanges []float64
	for i, ch := range s.Chords {
		if ch.Beat < 0 || ch.Beat >= maxBeat || strings.TrimSpace(ch.Label) == "" {
			t.Fatalf("chords[%d] invalid: %+v", i, ch)
		}
		if math.Abs(math.Mod(ch.Beat, 4.0)) > 1e-6 {
			t.Fatalf("chords[%d] beat %v not aligned to 4/4 downbeat", i, ch.Beat)
		}
		if i > 0 {
			if ch.Beat <= s.Chords[i-1].Beat {
				t.Fatalf("chords[%d] beat %v not strictly increasing", i, ch.Beat)
			}
			if ch.Label != s.Chords[i-1].Label {
				chordChanges = append(chordChanges, ch.Beat)
			}
		}
	}

	for i, p := range s.Pedals {
		if p.Start < 0 || p.Start >= p.End || p.End > maxBeat {
			t.Fatalf("pedals[%d] = [%v, %v] out of [0, %v]", i, p.Start, p.End, maxBeat)
		}
		if i > 0 && p.Start < s.Pedals[i-1].End-1e-6 {
			t.Fatalf("pedals[%d] start %v overlaps previous end %v", i, p.Start, s.Pedals[i-1].End)
		}
		for _, cb := range chordChanges {
			if p.Start < cb-1e-6 && p.End > cb+1e-6 {
				t.Fatalf("pedals[%d] [%v, %v] clashes across chord change at beat %v", i, p.Start, p.End, cb)
			}
		}
	}

	for i, d := range s.Dynamics {
		if d.Beat < 0 || d.Beat >= maxBeat || strings.TrimSpace(d.Mark) == "" || strings.TrimSpace(d.Touch) == "" {
			t.Fatalf("dynamics[%d] invalid: %+v", i, d)
		}
		if i > 0 && d.Beat <= s.Dynamics[i-1].Beat {
			t.Fatalf("dynamics[%d] beat %v not strictly increasing", i, d.Beat)
		}
	}

	type noteInfo struct {
		start float64
		dur   float64
		midi  int
		hand  int
	}
	var allNotes []noteInfo
	byPitch := map[int][]noteInfo{}
	byHandOnset := [2]map[int][]noteInfo{map[int][]noteInfo{}, map[int][]noteInfo{}}
	allOnsets := map[int][]noteInfo{}
	minVel, maxVel := 127.0, 0.0
	var lhVelSum, rhVelSum float64
	var lhCount, rhCount int

	for i, n := range s.Notes {
		if len(n) != 6 {
			t.Fatalf("note %d has %d fields, want 6", i, len(n))
		}
		start, okS := n[0].(float64)
		dur, okD := n[1].(float64)
		midiF, okM := n[2].(float64)
		handF, okH := n[3].(float64)
		vel, okV := n[4].(float64)
		sp, okSp := n[5].(string)
		if !okS || !okD || !okM || !okH || !okV || !okSp {
			t.Fatalf("note %d invalid field types: %#v", i, n)
		}
		if start < 0 || start >= maxBeat || dur <= 0 || start+dur > maxBeat+1e-6 {
			t.Fatalf("note %d [%v..%v] out of [0, %v]", i, start, start+dur, maxBeat)
		}
		if midiF < 21 || midiF > 108 || math.Abs(midiF-math.Round(midiF)) > 1e-6 {
			t.Fatalf("note %d midi %v not integer in [21, 108]", i, midiF)
		}
		if handF != 0 && handF != 1 {
			t.Fatalf("note %d hand %v must be 0 or 1", i, handF)
		}
		if vel < 1 || vel > 127 {
			t.Fatalf("note %d vel %v outside [1, 127]", i, vel)
		}
		midi := int(math.Round(midiF))
		if !validSpellingRe.MatchString(sp) {
			t.Fatalf("note %d invalid spelling %q", i, sp)
		}
		if spMIDI, ok := spellingToMIDI(sp); !ok || spMIDI != midi {
			t.Fatalf("note %d spelling %q -> MIDI %d, want %d", i, sp, spMIDI, midi)
		}

		if vel < minVel {
			minVel = vel
		}
		if vel > maxVel {
			maxVel = vel
		}
		h := int(handF)
		if h == 0 {
			lhVelSum += vel
			lhCount++
		} else {
			rhVelSum += vel
			rhCount++
		}
		ni := noteInfo{start: start, dur: dur, midi: midi, hand: h}
		allNotes = append(allNotes, ni)
		byPitch[midi] = append(byPitch[midi], ni)
		key := int(math.Round(start * 10000))
		byHandOnset[h][key] = append(byHandOnset[h][key], ni)
		allOnsets[key] = append(allOnsets[key], ni)
	}

	if lhCount == 0 || rhCount == 0 {
		t.Fatalf("expected both hands present (lh=%d, rh=%d)", lhCount, rhCount)
	}
	if maxVel-minVel < 30 {
		t.Errorf("velocity span %.0f (%.0f..%.0f) < 30", maxVel-minVel, minVel, maxVel)
	}
	if rhVelSum/float64(rhCount) <= lhVelSum/float64(lhCount) {
		t.Errorf("expected RH avg velocity (%.1f) > LH avg velocity (%.1f)", rhVelSum/float64(rhCount), lhVelSum/float64(lhCount))
	}

	// Same-pitch overlaps across both hands.
	for pitch, grp := range byPitch {
		for i := 0; i < len(grp); i++ {
			for j := i + 1; j < len(grp); j++ {
				a, b := grp[i], grp[j]
				if a.start > b.start {
					a, b = b, a
				}
				if a.start+a.dur > b.start+1e-6 {
					t.Fatalf("same-pitch overlap midi %d: [%.4f..%.4f] vs %.4f", pitch, a.start, a.start+a.dur, b.start)
				}
			}
		}
	}

	// Same-hand overlaps.
	for h := 0; h < 2; h++ {
		keys := make([]int, 0, len(byHandOnset[h]))
		for k := range byHandOnset[h] {
			keys = append(keys, k)
		}
		for i := 0; i < len(keys); i++ {
			for j := i + 1; j < len(keys); j++ {
				if keys[j] < keys[i] {
					keys[i], keys[j] = keys[j], keys[i]
				}
			}
		}
		for i := 0; i < len(keys)-1; i++ {
			nextStart := float64(keys[i+1]) / 10000.0
			for _, ni := range byHandOnset[h][keys[i]] {
				if ni.start+ni.dur > nextStart+1e-6 {
					t.Fatalf("hand %d overlap at %.4f (end %.4f > next %.4f)", h, ni.start, ni.start+ni.dur, nextStart)
				}
			}
		}
	}

	// Simultaneous spans <= 12st, 0 crossings, and 0 micro-staggered chords (< 0.08 beat).
	onsetKeys := make([]int, 0, len(allOnsets))
	for k, grp := range allOnsets {
		onsetKeys = append(onsetKeys, k)
		lhMin, lhMax := 999, -1
		rhMin, rhMax := 999, -1
		for _, ni := range grp {
			if ni.hand == 0 {
				if ni.midi < lhMin {
					lhMin = ni.midi
				}
				if ni.midi > lhMax {
					lhMax = ni.midi
				}
			} else {
				if ni.midi < rhMin {
					rhMin = ni.midi
				}
				if ni.midi > rhMax {
					rhMax = ni.midi
				}
			}
		}
		if lhMax >= 0 && lhMax-lhMin > 12 {
			t.Fatalf("LH span at beat %.4f is %dst (> 12)", float64(k)/10000.0, lhMax-lhMin)
		}
		if rhMax >= 0 && rhMax-rhMin > 12 {
			t.Fatalf("RH span at beat %.4f is %dst (> 12)", float64(k)/10000.0, rhMax-rhMin)
		}
		if lhMax >= 0 && rhMin < 999 && lhMax >= rhMin {
			t.Fatalf("hand crossing at beat %.4f: LH max %d >= RH min %d", float64(k)/10000.0, lhMax, rhMin)
		}
	}
	for i := 0; i < len(onsetKeys); i++ {
		for j := i + 1; j < len(onsetKeys); j++ {
			if onsetKeys[j] < onsetKeys[i] {
				onsetKeys[i], onsetKeys[j] = onsetKeys[j], onsetKeys[i]
			}
		}
	}
	for i := 0; i < len(onsetKeys)-1; i++ {
		dt := float64(onsetKeys[i+1]-onsetKeys[i]) / 10000.0
		if dt > 1e-6 && dt < 0.08-1e-6 {
			t.Fatalf("micro-staggered onset %.4f -> %.4f (dt=%.4f < 0.08)", float64(onsetKeys[i])/10000.0, float64(onsetKeys[i+1])/10000.0, dt)
		}
	}

	// Integrated cosine-eased tempoMap playback duration (~275..295s).
	bpmAt := func(b float64) float64 {
		m := s.TempoMap
		if b <= m[0][0] {
			return m[0][1]
		}
		if b >= m[len(m)-1][0] {
			return m[len(m)-1][1]
		}
		for i := 0; i < len(m)-1; i++ {
			b0, t0 := m[i][0], m[i][1]
			b1, t1 := m[i+1][0], m[i+1][1]
			if b >= b0 && b <= b1 {
				u := (b - b0) / (b1 - b0)
				ease := (1 - math.Cos(u*math.Pi)) / 2
				return t0 + (t1-t0)*ease
			}
		}
		return s.BPM
	}
	const step = 0.05
	var totalSec float64
	for b := 0.0; b < maxBeat; b += step {
		db := math.Min(step, maxBeat-b)
		totalSec += db * 60.0 / bpmAt(b+db*0.5)
	}
	if totalSec < 275 || totalSec > 295 {
		t.Errorf("integrated playback duration = %.1fs, want [275s, 295s]", totalSec)
	}

	if _, err := store.ValidateSong(found.Raw); err != nil {
		t.Fatalf("ValidateSong(someone-like-you): %v", err)
	}
	_ = allNotes
}

func TestLoadIncludesMiaAndSebsTheme(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load: %v", err)
	}

	var found *builtin.Entry
	foundIdx := -1
	for i := range entries {
		if entries[i].Song.Slug == "mia-and-sebs-theme" {
			found = &entries[i]
			foundIdx = i
			break
		}
	}
	if found == nil {
		t.Fatal("expected mia-and-sebs-theme in builtin.Load()")
	}
	if foundIdx != 11 {
		t.Errorf("mia-and-sebs-theme index = %d, want 11", foundIdx)
	}

	s := found.Song
	if s.Title != "Mia & Sebastian's Theme / Deck the Halls (La La Land)" {
		t.Errorf("title = %q", s.Title)
	}
	if s.Artist != "Justin Hurwitz · Piano Daniels" {
		t.Errorf("artist = %q", s.Artist)
	}
	if s.Folder != "Film & Anime" {
		t.Errorf("folder = %q, want Film & Anime", s.Folder)
	}
	if s.Instrument != "piano" {
		t.Errorf("instrument = %q, want piano", s.Instrument)
	}
	if s.TimeSig != "4/4" {
		t.Errorf("timeSig = %q, want 4/4", s.TimeSig)
	}
	if s.VFKey != "C" {
		t.Errorf("vfKey = %q, want C", s.VFKey)
	}
	if s.KeySig != "C major → F# minor" {
		t.Errorf("keySig = %q, want C major → F# minor", s.KeySig)
	}
	if len(s.TimeSigMap) != 2 || s.TimeSigMap[0].Bar != 1 || s.TimeSigMap[0].TimeSig != "4/4" || s.TimeSigMap[1].TimeSig != "3/4" {
		t.Fatalf("unexpected timeSigMap: %+v", s.TimeSigMap)
	}
	if len(s.KeySigMap) != 2 || s.KeySigMap[0].Bar != 1 || s.KeySigMap[0].VFKey != "C" || s.KeySigMap[1].VFKey != "F#m" {
		t.Fatalf("unexpected keySigMap: %+v", s.KeySigMap)
	}
	if s.TimeSigMap[1].Bar != s.KeySigMap[1].Bar {
		t.Fatalf("timeSigMap transition bar %d != keySigMap transition bar %d", s.TimeSigMap[1].Bar, s.KeySigMap[1].Bar)
	}

	// Build variable-meter bar start beats from timeSigMap.
	tsByBar := map[int]float64{}
	for _, tc := range s.TimeSigMap {
		if tc.TimeSig == "4/4" {
			tsByBar[tc.Bar] = 4.0
		} else if tc.TimeSig == "3/4" {
			tsByBar[tc.Bar] = 3.0
		} else {
			t.Fatalf("unexpected meter %q in timeSigMap", tc.TimeSig)
		}
	}
	barStarts := make([]float64, s.Bars)
	curBPB := 4.0
	cursor := 0.0
	for b := 1; b <= s.Bars; b++ {
		if bpb, ok := tsByBar[b]; ok {
			curBPB = bpb
		}
		barStarts[b-1] = cursor
		cursor += curBPB
	}
	maxBeat := cursor

	if len(s.TempoMap) == 0 || len(s.Dynamics) == 0 || len(s.Chords) == 0 || len(s.Pedals) == 0 || len(s.Notes) == 0 {
		t.Fatalf("expected non-empty tempoMap, dynamics, chords, pedals, and notes")
	}

	// TempoMap: strictly increasing beats in [0, maxBeat], BPM in [24, 300].
	for i, pt := range s.TempoMap {
		if len(pt) != 2 || pt[0] < 0 || pt[0] > maxBeat || pt[1] < 24 || pt[1] > 300 {
			t.Fatalf("tempoMap[%d] invalid: %v (maxBeat=%.1f)", i, pt, maxBeat)
		}
		if i > 0 && pt[0] <= s.TempoMap[i-1][0] {
			t.Fatalf("tempoMap[%d] beat %v <= prev %v", i, pt[0], s.TempoMap[i-1][0])
		}
	}

	// Chords: sorted, aligned to variable-meter bar starts.
	isBarStart := func(beat float64) bool {
		for _, bs := range barStarts {
			if math.Abs(beat-bs) < 1e-4 {
				return true
			}
		}
		return false
	}
	var chordChangeBeats []float64
	for i, ch := range s.Chords {
		if ch.Beat < 0 || ch.Beat >= maxBeat || strings.TrimSpace(ch.Label) == "" {
			t.Fatalf("chords[%d] invalid: %+v", i, ch)
		}
		if !isBarStart(ch.Beat) {
			t.Fatalf("chords[%d] beat %.4f not aligned to any variable-meter bar start", i, ch.Beat)
		}
		if i > 0 {
			if ch.Beat <= s.Chords[i-1].Beat {
				t.Fatalf("chords[%d] beat %.4f not > prev %.4f", i, ch.Beat, s.Chords[i-1].Beat)
			}
			if ch.Label != s.Chords[i-1].Label {
				chordChangeBeats = append(chordChangeBeats, ch.Beat)
			}
		}
	}

	// Pedals: sorted, non-overlapping, >= 0.08b clearance around chord changes.
	for i, p := range s.Pedals {
		if p.Start < 0 || p.Start >= p.End || p.End > maxBeat {
			t.Fatalf("pedals[%d] invalid: %+v", i, p)
		}
		if i > 0 && p.Start < s.Pedals[i-1].End {
			t.Fatalf("pedals[%d] overlaps prev", i)
		}
		for _, cb := range chordChangeBeats {
			if p.Start < cb+0.08-1e-6 && p.End > cb-0.08+1e-6 {
				t.Fatalf("pedals[%d] [%.3f..%.3f] clashes with chord change at beat %.3f", i, p.Start, p.End, cb)
			}
		}
	}

	// Dynamics: sorted, non-empty mark and touch.
	for i, d := range s.Dynamics {
		if d.Beat < 0 || d.Beat >= maxBeat || strings.TrimSpace(d.Mark) == "" || strings.TrimSpace(d.Touch) == "" {
			t.Fatalf("dynamics[%d] invalid: %+v", i, d)
		}
		if i > 0 && d.Beat <= s.Dynamics[i-1].Beat {
			t.Fatalf("dynamics[%d] beat %.4f not > prev %.4f", i, d.Beat, s.Dynamics[i-1].Beat)
		}
	}

	type parsedNote struct {
		start float64
		end   float64
		midi  int
		hand  int
	}
	parsed := make([]parsedNote, 0, len(s.Notes))
	minVel, maxVel := 127.0, 0.0
	var lhVelSum, rhVelSum float64
	var lhCount, rhCount int
	for i, n := range s.Notes {
		if len(n) != 6 {
			t.Fatalf("note %d has %d fields, want 6", i, len(n))
		}
		start, okS := n[0].(float64)
		dur, okD := n[1].(float64)
		midi, okM := n[2].(float64)
		hand, okH := n[3].(float64)
		vel, okV := n[4].(float64)
		sp, okSp := n[5].(string)
		if !okS || !okD || !okM || !okH || !okV || !okSp {
			t.Fatalf("note %d invalid types: %#v", i, n)
		}
		if start < 0 || start >= maxBeat || dur <= 0 || start+dur > maxBeat+1e-6 {
			t.Fatalf("note %d [%.4f..%.4f] outside [0, %.1f]", i, start, start+dur, maxBeat)
		}
		if midi < 21 || midi > 108 || math.Abs(midi-math.Round(midi)) > 1e-6 {
			t.Fatalf("note %d midi %v outside integer 21..108", i, midi)
		}
		if hand != 0 && hand != 1 {
			t.Fatalf("note %d hand %v not 0 or 1", i, hand)
		}
		if vel < 1 || vel > 127 {
			t.Fatalf("note %d vel %v outside 1..127", i, vel)
		}
		if spMIDI, ok := spellingToMIDI(sp); !ok || spMIDI != int(math.Round(midi)) {
			t.Fatalf("note %d spelling %q -> MIDI %d, want %d", i, sp, spMIDI, int(math.Round(midi)))
		}
		if vel < minVel {
			minVel = vel
		}
		if vel > maxVel {
			maxVel = vel
		}
		if hand == 0 {
			lhVelSum += vel
			lhCount++
		} else {
			rhVelSum += vel
			rhCount++
		}
		parsed = append(parsed, parsedNote{start: start, end: start + dur, midi: int(math.Round(midi)), hand: int(hand)})
	}

	if lhCount == 0 || rhCount == 0 {
		t.Fatalf("expected both hands present (lh=%d, rh=%d)", lhCount, rhCount)
	}
	if maxVel-minVel < 30 {
		t.Errorf("velocity span %.0f < 30 (min=%.0f max=%.0f)", maxVel-minVel, minVel, maxVel)
	}
	if rhVelSum/float64(rhCount) <= lhVelSum/float64(lhCount) {
		t.Errorf("RH avg vel %.1f <= LH avg vel %.1f", rhVelSum/float64(rhCount), lhVelSum/float64(lhCount))
	}

	// Playability invariants: 0 same-pitch overlaps, 0 same-hand overlaps, 0 spans > 12st, 0 crossings, 0 micro-staggers < 0.08b.
	byOnset := map[int][]parsedNote{}
	var onsetBeats []float64
	for _, pn := range parsed {
		k := int(math.Round(pn.start * 10000))
		if _, ok := byOnset[k]; !ok {
			onsetBeats = append(onsetBeats, pn.start)
		}
		byOnset[k] = append(byOnset[k], pn)
	}
	for i := 0; i < len(parsed); i++ {
		for j := i + 1; j < len(parsed); j++ {
			a, b := parsed[i], parsed[j]
			if b.start < a.start {
				a, b = b, a
			}
			if a.midi == b.midi && a.end > b.start+1e-4 {
				t.Fatalf("same-pitch overlap on MIDI %d: [%.4f..%.4f] vs [%.4f..%.4f]", a.midi, a.start, a.end, b.start, b.end)
			}
			if a.hand == b.hand && math.Abs(b.start-a.start) > 1e-4 && a.end > b.start+1e-4 {
				t.Fatalf("same-hand overlap (hand %d): [%.4f..%.4f] vs [%.4f..%.4f]", a.hand, a.start, a.end, b.start, b.end)
			}
		}
	}
	for i := 0; i < len(onsetBeats); i++ {
		for j := i + 1; j < len(onsetBeats); j++ {
			dt := math.Abs(onsetBeats[i] - onsetBeats[j])
			if dt > 1e-6 && dt < 0.08-1e-6 {
				t.Fatalf("micro-staggered onset %.4f vs %.4f (dt=%.4f < 0.08)", onsetBeats[i], onsetBeats[j], dt)
			}
		}
	}
	for k, grp := range byOnset {
		lhMin, lhMax := 999, -1
		rhMin, rhMax := 999, -1
		for _, pn := range grp {
			if pn.hand == 0 {
				if pn.midi < lhMin {
					lhMin = pn.midi
				}
				if pn.midi > lhMax {
					lhMax = pn.midi
				}
			} else {
				if pn.midi < rhMin {
					rhMin = pn.midi
				}
				if pn.midi > rhMax {
					rhMax = pn.midi
				}
			}
		}
		if lhMax >= 0 && lhMax-lhMin > 12 {
			t.Fatalf("LH span %d > 12st at beat %.4f", lhMax-lhMin, float64(k)/10000.0)
		}
		if rhMax >= 0 && rhMax-rhMin > 12 {
			t.Fatalf("RH span %d > 12st at beat %.4f", rhMax-rhMin, float64(k)/10000.0)
		}
		if lhMax >= 0 && rhMax >= 0 && lhMax >= rhMin {
			t.Fatalf("hand crossing at beat %.4f: LH max %d >= RH min %d", float64(k)/10000.0, lhMax, rhMin)
		}
	}

	// Cosine-eased integrated playback duration matches 131.5s +/- 10s.
	bpmAt := func(b float64) float64 {
		m := s.TempoMap
		if b <= m[0][0] {
			return m[0][1]
		}
		if b >= m[len(m)-1][0] {
			return m[len(m)-1][1]
		}
		for i := 0; i < len(m)-1; i++ {
			b0, t0 := m[i][0], m[i][1]
			b1, t1 := m[i+1][0], m[i+1][1]
			if b >= b0 && b <= b1 {
				u := (b - b0) / (b1 - b0)
				ease := (1 - math.Cos(u*math.Pi)) / 2
				return t0 + (t1-t0)*ease
			}
		}
		return s.BPM
	}
	const step = 0.05
	var totalSec float64
	for b := 0.0; b < maxBeat; b += step {
		db := math.Min(step, maxBeat-b)
		totalSec += db * 60.0 / bpmAt(b+db*0.5)
	}
	if math.Abs(totalSec-131.5) > 10.0 {
		t.Errorf("integrated playback duration = %.1fs, want 131.5s +/- 10s", totalSec)
	}

	if _, err := store.ValidateSong(found.Raw); err != nil {
		t.Fatalf("ValidateSong(mia-and-sebs-theme): %v", err)
	}
}

func TestLoadIncludesRegret(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load: %v", err)
	}

	var found *builtin.Entry
	foundIdx := -1
	for i := range entries {
		if entries[i].Song.Slug == "regret" {
			found = &entries[i]
			foundIdx = i
			break
		}
	}
	if found == nil {
		t.Fatal("expected regret in builtin.Load()")
	}
	if foundIdx != 14 {
		t.Errorf("regret index = %d, want 14", foundIdx)
	}

	s := found.Song
	if s.Title != "Regret" {
		t.Errorf("title = %q, want Regret", s.Title)
	}
	if s.Artist != "Iyad Rimawi" {
		t.Errorf("artist = %q, want Iyad Rimawi", s.Artist)
	}
	if s.Folder != "Film & Anime" {
		t.Errorf("folder = %q, want Film & Anime", s.Folder)
	}
	if s.Instrument != "piano" {
		t.Errorf("instrument = %q, want piano", s.Instrument)
	}
	if s.TimeSig != "6/8" {
		t.Errorf("timeSig = %q, want 6/8", s.TimeSig)
	}
	if s.VFKey != "Cm" {
		t.Errorf("vfKey = %q, want Cm", s.VFKey)
	}
	if s.KeySig != "C minor / D minor" {
		t.Errorf("keySig = %q, want C minor / D minor", s.KeySig)
	}
	if len(s.TempoMap) == 0 {
		t.Fatal("expected non-empty tempoMap")
	}
	if len(s.Dynamics) == 0 {
		t.Fatal("expected non-empty dynamics")
	}
	if len(s.Chords) == 0 {
		t.Fatal("expected non-empty chords")
	}
	if len(s.Pedals) == 0 {
		t.Fatal("expected non-empty pedals")
	}
	if len(s.Notes) == 0 {
		t.Fatal("expected non-empty notes")
	}

	const beatsPerBar = 3.0
	maxBeat := float64(s.Bars) * beatsPerBar

	for i, pt := range s.TempoMap {
		if len(pt) != 2 {
			t.Fatalf("tempoMap[%d] len = %d, want 2", i, len(pt))
		}
		if pt[0] < 0 || pt[0] > maxBeat {
			t.Fatalf("tempoMap[%d] beat = %v, want [0, %v]", i, pt[0], maxBeat)
		}
		if pt[1] < 24 || pt[1] > 300 {
			t.Fatalf("tempoMap[%d] bpm = %v, want [24, 300]", i, pt[1])
		}
		if i > 0 && pt[0] <= s.TempoMap[i-1][0] {
			t.Fatalf("tempoMap[%d] beat %v not strictly greater than previous %v", i, pt[0], s.TempoMap[i-1][0])
		}
	}

	changeBeats := make([]float64, 0, len(s.Chords))
	for i, ch := range s.Chords {
		if ch.Beat < 0 || ch.Beat >= maxBeat {
			t.Fatalf("chords[%d] beat = %v, want [0, %v)", i, ch.Beat, maxBeat)
		}
		if strings.TrimSpace(ch.Label) == "" {
			t.Fatalf("chords[%d] empty label", i)
		}
		if math.Abs(math.Mod(ch.Beat, beatsPerBar)) > 1e-6 {
			t.Fatalf("chords[%d] beat %v not aligned to 6/8 downbeat", i, ch.Beat)
		}
		if i > 0 {
			if ch.Beat <= s.Chords[i-1].Beat {
				t.Fatalf("chords[%d] beat %v out of order (prev %v)", i, ch.Beat, s.Chords[i-1].Beat)
			}
			if strings.TrimSpace(ch.Label) != strings.TrimSpace(s.Chords[i-1].Label) {
				changeBeats = append(changeBeats, ch.Beat)
			}
		}
	}

	for i, p := range s.Pedals {
		if p.Start < 0 || p.Start >= p.End || p.End > maxBeat {
			t.Fatalf("pedals[%d] = [%v, %v], want 0 <= start < end <= %v", i, p.Start, p.End, maxBeat)
		}
		if i > 0 && p.Start < s.Pedals[i-1].End {
			t.Fatalf("pedals[%d] start %v overlaps previous end %v", i, p.Start, s.Pedals[i-1].End)
		}
		for _, cb := range changeBeats {
			if p.Start < cb-1e-6 && p.End > cb+1e-6 {
				t.Fatalf("pedals[%d] [%v, %v] clashes across chord change at beat %v", i, p.Start, p.End, cb)
			}
		}
	}

	hasSoft, hasLoud := false, false
	for i, d := range s.Dynamics {
		if d.Beat < 0 || d.Beat >= maxBeat {
			t.Fatalf("dynamics[%d] beat = %v, want [0, %v)", i, d.Beat, maxBeat)
		}
		if strings.TrimSpace(d.Mark) == "" || strings.TrimSpace(d.Touch) == "" {
			t.Fatalf("dynamics[%d] missing mark or touch: %+v", i, d)
		}
		if i > 0 && d.Beat <= s.Dynamics[i-1].Beat {
			t.Fatalf("dynamics[%d] beat %v out of order (prev %v)", i, d.Beat, s.Dynamics[i-1].Beat)
		}
		if d.Mark == "pp" || d.Mark == "p" {
			hasSoft = true
		}
		if d.Mark == "f" || d.Mark == "ff" {
			hasLoud = true
		}
	}
	if !hasSoft || !hasLoud {
		t.Errorf("dynamics must span pp/p through f/ff (hasSoft=%v, hasLoud=%v)", hasSoft, hasLoud)
	}

	type parsedNote struct {
		start float64
		end   float64
		midi  int
		hand  int
	}
	parsed := make([]parsedNote, 0, len(s.Notes))
	minVel, maxVel := 127.0, 0.0
	var lhVelSum, rhVelSum float64
	var lhCount, rhCount int
	for i, n := range s.Notes {
		if len(n) != 6 {
			t.Fatalf("note %d has %d fields, want 6", i, len(n))
		}
		start, ok := n[0].(float64)
		if !ok || start < 0 || start >= maxBeat {
			t.Fatalf("note %d start = %v, want [0, %v)", i, n[0], maxBeat)
		}
		dur, ok := n[1].(float64)
		if !ok || dur <= 0 || start+dur > maxBeat+1e-6 {
			t.Fatalf("note %d dur = %v (start=%v, maxBeat=%v) out of bounds", i, n[1], start, maxBeat)
		}
		midi, ok := n[2].(float64)
		if !ok || midi < 21 || midi > 108 || math.Abs(midi-math.Round(midi)) > 1e-6 {
			t.Fatalf("note %d midi = %v, want integer 21..108", i, n[2])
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
		if spMIDI, ok := spellingToMIDI(sp); !ok || spMIDI != int(math.Round(midi)) {
			t.Fatalf("note %d spelling %q -> MIDI %d, want %d", i, sp, spMIDI, int(math.Round(midi)))
		}
		if vel < minVel {
			minVel = vel
		}
		if vel > maxVel {
			maxVel = vel
		}
		if hand == 0 {
			lhVelSum += vel
			lhCount++
		} else {
			rhVelSum += vel
			rhCount++
		}
		parsed = append(parsed, parsedNote{start: start, end: start + dur, midi: int(math.Round(midi)), hand: int(hand)})
	}

	if lhCount == 0 || rhCount == 0 {
		t.Fatalf("expected both hands present (lh=%d, rh=%d)", lhCount, rhCount)
	}
	if maxVel-minVel < 30 {
		t.Errorf("dynamic velocity range too narrow: min=%.0f max=%.0f (want >= 30)", minVel, maxVel)
	}
	lhAvg, rhAvg := lhVelSum/float64(lhCount), rhVelSum/float64(rhCount)
	if rhAvg <= lhAvg {
		t.Errorf("expected RH avg velocity (%.1f) > LH avg velocity (%.1f)", rhAvg, lhAvg)
	}

	// Playability: 0 same-pitch overlaps, 0 same-hand overlaps, 0 spans > 12st, 0 crossings, 0 micro-staggers < 0.08b.
	byOnset := map[int][]parsedNote{}
	onsetKeys := []int{}
	for _, pn := range parsed {
		key := int(math.Round(pn.start * 10000))
		if _, ok := byOnset[key]; !ok {
			onsetKeys = append(onsetKeys, key)
		}
		byOnset[key] = append(byOnset[key], pn)
	}
	for i := 0; i < len(onsetKeys); i++ {
		for j := i + 1; j < len(onsetKeys); j++ {
			dt := math.Abs(float64(onsetKeys[i]-onsetKeys[j])) / 10000.0
			if dt > 1e-6 && dt < 0.08-1e-6 {
				t.Fatalf("micro-staggered onset %.4f vs %.4f (dt=%.4f < 0.08)", float64(onsetKeys[i])/10000.0, float64(onsetKeys[j])/10000.0, dt)
			}
		}
	}
	for key, grp := range byOnset {
		lhMin, lhMax := 200, -1
		rhMin, rhMax := 200, -1
		for _, pn := range grp {
			if pn.hand == 0 {
				if pn.midi < lhMin {
					lhMin = pn.midi
				}
				if pn.midi > lhMax {
					lhMax = pn.midi
				}
			} else {
				if pn.midi < rhMin {
					rhMin = pn.midi
				}
				if pn.midi > rhMax {
					rhMax = pn.midi
				}
			}
		}
		if lhMax >= 0 && lhMax-lhMin > 12 {
			t.Fatalf("LH span %d semitones (> 12) at beat %.4f", lhMax-lhMin, float64(key)/10000.0)
		}
		if rhMax >= 0 && rhMax-rhMin > 12 {
			t.Fatalf("RH span %d semitones (> 12) at beat %.4f", rhMax-rhMin, float64(key)/10000.0)
		}
		if lhMax >= 0 && rhMin < 200 && lhMax >= rhMin {
			t.Fatalf("hand crossing at beat %.4f: LH max %d >= RH min %d", float64(key)/10000.0, lhMax, rhMin)
		}
	}
	for i := 0; i < len(parsed); i++ {
		for j := i + 1; j < len(parsed); j++ {
			a, b := parsed[i], parsed[j]
			if b.start < a.start {
				a, b = b, a
			}
			if a.midi == b.midi && a.end > b.start+1e-6 {
				t.Fatalf("same-pitch overlap on MIDI %d: [%.4f..%.4f] vs [%.4f..%.4f]", a.midi, a.start, a.end, b.start, b.end)
			}
			if a.hand == b.hand && math.Abs(b.start-a.start) > 1e-4 && a.end > b.start+1e-6 {
				t.Fatalf("same-hand overlap (hand %d): [%.4f..%.4f] midi %d vs [%.4f..%.4f] midi %d", a.hand, a.start, a.end, a.midi, b.start, b.end, b.midi)
			}
		}
	}

	bpmAt := func(b float64) float64 {
		m := s.TempoMap
		if b <= m[0][0] {
			return m[0][1]
		}
		if b >= m[len(m)-1][0] {
			return m[len(m)-1][1]
		}
		for i := 0; i < len(m)-1; i++ {
			b0, t0 := m[i][0], m[i][1]
			b1, t1 := m[i+1][0], m[i+1][1]
			if b >= b0 && b <= b1 {
				u := (b - b0) / (b1 - b0)
				ease := (1 - math.Cos(u*math.Pi)) / 2
				return t0 + (t1-t0)*ease
			}
		}
		return s.BPM
	}
	const step = 0.05
	var totalSec float64
	for b := 0.0; b < maxBeat; b += step {
		db := math.Min(step, maxBeat-b)
		totalSec += db * 60.0 / bpmAt(b+db*0.5)
	}
	if math.Abs(totalSec-191.0) > 10.0 {
		t.Errorf("integrated playback duration = %.1fs, want 191.0s ± 10s", totalSec)
	}

	if _, err := store.ValidateSong(found.Raw); err != nil {
		t.Fatalf("ValidateSong(regret): %v", err)
	}
}

func TestLoadIncludesTheAbyssTheTheorist(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load: %v", err)
	}

	var found *builtin.Entry
	foundIdx, regretIdx, alRozanaIdx := -1, -1, -1
	for i := range entries {
		switch entries[i].Song.Slug {
		case "the-abyss-the-theorist":
			found = &entries[i]
			foundIdx = i
		case "regret":
			regretIdx = i
		case "al-rozana":
			alRozanaIdx = i
		}
	}
	if found == nil {
		t.Fatal("expected the-abyss-the-theorist in builtin.Load()")
	}
	if regretIdx < 0 || alRozanaIdx < 0 {
		t.Fatalf("expected regret (%d) and al-rozana (%d) in builtin.Load()", regretIdx, alRozanaIdx)
	}
	if foundIdx <= regretIdx || foundIdx >= alRozanaIdx {
		t.Errorf("the-abyss-the-theorist index = %d, want strictly between regret (%d) and al-rozana (%d)", foundIdx, regretIdx, alRozanaIdx)
	}

	s := found.Song
	if s.Title != "The Abyss (The Theorist)" {
		t.Errorf("title = %q, want %q", s.Title, "The Abyss (The Theorist)")
	}
	if s.Artist != "The Weeknd feat. Lana Del Rey · The Theorist" {
		t.Errorf("artist = %q, want %q", s.Artist, "The Weeknd feat. Lana Del Rey · The Theorist")
	}
	if s.Folder != "Pop Covers" {
		t.Errorf("folder = %q, want %q", s.Folder, "Pop Covers")
	}
	if s.Instrument != "piano" {
		t.Errorf("instrument = %q, want piano", s.Instrument)
	}
	if s.TimeSig != "4/4" {
		t.Errorf("timeSig = %q, want 4/4", s.TimeSig)
	}
	if s.VFKey != "Cm" {
		t.Errorf("vfKey = %q, want Cm", s.VFKey)
	}
	if s.KeySig != "C minor" {
		t.Errorf("keySig = %q, want C minor", s.KeySig)
	}
	if len(s.TempoMap) == 0 {
		t.Fatal("expected non-empty tempoMap")
	}
	if len(s.Dynamics) == 0 {
		t.Fatal("expected non-empty dynamics")
	}
	if len(s.Chords) == 0 {
		t.Fatal("expected non-empty chords")
	}
	if len(s.Pedals) == 0 {
		t.Fatal("expected non-empty pedals")
	}
	if len(s.Notes) == 0 {
		t.Fatal("expected non-empty notes")
	}

	const beatsPerBar = 4.0
	maxBeat := float64(s.Bars) * beatsPerBar

	for i, pt := range s.TempoMap {
		if len(pt) != 2 {
			t.Fatalf("tempoMap[%d] len = %d, want 2", i, len(pt))
		}
		if pt[0] < 0 || pt[0] > maxBeat {
			t.Fatalf("tempoMap[%d] beat = %v, want [0, %v]", i, pt[0], maxBeat)
		}
		if pt[1] < 24 || pt[1] > 300 {
			t.Fatalf("tempoMap[%d] bpm = %v, want [24, 300]", i, pt[1])
		}
		if i > 0 && pt[0] <= s.TempoMap[i-1][0] {
			t.Fatalf("tempoMap[%d] beat %v not strictly greater than previous %v", i, pt[0], s.TempoMap[i-1][0])
		}
	}

	changeBeats := make([]float64, 0, len(s.Chords))
	for i, ch := range s.Chords {
		if ch.Beat < 0 || ch.Beat >= maxBeat {
			t.Fatalf("chords[%d] beat = %v, want [0, %v)", i, ch.Beat, maxBeat)
		}
		if strings.TrimSpace(ch.Label) == "" {
			t.Fatalf("chords[%d] empty label", i)
		}
		if math.Abs(math.Mod(ch.Beat, beatsPerBar)) > 1e-6 {
			t.Fatalf("chords[%d] beat %v not aligned to 4/4 downbeat", i, ch.Beat)
		}
		if i > 0 {
			if ch.Beat <= s.Chords[i-1].Beat {
				t.Fatalf("chords[%d] beat %v out of order (prev %v)", i, ch.Beat, s.Chords[i-1].Beat)
			}
			if strings.TrimSpace(ch.Label) != strings.TrimSpace(s.Chords[i-1].Label) {
				changeBeats = append(changeBeats, ch.Beat)
			}
		}
	}

	for i, p := range s.Pedals {
		if p.Start < 0 || p.Start >= p.End || p.End > maxBeat {
			t.Fatalf("pedals[%d] = [%v, %v], want 0 <= start < end <= %v", i, p.Start, p.End, maxBeat)
		}
		if i > 0 && p.Start < s.Pedals[i-1].End {
			t.Fatalf("pedals[%d] start %v overlaps previous end %v", i, p.Start, s.Pedals[i-1].End)
		}
		for _, cb := range changeBeats {
			if p.Start < cb+0.08-1e-6 && p.End > cb-0.08+1e-6 {
				t.Fatalf("pedals[%d] [%v, %v] clashes with chord change at beat %v", i, p.Start, p.End, cb)
			}
		}
	}

	hasSoft, hasLoud := false, false
	for i, d := range s.Dynamics {
		if d.Beat < 0 || d.Beat >= maxBeat {
			t.Fatalf("dynamics[%d] beat = %v, want [0, %v)", i, d.Beat, maxBeat)
		}
		if strings.TrimSpace(d.Mark) == "" || strings.TrimSpace(d.Touch) == "" {
			t.Fatalf("dynamics[%d] missing mark or touch: %+v", i, d)
		}
		if i > 0 && d.Beat <= s.Dynamics[i-1].Beat {
			t.Fatalf("dynamics[%d] beat %v out of order (prev %v)", i, d.Beat, s.Dynamics[i-1].Beat)
		}
		if d.Mark == "pp" || d.Mark == "p" {
			hasSoft = true
		}
		if d.Mark == "f" || d.Mark == "ff" {
			hasLoud = true
		}
	}
	if !hasSoft || !hasLoud {
		t.Errorf("dynamics must span pp/p through f/ff (hasSoft=%v, hasLoud=%v)", hasSoft, hasLoud)
	}

	type parsedNote struct {
		start float64
		end   float64
		midi  int
		hand  int
	}
	parsed := make([]parsedNote, 0, len(s.Notes))
	minVel, maxVel := 127.0, 0.0
	var lhVelSum, rhVelSum float64
	var lhCount, rhCount int
	for i, n := range s.Notes {
		if len(n) != 6 {
			t.Fatalf("note %d has %d fields, want 6", i, len(n))
		}
		start, ok := n[0].(float64)
		if !ok || start < 0 || start >= maxBeat {
			t.Fatalf("note %d start = %v, want [0, %v)", i, n[0], maxBeat)
		}
		dur, ok := n[1].(float64)
		if !ok || dur <= 0 || start+dur > maxBeat+1e-6 {
			t.Fatalf("note %d dur = %v (start=%v, maxBeat=%v) out of bounds", i, n[1], start, maxBeat)
		}
		midi, ok := n[2].(float64)
		if !ok || midi < 21 || midi > 108 || math.Abs(midi-math.Round(midi)) > 1e-6 {
			t.Fatalf("note %d midi = %v, want integer 21..108", i, n[2])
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
		if spMIDI, ok := spellingToMIDI(sp); !ok || spMIDI != int(math.Round(midi)) {
			t.Fatalf("note %d spelling %q -> MIDI %d, want %d", i, sp, spMIDI, int(math.Round(midi)))
		}
		if vel < minVel {
			minVel = vel
		}
		if vel > maxVel {
			maxVel = vel
		}
		if hand == 0 {
			lhVelSum += vel
			lhCount++
		} else {
			rhVelSum += vel
			rhCount++
		}
		parsed = append(parsed, parsedNote{start: start, end: start + dur, midi: int(math.Round(midi)), hand: int(hand)})
	}

	if lhCount == 0 || rhCount == 0 {
		t.Fatalf("expected both hands present (lh=%d, rh=%d)", lhCount, rhCount)
	}
	if maxVel-minVel < 30 {
		t.Errorf("dynamic velocity range too narrow: min=%.0f max=%.0f (want >= 30)", minVel, maxVel)
	}
	lhAvg, rhAvg := lhVelSum/float64(lhCount), rhVelSum/float64(rhCount)
	if rhAvg <= lhAvg {
		t.Errorf("expected RH avg velocity (%.1f) > LH avg velocity (%.1f)", rhAvg, lhAvg)
	}

	byOnset := map[int][]parsedNote{}
	onsetKeys := []int{}
	for _, pn := range parsed {
		key := int(math.Round(pn.start * 10000))
		if _, ok := byOnset[key]; !ok {
			onsetKeys = append(onsetKeys, key)
		}
		byOnset[key] = append(byOnset[key], pn)
	}
	for i := 0; i < len(onsetKeys); i++ {
		for j := i + 1; j < len(onsetKeys); j++ {
			dt := math.Abs(float64(onsetKeys[i]-onsetKeys[j])) / 10000.0
			if dt > 1e-6 && dt < 0.08-1e-6 {
				t.Fatalf("micro-staggered onset %.4f vs %.4f (dt=%.4f < 0.08)", float64(onsetKeys[i])/10000.0, float64(onsetKeys[j])/10000.0, dt)
			}
		}
	}
	for key, grp := range byOnset {
		lhMin, lhMax := 200, -1
		rhMin, rhMax := 200, -1
		for _, pn := range grp {
			if pn.hand == 0 {
				if pn.midi < lhMin {
					lhMin = pn.midi
				}
				if pn.midi > lhMax {
					lhMax = pn.midi
				}
			} else {
				if pn.midi < rhMin {
					rhMin = pn.midi
				}
				if pn.midi > rhMax {
					rhMax = pn.midi
				}
			}
		}
		if lhMax >= 0 && lhMax-lhMin > 12 {
			t.Fatalf("LH span %d semitones (> 12) at beat %.4f", lhMax-lhMin, float64(key)/10000.0)
		}
		if rhMax >= 0 && rhMax-rhMin > 12 {
			t.Fatalf("RH span %d semitones (> 12) at beat %.4f", rhMax-rhMin, float64(key)/10000.0)
		}
		if lhMax >= 0 && rhMin < 200 && lhMax >= rhMin {
			t.Fatalf("hand crossing at beat %.4f: LH max %d >= RH min %d", float64(key)/10000.0, lhMax, rhMin)
		}
	}
	for i := 0; i < len(parsed); i++ {
		for j := i + 1; j < len(parsed); j++ {
			a, b := parsed[i], parsed[j]
			if b.start < a.start {
				a, b = b, a
			}
			if a.midi == b.midi && a.end > b.start+1e-6 {
				t.Fatalf("same-pitch overlap on MIDI %d: [%.4f..%.4f] vs [%.4f..%.4f]", a.midi, a.start, a.end, b.start, b.end)
			}
			if a.hand == b.hand && math.Abs(b.start-a.start) > 1e-4 && a.end > b.start+1e-6 {
				t.Fatalf("same-hand overlap (hand %d): [%.4f..%.4f] midi %d vs [%.4f..%.4f] midi %d", a.hand, a.start, a.end, a.midi, b.start, b.end, b.midi)
			}
		}
	}

	bpmAt := func(b float64) float64 {
		m := s.TempoMap
		if b <= m[0][0] {
			return m[0][1]
		}
		if b >= m[len(m)-1][0] {
			return m[len(m)-1][1]
		}
		for i := 0; i < len(m)-1; i++ {
			b0, t0 := m[i][0], m[i][1]
			b1, t1 := m[i+1][0], m[i+1][1]
			if b >= b0 && b <= b1 {
				u := (b - b0) / (b1 - b0)
				ease := (1 - math.Cos(u*math.Pi)) / 2
				return t0 + (t1-t0)*ease
			}
		}
		return s.BPM
	}
	const step = 0.05
	var totalSec float64
	for b := 0.0; b < maxBeat; b += step {
		db := math.Min(step, maxBeat-b)
		totalSec += db * 60.0 / bpmAt(b+db*0.5)
	}
	if math.Abs(totalSec-278.0) > 10.0 {
		t.Errorf("integrated playback duration = %.1fs, want 278.0s +/- 10s", totalSec)
	}

	if _, err := store.ValidateSong(found.Raw); err != nil {
		t.Fatalf("ValidateSong(the-abyss-the-theorist): %v", err)
	}
}

func TestLoadIncludesTheAbyssPianella(t *testing.T) {
	entries, err := builtin.Load()
	if err != nil {
		t.Fatalf("builtin.Load: %v", err)
	}

	var found *builtin.Entry
	foundIdx := -1
	for i := range entries {
		if entries[i].Song.Slug == "the-abyss-pianella-piano" {
			found = &entries[i]
			foundIdx = i
			break
		}
	}
	if found == nil {
		t.Fatal("expected the-abyss-pianella-piano in builtin.Load()")
	}
	if foundIdx != 15 {
		t.Errorf("the-abyss-pianella-piano index = %d, want 15", foundIdx)
	}

	s := found.Song
	if s.Title != "The Abyss (Pianella Piano)" {
		t.Errorf("title = %q, want %q", s.Title, "The Abyss (Pianella Piano)")
	}
	if !strings.Contains(s.Artist, "The Weeknd") || !strings.Contains(s.Artist, "Lana Del Rey") {
		t.Errorf("artist = %q, want to contain The Weeknd and Lana Del Rey", s.Artist)
	}
	if s.Folder != "Pop Covers" {
		t.Errorf("folder = %q, want Pop Covers", s.Folder)
	}
	if s.Instrument != "piano" {
		t.Errorf("instrument = %q, want piano", s.Instrument)
	}
	if s.TimeSig != "4/4" {
		t.Errorf("timeSig = %q, want 4/4", s.TimeSig)
	}
	if s.VFKey != "Cm" {
		t.Errorf("vfKey = %q, want Cm", s.VFKey)
	}
	if s.KeySig != "C minor" {
		t.Errorf("keySig = %q, want C minor", s.KeySig)
	}
	if len(s.TempoMap) == 0 {
		t.Fatal("expected non-empty tempoMap")
	}
	if len(s.Dynamics) == 0 {
		t.Fatal("expected non-empty dynamics")
	}
	if len(s.Chords) == 0 {
		t.Fatal("expected non-empty chords")
	}
	if len(s.Pedals) == 0 {
		t.Fatal("expected non-empty pedals")
	}
	if len(s.Notes) == 0 {
		t.Fatal("expected non-empty notes")
	}

	const beatsPerBar = 4.0
	maxBeat := float64(s.Bars) * beatsPerBar

	for i, pt := range s.TempoMap {
		if len(pt) != 2 {
			t.Fatalf("tempoMap[%d] len = %d, want 2", i, len(pt))
		}
		if pt[0] < 0 || pt[0] > maxBeat {
			t.Fatalf("tempoMap[%d] beat = %v, want [0, %v]", i, pt[0], maxBeat)
		}
		if pt[1] < 24 || pt[1] > 300 {
			t.Fatalf("tempoMap[%d] bpm = %v, want [24, 300]", i, pt[1])
		}
		if i > 0 && pt[0] <= s.TempoMap[i-1][0] {
			t.Fatalf("tempoMap[%d] beat %v not strictly greater than previous %v", i, pt[0], s.TempoMap[i-1][0])
		}
	}

	changeBeats := make([]float64, 0, len(s.Chords))
	for i, ch := range s.Chords {
		if ch.Beat < 0 || ch.Beat >= maxBeat {
			t.Fatalf("chords[%d] beat = %v, want [0, %v)", i, ch.Beat, maxBeat)
		}
		if strings.TrimSpace(ch.Label) == "" {
			t.Fatalf("chords[%d] empty label", i)
		}
		if math.Abs(math.Mod(ch.Beat, beatsPerBar)) > 1e-6 {
			t.Fatalf("chords[%d] beat %v not aligned to 4/4 downbeat", i, ch.Beat)
		}
		if i > 0 {
			if ch.Beat <= s.Chords[i-1].Beat {
				t.Fatalf("chords[%d] beat %v out of order (prev %v)", i, ch.Beat, s.Chords[i-1].Beat)
			}
			if strings.TrimSpace(ch.Label) != strings.TrimSpace(s.Chords[i-1].Label) {
				changeBeats = append(changeBeats, ch.Beat)
			}
		}
	}

	for i, p := range s.Pedals {
		if p.Start < 0 || p.Start >= p.End || p.End > maxBeat {
			t.Fatalf("pedals[%d] = [%v, %v], want 0 <= start < end <= %v", i, p.Start, p.End, maxBeat)
		}
		if i > 0 && p.Start < s.Pedals[i-1].End {
			t.Fatalf("pedals[%d] start %v overlaps previous end %v", i, p.Start, s.Pedals[i-1].End)
		}
		for _, cb := range changeBeats {
			if p.Start < cb-1e-6 && p.End > cb+1e-6 {
				t.Fatalf("pedals[%d] [%v, %v] clashes across chord change at beat %v", i, p.Start, p.End, cb)
			}
		}
	}

	hasSoft, hasLoud := false, false
	for i, d := range s.Dynamics {
		if d.Beat < 0 || d.Beat >= maxBeat {
			t.Fatalf("dynamics[%d] beat = %v, want [0, %v)", i, d.Beat, maxBeat)
		}
		if strings.TrimSpace(d.Mark) == "" || strings.TrimSpace(d.Touch) == "" {
			t.Fatalf("dynamics[%d] missing mark or touch: %+v", i, d)
		}
		if i > 0 && d.Beat <= s.Dynamics[i-1].Beat {
			t.Fatalf("dynamics[%d] beat %v out of order (prev %v)", i, d.Beat, s.Dynamics[i-1].Beat)
		}
		if d.Mark == "pp" || d.Mark == "p" {
			hasSoft = true
		}
		if d.Mark == "f" || d.Mark == "ff" {
			hasLoud = true
		}
	}
	if !hasSoft || !hasLoud {
		t.Errorf("dynamics must span pp/p through f/ff (hasSoft=%v, hasLoud=%v)", hasSoft, hasLoud)
	}

	type parsedNote struct {
		start float64
		end   float64
		midi  int
		hand  int
	}
	parsed := make([]parsedNote, 0, len(s.Notes))
	minVel, maxVel := 127.0, 0.0
	var lhVelSum, rhVelSum float64
	var lhCount, rhCount int
	for i, n := range s.Notes {
		if len(n) != 6 {
			t.Fatalf("note %d has %d fields, want 6", i, len(n))
		}
		start, ok := n[0].(float64)
		if !ok || start < 0 || start >= maxBeat {
			t.Fatalf("note %d start = %v, want [0, %v)", i, n[0], maxBeat)
		}
		dur, ok := n[1].(float64)
		if !ok || dur <= 0 || start+dur > maxBeat+1e-6 {
			t.Fatalf("note %d dur = %v (start=%v, maxBeat=%v) out of bounds", i, n[1], start, maxBeat)
		}
		midi, ok := n[2].(float64)
		if !ok || midi < 21 || midi > 108 || math.Abs(midi-math.Round(midi)) > 1e-6 {
			t.Fatalf("note %d midi = %v, want integer 21..108", i, n[2])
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
		if spMIDI, ok := spellingToMIDI(sp); !ok || spMIDI != int(math.Round(midi)) {
			t.Fatalf("note %d spelling %q -> MIDI %d, want %d", i, sp, spMIDI, int(math.Round(midi)))
		}
		if vel < minVel {
			minVel = vel
		}
		if vel > maxVel {
			maxVel = vel
		}
		if hand == 0 {
			lhVelSum += vel
			lhCount++
		} else {
			rhVelSum += vel
			rhCount++
		}
		parsed = append(parsed, parsedNote{start: start, end: start + dur, midi: int(math.Round(midi)), hand: int(hand)})
	}

	if lhCount == 0 || rhCount == 0 {
		t.Fatalf("expected both hands present (lh=%d, rh=%d)", lhCount, rhCount)
	}
	if maxVel-minVel < 30 {
		t.Errorf("dynamic velocity range too narrow: min=%.0f max=%.0f (want >= 30)", minVel, maxVel)
	}
	lhAvg, rhAvg := lhVelSum/float64(lhCount), rhVelSum/float64(rhCount)
	if rhAvg <= lhAvg {
		t.Errorf("expected RH avg velocity (%.1f) > LH avg velocity (%.1f)", rhAvg, lhAvg)
	}

	byOnset := map[int][]parsedNote{}
	onsetKeys := []int{}
	for _, pn := range parsed {
		key := int(math.Round(pn.start * 10000))
		if _, ok := byOnset[key]; !ok {
			onsetKeys = append(onsetKeys, key)
		}
		byOnset[key] = append(byOnset[key], pn)
	}
	for i := 0; i < len(onsetKeys); i++ {
		for j := i + 1; j < len(onsetKeys); j++ {
			dt := math.Abs(float64(onsetKeys[i]-onsetKeys[j])) / 10000.0
			if dt > 1e-6 && dt < 0.08-1e-6 {
				t.Fatalf("micro-staggered onset %.4f vs %.4f (dt=%.4f < 0.08)", float64(onsetKeys[i])/10000.0, float64(onsetKeys[j])/10000.0, dt)
			}
		}
	}
	for key, grp := range byOnset {
		lhMin, lhMax := 200, -1
		rhMin, rhMax := 200, -1
		for _, pn := range grp {
			if pn.hand == 0 {
				if pn.midi < lhMin {
					lhMin = pn.midi
				}
				if pn.midi > lhMax {
					lhMax = pn.midi
				}
			} else {
				if pn.midi < rhMin {
					rhMin = pn.midi
				}
				if pn.midi > rhMax {
					rhMax = pn.midi
				}
			}
		}
		if lhMax >= 0 && lhMax-lhMin > 12 {
			t.Fatalf("LH span %d semitones (> 12) at beat %.4f", lhMax-lhMin, float64(key)/10000.0)
		}
		if rhMax >= 0 && rhMax-rhMin > 12 {
			t.Fatalf("RH span %d semitones (> 12) at beat %.4f", rhMax-rhMin, float64(key)/10000.0)
		}
		if lhMax >= 0 && rhMin < 200 && lhMax >= rhMin {
			t.Fatalf("hand crossing at beat %.4f: LH max %d >= RH min %d", float64(key)/10000.0, lhMax, rhMin)
		}
	}
	for i := 0; i < len(parsed); i++ {
		for j := i + 1; j < len(parsed); j++ {
			a, b := parsed[i], parsed[j]
			if b.start < a.start {
				a, b = b, a
			}
			if a.midi == b.midi && a.end > b.start+1e-6 {
				t.Fatalf("same-pitch overlap on MIDI %d: [%.4f..%.4f] vs [%.4f..%.4f]", a.midi, a.start, a.end, b.start, b.end)
			}
			if a.hand == b.hand && math.Abs(b.start-a.start) > 1e-4 && a.end > b.start+1e-6 {
				t.Fatalf("same-hand overlap (hand %d): [%.4f..%.4f] midi %d vs [%.4f..%.4f] midi %d", a.hand, a.start, a.end, a.midi, b.start, b.end, b.midi)
			}
		}
	}

	bpmAt := func(b float64) float64 {
		m := s.TempoMap
		if b <= m[0][0] {
			return m[0][1]
		}
		if b >= m[len(m)-1][0] {
			return m[len(m)-1][1]
		}
		for i := 0; i < len(m)-1; i++ {
			b0, t0 := m[i][0], m[i][1]
			b1, t1 := m[i+1][0], m[i+1][1]
			if b >= b0 && b <= b1 {
				u := (b - b0) / (b1 - b0)
				ease := (1 - math.Cos(u*math.Pi)) / 2
				return t0 + (t1-t0)*ease
			}
		}
		return s.BPM
	}
	const step = 0.05
	var totalSec float64
	for b := 0.0; b < maxBeat; b += step {
		db := math.Min(step, maxBeat-b)
		totalSec += db * 60.0 / bpmAt(b+db*0.5)
	}
	if math.Abs(totalSec-280.0) > 10.0 {
		t.Errorf("integrated playback duration = %.1fs, want 280.0s +/- 10s", totalSec)
	}

	if _, err := store.ValidateSong(found.Raw); err != nil {
		t.Fatalf("ValidateSong(the-abyss-pianella-piano): %v", err)
	}
}
