package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	_ "modernc.org/sqlite"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrConflict      = errors.New("already exists")
	ErrInvalid       = errors.New("invalid input")
	ErrLastKey       = errors.New("cannot remove last passkey")
	ErrProtectedUser = errors.New("system user cannot be deleted")
	ErrLastOperator  = errors.New("cannot delete last operator")

	slugRe     = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,62}[a-z0-9])?$`)
	usernameRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9_-]{0,30}[a-z0-9])?$`)
)

const (
	MaxSongBytes = 15 << 20 // 15 MB per song JSON
	SessionTTL   = 30 * 24 * time.Hour
	InviteTTL    = 7 * 24 * time.Hour
	ResetTTL     = 24 * time.Hour
	CLILoginTTL  = 10 * time.Minute
)

type Store struct {
	db      *sql.DB
	dataDir string
}

type User struct {
	ID         int64     `json:"id"`
	Username   string    `json:"username"`
	IsOperator bool      `json:"operator"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
}

type Passkey struct {
	ID             string    `json:"id"`
	UserID         int64     `json:"-"`
	Name           string    `json:"name"`
	CredentialJSON []byte    `json:"-"`
	UserHandle     []byte    `json:"-"`
	CreatedAt      time.Time `json:"created_at"`
	LastUsedAt     time.Time `json:"last_used_at"`
}

type Device struct {
	ID         string    `json:"id"`
	UserID     int64     `json:"-"`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
	LastAction string    `json:"last_action"`
}

type Invite struct {
	CodeHash    string    `json:"-"`
	CodePreview string    `json:"code"`
	ForName     string    `json:"for"`
	IsOperator  bool      `json:"operator"`
	CreatedBy   string    `json:"inviter"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type PracticeSession struct {
	ID              int64     `json:"id"`
	UserID          int64     `json:"-"`
	SongSlug        string    `json:"slug"`
	SongTitle       string    `json:"song"`
	Mode            string    `json:"mode"`
	Hand            string    `json:"hand"`
	Pedal           bool      `json:"pedal"`
	SpeedPct        int       `json:"speed"`
	AccuracyPct     int       `json:"acc"`
	NotesHit        int       `json:"notes_hit"`
	NotesTotal      int       `json:"notes_total"`
	InstrumentSound string    `json:"inst"`
	DurationSec     int       `json:"duration_sec"`
	CreatedAt       time.Time `json:"created_at"`
}

type DiskStats struct {
	UsedBytes  uint64 `json:"used_bytes"`
	TotalBytes uint64 `json:"total_bytes"`
}

type UserOverview struct {
	Username    string    `json:"username"`
	IsOperator  bool      `json:"operator"`
	SongCount   int       `json:"songs"`
	StoredBytes int64     `json:"stored_bytes"`
	PracticeMin int       `json:"practice_min"`
	LastSeenAt  time.Time `json:"last_seen_at"`
}

type DeleteUserOptions struct {
	TransferSongsToUserID int64 // 0 = delete non-builtin songs and GC unreferenced blobs
	RevokeOpenInvites     bool
}

type DeleteUserResult struct {
	DeletedUserID    int64
	Username         string
	SongsDeleted     int
	SongsTransferred int
	BlobsRemoved     int
	InvitesRevoked   int
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dataDir, "blobs"), 0o750); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	dbPath := filepath.Join(dataDir, "moosiq.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, dataDir: dataDir}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) DataDir() string {
	return s.dataDir
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT NOT NULL UNIQUE,
	is_operator INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	last_seen_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS passkeys (
	id TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	credential_json BLOB NOT NULL,
	user_handle BLOB,
	created_at INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS devices (
	id TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	token_hash TEXT NOT NULL UNIQUE,
	created_at INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL,
	last_action TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS cli_logins (
	code TEXT PRIMARY KEY,
	poll_hash TEXT NOT NULL UNIQUE,
	device_name TEXT NOT NULL,
	user_id INTEGER,
	issued_token TEXT,
	expires_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS invites (
	code_hash TEXT PRIMARY KEY,
	code_preview TEXT NOT NULL,
	for_name TEXT NOT NULL,
	is_operator INTEGER NOT NULL DEFAULT 0,
	created_by TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL,
	used_by TEXT,
	used_at INTEGER
);

CREATE TABLE IF NOT EXISTS resets (
	code_hash TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL,
	used_at INTEGER
);

CREATE TABLE IF NOT EXISTS songs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	slug TEXT NOT NULL UNIQUE,
	owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	artist TEXT NOT NULL,
	folder TEXT NOT NULL DEFAULT 'Library',
	instrument TEXT NOT NULL DEFAULT 'piano',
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

CREATE TABLE IF NOT EXISTS song_shares (
	song_id INTEGER NOT NULL REFERENCES songs(id) ON DELETE CASCADE,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	PRIMARY KEY (song_id, user_id)
);

CREATE TABLE IF NOT EXISTS practice_sessions (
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
);

CREATE INDEX IF NOT EXISTS idx_practice_user_time ON practice_sessions(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_songs_owner ON songs(owner_id);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	if err := s.ensureColumn("passkeys", "user_handle", "BLOB"); err != nil {
		return err
	}
	return s.ensureColumn("songs", "instrument", "TEXT NOT NULL DEFAULT 'piano'")
}

func (s *Store) ensureColumn(table, column, colType string) error {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + colType)
	return err
}

func RandomToken(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func ValidUsername(u string) bool {
	return usernameRe.MatchString(u)
}

func ValidSlug(s string) bool {
	return slugRe.MatchString(s)
}

// DiskUsage reads live filesystem stats for MOOSIQ_DATA_DIR via statfs.
func (s *Store) DiskUsage() DiskStats {
	var st unix.Statfs_t
	if err := unix.Statfs(s.dataDir, &st); err != nil {
		return DiskStats{}
	}
	total := st.Blocks * uint64(st.Bsize)
	avail := st.Bavail * uint64(st.Bsize)
	used := uint64(0)
	if total > avail {
		used = total - avail
	}
	return DiskStats{UsedBytes: used, TotalBytes: total}
}

func (s *Store) HasOperator() (bool, error) {
	var c int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE is_operator = 1`).Scan(&c); err != nil {
		return false, err
	}
	return c > 0, nil
}

func (s *Store) CreateInvite(forName, inviter string, isOperator bool, ttl time.Duration) (code string, inv Invite, err error) {
	forName = strings.TrimSpace(forName)
	if forName == "" {
		forName = "Guest"
	}
	if len(forName) > 64 {
		forName = forName[:64]
	}
	raw, err := RandomToken(16)
	if err != nil {
		return "", Invite{}, err
	}
	now := time.Now().UTC()
	exp := now.Add(ttl)
	hash := HashToken(raw)
	preview := raw[:8]
	_, err = s.db.Exec(
		`INSERT INTO invites (code_hash, code_preview, for_name, is_operator, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		hash, preview, forName, boolToInt(isOperator), inviter, now.Unix(), exp.Unix(),
	)
	if err != nil {
		return "", Invite{}, err
	}
	return raw, Invite{
		CodeHash:    hash,
		CodePreview: preview,
		ForName:     forName,
		IsOperator:  isOperator,
		CreatedBy:   inviter,
		CreatedAt:   now,
		ExpiresAt:   exp,
	}, nil
}

func (s *Store) GetInvite(rawCode string) (Invite, error) {
	hash := HashToken(rawCode)
	var inv Invite
	var isOp int
	var created, exp int64
	var usedAt sql.NullInt64
	err := s.db.QueryRow(
		`SELECT code_hash, code_preview, for_name, is_operator, created_by, created_at, expires_at, used_at FROM invites WHERE code_hash = ?`,
		hash,
	).Scan(&inv.CodeHash, &inv.CodePreview, &inv.ForName, &isOp, &inv.CreatedBy, &created, &exp, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Invite{}, ErrNotFound
	}
	if err != nil {
		return Invite{}, err
	}
	if usedAt.Valid || time.Now().UTC().Unix() > exp {
		return Invite{}, ErrNotFound
	}
	inv.IsOperator = isOp == 1
	inv.CreatedAt = time.Unix(created, 0).UTC()
	inv.ExpiresAt = time.Unix(exp, 0).UTC()
	return inv, nil
}

func (s *Store) ListOpenInvites() ([]Invite, error) {
	now := time.Now().UTC().Unix()
	rows, err := s.db.Query(
		`SELECT code_hash, code_preview, for_name, is_operator, created_by, created_at, expires_at FROM invites WHERE used_at IS NULL AND expires_at > ? ORDER BY created_at DESC`,
		now,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Invite
	for rows.Next() {
		var inv Invite
		var isOp int
		var cr, ex int64
		if err := rows.Scan(&inv.CodeHash, &inv.CodePreview, &inv.ForName, &isOp, &inv.CreatedBy, &cr, &ex); err != nil {
			return nil, err
		}
		inv.IsOperator = isOp == 1
		inv.CreatedAt = time.Unix(cr, 0).UTC()
		inv.ExpiresAt = time.Unix(ex, 0).UTC()
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (s *Store) RevokeInviteByPreview(preview string) error {
	res, err := s.db.Exec(`DELETE FROM invites WHERE code_preview = ? AND used_at IS NULL`, preview)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) CreateUserWithPasskeyFromInvite(rawCode, username, keyID, keyName string, credJSON, userHandle []byte) (User, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if !ValidUsername(username) {
		return User{}, ErrInvalid
	}
	hash := HashToken(rawCode)
	now := time.Now().UTC()

	tx, err := s.db.Begin()
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var isOp int
	var exp int64
	var usedAt sql.NullInt64
	err = tx.QueryRow(`SELECT is_operator, expires_at, used_at FROM invites WHERE code_hash = ?`, hash).Scan(&isOp, &exp, &usedAt)
	if errors.Is(err, sql.ErrNoRows) || usedAt.Valid || now.Unix() > exp {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}

	res, err := tx.Exec(
		`INSERT INTO users (username, is_operator, created_at, last_seen_at) VALUES (?, ?, ?, ?)`,
		username, isOp, now.Unix(), now.Unix(),
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return User{}, ErrConflict
		}
		return User{}, err
	}
	uid, _ := res.LastInsertId()

	if _, err := tx.Exec(
		`INSERT INTO passkeys (id, user_id, name, credential_json, user_handle, created_at, last_used_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		keyID, uid, keyName, credJSON, userHandle, now.Unix(), now.Unix(),
	); err != nil {
		return User{}, err
	}

	if _, err := tx.Exec(`UPDATE invites SET used_by = ?, used_at = ? WHERE code_hash = ?`, username, now.Unix(), hash); err != nil {
		return User{}, err
	}

	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return User{ID: uid, Username: username, IsOperator: isOp == 1, CreatedAt: now, LastSeenAt: now}, nil
}

func (s *Store) EnsureSystemUser(username string, isOperator bool) (User, error) {
	u, err := s.GetUserByUsername(username)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return User{}, err
	}
	now := time.Now().UTC()
	res, err := s.db.Exec(
		`INSERT INTO users (username, is_operator, created_at, last_seen_at) VALUES (?, ?, ?, ?)`,
		username, boolToInt(isOperator), now.Unix(), now.Unix(),
	)
	if err != nil {
		return User{}, err
	}
	uid, _ := res.LastInsertId()
	return User{ID: uid, Username: username, IsOperator: isOperator, CreatedAt: now, LastSeenAt: now}, nil
}

func (s *Store) GetUserByUsername(username string) (User, error) {
	return s.scanUser(s.db.QueryRow(`SELECT id, username, is_operator, created_at, last_seen_at FROM users WHERE username = ?`, strings.ToLower(username)))
}

func (s *Store) GetUserByID(id int64) (User, error) {
	return s.scanUser(s.db.QueryRow(`SELECT id, username, is_operator, created_at, last_seen_at FROM users WHERE id = ?`, id))
}

func (s *Store) scanUser(row *sql.Row) (User, error) {
	var u User
	var op int
	var cr, ls int64
	err := row.Scan(&u.ID, &u.Username, &op, &cr, &ls)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	u.IsOperator = op == 1
	u.CreatedAt = time.Unix(cr, 0).UTC()
	u.LastSeenAt = time.Unix(ls, 0).UTC()
	return u, nil
}

func (s *Store) TouchUser(userID int64) {
	_, _ = s.db.Exec(`UPDATE users SET last_seen_at = ? WHERE id = ?`, time.Now().UTC().Unix(), userID)
}

func (s *Store) CreateSession(userID int64) (string, time.Time, error) {
	raw, err := RandomToken(32)
	if err != nil {
		return "", time.Time{}, err
	}
	now := time.Now().UTC()
	exp := now.Add(SessionTTL)
	_, err = s.db.Exec(
		`INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		HashToken(raw), userID, now.Unix(), exp.Unix(),
	)
	if err != nil {
		return "", time.Time{}, err
	}
	s.TouchUser(userID)
	return raw, exp, nil
}

func (s *Store) GetSessionUser(rawToken string) (User, time.Time, error) {
	if rawToken == "" {
		return User{}, time.Time{}, ErrNotFound
	}
	var uid int64
	var exp int64
	err := s.db.QueryRow(`SELECT user_id, expires_at FROM sessions WHERE token_hash = ?`, HashToken(rawToken)).Scan(&uid, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, time.Time{}, ErrNotFound
	}
	if err != nil {
		return User{}, time.Time{}, err
	}
	if time.Now().UTC().Unix() > exp {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE token_hash = ?`, HashToken(rawToken))
		return User{}, time.Time{}, ErrNotFound
	}
	u, err := s.GetUserByID(uid)
	if err != nil {
		return User{}, time.Time{}, err
	}
	return u, time.Unix(exp, 0).UTC(), nil
}

func (s *Store) DeleteSession(rawToken string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token_hash = ?`, HashToken(rawToken))
	return err
}

func (s *Store) ListPasskeys(userID int64) ([]Passkey, error) {
	rows, err := s.db.Query(`SELECT id, user_id, name, credential_json, user_handle, created_at, last_used_at FROM passkeys WHERE user_id = ? ORDER BY created_at ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Passkey
	for rows.Next() {
		var p Passkey
		var cr, lu int64
		if err := rows.Scan(&p.ID, &p.UserID, &p.Name, &p.CredentialJSON, &p.UserHandle, &cr, &lu); err != nil {
			return nil, err
		}
		p.CreatedAt = time.Unix(cr, 0).UTC()
		p.LastUsedAt = time.Unix(lu, 0).UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) FindUserByPasskeyID(credID string) (User, Passkey, error) {
	var p Passkey
	var cr, lu int64
	err := s.db.QueryRow(`SELECT id, user_id, name, credential_json, user_handle, created_at, last_used_at FROM passkeys WHERE id = ?`, credID).
		Scan(&p.ID, &p.UserID, &p.Name, &p.CredentialJSON, &p.UserHandle, &cr, &lu)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, Passkey{}, ErrNotFound
	}
	if err != nil {
		return User{}, Passkey{}, err
	}
	p.CreatedAt = time.Unix(cr, 0).UTC()
	p.LastUsedAt = time.Unix(lu, 0).UTC()
	u, err := s.GetUserByID(p.UserID)
	return u, p, err
}

func (s *Store) AddPasskey(userID int64, keyID, name string, credJSON, userHandle []byte) error {
	now := time.Now().UTC().Unix()
	_, err := s.db.Exec(
		`INSERT INTO passkeys (id, user_id, name, credential_json, user_handle, created_at, last_used_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		keyID, userID, name, credJSON, userHandle, now, now,
	)
	return err
}

func (s *Store) UpdatePasskeyCredential(keyID string, credJSON, userHandle []byte) error {
	now := time.Now().UTC().Unix()
	if len(userHandle) > 0 {
		_, err := s.db.Exec(
			`UPDATE passkeys SET credential_json = ?, user_handle = CASE WHEN user_handle IS NULL OR length(user_handle) = 0 THEN ? ELSE user_handle END, last_used_at = ? WHERE id = ?`,
			credJSON, userHandle, now, keyID,
		)
		return err
	}
	_, err := s.db.Exec(`UPDATE passkeys SET credential_json = ?, last_used_at = ? WHERE id = ?`, credJSON, now, keyID)
	return err
}

func (s *Store) DeletePasskey(userID int64, keyID string) error {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM passkeys WHERE user_id = ?`, userID).Scan(&count); err != nil {
		return err
	}
	if count <= 1 {
		return ErrLastKey
	}
	res, err := s.db.Exec(`DELETE FROM passkeys WHERE user_id = ? AND id = ?`, userID, keyID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) CreateReset(userID int64) (string, time.Time, error) {
	raw, err := RandomToken(16)
	if err != nil {
		return "", time.Time{}, err
	}
	now := time.Now().UTC()
	exp := now.Add(ResetTTL)
	_, err = s.db.Exec(
		`INSERT INTO resets (code_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		HashToken(raw), userID, now.Unix(), exp.Unix(),
	)
	return raw, exp, err
}

func (s *Store) GetResetUser(rawCode string) (User, error) {
	var uid int64
	var exp int64
	var usedAt sql.NullInt64
	err := s.db.QueryRow(`SELECT user_id, expires_at, used_at FROM resets WHERE code_hash = ?`, HashToken(rawCode)).Scan(&uid, &exp, &usedAt)
	if errors.Is(err, sql.ErrNoRows) || usedAt.Valid || time.Now().UTC().Unix() > exp {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return s.GetUserByID(uid)
}

func (s *Store) ConsumeResetAndAddPasskey(rawCode, keyID, keyName string, credJSON, userHandle []byte) (User, error) {
	u, err := s.GetResetUser(rawCode)
	if err != nil {
		return User{}, err
	}
	now := time.Now().UTC().Unix()
	tx, err := s.db.Begin()
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`INSERT INTO passkeys (id, user_id, name, credential_json, user_handle, created_at, last_used_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		keyID, u.ID, keyName, credJSON, userHandle, now, now); err != nil {
		return User{}, err
	}
	if _, err := tx.Exec(`UPDATE resets SET used_at = ? WHERE code_hash = ?`, now, HashToken(rawCode)); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return u, nil
}

// Device tokens for CLI and MCP.
func (s *Store) CreateDeviceToken(userID int64, name string) (string, Device, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "moosiq-cli"
	}
	if len(name) > 80 {
		name = name[:80]
	}
	id, err := RandomToken(8)
	if err != nil {
		return "", Device{}, err
	}
	secret, err := RandomToken(24)
	if err != nil {
		return "", Device{}, err
	}
	raw := "mq_" + secret
	now := time.Now().UTC()
	_, err = s.db.Exec(
		`INSERT INTO devices (id, user_id, name, token_hash, created_at, last_used_at, last_action) VALUES (?, ?, ?, ?, ?, ?, '')`,
		id, userID, name, HashToken(raw), now.Unix(), now.Unix(),
	)
	if err != nil {
		return "", Device{}, err
	}
	return raw, Device{ID: id, UserID: userID, Name: name, CreatedAt: now, LastUsedAt: now}, nil
}

func (s *Store) GetDeviceUser(rawToken string) (User, Device, error) {
	if !strings.HasPrefix(rawToken, "mq_") {
		return User{}, Device{}, ErrNotFound
	}
	var d Device
	var cr, lu int64
	err := s.db.QueryRow(`SELECT id, user_id, name, created_at, last_used_at, last_action FROM devices WHERE token_hash = ?`, HashToken(rawToken)).
		Scan(&d.ID, &d.UserID, &d.Name, &cr, &lu, &d.LastAction)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, Device{}, ErrNotFound
	}
	if err != nil {
		return User{}, Device{}, err
	}
	d.CreatedAt = time.Unix(cr, 0).UTC()
	d.LastUsedAt = time.Unix(lu, 0).UTC()
	u, err := s.GetUserByID(d.UserID)
	return u, d, err
}

func (s *Store) TouchDevice(deviceID, action string) {
	if action != "" {
		_, _ = s.db.Exec(`UPDATE devices SET last_used_at = ?, last_action = ? WHERE id = ?`, time.Now().UTC().Unix(), action, deviceID)
	} else {
		_, _ = s.db.Exec(`UPDATE devices SET last_used_at = ? WHERE id = ?`, time.Now().UTC().Unix(), deviceID)
	}
}

func (s *Store) ListDevices(userID int64) ([]Device, error) {
	rows, err := s.db.Query(`SELECT id, user_id, name, created_at, last_used_at, last_action FROM devices WHERE user_id = ? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		var d Device
		var cr, lu int64
		if err := rows.Scan(&d.ID, &d.UserID, &d.Name, &cr, &lu, &d.LastAction); err != nil {
			return nil, err
		}
		d.CreatedAt = time.Unix(cr, 0).UTC()
		d.LastUsedAt = time.Unix(lu, 0).UTC()
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) DeleteDevice(userID int64, deviceID string) error {
	res, err := s.db.Exec(`DELETE FROM devices WHERE user_id = ? AND id = ?`, userID, deviceID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// CLI device-code login flow.
func (s *Store) StartCLILogin(deviceName string) (code, poll string, err error) {
	rawCode, err := RandomToken(4)
	if err != nil {
		return "", "", err
	}
	code = strings.ToUpper(rawCode[:4] + "-" + rawCode[4:8])
	poll, err = RandomToken(24)
	if err != nil {
		return "", "", err
	}
	exp := time.Now().UTC().Add(CLILoginTTL).Unix()
	_, err = s.db.Exec(
		`INSERT INTO cli_logins (code, poll_hash, device_name, expires_at) VALUES (?, ?, ?, ?)`,
		code, HashToken(poll), strings.TrimSpace(deviceName), exp,
	)
	return code, poll, err
}

func (s *Store) ApproveCLILogin(code string, userID int64) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	var deviceName string
	var exp int64
	var uid sql.NullInt64
	err := s.db.QueryRow(`SELECT device_name, expires_at, user_id FROM cli_logins WHERE code = ?`, code).Scan(&deviceName, &exp, &uid)
	if errors.Is(err, sql.ErrNoRows) || time.Now().UTC().Unix() > exp || uid.Valid {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	tok, _, err := s.CreateDeviceToken(userID, deviceName)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE cli_logins SET user_id = ?, issued_token = ? WHERE code = ?`, userID, tok, code)
	return err
}

func (s *Store) PollCLILogin(poll string) (status, token string, err error) {
	var exp int64
	var issued sql.NullString
	hash := HashToken(poll)
	err = s.db.QueryRow(`SELECT expires_at, issued_token FROM cli_logins WHERE poll_hash = ?`, hash).Scan(&exp, &issued)
	if errors.Is(err, sql.ErrNoRows) || time.Now().UTC().Unix() > exp {
		return "expired", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	if !issued.Valid || issued.String == "" {
		return "pending", "", nil
	}
	_, _ = s.db.Exec(`DELETE FROM cli_logins WHERE poll_hash = ?`, hash)
	return "ok", issued.String, nil
}

func (s *Store) DeleteUser(username string, opts DeleteUserOptions) (DeleteUserResult, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return DeleteUserResult{}, ErrNotFound
	}
	if username == "moosiq" {
		return DeleteUserResult{}, ErrProtectedUser
	}

	tx, err := s.db.Begin()
	if err != nil {
		return DeleteUserResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var targetID int64
	var targetUsername string
	var isOp int
	err = tx.QueryRow(`SELECT id, username, is_operator FROM users WHERE username = ?`, username).Scan(&targetID, &targetUsername, &isOp)
	if errors.Is(err, sql.ErrNoRows) {
		return DeleteUserResult{}, ErrNotFound
	}
	if err != nil {
		return DeleteUserResult{}, err
	}

	var builtinCount int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM songs WHERE owner_id = ? AND is_builtin = 1`, targetID).Scan(&builtinCount); err != nil {
		return DeleteUserResult{}, err
	}
	if builtinCount > 0 {
		return DeleteUserResult{}, ErrProtectedUser
	}

	if isOp == 1 {
		var otherOps int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM users WHERE is_operator = 1 AND id != ?`, targetID).Scan(&otherOps); err != nil {
			return DeleteUserResult{}, err
		}
		if otherOps == 0 {
			return DeleteUserResult{}, ErrLastOperator
		}
	}

	res := DeleteUserResult{
		DeletedUserID: targetID,
		Username:      targetUsername,
	}

	var candidateSHAs []string
	if opts.TransferSongsToUserID > 0 {
		if opts.TransferSongsToUserID == targetID {
			return DeleteUserResult{}, ErrInvalid
		}
		var dstExists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM users WHERE id = ?`, opts.TransferSongsToUserID).Scan(&dstExists); err != nil {
			return DeleteUserResult{}, err
		}
		if dstExists == 0 {
			return DeleteUserResult{}, ErrInvalid
		}
		upd, err := tx.Exec(`UPDATE songs SET owner_id = ? WHERE owner_id = ? AND is_builtin = 0`, opts.TransferSongsToUserID, targetID)
		if err != nil {
			return DeleteUserResult{}, err
		}
		n, _ := upd.RowsAffected()
		res.SongsTransferred = int(n)
		if _, err := tx.Exec(
			`DELETE FROM song_shares WHERE user_id = ? AND song_id IN (SELECT id FROM songs WHERE owner_id = ?)`,
			opts.TransferSongsToUserID, opts.TransferSongsToUserID,
		); err != nil {
			return DeleteUserResult{}, err
		}
	} else {
		rows, err := tx.Query(`SELECT DISTINCT blob_sha256 FROM songs WHERE owner_id = ? AND is_builtin = 0`, targetID)
		if err != nil {
			return DeleteUserResult{}, err
		}
		for rows.Next() {
			var sha string
			if err := rows.Scan(&sha); err != nil {
				_ = rows.Close()
				return DeleteUserResult{}, err
			}
			candidateSHAs = append(candidateSHAs, sha)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return DeleteUserResult{}, err
		}
		_ = rows.Close()

		if err := tx.QueryRow(`SELECT COUNT(*) FROM songs WHERE owner_id = ? AND is_builtin = 0`, targetID).Scan(&res.SongsDeleted); err != nil {
			return DeleteUserResult{}, err
		}
	}

	if _, err := tx.Exec(`DELETE FROM cli_logins WHERE user_id = ?`, targetID); err != nil {
		return DeleteUserResult{}, err
	}
	if opts.RevokeOpenInvites {
		invRes, err := tx.Exec(`DELETE FROM invites WHERE created_by = ? AND used_at IS NULL`, targetUsername)
		if err != nil {
			return DeleteUserResult{}, err
		}
		n, _ := invRes.RowsAffected()
		res.InvitesRevoked = int(n)
	}

	if _, err := tx.Exec(`DELETE FROM users WHERE id = ?`, targetID); err != nil {
		return DeleteUserResult{}, err
	}

	var orphanSHAs []string
	if opts.TransferSongsToUserID == 0 {
		for _, sha := range candidateSHAs {
			var refs int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM songs WHERE blob_sha256 = ?`, sha).Scan(&refs); err != nil {
				return DeleteUserResult{}, err
			}
			if refs == 0 {
				orphanSHAs = append(orphanSHAs, sha)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return DeleteUserResult{}, err
	}

	// Remove unreferenced blobs after commit; keep shard directories so concurrent uploads do not race with MkdirAll.
	for _, sha := range orphanSHAs {
		if len(sha) != 64 {
			continue
		}
		if err := os.Remove(s.blobPath(sha)); err == nil {
			res.BlobsRemoved++
		}
	}

	return res, nil
}

func (s *Store) ListUsersOverview() ([]UserOverview, error) {
	rows, err := s.db.Query(`
SELECT u.username, u.is_operator, u.last_seen_at,
       COALESCE((SELECT COUNT(*) FROM songs s WHERE s.owner_id = u.id AND s.is_builtin = 0), 0),
       COALESCE((SELECT SUM(s.size_bytes) FROM songs s WHERE s.owner_id = u.id AND s.is_builtin = 0), 0),
       COALESCE((SELECT SUM(p.duration_sec) FROM practice_sessions p WHERE p.user_id = u.id), 0)
FROM users u
WHERE u.username != 'moosiq'
ORDER BY u.is_operator DESC, u.username ASC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserOverview
	for rows.Next() {
		var uo UserOverview
		var op int
		var ls int64
		var durSec int
		if err := rows.Scan(&uo.Username, &op, &ls, &uo.SongCount, &uo.StoredBytes, &durSec); err != nil {
			return nil, err
		}
		uo.IsOperator = op == 1
		uo.LastSeenAt = time.Unix(ls, 0).UTC()
		uo.PracticeMin = durSec / 60
		out = append(out, uo)
	}
	return out, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
