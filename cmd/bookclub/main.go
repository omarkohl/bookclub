package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/omar/bookclub/internal/handler"
	"github.com/omar/bookclub/internal/store"
)

// Injected at build time via -ldflags.
var (
	Version   = "dev"
	BuildDate = "unknown"
)

func main() {
	port := envOr("BOOKCLUB_PORT", "8080")
	clubSecret := envOr("BOOKCLUB_CLUB_SECRET", "club")
	adminSecret := envOr("BOOKCLUB_ADMIN_SECRET", "admin")
	dbPath := envOr("BOOKCLUB_DB_PATH", "bookclub.db")

	db, err := store.New(dbPath)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer func() { _ = db.Close() }()

	go cleanupSessions(store.NewSessionStore(db))

	h := handler.New(db, clubSecret, adminSecret, Version, BuildDate)

	addr := fmt.Sprintf(":%s", port)
	log.Printf("listening on %s (club=/%s/ admin=/%s/admin/%s/)", addr, clubSecret, clubSecret, adminSecret)
	if err := http.ListenAndServe(addr, h); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// cleanupSessions removes expired sessions every hour.
func cleanupSessions(sess *store.SessionStore) {
	for range time.Tick(time.Hour) {
		if n, err := sess.DeleteExpired(); err != nil {
			log.Printf("session cleanup: %v", err)
		} else if n > 0 {
			log.Printf("session cleanup: removed %d expired sessions", n)
		}
	}
}
