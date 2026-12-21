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
