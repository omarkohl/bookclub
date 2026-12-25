package handler_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omar/bookclub/internal/handler"
	"github.com/omar/bookclub/internal/mail"
	"github.com/omar/bookclub/internal/store"
)

// reqStatus sends a JSON request and returns the status code.
func reqStatus(t *testing.T, c *http.Client, method, url, body string) int {
	t.Helper()
	resp := doJSON(t, c, method, url, body)
	resp.Body.Close()
	return resp.StatusCode
}

// askConfirmation asks to set addr and returns the token of the confirmation link.
func askConfirmation(t *testing.T, srv *httptest.Server, rec *mail.Recorder, c *http.Client, body string) string {
	t.Helper()
	if st := reqStatus(t, c, http.MethodPut, srv.URL+"/api/testclub/email", body); st != http.StatusAccepted {
		t.Fatalf("set email: expected 202, got %d", st)
	}
	return linkToken(t, confirmLinkRe, rec.Last())
}

// Anyone can log in by name until a member has a login method. That access,
// and a confirmation link asked for with it, must end when they get one.
func TestLoginMethodChange_EndsEarlierAccess(t *testing.T) {
	const intruderMail = `{"email":"intruder@example.com"}`
	type env struct {
		srv   *httptest.Server
		rec   *mail.Recorder
		id    int
		alice *http.Client
	}
	adminPut := func(t *testing.T, e env, path, body string) {
		t.Helper()
		url := fmt.Sprintf("%s%sparticipants/%d/%s", e.srv.URL, adminBase, e.id, path)
		if st := reqStatus(t, adminC(t, e.srv), http.MethodPut, url, body); st != http.StatusOK {
			t.Fatalf("admin PUT %s: expected 200, got %d", path, st)
		}
	}
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, e env)
	}{
		{"member sets a password", func(t *testing.T, e env) {
			if st := setPassword(t, e.srv, e.alice, `{"new_password":"alicepass"}`); st != http.StatusNoContent {
				t.Fatalf("set password: got %d", st)
			}
		}},
		{"member logs out everywhere", func(t *testing.T, e env) {
			if st := reqStatus(t, e.alice, http.MethodPost, e.srv.URL+"/api/testclub/logout-all", ""); st != http.StatusNoContent {
				t.Fatalf("logout-all: got %d", st)
			}
		}},
		{"member sets the required password at login", func(t *testing.T, e env) {
			st := reqStatus(t, adminC(t, e.srv), http.MethodPut, e.srv.URL+adminBase+"settings", `{"credit_budget":100,"require_login_method":true}`)
			if st != http.StatusOK {
				t.Fatalf("settings: got %d", st)
			}
			st, _, _ = tryLogin(t, e.srv, fmt.Sprintf(`{"participant_id":%d,"new_password":"alicepass"}`, e.id))
			if st != http.StatusOK {
				t.Fatalf("login: got %d", st)
			}
		}},
		{"admin sets an address", func(t *testing.T, e env) {
			adminPut(t, e, "email", `{"email":"alice@example.com","skip_confirmation":true}`)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, rec := setupMailServer(t)
			id := createParticipant(t, srv, "Alice").ID
			intruder := loginAs(t, srv, id)
			token := askConfirmation(t, srv, rec, intruder, intruderMail)
			tc.change(t, env{srv, rec, id, loginAs(t, srv, id)})

			if st := meStatus(t, srv, intruder); st != http.StatusUnauthorized {
				t.Errorf("earlier session: expected 401, got %d", st)
			}
			if st := reqStatus(t, newClient(t), http.MethodPost, srv.URL+"/api/testclub/confirm-email/"+token, ""); st != http.StatusNotFound {
				t.Errorf("earlier confirmation link: expected 404, got %d", st)
			}
		})
	}
}

func TestSetupLink_EndsPendingConfirmation(t *testing.T) {
	rec := &mail.Recorder{}
	srv, db := setupEmptyServerWith(t, func(c *handler.Config) { c.Mailer = rec })
	p, err := store.NewParticipantStore(db).Create("Alice")
	if err != nil {
		t.Fatal(err)
	}
	token := askConfirmation(t, srv, rec, loginAs(t, srv, p.ID), `{"email":"intruder@example.com"}`)
	setup, err := store.NewSetupTokenStore(db).CreateBootstrap()
	if err != nil {
		t.Fatal(err)
	}
	st := reqStatus(t, newClient(t), http.MethodPost, srv.URL+"/api/testclub/setup/"+setup, fmt.Sprintf(`{"participant_id":%d,"password":"alicepass"}`, p.ID))
	if st != http.StatusOK {
		t.Fatalf("setup: got %d", st)
	}
	if st := reqStatus(t, newClient(t), http.MethodPost, srv.URL+"/api/testclub/confirm-email/"+token, ""); st != http.StatusNotFound {
		t.Errorf("expected 404 for the old confirmation link, got %d", st)
	}
}

