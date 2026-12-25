package handler_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/omar/bookclub/internal/handler"
	"github.com/omar/bookclub/internal/mail"
	"github.com/omar/bookclub/internal/scheduler"
)

var unsubscribeLinkRe = regexp.MustCompile(`https://club\.example/testclub/unsubscribe/([0-9A-Za-z._-]+)`)

type reminderEnv struct {
	srv   *httptest.Server
	db    *sql.DB
	clock *fakeClock
	rec   *mail.Recorder
	t0    time.Time
}

// setupReminderServer starts a mail-enabled server at 2030-01-01 00:00 UTC.
func setupReminderServer(t *testing.T) *reminderEnv {
	t.Helper()
	t0 := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	e := &reminderEnv{clock: &fakeClock{now: t0}, rec: &mail.Recorder{}, t0: t0}
	e.srv, e.db = setupTestServerDB(t, func(c *handler.Config) {
		c.Now = e.clock.Now
		c.Mailer = e.rec
	})
	return e
}

// at moves the clock to t0+d and runs the scheduler.
func (e *reminderEnv) at(t *testing.T, d time.Duration) {
	t.Helper()
	e.clock.Set(e.t0.Add(d))
	s := scheduler.New(e.db, scheduler.Config{
		Now: e.clock.Now, Mailer: e.rec, BaseURL: "https://club.example", Club: "testclub",
	})
	if err := s.Tick(context.Background()); err != nil {
		t.Fatalf("tick: %v", err)
	}
}

// mailsTo returns the mails to addr whose subject contains subject.
func (e *reminderEnv) mailsTo(addr, subject string) []mail.Message {
	var out []mail.Message
	for _, m := range e.rec.Sent() {
		if m.To == addr && strings.Contains(m.Subject, subject) {
			out = append(out, m)
		}
	}
	return out
}

// member creates a participant with a confirmed address (set by the admin).
func (e *reminderEnv) member(t *testing.T, name, addr string) (int, *http.Client) {
	t.Helper()
	p := createParticipant(t, e.srv, name)
	c := loginAs(t, e.srv, p.ID)
	if addr != "" {
		// A new address ends the session; the password lets them log in again.
		if st := setPassword(t, e.srv, c, `{"new_password":"memberpass"}`); st != http.StatusNoContent {
			t.Fatalf("set password: %d", st)
		}
		url := fmt.Sprintf("%s%sparticipants/%d/email", e.srv.URL, adminBase, p.ID)
		if st := status(t, adminC(t, e.srv), http.MethodPut, url, fmt.Sprintf(`{"email":%q,"skip_confirmation":true}`, addr)); st != http.StatusOK {
			t.Fatalf("set email: %d", st)
		}
		_, _, c = tryLogin(t, e.srv, fmt.Sprintf(`{"participant_id":%d,"password":"memberpass"}`, p.ID))
	}
	return p.ID, c
}

func setPref(t *testing.T, e *reminderEnv, c *http.Client, kind string, on bool) {
	t.Helper()
	body := fmt.Sprintf(`{"kind":%q,"enabled":%v}`, kind, on)
	if st := status(t, c, http.MethodPut, e.srv.URL+"/api/testclub/notifications", body); st != http.StatusNoContent {
		t.Fatalf("set pref: expected 204, got %d", st)
	}
}

