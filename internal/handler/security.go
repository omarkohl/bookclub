package handler

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// maxBodyBytes is far above the largest valid request (a book with a
	// long description).
	maxBodyBytes = 1 << 20

	// contentSecurityPolicy allows only what the built frontend needs.
	contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; object-src 'none'; " +
		"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

	// A member can ask for this many confirmation emails per window. They
	// go to any address, so without a limit the server could send spam.
	maxConfirmationMails   = 5
	confirmationMailWindow = time.Hour
)

// secure adds the protections that apply to every request: security headers,
// a body size limit and a check that browsers send changes only from our own
// pages (SameSite cookies do not cover login and sibling subdomains).
func secure(next http.Handler, baseURL string) http.Handler {
	cop := http.NewCrossOriginProtection()
	// Behind a proxy that changes the Host header, the public URL is still
	// our own. An unusable URL only means that there is no extra origin.
	if scheme, rest, ok := strings.Cut(baseURL, "://"); ok {
		host, _, _ := strings.Cut(rest, "/")
		_ = cop.AddTrustedOrigin(scheme + "://" + host)
	}
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, "cross-origin request refused; is BOOKCLUB_BASE_URL set to the public URL?")
	}))
	next = cop.Handler(next)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		// URLs contain the club secret and login tokens.
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Robots-Tag", "noindex")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		if r.ContentLength > maxBodyBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "request too large")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

// rateLimiter allows max events per window for each participant. It is in
// memory and resets on restart, which is acceptable.
type rateLimiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu     sync.Mutex
	events map[int][]time.Time
}

func newRateLimiter(maxEvents int, window time.Duration, now func() time.Time) *rateLimiter {
	return &rateLimiter{max: maxEvents, window: window, now: now, events: map[int][]time.Time{}}
}

// allow records an event, or returns false if there were too many.
func (l *rateLimiter) allow(participantID int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	var recent []time.Time
	for _, t := range l.events[participantID] {
		if now.Sub(t) < l.window {
			recent = append(recent, t)
		}
	}
	ok := len(recent) < l.max
	if ok {
		recent = append(recent, now)
	}
	l.events[participantID] = recent
	return ok
}
