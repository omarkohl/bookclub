package handler

import (
	"sync"
	"time"
)

const (
	// A member can ask for this many confirmation emails per window. They
	// go to any address, so without a limit the server could send spam.
	maxConfirmationMails   = 5
	confirmationMailWindow = time.Hour
)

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
