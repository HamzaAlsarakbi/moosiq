package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"

	"git.sarakbi-group.com/hamza/moosiq/internal/store"
)

type Config struct {
	PublicURL      string
	ClientIPHeader string
	BuildNumber    string
	BuildCommit    string
	DemoMode       bool
	WebDist        fs.FS
}

type Server struct {
	cfg        Config
	store      *store.Store
	wa         *webauthn.WebAuthn
	challenges *challengeStore
	mux        *http.ServeMux
	isHTTPS    bool
	demoUser   store.User
	rlMu       sync.Mutex
	rlHits     map[string][]time.Time
}

func New(st *store.Store, cfg Config) (*Server, error) {
	u, err := url.Parse(strings.TrimRight(cfg.PublicURL, "/"))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid public URL %q", cfg.PublicURL)
	}
	isLocal := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && !isLocal {
		return nil, fmt.Errorf("public URL must use https (got %q)", cfg.PublicURL)
	}
	cfg.PublicURL = u.Scheme + "://" + u.Host

	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: "moosiq",
		RPID:          u.Hostname(),
		RPOrigins:     []string{cfg.PublicURL},
	})
	if err != nil {
		return nil, fmt.Errorf("init webauthn: %w", err)
	}

	// Ensure system/starter owner exists and seed built-in songs.
	sysUser, err := st.EnsureSystemUser("moosiq", false)
	if err != nil {
		return nil, fmt.Errorf("ensure starter user: %w", err)
	}
	if err := st.SeedBuiltins(sysUser.ID); err != nil {
		return nil, fmt.Errorf("seed builtin songs: %w", err)
	}

	s := &Server{
		cfg:        cfg,
		store:      st,
		wa:         wa,
		challenges: newChallengeStore(),
		mux:        http.NewServeMux(),
		isHTTPS:    u.Scheme == "https",
		rlHits:     make(map[string][]time.Time),
	}

	if cfg.DemoMode {
		du, err := st.EnsureSystemUser("demo", true)
		if err != nil {
			return nil, fmt.Errorf("ensure demo user: %w", err)
		}
		s.demoUser = du
		s.seedDemoHistory(du.ID)
	}

	s.routes()
	return s, nil
}

func (s *Server) seedDemoHistory(userID int64) {
	h, err := s.store.GetHistory(userID)
	if err != nil || len(h.Sessions) > 0 {
		return
	}
	now := time.Now().UTC()
	samples := []store.PracticeSession{
		{UserID: userID, SongSlug: "moonlight-sonata-1", SongTitle: "Moonlight Sonata (1st Movement)", Mode: "Train", Hand: "Both", Pedal: true, SpeedPct: 100, AccuracyPct: 91, NotesHit: 1064, NotesTotal: 1170, InstrumentSound: "Concert Grand Piano", DurationSec: 360, CreatedAt: now.Add(-35 * time.Minute)},
		{UserID: userID, SongSlug: "cornfield-chase", SongTitle: "Cornfield Chase (Interstellar)", Mode: "Train", Hand: "Both", Pedal: true, SpeedPct: 100, AccuracyPct: 95, NotesHit: 84, NotesTotal: 88, InstrumentSound: "Cathedral Pipe Organ", DurationSec: 240, CreatedAt: now.Add(-22 * time.Hour)},
		{UserID: userID, SongSlug: "nuvole-bianche", SongTitle: "Nuvole Bianche (Theme)", Mode: "Train", Hand: "Right", Pedal: false, SpeedPct: 95, AccuracyPct: 97, NotesHit: 21, NotesTotal: 22, InstrumentSound: "Electric Piano (Rhodes)", DurationSec: 180, CreatedAt: now.Add(-46 * time.Hour)},
		{UserID: userID, SongSlug: "clair-de-lune", SongTitle: "Clair de Lune (Opening Phrase)", Mode: "Train", Hand: "Left", Pedal: true, SpeedPct: 90, AccuracyPct: 93, NotesHit: 21, NotesTotal: 23, InstrumentSound: "Concert Grand Piano", DurationSec: 300, CreatedAt: now.Add(-72 * time.Hour)},
		{UserID: userID, SongSlug: "moonlight-sonata-1", SongTitle: "Moonlight Sonata (1st Movement)", Mode: "Train", Hand: "Right", Pedal: false, SpeedPct: 85, AccuracyPct: 94, NotesHit: 880, NotesTotal: 936, InstrumentSound: "Concert Grand Piano", DurationSec: 420, CreatedAt: now.Add(-96 * time.Hour)},
		{UserID: userID, SongSlug: "clair-de-lune", SongTitle: "Clair de Lune (Opening Phrase)", Mode: "Train", Hand: "Both", Pedal: true, SpeedPct: 100, AccuracyPct: 89, NotesHit: 54, NotesTotal: 61, InstrumentSound: "Concert Grand Piano", DurationSec: 240, CreatedAt: now.Add(-120 * time.Hour)},
	}
	for _, ps := range samples {
		_, _ = s.store.LogPractice(ps)
	}
}

