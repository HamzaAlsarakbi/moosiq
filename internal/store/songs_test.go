package store_test

import (
	"encoding/json"
	"errors"
	"testing"

	"git.sarakbi-group.com/hamza/moosiq/internal/store"
)

func TestSeedBuiltinsPromotesExistingUserSongAndPreservesPractice(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	sysUser, err := st.EnsureSystemUser("moosiq", true)
	if err != nil {
		t.Fatalf("EnsureSystemUser moosiq: %v", err)
	}
	hamzeh, err := st.EnsureSystemUser("hamzeh", true)
	if err != nil {
		t.Fatalf("EnsureSystemUser hamzeh: %v", err)
	}
	other, err := st.EnsureSystemUser("other", false)
	if err != nil {
		t.Fatalf("EnsureSystemUser other: %v", err)
	}

	userSong, err := json.Marshal(map[string]any{
		"slug":       "infinity-masafet-aman-outro",
		"title":      "Infinity (Masafet Aman Outro)",
		"artist":     "Iyad Rimawi",
		"folder":     "Film & Anime",
		"instrument": "piano",
		"source":     "User Upload",
		"keySig":     "E minor",
		"vfKey":      "Em",
		"timeSig":    "4/4",
		"bpm":        83.33,
		"bars":       49,
		"notes":      [][]any{{0.0, 1.0, 64, 1, 80, "E4"}},
	})
	if err != nil {
		t.Fatalf("marshal user song: %v", err)
	}

	uploaded, err := st.UpsertSong(hamzeh.ID, userSong, false, false)
	if err != nil {
		t.Fatalf("UpsertSong user upload: %v", err)
	}
	if uploaded.IsBuiltin || uploaded.Owner != "hamzeh" {
		t.Fatalf("expected user-owned non-builtin before seed, got owner=%q builtin=%v", uploaded.Owner, uploaded.IsBuiltin)
	}
	if err := st.SetSongShares(hamzeh, uploaded.Slug, []string{other.Username}); err != nil {
		t.Fatalf("SetSongShares: %v", err)
	}

	if _, err := st.LogPractice(store.PracticeSession{
		UserID:          hamzeh.ID,
		SongSlug:        uploaded.Slug,
		SongTitle:       uploaded.Title,
		Mode:            "Train",
		Hand:            "Both",
		Pedal:           true,
		SpeedPct:        100,
		AccuracyPct:     96,
		NotesHit:        96,
		NotesTotal:      100,
		InstrumentSound: "Concert Grand Piano",
		DurationSec:     180,
	}); err != nil {
		t.Fatalf("LogPractice: %v", err)
	}

	if err := st.SeedBuiltins(sysUser.ID); err != nil {
		t.Fatalf("SeedBuiltins: %v", err)
	}

	promoted, err := st.GetSongSummary("infinity-masafet-aman-outro", hamzeh.ID)
	if err != nil {
		t.Fatalf("GetSongSummary after seed: %v", err)
	}
	if promoted.Owner != "moosiq" {
		t.Errorf("owner after SeedBuiltins = %q, want %q", promoted.Owner, "moosiq")
	}
	if !promoted.IsBuiltin {
		t.Errorf("builtin after SeedBuiltins = false, want true")
	}
	if promoted.BestAcc != 96 {
		t.Errorf("bestAcc after SeedBuiltins = %d, want 96 (practice preserved)", promoted.BestAcc)
	}
	if len(promoted.SharedWith) != 0 {
		t.Errorf("shared_with after promotion = %v, want empty", promoted.SharedWith)
	}

	// Built-in song is visible to other users without explicit sharing and cannot be deleted.
	canView, _, err := st.CanViewSong(other, "infinity-masafet-aman-outro")
	if err != nil || !canView {
		t.Fatalf("other user CanViewSong = (%v, %v), want (true, nil)", canView, err)
	}
	if err := st.DeleteSong(hamzeh, "infinity-masafet-aman-outro"); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("DeleteSong on promoted builtin = %v, want ErrInvalid", err)
	}

	history, err := st.GetHistory(hamzeh.ID)
	if err != nil {
		t.Fatalf("GetHistory: %v", err)
	}
	if len(history.Sessions) != 1 || history.Sessions[0].SongSlug != "infinity-masafet-aman-outro" {
		t.Fatalf("expected practice session preserved after promotion, got %+v", history.Sessions)
	}
}

