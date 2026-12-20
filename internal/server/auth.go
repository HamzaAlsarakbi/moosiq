package server

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"git.sarakbi-group.com/hamza/moosiq/internal/store"
)

type waUser struct {
	user   store.User
	handle []byte
	creds  []webauthn.Credential
}

func defaultWebAuthnID(userID int64) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, uint64(userID))
	return b
}

func userWebAuthnID(u store.User, keys []store.Passkey) []byte {
	for _, k := range keys {
		if len(k.UserHandle) > 0 {
			return k.UserHandle
		}
	}
	return defaultWebAuthnID(u.ID)
}

func randomWebAuthnID() ([]byte, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, nil
}

func (u waUser) WebAuthnID() []byte {
	if len(u.handle) > 0 {
		return u.handle
	}
	return defaultWebAuthnID(u.user.ID)
}
func (u waUser) WebAuthnName() string                       { return u.user.Username }
func (u waUser) WebAuthnDisplayName() string                { return u.user.Username }
func (u waUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }
func (u waUser) WebAuthnIcon() string                       { return "" }

type pendingChallenge struct {
	session    *webauthn.SessionData
	username   string
	invite     string
	reset      string
	userID     int64
	userHandle []byte
	expiresAt  time.Time
}

type challengeStore struct {
	mu   sync.Mutex
	data map[string]pendingChallenge
}

func newChallengeStore() *challengeStore {
	return &challengeStore{data: make(map[string]pendingChallenge)}
}

func (c *challengeStore) Put(p pendingChallenge) (string, error) {
	id, err := store.RandomToken(20)
	if err != nil {
		return "", err
	}
	p.expiresAt = time.Now().Add(5 * time.Minute)
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for k, v := range c.data {
		if now.After(v.expiresAt) {
			delete(c.data, k)
		}
	}
	c.data[id] = p
	return id, nil
}

func (c *challengeStore) Take(id string) (pendingChallenge, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.data[id]
	if !ok {
		return pendingChallenge{}, false
	}
	delete(c.data, id)
	if time.Now().After(p.expiresAt) {
		return pendingChallenge{}, false
	}
	return p, true
}

func (c *challengeStore) PurgeUser(userID int64) {
	if userID == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, v := range c.data {
		if v.userID == userID {
			delete(c.data, k)
		}
	}
}

func decodeCredentials(keys []store.Passkey) []webauthn.Credential {
	var out []webauthn.Credential
	for _, k := range keys {
		var cred webauthn.Credential
		if err := json.Unmarshal(k.CredentialJSON, &cred); err == nil {
			out = append(out, cred)
		}
	}
	return out
}

func encodeCredID(id []byte) string {
	return base64.RawURLEncoding.EncodeToString(id)
}

func (s *Server) setChallengeCookie(w http.ResponseWriter, id string) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.challengeCookieName(),
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.isHTTPS,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   300,
	})
}

func (s *Server) clearChallengeCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.challengeCookieName(),
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.isHTTPS,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Server) setSessionCookie(w http.ResponseWriter, raw string, exp time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.sessionCookieName(),
		Value:    raw,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.isHTTPS,
		SameSite: http.SameSiteLaxMode,
		Expires:  exp,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.sessionCookieName(),
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.isHTTPS,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Server) handleLoginBegin(w http.ResponseWriter, r *http.Request) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Demo instance signs in automatically")
		return
	}
	opts, sess, err := s.wa.BeginDiscoverableMediatedLogin(protocol.MediationDefault,
		webauthn.WithUserVerification(protocol.VerificationPreferred),
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "webauthn_error", "Could not start passkey login")
		return
	}
	cid, err := s.challenges.Put(pendingChallenge{session: sess})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "Could not store challenge")
		return
	}
	s.setChallengeCookie(w, cid)
	writeJSON(w, http.StatusOK, opts)
}