func (s *Server) sessionCookieName() string {
	if s.isHTTPS {
		return "__Host-moosiq_session"
	}
	return "moosiq_session"
}

func (s *Server) challengeCookieName() string {
	if s.isHTTPS {
		return "__Host-moosiq_wa"
	}
	return "moosiq_wa"
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "same-origin")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})

	// Public config / auth
	s.mux.HandleFunc("GET /api/config", s.handleConfig)
	s.mux.HandleFunc("POST /api/auth/login/begin", s.rateLimit(25, time.Minute, s.handleLoginBegin))
	s.mux.HandleFunc("POST /api/auth/login/finish", s.rateLimit(25, time.Minute, s.handleLoginFinish))
	s.mux.HandleFunc("POST /api/auth/logout", s.csrfChecked(s.handleLogout))
	s.mux.HandleFunc("GET /api/invites/{code}", s.handleInviteInfo)
	s.mux.HandleFunc("POST /api/invites/{code}/begin", s.rateLimit(20, time.Minute, s.handleInviteBegin))
	s.mux.HandleFunc("POST /api/invites/{code}/finish", s.rateLimit(20, time.Minute, s.handleInviteFinish))
	s.mux.HandleFunc("GET /api/resets/{code}", s.handleResetInfo)
	s.mux.HandleFunc("POST /api/resets/{code}/begin", s.rateLimit(20, time.Minute, s.handleResetBegin))
	s.mux.HandleFunc("POST /api/resets/{code}/finish", s.rateLimit(20, time.Minute, s.handleResetFinish))

	// CLI device-code auth
	s.mux.HandleFunc("POST /api/cli/start", s.rateLimit(15, time.Minute, s.handleCLIStart))
	s.mux.HandleFunc("POST /api/cli/poll", s.handleCLIPoll)
	s.mux.HandleFunc("POST /api/cli/approve", s.requireUser(s.handleCLIApprove))

	// Authenticated user endpoints
	s.mux.HandleFunc("GET /api/me", s.requireUser(s.handleMe))
	s.mux.HandleFunc("GET /api/me/passkeys", s.requireUser(s.handleListPasskeys))
	s.mux.HandleFunc("POST /api/me/passkeys/begin", s.requireUser(s.handleAddPasskeyBegin))
	s.mux.HandleFunc("POST /api/me/passkeys/finish", s.requireUser(s.handleAddPasskeyFinish))
	s.mux.HandleFunc("DELETE /api/me/passkeys/{id}", s.requireUser(s.handleDeletePasskey))
	s.mux.HandleFunc("GET /api/me/devices", s.requireUser(s.handleListDevices))
	s.mux.HandleFunc("DELETE /api/me/devices/{id}", s.requireUser(s.handleDeleteDevice))

	// Songs & Practice History
	s.mux.HandleFunc("GET /api/songs", s.requireUser(s.handleListSongs))
	s.mux.HandleFunc("POST /api/songs", s.requireUser(s.handleUploadSong))
	s.mux.HandleFunc("GET /api/songs/{slug}", s.requireUser(s.handleGetSong))
	s.mux.HandleFunc("PUT /api/songs/{slug}/sharing", s.requireUser(s.handleShareSong))
	s.mux.HandleFunc("DELETE /api/songs/{slug}", s.requireUser(s.handleDeleteSong))
	s.mux.HandleFunc("GET /api/history", s.requireUser(s.handleGetHistory))
	s.mux.HandleFunc("POST /api/history", s.requireUser(s.handleLogHistory))

	// Operator / Admin
	s.mux.HandleFunc("GET /api/operator/overview", s.requireOperator(s.handleOperatorOverview))
	s.mux.HandleFunc("POST /api/operator/invites", s.requireOperator(s.handleOperatorCreateInvite))
	s.mux.HandleFunc("DELETE /api/operator/invites/{code}", s.requireOperator(s.handleOperatorRevokeInvite))
	s.mux.HandleFunc("POST /api/operator/resets", s.requireOperator(s.handleOperatorReset))
	s.mux.HandleFunc("DELETE /api/operator/users/{username}", s.requireOperator(s.handleOperatorDeleteUser))

	// SPA static files
	s.mux.HandleFunc("/", s.handleSPA)
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"demo":       s.cfg.DemoMode,
		"public_url": s.cfg.PublicURL,
		"build":      map[string]string{"number": s.cfg.BuildNumber, "commit": s.cfg.BuildCommit},
	})
}

