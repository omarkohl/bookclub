// Package scheduler runs the background work that depends on time: phase
// deadlines and reminder emails.
package scheduler

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/omar/bookclub/internal/mail"
	"github.com/omar/bookclub/internal/model"
	"github.com/omar/bookclub/internal/store"
)

const (
	// Interval is how often Run calls Tick.
	Interval = time.Minute
	// phaseMailDelay lets an admin undo a wrong phase change before
	// anyone gets an email about it.
	phaseMailDelay = 5 * time.Minute
	// phaseMailMaxAge stops emails about old phase changes, e.g. after
	// email was turned on later.
	phaseMailMaxAge = 24 * time.Hour
	// reminderLead is how long before a deadline the reminders go out.
	reminderLead = 24 * time.Hour
)

// Config configures a Scheduler.
type Config struct {
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Mailer sends reminder emails; nil turns them off.
	Mailer mail.Sender
	// BaseURL and Club build the links in emails.
	BaseURL string
	Club    string
	// DefaultTimezone is the club time zone until an admin sets one.
	DefaultTimezone string
}

type Scheduler struct {
	cfg      Config
	settings *store.SettingsStore
	notes    *store.NotificationStore
}

// New returns a scheduler.
func New(db *sql.DB, cfg Config) *Scheduler {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.DefaultTimezone == "" {
		cfg.DefaultTimezone = "UTC"
	}
	return &Scheduler{cfg: cfg, settings: store.NewSettingsStore(db), notes: store.NewNotificationStore(db)}
}

// Tick does all work that is due now.
func (s *Scheduler) Tick(ctx context.Context) error {
	now := s.cfg.Now()
	entered, err := s.settings.AdvanceDue(now)
	if err != nil {
		return err
	}
	for _, p := range entered {
		log.Printf("deadline reached: phase is now %s", p)
	}
	if s.cfg.Mailer == nil {
		return nil
	}
	return s.remind(ctx, now)
}

// remind sends the emails that are due. Each email is sent at most once
// per phase change; failed ones are tried again on the next tick.
func (s *Scheduler) remind(ctx context.Context, now time.Time) error {
	settings, err := s.settings.Get()
	if err != nil {
		return err
	}
	if settings.Timezone == "" {
		settings.Timezone = s.cfg.DefaultTimezone
	}
	pc, err := s.notes.LatestPhaseChange()
	if err != nil {
		return err
	}
	// Only the latest change counts: if the phase changed again within
	// the delay, the earlier email is skipped.
	age := now.Sub(pc.ChangedAt)
	if pc.Notify && age >= phaseMailDelay && age < phaseMailMaxAge {
		kind := map[string]string{
			model.PhaseNominating: model.NotifyNominatingStarted,
			model.PhaseVoting:     model.NotifyVotingStarted,
			model.PhaseRevealed:   model.NotifyRevealed,
		}[pc.Phase]
		if err := s.send(ctx, now, pc.ID, kind, settings, nil); err != nil {
			return err
		}
	}
	due := func(d *time.Time) bool {
		return d != nil && !now.Before(d.Add(-reminderLead)) && now.Before(*d)
	}
	if settings.Phase == model.PhaseNominating && due(settings.NominatingDeadline) {
		err := s.send(ctx, now, pc.ID, model.NotifyNominatingReminder, settings,
			func(r store.Recipient) bool { return !r.HasNomination })
		if err != nil {
			return err
		}
	}
	if settings.Phase == model.PhaseVoting && due(settings.VotingDeadline) {
		err := s.send(ctx, now, pc.ID, model.NotifyVotingReminder, settings,
			func(r store.Recipient) bool { return r.CreditsUsed < settings.CreditBudget })
		if err != nil {
			return err
		}
	}
	return nil
}

// send emails kind to all recipients that want it and pass the filter.
func (s *Scheduler) send(ctx context.Context, now time.Time, phaseChangeID int, kind string,
	settings *model.Settings, filter func(store.Recipient) bool) error {
	recipients, err := s.notes.Recipients(kind, phaseChangeID)
	if err != nil {
		return err
	}
	secret, err := s.notes.Secret(unsubscribeSecret)
	if err != nil {
		return err
	}
	for _, r := range recipients {
		if filter != nil && !filter(r) {
			continue
		}
		// Count the attempt first, so that crashes cannot make retries endless.
		if err := s.notes.Attempt(phaseChangeID, kind, r.ID); err != nil {
			return err
		}
		m := s.compose(kind, r, settings, UnsubscribeToken(secret, r.ID, kind))
		if err := s.cfg.Mailer.Send(ctx, m); err != nil {
			log.Printf("reminder %s to participant %d: %v", kind, r.ID, err)
			continue
		}
		if err := s.notes.Sent(phaseChangeID, kind, r.ID, now); err != nil {
			return err
		}
	}
	return nil
}

// Run calls Tick every Interval until ctx ends.
func (s *Scheduler) Run(ctx context.Context) {
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		if err := s.Tick(ctx); err != nil {
			log.Printf("scheduler: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