func TestValidateSongTimeSigMapAndKeySigMap(t *testing.T) {
	base := func() map[string]any {
		return map[string]any{
			"slug":       "multi-section-test",
			"title":      "Multi Section Test",
			"artist":     "Composer",
			"folder":     "Film & Anime",
			"instrument": "piano",
			"source":     "Test",
			"keySig":     "C major → F# minor",
			"vfKey":      "C",
			"timeSig":    "4/4",
			"bpm":        100,
			"bars":       20,
			"notes":      [][]any{{0.0, 1.0, 60, 1, 80, "C4"}},
		}
	}
	mustMarshal := func(m map[string]any) []byte {
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}

	// Songs without timeSigMap/keySigMap remain valid.
	if _, err := store.ValidateSong(mustMarshal(base())); err != nil {
		t.Fatalf("base song without maps failed: %v", err)
	}

	// Valid timeSigMap and keySigMap pass.
	valid := base()
	valid["timeSigMap"] = []map[string]any{
		{"bar": 1, "timeSig": "4/4"},
		{"bar": 13, "timeSig": "3/4"},
	}
	valid["keySigMap"] = []map[string]any{
		{"bar": 1, "vfKey": "C", "keySig": "C major"},
		{"bar": 13, "vfKey": "F#m", "keySig": "F# minor"},
	}
	got, err := store.ValidateSong(mustMarshal(valid))
	if err != nil {
		t.Fatalf("valid timeSigMap/keySigMap failed: %v", err)
	}
	if len(got.TimeSigMap) != 2 || len(got.KeySigMap) != 2 {
		t.Fatalf("expected 2 map entries each, got timeSigMap=%d keySigMap=%d", len(got.TimeSigMap), len(got.KeySigMap))
	}

	invalidCases := []struct {
		name   string
		mutate func(m map[string]any)
	}{
		{"timeSigMap bar 0", func(m map[string]any) { m["timeSigMap"] = []map[string]any{{"bar": 0, "timeSig": "4/4"}} }},
		{"timeSigMap bar > bars", func(m map[string]any) { m["timeSigMap"] = []map[string]any{{"bar": 21, "timeSig": "3/4"}} }},
		{"timeSigMap duplicate bar", func(m map[string]any) {
			m["timeSigMap"] = []map[string]any{{"bar": 1, "timeSig": "4/4"}, {"bar": 1, "timeSig": "3/4"}}
		}},
		{"timeSigMap decreasing bar", func(m map[string]any) {
			m["timeSigMap"] = []map[string]any{{"bar": 10, "timeSig": "3/4"}, {"bar": 5, "timeSig": "4/4"}}
		}},
		{"timeSigMap invalid meter", func(m map[string]any) { m["timeSigMap"] = []map[string]any{{"bar": 1, "timeSig": "5/16"}} }},
		{"keySigMap bar 0", func(m map[string]any) { m["keySigMap"] = []map[string]any{{"bar": 0, "vfKey": "C"}} }},
		{"keySigMap bar > bars", func(m map[string]any) { m["keySigMap"] = []map[string]any{{"bar": 21, "vfKey": "F#m"}} }},
		{"keySigMap duplicate bar", func(m map[string]any) {
			m["keySigMap"] = []map[string]any{{"bar": 5, "vfKey": "C"}, {"bar": 5, "vfKey": "F#m"}}
		}},
		{"keySigMap decreasing bar", func(m map[string]any) {
			m["keySigMap"] = []map[string]any{{"bar": 12, "vfKey": "F#m"}, {"bar": 4, "vfKey": "C"}}
		}},
		{"keySigMap unsupported vfKey", func(m map[string]any) { m["keySigMap"] = []map[string]any{{"bar": 1, "vfKey": "F#"}} }},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			m := base()
			tc.mutate(m)
			_, err := store.ValidateSong(mustMarshal(m))
			if !errors.Is(err, store.ErrInvalid) {
				t.Fatalf("ValidateSong(%s) err = %v, want ErrInvalid", tc.name, err)
			}
		})
	}
}