func (s *Server) authenticate(r *http.Request) (store.User, string, bool) {
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		tok := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		u, dev, err := s.store.GetDeviceUser(tok)
		if err == nil {
			s.store.TouchDevice(dev.ID, "")
			return u, dev.ID, true
		}
		return store.User{}, "", false
	}
	if c, err := r.Cookie(s.sessionCookieName()); err == nil && c.Value != "" {
		u, _, err := s.store.GetSessionUser(c.Value)
		if err == nil {
			return u, "", true
		}
	}
	if s.cfg.DemoMode {
		return s.demoUser, "", true
	}
	return store.User{}, "", false
}

func (s *Server) csrfOK(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}
	if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	return strings.TrimRight(origin, "/") == s.cfg.PublicURL
}

func (s *Server) csrfChecked(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.csrfOK(r) {
			writeErr(w, http.StatusForbidden, "bad_origin", "Origin check failed")
			return
		}
		next(w, r)
	}
}

func (s *Server) requireUser(next func(http.ResponseWriter, *http.Request, store.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.csrfOK(r) {
			writeErr(w, http.StatusForbidden, "bad_origin", "Origin check failed")
			return
		}
		u, _, ok := s.authenticate(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized", "Sign in required")
			return
		}
		next(w, r, u)
	}
}

func (s *Server) requireOperator(next func(http.ResponseWriter, *http.Request, store.User)) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request, u store.User) {
		if !u.IsOperator {
			writeErr(w, http.StatusForbidden, "forbidden", "Operator access required")
			return
		}
		next(w, r, u)
	})
}

func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.ClientIPHeader != "" {
		if v := strings.TrimSpace(r.Header.Get(s.cfg.ClientIPHeader)); v != "" {
			return v
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) rateLimit(limit int, window time.Duration, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Path + "|" + s.clientIP(r)
		now := time.Now()
		cutoff := now.Add(-window)
		s.rlMu.Lock()
		prev := s.rlHits[key]
		kept := prev[:0]
		for _, t := range prev {
			if t.After(cutoff) {
				kept = append(kept, t)
			}
		}
		if len(kept) >= limit {
			s.rlHits[key] = kept
			s.rlMu.Unlock()
			writeErr(w, http.StatusTooManyRequests, "rate_limited", "Too many requests; try again shortly")
			return
		}
		s.rlHits[key] = append(kept, now)
		s.rlMu.Unlock()
		next(w, r)
	}
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request, u store.User) {
	writeJSON(w, http.StatusOK, map[string]any{
		"user":       u,
		"demo":       s.cfg.DemoMode,
		"public_url": s.cfg.PublicURL,
	})
}

