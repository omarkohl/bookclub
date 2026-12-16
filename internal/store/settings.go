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
	var tz sql.NullString
	var nom, vote sql.NullInt64
	err := s.db.QueryRow(
		`SELECT credit_budget, phase, (SELECT MAX(id) FROM phase_changes), require_login_method,
			timezone, nominating_deadline, voting_deadline
		FROM settings WHERE id = 1`,
	).Scan(&settings.CreditBudget, &settings.Phase, &settings.PhaseChangeID, &settings.RequireLoginMethod,
		&tz, &nom, &vote)
	if err != nil {
		return nil, fmt.Errorf("get settings: %w", err)
	}
	settings.Timezone = tz.String
	settings.NominatingDeadline = unixPtr(nom)
	settings.VotingDeadline = unixPtr(vote)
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
func (s *SettingsStore) SetPhase(phase string, now time.Time) (changed bool, err error) {
	if !model.ValidPhase(phase) {
		return false, fmt.Errorf("invalid phase %q", phase)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	changed, err = setPhaseTx(tx, phase, now, "phase != ?", phase)
	if err != nil || !changed {
		return false, err
	}
	return true, tx.Commit()
}

// setPhaseTx moves to phase if the condition holds. The deadline of the
// phase that ends is cleared. The change is recorded; notify marks it as
// a real change (not the initial row from a migration), so that members
// get an email about it.
func setPhaseTx(tx *sql.Tx, phase string, now time.Time, cond string, args ...any) (bool, error) {
	// In SET, "phase" still means the old phase.
	res, err := tx.Exec(`UPDATE settings SET phase = ?,
			nominating_deadline = CASE WHEN phase = 'nominating' THEN NULL ELSE nominating_deadline END,
			voting_deadline = CASE WHEN phase = 'voting' THEN NULL ELSE voting_deadline END
		WHERE id = 1 AND `+cond, append([]any{phase}, args...)...)
	if err != nil {
		return false, fmt.Errorf("set phase: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	if _, err := tx.Exec("INSERT INTO phase_changes (phase, changed_at, notify) VALUES (?, ?, 1)", phase, now.Unix()); err != nil {
		return false, fmt.Errorf("record phase change: %w", err)
	}
	return true, nil
}

// AdvanceDue ends phases whose deadline is at or before now: nominating
// becomes voting, voting becomes revealed. It returns the phases entered.
func (s *SettingsStore) AdvanceDue(now time.Time) ([]string, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var entered []string
	steps := []struct{ from, to, deadline string }{
		{model.PhaseNominating, model.PhaseVoting, "nominating_deadline"},
		{model.PhaseVoting, model.PhaseRevealed, "voting_deadline"},
	}
	for _, st := range steps {
		changed, err := setPhaseTx(tx, st.to, now, "phase = ? AND "+st.deadline+" <= ?", st.from, now.Unix())
		if err != nil {
			return nil, err
		}
		if changed {
			entered = append(entered, st.to)
		}
	}
	return entered, tx.Commit()
}

// SetSchedule stores the club time zone ("" = server default) and the
// deadlines (nil = none).
func (s *SettingsStore) SetSchedule(timezone string, nominating, voting *time.Time) error {
	var tz any
	if timezone != "" {
		tz = timezone
	}
	_, err := s.db.Exec("UPDATE settings SET timezone = ?, nominating_deadline = ?, voting_deadline = ? WHERE id = 1",
		tz, unixOrNil(nominating), unixOrNil(voting))
	if err != nil {
		return fmt.Errorf("set schedule: %w", err)
	}
	return nil
}

func unixPtr(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(v.Int64, 0).UTC()
	return &t
}

func unixOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}