func TestReminders_PhaseChangeMailAfterDelay(t *testing.T) {
	e := setupReminderServer(t)
	user := e.srv.URL + "/api/testclub/"
	_, alice := e.member(t, "Alice", "alice@example.com")
	_, bob := e.member(t, "Bob", "bob@example.com")
	e.member(t, "Carl", "")
	setPref(t, e, bob, "voting_started", false)

	resp := postJSON(t, alice, user+"books", `{"title":"Dune","authors":"Frank Herbert"}`)
	resp.Body.Close()
	resp = postJSON(t, alice, user+"votes", `{"votes":[{"book_id":1,"credits":4}]}`)
	resp.Body.Close()

	setPhase(t, e.srv, "voting")
	e.at(t, 4*time.Minute)
	if n := len(e.rec.Sent()); n != 0 {
		t.Fatalf("no mail before 5 minutes, got %d", n)
	}
	e.at(t, 5*time.Minute)
	got := e.mailsTo("alice@example.com", "Voting")
	if len(got) != 1 {
		t.Fatalf("expected 1 voting mail to Alice, got %d (all: %d)", len(got), len(e.rec.Sent()))
	}
	m := got[0]
	if !strings.Contains(m.Text, "You have used 4 of 100 credits.") {
		t.Errorf("mail should state credits: %q", m.Text)
	}
	if !strings.Contains(m.Text, "https://club.example/testclub/") {
		t.Errorf("mail should link to the club: %q", m.Text)
	}
	if !unsubscribeLinkRe.MatchString(m.Text) || m.Headers["List-Unsubscribe"] == "" {
		t.Errorf("mail needs an unsubscribe link and header: %q %v", m.Text, m.Headers)
	}
	if len(e.rec.Sent()) != 1 {
		t.Errorf("only Alice should get it (Bob opted out, Carl has no address); got %d", len(e.rec.Sent()))
	}
	e.at(t, 6*time.Minute)
	if len(e.rec.Sent()) != 1 {
		t.Error("the mail must be sent only once")
	}
}

func TestReminders_SkipWhenPhaseChangedAgain(t *testing.T) {
	e := setupReminderServer(t)
	e.member(t, "Alice", "alice@example.com")
	setPhase(t, e.srv, "voting")
	e.clock.Set(e.t0.Add(2 * time.Minute))
	setPhase(t, e.srv, "revealed")

	e.at(t, 6*time.Minute)
	if n := len(e.rec.Sent()); n != 0 {
		t.Fatalf("expected no mail yet, got %d", n)
	}
	e.at(t, 7*time.Minute)
	if len(e.mailsTo("alice@example.com", "Voting")) != 0 {
		t.Error("the voting mail must be skipped")
	}
	if len(e.mailsTo("alice@example.com", "Results")) != 1 {
		t.Error("expected the results mail")
	}
}

func TestReminders_NoMailForInitialPhase(t *testing.T) {
	e := setupReminderServer(t)
	e.member(t, "Alice", "alice@example.com")
	e.at(t, time.Hour)
	if n := len(e.rec.Sent()); n != 0 {
		t.Errorf("a new club must not mail anyone, got %d", n)
	}
}

func TestReminders_VotingDeadline(t *testing.T) {
	e := setupReminderServer(t)
	user := e.srv.URL + "/api/testclub/"
	_, alice := e.member(t, "Alice", "alice@example.com")
	e.member(t, "Bob", "bob@example.com")
	resp := postJSON(t, alice, user+"books", `{"title":"Dune","authors":"Frank Herbert"}`)
	resp.Body.Close()
	resp = postJSON(t, alice, user+"votes", `{"votes":[{"book_id":1,"credits":100}]}`)
	resp.Body.Close()

	setPhase(t, e.srv, "voting")
	putSchedule(t, e.srv, `{"timezone":"UTC","voting_deadline":"2030-01-05T18:00"}`)
	deadline := 4*24*time.Hour + 18*time.Hour

	e.at(t, deadline-25*time.Hour)
	if len(e.mailsTo("bob@example.com", "Voting ends")) != 0 {
		t.Fatal("too early for the reminder")
	}
	e.at(t, deadline-23*time.Hour)
	got := e.mailsTo("bob@example.com", "Voting ends")
	if len(got) != 1 {
		t.Fatalf("expected a reminder to Bob, got %d", len(got))
	}
	if !strings.Contains(got[0].Text, "You have 100 of 100 credits left.") || !strings.Contains(got[0].Text, "2030-01-05 18:00 (UTC)") {
		t.Errorf("unexpected text: %q", got[0].Text)
	}
	if len(e.mailsTo("alice@example.com", "Voting ends")) != 0 {
		t.Error("Alice used all credits; no reminder")
	}
	e.at(t, deadline-22*time.Hour)
	if len(e.mailsTo("bob@example.com", "Voting ends")) != 1 {
		t.Error("the reminder must be sent only once")
	}
}

