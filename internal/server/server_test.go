package server_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	_ "modernc.org/sqlite"

	"git.sarakbi-group.com/hamza/moosiq/internal/builtin"
	"git.sarakbi-group.com/hamza/moosiq/internal/server"
	"git.sarakbi-group.com/hamza/moosiq/internal/store"
)

func newTestServer(t *testing.T, demo bool) (*server.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	srv, err := server.New(st, server.Config{
		PublicURL:   "http://localhost:8080",
		BuildNumber: "test",
		BuildCommit: "abc1234",
		DemoMode:    demo,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return srv, st
}

func TestBuiltinsSeededAndAuthEnforced(t *testing.T) {
	srv, st := newTestServer(t, false)

	// Unauthenticated request to /api/songs must return 401.
	req := httptest.NewRequest(http.MethodGet, "/api/songs", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated /api/songs, got %d", rec.Code)
	}

	// Create operator and regular member with device tokens.
	op, err := st.EnsureSystemUser("hamza", true)
	if err != nil {
		t.Fatal(err)
	}
	opTok, _, err := st.CreateDeviceToken(op.ID, "mac")
	if err != nil {
		t.Fatal(err)
	}
	member, err := st.EnsureSystemUser("sara", false)
	if err != nil {
		t.Fatal(err)
	}
	memTok, _, err := st.CreateDeviceToken(member.ID, "ipad")
	if err != nil {
		t.Fatal(err)
	}

	// Operator sees built-in songs including Moonlight Sonata.
	req = httptest.NewRequest(http.MethodGet, "/api/songs?scope=mine", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var songs []store.SongSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &songs); err != nil {
		t.Fatal(err)
	}
	if len(songs) < 5 {
		t.Fatalf("expected at least 5 starter songs, got %d", len(songs))
	}
	var hasMerry, hasLoveMeAgain, hasMiaAndSeb, hasSomeoneLikeYou, hasWeMalo, hasRegret, hasTheAbyssPianella, hasTheAbyssTheorist bool
	riedingSeen := map[string]bool{}
	for _, s := range songs {
		if s.Slug == "merry-go-round-of-life" {
			hasMerry = true
		}
		if s.Slug == "love-me-again" {
			hasLoveMeAgain = true
		}
		if s.Slug == "mia-and-sebs-theme" {
			hasMiaAndSeb = true
		}
		if s.Slug == "someone-like-you" {
			hasSomeoneLikeYou = true
		}
		if s.Slug == "we-malo" {
			hasWeMalo = true
		}
		if s.Slug == "regret" {
			hasRegret = true
		}
		if s.Slug == "the-abyss-pianella-piano" {
			hasTheAbyssPianella = true
		}
		if s.Slug == "the-abyss-the-theorist" {
			hasTheAbyssTheorist = true
		}
		if s.Slug == "rieding-violin-concerto-op35-1" ||
			s.Slug == "rieding-violin-concerto-op35-2" ||
			s.Slug == "rieding-violin-concerto-op35-3" {
			riedingSeen[s.Slug] = true
		}
	}
	if !hasMerry {
		t.Fatalf("expected merry-go-round-of-life in /api/songs")
	}
	if !hasLoveMeAgain {
		t.Fatalf("expected love-me-again in /api/songs")
	}
	if !hasMiaAndSeb {
		t.Fatalf("expected mia-and-sebs-theme in /api/songs")
	}
	if !hasSomeoneLikeYou {
		t.Fatalf("expected someone-like-you in /api/songs")
	}
	if !hasWeMalo {
		t.Fatalf("expected we-malo in /api/songs")
	}
	if !hasRegret {
		t.Fatalf("expected regret in /api/songs")
	}
	if !hasTheAbyssPianella {
		t.Fatalf("expected the-abyss-pianella-piano in /api/songs")
	}
	if !hasTheAbyssTheorist {
		t.Fatalf("expected the-abyss-the-theorist in /api/songs")
	}
	for _, want := range []struct {
		slug    string
		timeSig string
		vfKey   string
	}{
		{"rieding-violin-concerto-op35-1", "4/4", "Bm"},
		{"rieding-violin-concerto-op35-2", "6/8", "G"},
		{"rieding-violin-concerto-op35-3", "4/4", "Bm"},
	} {
		if !riedingSeen[want.slug] {
			t.Fatalf("expected %s in /api/songs", want.slug)
		}
		req = httptest.NewRequest(http.MethodGet, "/api/songs/"+want.slug, nil)
		req.Header.Set("Authorization", "Bearer "+opTok)
		rec = httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d: %s", want.slug, rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if payload["timeSig"] != want.timeSig || payload["vfKey"] != want.vfKey {
			t.Fatalf("unexpected %s metadata: timeSig=%v vfKey=%v", want.slug, payload["timeSig"], payload["vfKey"])
		}
		notes, _ := payload["notes"].([]any)
		if len(notes) == 0 {
			t.Fatalf("expected non-empty notes in %s payload", want.slug)
		}
	}

	// Operator can fetch love-me-again with 4/4 time signature, Gm key signature, and non-empty notes.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/love-me-again", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for love-me-again, got %d: %s", rec.Code, rec.Body.String())
	}
	var lmaPayload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &lmaPayload); err != nil {
		t.Fatal(err)
	}
	if lmaPayload["timeSig"] != "4/4" || lmaPayload["vfKey"] != "Gm" {
		t.Fatalf("unexpected love-me-again metadata: timeSig=%v vfKey=%v", lmaPayload["timeSig"], lmaPayload["vfKey"])
	}
	lmaNotes, _ := lmaPayload["notes"].([]any)
	if len(lmaNotes) == 0 {
		t.Fatalf("expected non-empty notes in love-me-again payload")
	}

	// Operator can fetch someone-like-you with 4/4 time signature, A major key signature, and non-empty notes.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/someone-like-you", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for someone-like-you, got %d: %s", rec.Code, rec.Body.String())
	}
	var slyPayload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &slyPayload); err != nil {
		t.Fatal(err)
	}
	if slyPayload["title"] != "Someone Like You" || slyPayload["timeSig"] != "4/4" || slyPayload["vfKey"] != "A" {
		t.Fatalf("unexpected someone-like-you metadata: title=%v timeSig=%v vfKey=%v", slyPayload["title"], slyPayload["timeSig"], slyPayload["vfKey"])
	}
	slyNotes, _ := slyPayload["notes"].([]any)
	if len(slyNotes) == 0 {
		t.Fatalf("expected non-empty notes in someone-like-you payload")
	}

	// Operator can fetch merry-go-round-of-life with 3/4 time signature and Gm key signature.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/merry-go-round-of-life", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for merry-go-round-of-life, got %d: %s", rec.Code, rec.Body.String())
	}
	var merryPayload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &merryPayload); err != nil {
		t.Fatal(err)
	}
	if merryPayload["timeSig"] != "3/4" || merryPayload["vfKey"] != "Gm" {
		t.Fatalf("unexpected merry-go-round-of-life metadata: timeSig=%v vfKey=%v", merryPayload["timeSig"], merryPayload["vfKey"])
	}

	// Operator can fetch fur-elise with 3/8 time signature, Am key signature, and full rondo payload.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/fur-elise", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for fur-elise, got %d: %s", rec.Code, rec.Body.String())
	}
	var furPayload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &furPayload); err != nil {
		t.Fatal(err)
	}
	if furPayload["timeSig"] != "3/8" || furPayload["vfKey"] != "Am" {
		t.Fatalf("unexpected fur-elise metadata: timeSig=%v vfKey=%v", furPayload["timeSig"], furPayload["vfKey"])
	}
	furNotes, _ := furPayload["notes"].([]any)
	if len(furNotes) == 0 {
		t.Fatalf("expected non-empty notes in fur-elise payload")
	}

	// Operator can fetch infinity-masafet-aman-outro with 4/4 time signature and Em key signature.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/infinity-masafet-aman-outro", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for infinity-masafet-aman-outro, got %d: %s", rec.Code, rec.Body.String())
	}
	var infPayload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &infPayload); err != nil {
		t.Fatal(err)
	}
	if infPayload["timeSig"] != "4/4" || infPayload["vfKey"] != "Em" || infPayload["title"] != "Infinity (Masafet Aman Outro)" {
		t.Fatalf("unexpected infinity-masafet-aman-outro metadata: title=%v timeSig=%v vfKey=%v", infPayload["title"], infPayload["timeSig"], infPayload["vfKey"])
	}
	infNotes, _ := infPayload["notes"].([]any)
	if len(infNotes) == 0 {
		t.Fatalf("expected non-empty notes in infinity-masafet-aman-outro payload")
	}

	// Operator can fetch mia-and-sebs-theme with mid-song timeSigMap/keySigMap and non-empty notes.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/mia-and-sebs-theme", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for mia-and-sebs-theme, got %d: %s", rec.Code, rec.Body.String())
	}
	var miaPayload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &miaPayload); err != nil {
		t.Fatal(err)
	}
	if miaPayload["title"] != "Mia & Sebastian's Theme / Deck the Halls (La La Land)" ||
		miaPayload["timeSig"] != "4/4" ||
		miaPayload["vfKey"] != "C" {
		t.Fatalf("unexpected mia-and-sebs-theme metadata: title=%v timeSig=%v vfKey=%v", miaPayload["title"], miaPayload["timeSig"], miaPayload["vfKey"])
	}
	miaTSMap, _ := miaPayload["timeSigMap"].([]any)
	miaKSMap, _ := miaPayload["keySigMap"].([]any)
	miaNotes, _ := miaPayload["notes"].([]any)
	if len(miaTSMap) != 2 || len(miaKSMap) != 2 || len(miaNotes) == 0 {
		t.Fatalf("expected timeSigMap(2), keySigMap(2), and non-empty notes in mia-and-sebs-theme payload, got ts=%d ks=%d notes=%d", len(miaTSMap), len(miaKSMap), len(miaNotes))
	}

	// Operator can fetch we-malo with 4/4 time signature, Em key signature, and non-empty notes.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/we-malo", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for we-malo, got %d: %s", rec.Code, rec.Body.String())
	}
	var wmPayload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &wmPayload); err != nil {
		t.Fatal(err)
	}
	if wmPayload["title"] != "We Malo" || wmPayload["timeSig"] != "4/4" || wmPayload["vfKey"] != "Em" {
		t.Fatalf("unexpected we-malo metadata: title=%v timeSig=%v vfKey=%v", wmPayload["title"], wmPayload["timeSig"], wmPayload["vfKey"])
	}
	wmNotes, _ := wmPayload["notes"].([]any)
	if len(wmNotes) == 0 {
		t.Fatalf("expected non-empty notes in we-malo payload")
	}

	// Operator can fetch regret with 6/8 time signature, Cm key signature, and non-empty notes.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/regret", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for regret, got %d: %s", rec.Code, rec.Body.String())
	}
	var regretPayload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &regretPayload); err != nil {
		t.Fatal(err)
	}
	if regretPayload["title"] != "Regret" || regretPayload["timeSig"] != "6/8" || regretPayload["vfKey"] != "Cm" {
		t.Fatalf("unexpected regret metadata: title=%v timeSig=%v vfKey=%v", regretPayload["title"], regretPayload["timeSig"], regretPayload["vfKey"])
	}
	regretNotes, _ := regretPayload["notes"].([]any)
	if len(regretNotes) == 0 {
		t.Fatalf("expected non-empty notes in regret payload")
	}

	// Operator can fetch the-abyss-pianella-piano with 4/4 time signature, Cm key signature, and non-empty notes.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/the-abyss-pianella-piano", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for the-abyss-pianella-piano, got %d: %s", rec.Code, rec.Body.String())
	}
	var abyssPianellaPayload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &abyssPianellaPayload); err != nil {
		t.Fatal(err)
	}
	if abyssPianellaPayload["title"] != "The Abyss (Pianella Piano)" || abyssPianellaPayload["timeSig"] != "4/4" || abyssPianellaPayload["vfKey"] != "Cm" {
		t.Fatalf("unexpected the-abyss-pianella-piano metadata: title=%v timeSig=%v vfKey=%v", abyssPianellaPayload["title"], abyssPianellaPayload["timeSig"], abyssPianellaPayload["vfKey"])
	}
	abyssPianellaNotes, _ := abyssPianellaPayload["notes"].([]any)
	if len(abyssPianellaNotes) == 0 {
		t.Fatalf("expected non-empty notes in the-abyss-pianella-piano payload")
	}

	// Operator can fetch the-abyss-the-theorist with 4/4 time signature, Cm key signature, and non-empty notes.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/the-abyss-the-theorist", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for the-abyss-the-theorist, got %d: %s", rec.Code, rec.Body.String())
	}
	var abyssTheoristPayload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &abyssTheoristPayload); err != nil {
		t.Fatal(err)
	}
	if abyssTheoristPayload["title"] != "The Abyss (The Theorist)" ||
		abyssTheoristPayload["artist"] != "The Weeknd feat. Lana Del Rey · The Theorist" ||
		abyssTheoristPayload["folder"] != "Pop Covers" ||
		abyssTheoristPayload["timeSig"] != "4/4" ||
		abyssTheoristPayload["vfKey"] != "Cm" {
		t.Fatalf("unexpected the-abyss-the-theorist metadata: title=%v artist=%v folder=%v timeSig=%v vfKey=%v",
			abyssTheoristPayload["title"], abyssTheoristPayload["artist"], abyssTheoristPayload["folder"], abyssTheoristPayload["timeSig"], abyssTheoristPayload["vfKey"])
	}
	abyssTheoristNotes, _ := abyssTheoristPayload["notes"].([]any)
	if len(abyssTheoristNotes) == 0 {
		t.Fatalf("expected non-empty notes in the-abyss-the-theorist payload")
	}

	// Member cannot access operator endpoint.
	req = httptest.NewRequest(http.MethodGet, "/api/operator/overview", nil)
	req.Header.Set("Authorization", "Bearer "+memTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-operator overview, got %d", rec.Code)
	}

	// Upload a custom song as member, verify operator sees it, verify non-shared user cannot.
	custom := map[string]any{
		"slug":       "autumn-leaves",
		"title":      "Autumn Leaves",
		"artist":     "Joseph Kosma",
		"folder":     "Jazz",
		"instrument": "piano",
		"source":     "MCP · transcribed",
		"keySig":     "G minor",
		"bpm":        110,
		"bars":       4,
		"notes":      [][]any{{0, 1, 67, 1, 88, "G4"}},
	}
	raw, _ := json.Marshal(custom)
	req = httptest.NewRequest(http.MethodPost, "/api/songs", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+memTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on upload, got %d: %s", rec.Code, rec.Body.String())
	}

	// Member can fetch her song.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/autumn-leaves", nil)
	req.Header.Set("Authorization", "Bearer "+memTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for owner song fetch, got %d", rec.Code)
	}

	// Another member without share gets 404.
	other, _ := st.EnsureSystemUser("omar", false)
	otherTok, _, _ := st.CreateDeviceToken(other.ID, "cli")
	req = httptest.NewRequest(http.MethodGet, "/api/songs/autumn-leaves", nil)
	req.Header.Set("Authorization", "Bearer "+otherTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unshared song, got %d", rec.Code)
	}

	// Share with omar -> omar gets 200.
	shareBody, _ := json.Marshal(map[string]any{"users": []string{"omar"}})
	req = httptest.NewRequest(http.MethodPut, "/api/songs/autumn-leaves/sharing", bytes.NewReader(shareBody))
	req.Header.Set("Authorization", "Bearer "+memTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on share, got %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/songs/autumn-leaves", nil)
	req.Header.Set("Authorization", "Bearer "+otherTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for shared song, got %d", rec.Code)
	}

	// Operator overview returns users, disk stats, and all songs.
	req = httptest.NewRequest(http.MethodGet, "/api/operator/overview", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on operator overview, got %d", rec.Code)
	}
}

