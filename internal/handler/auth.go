package handler

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/omar/bookclub/internal/store"
)

const sessionCookie = "bookclub_session"

// isSecure reports whether the request reached us over HTTPS (directly or via a proxy).
func isSecure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(store.SessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   isSecure(r),
		// Lax (not Strict): links from email clients must carry the cookie.
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isSecure(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func sessionToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// userHandler is an HTTP handler that runs with an authenticated participant.
type userHandler func(w http.ResponseWriter, r *http.Request, participantID int)

// requireUser wraps h so that it only runs with a valid session.
func requireUser(sess *store.SessionStore, h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := sessionToken(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "not authenticated")
			return
		}
		pid, err := sess.Lookup(token)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				clearSessionCookie(w, r)
				writeError(w, http.StatusUnauthorized, "not authenticated")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to check session")
			return
		}
		h(w, r, pid)
	}
}

func registerAuthRoutes(mux *http.ServeMux, apiPrefix string, ps *store.ParticipantStore, ss *store.SettingsStore, sess *store.SessionStore, lim *limiter) {
	// Login. The answer tells the client what else it must send:
	//   password_required — the participant has a password
	//   setup_required    — login methods are required and the participant has none;
	//                       send new_password to set one and log in.
	mux.HandleFunc("POST "+apiPrefix+"login", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ParticipantID int    `json:"participant_id"`
			Password      string `json:"password"`
			NewPassword   string `json:"new_password"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		p, err := ps.GetByID(req.ParticipantID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "participant not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to get participant")
			return
		}
		hash, err := ps.PasswordHash(p.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get participant")
			return
		}
		switch {
		case hash != "":
			if req.Password == "" {
				writeError(w, http.StatusUnauthorized, "password_required")
				return
			}
			ok, err := lim.check(p.ID, hash, req.Password)
			if errors.Is(err, errLockedOut) {
				writeLockedOut(w)
				return
			}
			if !ok {
				writeError(w, http.StatusUnauthorized, "invalid_password")
				return
			}
		default:
			settings, err := ss.Get()
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to get settings")
				return
			}
			if settings.RequireLoginMethod {
				if req.NewPassword == "" {
					writeError(w, http.StatusUnauthorized, "setup_required")
					return
				}
				if msg := validatePassword(req.NewPassword); msg != "" {
					writeError(w, http.StatusBadRequest, msg)
					return
				}
				newHash, err := hashPassword(req.NewPassword)
				if err != nil {
					writeError(w, http.StatusInternalServerError, "failed to hash password")
					return
				}
				if err := ps.SetPasswordHash(p.ID, newHash); err != nil {
					writeError(w, http.StatusInternalServerError, "failed to save password")
					return
				}
				p.HasPassword = true
			}
		}
		// Replace any session this browser already has.
		if old := sessionToken(r); old != "" {
			_ = sess.Delete(old)
		}
		token, err := sess.Create(p.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create session")
			return
		}
		setSessionCookie(w, r, token)
		writeJSON(w, http.StatusOK, p)
	})

	mux.HandleFunc("POST "+apiPrefix+"logout", func(w http.ResponseWriter, r *http.Request) {
		if token := sessionToken(r); token != "" {
			if err := sess.Delete(token); err != nil {
				writeError(w, http.StatusInternalServerError, "failed to log out")
				return
			}
		}
		clearSessionCookie(w, r)
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST "+apiPrefix+"logout-all", requireUser(sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		if err := sess.DeleteByParticipant(pid); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to log out")
			return
		}
		clearSessionCookie(w, r)
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("GET "+apiPrefix+"me", requireUser(sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		p, err := ps.GetByID(pid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get participant")
			return
		}
		writeJSON(w, http.StatusOK, p)
	}))
}