func (s *Server) handleListPasskeys(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeJSON(w, http.StatusOK, []map[string]any{
			{"id": "demo-pk-1", "name": "iPad Pro · Face ID (Demo)", "created_at": time.Now().AddDate(0, 0, -3), "last_used_at": time.Now()},
			{"id": "demo-pk-2", "name": "MacBook Pro · Touch ID (Demo)", "created_at": time.Now().AddDate(0, 0, -5), "last_used_at": time.Now().Add(-2 * time.Hour)},
		})
		return
	}
	keys, err := s.store.ListPasskeys(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not list passkeys")
		return
	}
	if keys == nil {
		keys = []store.Passkey{}
	}
	writeJSON(w, http.StatusOK, keys)
}

func (s *Server) handleDeletePasskey(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Demo mode is read-only")
		return
	}
	err := s.store.DeletePasskey(u.ID, r.PathValue("id"))
	if errors.Is(err, store.ErrLastKey) {
		writeErr(w, http.StatusConflict, "last_passkey", "Add another passkey before removing your last one")
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "Passkey not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not delete passkey")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeJSON(w, http.StatusOK, []map[string]any{
			{"id": "demo-dev-1", "name": "macbook · moosiq mcp (Demo)", "created_at": time.Now().AddDate(0, 0, -2), "last_used_at": time.Now().Add(-15 * time.Minute), "last_action": "uploaded moonlight-sonata-1"},
		})
		return
	}
	devs, err := s.store.ListDevices(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not list devices")
		return
	}
	if devs == nil {
		devs = []store.Device{}
	}
	writeJSON(w, http.StatusOK, devs)
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Demo mode is read-only")
		return
	}
	if err := s.store.DeleteDevice(u.ID, r.PathValue("id")); err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "Device not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleCLIStart(w http.ResponseWriter, r *http.Request) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "CLI login is disabled on demo instance")
		return
	}
	var body struct {
		Device string `json:"device"`
	}
	_ = readJSON(r, &body, 2048)
	if strings.TrimSpace(body.Device) == "" {
		body.Device = "moosiq-cli"
	}
	code, poll, err := s.store.StartCLILogin(body.Device)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not start CLI login")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code":       code,
		"poll":       poll,
		"verify_url": s.cfg.PublicURL + "/#/cli-auth?code=" + url.QueryEscape(code),
	})
}

func (s *Server) handleCLIApprove(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Disabled in demo mode")
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := readJSON(r, &body, 1024); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_json", "Invalid body")
		return
	}
	if err := s.store.ApproveCLILogin(body.Code, u.ID); err != nil {
		writeErr(w, http.StatusNotFound, "invalid_code", "Code is invalid or expired")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleCLIPoll(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Poll string `json:"poll"`
	}
	if err := readJSON(r, &body, 2048); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_json", "Invalid body")
		return
	}
	status, tok, err := s.store.PollCLILogin(body.Poll)
	if err != nil {
		writeErr(w, http.StatusNotFound, "expired", "Login request expired")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": status, "token": tok})
}

func (s *Server) handleListSongs(w http.ResponseWriter, r *http.Request, u store.User) {
	scope := r.URL.Query().Get("scope")
	if scope == "" {
		scope = "mine"
	}
	songs, err := s.store.ListSongs(u, scope)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not list songs")
		return
	}
	if songs == nil {
		songs = []store.SongSummary{}
	}
	writeJSON(w, http.StatusOK, songs)
}

func (s *Server) handleGetSong(w http.ResponseWriter, r *http.Request, u store.User) {
	slug := r.PathValue("slug")
	raw, err := s.store.GetSongPayload(u, slug)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "Song not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not read song")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=60")
	_, _ = w.Write(raw)
}

