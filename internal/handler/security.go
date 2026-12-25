package handler

import (
	"net/http"
	"sync"
	"time"
)

const (
	// maxBodyBytes is far above the largest valid request (a book with a
	// long description).
	maxBodyBytes = 1 << 20

	// A member can ask for this many confirmation emails per window. They
	// go to any address, so without a limit the server could send spam.
	maxConfirmationMails   = 5
	confirmationMailWindow = time.Hour
)

// secure adds the protections that apply to every request.
func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
