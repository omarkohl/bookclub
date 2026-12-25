package handler

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/omar/bookclub/internal/mail"
	"github.com/omar/bookclub/internal/model"
	"github.com/omar/bookclub/internal/store"
)

const sessionCookie = "bookclub_session"

// auth holds what login, sessions, passwords and setup links need.
type auth struct {
	ps    *store.ParticipantStore
	ss    *store.SettingsStore
	sess  *store.SessionStore
	setup *store.SetupTokenStore
	lim   *limiter
	mails *rateLimiter // confirmation emails
	cost  int
	// Email: mailer is nil when email is off.
	conf    *store.EmailConfirmationStore
	lr      *store.LoginRequestStore
	mailer  mail.Sender
	baseURL string
	club    string
}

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

// startSession replaces this browser's session (if any) with a new one for p.
func (a *auth) startSession(w http.ResponseWriter, r *http.Request, participantID int) error {
	if old := sessionToken(r); old != "" {
		_ = a.sess.Delete(old)
	}
	token, err := a.sess.Create(participantID)
	if err != nil {
		return err
	}
	setSessionCookie(w, r, token)
	return nil
}

// endAccess ends all sessions of a participant except the one with
// keepToken ("" keeps none), and their pending email confirmations. Call it
// when a login method changes: whoever had access before must log in again,
// and must not get back in with a link they asked for earlier.
func (a *auth) endAccess(participantID int, keepToken string) error {
	if err := a.sess.DeleteOthers(participantID, keepToken); err != nil {
		return err
	}
	return a.conf.DeleteByParticipant(participantID)
}

// userHandler is an HTTP handler that runs with an authenticated participant.
type userHandler func(w http.ResponseWriter, r *http.Request, participantID int)

// sessionParticipant returns the participant of the request's session. It
// writes a 401/500 and returns ok=false if there is none.
func sessionParticipant(sess *store.SessionStore, w http.ResponseWriter, r *http.Request) (int, bool) {
	token := sessionToken(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return 0, false
	}
	pid, err := sess.Lookup(token)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			clearSessionCookie(w, r)
			writeError(w, http.StatusUnauthorized, "not authenticated")
			return 0, false
		}
		writeError(w, http.StatusInternalServerError, "failed to check session")
		return 0, false
	}
	return pid, true
}

// requireUser wraps h so that it only runs with a valid session.
func requireUser(sess *store.SessionStore, h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if pid, ok := sessionParticipant(sess, w, r); ok {
			h(w, r, pid)
		}
	}
}

// requireAdmin lets a request through only with a session of an admin.
func (a *auth) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pid, ok := sessionParticipant(a.sess, w, r)
		if !ok {
			return
		}
		p, err := a.ps.GetByID(pid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get participant")
			return
		}
		if !p.IsAdmin {
			writeError(w, http.StatusForbidden, "admin only")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// needsLoginMethod reports whether p must set a login method before logging in.
func (a *auth) needsLoginMethod(p *model.Participant) (bool, error) {
	if p.HasPassword || p.Email != "" {
		return false, nil
	}
	if p.IsAdmin {
		return true, nil
	}
	settings, err := a.ss.Get()
	if err != nil {
		return false, err
	}
	return settings.RequireLoginMethod, nil
}

func (a *auth) register(mux, adminMux *http.ServeMux, apiPrefix, adminPrefix string) {
	// Login. The answer tells the client what else it must send:
	//   password_required — the participant has a password
	//   setup_required    — the participant must have a login method and has none;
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
		p, err := a.ps.GetByID(req.ParticipantID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "participant not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to get participant")
			return
		}
		if !p.HasPassword && p.Email != "" {
			// A confirmed address means: never log in by name only.
			writeError(w, http.StatusUnauthorized, "email_login_required")
			return
		}
		if p.HasPassword {
			if req.Password == "" {
				writeError(w, http.StatusUnauthorized, "password_required")
				return
			}
			hash, err := a.ps.PasswordHash(p.ID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to get participant")
				return
			}
			ok, err := a.lim.check(p.ID, hash, req.Password)
			if errors.Is(err, errLockedOut) {
				writeLockedOut(w)
				return
			}
			if !ok {
				writeError(w, http.StatusUnauthorized, "invalid_password")
				return
			}
		} else {
			need, err := a.needsLoginMethod(p)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to get settings")
				return
			}
			if need {
				if p.IsAdmin {
					// Anyone with the club link gets here; they must not
					// become admin by setting the password.
					writeError(w, http.StatusForbidden, "this admin has no login method; use the link from `bookclub reset-login`")
					return
				}
				if req.NewPassword == "" {
					writeError(w, http.StatusUnauthorized, "setup_required")
					return
				}
				if !a.savePassword(w, p.ID, req.NewPassword) {
					return
				}
				p.HasPassword = true
				if err := a.endAccess(p.ID, ""); err != nil {
					writeError(w, http.StatusInternalServerError, "failed to end other sessions")
					return
				}
			}
		}
		if err := a.startSession(w, r, p.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create session")
			return
		}
		writeJSON(w, http.StatusOK, a.withCanEmail(p))
	})

	mux.HandleFunc("POST "+apiPrefix+"logout", func(w http.ResponseWriter, r *http.Request) {
		if token := sessionToken(r); token != "" {
			if err := a.sess.Delete(token); err != nil {
				writeError(w, http.StatusInternalServerError, "failed to log out")
				return
			}
		}
		clearSessionCookie(w, r)
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST "+apiPrefix+"logout-all", requireUser(a.sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		if err := a.endAccess(pid, ""); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to log out")
			return
		}
		clearSessionCookie(w, r)
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("GET "+apiPrefix+"me", requireUser(a.sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		p, err := a.ps.GetByID(pid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get participant")
			return
		}
		writeJSON(w, http.StatusOK, a.withCanEmail(p))
	}))

	a.registerEmailLoginRoutes(mux, adminMux, apiPrefix, adminPrefix)
	a.registerLanguageRoutes(mux, apiPrefix)
	a.registerPasswordRoutes(mux, adminMux, apiPrefix, adminPrefix)
	a.registerSetupRoutes(mux, apiPrefix)
	a.registerAdminRoleRoutes(adminMux, adminPrefix)
}