func TestDemoModeReadOnlyAndAccessible(t *testing.T) {
	srv, _ := newTestServer(t, true)

	// Demo mode returns songs without auth.
	req := httptest.NewRequest(http.MethodGet, "/api/songs", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 in demo mode, got %d", rec.Code)
	}

	// Demo mode blocks invites with 403.
	req = httptest.NewRequest(http.MethodPost, "/api/operator/invites", bytes.NewBufferString(`{"for":"test"}`))
	req.Header.Set("Origin", "http://localhost:8080")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 in demo mode invite creation, got %d", rec.Code)
	}
}

func TestSessionCookieAndCSRF(t *testing.T) {
	srv, st := newTestServer(t, false)
	u, _ := st.EnsureSystemUser("hamza", true)
	tok, exp, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: "moosiq_session", Value: tok, Expires: exp}

	// Missing Origin on POST with cookie must fail CSRF with 403.
	req := httptest.NewRequest(http.MethodPost, "/api/operator/invites", bytes.NewBufferString(`{"for":"Kareem"}`))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without Origin header, got %d", rec.Code)
	}

	// Valid Origin succeeds.
	req = httptest.NewRequest(http.MethodPost, "/api/operator/invites", bytes.NewBufferString(`{"for":"Kareem"}`))
	req.AddCookie(cookie)
	req.Header.Set("Origin", "http://localhost:8080")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 with valid Origin, got %d: %s", rec.Code, rec.Body.String())
	}

	// Log practice session and verify history returns streak + heatmap.
	histBody := `{"slug":"moonlight-sonata-1","song":"Moonlight Sonata (1st Movement)","mode":"Train","hand":"Both","pedal":true,"speed":100,"acc":92,"notes_hit":100,"notes_total":108,"inst":"Concert Grand Piano","duration_sec":240}`
	req = httptest.NewRequest(http.MethodPost, "/api/history", bytes.NewBufferString(histBody))
	req.AddCookie(cookie)
	req.Header.Set("Origin", "http://localhost:8080")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on practice log, got %d: %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/api/history", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on history, got %d", rec.Code)
	}
	var h store.HistorySummary
	if err := json.Unmarshal(rec.Body.Bytes(), &h); err != nil {
		t.Fatal(err)
	}
	if len(h.Heatmap) != 84 || h.StreakDays < 1 || h.AvgAccuracy != 92 {
		t.Fatalf("unexpected history summary: %+v", h)
	}
	_ = time.Second
}

func TestHTTPSHostChallengeCookieUsesRootPath(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	srv, err := server.New(st, server.Config{
		PublicURL:   "https://moosiq.hamzaalsarakbi.com",
		BuildNumber: "test",
		BuildCommit: "abc1234",
	})
	if err != nil {
		t.Fatal(err)
	}
	code, _, err := st.CreateInvite("Operator", "bootstrap", true, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/invites/"+code+"/begin", bytes.NewBufferString(`{"username":"hamza"}`))
	req.Header.Set("Origin", "https://moosiq.hamzaalsarakbi.com")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on invite begin, got %d: %s", rec.Code, rec.Body.String())
	}
	var found *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "__Host-moosiq_wa" {
			found = c
		}
	}
	if found == nil {
		t.Fatalf("expected __Host-moosiq_wa cookie, got %+v", rec.Result().Cookies())
	}
	if found.Path != "/" || !found.Secure || !found.HttpOnly || found.Domain != "" {
		t.Fatalf("__Host- cookie violates RFC 6265bis: %+v", found)
	}
}

type fakeAuthenticator struct {
	rpID       string
	origin     string
	credID     []byte
	userHandle []byte
	priv       *ecdsa.PrivateKey
	signCount  uint32
}

func newFakeAuthenticator(t *testing.T, rpID, origin string, credID []byte) *fakeAuthenticator {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return &fakeAuthenticator{
		rpID:   rpID,
		origin: origin,
		credID: credID,
		priv:   priv,
	}
}

