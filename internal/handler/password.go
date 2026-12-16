package handler

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	// DefaultBcryptCost is used when Config.BcryptCost is 0.
	DefaultBcryptCost = 12
	minPasswordLength = 8
	// bcrypt ignores bytes after 72; reject longer passwords instead of truncating silently.
	maxPasswordBytes = 72
	maxFailures      = 5
	lockoutDuration  = time.Minute
)

var errLockedOut = errors.New("locked out")

func validatePassword(pw string) string {
	if len([]rune(pw)) < minPasswordLength {
		return "password must be at least 8 characters"
	}
	if len(pw) > maxPasswordBytes {
		return "password is too long (max 72 bytes)"
	}
	return ""
}

func hashPassword(pw string, cost int) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), cost)
	return string(h), err
}

// limiter tracks failed password attempts per participant in memory.
// It resets on restart, which is acceptable.
type limiter struct {
	mu    sync.Mutex
	fails map[int]int
	until map[int]time.Time
}

func newLimiter() *limiter {
	return &limiter{fails: map[int]int{}, until: map[int]time.Time{}}
}

// check verifies pw against hash, counting failures. It returns
// errLockedOut while the participant is locked out.
func (l *limiter) check(participantID int, hash, pw string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Now().Before(l.until[participantID]) {
		return false, errLockedOut
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil {
		delete(l.fails, participantID)
		delete(l.until, participantID)
		return true, nil
	}
	l.fails[participantID]++
	if l.fails[participantID] >= maxFailures {
		l.fails[participantID] = 0
		l.until[participantID] = time.Now().Add(lockoutDuration)
	}
	return false, nil
}

func writeLockedOut(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	writeError(w, http.StatusTooManyRequests, "locked_out")
}
