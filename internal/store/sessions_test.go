package store_test

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/omar/bookclub/internal/store"
)

func TestSessionStore_LifecycleAndExpiry(t *testing.T) {
	db := newTestDB(t)
	ps := store.NewParticipantStore(db)
	ss := store.NewSessionStore(db)
	p, _ := ps.Create("Alice")

	token, err := ss.Create(p.ID)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	pid, err := ss.Lookup(token)
	if err != nil || pid != p.ID {
		t.Fatalf("Lookup: pid=%d err=%v", pid, err)
	}

	// The raw token is never stored.
	var n int
	db.QueryRow("SELECT COUNT(*) FROM sessions WHERE token_hash = ?", token).Scan(&n)
	if n != 0 {
		t.Error("raw token found in DB")
	}

	// Expired sessions are not valid and are cleaned up.
	db.Exec("UPDATE sessions SET expires_at = 0")
	if _, err := ss.Lookup(token); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("expected ErrNoRows for expired session, got %v", err)
	}
	removed, err := ss.DeleteExpired()
	if err != nil || removed != 1 {
		t.Errorf("DeleteExpired: removed=%d err=%v", removed, err)
	}
}
