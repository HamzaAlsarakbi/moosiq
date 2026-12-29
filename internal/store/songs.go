package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"git.sarakbi-group.com/hamza/moosiq/internal/builtin"
)

type SongSummary struct {
	Slug       string    `json:"slug"`
	Title      string    `json:"title"`
	Artist     string    `json:"artist"`
	Folder     string    `json:"folder"`
	Instrument string    `json:"instrument"`
	Owner      string    `json:"owner"`
	Source     string    `json:"source"`
	KeySig     string    `json:"keySig"`
	VFKey      string    `json:"vfKey,omitempty"`
	BPM        float64   `json:"bpm"`
	Bars       int       `json:"bars"`
	SizeBytes  int64     `json:"size_bytes"`
	IsBuiltin  bool      `json:"builtin"`
	BestAcc    int       `json:"bestAcc"`
	SharedWith []string  `json:"shared_with,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type SongMastery struct {
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	RH       int    `json:"rh"`
	LH       int    `json:"lh"`
	Both     int    `json:"both"`
	Pedal    int    `json:"pedal"`
	Oud      int    `json:"oud,omitempty"`
	TopSpeed int    `json:"topSpeed"`
}

type HistorySummary struct {
	StreakDays  int               `json:"streak_days"`
	TodayMin    int               `json:"today_min"`
	AvgAccuracy int               `json:"avg_accuracy"`
	TotalMin    int               `json:"total_min"`
	Heatmap     []DayPractice     `json:"heatmap"`
	Mastery     []SongMastery     `json:"mastery"`
	Sessions    []PracticeSession `json:"sessions"`
}

type DayPractice struct {
	Date string `json:"date"`
	Min  int    `json:"min"`
}

func (s *Store) blobPath(sha string) string {
	return filepath.Join(s.dataDir, "blobs", sha[:2], sha+".json")
}

func (s *Store) writeBlob(raw []byte) (string, error) {
	sum := sha256.Sum256(raw)
	sha := hex.EncodeToString(sum[:])
	p := s.blobPath(sha)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return "", err
	}
	if _, err := os.Stat(p); err == nil {
		return sha, nil
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o640); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return sha, nil
}

func (s *Store) readBlob(sha string) ([]byte, error) {
	if len(sha) != 64 {
		return nil, ErrNotFound
	}
	return os.ReadFile(s.blobPath(sha))
}

var validTimeSigRe = regexp.MustCompile(`^([1-9]|1[0-2])/(2|4|8)$`)

var validVFKeys = map[string]bool{
	"C": true, "Am": true, "G": true, "Em": true, "D": true, "Bm": true,
	"A": true, "F#m": true, "E": true, "C#m": true,
	"F": true, "Dm": true, "Bb": true, "Gm": true, "Eb": true, "Cm": true,
	"Ab": true, "Fm": true,
}

// ValidateSong checks song JSON structure and returns the normalized payload.
func ValidateSong(raw []byte) (builtin.Song, error) {
	if len(raw) == 0 || len(raw) > MaxSongBytes {
		return builtin.Song{}, fmt.Errorf("%w: song payload must be between 1 byte and 15 MB", ErrInvalid)
	}
	var song builtin.Song
	if err := json.Unmarshal(raw, &song); err != nil {
		return builtin.Song{}, fmt.Errorf("%w: invalid JSON: %v", ErrInvalid, err)
	}
	song.Slug = strings.ToLower(strings.TrimSpace(song.Slug))
	if !ValidSlug(song.Slug) {
		return builtin.Song{}, fmt.Errorf("%w: slug must match [a-z0-9-]", ErrInvalid)
	}
	song.Title = strings.TrimSpace(song.Title)
	if song.Title == "" || len(song.Title) > 140 {
		return builtin.Song{}, fmt.Errorf("%w: title is required (max 140 chars)", ErrInvalid)
	}
	song.Artist = strings.TrimSpace(song.Artist)
	if len(song.Artist) > 140 {
		song.Artist = song.Artist[:140]
	}
	if song.Folder = strings.TrimSpace(song.Folder); song.Folder == "" {
		song.Folder = "Library"
	}
	if song.Instrument = strings.ToLower(strings.TrimSpace(song.Instrument)); song.Instrument == "" {
		song.Instrument = "piano"
	}
	if song.Instrument != "piano" && song.Instrument != "oud" {
		return builtin.Song{}, fmt.Errorf("%w: instrument must be piano or oud", ErrInvalid)
	}
	song.TimeSig = strings.TrimSpace(song.TimeSig)
	if song.TimeSig != "" && !validTimeSigRe.MatchString(song.TimeSig) {
		return builtin.Song{}, fmt.Errorf("%w: timeSig must match N/D (N=1..12, D=2|4|8)", ErrInvalid)
	}
	if song.BPM < 20 || song.BPM > 300 {
		return builtin.Song{}, fmt.Errorf("%w: bpm must be 20..300", ErrInvalid)
	}
	if song.Bars < 1 || song.Bars > 2000 {
		return builtin.Song{}, fmt.Errorf("%w: bars must be 1..2000", ErrInvalid)
	}
	if len(song.Notes) == 0 || len(song.Notes) > 50000 {
		return builtin.Song{}, fmt.Errorf("%w: notes must contain 1..50000 events", ErrInvalid)
	}
	prevTSBar := 0
	for i, tc := range song.TimeSigMap {
		if tc.Bar < 1 || tc.Bar > song.Bars {
			return builtin.Song{}, fmt.Errorf("%w: timeSigMap[%d].bar %d outside 1..%d", ErrInvalid, i, tc.Bar, song.Bars)
		}
		if tc.Bar <= prevTSBar {
			return builtin.Song{}, fmt.Errorf("%w: timeSigMap[%d].bar %d must be strictly increasing", ErrInvalid, i, tc.Bar)
		}
		ts := strings.TrimSpace(tc.TimeSig)
		if !validTimeSigRe.MatchString(ts) {
			return builtin.Song{}, fmt.Errorf("%w: timeSigMap[%d].timeSig %q must match N/D (N=1..12, D=2|4|8)", ErrInvalid, i, tc.TimeSig)
		}
		song.TimeSigMap[i].TimeSig = ts
		prevTSBar = tc.Bar
	}
	prevKSBar := 0
	for i, kc := range song.KeySigMap {
		if kc.Bar < 1 || kc.Bar > song.Bars {
			return builtin.Song{}, fmt.Errorf("%w: keySigMap[%d].bar %d outside 1..%d", ErrInvalid, i, kc.Bar, song.Bars)
		}
		if kc.Bar <= prevKSBar {
			return builtin.Song{}, fmt.Errorf("%w: keySigMap[%d].bar %d must be strictly increasing", ErrInvalid, i, kc.Bar)
		}
		vf := strings.TrimSpace(kc.VFKey)
		if !validVFKeys[vf] {
			return builtin.Song{}, fmt.Errorf("%w: keySigMap[%d].vfKey %q is not a supported VexFlow key", ErrInvalid, i, kc.VFKey)
		}
		song.KeySigMap[i].VFKey = vf
		prevKSBar = kc.Bar
	}
	return song, nil
}

// SeedBuiltins ensures the embedded starter songs exist in SQLite and on disk.
func (s *Store) SeedBuiltins(systemUserID int64) error {
	entries, err := builtin.Load()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if _, err := s.UpsertSong(systemUserID, e.Raw, true, true); err != nil {
			return fmt.Errorf("seed %s: %w", e.Song.Slug, err)
		}
	}
	return nil
}

func (s *Store) UpsertSong(ownerID int64, raw []byte, overwrite bool, isBuiltin bool) (SongSummary, error) {
	song, err := ValidateSong(raw)
	if err != nil {
		return SongSummary{}, err
	}
	sha, err := s.writeBlob(raw)
	if err != nil {
		return SongSummary{}, err
	}
	now := time.Now().UTC()

	var existingID, existingOwner int64
	var existingBuiltin int
	err = s.db.QueryRow(`SELECT id, owner_id, is_builtin FROM songs WHERE slug = ?`, song.Slug).Scan(&existingID, &existingOwner, &existingBuiltin)
	if err == nil {
		if (existingOwner != ownerID || existingBuiltin == 1) && !isBuiltin {
			return SongSummary{}, ErrConflict
		}
		if !overwrite {
			return SongSummary{}, ErrConflict
		}
		_, err = s.db.Exec(`
UPDATE songs SET owner_id=?, is_builtin=?, title=?, artist=?, folder=?, instrument=?, source=?, key_sig=?, vf_key=?, bpm=?, bars=?, size_bytes=?, blob_sha256=?, updated_at=?
WHERE id=?`,
			ownerID, boolToInt(isBuiltin), song.Title, song.Artist, song.Folder, song.Instrument, song.Source, song.KeySig, song.VFKey,
			song.BPM, song.Bars, int64(len(raw)), sha, now.Unix(), existingID,
		)
		if err == nil && isBuiltin {
			_, err = s.db.Exec(`DELETE FROM song_shares WHERE song_id=?`, existingID)
		}
		if err != nil {
			return SongSummary{}, err
		}
		return s.GetSongSummary(song.Slug, ownerID)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return SongSummary{}, err
	}

	_, err = s.db.Exec(`
INSERT INTO songs (slug, owner_id, title, artist, folder, instrument, source, key_sig, vf_key, bpm, bars, size_bytes, blob_sha256, is_builtin, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		song.Slug, ownerID, song.Title, song.Artist, song.Folder, song.Instrument, song.Source,
		song.KeySig, song.VFKey, song.BPM, song.Bars, int64(len(raw)), sha, boolToInt(isBuiltin), now.Unix(), now.Unix(),
	)
	if err != nil {
		return SongSummary{}, err
	}
	return s.GetSongSummary(song.Slug, ownerID)
}

