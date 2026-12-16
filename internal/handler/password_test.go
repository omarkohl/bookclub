package handler_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/omar/bookclub/internal/model"
)

const adminBase = "/api/testclub/admin/testadmin/"

// tryLogin posts a login request from a fresh client and returns the
// status, the error code (if any) and the client.
func tryLogin(t *testing.T, srv *httptest.Server, body string) (int, string, *http.Client) {
	t.Helper()
	c := newClient(t)
	resp := postJSON(t, c, srv.URL+"/api/testclub/login", body)
	var e struct {
		Error string `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&e)
	resp.Body.Close()
	return resp.StatusCode, e.Error, c
}

func setPassword(t *testing.T, srv *httptest.Server, c *http.Client, body string) int {
	t.Helper()
	resp := doJSON(t, c, http.MethodPut, srv.URL+"/api/testclub/password", body)
	resp.Body.Close()
	return resp.StatusCode
}

func meStatus(t *testing.T, srv *httptest.Server, c *http.Client) int {
	t.Helper()
	resp, err := c.Get(srv.URL + "/api/testclub/me")
	if err != nil {
		t.Fatalf("GET /me: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestPassword_SetThenLoginRequiresIt(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	alice := createParticipant(t, srv.URL+adminBase, "Alice")
	ac := loginAs(t, srv, alice.ID)

	if st := setPassword(t, srv, ac, `{"new_password":"secret123"}`); st != http.StatusNoContent {
		t.Fatalf("set password: expected 204, got %d", st)
	}

	st, code, _ := tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d}`, alice.ID))
	if st != http.StatusUnauthorized || code != "password_required" {
		t.Errorf("no password: expected 401 password_required, got %d %q", st, code)
	}
	st, code, _ = tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d,"password":"wrongpass"}`, alice.ID))
	if st != http.StatusUnauthorized || code != "invalid_password" {
		t.Errorf("wrong password: expected 401 invalid_password, got %d %q", st, code)
	}
	st, _, c := tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d,"password":"secret123"}`, alice.ID))
	if st != http.StatusOK {
		t.Fatalf("right password: expected 200, got %d", st)
	}
	if meStatus(t, srv, c) != http.StatusOK {
		t.Error("expected session after password login")
	}
}

func TestPassword_MinLength(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	alice := createParticipant(t, srv.URL+adminBase, "Alice")
	ac := loginAs(t, srv, alice.ID)
	if st := setPassword(t, srv, ac, `{"new_password":"short"}`); st != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", st)
	}
}

func TestPassword_ChangeNeedsCurrentAndEndsOtherSessions(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	alice := createParticipant(t, srv.URL+adminBase, "Alice")
	c1 := loginAs(t, srv, alice.ID)
	c2 := loginAs(t, srv, alice.ID)
	setPassword(t, srv, c1, `{"new_password":"secret123"}`)

	if st := setPassword(t, srv, c1, `{"current_password":"nope-nope","new_password":"another123"}`); st != http.StatusForbidden {
		t.Errorf("wrong current: expected 403, got %d", st)
	}
	if st := setPassword(t, srv, c1, `{"current_password":"secret123","new_password":"another123"}`); st != http.StatusNoContent {
		t.Fatalf("change: expected 204, got %d", st)
	}
	if meStatus(t, srv, c1) != http.StatusOK {
		t.Error("c1 should stay logged in")
	}
	if meStatus(t, srv, c2) != http.StatusUnauthorized {
		t.Error("c2 should be logged out after password change")
	}
}

func TestPassword_Remove(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	alice := createParticipant(t, srv.URL+adminBase, "Alice")
	ac := loginAs(t, srv, alice.ID)
	setPassword(t, srv, ac, `{"new_password":"secret123"}`)

	resp := doJSON(t, ac, http.MethodDelete, srv.URL+"/api/testclub/password", `{"current_password":"wrong-one"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("wrong current: expected 403, got %d", resp.StatusCode)
	}
	resp = doJSON(t, ac, http.MethodDelete, srv.URL+"/api/testclub/password", `{"current_password":"secret123"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("remove: expected 204, got %d", resp.StatusCode)
	}
	st, _, _ := tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d}`, alice.ID))
	if st != http.StatusOK {
		t.Errorf("name-only login after removal: expected 200, got %d", st)
	}
}

func TestPassword_LockoutAfterFiveFailures(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	alice := createParticipant(t, srv.URL+adminBase, "Alice")
	setPassword(t, srv, loginAs(t, srv, alice.ID), `{"new_password":"secret123"}`)

	for i := 0; i < 5; i++ {
		tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d,"password":"wrongpass"}`, alice.ID))
	}
	st, code, _ := tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d,"password":"secret123"}`, alice.ID))
	if st != http.StatusTooManyRequests || code != "locked_out" {
		t.Errorf("expected 429 locked_out, got %d %q", st, code)
	}
}

func TestParticipants_PublicListShowsHasPassword(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	alice := createParticipant(t, srv.URL+adminBase, "Alice")
	createParticipant(t, srv.URL+adminBase, "Bob")
	setPassword(t, srv, loginAs(t, srv, alice.ID), `{"new_password":"secret123"}`)

	resp, _ := http.Get(srv.URL + "/api/testclub/participants")
	var list []model.Participant
	json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	got := map[string]bool{}
	for _, p := range list {
		got[p.Name] = p.HasPassword
	}
	if !got["Alice"] || got["Bob"] {
		t.Errorf("unexpected has_password: %v", got)
	}
}

func TestRequireLoginMethod(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	alice := createParticipant(t, srv.URL+adminBase, "Alice")

	resp := doJSON(t, http.DefaultClient, http.MethodPut, srv.URL+adminBase+"settings",
		`{"credit_budget":100,"voting_state":"open","require_login_method":true}`)
	var s model.Settings
	json.NewDecoder(resp.Body).Decode(&s)
	resp.Body.Close()
	if !s.RequireLoginMethod {
		t.Fatal("expected require_login_method=true")
	}

	st, code, _ := tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d}`, alice.ID))
	if st != http.StatusUnauthorized || code != "setup_required" {
		t.Errorf("expected 401 setup_required, got %d %q", st, code)
	}
	st, _, c := tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d,"new_password":"secret123"}`, alice.ID))
	if st != http.StatusOK {
		t.Fatalf("setup login: expected 200, got %d", st)
	}
	// Removing the only login method is not allowed while required.
	resp = doJSON(t, c, http.MethodDelete, srv.URL+"/api/testclub/password", `{"current_password":"secret123"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("remove while required: expected 400, got %d", resp.StatusCode)
	}
	// new_password is ignored once a password exists.
	st, code, _ = tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d,"new_password":"takeover1"}`, alice.ID))
	if st != http.StatusUnauthorized || code != "password_required" {
		t.Errorf("takeover attempt: expected 401 password_required, got %d %q", st, code)
	}
}

func TestAdminClearPassword(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	alice := createParticipant(t, srv.URL+adminBase, "Alice")
	ac := loginAs(t, srv, alice.ID)
	setPassword(t, srv, ac, `{"new_password":"secret123"}`)

	resp := postJSON(t, http.DefaultClient, fmt.Sprintf("%s%sparticipants/%d/clear-password", srv.URL, adminBase, alice.ID), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}
	if meStatus(t, srv, ac) != http.StatusUnauthorized {
		t.Error("expected sessions to end")
	}
	st, _, _ := tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d}`, alice.ID))
	if st != http.StatusOK {
		t.Errorf("expected name-only login after clear, got %d", st)
	}
}
