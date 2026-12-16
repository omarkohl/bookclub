// Package scheduler runs the background work that depends on time:
// phase deadlines.
package scheduler

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/omar/bookclub/internal/store"
)

// Interval is how often Run calls Tick.
const Interval = time.Minute

type Scheduler struct {
	settings *store.SettingsStore
	now      func() time.Time
}

// New returns a scheduler. now is the clock (time.Now in production).
func New(db *sql.DB, now func() time.Time) *Scheduler {
	return &Scheduler{settings: store.NewSettingsStore(db), now: now}
}

// Tick does all work that is due now.
func (s *Scheduler) Tick() error {
	entered, err := s.settings.AdvanceDue(s.now())
	for _, p := range entered {
		log.Printf("deadline reached: phase is now %s", p)
	}
	return err
}

// Run calls Tick every Interval until ctx ends.
func (s *Scheduler) Run(ctx context.Context) {
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		if err := s.Tick(); err != nil {
			log.Printf("scheduler: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
