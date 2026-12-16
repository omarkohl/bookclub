package handler_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/omar/bookclub/internal/handler"
	"github.com/omar/bookclub/internal/model"
	"github.com/omar/bookclub/internal/scheduler"
)

// fakeClock is a settable clock for deadline tests.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// setupClockServer starts a server at 2030-01-01 00:00 UTC whose default
// club time zone is Europe/Berlin.
func setupClockServer(t *testing.T) (*httptest.Server, *sql.DB, *fakeClock) {
	t.Helper()
	clock := &fakeClock{now: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)}
	srv, db := setupTestServerDB(t, func(c *handler.Config) {
		c.Now = clock.Now
		c.DefaultTimezone = "Europe/Berlin"
	})
	return srv, db, clock
}

func putSchedule(t *testing.T, srv *httptest.Server, body string) (model.Settings, int) {
	t.Helper()
	resp := doJSON(t, adminC(t, srv), http.MethodPut, srv.URL+adminBase+"schedule", body)
	var s model.Settings
	json.NewDecoder(resp.Body).Decode(&s)
	resp.Body.Close()
	return s, resp.StatusCode
}

func adminSettings(t *testing.T, srv *httptest.Server) model.Settings {
	t.Helper()
	resp, err := adminC(t, srv).Get(srv.URL + adminBase + "settings")
	if err != nil {
		t.Fatal(err)
	}
	var s model.Settings
	json.NewDecoder(resp.Body).Decode(&s)
	resp.Body.Close()
	return s
}

func tick(t *testing.T, db *sql.DB, clock *fakeClock) {
	t.Helper()
	if err := scheduler.New(db, scheduler.Config{Now: clock.Now}).Tick(context.Background()); err != nil {
		t.Fatalf("tick: %v", err)
	}
}

func TestSchedule_DefaultTimezone(t *testing.T) {
	srv, _, _ := setupClockServer(t)
	if s := adminSettings(t, srv); s.Timezone != "Europe/Berlin" {
		t.Errorf("expected Europe/Berlin, got %q", s.Timezone)
	}
}

func TestSchedule_SetDeadlinesInClubTime(t *testing.T) {
	srv, _, _ := setupClockServer(t)
	s, st := putSchedule(t, srv, `{"timezone":"Europe/Berlin","nominating_deadline":"2030-01-10T18:00","voting_deadline":"2030-01-17T18:00"}`)
	if st != http.StatusOK {
		t.Fatalf("expected 200, got %d", st)
	}
	want := time.Date(2030, 1, 10, 17, 0, 0, 0, time.UTC)
	if s.NominatingDeadline == nil || !s.NominatingDeadline.Equal(want) {
		t.Errorf("expected nominating deadline %v, got %v", want, s.NominatingDeadline)
	}
	// The answer is in club time so that the UI can show it as is.
	if _, off := s.NominatingDeadline.Zone(); off != 3600 {
		t.Errorf("expected +01:00 offset, got %d", off)
	}
	// Users see the deadlines too.
	ac := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	if us := userSettings(t, srv, ac); us.VotingDeadline == nil || us.Timezone != "Europe/Berlin" {
		t.Errorf("users should see deadlines, got %+v", us)
	}
}

func TestSchedule_Validation(t *testing.T) {
	srv, _, _ := setupClockServer(t)
	for _, body := range []string{
		`{"timezone":"Mars/Olympus"}`,
		`{"timezone":"UTC","nominating_deadline":"2029-12-31T12:00"}`, // past
		`{"timezone":"UTC","nominating_deadline":"tomorrow"}`,
		`{"timezone":"UTC","nominating_deadline":"2030-01-10T18:00","voting_deadline":"2030-01-09T18:00"}`,
	} {
		if _, st := putSchedule(t, srv, body); st != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d", body, st)
		}
	}
	// Clearing both is fine.
	if _, st := putSchedule(t, srv, `{"timezone":"UTC","nominating_deadline":"","voting_deadline":""}`); st != http.StatusOK {
		t.Errorf("clear: expected 200, got %d", st)
	}
}

func TestSchedule_DeadlinesMoveThePhase(t *testing.T) {
	srv, db, clock := setupClockServer(t)
	putSchedule(t, srv, `{"timezone":"UTC","nominating_deadline":"2030-01-10T18:00","voting_deadline":"2030-01-17T18:00"}`)

	clock.Set(time.Date(2030, 1, 10, 17, 59, 0, 0, time.UTC))
	tick(t, db, clock)
	if s := adminSettings(t, srv); s.Phase != model.PhaseNominating {
		t.Fatalf("before the deadline: expected nominating, got %s", s.Phase)
	}

	clock.Set(time.Date(2030, 1, 10, 18, 0, 0, 0, time.UTC))
	tick(t, db, clock)
	s := adminSettings(t, srv)
	if s.Phase != model.PhaseVoting || s.NominatingDeadline != nil || s.VotingDeadline == nil {
		t.Fatalf("expected voting, nominating deadline cleared; got %+v", s)
	}

	clock.Set(time.Date(2030, 1, 18, 0, 0, 0, 0, time.UTC))
	tick(t, db, clock)
	if s := adminSettings(t, srv); s.Phase != model.PhaseRevealed || s.VotingDeadline != nil {
		t.Errorf("expected revealed, voting deadline cleared; got %+v", s)
	}
}

func TestSchedule_ManualPhaseChange(t *testing.T) {
	srv, db, clock := setupClockServer(t)
	putSchedule(t, srv, `{"timezone":"UTC","nominating_deadline":"2030-01-10T18:00","voting_deadline":"2030-01-17T18:00"}`)

	// Ending a phase by hand clears its deadline.
	if st := setPhase(t, srv, "voting"); st != http.StatusOK {
		t.Fatalf("expected 200, got %d", st)
	}
	if s := adminSettings(t, srv); s.NominatingDeadline != nil {
		t.Errorf("nominating deadline should be cleared, got %v", s.NominatingDeadline)
	}

	// While nominating, a voting deadline does not act; switching to
	// voting after it passed is refused until it is moved or cleared.
	setPhase(t, srv, "nominating")
	if s := adminSettings(t, srv); s.VotingDeadline != nil {
		t.Errorf("leaving voting should clear its deadline, got %v", s.VotingDeadline)
	}
	putSchedule(t, srv, `{"timezone":"UTC","voting_deadline":"2030-01-17T18:00"}`)
	clock.Set(time.Date(2030, 1, 20, 0, 0, 0, 0, time.UTC))
	tick(t, db, clock)
	if s := adminSettings(t, srv); s.Phase != model.PhaseNominating {
		t.Fatalf("expected nominating, got %s", s.Phase)
	}
	if st := setPhase(t, srv, "voting"); st != http.StatusBadRequest {
		t.Errorf("past voting deadline: expected 400, got %d", st)
	}
	putSchedule(t, srv, `{"timezone":"UTC","voting_deadline":""}`)
	if st := setPhase(t, srv, "voting"); st != http.StatusOK {
		t.Errorf("after clearing: expected 200, got %d", st)
	}
}
