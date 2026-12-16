package handler_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestLanguage_SetAndShownInMe(t *testing.T) {
	srv := setupTestServer(t)
	c := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	if p, _ := me(t, srv, c); p.Language != "en" {
		t.Fatalf("default language: expected en, got %q", p.Language)
	}
	url := srv.URL + "/api/testclub/language"
	if st := status(t, c, http.MethodPut, url, `{"language":"fr"}`); st != http.StatusBadRequest {
		t.Fatalf("unknown language: expected 400, got %d", st)
	}
	if st := status(t, c, http.MethodPut, url, `{"language":"de"}`); st != http.StatusNoContent {
		t.Fatalf("set language: expected 204, got %d", st)
	}
	if p, _ := me(t, srv, c); p.Language != "de" {
		t.Fatalf("expected de, got %q", p.Language)
	}
	if st := status(t, newClient(t), http.MethodPut, url, `{"language":"de"}`); st != http.StatusUnauthorized {
		t.Fatalf("without login: expected 401, got %d", st)
	}
}

func TestLanguage_EmailsUseTheMembersLanguage(t *testing.T) {
	e := setupReminderServer(t)
	aliceID, alice := e.member(t, "Alice", "alice@example.com")
	if st := status(t, alice, http.MethodPut, e.srv.URL+"/api/testclub/language", `{"language":"de"}`); st != http.StatusNoContent {
		t.Fatalf("set language: %d", st)
	}
	e.member(t, "Bob", "bob@example.com")

	setPhase(t, e.srv, "voting")
	e.at(t, 5*time.Minute)
	de := e.mailsTo("alice@example.com", "")
	en := e.mailsTo("bob@example.com", "")
	if len(de) != 1 || len(en) != 1 {
		t.Fatalf("expected one mail each, got %d and %d", len(de), len(en))
	}
	if de[0].Subject != "Book Club: Die Abstimmung hat begonnen" || !strings.Contains(de[0].Text, "Hallo Alice,") {
		t.Errorf("German reminder: %q %q", de[0].Subject, de[0].Text)
	}
	if en[0].Subject != "Book Club: Voting has started" {
		t.Errorf("English reminder: %q", en[0].Subject)
	}

	requestLink(t, e.srv, e.rec, newClient(t), aliceID)
	if s := e.rec.Last().Subject; s != "Dein Login-Link für den Book Club" {
		t.Errorf("German login mail: %q", s)
	}
}