func (s *Store) GetSongSummary(slug string, viewerID int64) (SongSummary, error) {
	var ss SongSummary
	var isB int
	var upd int64
	var songID int64
	err := s.db.QueryRow(`
SELECT s.id, s.slug, s.title, s.artist, s.folder, s.instrument, u.username, s.source, s.key_sig, s.vf_key, s.bpm, s.bars, s.size_bytes, s.is_builtin, s.updated_at,
       COALESCE((SELECT MAX(p.accuracy_pct) FROM practice_sessions p WHERE p.user_id = ? AND p.song_slug = s.slug), 0)
FROM songs s JOIN users u ON u.id = s.owner_id
WHERE s.slug = ?`, viewerID, slug).Scan(
		&songID, &ss.Slug, &ss.Title, &ss.Artist, &ss.Folder, &ss.Instrument, &ss.Owner,
		&ss.Source, &ss.KeySig, &ss.VFKey, &ss.BPM, &ss.Bars, &ss.SizeBytes, &isB, &upd, &ss.BestAcc,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SongSummary{}, ErrNotFound
	}
	if err != nil {
		return SongSummary{}, err
	}
	ss.IsBuiltin = isB == 1
	ss.UpdatedAt = time.Unix(upd, 0).UTC()
	ss.SharedWith, _ = s.listSongShareUsernames(songID)
	return ss, nil
}

