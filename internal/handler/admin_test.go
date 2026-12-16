package handler_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/omar/bookclub/internal/model"
	"github.com/omar/bookclub/internal/store"
)

func TestAdminAPI_RequiresAdminSession(t *testing.T) {
	srv := setupTestServer(t)
	alice := createParticipant(t, srv, "Alice")

	resp, _ := http.Get(srv.URL + adminBase + "participants")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no session: expected 401, got %d", resp.StatusCode)
	}
	resp, _ = loginAs(t, srv, alice.ID).Get(srv.URL + adminBase + "participants")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("non-admin: expected 403, got %d", resp.StatusCode)
	}
	resp, _ = adminC(t, srv).Get(srv.URL + adminBase + "participants")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("admin: expected 200, got %d", resp.StatusCode)
	}
}

func TestMe_ShowsIsAdmin(t *testing.T) {
	srv := setupTestServer(t)
	resp, _ := adminC(t, srv).Get(srv.URL + "/api/testclub/me")
	var me model.Participant
	json.NewDecoder(resp.Body).Decode(&me)
	resp.Body.Close()
	if !me.IsAdmin || me.Name != "Admin" || !me.HasPassword {
		t.Errorf("unexpected /me: %+v", me)
	}
}

func TestSetup_BootstrapCreatesAdmin(t *testing.T) {
	srv, db := setupEmptyServer(t)
	token, _ := store.NewSetupTokenStore(db).CreateBootstrap()
	url := srv.URL + "/api/testclub/setup/" + token

	resp, _ := http.Get(srv.URL + "/api/testclub/setup/wrong")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("bad token: expected 404, got %d", resp.StatusCode)
	}
	resp, _ = http.Get(url)
	var info struct {
		Kind string `json:"kind"`
	}
	json.NewDecoder(resp.Body).Decode(&info)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || info.Kind != "bootstrap" {
		t.Fatalf("expected 200 bootstrap, got %d %q", resp.StatusCode, info.Kind)
	}

	c := newClient(t)
	resp = postJSON(t, c, url, `{"name":"Olga","password":"short"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("short password: expected 400, got %d", resp.StatusCode)
	}
	resp = postJSON(t, c, url, `{"name":"Olga","password":"olgapass1"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp, _ = c.Get(srv.URL + "/api/testclub/me")
	var me model.Participant
	json.NewDecoder(resp.Body).Decode(&me)
	resp.Body.Close()
	if me.Name != "Olga" || !me.IsAdmin {
		t.Errorf("expected Olga as admin, got %+v", me)
	}

	// The link is single use.
	resp = postJSON(t, newClient(t), url, `{"name":"Mallory","password":"mallory12"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("reuse: expected 404, got %d", resp.StatusCode)
	}
}

func TestSetup_BootstrapPromotesExistingParticipant(t *testing.T) {
	srv, db := setupEmptyServer(t)
	p, _ := store.NewParticipantStore(db).Create("Alice")
	token, _ := store.NewSetupTokenStore(db).CreateBootstrap()

	c := newClient(t)
	resp := postJSON(t, c, srv.URL+"/api/testclub/setup/"+token,
		fmt.Sprintf(`{"participant_id":%d,"password":"alicepass"}`, p.ID))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp, _ = c.Get(srv.URL + adminBase + "participants")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected admin access, got %d", resp.StatusCode)
	}
}

func TestSetup_BootstrapInvalidOnceAdminExists(t *testing.T) {
	srv, db := setupEmptyServer(t)
	token, _ := store.NewSetupTokenStore(db).CreateBootstrap()
	ps := store.NewParticipantStore(db)
	p, _ := ps.Create("Root")
	if err := ps.SetPasswordHash(p.ID, "x"); err != nil {
		t.Fatal(err)
	}
	if err := ps.SetAdmin(p.ID, true); err != nil {
		t.Fatal(err)
	}
	resp, _ := http.Get(srv.URL + "/api/testclub/setup/" + token)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 once an admin exists, got %d", resp.StatusCode)
	}
}

func setAdmin(t *testing.T, c *http.Client, srv string, id int, isAdmin bool) int {
	t.Helper()
	resp := doJSON(t, c, http.MethodPut, fmt.Sprintf("%s%sparticipants/%d/admin", srv, adminBase, id),
		fmt.Sprintf(`{"is_admin":%t}`, isAdmin))
	resp.Body.Close()
	return resp.StatusCode
}

func TestPromoteAndDemoteAdmins(t *testing.T) {
	srv := setupTestServer(t)
	ac := adminC(t, srv)
	alice := createParticipant(t, srv, "Alice")

	if st := setAdmin(t, ac, srv.URL, alice.ID, true); st != http.StatusBadRequest {
		t.Errorf("promote without login method: expected 400, got %d", st)
	}
	setPassword(t, srv, loginAs(t, srv, alice.ID), `{"new_password":"alicepass"}`)
	if st := setAdmin(t, ac, srv.URL, alice.ID, true); st != http.StatusOK {
		t.Fatalf("promote: expected 200, got %d", st)
	}

	// Find our own (bootstrap admin) id.
	resp, _ := ac.Get(srv.URL + "/api/testclub/me")
	var me model.Participant
	json.NewDecoder(resp.Body).Decode(&me)
	resp.Body.Close()

	if st := setAdmin(t, ac, srv.URL, alice.ID, false); st != http.StatusOK {
		t.Fatalf("demote alice: expected 200, got %d", st)
	}
	if st := setAdmin(t, ac, srv.URL, me.ID, false); st != http.StatusConflict {
		t.Errorf("demote last admin: expected 409, got %d", st)
	}
	resp = doJSON(t, ac, http.MethodDelete, fmt.Sprintf("%s%sparticipants/%d", srv.URL, adminBase, me.ID), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("delete last admin: expected 409, got %d", resp.StatusCode)
	}
}

func TestAdmin_CannotRemoveOwnPassword(t *testing.T) {
	srv := setupTestServer(t)
	resp := doJSON(t, adminC(t, srv), http.MethodDelete, srv.URL+"/api/testclub/password", `{"current_password":"adminpass"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
}

func TestAdmin_CannotClearPasswordOfAdmin(t *testing.T) {
	srv := setupTestServer(t)
	ac := adminC(t, srv)
	alice := createParticipant(t, srv, "Alice")
	setPassword(t, srv, loginAs(t, srv, alice.ID), `{"new_password":"alicepass"}`)
	setAdmin(t, ac, srv.URL, alice.ID, true)

	resp := postJSON(t, ac, fmt.Sprintf("%s%sparticipants/%d/clear-password", srv.URL, adminBase, alice.ID), "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
	if st, _, _ := tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d,"password":"alicepass"}`, alice.ID)); st != http.StatusOK {
		t.Errorf("the password must still work, got %d", st)
	}
}

// Anyone with the club link can call login, so it must not let them claim
// an admin whose password was reset.
func TestAdmin_WithoutPasswordCannotBeClaimedAtLogin(t *testing.T) {
	srv, db := setupEmptyServer(t)
	p, _ := store.NewParticipantStore(db).Create("Alice")
	if _, err := store.ResetLogin(db, "Alice", true); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"participant_id":%d}`, `{"participant_id":%d,"new_password":"mallory12"}`} {
		if st, _, _ := tryLogin(t, srv, fmt.Sprintf(body, p.ID)); st != http.StatusForbidden {
			t.Errorf("%s: expected 403, got %d", body, st)
		}
	}
}

func TestSetup_ParticipantResetLink(t *testing.T) {
	srv, db := setupEmptyServer(t)
	ps := store.NewParticipantStore(db)
	p, _ := ps.Create("Alice")
	ps.SetPasswordHash(p.ID, "forgotten")

	token, err := store.ResetLogin(db, "Alice", true)
	if err != nil {
		t.Fatalf("ResetLogin: %v", err)
	}
	if h, _ := ps.PasswordHash(p.ID); h != "" {
		t.Error("expected password to be cleared")
	}

	url := srv.URL + "/api/testclub/setup/" + token
	resp, _ := http.Get(url)
	var info struct {
		Kind        string            `json:"kind"`
		Participant model.Participant `json:"participant"`
	}
	json.NewDecoder(resp.Body).Decode(&info)
	resp.Body.Close()
	if info.Kind != "reset" || info.Participant.Name != "Alice" {
		t.Fatalf("unexpected setup info: %+v", info)
	}

	c := newClient(t)
	resp = postJSON(t, c, url, `{"password":"newalice1"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	resp, _ = c.Get(srv.URL + adminBase + "participants")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected Alice to be admin, got %d", resp.StatusCode)
	}
	st, _, _ := tryLogin(t, srv, fmt.Sprintf(`{"participant_id":%d,"password":"newalice1"}`, p.ID))
	if st != http.StatusOK {
		t.Errorf("login with new password: expected 200, got %d", st)
	}
}