func TestConfirmEmail_EndsOtherSessions(t *testing.T) {
	srv, rec := setupMailServer(t)
	id := createParticipant(t, srv, "Alice").ID
	intruder, alice := loginAs(t, srv, id), loginAs(t, srv, id)
	confirmEmail(t, srv, rec, alice, "alice@example.com")
	if st := meStatus(t, srv, intruder); st != http.StatusUnauthorized {
		t.Errorf("other session: expected 401, got %d", st)
	}
	if st := meStatus(t, srv, alice); st != http.StatusOK {
		t.Errorf("the browser that asked must stay logged in, got %d", st)
	}
}

func TestPromoteAdmin_NeedsNewLogin(t *testing.T) {
	srv := setupTestServer(t)
	id := createParticipant(t, srv, "Alice").ID
	c := loginAs(t, srv, id)
	setPassword(t, srv, c, `{"new_password":"alicepass"}`)
	url := fmt.Sprintf("%s%sparticipants/%d/admin", srv.URL, adminBase, id)
	if st := reqStatus(t, adminC(t, srv), http.MethodPut, url, `{"is_admin":true}`); st != http.StatusOK {
		t.Fatalf("promote: got %d", st)
	}
	if st := meStatus(t, srv, c); st != http.StatusUnauthorized {
		t.Errorf("a session from before must not get admin rights, got %d", st)
	}
	// Setting the same role again changes nothing.
	_, _, c = tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d,"password":"alicepass"}`, id))
	reqStatus(t, adminC(t, srv), http.MethodPut, url, `{"is_admin":true}`)
	if st := meStatus(t, srv, c); st != http.StatusOK {
		t.Errorf("no role change: expected 200, got %d", st)
	}
}

// An address is a login method, so changing it needs the password, as
// changing the password does.
func TestEmail_ChangeNeedsCurrentPassword(t *testing.T) {
	srv, rec := setupMailServer(t)
	c := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	setPassword(t, srv, c, `{"new_password":"alicepass"}`)
	url := srv.URL + "/api/testclub/email"
	n := len(rec.Sent())
	for _, body := range []string{`{"email":"a@example.com"}`, `{"email":"a@example.com","current_password":"wrongpass"}`} {
		if st := reqStatus(t, c, http.MethodPut, url, body); st != http.StatusForbidden {
			t.Errorf("PUT %s: expected 403, got %d", body, st)
		}
	}
	if len(rec.Sent()) != n {
		t.Error("no mail may be sent without the password")
	}
	token := askConfirmation(t, srv, rec, c, `{"email":"a@example.com","current_password":"alicepass"}`)
	if st := reqStatus(t, newClient(t), http.MethodPost, srv.URL+"/api/testclub/confirm-email/"+token, ""); st != http.StatusOK {
		t.Fatalf("confirm: got %d", st)
	}
	if st := reqStatus(t, c, http.MethodDelete, url, ""); st != http.StatusForbidden {
		t.Errorf("DELETE without password: expected 403, got %d", st)
	}
	if st := reqStatus(t, c, http.MethodDelete, url, `{"current_password":"alicepass"}`); st != http.StatusNoContent {
		t.Errorf("DELETE with password: expected 204, got %d", st)
	}
}

func TestEmail_ConfirmationMailsAreLimited(t *testing.T) {
	rec := &mail.Recorder{}
	var offset atomic.Int64
	srv := setupTestServerWith(t, func(c *handler.Config) {
		c.Mailer = rec
		c.Now = func() time.Time { return time.Now().Add(time.Duration(offset.Load())) }
	})
	alice := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	bob := loginAs(t, srv, createParticipant(t, srv, "Bob").ID)
	send := func(c *http.Client, i int) int {
		return reqStatus(t, c, http.MethodPut, srv.URL+"/api/testclub/email", fmt.Sprintf(`{"email":"victim%d@example.com"}`, i))
	}
	for i := range 5 {
		if st := send(alice, i); st != http.StatusAccepted {
			t.Fatalf("mail %d: expected 202, got %d", i, st)
		}
	}
	n := len(rec.Sent())
	if st := send(alice, 5); st != http.StatusTooManyRequests || len(rec.Sent()) != n {
		t.Errorf("expected 429 and no mail, got %d", st)
	}
	if st := send(bob, 6); st != http.StatusAccepted {
		t.Errorf("the limit is per member: expected 202, got %d", st)
	}
	offset.Store(int64(time.Hour + time.Minute))
	if st := send(alice, 7); st != http.StatusAccepted {
		t.Errorf("after an hour: expected 202, got %d", st)
	}
}

func TestRequestBody_IsLimited(t *testing.T) {
	srv := setupTestServer(t)
	body := `{"participant_id":1,"password":"` + strings.Repeat("a", 2<<20) + `"}`
	if st := reqStatus(t, newClient(t), http.MethodPost, srv.URL+"/api/testclub/login", body); st != http.StatusRequestEntityTooLarge {
		t.Errorf("expected 413, got %d", st)
	}
}

func TestCrossOriginRequestsAreRefused(t *testing.T) {
	srv := setupTestServer(t)
	id := createParticipant(t, srv, "Alice").ID
	for _, tc := range []struct {
		name, header, value string
		want                int
	}{
		{"other site", "Sec-Fetch-Site", "cross-site", http.StatusForbidden},
		{"sibling subdomain", "Sec-Fetch-Site", "same-site", http.StatusForbidden},
		{"other origin, old browser", "Origin", "https://evil.example", http.StatusForbidden},
		{"own page", "Sec-Fetch-Site", "same-origin", http.StatusOK},
		// A proxy may change the Host header; the public URL is still trusted.
		{"public URL behind a proxy", "Origin", "https://club.example", http.StatusOK},
		{"no browser", "", "", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/testclub/login", strings.NewReader(fmt.Sprintf(`{"participant_id":%d}`, id)))
			if tc.header != "" {
				req.Header.Set(tc.header, tc.value)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Errorf("expected %d, got %d", tc.want, resp.StatusCode)
			}
		})
	}
}

func TestSecurityHeaders(t *testing.T) {
	srv := setupTestServer(t)
	for _, path := range []string{"/testclub/", "/api/testclub/participants"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		for h, want := range map[string]string{
			"Content-Security-Policy": "frame-ancestors 'none'",
			"X-Content-Type-Options":  "nosniff",
			"X-Frame-Options":         "DENY",
			"Referrer-Policy":         "same-origin",
			"X-Robots-Tag":            "noindex",
		} {
			if got := resp.Header.Get(h); !strings.Contains(got, want) {
				t.Errorf("%s: %s = %q, want %q", path, h, got, want)
			}
		}
		if strings.HasPrefix(path, "/api/") && resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: API answers must not be cached", path)
		}
	}
}

func TestBooks_FieldsAreValidated(t *testing.T) {
	srv := setupTestServer(t)
	alice := createParticipant(t, srv, "Alice")
	c := loginAs(t, srv, alice.ID)
	api := srv.URL + "/api/testclub/"
	resp := postJSON(t, c, api+"backlog", `{"title":"T","authors":"A","link":"https://example.com/book"}`)
	id := decodeID(t, resp)

	long := func(n int) string { return strings.Repeat("ä", n) }
	bodies := map[string]string{
		"javascript link":  `{"title":"T","authors":"A","link":"javascript:alert(1)"}`,
		"data link":        `{"title":"T","authors":"A","link":"data:text/html,x"}`,
		"link without URL": `{"title":"T","authors":"A","link":"https://"}`,
		"long title":       fmt.Sprintf(`{"title":%q,"authors":"A"}`, long(501)),
		"long authors":     fmt.Sprintf(`{"title":"T","authors":%q}`, long(501)),
		"long description": fmt.Sprintf(`{"title":"T","authors":"A","description":%q}`, long(5001)),
		"long link":        fmt.Sprintf(`{"title":"T","authors":"A","link":"https://example.com/%s"}`, long(2000)),
	}
	for name, body := range bodies {
		for _, r := range []struct {
			c           *http.Client
			method, url string
		}{
			{c, http.MethodPost, api + "books"},
			{c, http.MethodPost, api + "backlog"},
			{c, http.MethodPut, fmt.Sprintf("%sbooks/%d", api, id)},
			{adminC(t, srv), http.MethodPost, srv.URL + adminBase + "backlog"},
			{adminC(t, srv), http.MethodPut, fmt.Sprintf("%s%sbooks/%d", srv.URL, adminBase, id)},
		} {
			if st := reqStatus(t, r.c, r.method, r.url, body); st != http.StatusBadRequest {
				t.Errorf("%s: %s %s: expected 400, got %d", name, r.method, r.url, st)
			}
		}
	}
	body := fmt.Sprintf(`{"title":%q,"authors":%q,"description":%q,"link":"HTTP://example.com"}`, long(500), long(500), long(5000))
	if st := reqStatus(t, c, http.MethodPost, api+"books", body); st != http.StatusCreated {
		t.Errorf("fields at the limit: expected 201, got %d", st)
	}
	body = fmt.Sprintf(`{"title":%q,"authors":"A","participant_id":%d}`, long(501), alice.ID)
	if st := reqStatus(t, adminC(t, srv), http.MethodPost, srv.URL+adminBase+"books/nominate-for-user", body); st != http.StatusBadRequest {
		t.Errorf("nominate-for-user: expected 400, got %d", st)
	}
}

func decodeID(t *testing.T, resp *http.Response) int {
	t.Helper()
	defer resp.Body.Close()
	var b struct {
		ID int `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&b); err != nil || b.ID == 0 {
		t.Fatalf("no id in response (%d): %v", resp.StatusCode, err)
	}
	return b.ID
}
