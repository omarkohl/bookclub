package handler_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"

	"github.com/omar/bookclub/internal/model"
)

// newClient returns an HTTP client with its own cookie jar (one "browser").
func newClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	return &http.Client{Jar: jar}
}

// loginAs returns a client with a user session for the given participant.
func loginAs(t *testing.T, srv *httptest.Server, participantID int) *http.Client {
	t.Helper()
	c := newClient(t)
	body := bytes.NewBufferString(fmt.Sprintf(`{"participant_id":%d}`, participantID))
	resp, err := c.Post(srv.URL+"/api/testclub/login", "application/json", body)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login: expected 200, got %d", resp.StatusCode)
	}
	return c
}

func postJSON(t *testing.T, c *http.Client, url, body string) *http.Response {
	t.Helper()
	resp, err := c.Post(url, "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	return resp
}

func doJSON(t *testing.T, c *http.Client, method, url, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, url, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	return resp
}

func TestLogin_SetsSessionCookieAndMe(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	alice := createParticipant(t, srv.URL+"/api/testclub/admin/testadmin/", "Alice")

	c := newClient(t)
	resp := postJSON(t, c, srv.URL+"/api/testclub/login", fmt.Sprintf(`{"participant_id":%d}`, alice.ID))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var cookie *http.Cookie
	for _, ck := range resp.Cookies() {
		if ck.Name == "bookclub_session" {
			cookie = ck
		}
	}
	if cookie == nil {
		t.Fatal("expected bookclub_session cookie")
	}
	if !cookie.HttpOnly {
		t.Error("expected HttpOnly cookie")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("expected SameSite=Lax, got %v", cookie.SameSite)
	}
	if cookie.Path != "/" {
		t.Errorf("expected Path=/, got %q", cookie.Path)
	}
	if cookie.MaxAge < 29*24*3600 {
		t.Errorf("expected ~30 day MaxAge, got %d", cookie.MaxAge)
	}

	resp, _ = c.Get(srv.URL + "/api/testclub/me")
	var me model.Participant
	json.NewDecoder(resp.Body).Decode(&me)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from /me, got %d", resp.StatusCode)
	}
	if me.ID != alice.ID || me.Name != "Alice" {
		t.Errorf("unexpected /me: %+v", me)
	}
}

func TestMe_WithoutSession401(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	resp, _ := http.Get(srv.URL + "/api/testclub/me")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", resp.StatusCode)
	}
}

