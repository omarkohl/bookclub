package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrEmailTaken means another participant already uses the address.
var ErrEmailTaken = errors.New("email address already in use")

// ErrRateLimited means too many login emails were requested.
var ErrRateLimited = errors.New("too many requests")

const (
	// ConfirmationTTL is how long an email confirmation link stays valid.
	ConfirmationTTL = 24 * time.Hour
	// LoginRequestTTL is how long a magic link (and its code) stays valid.
	LoginRequestTTL = 15 * time.Minute
	// MaxCodeAttempts is the number of wrong codes after which a login request ends.
	MaxCodeAttempts = 5

	loginMinInterval = 60 * time.Second
	loginMaxPerHour  = 10
)

// NormalizeEmail trims and lower-cases an address, so that uniqueness is case-insensitive.
func NormalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// SetEmail sets (or with "" clears) a participant's confirmed address. Any
// pending magic link for the participant stops working, because it was sent
// to the old address. Pending address changes end too.
func (s *ParticipantStore) SetEmail(id int, email string) error {
	var v any
	if email = NormalizeEmail(email); email != "" {
		v = email
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec("UPDATE participants SET email = ? WHERE id = ?", v, id)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return ErrEmailTaken
		}
		return fmt.Errorf("set email %d: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.Exec("UPDATE login_requests SET used = 1 WHERE participant_id = ?", id); err != nil {
		return fmt.Errorf("invalidate login requests %d: %w", id, err)
	}
	if _, err := tx.Exec("DELETE FROM email_confirmations WHERE participant_id = ?", id); err != nil {
		return fmt.Errorf("delete confirmations %d: %w", id, err)
	}
	return tx.Commit()
}

// EmailTaken reports whether a participant other than exceptID uses the address.
func (s *ParticipantStore) EmailTaken(email string, exceptID int) (bool, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM participants WHERE email = ? AND id != ?",
		NormalizeEmail(email), exceptID).Scan(&n)
	return n > 0, err
}

type EmailConfirmationStore struct {
	db *sql.DB
}

func NewEmailConfirmationStore(db *sql.DB) *EmailConfirmationStore {
	return &EmailConfirmationStore{db: db}
}

// EmailConfirmation is a pending address change.
type EmailConfirmation struct {
	ParticipantID int
	Email         string
	// SessionHash is the hash of the session token that asked for the change.
	SessionHash string
}