// savePassword validates, hashes and stores a new password. It writes an
// error response and returns false on failure.
func (a *auth) savePassword(w http.ResponseWriter, pid int, pw string) bool {
	if msg := validatePassword(pw); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return false
	}
	hash, err := hashPassword(pw, a.cost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return false
	}
	if err := a.ps.SetPasswordHash(pid, hash); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save password")
		return false
	}
	return true
}

// checkCurrentPassword verifies the current password if one is set. It
// writes an error response and returns false on failure.
func (a *auth) checkCurrentPassword(w http.ResponseWriter, pid int, current string) bool {
	hash, err := a.ps.PasswordHash(pid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get participant")
		return false
	}
	if hash == "" {
		return true
	}
	ok, err := a.lim.check(pid, hash, current)
	if errors.Is(err, errLockedOut) {
		writeLockedOut(w)
		return false
	}
	if !ok {
		writeError(w, http.StatusForbidden, "invalid_password")
		return false
	}
	return true
}

func (a *auth) registerPasswordRoutes(mux, adminMux *http.ServeMux, apiPrefix, adminPrefix string) {
	// Set or change own password.
	mux.HandleFunc("PUT "+apiPrefix+"password", requireUser(a.sess, func(w http.ResponseWriter, r *http.Request, pid int) {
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
		if !a.checkCurrentPassword(w, pid, req.CurrentPassword) || !a.savePassword(w, pid, req.NewPassword) {
			return
		}
		// Someone who knew the old password must not stay logged in.
		if err := a.endAccess(pid, sessionToken(r)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to end other sessions")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	// Remove own password.
	mux.HandleFunc("DELETE "+apiPrefix+"password", requireUser(a.sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		var req struct {
			CurrentPassword string `json:"current_password"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if !a.checkCurrentPassword(w, pid, req.CurrentPassword) {
			return
		}
		p, err := a.ps.GetByID(pid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get participant")
			return
		}
		p.HasPassword = false
		need, err := a.needsLoginMethod(p)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get settings")
			return
		}
		if need {
			writeError(w, http.StatusBadRequest, "a login method is required; you cannot remove your only one")
			return
		}
		if p.Email != "" && a.mailer == nil {
			// An address rules out name-only login, and login links cannot be sent.
			writeError(w, http.StatusBadRequest, "email is off, so you need your password to log in")
			return
		}
		if err := a.ps.SetPasswordHash(pid, ""); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to remove password")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	// Admin: clear a participant's password and end their sessions (account recovery).
	adminMux.HandleFunc("POST "+adminPrefix+"participants/{id}/clear-password", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDFromPath(r.PathValue("id"), "")
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid participant ID")
			return
		}
		p, err := a.ps.GetByID(id)
		if err != nil {
			writeError(w, http.StatusNotFound, "participant not found")
			return
		}
		if p.IsAdmin && (p.Email == "" || a.mailer == nil) {
			writeError(w, http.StatusBadRequest, "an admin needs a login method; remove their admin rights first")
			return
		}
		if err := a.ps.SetPasswordHash(id, ""); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to clear password")
			return
		}
		if err := a.endAccess(id, ""); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to end sessions")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// setupLink resolves a setup token. It writes 404 and returns ok=false if
// the link is not valid (unknown, expired, or a bootstrap link while an admin exists).
func (a *auth) setupLink(w http.ResponseWriter, token string) (*int, bool) {
	pid, err := a.setup.Lookup(token)
	if err != nil {
		writeError(w, http.StatusNotFound, "this link is not valid")
		return nil, false
	}
	if pid == nil {
		n, err := a.ps.CountAdmins()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to count admins")
			return nil, false
		}
		if n > 0 {
			writeError(w, http.StatusNotFound, "this link is not valid")
			return nil, false
		}
	}
	return pid, true
}

func (a *auth) registerSetupRoutes(mux *http.ServeMux, apiPrefix string) {
	// What a setup link is for: "bootstrap" (create the first admin, choose
	// among existing participants or a new name) or "reset" (set a new
	// password for one participant).
	mux.HandleFunc("GET "+apiPrefix+"setup/{token}", func(w http.ResponseWriter, r *http.Request) {
		pid, ok := a.setupLink(w, r.PathValue("token"))
		if !ok {
			return
		}
		if pid == nil {
			list, err := a.ps.List()
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to list participants")
				return
			}
			if list == nil {
				list = []model.Participant{}
			}
			writeJSON(w, http.StatusOK, map[string]any{"kind": "bootstrap", "participants": a.publicList(list)})
			return
		}
		p, err := a.ps.GetByID(*pid)
		if err != nil {
			writeError(w, http.StatusNotFound, "this link is not valid")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"kind": "reset", "participant": a.publicList([]model.Participant{*p})[0]})
	})

	mux.HandleFunc("POST "+apiPrefix+"setup/{token}", func(w http.ResponseWriter, r *http.Request) {
		token := r.PathValue("token")
		pid, ok := a.setupLink(w, token)
		if !ok {
			return
		}
		var req struct {
			ParticipantID int    `json:"participant_id"`
			Name          string `json:"name"`
			Password      string `json:"password"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if msg := validatePassword(req.Password); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		id := 0
		switch {
		case pid != nil:
			id = *pid
		case req.ParticipantID != 0:
			if _, err := a.ps.GetByID(req.ParticipantID); err != nil {
				writeError(w, http.StatusNotFound, "participant not found")
				return
			}
			id = req.ParticipantID
		default:
			name := strings.TrimSpace(req.Name)
			if name == "" || len(name) > 100 {
				writeError(w, http.StatusBadRequest, "name is required (max 100 chars)")
				return
			}
			p, err := a.ps.Create(name)
			if err != nil {
				writeError(w, http.StatusConflict, "participant already exists")
				return
			}
			id = p.ID
		}
		if !a.savePassword(w, id, req.Password) {
			return
		}
		if pid == nil {
			if err := a.ps.SetAdmin(id, true); err != nil {
				writeError(w, http.StatusInternalServerError, "failed to make admin")
				return
			}
		}
		if err := a.setup.Delete(token); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to use link")
			return
		}
		if err := a.endAccess(id, ""); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to end old sessions")
			return
		}
		if err := a.startSession(w, r, id); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create session")
			return
		}
		p, _ := a.ps.GetByID(id)
		writeJSON(w, http.StatusOK, p)
	})
}

func (a *auth) registerAdminRoleRoutes(adminMux *http.ServeMux, adminPrefix string) {
	adminMux.HandleFunc("PUT "+adminPrefix+"participants/{id}/admin", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDFromPath(r.PathValue("id"), "")
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid participant ID")
			return
		}
		var req struct {
			IsAdmin bool `json:"is_admin"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		p, err := a.ps.GetByID(id)
		if err != nil {
			writeError(w, http.StatusNotFound, "participant not found")
			return
		}
		if req.IsAdmin && !p.HasPassword && p.Email == "" {
			writeError(w, http.StatusBadRequest, "an admin needs a login method; ask them to set a password or an email address first")
			return
		}
		if !req.IsAdmin && p.IsAdmin && !a.otherAdminExists(w) {
			return
		}
		if req.IsAdmin && !p.IsAdmin {
			// First, so that no earlier session ever has admin rights: only
			// someone who can use the login method gets them.
			if err := a.endAccess(id, ""); err != nil {
				writeError(w, http.StatusInternalServerError, "failed to end sessions")
				return
			}
		}
		if err := a.ps.SetAdmin(id, req.IsAdmin); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to update participant")
			return
		}
		p.IsAdmin = req.IsAdmin
		writeJSON(w, http.StatusOK, p)
	})
}

// otherAdminExists writes 409 and returns false if removing one admin would leave none.
func (a *auth) otherAdminExists(w http.ResponseWriter) bool {
	n, err := a.ps.CountAdmins()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to count admins")
		return false
	}
	if n <= 1 {
		writeError(w, http.StatusConflict, "the club needs at least one admin")
		return false
	}
	return true
}