func (s *Server) handleUploadSong(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Uploads are disabled on the public demo")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, store.MaxSongBytes+1024)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "Song payload exceeds 15 MB limit")
		return
	}
	overwrite := r.URL.Query().Get("overwrite") == "true" || r.URL.Query().Get("overwrite") == "1"
	summary, err := s.store.UpsertSong(u.ID, raw, overwrite, false)
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "exists", "A song with that slug already exists (pass overwrite=true to replace your own)")
		return
	}
	if errors.Is(err, store.ErrInvalid) {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_song", err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not save song")
		return
	}
	if _, devID, ok := s.authenticate(r); ok && devID != "" {
		s.store.TouchDevice(devID, "uploaded "+summary.Slug)
	}
	writeJSON(w, http.StatusCreated, summary)
}

func (s *Server) handleShareSong(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Sharing is disabled on the public demo")
		return
	}
	var body struct {
		Users []string `json:"users"`
	}
	if err := readJSON(r, &body, 8192); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_json", "Invalid body")
		return
	}
	if err := s.store.SetSongShares(u, r.PathValue("slug"), body.Users); err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "Song not found or not owned by you")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteSong(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Deleting is disabled on the public demo")
		return
	}
	err := s.store.DeleteSong(u, r.PathValue("slug"))
	if errors.Is(err, store.ErrInvalid) {
		writeErr(w, http.StatusBadRequest, "builtin_song", "Built-in starter songs cannot be deleted")
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "Song not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not delete song")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGetHistory(w http.ResponseWriter, r *http.Request, u store.User) {
	hist, err := s.store.GetHistory(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not load history")
		return
	}
	if hist.Sessions == nil {
		hist.Sessions = []store.PracticeSession{}
	}
	if hist.Mastery == nil {
		hist.Mastery = []store.SongMastery{}
	}
	writeJSON(w, http.StatusOK, hist)
}

func (s *Server) handleLogHistory(w http.ResponseWriter, r *http.Request, u store.User) {
	var body struct {
		Slug        string `json:"slug"`
		Song        string `json:"song"`
		Mode        string `json:"mode"`
		Hand        string `json:"hand"`
		Pedal       bool   `json:"pedal"`
		Speed       int    `json:"speed"`
		Acc         int    `json:"acc"`
		NotesHit    int    `json:"notes_hit"`
		NotesTotal  int    `json:"notes_total"`
		Inst        string `json:"inst"`
		DurationSec int    `json:"duration_sec"`
	}
	if err := readJSON(r, &body, 8192); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_json", "Invalid body")
		return
	}
	if s.cfg.DemoMode {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "demo": true})
		return
	}
	ps, err := s.store.LogPractice(store.PracticeSession{
		UserID:          u.ID,
		SongSlug:        strings.TrimSpace(body.Slug),
		SongTitle:       strings.TrimSpace(body.Song),
		Mode:            strings.TrimSpace(body.Mode),
		Hand:            strings.TrimSpace(body.Hand),
		Pedal:           body.Pedal,
		SpeedPct:        clamp(body.Speed, 25, 200),
		AccuracyPct:     clamp(body.Acc, 0, 100),
		NotesHit:        max(0, body.NotesHit),
		NotesTotal:      max(0, body.NotesTotal),
		InstrumentSound: strings.TrimSpace(body.Inst),
		DurationSec:     clamp(body.DurationSec, 1, 7200),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not save session")
		return
	}
	writeJSON(w, http.StatusCreated, ps)
}

func (s *Server) handleOperatorOverview(w http.ResponseWriter, r *http.Request, u store.User) {
	users, err := s.store.ListUsersOverview()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not list users")
		return
	}
	invites, err := s.store.ListOpenInvites()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not list invites")
		return
	}
	songs, err := s.store.ListSongs(u, "all")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not list songs")
		return
	}
	if users == nil {
		users = []store.UserOverview{}
	}
	if invites == nil {
		invites = []store.Invite{}
	}
	if songs == nil {
		songs = []store.SongSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"users":   users,
		"invites": invites,
		"songs":   songs,
		"disk":    s.store.DiskUsage(),
		"build":   map[string]string{"number": s.cfg.BuildNumber, "commit": s.cfg.BuildCommit},
		"domain":  s.cfg.PublicURL,
		"demo":    s.cfg.DemoMode,
	})
}

