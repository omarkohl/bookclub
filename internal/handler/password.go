package handler

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/omar/bookclub/internal/store"
)

const (
	bcryptCost        = 12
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

func hashPassword(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcryptCost)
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

func registerPasswordRoutes(mux *http.ServeMux, apiPrefix, adminPrefix string, ps *store.ParticipantStore, ss *store.SettingsStore, sess *store.SessionStore, lim *limiter) {
	// Set or change own password.
	mux.HandleFunc("PUT "+apiPrefix+"password", requireUser(sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		var req struct {
			CurrentPassword string `json:"current_password"`
			NewPassword     string `json:"new_password"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if msg := validatePassword(req.NewPassword); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		hash, err := ps.PasswordHash(pid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get participant")
			return
		}
		if hash != "" {
			ok, err := lim.check(pid, hash, req.CurrentPassword)
			if errors.Is(err, errLockedOut) {
				writeLockedOut(w)
				return
			}
			if !ok {
				writeError(w, http.StatusForbidden, "invalid_password")
				return
			}
		}
		newHash, err := hashPassword(req.NewPassword)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to hash password")
			return
		}
		if err := ps.SetPasswordHash(pid, newHash); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save password")
			return
		}
		// Someone who knew the old password must not stay logged in.
		if err := sess.DeleteOthers(pid, sessionToken(r)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to end other sessions")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	// Remove own password.
	mux.HandleFunc("DELETE "+apiPrefix+"password", requireUser(sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		var req struct {
			CurrentPassword string `json:"current_password"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		hash, err := ps.PasswordHash(pid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get participant")
			return
		}
		if hash == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		ok, err := lim.check(pid, hash, req.CurrentPassword)
		if errors.Is(err, errLockedOut) {
			writeLockedOut(w)
			return
		}
		if !ok {
			writeError(w, http.StatusForbidden, "invalid_password")
			return
		}
		settings, err := ss.Get()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get settings")
			return
		}
		if settings.RequireLoginMethod {
			writeError(w, http.StatusBadRequest, "a login method is required; you cannot remove your only one")
			return
		}
		if err := ps.SetPasswordHash(pid, ""); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to remove password")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	// Admin: clear a participant's password and end their sessions (account recovery).
	mux.HandleFunc("POST "+adminPrefix+"participants/{id}/clear-password", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDFromPath(r.PathValue("id"), "")
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid participant ID")
			return
		}
		if err := ps.SetPasswordHash(id, ""); err != nil {
			writeError(w, http.StatusNotFound, "participant not found")
			return
		}
		if err := sess.DeleteByParticipant(id); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to end sessions")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
