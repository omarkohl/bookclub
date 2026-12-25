package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
	// Time zone data for images without /usr/share/zoneinfo.
	_ "time/tzdata"

	"github.com/omar/bookclub/internal/handler"
	"github.com/omar/bookclub/internal/mail"
	"github.com/omar/bookclub/internal/scheduler"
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
	dbPath := envOr("BOOKCLUB_DB_PATH", "bookclub.db")
	baseURL := strings.TrimRight(envOr("BOOKCLUB_BASE_URL", "http://localhost:"+port), "/")

	db, err := store.New(dbPath)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer func() { _ = db.Close() }()

	if len(os.Args) > 1 && os.Args[1] == "reset-login" {
		resetLogin(db, os.Args[2:], baseURL, clubSecret)
		return
	}

	if os.Getenv("BOOKCLUB_ADMIN_SECRET") != "" {
		log.Printf("warning: BOOKCLUB_ADMIN_SECRET is no longer used and can be removed. Admins are participants now.")
	}
	if weakClubSecret(clubSecret) {
		log.Printf("warning: BOOKCLUB_CLUB_SECRET is easy to guess. Anyone who guesses it can log in as members without a password or email address. Use a long random value, e.g. from: openssl rand -hex 16")
	}
	logSetupLinkIfNoAdmin(db, baseURL, clubSecret)

	go cleanup(db)

	mailer := mailerFromEnv()
	if mailer == nil {
		warnEmailOnlyAdmins(db)
	}

	tz := defaultTimezone()
	go scheduler.New(db, scheduler.Config{
		Mailer:          mailer,
		BaseURL:         baseURL,
		Club:            clubSecret,
		DefaultTimezone: tz,
	}).Run(context.Background())

	h := handler.New(db, handler.Config{
		ClubSecret:      clubSecret,
		Version:         Version,
		BuildDate:       BuildDate,
		Mailer:          mailer,
		BaseURL:         baseURL,
		DefaultTimezone: tz,
	})

	addr := fmt.Sprintf(":%s", port)
	log.Printf("listening on %s (club=/%s/ admin=/%s/admin/)", addr, clubSecret, clubSecret)
	srv := &http.Server{
		Addr:    addr,
		Handler: h,
		// Slow clients must not hold connections open without end.
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// Longer than sending an email may take (45 s).
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  2 * time.Minute,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

// weakClubSecret reports whether the secret is short or the one from .env.example.
func weakClubSecret(s string) bool {
	return len(s) < 12 || s == "your-club-secret-here"
}

// mailerFromEnv returns an SMTP sender, or nil if BOOKCLUB_SMTP_HOST is not set.
func mailerFromEnv() mail.Sender {
	host := os.Getenv("BOOKCLUB_SMTP_HOST")
	if host == "" {
		log.Printf("email is off (BOOKCLUB_SMTP_HOST not set)")
		return nil
	}
	if os.Getenv("BOOKCLUB_BASE_URL") == "" {
		log.Fatalf("BOOKCLUB_BASE_URL is required when BOOKCLUB_SMTP_HOST is set (emails need absolute links)")
	}
	s := &mail.SMTPSender{
		Host:     host,
		Port:     envOr("BOOKCLUB_SMTP_PORT", "587"),
		User:     os.Getenv("BOOKCLUB_SMTP_USER"),
		Password: os.Getenv("BOOKCLUB_SMTP_PASSWORD"),
		From:     os.Getenv("BOOKCLUB_SMTP_FROM"),
		TLS:      envOr("BOOKCLUB_SMTP_TLS", "starttls"),
	}
	if err := s.Validate(); err != nil {
		log.Fatalf("email configuration: %v", err)
	}
	log.Printf("email is on (SMTP %s:%s, %s)", s.Host, s.Port, s.TLS)
	return s
}

// logSetupLinkIfNoAdmin prints a one-time link to create the first admin.
func logSetupLinkIfNoAdmin(db *sql.DB, baseURL, clubSecret string) {
	n, err := store.NewParticipantStore(db).CountAdmins()
	if err != nil {
		log.Fatalf("failed to count admins: %v", err)
	}
	if n > 0 {
		return
	}
	token, err := store.NewSetupTokenStore(db).CreateBootstrap()
	if err != nil {
		log.Fatalf("failed to create setup link: %v", err)
	}
	log.Printf("no admin exists. Open this link to create the first admin: %s/%s/setup/%s", baseURL, clubSecret, token)
}

// resetLogin implements `bookclub reset-login --name X [--make-admin]`.
func resetLogin(db *sql.DB, args []string, baseURL, clubSecret string) {
	fs := flag.NewFlagSet("reset-login", flag.ExitOnError)
	name := fs.String("name", "", "participant name (required)")
	makeAdmin := fs.Bool("make-admin", false, "also make the participant an admin")
	_ = fs.Parse(args)
	if *name == "" {
		fs.Usage()
		os.Exit(2)
	}
	token, err := store.ResetLogin(db, *name, *makeAdmin)
	if err != nil {
		log.Fatalf("reset-login: %v", err)
	}
	fmt.Printf("Password and sessions of %q are cleared.\n", *name)
	fmt.Printf("Send them this link (valid for %s, single use) to set a new password:\n", store.ResetLinkTTL)
	fmt.Printf("%s/%s/setup/%s\n", baseURL, clubSecret, token)
}

// cleanup removes expired sessions and old email tokens every hour.
func cleanup(db *sql.DB) {
	sess := store.NewSessionStore(db)
	for range time.Tick(time.Hour) {
		if n, err := sess.DeleteExpired(); err != nil {
			log.Printf("session cleanup: %v", err)
		} else if n > 0 {
			log.Printf("session cleanup: removed %d expired sessions", n)
		}
		if err := store.DeleteOldEmailTokens(db); err != nil {
			log.Printf("email token cleanup: %v", err)
		}
	}
}

// warnEmailOnlyAdmins logs admins who cannot log in while email is off.
func warnEmailOnlyAdmins(db *sql.DB) {
	list, err := store.NewParticipantStore(db).List()
	if err != nil {
		log.Printf("list participants: %v", err)
		return
	}
	for _, p := range list {
		if p.IsAdmin && !p.HasPassword && p.Email != "" {
			log.Printf("warning: admin %q can log in only by email, but email is off. Run: bookclub reset-login --name %q", p.Name, p.Name)
		}
	}
}

// defaultTimezone is the club time zone until an admin sets one: TZ if it
// names a known zone, else UTC.
func defaultTimezone() string {
	tz := os.Getenv("TZ")
	if tz == "" {
		return "UTC"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		log.Printf("warning: TZ=%q is not a known time zone; using UTC", tz)
		return "UTC"
	}
	return tz
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