func (a *fakeAuthenticator) createCredential(t *testing.T, beginBody []byte) []byte {
	t.Helper()
	var opts struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
			User      struct {
				ID string `json:"id"`
			} `json:"user"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(beginBody, &opts); err != nil {
		t.Fatalf("decode begin options: %v", err)
	}
	uid, err := base64.RawURLEncoding.DecodeString(opts.PublicKey.User.ID)
	if err != nil {
		t.Fatalf("decode user.id: %v", err)
	}
	a.userHandle = uid

	coseKey, err := cbor.Marshal(map[int]any{
		1:  2,  // EC2
		3:  -7, // ES256
		-1: 1,  // P-256
		-2: a.priv.PublicKey.X.FillBytes(make([]byte, 32)),
		-3: a.priv.PublicKey.Y.FillBytes(make([]byte, 32)),
	})
	if err != nil {
		t.Fatalf("marshal cose key: %v", err)
	}
	rpHash := sha256.Sum256([]byte(a.rpID))
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(0x45) // UP | UV | AT
	authData.Write([]byte{0, 0, 0, 0})
	authData.Write(make([]byte, 16)) // AAGUID
	_ = binary.Write(&authData, binary.BigEndian, uint16(len(a.credID)))
	authData.Write(a.credID)
	authData.Write(coseKey)

	attObj, err := cbor.Marshal(map[string]any{
		"fmt":      "none",
		"attStmt":  map[string]any{},
		"authData": authData.Bytes(),
	})
	if err != nil {
		t.Fatalf("marshal attestation: %v", err)
	}
	clientData, _ := json.Marshal(map[string]any{
		"type":      "webauthn.create",
		"challenge": opts.PublicKey.Challenge,
		"origin":    a.origin,
	})
	body, _ := json.Marshal(map[string]any{
		"id":    base64.RawURLEncoding.EncodeToString(a.credID),
		"rawId": base64.RawURLEncoding.EncodeToString(a.credID),
		"type":  "public-key",
		"response": map[string]any{
			"attestationObject": base64.RawURLEncoding.EncodeToString(attObj),
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
		},
	})
	return body
}

func (a *fakeAuthenticator) signAssertion(t *testing.T, beginBody []byte, overrideHandle []byte) []byte {
	t.Helper()
	var opts struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(beginBody, &opts); err != nil {
		t.Fatalf("decode login begin options: %v", err)
	}
	a.signCount++
	rpHash := sha256.Sum256([]byte(a.rpID))
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(0x05) // UP | UV
	_ = binary.Write(&authData, binary.BigEndian, a.signCount)

	clientData, _ := json.Marshal(map[string]any{
		"type":      "webauthn.get",
		"challenge": opts.PublicKey.Challenge,
		"origin":    a.origin,
	})
	cdHash := sha256.Sum256(clientData)
	signed := append(append([]byte{}, authData.Bytes()...), cdHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, a.priv, digest[:])
	if err != nil {
		t.Fatalf("sign assertion: %v", err)
	}
	handle := a.userHandle
	if overrideHandle != nil {
		handle = overrideHandle
	}
	body, _ := json.Marshal(map[string]any{
		"id":    base64.RawURLEncoding.EncodeToString(a.credID),
		"rawId": base64.RawURLEncoding.EncodeToString(a.credID),
		"type":  "public-key",
		"response": map[string]any{
			"authenticatorData": base64.RawURLEncoding.EncodeToString(authData.Bytes()),
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"signature":         base64.RawURLEncoding.EncodeToString(sig),
			"userHandle":        base64.RawURLEncoding.EncodeToString(handle),
		},
	})
	return body
}

func findCookie(t *testing.T, cookies []*http.Cookie, name string) *http.Cookie {
	t.Helper()
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("missing cookie %q in %+v", name, cookies)
	return nil
}

func TestInvitePasskeyRegisterAndLogin(t *testing.T) {
	srv, st := newTestServer(t, false)
	code, _, err := st.CreateInvite("Hamza", "bootstrap", true, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Invite begin + finish.
	req := httptest.NewRequest(http.MethodPost, "/api/invites/"+code+"/begin", bytes.NewBufferString(`{"username":"hamza"}`))
	req.Header.Set("Origin", "http://localhost:8080")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on invite begin, got %d: %s", rec.Code, rec.Body.String())
	}
	waCookie := findCookie(t, rec.Result().Cookies(), "moosiq_wa")

	auth := newFakeAuthenticator(t, "localhost", "http://localhost:8080", []byte("invite-cred-0001"))
	attBody := auth.createCredential(t, rec.Body.Bytes())

	req = httptest.NewRequest(http.MethodPost, "/api/invites/"+code+"/finish", bytes.NewReader(attBody))
	req.Header.Set("Origin", "http://localhost:8080")
	req.AddCookie(waCookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on invite finish, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Discoverable passkey login begin + finish with the invite-created passkey.
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login/begin", nil)
	req.Header.Set("Origin", "http://localhost:8080")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on login begin, got %d: %s", rec.Code, rec.Body.String())
	}
	loginCookie := findCookie(t, rec.Result().Cookies(), "moosiq_wa")

	assertBody := auth.signAssertion(t, rec.Body.Bytes(), nil)
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login/finish", bytes.NewReader(assertBody))
	req.Header.Set("Origin", "http://localhost:8080")
	req.AddCookie(loginCookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on login finish, got %d: %s", rec.Code, rec.Body.String())
	}
	var loginResp struct {
		User store.User `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &loginResp); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if loginResp.User.Username != "hamza" {
		t.Fatalf("expected user hamza, got %+v", loginResp.User)
	}
	sessCookie := findCookie(t, rec.Result().Cookies(), "moosiq_session")
	if sessCookie.Value == "" {
		t.Fatal("expected non-empty session cookie")
	}

	// 3. Wrong userHandle must be rejected.
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login/begin", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	badCookie := findCookie(t, rec.Result().Cookies(), "moosiq_wa")
	badAssert := auth.signAssertion(t, rec.Body.Bytes(), []byte("wrong-user-handle"))
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login/finish", bytes.NewReader(badAssert))
	req.AddCookie(badCookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for mismatched userHandle, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Add a second passkey from settings and sign in with it.
	req = httptest.NewRequest(http.MethodPost, "/api/me/passkeys/begin", nil)
	req.Header.Set("Origin", "http://localhost:8080")
	req.AddCookie(sessCookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on add passkey begin, got %d: %s", rec.Code, rec.Body.String())
	}
	addCookie := findCookie(t, rec.Result().Cookies(), "moosiq_wa")
	secondAuth := newFakeAuthenticator(t, "localhost", "http://localhost:8080", []byte("second-cred-0002"))
	secondAtt := secondAuth.createCredential(t, rec.Body.Bytes())
	if !bytes.Equal(secondAuth.userHandle, auth.userHandle) {
		t.Fatalf("expected add-passkey to reuse user's WebAuthn handle")
	}

	req = httptest.NewRequest(http.MethodPost, "/api/me/passkeys/finish", bytes.NewReader(secondAtt))
	req.Header.Set("Origin", "http://localhost:8080")
	req.AddCookie(sessCookie)
	req.AddCookie(addCookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on add passkey finish, got %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/auth/login/begin", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	secondLoginCookie := findCookie(t, rec.Result().Cookies(), "moosiq_wa")
	secondAssert := secondAuth.signAssertion(t, rec.Body.Bytes(), nil)
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login/finish", bytes.NewReader(secondAssert))
	req.AddCookie(secondLoginCookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on login with second passkey, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestLegacyInvitePasskeyBackfillsUserHandleAndMigratesSchema(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "moosiq.db")

	// Simulate an existing production database created before passkeys.user_handle existed.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	_, err = rawDB.Exec(`
CREATE TABLE users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT NOT NULL UNIQUE,
	is_operator INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	last_seen_at INTEGER NOT NULL
);
CREATE TABLE passkeys (
	id TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	credential_json BLOB NOT NULL,
	created_at INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL
);`)
	if err != nil {
		_ = rawDB.Close()
		t.Fatalf("create legacy schema: %v", err)
	}
	_ = rawDB.Close()

	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open migrated store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	srv, err := server.New(st, server.Config{
		PublicURL:   "http://localhost:8080",
		BuildNumber: "test",
		BuildCommit: "abc1234",
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	// Register a passkey via invite, then simulate pre-fix state: NULL user_handle in DB
	// and an 8-byte synthetic UnixNano userHandle stored on the device.
	code, _, err := st.CreateInvite("Hamza", "bootstrap", true, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/invites/"+code+"/begin", bytes.NewBufferString(`{"username":"hamza"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	waCookie := findCookie(t, rec.Result().Cookies(), "moosiq_wa")
	auth := newFakeAuthenticator(t, "localhost", "http://localhost:8080", []byte("legacy-cred-0001"))
	attBody := auth.createCredential(t, rec.Body.Bytes())
	req = httptest.NewRequest(http.MethodPost, "/api/invites/"+code+"/finish", bytes.NewReader(attBody))
	req.AddCookie(waCookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on invite finish, got %d: %s", rec.Code, rec.Body.String())
	}

	// Clear user_handle in DB to reproduce a pre-fix passkey row, and set device handle to 8-byte tmpID.
	legacyHandle := make([]byte, 8)
	binary.BigEndian.PutUint64(legacyHandle, uint64(time.Now().UnixNano()))
	auth.userHandle = legacyHandle
	rawDB2, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rawDB2.Exec(`UPDATE passkeys SET user_handle = NULL`); err != nil {
		_ = rawDB2.Close()
		t.Fatal(err)
	}
	_ = rawDB2.Close()

	// 1. First login succeeds and backfills passkeys.user_handle.
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login/begin", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	loginCookie := findCookie(t, rec.Result().Cookies(), "moosiq_wa")
	assertBody := auth.signAssertion(t, rec.Body.Bytes(), nil)
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login/finish", bytes.NewReader(assertBody))
	req.AddCookie(loginCookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on legacy passkey login, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify user_handle was persisted.
	_, pk, err := st.FindUserByPasskeyID(base64.RawURLEncoding.EncodeToString(auth.credID))
	if err != nil {
		t.Fatalf("find passkey after backfill: %v", err)
	}
	if !bytes.Equal(pk.UserHandle, legacyHandle) {
		t.Fatalf("expected backfilled user_handle %x, got %x", legacyHandle, pk.UserHandle)
	}

	// 2. Subsequent login with a different 8-byte handle must fail now that user_handle is pinned.
	otherHandle := make([]byte, 8)
	binary.BigEndian.PutUint64(otherHandle, uint64(999999999))
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login/begin", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	loginCookie2 := findCookie(t, rec.Result().Cookies(), "moosiq_wa")
	badAssert := auth.signAssertion(t, rec.Body.Bytes(), otherHandle)
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login/finish", bytes.NewReader(badAssert))
	req.AddCookie(loginCookie2)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for mismatched handle after backfill, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestOudBuiltinsCustomUploadAndMasteryHistory(t *testing.T) {
	srv, st := newTestServer(t, false)
	u, err := st.EnsureSystemUser("hamza", true)
	if err != nil {
		t.Fatal(err)
	}
	tok, _, err := st.CreateDeviceToken(u.ID, "cli")
	if err != nil {
		t.Fatal(err)
	}

	// 1. Seeded built-ins include all 10 oud songs via GET /api/songs and GET /api/songs/{slug}.
	req := httptest.NewRequest(http.MethodGet, "/api/songs?scope=mine", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/songs, got %d: %s", rec.Code, rec.Body.String())
	}
	var songs []store.SongSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &songs); err != nil {
		t.Fatal(err)
	}
	oudSlugs := map[string]bool{}
	for _, s := range songs {
		if s.Instrument == "oud" {
			oudSlugs[s.Slug] = true
		}
	}
	if len(oudSlugs) != 10 {
		t.Fatalf("expected 10 seeded oud songs, got %d (%v)", len(oudSlugs), oudSlugs)
	}

	for _, slug := range []string{"al-rozana", "bint-el-shalabiya", "lamma-bada-yatathanna", "maqam-sikah-drill"} {
		req = httptest.NewRequest(http.MethodGet, "/api/songs/"+slug, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec = httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for builtin oud song %s, got %d", slug, rec.Code)
		}
	}

	// 2. Upload custom oud song with fractional quarter-tone MIDI values (51.5, 63.5) and verify exact round-trip.
	customOud := map[string]any{
		"slug":       "custom-bayati-etude",
		"title":      "Custom Bayati Etude",
		"artist":     "Traditional",
		"folder":     "Traditional Arabic",
		"instrument": "oud",
		"source":     "CLI · upload",
		"keySig":     "Bayati on D",
		"maqam":      "Bayati (D)",
		"timeSig":    "4/4",
		"bpm":        80,
		"bars":       2,
		"notes": [][]any{
			{0, 1, 50, 1, 92, "D3", 2},
			{1, 1, 51.5, 1, 90, "Ed3", 2},
			{2, 1, 53, 1, 90, "F3", 2},
			{3, 1, 63.5, 1, 94, "Ed4", 0},
		},
	}
	raw, _ := json.Marshal(customOud)
	req = httptest.NewRequest(http.MethodPost, "/api/songs", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on custom oud upload, got %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/songs/custom-bayati-etude", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on custom oud fetch, got %d", rec.Code)
	}
	var fetched map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &fetched); err != nil {
		t.Fatal(err)
	}
	notes, _ := fetched["notes"].([]any)
	if len(notes) != 4 {
		t.Fatalf("expected 4 notes round-tripped, got %d", len(notes))
	}
	n1, _ := notes[1].([]any)
	n3, _ := notes[3].([]any)
	if n1[2] != 51.5 || n3[2] != 63.5 {
		t.Fatalf("expected exact fractional MIDI 51.5 and 63.5, got %v and %v", n1[2], n3[2])
	}

	// 3. Logging an oud practice session populates SongMastery.Oud in GET /api/history.
	histBody := `{"slug":"al-rozana","song":"Al Rozana","mode":"Train","hand":"Oud","pedal":false,"speed":100,"acc":94,"notes_hit":36,"notes_total":38,"inst":"Arabic Oud (Studio Sampled)","duration_sec":180}`
	req = httptest.NewRequest(http.MethodPost, "/api/history", bytes.NewBufferString(histBody))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on oud practice log, got %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/history", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on history fetch, got %d", rec.Code)
	}
	var h store.HistorySummary
	if err := json.Unmarshal(rec.Body.Bytes(), &h); err != nil {
		t.Fatal(err)
	}
	foundOud := false
	for _, m := range h.Mastery {
		if m.Slug == "al-rozana" {
			foundOud = true
			if m.Oud != 94 {
				t.Fatalf("expected SongMastery.Oud == 94, got %+v", m)
			}
		}
	}
	if !foundOud {
		t.Fatalf("expected al-rozana in mastery list, got %+v", h.Mastery)
	}
}