func TestReminders_NominatingReminderIsOptIn(t *testing.T) {
	e := setupReminderServer(t)
	e.member(t, "Alice", "alice@example.com")
	_, bob := e.member(t, "Bob", "bob@example.com")
	setPref(t, e, bob, "nominating_reminder", true)
	putSchedule(t, e.srv, `{"timezone":"UTC","nominating_deadline":"2030-01-02T12:00"}`)

	e.at(t, 13*time.Hour)
	if len(e.mailsTo("alice@example.com", "Nominations close")) != 0 {
		t.Error("the nominating reminder is off by default")
	}
	if len(e.mailsTo("bob@example.com", "Nominations close")) != 1 {
		t.Error("Bob opted in and has no nomination")
	}
}

func TestReminders_RetryAtMostThreeTimes(t *testing.T) {
	e := setupReminderServer(t)
	e.member(t, "Alice", "alice@example.com")
	setPhase(t, e.srv, "revealed")
	e.rec.Err = errors.New("smtp down")
	for i := 0; i < 3; i++ {
		e.at(t, time.Duration(5+i)*time.Minute)
	}
	e.rec.Err = nil
	e.at(t, 10*time.Minute)
	if n := len(e.rec.Sent()); n != 0 {
		t.Errorf("no fourth attempt, got %d mails", n)
	}
}

func TestReminders_RetryAfterFailure(t *testing.T) {
	e := setupReminderServer(t)
	e.member(t, "Alice", "alice@example.com")
	setPhase(t, e.srv, "revealed")
	e.rec.Err = errors.New("smtp down")
	e.at(t, 5*time.Minute)
	e.rec.Err = nil
	e.at(t, 6*time.Minute)
	if n := len(e.mailsTo("alice@example.com", "Results")); n != 1 {
		t.Errorf("expected the mail on the next tick, got %d", n)
	}
}

func TestUnsubscribe(t *testing.T) {
	e := setupReminderServer(t)
	_, alice := e.member(t, "Alice", "alice@example.com")
	setPhase(t, e.srv, "revealed")
	e.at(t, 5*time.Minute)
	g := unsubscribeLinkRe.FindStringSubmatch(e.rec.Last().Text)
	if g == nil {
		t.Fatal("no unsubscribe link")
	}
	base := e.srv.URL + "/api/testclub/unsubscribe/"
	// Tampered tokens are refused.
	if st := status(t, newClient(t), http.MethodPost, base+g[1]+"0", ""); st != http.StatusNotFound {
		t.Errorf("tampered: expected 404, got %d", st)
	}
	// No login needed.
	if st := status(t, newClient(t), http.MethodPost, base+g[1], ""); st != http.StatusOK {
		t.Fatalf("unsubscribe: expected 200, got %d", st)
	}
	prefs := notificationPrefs(t, e, alice)
	if prefs["revealed"] {
		t.Error("revealed mails should be off")
	}
	if !prefs["voting_started"] {
		t.Error("other kinds stay on")
	}
}

func notificationPrefs(t *testing.T, e *reminderEnv, c *http.Client) map[string]bool {
	t.Helper()
	resp, err := c.Get(e.srv.URL + "/api/testclub/notifications")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var list []struct {
		Kind    string `json:"kind"`
		Enabled bool   `json:"enabled"`
	}
	if err := jsonDecode(resp, &list); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, p := range list {
		out[p.Kind] = p.Enabled
	}
	return out
}

func TestNotificationPrefs_Defaults(t *testing.T) {
	e := setupReminderServer(t)
	_, alice := e.member(t, "Alice", "alice@example.com")
	want := map[string]bool{
		"nominating_started": true, "nominating_reminder": false,
		"voting_started": true, "voting_reminder": true, "revealed": true,
	}
	got := notificationPrefs(t, e, alice)
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: expected %v, got %v", k, v, got[k])
		}
	}
	if st := status(t, alice, http.MethodPut, e.srv.URL+"/api/testclub/notifications", `{"kind":"spam","enabled":true}`); st != http.StatusBadRequest {
		t.Errorf("unknown kind: expected 400, got %d", st)
	}
}

func jsonDecode(resp *http.Response, v any) error {
	return json.NewDecoder(resp.Body).Decode(v)
}