func (s *Server) handleLoginFinish(w http.ResponseWriter, r *http.Request) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Demo instance signs in automatically")
		return
	}
	c, err := r.Cookie(s.challengeCookieName())
	if err != nil {
		writeErr(w, http.StatusBadRequest, "missing_challenge", "Login session expired; try again")
		return
	}
	s.clearChallengeCookie(w)
	pend, ok := s.challenges.Take(c.Value)
	if !ok {
		writeErr(w, http.StatusBadRequest, "expired_challenge", "Login session expired; try again")
		return
	}

	var matchedUser store.User
	var backfillHandle []byte
	cred, err := s.wa.FinishDiscoverableLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
		u, pk, err := s.store.FindUserByPasskeyID(encodeCredID(rawID))
		if err != nil {
			return nil, err
		}
		expectedHandle := pk.UserHandle
		if len(expectedHandle) == 0 {
			// Legacy passkeys created before user_handle persistence always used an 8-byte
			// big-endian ID (either tmpID from invite or users.id). Accept an 8-byte handle
			// so go-webauthn verifies the credential signature, then persist it on success.
			if len(userHandle) == 8 {
				expectedHandle = userHandle
				backfillHandle = append([]byte(nil), userHandle...)
			} else {
				expectedHandle = defaultWebAuthnID(u.ID)
			}
		}
		keys, _ := s.store.ListPasskeys(u.ID)
		matchedUser = u
		return waUser{user: u, handle: expectedHandle, creds: decodeCredentials(keys)}, nil
	}, *pend.session, r)
	if err != nil {
		log.Printf("webauthn login failed: %v", err)
		writeErr(w, http.StatusUnauthorized, "auth_failed", "Passkey verification failed")
		return
	}
	if credJSON, err := json.Marshal(cred); err == nil {
		_ = s.store.UpdatePasskeyCredential(encodeCredID(cred.ID), credJSON, backfillHandle)
	}
	tok, exp, err := s.store.CreateSession(matchedUser.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "session_error", "Could not create session")
		return
	}
	s.setSessionCookie(w, tok, exp)
	writeJSON(w, http.StatusOK, map[string]any{"user": matchedUser})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.sessionCookieName()); err == nil {
		_ = s.store.DeleteSession(c.Value)
	}
	s.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleInviteInfo(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	inv, err := s.store.GetInvite(code)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"valid": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"valid":    true,
		"inviter":  inv.CreatedBy,
		"for":      inv.ForName,
		"operator": inv.IsOperator,
		"expires":  inv.ExpiresAt,
	})
}

func (s *Server) handleInviteBegin(w http.ResponseWriter, r *http.Request) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Disabled in demo mode")
		return
	}
	code := r.PathValue("code")
	if _, err := s.store.GetInvite(code); err != nil {
		writeErr(w, http.StatusNotFound, "invalid_invite", "Invite is invalid or expired")
		return
	}
	var body struct {
		Username string `json:"username"`
	}
	if err := readJSON(r, &body, 4096); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_json", "Invalid request body")
		return
	}
	uname := strings.ToLower(strings.TrimSpace(body.Username))
	if !store.ValidUsername(uname) {
		writeErr(w, http.StatusUnprocessableEntity, "bad_username", "Use 2-32 lowercase letters, digits, hyphens, or underscores")
		return
	}
	if _, err := s.store.GetUserByUsername(uname); err == nil {
		writeErr(w, http.StatusConflict, "username_taken", "That username is already taken")
		return
	}

	userHandle, err := randomWebAuthnID()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "Could not generate user handle")
		return
	}
	tmp := waUser{user: store.User{Username: uname}, handle: userHandle}
	rk := protocol.ResidentKeyRequirementRequired
	opts, sess, err := s.wa.BeginRegistration(tmp,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:        rk,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationPreferred,
		}),
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "webauthn_error", "Could not start passkey registration")
		return
	}
	cid, err := s.challenges.Put(pendingChallenge{session: sess, username: uname, invite: code, userHandle: userHandle})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "Could not store challenge")
		return
	}
	s.setChallengeCookie(w, cid)
	writeJSON(w, http.StatusOK, opts)
}

func (s *Server) handleInviteFinish(w http.ResponseWriter, r *http.Request) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Disabled in demo mode")
		return
	}
	code := r.PathValue("code")
	c, err := r.Cookie(s.challengeCookieName())
	if err != nil {
		writeErr(w, http.StatusBadRequest, "missing_challenge", "Registration expired; try again")
		return
	}
	s.clearChallengeCookie(w)
	pend, ok := s.challenges.Take(c.Value)
	if !ok || pend.invite != code {
		writeErr(w, http.StatusBadRequest, "expired_challenge", "Registration expired; try again")
		return
	}
	tmp := waUser{user: store.User{Username: pend.username}, handle: pend.userHandle}
	cred, err := s.wa.FinishRegistration(tmp, *pend.session, r)
	if err != nil {
		log.Printf("webauthn invite registration failed for %q: %v", pend.username, err)
		writeErr(w, http.StatusBadRequest, "webauthn_failed", fmt.Sprintf("Passkey creation failed: %v", err))
		return
	}
	credJSON, err := json.Marshal(cred)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "Could not encode credential")
		return
	}
	keyName := guessDeviceName(r.UserAgent())
	u, err := s.store.CreateUserWithPasskeyFromInvite(code, pend.username, encodeCredID(cred.ID), keyName, credJSON, pend.userHandle)
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "username_taken", "That username is already taken")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invite_error", "Could not redeem invite")
		return
	}
	tok, exp, err := s.store.CreateSession(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "session_error", "Could not create session")
		return
	}
	s.setSessionCookie(w, tok, exp)
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Server) handleAddPasskeyBegin(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Demo mode cannot modify passkeys")
		return
	}
	keys, _ := s.store.ListPasskeys(u.ID)
	handle := userWebAuthnID(u, keys)
	wu := waUser{user: u, handle: handle, creds: decodeCredentials(keys)}
	rk := protocol.ResidentKeyRequirementRequired
	opts, sess, err := s.wa.BeginRegistration(wu,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:        rk,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationPreferred,
		}),
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "webauthn_error", "Could not start passkey registration")
		return
	}
	cid, err := s.challenges.Put(pendingChallenge{session: sess, userID: u.ID, userHandle: handle})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "Could not store challenge")
		return
	}
	s.setChallengeCookie(w, cid)
	writeJSON(w, http.StatusOK, opts)
}

