package store

import (
	"database/sql"
	"fmt"

	"github.com/omar/bookclub/internal/model"
)

type ParticipantStore struct {
	db *sql.DB
}

func NewParticipantStore(db *sql.DB) *ParticipantStore {
	return &ParticipantStore{db: db}
}

const participantCols = "id, name, password_hash IS NOT NULL, is_admin, email, language, created_at"

func scanParticipant(row interface{ Scan(...any) error }) (*model.Participant, error) {
	p := &model.Participant{}
	var email sql.NullString
	if err := row.Scan(&p.ID, &p.Name, &p.HasPassword, &p.IsAdmin, &email, &p.Language, &p.CreatedAt); err != nil {
		return nil, err
	}
	p.Email = email.String
	return p, nil
}

func (s *ParticipantStore) Create(name string) (*model.Participant, error) {
	result, err := s.db.Exec(
		"INSERT INTO participants (name) VALUES (?)", name,
	)
	if err != nil {
		return nil, fmt.Errorf("insert participant: %w", err)
	}
	id, _ := result.LastInsertId()
	return s.GetByID(int(id))
}

func (s *ParticipantStore) GetByID(id int) (*model.Participant, error) {
	p, err := scanParticipant(s.db.QueryRow(
		"SELECT "+participantCols+" FROM participants WHERE id = ?", id,
	))
	if err != nil {
		return nil, fmt.Errorf("get participant %d: %w", id, err)
	}
	return p, nil
}

func (s *ParticipantStore) List() ([]model.Participant, error) {
	rows, err := s.db.Query("SELECT " + participantCols + " FROM participants ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("list participants: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var participants []model.Participant
	for rows.Next() {
		p, err := scanParticipant(rows)
		if err != nil {
			return nil, fmt.Errorf("scan participant: %w", err)
		}
		participants = append(participants, *p)
	}
	return participants, rows.Err()
}

func (s *ParticipantStore) Delete(id int) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Delete votes on books nominated by this participant.
	_, err = tx.Exec(
		"DELETE FROM votes WHERE book_id IN (SELECT id FROM books WHERE nominated_by = ?)", id,
	)
	if err != nil {
		return fmt.Errorf("delete votes on participant %d books: %w", id, err)
	}

	// Move nominations to backlog (clear nominated_by to avoid FK conflict).
	_, err = tx.Exec(
		"UPDATE books SET status = 'backlog', nominated_by = NULL WHERE nominated_by = ?", id,
	)
	if err != nil {
		return fmt.Errorf("move books to backlog for participant %d: %w", id, err)
	}

	// Delete the participant (their own votes cascade via FK).
	result, err := tx.Exec("DELETE FROM participants WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete participant %d: %w", id, err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}

	return tx.Commit()
}

// PasswordHash returns the bcrypt hash of a participant's password, or "" if none is set.
func (s *ParticipantStore) PasswordHash(id int) (string, error) {
	var h sql.NullString
	err := s.db.QueryRow("SELECT password_hash FROM participants WHERE id = ?", id).Scan(&h)
	if err != nil {
		return "", fmt.Errorf("get password hash %d: %w", id, err)
	}
	return h.String, nil
}

// SetPasswordHash sets (or with "" clears) a participant's password hash.
func (s *ParticipantStore) SetPasswordHash(id int, hash string) error {
	var v any
	if hash != "" {
		v = hash
	}
	res, err := s.db.Exec("UPDATE participants SET password_hash = ? WHERE id = ?", v, id)
	if err != nil {
		return fmt.Errorf("set password hash %d: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// SetAdmin grants or revokes admin rights.
func (s *ParticipantStore) SetAdmin(id int, isAdmin bool) error {
	res, err := s.db.Exec("UPDATE participants SET is_admin = ? WHERE id = ?", isAdmin, id)
	if err != nil {
		return fmt.Errorf("set admin %d: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// CountAdmins returns the number of admins.
func (s *ParticipantStore) CountAdmins() (int, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM participants WHERE is_admin").Scan(&n)
	return n, err
}

// SetLanguage sets the language of a participant's emails.
func (s *ParticipantStore) SetLanguage(id int, lang string) error {
	if _, err := s.db.Exec("UPDATE participants SET language = ? WHERE id = ?", lang, id); err != nil {
		return fmt.Errorf("set language of participant %d: %w", id, err)
	}
	return nil
}
