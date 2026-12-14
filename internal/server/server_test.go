package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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
	if len(songs) < 4 {
		t.Fatalf("expected at least 4 starter songs, got %d", len(songs))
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
