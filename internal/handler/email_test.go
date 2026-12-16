package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/omar/bookclub/internal/handler"
	"github.com/omar/bookclub/internal/mail"
)

// setupMailServer starts a server with an admin and a recording mailer.
func setupMailServer(t *testing.T) (*httptest.Server, *mail.Recorder) {
	t.Helper()
	rec := &mail.Recorder{}
	srv := setupTestServerWith(t, func(c *handler.Config) { c.Mailer = rec })
	return srv, rec
}

func emailEnabled(t *testing.T, c *http.Client, url string) bool {
	t.Helper()
	resp, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		EmailEnabled bool `json:"email_enabled"`
	}
	json.NewDecoder(resp.Body).Decode(&s)
	resp.Body.Close()
	return s.EmailEnabled
}

func TestSettings_EmailEnabledFlag(t *testing.T) {
	off := setupTestServer(t)
	on, _ := setupMailServer(t)
	for _, tc := range []struct {
		srv  *httptest.Server
		want bool
	}{{off, false}, {on, true}} {
		c := adminC(t, tc.srv)
		if got := emailEnabled(t, c, tc.srv.URL+"/api/testclub/settings"); got != tc.want {
			t.Errorf("user settings: email_enabled=%v, want %v", got, tc.want)
		}
		if got := emailEnabled(t, c, tc.srv.URL+adminBase+"settings"); got != tc.want {
			t.Errorf("admin settings: email_enabled=%v, want %v", got, tc.want)
		}
	}
}

func TestAdminTestEmail(t *testing.T) {
	srv, rec := setupMailServer(t)
	ac := adminC(t, srv)

	resp := postJSON(t, ac, srv.URL+adminBase+"test-email", `{"to":"not-an-address"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("bad address: expected 400, got %d", resp.StatusCode)
	}
	resp = postJSON(t, ac, srv.URL+adminBase+"test-email", `{"to":"olga@example.com"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}
	if m := rec.Last(); m.To != "olga@example.com" || m.Subject == "" || m.Text == "" {
		t.Errorf("unexpected message: %+v", m)
	}
}

func TestAdminTestEmail_NotConfigured(t *testing.T) {
	srv := setupTestServer(t)
	resp := postJSON(t, adminC(t, srv), srv.URL+adminBase+"test-email", `{"to":"olga@example.com"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("expected 409, got %d", resp.StatusCode)
	}
}

func TestAdminTestEmail_SendFailureIsReported(t *testing.T) {
	srv, rec := setupMailServer(t)
	rec.Err = errSMTP
	resp := postJSON(t, adminC(t, srv), srv.URL+adminBase+"test-email", `{"to":"olga@example.com"}`)
	var e struct {
		Error string `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&e)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway || e.Error == "" {
		t.Errorf("expected 502 with error, got %d %q", resp.StatusCode, e.Error)
	}
}

var errSMTP = &smtpErr{}

type smtpErr struct{}

func (*smtpErr) Error() string { return "535 authentication failed" }