func (s *Store) listSongShareUsernames(songID int64) ([]string, error) {
	rows, err := s.db.Query(`SELECT u.username FROM song_shares sh JOIN users u ON u.id = sh.user_id WHERE sh.song_id = ? ORDER BY u.username`, songID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func (s *Store) ListSongs(viewer User, scope string) ([]SongSummary, error) {
	var query string
	var args []any
	baseSelect := `
SELECT s.id, s.slug, s.title, s.artist, s.folder, s.instrument, u.username, s.source, s.key_sig, s.vf_key, s.bpm, s.bars, s.size_bytes, s.is_builtin, s.updated_at,
       COALESCE((SELECT MAX(p.accuracy_pct) FROM practice_sessions p WHERE p.user_id = ? AND p.song_slug = s.slug), 0)
FROM songs s JOIN users u ON u.id = s.owner_id `

	switch scope {
	case "shared":
		query = baseSelect + `WHERE s.owner_id != ? AND EXISTS (SELECT 1 FROM song_shares sh WHERE sh.song_id = s.id AND sh.user_id = ?) ORDER BY s.updated_at DESC`
		args = []any{viewer.ID, viewer.ID, viewer.ID}
	case "all":
		if viewer.IsOperator {
			query = baseSelect + `ORDER BY s.is_builtin DESC, s.updated_at DESC`
			args = []any{viewer.ID}
		} else {
			query = baseSelect + `WHERE s.owner_id = ? OR s.is_builtin = 1 OR EXISTS (SELECT 1 FROM song_shares sh WHERE sh.song_id = s.id AND sh.user_id = ?) ORDER BY s.is_builtin DESC, s.updated_at DESC`
			args = []any{viewer.ID, viewer.ID, viewer.ID}
		}
	default: // "mine" includes user's own songs + built-in starter library
		query = baseSelect + `WHERE s.owner_id = ? OR s.is_builtin = 1 ORDER BY s.is_builtin DESC, s.id ASC`
		args = []any{viewer.ID, viewer.ID}
	}

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	var out []SongSummary
	var ids []int64
	for rows.Next() {
		var ss SongSummary
		var songID int64
		var isB int
		var upd int64
		if err := rows.Scan(
			&songID, &ss.Slug, &ss.Title, &ss.Artist, &ss.Folder, &ss.Instrument, &ss.Owner,
			&ss.Source, &ss.KeySig, &ss.VFKey, &ss.BPM, &ss.Bars, &ss.SizeBytes, &isB, &upd, &ss.BestAcc,
		); err != nil {
			_ = rows.Close()
			return nil, err
		}
		ss.IsBuiltin = isB == 1
		ss.UpdatedAt = time.Unix(upd, 0).UTC()
		out = append(out, ss)
		ids = append(ids, songID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	for i, id := range ids {
		out[i].SharedWith, _ = s.listSongShareUsernames(id)
	}
	return out, nil
}

func (s *Store) CanViewSong(viewer User, slug string) (bool, string, error) {
	var songID, ownerID int64
	var isB int
	var sha string
	err := s.db.QueryRow(`SELECT id, owner_id, is_builtin, blob_sha256 FROM songs WHERE slug = ?`, slug).Scan(&songID, &ownerID, &isB, &sha)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", ErrNotFound
	}
	if err != nil {
		return false, "", err
	}
	if viewer.IsOperator || ownerID == viewer.ID || isB == 1 {
		return true, sha, nil
	}
	var shared int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM song_shares WHERE song_id = ? AND user_id = ?`, songID, viewer.ID).Scan(&shared); err != nil {
		return false, "", err
	}
	return shared > 0, sha, nil
}

func (s *Store) GetSongPayload(viewer User, slug string) ([]byte, error) {
	ok, sha, err := s.CanViewSong(viewer, slug)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	return s.readBlob(sha)
}

func (s *Store) SetSongShares(actor User, slug string, usernames []string) error {
	var songID, ownerID int64
	err := s.db.QueryRow(`SELECT id, owner_id FROM songs WHERE slug = ?`, slug).Scan(&songID, &ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if ownerID != actor.ID && !actor.IsOperator {
		return ErrNotFound
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM song_shares WHERE song_id = ?`, songID); err != nil {
		return err
	}
	for _, un := range usernames {
		un = strings.ToLower(strings.TrimSpace(un))
		if un == "" {
			continue
		}
		var uid int64
		if err := tx.QueryRow(`SELECT id FROM users WHERE username = ?`, un).Scan(&uid); err == nil && uid != ownerID {
			_, _ = tx.Exec(`INSERT OR IGNORE INTO song_shares (song_id, user_id) VALUES (?, ?)`, songID, uid)
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteSong(actor User, slug string) error {
	var songID, ownerID int64
	var isB int
	err := s.db.QueryRow(`SELECT id, owner_id, is_builtin FROM songs WHERE slug = ?`, slug).Scan(&songID, &ownerID, &isB)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if isB == 1 {
		return ErrInvalid
	}
	if ownerID != actor.ID && !actor.IsOperator {
		return ErrNotFound
	}
	_, err = s.db.Exec(`DELETE FROM songs WHERE id = ?`, songID)
	return err
}

func (s *Store) LogPractice(ps PracticeSession) (PracticeSession, error) {
	now := time.Now().UTC()
	if ps.CreatedAt.IsZero() {
		ps.CreatedAt = now
	}
	res, err := s.db.Exec(`
INSERT INTO practice_sessions (user_id, song_slug, song_title, mode, hand, pedal, speed_pct, accuracy_pct, notes_hit, notes_total, instrument_sound, duration_sec, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ps.UserID, ps.SongSlug, ps.SongTitle, ps.Mode, ps.Hand, boolToInt(ps.Pedal),
		ps.SpeedPct, ps.AccuracyPct, ps.NotesHit, ps.NotesTotal, ps.InstrumentSound, ps.DurationSec, ps.CreatedAt.Unix(),
	)
	if err != nil {
		return PracticeSession{}, err
	}
	ps.ID, _ = res.LastInsertId()
	return ps, nil
}

func (s *Store) GetHistory(userID int64) (HistorySummary, error) {
	rows, err := s.db.Query(`
SELECT id, song_slug, song_title, mode, hand, pedal, speed_pct, accuracy_pct, notes_hit, notes_total, instrument_sound, duration_sec, created_at
FROM practice_sessions WHERE user_id = ? ORDER BY created_at DESC LIMIT 100`, userID)
	if err != nil {
		return HistorySummary{}, err
	}
	defer rows.Close()

	var sessions []PracticeSession
	dayMins := map[string]int{}
	masteryMap := map[string]*SongMastery{}
	totalSec := 0
	accSum := 0

	for rows.Next() {
		var p PracticeSession
		var ped int
		var cr int64
		if err := rows.Scan(&p.ID, &p.SongSlug, &p.SongTitle, &p.Mode, &p.Hand, &ped, &p.SpeedPct, &p.AccuracyPct, &p.NotesHit, &p.NotesTotal, &p.InstrumentSound, &p.DurationSec, &cr); err != nil {
			return HistorySummary{}, err
		}
		p.UserID = userID
		p.Pedal = ped == 1
		p.CreatedAt = time.Unix(cr, 0).UTC()
		sessions = append(sessions, p)

		totalSec += p.DurationSec
		accSum += p.AccuracyPct
		dayKey := p.CreatedAt.Format("2006-01-02")
		dayMins[dayKey] += max(1, p.DurationSec/60)

		m, ok := masteryMap[p.SongSlug]
		if !ok {
			m = &SongMastery{Slug: p.SongSlug, Title: p.SongTitle}
			masteryMap[p.SongSlug] = m
		}
		if strings.HasPrefix(p.Hand, "Right") && p.AccuracyPct > m.RH {
			m.RH = p.AccuracyPct
		}
		if strings.HasPrefix(p.Hand, "Left") && p.AccuracyPct > m.LH {
			m.LH = p.AccuracyPct
		}
		if strings.HasPrefix(p.Hand, "Both") && p.AccuracyPct > m.Both {
			m.Both = p.AccuracyPct
		}
		if strings.EqualFold(p.Hand, "Oud") && p.AccuracyPct > m.Oud {
			m.Oud = p.AccuracyPct
		}
		if p.Pedal && p.AccuracyPct > m.Pedal {
			m.Pedal = p.AccuracyPct
		}
		if p.AccuracyPct >= 80 && p.SpeedPct > m.TopSpeed {
			m.TopSpeed = p.SpeedPct
		}
	}
	if err := rows.Err(); err != nil {
		return HistorySummary{}, err
	}

	now := time.Now().UTC()
	heatmap := make([]DayPractice, 84)
	for i := 0; i < 84; i++ {
		d := now.AddDate(0, 0, -(83 - i))
		k := d.Format("2006-01-02")
		heatmap[i] = DayPractice{Date: k, Min: dayMins[k]}
	}

	streak := 0
	for i := 83; i >= 0; i-- {
		if heatmap[i].Min > 0 {
			streak++
		} else if i < 83 {
			break
		}
	}

	avg := 0
	if len(sessions) > 0 {
		avg = accSum / len(sessions)
	}
	var mastery []SongMastery
	for _, m := range masteryMap {
		mastery = append(mastery, *m)
	}

	return HistorySummary{
		StreakDays:  streak,
		TodayMin:    dayMins[now.Format("2006-01-02")],
		AvgAccuracy: avg,
		TotalMin:    totalSec / 60,
		Heatmap:     heatmap,
		Mastery:     mastery,
		Sessions:    sessions,
	}, nil
}
