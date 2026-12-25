package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"
)

// SessionTTL is how long a session lives without use. Use extends it.
const SessionTTL = 30 * 24 * time.Hour

// touchInterval limits how often a session's expiry is extended (fewer writes).
const touchInterval = time.Hour

type SessionStore struct {
	db *sql.DB
}

func NewSessionStore(db *sql.DB) *SessionStore {
	return &SessionStore{db: db}
}

// NewToken returns a random 32-byte hex token.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// HashToken returns the hex SHA-256 of a token. Only hashes are stored.
func HashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// Create starts a session for a participant and returns the raw token.
func (s *SessionStore) Create(participantID int) (string, error) {
	token, err := NewToken()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	_, err = s.db.Exec(
		`INSERT INTO sessions (token_hash, participant_id, last_used_at, expires_at)
		 VALUES (?, ?, ?, ?)`,
		HashToken(token), participantID, now.Unix(), now.Add(SessionTTL).Unix(),
	)
	if err != nil {
		return "", fmt.Errorf("insert session: %w", err)
	}
	return token, nil
}

// Lookup returns the participant ID of a valid session and extends its
// expiry. It returns sql.ErrNoRows if the session is missing or expired.
func (s *SessionStore) Lookup(token string) (int, error) {
	var pid int
	var lastUsed int64
	now := time.Now()
	h := HashToken(token)
	err := s.db.QueryRow(
		"SELECT participant_id, last_used_at FROM sessions WHERE token_hash = ? AND expires_at > ?", h, now.Unix(),
	).Scan(&pid, &lastUsed)
	if err != nil {
		return 0, err
	}
	if now.Sub(time.Unix(lastUsed, 0)) > touchInterval {
		_, err = s.db.Exec(
			"UPDATE sessions SET last_used_at = ?, expires_at = ? WHERE token_hash = ?",
			now.Unix(), now.Add(SessionTTL).Unix(), h,
		)
		if err != nil {
			return 0, fmt.Errorf("touch session: %w", err)
		}
	}
	return pid, nil
}

// Delete ends one session.
func (s *SessionStore) Delete(token string) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE token_hash = ?", HashToken(token))
	return err
}

// DeleteByParticipant ends all sessions of a participant.
func (s *SessionStore) DeleteByParticipant(participantID int) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE participant_id = ?", participantID)
	return err
}

// DeleteOthers ends all sessions of a participant except the given one.
func (s *SessionStore) DeleteOthers(participantID int, keepToken string) error {
	return s.DeleteOthersByHash(participantID, HashToken(keepToken))
}

// DeleteOthersByHash is DeleteOthers for a caller that has only the token's hash.
func (s *SessionStore) DeleteOthersByHash(participantID int, keepHash string) error {
	_, err := s.db.Exec(
		"DELETE FROM sessions WHERE participant_id = ? AND token_hash != ?", participantID, keepHash,
	)
	return err
}

// DeleteExpired removes expired sessions and returns how many were removed.
func (s *SessionStore) DeleteExpired() (int, error) {
	res, err := s.db.Exec("DELETE FROM sessions WHERE expires_at <= ?", time.Now().Unix())
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
