package store

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/omar/bookclub/internal/model"
)

type NotificationStore struct {
	db *sql.DB
}

func NewNotificationStore(db *sql.DB) *NotificationStore {
	return &NotificationStore{db: db}
}

// PhaseChange is one row of phase_changes.
type PhaseChange struct {
	ID        int
	Phase     string
	ChangedAt time.Time
	// Notify is false for the initial row made by a migration.
	Notify bool
}

// LatestPhaseChange returns the current phase change.
func (s *NotificationStore) LatestPhaseChange() (*PhaseChange, error) {
	pc := &PhaseChange{}
	var at int64
	err := s.db.QueryRow("SELECT id, phase, changed_at, notify FROM phase_changes ORDER BY id DESC LIMIT 1").
		Scan(&pc.ID, &pc.Phase, &at, &pc.Notify)
	if err != nil {
		return nil, fmt.Errorf("latest phase change: %w", err)
	}
	pc.ChangedAt = time.Unix(at, 0).UTC()
	return pc, nil
}

// Recipient is a participant who may get an email of some kind.
type Recipient struct {
	ID            int
	Name          string
	Email         string
	Language      string
	CreditsUsed   int
	HasNomination bool
}

// maxAttempts is how often sending one email is tried.
const maxAttempts = 3

// Recipients returns the participants with an address who want emails of
// kind and did not get (or give up on) the one for phaseChangeID.
func (s *NotificationStore) Recipients(kind string, phaseChangeID int) ([]Recipient, error) {
	def, ok := model.NotificationDefault(kind)
	if !ok {
		return nil, fmt.Errorf("unknown notification kind %q", kind)
	}
	rows, err := s.db.Query(`
		SELECT p.id, p.name, p.email, p.language,
			COALESCE((SELECT SUM(credits) FROM votes v WHERE v.participant_id = p.id), 0),
			EXISTS (SELECT 1 FROM books b WHERE b.nominated_by = p.id AND b.status = 'nominated')
		FROM participants p
		LEFT JOIN notification_prefs np ON np.participant_id = p.id AND np.kind = ?
		LEFT JOIN notifications_sent ns ON ns.participant_id = p.id AND ns.kind = ? AND ns.phase_change_id = ?
		WHERE p.email IS NOT NULL
			AND COALESCE(np.enabled, ?) = 1
			AND (ns.participant_id IS NULL OR (ns.sent_at IS NULL AND ns.attempts < ?))
		ORDER BY p.id`, kind, kind, phaseChangeID, def, maxAttempts)
	if err != nil {
		return nil, fmt.Errorf("list recipients: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Recipient
	for rows.Next() {
		var r Recipient
		if err := rows.Scan(&r.ID, &r.Name, &r.Email, &r.Language, &r.CreditsUsed, &r.HasNomination); err != nil {
			return nil, fmt.Errorf("scan recipient: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Attempt records a try to send one email, before sending.
func (s *NotificationStore) Attempt(phaseChangeID int, kind string, participantID int) error {
	_, err := s.db.Exec(`INSERT INTO notifications_sent (phase_change_id, kind, participant_id, attempts)
		VALUES (?, ?, ?, 1)
		ON CONFLICT (phase_change_id, kind, participant_id) DO UPDATE SET attempts = attempts + 1`,
		phaseChangeID, kind, participantID)
	return err
}

// Sent records that one email went out.
func (s *NotificationStore) Sent(phaseChangeID int, kind string, participantID int, at time.Time) error {
	_, err := s.db.Exec(`UPDATE notifications_sent SET sent_at = ?
		WHERE phase_change_id = ? AND kind = ? AND participant_id = ?`,
		at.Unix(), phaseChangeID, kind, participantID)
	return err
}

// Prefs returns all kinds with the participant's choice or the default.
func (s *NotificationStore) Prefs(participantID int) ([]model.NotificationPref, error) {
	rows, err := s.db.Query("SELECT kind, enabled FROM notification_prefs WHERE participant_id = ?", participantID)
	if err != nil {
		return nil, fmt.Errorf("get prefs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	set := map[string]bool{}
	for rows.Next() {
		var k string
		var on bool
		if err := rows.Scan(&k, &on); err != nil {
			return nil, err
		}
		set[k] = on
	}
	out := append([]model.NotificationPref(nil), model.NotificationKinds...)
	for i := range out {
		if on, ok := set[out[i].Kind]; ok {
			out[i].Enabled = on
		}
	}
	return out, rows.Err()
}

// SetPref stores a participant's choice for one kind.
func (s *NotificationStore) SetPref(participantID int, kind string, enabled bool) error {
	_, err := s.db.Exec(`INSERT INTO notification_prefs (participant_id, kind, enabled) VALUES (?, ?, ?)
		ON CONFLICT (participant_id, kind) DO UPDATE SET enabled = excluded.enabled`,
		participantID, kind, enabled)
	return err
}

// Secret returns a server secret made by a migration.
func (s *NotificationStore) Secret(name string) ([]byte, error) {
	var v string
	if err := s.db.QueryRow("SELECT value FROM app_secrets WHERE name = ?", name).Scan(&v); err != nil {
		return nil, fmt.Errorf("get secret %s: %w", name, err)
	}
	return []byte(v), nil
}