func (s *Server) handleOperatorCreateInvite(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Invites are disabled on the public demo")
		return
	}
	var body struct {
		For string `json:"for"`
	}
	if err := readJSON(r, &body, 2048); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_json", "Invalid body")
		return
	}
	rawCode, inv, err := s.store.CreateInvite(body.For, u.Username, false, store.InviteTTL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not create invite")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"url":     s.cfg.PublicURL + "/#/invite/" + rawCode,
		"code":    inv.CodePreview,
		"expires": inv.ExpiresAt,
	})
}

func (s *Server) handleOperatorRevokeInvite(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Disabled on demo")
		return
	}
	if err := s.store.RevokeInviteByPreview(r.PathValue("code")); err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "Invite not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleOperatorReset(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Disabled on demo")
		return
	}
	var body struct {
		Username string `json:"username"`
	}
	if err := readJSON(r, &body, 2048); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_json", "Invalid body")
		return
	}
	target, err := s.store.GetUserByUsername(body.Username)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "User not found")
		return
	}
	raw, exp, err := s.store.CreateReset(target.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not create reset link")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"url":     s.cfg.PublicURL + "/#/reset/" + raw,
		"expires": exp,
	})
}

func (s *Server) handleOperatorDeleteUser(w http.ResponseWriter, r *http.Request, actor store.User) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Disabled on demo")
		return
	}
	target := strings.ToLower(strings.TrimSpace(r.PathValue("username")))
	if target == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "Username is required")
		return
	}
	if target == actor.Username {
		writeErr(w, http.StatusBadRequest, "self_delete", "You cannot delete your own account")
		return
	}

	var transferID int64
	switch r.URL.Query().Get("songs") {
	case "", "delete":
		transferID = 0
	case "transfer":
		transferID = actor.ID
	default:
		writeErr(w, http.StatusBadRequest, "invalid_option", "songs must be delete or transfer")
		return
	}

	res, err := s.store.DeleteUser(target, store.DeleteUserOptions{
		TransferSongsToUserID: transferID,
		RevokeOpenInvites:     true,
	})
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "User not found")
		return
	}
	if errors.Is(err, store.ErrProtectedUser) {
		writeErr(w, http.StatusBadRequest, "system_user", "System account cannot be deleted")
		return
	}
	if errors.Is(err, store.ErrLastOperator) {
		writeErr(w, http.StatusConflict, "last_operator", "Cannot delete the last operator")
		return
	}
	if errors.Is(err, store.ErrInvalid) {
		writeErr(w, http.StatusBadRequest, "invalid_request", "Invalid delete request")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error", "Could not delete user")
		return
	}

	s.challenges.PurgeUser(res.DeletedUserID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"username":          res.Username,
		"songs_deleted":     res.SongsDeleted,
		"songs_transferred": res.SongsTransferred,
		"invites_revoked":   res.InvitesRevoked,
	})
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeErr(w, http.StatusNotFound, "not_found", "API route not found")
		return
	}
	if s.cfg.WebDist == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("frontend bundle not built"))
		return
	}
	clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if clean == "" {
		clean = "index.html"
	}
	f, err := s.cfg.WebDist.Open(clean)
	if err == nil {
		defer f.Close()
		if st, err := f.Stat(); err == nil && !st.IsDir() {
			if strings.HasPrefix(clean, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFileFS(w, r, s.cfg.WebDist, clean)
			return
		}
	}
	// Fallback to SPA shell
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, s.cfg.WebDist, "index.html")
}

func readJSON(r *http.Request, dst any, maxBytes int64) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBytes))
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
