package main

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omar/bookclub/internal/handler"
	"github.com/omar/bookclub/internal/store"
)

func TestSeedDatabaseGivesUsableDemoClub(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.db")
	if err := seedDatabase(path); err != nil {
		t.Fatalf("seedDatabase: %v", err)
	}

	db, err := store.New(path)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer func() { _ = db.Close() }()
	srv := httptest.NewServer(handler.New(db, handler.Config{ClubSecret: "club"}))
	defer srv.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &http.Client{Jar: jar}
	s := &seeder{userBase: srv.URL + "/api/club"}
	login, err := json.Marshal(map[string]any{"participant_id": s.adminID(demoAdminName), "password": demoAdminPassword})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Post(s.userBase+"/login", "application/json", strings.NewReader(string(login)))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin login: status %d", resp.StatusCode)
	}

	for url, want := range map[string]int{"/books": 5, "/backlog": 3, "/participants": 6} {
		resp, err := c.Get(s.userBase + url)
		if err != nil {
			t.Fatal(err)
		}
		var list []any
		err = json.NewDecoder(resp.Body).Decode(&list)
		_ = resp.Body.Close()
		if err != nil || len(list) != want {
			t.Errorf("GET %s: got %d entries (%v), want %d", url, len(list), err, want)
		}
	}
}

func TestSeedDatabaseRefusesClubWithAdmin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.db")
	if err := seedDatabase(path); err != nil {
		t.Fatalf("seedDatabase: %v", err)
	}
	if err := seedDatabase(path); err == nil {
		t.Fatal("second seedDatabase: want error, got nil")
	}
}