// Create stores a pending address change, asked for by the session with
// sessionToken, and returns the link token. It replaces earlier pending
// changes of the participant.
func (s *EmailConfirmationStore) Create(participantID int, email, sessionToken string) (string, error) {
	token, err := NewToken()
	if err != nil {
		return "", err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return "", fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec("DELETE FROM email_confirmations WHERE participant_id = ?", participantID); err != nil {
		return "", fmt.Errorf("delete old confirmations: %w", err)
	}
	if _, err := tx.Exec("INSERT INTO email_confirmations (token_hash, participant_id, email, expires_at, session_hash) VALUES (?, ?, ?, ?, ?)",
		HashToken(token), participantID, NormalizeEmail(email), time.Now().Add(ConfirmationTTL).Unix(), HashToken(sessionToken)); err != nil {
		return "", fmt.Errorf("insert confirmation: %w", err)
	}
	return token, tx.Commit()
}

// Pending returns the addresses that wait for confirmation, by participant ID.
func (s *EmailConfirmationStore) Pending() (map[int]string, error) {
	rows, err := s.db.Query("SELECT participant_id, email FROM email_confirmations WHERE expires_at > ?", time.Now().Unix())
	if err != nil {
		return nil, fmt.Errorf("query pending confirmations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	pending := map[int]string{}
	for rows.Next() {
		var id int
		var email string
		if err := rows.Scan(&id, &email); err != nil {
			return nil, fmt.Errorf("scan pending confirmation: %w", err)
		}
		pending[id] = email
	}
	return pending, rows.Err()
}

// DeleteByParticipant ends the pending address changes of a participant.
func (s *EmailConfirmationStore) DeleteByParticipant(participantID int) error {
	_, err := s.db.Exec("DELETE FROM email_confirmations WHERE participant_id = ?", participantID)
	return err
}

// Consume deletes a valid confirmation and returns it. It returns sql.ErrNoRows for unknown or expired tokens.
func (s *EmailConfirmationStore) Consume(token string) (*EmailConfirmation, error) {
	c := &EmailConfirmation{}
	err := s.db.QueryRow("DELETE FROM email_confirmations WHERE token_hash = ? AND expires_at > ? RETURNING participant_id, email, session_hash",
		HashToken(token), time.Now().Unix()).Scan(&c.ParticipantID, &c.Email, &c.SessionHash)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// LoginRequest is a pending magic link login.
type LoginRequest struct {
	ID            int
	ParticipantID int
	BindingHash   string
}

type LoginRequestStore struct {
	db *sql.DB
}

func NewLoginRequestStore(db *sql.DB) *LoginRequestStore {
	return &LoginRequestStore{db: db}
}

// Create starts a login request for the browser identified by binding and
// returns the link token. Earlier requests of the participant stop working.
// It returns ErrRateLimited if too many requests were made recently.
func (s *LoginRequestStore) Create(participantID int, binding string) (string, error) {
	token, err := NewToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	tx, err := s.db.Begin()
	if err != nil {
		return "", fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var recent, lastHour int
	err = tx.QueryRow(`SELECT
			COALESCE(SUM(created_at > ?), 0), COUNT(*)
		FROM login_requests WHERE participant_id = ? AND created_at > ?`,
		now.Add(-loginMinInterval).Unix(), participantID, now.Add(-time.Hour).Unix()).Scan(&recent, &lastHour)
	if err != nil {
		return "", fmt.Errorf("count login requests: %w", err)
	}
	if recent > 0 || lastHour >= loginMaxPerHour {
		return "", ErrRateLimited
	}
	if _, err := tx.Exec("UPDATE login_requests SET used = 1 WHERE participant_id = ?", participantID); err != nil {
		return "", fmt.Errorf("invalidate login requests: %w", err)
	}
	if _, err := tx.Exec(`INSERT INTO login_requests
			(participant_id, token_hash, binding_hash, created_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
		participantID, HashToken(token), HashToken(binding), now.Unix(), now.Add(LoginRequestTTL).Unix()); err != nil {
		return "", fmt.Errorf("insert login request: %w", err)
	}
	return token, tx.Commit()
}

// ByToken returns the valid (unused, unexpired) request for a link token.
func (s *LoginRequestStore) ByToken(token string) (*LoginRequest, error) {
	lr := &LoginRequest{}
	err := s.db.QueryRow(`SELECT id, participant_id, binding_hash FROM login_requests
		WHERE token_hash = ? AND used = 0 AND expires_at > ?`,
		HashToken(token), time.Now().Unix()).Scan(&lr.ID, &lr.ParticipantID, &lr.BindingHash)
	if err != nil {
		return nil, err
	}
	return lr, nil
}

// codeHash binds a code to the browser that must enter it.
func codeHash(bindingHash, code string) string {
	return HashToken(bindingHash + ":" + code)
}

// SetCode stores the code that the request's browser must enter. A new
// code replaces an earlier one.
func (s *LoginRequestStore) SetCode(lr *LoginRequest, code string) error {
	_, err := s.db.Exec("UPDATE login_requests SET code_hash = ? WHERE id = ?", codeHash(lr.BindingHash, code), lr.ID)
	return err
}

// ConsumeCode checks a code entered in the browser identified by binding.
// It returns the participant on success. A wrong code counts as an attempt;
// after MaxCodeAttempts the request ends. It returns sql.ErrNoRows if there
// is no valid request with a code for this browser, or the code is wrong.
func (s *LoginRequestStore) ConsumeCode(binding, code string) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var id, pid int
	var stored string
	err = tx.QueryRow(`SELECT id, participant_id, code_hash FROM login_requests
		WHERE binding_hash = ? AND code_hash IS NOT NULL AND used = 0 AND expires_at > ?
		ORDER BY id DESC LIMIT 1`,
		HashToken(binding), time.Now().Unix()).Scan(&id, &pid, &stored)
	if err != nil {
		return 0, err
	}
	if stored != codeHash(HashToken(binding), code) {
		if _, err := tx.Exec("UPDATE login_requests SET attempts = attempts + 1, used = (attempts + 1 >= ?) WHERE id = ?",
			MaxCodeAttempts, id); err != nil {
			return 0, fmt.Errorf("count attempt: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return 0, err
		}
		return 0, sql.ErrNoRows
	}
	if _, err := tx.Exec("UPDATE login_requests SET used = 1 WHERE id = ?", id); err != nil {
		return 0, fmt.Errorf("use login request: %w", err)
	}
	return pid, tx.Commit()
}

// Use marks a request as used. It returns sql.ErrNoRows if it was already
// used (two browsers raced for the same link).
func (s *LoginRequestStore) Use(id int) error {
	res, err := s.db.Exec("UPDATE login_requests SET used = 1 WHERE id = ? AND used = 0", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteOldEmailTokens removes login requests and confirmations that no longer matter
// (also not for rate limits).
func DeleteOldEmailTokens(db *sql.DB) error {
	now := time.Now()
	if _, err := db.Exec("DELETE FROM login_requests WHERE created_at < ?", now.Add(-time.Hour).Unix()); err != nil {
		return err
	}
	_, err := db.Exec("DELETE FROM email_confirmations WHERE expires_at < ?", now.Unix())
	return err
}
