package store

import (
	"database/sql"
	"fmt"
	"time"
)

// ResetLinkTTL is how long a reset link from the CLI stays valid.
const ResetLinkTTL = time.Hour

// bootstrapTTL is long: a bootstrap link is only valid while no admin exists anyway.
const bootstrapTTL = 365 * 24 * time.Hour

type SetupTokenStore struct {
	db *sql.DB
}

func NewSetupTokenStore(db *sql.DB) *SetupTokenStore {
	return &SetupTokenStore{db: db}
}

// CreateBootstrap replaces any earlier bootstrap link and returns a new token.
func (s *SetupTokenStore) CreateBootstrap() (string, error) {
	token, err := NewToken()
	if err != nil {
		return "", err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return "", fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec("DELETE FROM setup_tokens WHERE participant_id IS NULL"); err != nil {
		return "", fmt.Errorf("delete old bootstrap tokens: %w", err)
	}
	if _, err := tx.Exec("INSERT INTO setup_tokens (token_hash, participant_id, expires_at) VALUES (?, NULL, ?)",
		HashToken(token), time.Now().Add(bootstrapTTL).Unix()); err != nil {
		return "", fmt.Errorf("insert bootstrap token: %w", err)
	}
	return token, tx.Commit()
}

// Lookup returns the participant a valid token is for (nil for a bootstrap
// token). It returns sql.ErrNoRows for unknown or expired tokens.
func (s *SetupTokenStore) Lookup(token string) (*int, error) {
	var pid sql.NullInt64
	err := s.db.QueryRow("SELECT participant_id FROM setup_tokens WHERE token_hash = ? AND expires_at > ?",
		HashToken(token), time.Now().Unix()).Scan(&pid)
	if err != nil {
		return nil, err
	}
	if !pid.Valid {
		return nil, nil
	}
	id := int(pid.Int64)
	return &id, nil
}

// Delete removes a token (links are single use).
func (s *SetupTokenStore) Delete(token string) error {
	_, err := s.db.Exec("DELETE FROM setup_tokens WHERE token_hash = ?", HashToken(token))
	return err
}

// ResetLogin is the CLI recovery: it clears the named participant's password
// and sessions, optionally makes them admin, and returns a one-time token
// for a link where they set a new password.
func ResetLogin(db *sql.DB, name string, makeAdmin bool) (string, error) {
	token, err := NewToken()
	if err != nil {
		return "", err
	}
	tx, err := db.Begin()
	if err != nil {
		return "", fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var id int
	if err := tx.QueryRow("SELECT id FROM participants WHERE name = ?", name).Scan(&id); err != nil {
		return "", fmt.Errorf("find participant %q: %w", name, err)
	}
	stmts := []struct {
		q    string
		args []any
	}{
		{"UPDATE participants SET password_hash = NULL WHERE id = ?", []any{id}},
		{"DELETE FROM sessions WHERE participant_id = ?", []any{id}},
		{"DELETE FROM setup_tokens WHERE participant_id = ?", []any{id}},
		{"DELETE FROM email_confirmations WHERE participant_id = ?", []any{id}},
		{"INSERT INTO setup_tokens (token_hash, participant_id, expires_at) VALUES (?, ?, ?)",
			[]any{HashToken(token), id, time.Now().Add(ResetLinkTTL).Unix()}},
	}
	if makeAdmin {
		stmts = append(stmts, struct {
			q    string
			args []any
		}{"UPDATE participants SET is_admin = 1 WHERE id = ?", []any{id}})
	}
	for _, st := range stmts {
		if _, err := tx.Exec(st.q, st.args...); err != nil {
			return "", fmt.Errorf("reset login: %w", err)
		}
	}
	return token, tx.Commit()
}