func TestPianoCourseBuiltinsSeededAndPracticeUpdatesBestAcc(t *testing.T) {
	srv, st := newTestServer(t, false)
	u, err := st.EnsureSystemUser("hamza", true)
	if err != nil {
		t.Fatal(err)
	}
	tok, _, err := st.CreateDeviceToken(u.ID, "ipad")
	if err != nil {
		t.Fatal(err)
	}

	expectedSlugs := []string{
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

	// 1. All 12 piano course lessons are seeded and returned by GET /api/songs.
	req := httptest.NewRequest(http.MethodGet, "/api/songs?scope=mine", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/songs, got %d: %s", rec.Code, rec.Body.String())
	}
	var songs []store.SongSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &songs); err != nil {
		t.Fatal(err)
	}
	bySlug := map[string]store.SongSummary{}
	for _, s := range songs {
		bySlug[s.Slug] = s
	}
	for _, slug := range expectedSlugs {
		s, ok := bySlug[slug]
		if !ok {
			t.Fatalf("expected seeded piano course %s in /api/songs", slug)
		}
		if s.Instrument != "piano" || s.Folder != "Piano Courses" {
			t.Fatalf("unexpected metadata for %s: instrument=%q folder=%q", slug, s.Instrument, s.Folder)
		}
		// Fetch full score via GET /api/songs/{slug}.
		req = httptest.NewRequest(http.MethodGet, "/api/songs/"+slug, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec = httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on /api/songs/%s, got %d", slug, rec.Code)
		}
	}

	// 2. Posting a practice session updates bestAcc in GET /api/songs and mastery in GET /api/history.
	histBody := `{"slug":"piano-five-finger-c","song":"C Position Five-Finger Patterns","mode":"Train","hand":"Both","pedal":false,"speed":100,"acc":91,"notes_hit":58,"notes_total":64,"inst":"Concert Grand Piano","duration_sec":140}`
	req = httptest.NewRequest(http.MethodPost, "/api/history", bytes.NewBufferString(histBody))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on practice log, got %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/songs?scope=mine", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/songs after practice, got %d", rec.Code)
	}
	var updatedSongs []store.SongSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &updatedSongs); err != nil {
		t.Fatal(err)
	}
	foundAcc := -1
	for _, s := range updatedSongs {
		if s.Slug == "piano-five-finger-c" {
			foundAcc = s.BestAcc
		}
	}
	if foundAcc != 91 {
		t.Fatalf("expected piano-five-finger-c bestAcc == 91, got %d", foundAcc)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/history", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/history, got %d", rec.Code)
	}
	var h store.HistorySummary
	if err := json.Unmarshal(rec.Body.Bytes(), &h); err != nil {
		t.Fatal(err)
	}
	foundMastery := false
	for _, m := range h.Mastery {
		if m.Slug == "piano-five-finger-c" {
			foundMastery = true
			if m.Both != 91 {
				t.Fatalf("expected SongMastery.Both == 91 for piano-five-finger-c, got %+v", m)
			}
		}
	}
	if !foundMastery {
		t.Fatalf("expected piano-five-finger-c in mastery list, got %+v", h.Mastery)
	}
}