func (s *Server) handleAddPasskeyFinish(w http.ResponseWriter, r *http.Request, u store.User) {
	if s.cfg.DemoMode {
		writeErr(w, http.StatusForbidden, "demo_mode", "Demo mode cannot modify passkeys")
		return
	}
	c, err := r.Cookie(s.challengeCookieName())
	if err != nil {
		writeErr(w, http.StatusBadRequest, "missing_challenge", "Registration expired; try again")
		return
	}
	s.clearChallengeCookie(w)
	pend, ok := s.challenges.Take(c.Value)
	if !ok || pend.userID != u.ID {
		writeErr(w, http.StatusBadRequest, "expired_challenge", "Registration expired; try again")
		return
	}
	keys, _ := s.store.ListPasskeys(u.ID)
	cred, err := s.wa.FinishRegistration(waUser{user: u, handle: pend.userHandle, creds: decodeCredentials(keys)}, *pend.session, r)
	if err != nil {
		log.Printf("webauthn add passkey failed for %q: %v", u.Username, err)
		writeErr(w, http.StatusBadRequest, "webauthn_failed", "Passkey registration failed")
		return
	}
	credJSON, _ := json.Marshal(cred)
	if err := s.store.AddPasskey(u.ID, encodeCredID(cred.ID), guessDeviceName(r.UserAgent()), credJSON, pend.userHandle); err != nil {
		writeErr(w, http.StatusInternalServerError, "store_error", "Could not save passkey")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleResetInfo(w http.ResponseWriter, r *http.Request) {
	u, err := s.store.GetResetUser(r.PathValue("code"))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"valid": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true, "username": u.Username})
}

func (s *Server) handleResetBegin(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	u, err := s.store.GetResetUser(code)
	if err != nil {
		writeErr(w, http.StatusNotFound, "invalid_reset", "Reset link is invalid or expired")
		return
	}
	keys, _ := s.store.ListPasskeys(u.ID)
	handle := userWebAuthnID(u, keys)
	rk := protocol.ResidentKeyRequirementRequired
	opts, sess, err := s.wa.BeginRegistration(waUser{user: u, handle: handle, creds: decodeCredentials(keys)},
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:        rk,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationPreferred,
		}),
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "webauthn_error", "Could not start passkey reset")
		return
	}
	cid, err := s.challenges.Put(pendingChallenge{session: sess, reset: code, userID: u.ID, userHandle: handle})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "Could not store challenge")
		return
	}
	s.setChallengeCookie(w, cid)
	writeJSON(w, http.StatusOK, opts)
}

func (s *Server) handleResetFinish(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	c, err := r.Cookie(s.challengeCookieName())
	if err != nil {
		writeErr(w, http.StatusBadRequest, "missing_challenge", "Reset session expired")
		return
	}
	s.clearChallengeCookie(w)
	pend, ok := s.challenges.Take(c.Value)
	if !ok || pend.reset != code {
		writeErr(w, http.StatusBadRequest, "expired_challenge", "Reset session expired")
		return
	}
	u, err := s.store.GetResetUser(code)
	if err != nil {
		writeErr(w, http.StatusNotFound, "invalid_reset", "Reset link is invalid or expired")
		return
	}
	keys, _ := s.store.ListPasskeys(u.ID)
	cred, err := s.wa.FinishRegistration(waUser{user: u, handle: pend.userHandle, creds: decodeCredentials(keys)}, *pend.session, r)
	if err != nil {
		log.Printf("webauthn reset passkey failed for %q: %v", u.Username, err)
		writeErr(w, http.StatusBadRequest, "webauthn_failed", "Passkey reset failed")
		return
	}
	credJSON, _ := json.Marshal(cred)
	u, err = s.store.ConsumeResetAndAddPasskey(code, encodeCredID(cred.ID), guessDeviceName(r.UserAgent()), credJSON, pend.userHandle)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "reset_failed", "Could not finish reset")
		return
	}
	tok, exp, err := s.store.CreateSession(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "session_error", "Could not create session")
		return
	}
	s.setSessionCookie(w, tok, exp)
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func guessDeviceName(ua string) string {
	switch {
	case strings.Contains(ua, "iPad"):
		return "iPad · Passkey"
	case strings.Contains(ua, "iPhone"):
		return "iPhone · Passkey"
	case strings.Contains(ua, "Macintosh"):
		return "Mac · Passkey"
	case strings.Contains(ua, "Android"):
		return "Android · Passkey"
	case strings.Contains(ua, "Windows"):
		return "Windows · Passkey"
	case strings.Contains(ua, "Linux"):
		return "Linux · Passkey"
	default:
		return "Device · Passkey"
	}
}
