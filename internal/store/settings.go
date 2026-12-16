package store

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/omar/bookclub/internal/model"
)

type SettingsStore struct {
	db *sql.DB
}

func NewSettingsStore(db *sql.DB) *SettingsStore {
	return &SettingsStore{db: db}
}

func (s *SettingsStore) Get() (*model.Settings, error) {
	settings := &model.Settings{}
	err := s.db.QueryRow(
		`SELECT credit_budget, phase, (SELECT MAX(id) FROM phase_changes), require_login_method
		FROM settings WHERE id = 1`,
	).Scan(&settings.CreditBudget, &settings.Phase, &settings.PhaseChangeID, &settings.RequireLoginMethod)
	if err != nil {
		return nil, fmt.Errorf("get settings: %w", err)
	}
	return settings, nil
}

// Update stores the editable settings. It does not change the phase.
func (s *SettingsStore) Update(settings *model.Settings) error {
	_, err := s.db.Exec(
		"UPDATE settings SET credit_budget = ?, require_login_method = ? WHERE id = 1",
		settings.CreditBudget, settings.RequireLoginMethod,
	)
	if err != nil {
		return fmt.Errorf("update settings: %w", err)
	}
	return nil
}

// SetPhase moves the club to a phase and records the change. Setting the
// current phase again changes nothing and returns changed=false.
func (s *SettingsStore) SetPhase(phase string) (changed bool, err error) {
	if !model.ValidPhase(phase) {
		return false, fmt.Errorf("invalid phase %q", phase)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec("UPDATE settings SET phase = ? WHERE id = 1 AND phase != ?", phase, phase)
	if err != nil {
		return false, fmt.Errorf("set phase: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	if _, err := tx.Exec("INSERT INTO phase_changes (phase, changed_at) VALUES (?, ?)", phase, time.Now().Unix()); err != nil {
		return false, fmt.Errorf("record phase change: %w", err)
	}
	return true, tx.Commit()
}