func TestUpgradeExistingDatabaseSeedsAllBuiltins(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "moosiq.db")

	// Construct a pre-upgrade SQLite DB (without songs.instrument) holding an existing user,
	// passkey, device, practice history, 4 stale built-ins, a custom song, and a colliding fur-elise.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	now := time.Now().UTC().Unix()
	_, err = rawDB.Exec(`
CREATE TABLE users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT NOT NULL UNIQUE,
	is_operator INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	last_seen_at INTEGER NOT NULL
);
CREATE TABLE passkeys (
	id TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	credential_json BLOB NOT NULL,
	user_handle BLOB,
	created_at INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL
);
CREATE TABLE devices (
	id TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	token_hash TEXT NOT NULL UNIQUE,
	created_at INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL,
	last_action TEXT NOT NULL DEFAULT ''
);
CREATE TABLE songs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	slug TEXT NOT NULL UNIQUE,
	owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	artist TEXT NOT NULL,
	folder TEXT NOT NULL DEFAULT 'Library',
	source TEXT NOT NULL DEFAULT 'Uploaded',
	key_sig TEXT NOT NULL DEFAULT '',
	vf_key TEXT NOT NULL DEFAULT '',
	bpm REAL NOT NULL DEFAULT 90,
	bars INTEGER NOT NULL DEFAULT 8,
	size_bytes INTEGER NOT NULL DEFAULT 0,
	blob_sha256 TEXT NOT NULL,
	is_builtin INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);
CREATE TABLE practice_sessions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	song_slug TEXT NOT NULL,
	song_title TEXT NOT NULL,
	mode TEXT NOT NULL,
	hand TEXT NOT NULL,
	pedal INTEGER NOT NULL DEFAULT 0,
	speed_pct INTEGER NOT NULL DEFAULT 100,
	accuracy_pct INTEGER NOT NULL DEFAULT 0,
	notes_hit INTEGER NOT NULL DEFAULT 0,
	notes_total INTEGER NOT NULL DEFAULT 0,
	instrument_sound TEXT NOT NULL DEFAULT 'Concert Grand Piano',
	duration_sec INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);`)
	if err != nil {
		_ = rawDB.Close()
		t.Fatalf("create legacy schema: %v", err)
	}

	writeLegacyBlob := func(payload map[string]any) (string, int64) {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		hexSum := hex.EncodeToString(sum[:])
		blobFile := filepath.Join(dir, "blobs", hexSum[:2], hexSum+".json")
		if err := os.MkdirAll(filepath.Dir(blobFile), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(blobFile, raw, 0o640); err != nil {
			t.Fatal(err)
		}
		return hexSum, int64(len(raw))
	}

	// Insert system user + two non-operator users.
	if _, err := rawDB.Exec(
		`INSERT INTO users (id, username, is_operator, created_at, last_seen_at) VALUES (1, 'moosiq', 0, ?, ?), (2, 'sara', 0, ?, ?), (3, 'omar', 0, ?, ?)`,
		now, now, now, now, now, now,
	); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	// Existing passkey and device tokens for sara and omar.
	saraTok := "mq_sara_existing_device_token_0001"
	omarTok := "mq_omar_existing_device_token_0002"
	if _, err := rawDB.Exec(
		`INSERT INTO passkeys (id, user_id, name, credential_json, user_handle, created_at, last_used_at) VALUES ('pk-sara-1', 2, 'iPad', '{}', X'01020304', ?, ?)`,
		now, now,
	); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	if _, err := rawDB.Exec(
		`INSERT INTO devices (id, user_id, name, token_hash, created_at, last_used_at, last_action) VALUES ('dev-sara', 2, 'sara-cli', ?, ?, ?, 'upload'), ('dev-omar', 3, 'omar-cli', ?, ?, ?, 'ls')`,
		store.HashToken(saraTok), now, now, store.HashToken(omarTok), now, now,
	); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}

	// Insert the 4 original built-ins with stale metadata and payloads.
	for _, slug := range []string{"moonlight-sonata-1", "cornfield-chase", "clair-de-lune", "nuvole-bianche"} {
		sha, sz := writeLegacyBlob(map[string]any{
			"slug":   slug,
			"title":  "Stale " + slug,
			"artist": "Old Artist",
			"bpm":    60,
			"bars":   1,
			"notes":  [][]any{{0, 1, 60, 1, 80, "C4"}},
		})
		if _, err := rawDB.Exec(
			`INSERT INTO songs (slug, owner_id, title, artist, folder, source, key_sig, vf_key, bpm, bars, size_bytes, blob_sha256, is_builtin, created_at, updated_at)
			 VALUES (?, 1, ?, 'Old Artist', 'Starter', 'Built-in', 'C major', 'C', 60, 1, ?, ?, 1, ?, ?)`,
			slug, "Stale "+slug, sz, sha, now, now,
		); err != nil {
			_ = rawDB.Close()
			t.Fatal(err)
		}
	}

	// Custom user-uploaded song that must survive upgrade untouched.
	customSHA, customSize := writeLegacyBlob(map[string]any{
		"slug":   "sara-custom-etude",
		"title":  "Sara Custom Etude",
		"artist": "Sara",
		"folder": "My Songs",
		"bpm":    96,
		"bars":   2,
		"notes":  [][]any{{0, 1, 64, 1, 85, "E4"}},
	})
	if _, err := rawDB.Exec(
		`INSERT INTO songs (slug, owner_id, title, artist, folder, source, key_sig, vf_key, bpm, bars, size_bytes, blob_sha256, is_builtin, created_at, updated_at)
		 VALUES ('sara-custom-etude', 2, 'Sara Custom Etude', 'Sara', 'My Songs', 'Uploaded', 'C major', 'C', 96, 2, ?, ?, 0, ?, ?)`,
		customSize, customSHA, now, now,
	); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}

	// User-uploaded song colliding with newly added built-in slug "fur-elise".
	collideSHA, collideSize := writeLegacyBlob(map[string]any{
		"slug":   "fur-elise",
		"title":  "Sara Draft Fur Elise",
		"artist": "Sara",
		"folder": "My Songs",
		"bpm":    90,
		"bars":   1,
		"notes":  [][]any{{0, 1, 76, 1, 80, "E5"}},
	})
	if _, err := rawDB.Exec(
		`INSERT INTO songs (slug, owner_id, title, artist, folder, source, key_sig, vf_key, bpm, bars, size_bytes, blob_sha256, is_builtin, created_at, updated_at)
		 VALUES ('fur-elise', 2, 'Sara Draft Fur Elise', 'Sara', 'My Songs', 'Uploaded', 'A minor', 'Am', 90, 1, ?, ?, 0, ?, ?)`,
		collideSize, collideSHA, now, now,
	); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}

	// Existing practice session referencing a built-in slug.
	if _, err := rawDB.Exec(
		`INSERT INTO practice_sessions (user_id, song_slug, song_title, mode, hand, pedal, speed_pct, accuracy_pct, notes_hit, notes_total, instrument_sound, duration_sec, created_at)
		 VALUES (2, 'moonlight-sonata-1', 'Moonlight Sonata (1st Movement)', 'Train', 'Both', 1, 100, 88, 44, 50, 'Concert Grand Piano', 180, ?)`,
		now,
	); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	_ = rawDB.Close()

	// Reopen through store.Open + server.New (non-demo mode) to run migration and builtin seeding.
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("reopen upgraded store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	srv, err := server.New(st, server.Config{
		PublicURL:   "http://localhost:8080",
		BuildNumber: "test",
		BuildCommit: "fc5212f",
		DemoMode:    false,
	})
	if err != nil {
		t.Fatalf("new server after upgrade: %v", err)
	}

	// Assert GET /api/songs?scope=mine for existing non-operator user sara.
	req := httptest.NewRequest(http.MethodGet, "/api/songs?scope=mine", nil)
	req.Header.Set("Authorization", "Bearer "+saraTok)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/songs?scope=mine, got %d: %s", rec.Code, rec.Body.String())
	}
	var saraSongs []store.SongSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &saraSongs); err != nil {
		t.Fatal(err)
	}

	expectedBuiltins, err := builtin.Load()
	if err != nil {
		t.Fatalf("load embedded builtins: %v", err)
	}
	wantBuiltins := len(expectedBuiltins)
	if wantBuiltins < 28 {
		t.Fatalf("expected at least 28 embedded built-ins, got %d", wantBuiltins)
	}

	bySlug := map[string]store.SongSummary{}
	builtinCount := 0
	oudCount := 0
	courseCount := 0
	for _, s := range saraSongs {
		bySlug[s.Slug] = s
		if s.IsBuiltin {
			builtinCount++
			if s.Instrument == "oud" {
				oudCount++
			}
			if s.Folder == "Piano Courses" {
				courseCount++
			}
		}
	}
	if builtinCount != wantBuiltins {
		t.Fatalf("expected %d built-in songs after upgrade, got %d (total=%d)", wantBuiltins, builtinCount, len(saraSongs))
	}
	if oudCount < 10 {
		t.Fatalf("expected at least 10 built-in oud songs, got %d", oudCount)
	}
	if courseCount != 12 {
		t.Fatalf("expected 12 built-in piano course lessons, got %d", courseCount)
	}
	for _, entry := range expectedBuiltins {
		got, ok := bySlug[entry.Song.Slug]
		if !ok || !got.IsBuiltin || got.Owner != "moosiq" {
			t.Fatalf("expected built-in %s owned by moosiq, got ok=%v summary=%+v", entry.Song.Slug, ok, got)
		}
	}

	// Colliding fur-elise must be promoted to builtin owned by moosiq.
	fur, ok := bySlug["fur-elise"]
	if !ok {
		t.Fatal("missing fur-elise in sara's song list")
	}
	if !fur.IsBuiltin || fur.Owner != "moosiq" {
		t.Fatalf("expected fur-elise promoted to builtin owned by moosiq, got builtin=%v owner=%q", fur.IsBuiltin, fur.Owner)
	}

	// Stale moonlight-sonata-1 must have updated metadata and retain practice bestAcc.
	moon, ok := bySlug["moonlight-sonata-1"]
	if !ok || moon.Title == "Stale moonlight-sonata-1" || moon.BestAcc != 88 {
		t.Fatalf("expected refreshed moonlight-sonata-1 with bestAcc=88, got %+v", moon)
	}

	// Custom user song must be preserved with default piano instrument.
	custom, ok := bySlug["sara-custom-etude"]
	if !ok || custom.IsBuiltin || custom.Owner != "sara" || custom.Instrument != "piano" {
		t.Fatalf("expected preserved custom song owned by sara with instrument=piano, got %+v", custom)
	}

	// Second non-operator user (omar) must also see all 28 built-ins including promoted fur-elise.
	req = httptest.NewRequest(http.MethodGet, "/api/songs?scope=mine", nil)
	req.Header.Set("Authorization", "Bearer "+omarTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for omar /api/songs, got %d", rec.Code)
	}
	var omarSongs []store.SongSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &omarSongs); err != nil {
		t.Fatal(err)
	}
	if len(omarSongs) != wantBuiltins {
		t.Fatalf("expected omar to see all %d built-ins, got %d", wantBuiltins, len(omarSongs))
	}
	omarHasFur := false
	for _, s := range omarSongs {
		if s.Slug == "fur-elise" && s.IsBuiltin && s.Owner == "moosiq" {
			omarHasFur = true
		}
	}
	if !omarHasFur {
		t.Fatal("expected omar to see promoted builtin fur-elise")
	}

	// Promoted fur-elise must be protected from DELETE (400 builtin_song).
	req = httptest.NewRequest(http.MethodDelete, "/api/songs/fur-elise", nil)
	req.Header.Set("Authorization", "Bearer "+saraTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !bytes.Contains(rec.Body.Bytes(), []byte("builtin_song")) {
		t.Fatalf("expected 400 builtin_song on DELETE /api/songs/fur-elise, got %d: %s", rec.Code, rec.Body.String())
	}

	// Non-builtin user trying to overwrite another user's song or a built-in via overwrite=true must get 409.
	overwriteBody, _ := json.Marshal(map[string]any{
		"slug":   "fur-elise",
		"title":  "Hijacked",
		"artist": "Sara",
		"bpm":    100,
		"bars":   1,
		"notes":  [][]any{{0, 1, 60, 1, 80, "C4"}},
	})
	req = httptest.NewRequest(http.MethodPost, "/api/songs?overwrite=true", bytes.NewReader(overwriteBody))
	req.Header.Set("Authorization", "Bearer "+saraTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 overwriting builtin fur-elise, got %d: %s", rec.Code, rec.Body.String())
	}

	otherOverwriteBody, _ := json.Marshal(map[string]any{
		"slug":   "sara-custom-etude",
		"title":  "Hijacked Custom",
		"artist": "Omar",
		"bpm":    100,
		"bars":   1,
		"notes":  [][]any{{0, 1, 60, 1, 80, "C4"}},
	})
	req = httptest.NewRequest(http.MethodPost, "/api/songs?overwrite=true", bytes.NewReader(otherOverwriteBody))
	req.Header.Set("Authorization", "Bearer "+omarTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 overwriting another user's song, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify updated built-in payloads and preserved custom song payload.
	for _, tc := range []struct {
		slug    string
		timeSig string
		vfKey   string
	}{
		{"merry-go-round-of-life", "3/4", "Gm"},
		{"piano-five-finger-c", "4/4", "C"},
	} {
		req = httptest.NewRequest(http.MethodGet, "/api/songs/"+tc.slug, nil)
		req.Header.Set("Authorization", "Bearer "+saraTok)
		rec = httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on /api/songs/%s, got %d", tc.slug, rec.Code)
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if payload["timeSig"] != tc.timeSig || payload["vfKey"] != tc.vfKey {
			t.Fatalf("unexpected payload for %s: timeSig=%v vfKey=%v", tc.slug, payload["timeSig"], payload["vfKey"])
		}
	}

	req = httptest.NewRequest(http.MethodGet, "/api/songs/sara-custom-etude", nil)
	req.Header.Set("Authorization", "Bearer "+saraTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on preserved custom song, got %d", rec.Code)
	}

	// Verify practice history, passkeys, and devices survived upgrade.
	req = httptest.NewRequest(http.MethodGet, "/api/history", nil)
	req.Header.Set("Authorization", "Bearer "+saraTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/history, got %d", rec.Code)
	}
	var hist store.HistorySummary
	if err := json.Unmarshal(rec.Body.Bytes(), &hist); err != nil {
		t.Fatal(err)
	}
	if len(hist.Sessions) != 1 || hist.Sessions[0].SongSlug != "moonlight-sonata-1" || hist.Sessions[0].AccuracyPct != 88 {
		t.Fatalf("expected preserved practice session, got %+v", hist.Sessions)
	}
	pks, err := st.ListPasskeys(2)
	if err != nil || len(pks) != 1 || pks[0].ID != "pk-sara-1" {
		t.Fatalf("expected preserved passkey, got %+v (err=%v)", pks, err)
	}
	devs, err := st.ListDevices(2)
	if err != nil || len(devs) != 1 || devs[0].ID != "dev-sara" {
		t.Fatalf("expected preserved device, got %+v (err=%v)", devs, err)
	}

	// Idempotent restart: calling server.New twice more leaves the exact same 28 built-ins.
	for i := 0; i < 2; i++ {
		srv2, err := server.New(st, server.Config{
			PublicURL:   "http://localhost:8080",
			BuildNumber: "test",
			BuildCommit: "fc5212f",
			DemoMode:    false,
		})
		if err != nil {
			t.Fatalf("restart %d: %v", i+1, err)
		}
		req = httptest.NewRequest(http.MethodGet, "/api/songs?scope=mine", nil)
		req.Header.Set("Authorization", "Bearer "+omarTok)
		rec = httptest.NewRecorder()
		srv2.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("restart %d /api/songs: %d", i+1, rec.Code)
		}
		var restartSongs []store.SongSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &restartSongs); err != nil {
			t.Fatal(err)
		}
		if len(restartSongs) != wantBuiltins {
			t.Fatalf("restart %d: expected %d built-ins, got %d", i+1, wantBuiltins, len(restartSongs))
		}
	}
}