func TestLogin_UnknownParticipant404(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	resp := postJSON(t, http.DefaultClient, srv.URL+"/api/testclub/login", `{"participant_id":999}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
}

func TestUserEndpoints_RequireSession(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	u := srv.URL + "/api/testclub/"
	cases := []struct{ method, path, body string }{
		{http.MethodGet, "books", ""},
		{http.MethodPost, "books", `{"title":"Dune","authors":"Herbert"}`},
		{http.MethodGet, "books/1", ""},
		{http.MethodGet, "backlog", ""},
		{http.MethodPost, "backlog", `{"title":"Dune","authors":"Herbert"}`},
		{http.MethodGet, "votes", ""},
		{http.MethodPost, "votes", `{"votes":[]}`},
		{http.MethodGet, "scores", ""},
		{http.MethodGet, "settings", ""},
		{http.MethodPost, "books/nominate-from-backlog", `{"book_id":1}`},
	}
	for _, tc := range cases {
		resp := doJSON(t, http.DefaultClient, tc.method, u+tc.path, tc.body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s: expected 401, got %d", tc.method, tc.path, resp.StatusCode)
		}
	}
}

func TestNominate_IdentityFromSessionNotBody(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	admin := srv.URL + "/api/testclub/admin/testadmin/"
	alice := createParticipant(t, admin, "Alice")
	bob := createParticipant(t, admin, "Bob")

	ac := loginAs(t, srv, alice.ID)
	resp := postJSON(t, ac, srv.URL+"/api/testclub/books",
		fmt.Sprintf(`{"title":"Dune","authors":"Herbert","participant_id":%d}`, bob.ID))
	var b model.Book
	json.NewDecoder(resp.Body).Decode(&b)
	resp.Body.Close()
	if b.NominatedBy == nil || *b.NominatedBy != alice.ID {
		t.Errorf("expected nominated_by=alice, got %v", b.NominatedBy)
	}
}

func TestVotes_OnlyOwnVotesReturned(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	admin := srv.URL + "/api/testclub/admin/testadmin/"
	u := srv.URL + "/api/testclub/"
	alice := createParticipant(t, admin, "Alice")
	bob := createParticipant(t, admin, "Bob")
	ac := loginAs(t, srv, alice.ID)
	bc := loginAs(t, srv, bob.ID)

	resp := postJSON(t, ac, u+"books", `{"title":"Dune","authors":"Herbert"}`)
	var b model.Book
	json.NewDecoder(resp.Body).Decode(&b)
	resp.Body.Close()
	resp = postJSON(t, ac, u+"votes", fmt.Sprintf(`{"votes":[{"book_id":%d,"credits":9}]}`, b.ID))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("vote: expected 200, got %d", resp.StatusCode)
	}

	// Bob asks for Alice's votes via the old query param: gets his own (none).
	resp, _ = bc.Get(fmt.Sprintf("%svotes?participant_id=%d", u, alice.ID))
	var votes []model.Vote
	json.NewDecoder(resp.Body).Decode(&votes)
	resp.Body.Close()
	if len(votes) != 0 {
		t.Errorf("expected Bob to see no votes, got %v", votes)
	}

	resp, _ = ac.Get(u + "votes")
	json.NewDecoder(resp.Body).Decode(&votes)
	resp.Body.Close()
	if len(votes) != 1 || votes[0].Credits != 9 {
		t.Errorf("expected Alice's 1 vote, got %v", votes)
	}
}

func TestLogout_EndsOnlyThisSession(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	alice := createParticipant(t, srv.URL+"/api/testclub/admin/testadmin/", "Alice")
	c1 := loginAs(t, srv, alice.ID)
	c2 := loginAs(t, srv, alice.ID)

	resp := postJSON(t, c1, srv.URL+"/api/testclub/logout", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}

	resp, _ = c1.Get(srv.URL + "/api/testclub/me")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("c1: expected 401 after logout, got %d", resp.StatusCode)
	}
	resp, _ = c2.Get(srv.URL + "/api/testclub/me")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("c2: expected 200, got %d", resp.StatusCode)
	}
}

func TestLogoutAll_EndsAllSessionsOfParticipant(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	admin := srv.URL + "/api/testclub/admin/testadmin/"
	alice := createParticipant(t, admin, "Alice")
	bob := createParticipant(t, admin, "Bob")
	c1 := loginAs(t, srv, alice.ID)
	c2 := loginAs(t, srv, alice.ID)
	bc := loginAs(t, srv, bob.ID)

	resp := postJSON(t, c1, srv.URL+"/api/testclub/logout-all", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}
	for name, c := range map[string]*http.Client{"c1": c1, "c2": c2} {
		resp, _ = c.Get(srv.URL + "/api/testclub/me")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: expected 401, got %d", name, resp.StatusCode)
		}
	}
	resp, _ = bc.Get(srv.URL + "/api/testclub/me")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("bob: expected 200, got %d", resp.StatusCode)
	}
}

func TestDeleteParticipant_EndsTheirSessions(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	admin := srv.URL + "/api/testclub/admin/testadmin/"
	alice := createParticipant(t, admin, "Alice")
	ac := loginAs(t, srv, alice.ID)

	resp := doJSON(t, http.DefaultClient, http.MethodDelete, fmt.Sprintf("%sparticipants/%d", admin, alice.ID), "")
	resp.Body.Close()

	resp, _ = ac.Get(srv.URL + "/api/testclub/me")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", resp.StatusCode)
	}
}

func TestAdminBacklog_AddBook(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	admin := srv.URL + "/api/testclub/admin/testadmin/"

	resp := postJSON(t, http.DefaultClient, admin+"backlog", `{"title":"Dune","authors":"Herbert"}`)
	var b model.Book
	json.NewDecoder(resp.Body).Decode(&b)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || b.Status != "backlog" {
		t.Fatalf("expected 201 backlog book, got %d %+v", resp.StatusCode, b)
	}
	resp = postJSON(t, http.DefaultClient, admin+"backlog", `{"title":"","authors":"Herbert"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 for missing title, got %d", resp.StatusCode)
	}
}
