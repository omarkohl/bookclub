package handler_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/omar/bookclub/internal/model"
)

// setPhase switches the club phase as the admin and returns the status code.
func setPhase(t *testing.T, srv *httptest.Server, phase string) int {
	t.Helper()
	resp := doJSON(t, adminC(t, srv), http.MethodPut, srv.URL+adminBase+"phase", fmt.Sprintf(`{"phase":%q}`, phase))
	resp.Body.Close()
	return resp.StatusCode
}

func userSettings(t *testing.T, srv *httptest.Server, c *http.Client) model.Settings {
	t.Helper()
	resp, err := c.Get(srv.URL + "/api/testclub/settings")
	if err != nil {
		t.Fatal(err)
	}
	var s model.Settings
	json.NewDecoder(resp.Body).Decode(&s)
	resp.Body.Close()
	return s
}

func status(t *testing.T, c *http.Client, method, url, body string) int {
	t.Helper()
	resp := doJSON(t, c, method, url, body)
	resp.Body.Close()
	return resp.StatusCode
}

func TestPhase_StartsNominatingAndRecordsChanges(t *testing.T) {
	srv := setupTestServer(t)
	ac := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)

	s := userSettings(t, srv, ac)
	if s.Phase != "nominating" || s.PhaseChangeID == 0 {
		t.Fatalf("expected nominating with a phase change id, got %+v", s)
	}
	first := s.PhaseChangeID

	if st := setPhase(t, srv, "voting"); st != http.StatusOK {
		t.Fatalf("expected 200, got %d", st)
	}
	s = userSettings(t, srv, ac)
	if s.Phase != "voting" || s.PhaseChangeID <= first {
		t.Errorf("expected voting with a new phase change id, got %+v", s)
	}

	// Setting the same phase again is not a change.
	setPhase(t, srv, "voting")
	if again := userSettings(t, srv, ac); again.PhaseChangeID != s.PhaseChangeID {
		t.Errorf("same phase must not record a change: %d → %d", s.PhaseChangeID, again.PhaseChangeID)
	}

	if st := setPhase(t, srv, "open"); st != http.StatusBadRequest {
		t.Errorf("invalid phase: expected 400, got %d", st)
	}
}

func TestPhase_AdminOnly(t *testing.T) {
	srv := setupTestServer(t)
	ac := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	if st := status(t, ac, http.MethodPut, srv.URL+adminBase+"phase", `{"phase":"voting"}`); st != http.StatusForbidden {
		t.Errorf("expected 403, got %d", st)
	}
}

func TestPhase_SettingsUpdateKeepsPhase(t *testing.T) {
	srv := setupTestServer(t)
	setPhase(t, srv, "voting")
	if st := status(t, adminC(t, srv), http.MethodPut, srv.URL+adminBase+"settings", `{"credit_budget":50}`); st != http.StatusOK {
		t.Fatalf("expected 200, got %d", st)
	}
	ac := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	if s := userSettings(t, srv, ac); s.Phase != "voting" || s.CreditBudget != 50 {
		t.Errorf("expected voting and budget 50, got %+v", s)
	}
}

func TestPhase_Rules(t *testing.T) {
	srv := setupTestServer(t)
	user := srv.URL + "/api/testclub/"
	alice := createParticipant(t, srv, "Alice")
	ac := loginAs(t, srv, alice.ID)

	// Nominating: nominate and vote.
	resp := postJSON(t, ac, user+"books", `{"title":"Dune","authors":"Frank Herbert"}`)
	var dune model.Book
	json.NewDecoder(resp.Body).Decode(&dune)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("nominate: expected 201, got %d", resp.StatusCode)
	}
	vote := fmt.Sprintf(`{"votes":[{"book_id":%d,"credits":4}]}`, dune.ID)
	if st := status(t, ac, http.MethodPost, user+"votes", vote); st != http.StatusOK {
		t.Errorf("vote while nominating: expected 200, got %d", st)
	}

	// Voting: nominations are frozen, votes are open.
	setPhase(t, srv, "voting")
	if st := status(t, ac, http.MethodPost, user+"books", `{"title":"Emma","authors":"Jane Austen"}`); st != http.StatusConflict {
		t.Errorf("nominate while voting: expected 409, got %d", st)
	}
	if st := status(t, ac, http.MethodPost, fmt.Sprintf("%sbooks/%d/move-to-backlog", user, dune.ID), ""); st != http.StatusConflict {
		t.Errorf("move to backlog while voting: expected 409, got %d", st)
	}
	if st := status(t, ac, http.MethodDelete, fmt.Sprintf("%sbooks/%d", user, dune.ID), ""); st != http.StatusConflict {
		t.Errorf("delete nomination while voting: expected 409, got %d", st)
	}
	if st := status(t, ac, http.MethodPost, user+"votes", vote); st != http.StatusOK {
		t.Errorf("vote while voting: expected 200, got %d", st)
	}
	if st := status(t, ac, http.MethodGet, user+"scores", ""); st != http.StatusConflict {
		t.Errorf("scores while voting: expected 409, got %d", st)
	}
	// The backlog stays editable.
	if st := status(t, ac, http.MethodPost, user+"backlog", `{"title":"Ulysses","authors":"James Joyce"}`); st != http.StatusCreated {
		t.Errorf("backlog while voting: expected 201, got %d", st)
	}

	// Revealed: no votes, scores visible.
	setPhase(t, srv, "revealed")
	if st := status(t, ac, http.MethodPost, user+"votes", vote); st != http.StatusConflict {
		t.Errorf("vote while revealed: expected 409, got %d", st)
	}
	if st := status(t, ac, http.MethodGet, user+"scores", ""); st != http.StatusOK {
		t.Errorf("scores while revealed: expected 200, got %d", st)
	}

	// A new round: nominations and votes carry over.
	setPhase(t, srv, "nominating")
	if st := status(t, ac, http.MethodPost, user+"books", `{"title":"Emma","authors":"Jane Austen"}`); st != http.StatusCreated {
		t.Errorf("nominate in new round: expected 201, got %d", st)
	}
}