func TestOperatorDeleteUserAuthAndSafeguards(t *testing.T) {
	srv, st := newTestServer(t, false)
	op, err := st.EnsureSystemUser("hamza", true)
	if err != nil {
		t.Fatal(err)
	}
	opTok, _, err := st.CreateDeviceToken(op.ID, "mac")
	if err != nil {
		t.Fatal(err)
	}
	opSess, opExp, err := st.CreateSession(op.ID)
	if err != nil {
		t.Fatal(err)
	}
	opCookie := &http.Cookie{Name: "moosiq_session", Value: opSess, Expires: opExp}

	member, err := st.EnsureSystemUser("sara", false)
	if err != nil {
		t.Fatal(err)
	}
	memTok, _, err := st.CreateDeviceToken(member.ID, "ipad")
	if err != nil {
		t.Fatal(err)
	}

	// 1. Unauthenticated returns 401.
	req := httptest.NewRequest(http.MethodDelete, "/api/operator/users/sara", nil)
	req.Header.Set("Origin", "http://localhost:8080")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Non-operator member returns 403.
	req = httptest.NewRequest(http.MethodDelete, "/api/operator/users/sara", nil)
	req.Header.Set("Authorization", "Bearer "+memTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 non-operator, got %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Cookie-authenticated operator without Origin returns 403 bad_origin.
	req = httptest.NewRequest(http.MethodDelete, "/api/operator/users/sara", nil)
	req.AddCookie(opCookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !bytes.Contains(rec.Body.Bytes(), []byte("bad_origin")) {
		t.Fatalf("expected 403 bad_origin, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Demo mode returns 403 demo_mode.
	demoSrv, demoSt := newTestServer(t, true)
	if _, err := demoSt.EnsureSystemUser("sara", false); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodDelete, "/api/operator/users/sara", nil)
	req.Header.Set("Origin", "http://localhost:8080")
	rec = httptest.NewRecorder()
	demoSrv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !bytes.Contains(rec.Body.Bytes(), []byte("demo_mode")) {
		t.Fatalf("expected 403 demo_mode, got %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Deleting self returns 400 self_delete.
	req = httptest.NewRequest(http.MethodDelete, "/api/operator/users/hamza", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !bytes.Contains(rec.Body.Bytes(), []byte("self_delete")) {
		t.Fatalf("expected 400 self_delete, got %d: %s", rec.Code, rec.Body.String())
	}

	// 6. Deleting system user "moosiq" returns 400 system_user and built-ins stay intact.
	req = httptest.NewRequest(http.MethodDelete, "/api/operator/users/moosiq", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !bytes.Contains(rec.Body.Bytes(), []byte("system_user")) {
		t.Fatalf("expected 400 system_user for moosiq, got %d: %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/api/songs/moonlight-sonata-1", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected builtin moonlight-sonata-1 intact, got %d", rec.Code)
	}

	// 7. Deleting a user who owns a builtin song returns 400 system_user.
	builtinOwner, err := st.EnsureSystemUser("curator", false)
	if err != nil {
		t.Fatal(err)
	}
	builtinSongRaw, _ := json.Marshal(map[string]any{
		"slug":   "curator-builtin",
		"title":  "Curator Builtin",
		"artist": "System",
		"bpm":    90,
		"bars":   1,
		"notes":  [][]any{{0, 1, 60, 1, 80, "C4"}},
	})
	if _, err := st.UpsertSong(builtinOwner.ID, builtinSongRaw, true, true); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodDelete, "/api/operator/users/curator", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !bytes.Contains(rec.Body.Bytes(), []byte("system_user")) {
		t.Fatalf("expected 400 system_user for builtin owner, got %d: %s", rec.Code, rec.Body.String())
	}

	// 8. Deleting the sole operator via store returns ErrLastOperator.
	if _, err := st.DeleteUser("hamza", store.DeleteUserOptions{RevokeOpenInvites: true}); err != store.ErrLastOperator {
		t.Fatalf("expected ErrLastOperator deleting sole operator, got %v", err)
	}

	// 9. Deleting a second operator succeeds when at least two operators exist.
	if _, err := st.EnsureSystemUser("nadia", true); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodDelete, "/api/operator/users/nadia", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting second operator, got %d: %s", rec.Code, rec.Body.String())
	}

	// 10. Deleting unknown username returns 404 not_found.
	req = httptest.NewRequest(http.MethodDelete, "/api/operator/users/nobody", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || !bytes.Contains(rec.Body.Bytes(), []byte("not_found")) {
		t.Fatalf("expected 404 not_found, got %d: %s", rec.Code, rec.Body.String())
	}

	// 11. Invalid ?songs=bogus returns 400 invalid_option.
	req = httptest.NewRequest(http.MethodDelete, "/api/operator/users/sara?songs=bogus", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !bytes.Contains(rec.Body.Bytes(), []byte("invalid_option")) {
		t.Fatalf("expected 400 invalid_option, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestOperatorDeleteUserCascadesAuthDataAndOrphanBlobs(t *testing.T) {
	srv, st := newTestServer(t, false)
	op, err := st.EnsureSystemUser("hamza", true)
	if err != nil {
		t.Fatal(err)
	}
	opTok, _, err := st.CreateDeviceToken(op.ID, "mac")
	if err != nil {
		t.Fatal(err)
	}
	omar, err := st.EnsureSystemUser("omar", false)
	if err != nil {
		t.Fatal(err)
	}
	omarTok, _, err := st.CreateDeviceToken(omar.ID, "omar-cli")
	if err != nil {
		t.Fatal(err)
	}

	// Register target user (second operator so she can also own open invites) via invite + passkey.
	invCode, _, err := st.CreateInvite("Sara Admin", "hamza", true, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/invites/"+invCode+"/begin", bytes.NewBufferString(`{"username":"sara"}`))
	req.Header.Set("Origin", "http://localhost:8080")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("invite begin: %d %s", rec.Code, rec.Body.String())
	}
	waCookie := findCookie(t, rec.Result().Cookies(), "moosiq_wa")
	saraAuth := newFakeAuthenticator(t, "localhost", "http://localhost:8080", []byte("sara-cred-0001"))
	attBody := saraAuth.createCredential(t, rec.Body.Bytes())

	req = httptest.NewRequest(http.MethodPost, "/api/invites/"+invCode+"/finish", bytes.NewReader(attBody))
	req.Header.Set("Origin", "http://localhost:8080")
	req.AddCookie(waCookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("invite finish: %d %s", rec.Code, rec.Body.String())
	}
	saraSessCookie := findCookie(t, rec.Result().Cookies(), "moosiq_session")
	sara, err := st.GetUserByUsername("sara")
	if err != nil {
		t.Fatal(err)
	}

	// Device Bearer token for sara.
	saraDevTok, _, err := st.CreateDeviceToken(sara.ID, "sara-cli")
	if err != nil {
		t.Fatal(err)
	}

	// Approved-but-unpolled CLI login for sara.
	cliCode, cliPoll, err := st.StartCLILogin("sara-unpolled")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ApproveCLILogin(cliCode, sara.ID); err != nil {
		t.Fatal(err)
	}

	// Passkey reset link for sara.
	resetCode, _, err := st.CreateReset(sara.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Practice session for sara.
	if _, err := st.LogPractice(store.PracticeSession{
		UserID: sara.ID, SongSlug: "moonlight-sonata-1", SongTitle: "Moonlight Sonata",
		Mode: "Train", Hand: "Both", SpeedPct: 100, AccuracyPct: 90, NotesHit: 90, NotesTotal: 100, DurationSec: 180,
	}); err != nil {
		t.Fatal(err)
	}

	// Unique song (blob A) owned by sara, shared with omar.
	uniqueRaw, _ := json.Marshal(map[string]any{
		"slug":   "sara-unique-song",
		"title":  "Sara Unique Song",
		"artist": "Sara",
		"bpm":    100,
		"bars":   2,
		"notes":  [][]any{{0, 1, 62, 1, 88, "D4"}},
	})
	uniqueSum := sha256.Sum256(uniqueRaw)
	uniqueHex := hex.EncodeToString(uniqueSum[:])
	uniqueBlobPath := filepath.Join(st.DataDir(), "blobs", uniqueHex[:2], uniqueHex+".json")

	if _, err := st.UpsertSong(sara.ID, uniqueRaw, false, false); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSongShares(sara, "sara-unique-song", []string{"omar"}); err != nil {
		t.Fatal(err)
	}

	// Shared-blob song (blob B): identical payload uploaded by sara and by omar.
	// Use identical bytes for blob B by uploading with two different slugs? Wait: blob hash is of the raw JSON,
	// so two songs with different slugs only share a blob if their raw JSON matches — simulate that directly
	// by updating omar's song row to reference the same blob_sha256, or inserting identical blob content.
	sharedRaw, _ := json.Marshal(map[string]any{
		"slug":   "sara-shared-blob",
		"title":  "Shared Blob Piece",
		"artist": "Duo",
		"bpm":    92,
		"bars":   2,
		"notes":  [][]any{{0, 1, 65, 1, 82, "F4"}},
	})
	sharedSum := sha256.Sum256(sharedRaw)
	sharedHex := hex.EncodeToString(sharedSum[:])
	sharedBlobPath := filepath.Join(st.DataDir(), "blobs", sharedHex[:2], sharedHex+".json")
	if _, err := st.UpsertSong(sara.ID, sharedRaw, false, false); err != nil {
		t.Fatal(err)
	}

	omarSongRaw, _ := json.Marshal(map[string]any{
		"slug":   "omar-copy-song",
		"title":  "Omar Copy",
		"artist": "Omar",
		"bpm":    92,
		"bars":   2,
		"notes":  [][]any{{0, 1, 69, 1, 82, "A4"}},
	})
	if _, err := st.UpsertSong(omar.ID, omarSongRaw, false, false); err != nil {
		t.Fatal(err)
	}
	// Point omar's song at sharedHex so blob B has refcount 2 across two owners, and share omar's song with sara (incoming share).
	rawDB, err := sql.Open("sqlite", filepath.Join(st.DataDir(), "moosiq.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rawDB.Exec(`UPDATE songs SET blob_sha256 = ? WHERE slug = 'omar-copy-song'`, sharedHex); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	_ = rawDB.Close()
	if err := st.SetSongShares(omar, "omar-copy-song", []string{"sara", "hamza"}); err != nil {
		t.Fatal(err)
	}

	// Open invites: one created by sara (should be revoked), one created by hamza (must stay).
	if _, _, err := st.CreateInvite("Sara Guest", "sara", false, 24*time.Hour); err != nil {
		t.Fatal(err)
	}
	hamzaInvCode, _, err := st.CreateInvite("Hamza Guest", "hamza", false, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	// Execute DELETE /api/operator/users/sara.
	req = httptest.NewRequest(http.MethodDelete, "/api/operator/users/sara", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete user, got %d: %s", rec.Code, rec.Body.String())
	}
	var delResp struct {
		OK               bool   `json:"ok"`
		Username         string `json:"username"`
		SongsDeleted     int    `json:"songs_deleted"`
		SongsTransferred int    `json:"songs_transferred"`
		InvitesRevoked   int    `json:"invites_revoked"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &delResp); err != nil {
		t.Fatal(err)
	}
	if !delResp.OK || delResp.Username != "sara" || delResp.SongsDeleted != 2 || delResp.SongsTransferred != 0 || delResp.InvitesRevoked != 1 {
		t.Fatalf("unexpected delete response: %+v", delResp)
	}

	// Session cookie fails /api/me and /api/songs with 401.
	for _, ep := range []string{"/api/me", "/api/songs"} {
		req = httptest.NewRequest(http.MethodGet, ep, nil)
		req.AddCookie(saraSessCookie)
		rec = httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for deleted session on %s, got %d", ep, rec.Code)
		}
	}

	// Device Bearer token fails /api/songs with 401.
	req = httptest.NewRequest(http.MethodGet, "/api/songs", nil)
	req.Header.Set("Authorization", "Bearer "+saraDevTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for deleted device token, got %d", rec.Code)
	}

	// Unpolled CLI login poll returns 404.
	pollBody, _ := json.Marshal(map[string]string{"poll": cliPoll})
	req = httptest.NewRequest(http.MethodPost, "/api/cli/poll", bytes.NewReader(pollBody))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for revoked CLI login poll, got %d: %s", rec.Code, rec.Body.String())
	}

	// Reset link invalid: GET returns valid:false, begin returns 404.
	req = httptest.NewRequest(http.MethodGet, "/api/resets/"+resetCode, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"valid":false`)) {
		t.Fatalf("expected valid:false for deleted user's reset link, got %d: %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/api/resets/"+resetCode+"/begin", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on reset begin for deleted user, got %d", rec.Code)
	}

	// Discoverable WebAuthn login with deleted passkey fails with 401.
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login/begin", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	loginCookie := findCookie(t, rec.Result().Cookies(), "moosiq_wa")
	assertBody := saraAuth.signAssertion(t, rec.Body.Bytes(), nil)
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login/finish", bytes.NewReader(assertBody))
	req.AddCookie(loginCookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for deleted passkey login, got %d: %s", rec.Code, rec.Body.String())
	}

	// Unique song is gone (404) and its orphan blob file is removed from disk.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/sara-unique-song", nil)
	req.Header.Set("Authorization", "Bearer "+omarTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for deleted user's unique song, got %d", rec.Code)
	}
	if _, err := os.Stat(uniqueBlobPath); !os.IsNotExist(err) {
		t.Fatalf("expected orphan blob %s to be deleted, stat err=%v", uniqueBlobPath, err)
	}

	// Shared blob B still exists on disk and omar can still fetch his song.
	if _, err := os.Stat(sharedBlobPath); err != nil {
		t.Fatalf("expected shared blob %s to survive, stat err=%v", sharedBlobPath, err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/songs/omar-copy-song", nil)
	req.Header.Set("Authorization", "Bearer "+omarTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected omar to still fetch his song sharing blob B, got %d", rec.Code)
	}

	// Incoming shared song still exists with deleted user removed from shared_with.
	omarSummary, err := st.GetSongSummary("omar-copy-song", omar.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(omarSummary.SharedWith) != 1 || omarSummary.SharedWith[0] != "hamza" {
		t.Fatalf("expected omar-copy-song shared_with=[hamza], got %v", omarSummary.SharedWith)
	}

	// Practice sessions for deleted user are gone.
	hist, err := st.GetHistory(sara.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist.Sessions) != 0 {
		t.Fatalf("expected 0 practice sessions for deleted user, got %d", len(hist.Sessions))
	}

	// Open invite created by hamza remains; sara's invite was revoked.
	if _, err := st.GetInvite(hamzaInvCode); err != nil {
		t.Fatalf("expected hamza's open invite to remain, got %v", err)
	}
	openInvites, err := st.ListOpenInvites()
	if err != nil {
		t.Fatal(err)
	}
	if len(openInvites) != 1 || openInvites[0].CreatedBy != "hamza" {
		t.Fatalf("expected only hamza's invite open, got %+v", openInvites)
	}

	// Overview no longer lists sara and does not list "moosiq".
	req = httptest.NewRequest(http.MethodGet, "/api/operator/overview", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 overview, got %d", rec.Code)
	}
	var overview struct {
		Users []store.UserOverview `json:"users"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &overview); err != nil {
		t.Fatal(err)
	}
	for _, u := range overview.Users {
		if u.Username == "sara" || u.Username == "moosiq" {
			t.Fatalf("unexpected user %q in operator overview: %+v", u.Username, overview.Users)
		}
	}

	// Reclaim freed username via new invite and verify fresh ID with empty history/songs.
	req = httptest.NewRequest(http.MethodPost, "/api/invites/"+hamzaInvCode+"/begin", bytes.NewBufferString(`{"username":"sara"}`))
	req.Header.Set("Origin", "http://localhost:8080")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected reclaimed username invite begin 200, got %d: %s", rec.Code, rec.Body.String())
	}
	waCookie2 := findCookie(t, rec.Result().Cookies(), "moosiq_wa")
	saraAuth2 := newFakeAuthenticator(t, "localhost", "http://localhost:8080", []byte("sara-cred-0002"))
	attBody2 := saraAuth2.createCredential(t, rec.Body.Bytes())
	req = httptest.NewRequest(http.MethodPost, "/api/invites/"+hamzaInvCode+"/finish", bytes.NewReader(attBody2))
	req.Header.Set("Origin", "http://localhost:8080")
	req.AddCookie(waCookie2)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected reclaimed username invite finish 200, got %d: %s", rec.Code, rec.Body.String())
	}
	reclaimed, err := st.GetUserByUsername("sara")
	if err != nil {
		t.Fatal(err)
	}
	if reclaimed.ID == sara.ID {
		t.Fatalf("expected reclaimed user to get a fresh ID (old=%d new=%d)", sara.ID, reclaimed.ID)
	}
	reclaimedHist, err := st.GetHistory(reclaimed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(reclaimedHist.Sessions) != 0 {
		t.Fatalf("expected empty history for reclaimed user, got %d", len(reclaimedHist.Sessions))
	}
}

func TestOperatorDeleteUserTransferSongs(t *testing.T) {
	srv, st := newTestServer(t, false)
	op, err := st.EnsureSystemUser("hamza", true)
	if err != nil {
		t.Fatal(err)
	}
	opTok, _, err := st.CreateDeviceToken(op.ID, "mac")
	if err != nil {
		t.Fatal(err)
	}
	sara, err := st.EnsureSystemUser("sara", false)
	if err != nil {
		t.Fatal(err)
	}
	omar, err := st.EnsureSystemUser("omar", false)
	if err != nil {
		t.Fatal(err)
	}
	omarTok, _, err := st.CreateDeviceToken(omar.ID, "omar-cli")
	if err != nil {
		t.Fatal(err)
	}

	songRaw, _ := json.Marshal(map[string]any{
		"slug":   "sara-transfer-piece",
		"title":  "Sara Transfer Piece",
		"artist": "Sara",
		"bpm":    104,
		"bars":   4,
		"notes":  [][]any{{0, 1, 67, 1, 86, "G4"}},
	})
	sum := sha256.Sum256(songRaw)
	hexSum := hex.EncodeToString(sum[:])
	blobPath := filepath.Join(st.DataDir(), "blobs", hexSum[:2], hexSum+".json")

	if _, err := st.UpsertSong(sara.ID, songRaw, false, false); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSongShares(sara, "sara-transfer-piece", []string{"hamza", "omar"}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/operator/users/sara?songs=transfer", nil)
	req.Header.Set("Authorization", "Bearer "+opTok)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete+transfer, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		OK               bool `json:"ok"`
		SongsDeleted     int  `json:"songs_deleted"`
		SongsTransferred int  `json:"songs_transferred"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.SongsDeleted != 0 || resp.SongsTransferred != 1 {
		t.Fatalf("unexpected transfer response: %+v", resp)
	}

	// Blob remains on disk.
	if _, err := os.Stat(blobPath); err != nil {
		t.Fatalf("expected transferred blob to remain on disk: %v", err)
	}

	// Ownership moved to hamza, omar retains share, hamza is not self-shared.
	summary, err := st.GetSongSummary("sara-transfer-piece", op.ID)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Owner != "hamza" {
		t.Fatalf("expected owner=hamza, got %q", summary.Owner)
	}
	if len(summary.SharedWith) != 1 || summary.SharedWith[0] != "omar" {
		t.Fatalf("expected shared_with=[omar] without self-share, got %v", summary.SharedWith)
	}

	// Omar still fetches the transferred song.
	req = httptest.NewRequest(http.MethodGet, "/api/songs/sara-transfer-piece", nil)
	req.Header.Set("Authorization", "Bearer "+omarTok)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected omar to still fetch transferred song, got %d", rec.Code)
	}
}

func TestUpgradeExistingDatabaseSupportsDeleteUser(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "moosiq.db")
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Unix()
	_, err = rawDB.Exec(`
CREATE TABLE users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT NOT NULL UNIQUE,
	is_operator INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	last_seen_at INTEGER NOT NULL
);
CREATE TABLE passkeys (
	id TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	credential_json BLOB NOT NULL,
	created_at INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL
);
CREATE TABLE devices (
	id TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	token_hash TEXT NOT NULL UNIQUE,
	created_at INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL,
	last_action TEXT NOT NULL DEFAULT ''
);
CREATE TABLE songs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	slug TEXT NOT NULL UNIQUE,
	owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	artist TEXT NOT NULL,
	folder TEXT NOT NULL DEFAULT 'Library',
	source TEXT NOT NULL DEFAULT 'Uploaded',
	key_sig TEXT NOT NULL DEFAULT '',
	vf_key TEXT NOT NULL DEFAULT '',
	bpm REAL NOT NULL DEFAULT 90,
	bars INTEGER NOT NULL DEFAULT 8,
	size_bytes INTEGER NOT NULL DEFAULT 0,
	blob_sha256 TEXT NOT NULL,
	is_builtin INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);
CREATE TABLE practice_sessions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	song_slug TEXT NOT NULL,
	song_title TEXT NOT NULL,
	mode TEXT NOT NULL,
	hand TEXT NOT NULL,
	pedal INTEGER NOT NULL DEFAULT 0,
	speed_pct INTEGER NOT NULL DEFAULT 100,
	accuracy_pct INTEGER NOT NULL DEFAULT 0,
	notes_hit INTEGER NOT NULL DEFAULT 0,
	notes_total INTEGER NOT NULL DEFAULT 0,
	instrument_sound TEXT NOT NULL DEFAULT 'Concert Grand Piano',
	duration_sec INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);`)
	if err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	legacyRaw, _ := json.Marshal(map[string]any{
		"slug":   "legacy-sara-song",
		"title":  "Legacy Sara Song",
		"artist": "Sara",
		"bpm":    96,
		"bars":   2,
		"notes":  [][]any{{0, 1, 64, 1, 85, "E4"}},
	})
	sum := sha256.Sum256(legacyRaw)
	hexSum := hex.EncodeToString(sum[:])
	blobFile := filepath.Join(dir, "blobs", hexSum[:2], hexSum+".json")
	if err := os.MkdirAll(filepath.Dir(blobFile), 0o750); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	if err := os.WriteFile(blobFile, legacyRaw, 0o640); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	saraTok := "mq_legacy_sara_token_0001"
	if _, err := rawDB.Exec(
		`INSERT INTO users (id, username, is_operator, created_at, last_seen_at) VALUES (1, 'moosiq', 0, ?, ?), (2, 'sara', 0, ?, ?)`,
		now, now, now, now,
	); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	if _, err := rawDB.Exec(
		`INSERT INTO passkeys (id, user_id, name, credential_json, created_at, last_used_at) VALUES ('pk-sara', 2, 'iPad', '{}', ?, ?)`,
		now, now,
	); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	if _, err := rawDB.Exec(
		`INSERT INTO devices (id, user_id, name, token_hash, created_at, last_used_at, last_action) VALUES ('dev-sara', 2, 'cli', ?, ?, ?, 'upload')`,
		store.HashToken(saraTok), now, now,
	); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	if _, err := rawDB.Exec(
		`INSERT INTO songs (slug, owner_id, title, artist, folder, source, key_sig, vf_key, bpm, bars, size_bytes, blob_sha256, is_builtin, created_at, updated_at)
		 VALUES ('legacy-sara-song', 2, 'Legacy Sara Song', 'Sara', 'My Songs', 'Uploaded', 'C major', 'C', 96, 2, ?, ?, 0, ?, ?)`,
		len(legacyRaw), hexSum, now, now,
	); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	if _, err := rawDB.Exec(
		`INSERT INTO practice_sessions (user_id, song_slug, song_title, mode, hand, pedal, speed_pct, accuracy_pct, notes_hit, notes_total, instrument_sound, duration_sec, created_at)
		 VALUES (2, 'legacy-sara-song', 'Legacy Sara Song', 'Train', 'Both', 0, 100, 90, 10, 11, 'Concert Grand Piano', 120, ?)`,
		now,
	); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	_ = rawDB.Close()

	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open upgraded store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := server.New(st, server.Config{
		PublicURL:   "http://localhost:8080",
		BuildNumber: "test",
		BuildCommit: "abc1234",
	}); err != nil {
		t.Fatalf("server.New after upgrade: %v", err)
	}

	res, err := st.DeleteUser("sara", store.DeleteUserOptions{RevokeOpenInvites: true})
	if err != nil {
		t.Fatalf("DeleteUser on upgraded DB: %v", err)
	}
	if res.SongsDeleted != 1 || res.BlobsRemoved != 1 {
		t.Fatalf("expected 1 song and 1 blob removed, got %+v", res)
	}
	if _, err := st.GetUserByUsername("sara"); err != store.ErrNotFound {
		t.Fatalf("expected sara gone, got %v", err)
	}
	if pks, _ := st.ListPasskeys(2); len(pks) != 0 {
		t.Fatalf("expected cascaded passkeys, got %d", len(pks))
	}
	if devs, _ := st.ListDevices(2); len(devs) != 0 {
		t.Fatalf("expected cascaded devices, got %d", len(devs))
	}
	if hist, _ := st.GetHistory(2); len(hist.Sessions) != 0 {
		t.Fatalf("expected cascaded practice sessions, got %d", len(hist.Sessions))
	}
	if _, err := os.Stat(blobFile); !os.IsNotExist(err) {
		t.Fatalf("expected legacy orphan blob removed, err=%v", err)
	}
}
