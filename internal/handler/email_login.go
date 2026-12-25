package handler

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"math/big"
	"net/http"
	netmail "net/mail"

	"github.com/omar/bookclub/internal/i18n"
	"github.com/omar/bookclub/internal/mail"
	"github.com/omar/bookclub/internal/model"
	"github.com/omar/bookclub/internal/store"
)

// bindingCookie identifies the browser that asked for a magic link.
const bindingCookie = "bookclub_login_binding"

func setBindingCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     bindingCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   isSecure(r),
		// Lax: the link from the email client must carry the cookie.
		SameSite: http.SameSiteLaxMode,
	})
}

func bindingValue(r *http.Request) string {
	c, err := r.Cookie(bindingCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// withCanEmail fills the computed CanEmail field.
func (a *auth) withCanEmail(p *model.Participant) *model.Participant {
	p.CanEmail = p.Email != "" && a.mailer != nil
	return p
}

// publicList hides email addresses: everyone with the club link can see it.
func (a *auth) publicList(list []model.Participant) []model.Participant {
	for i := range list {
		a.withCanEmail(&list[i])
		list[i].Email = ""
		list[i].Language = ""
	}
	return list
}

// adminList shows email addresses, also those that wait for confirmation.
func (a *auth) adminList(list []model.Participant) ([]model.Participant, error) {
	pending, err := a.conf.Pending()
	if err != nil {
		return nil, err
	}
	for i := range list {
		a.withCanEmail(&list[i])
		list[i].PendingEmail = pending[list[i].ID]
	}
	return list, nil
}

// parseEmail returns the normalized address, or "" if it is not a plain address.
func parseEmail(s string) string {
	addr := store.NormalizeEmail(s)
	parsed, err := netmail.ParseAddress(addr)
	if err != nil || parsed.Address != addr || parsed.Name != "" {
		return ""
	}
	return addr
}

// sendLink sends an email with one link in lang; kind is "confirm",
// "confirm_admin" or "login". It writes 502 and returns false on failure.
func (a *auth) sendLink(w http.ResponseWriter, r *http.Request, to, lang, kind, link string) bool {
	subject := i18n.T(lang, kind+"_subject")
	intro, outro := i18n.T(lang, kind+"_intro"), i18n.T(lang, kind+"_outro")
	err := a.mailer.Send(r.Context(), mail.Message{
		To:      to,
		Subject: subject,
		Text:    fmt.Sprintf("%s\n\n%s\n\n%s\n", intro, link, outro),
		HTML: fmt.Sprintf(`<p>%s</p><p><a href="%s">%s</a></p><p>%s</p>`,
			html.EscapeString(intro), html.EscapeString(link), html.EscapeString(link), html.EscapeString(outro)),
	})
	if err != nil {
		log.Printf("send mail: %v", err)
		writeError(w, http.StatusBadGateway, "the email could not be sent; try again later")
		return false
	}
	return true
}

// requestConfirmation mails a link that makes addr the address of the
// participant. The session that asks stays logged in when the link is
// opened. It writes an error and returns false on failure.
func (a *auth) requestConfirmation(w http.ResponseWriter, r *http.Request, pid int, addr, lang, kind, takenMsg string) bool {
	isTaken, err := a.ps.EmailTaken(addr, pid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check email")
		return false
	}
	if isTaken {
		writeError(w, http.StatusConflict, takenMsg)
		return false
	}
	if !a.mails.allow(pid) {
		writeError(w, http.StatusTooManyRequests, "too many confirmation emails; try again in an hour")
		return false
	}
	token, err := a.conf.Create(pid, addr, sessionToken(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create confirmation")
		return false
	}
	if !a.sendLink(w, r, addr, lang, kind, a.baseURL+"/"+a.club+"/confirm-email/"+token) {
		// Nobody got the link, so nothing is pending.
		if err := a.conf.DeleteByParticipant(pid); err != nil {
			log.Printf("delete confirmation: %v", err)
		}
		return false
	}
	return true
}

func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// loginWithLink logs this browser in after a magic link check.
func (a *auth) loginWithLink(w http.ResponseWriter, r *http.Request, pid int) {
	if err := a.startSession(w, r, pid); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	setBindingCookie(w, r, "", -1)
	writeJSON(w, http.StatusOK, map[string]string{"result": "logged_in"})
}

func (a *auth) registerEmailLoginRoutes(mux, adminMux *http.ServeMux, apiPrefix, adminPrefix string) {
	const taken = "this address cannot be used"
	const takenAdmin = "another participant uses this address"
	const invalidLink = "this link is not valid or has expired"

	// Set or change own address: it becomes active only when confirmed.
	mux.HandleFunc("PUT "+apiPrefix+"email", requireUser(a.sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		if a.mailer == nil {
			writeError(w, http.StatusConflict, "email is not configured")
			return
		}
		var req struct {
			Email           string `json:"email"`
			CurrentPassword string `json:"current_password"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		addr := parseEmail(req.Email)
		if addr == "" {
			writeError(w, http.StatusBadRequest, "invalid email address")
			return
		}
		// An address is a login method: a session alone must not add one.
		if !a.checkCurrentPassword(w, pid, req.CurrentPassword) {
			return
		}
		lang := "en"
		if p, err := a.ps.GetByID(pid); err == nil {
			lang = p.Language
		}
		// Do not say who uses a taken address.
		if !a.requestConfirmation(w, r, pid, addr, lang, "confirm", taken) {
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))

	mux.HandleFunc("DELETE "+apiPrefix+"email", requireUser(a.sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		var req struct {
			CurrentPassword string `json:"current_password"`
		}
		// The body is optional: members without a password send none.
		if err := decodeJSON(r, &req); err != nil && !errors.Is(err, io.EOF) {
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
		p.Email = ""
		need, err := a.needsLoginMethod(p)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get settings")
			return
		}
		if need {
			writeError(w, http.StatusBadRequest, "a login method is required; you cannot remove your only one")
			return
		}
		if err := a.ps.SetEmail(pid, ""); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to remove email")
			return
		}
		if err := a.endAccess(pid, sessionToken(r)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to end other sessions")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	// Confirm an address. No session needed: the link may be opened on another device.
	mux.HandleFunc("POST "+apiPrefix+"confirm-email/{token}", func(w http.ResponseWriter, r *http.Request) {
		c, err := a.conf.Consume(r.PathValue("token"))
		if err != nil {
			writeError(w, http.StatusNotFound, invalidLink)
			return
		}
		if err := a.ps.SetEmail(c.ParticipantID, c.Email); err != nil {
			if errors.Is(err, store.ErrEmailTaken) {
				writeError(w, http.StatusConflict, taken)
				return
			}
			writeError(w, http.StatusNotFound, invalidLink)
			return
		}
		// Sessions from before the address existed may be someone else's.
		if err := a.sess.DeleteOthersByHash(c.ParticipantID, c.SessionHash); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to end other sessions")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"email": c.Email})
	})

	// Admin: set an address or clear it (""). A new address becomes active
	// when the participant confirms it, or at once with skip_confirmation.
	adminMux.HandleFunc("PUT "+adminPrefix+"participants/{id}/email", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDFromPath(r.PathValue("id"), "")
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid participant ID")
			return
		}
		var req struct {
			Email            string `json:"email"`
			SkipConfirmation bool   `json:"skip_confirmation"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		addr := ""
		if store.NormalizeEmail(req.Email) != "" {
			if addr = parseEmail(req.Email); addr == "" {
				writeError(w, http.StatusBadRequest, "invalid email address")
				return
			}
		}
		old, err := a.ps.GetByID(id)
		if err != nil {
			writeError(w, http.StatusNotFound, "participant not found")
			return
		}
		if addr == "" && old.IsAdmin && !old.HasPassword {
			writeError(w, http.StatusBadRequest, "an admin needs a login method; remove their admin rights first")
			return
		}
		if addr != "" && addr != old.Email && !req.SkipConfirmation {
			if a.mailer == nil {
				writeError(w, http.StatusConflict, "email is not configured, so no confirmation link can be sent")
				return
			}
			if a.requestConfirmation(w, r, id, addr, old.Language, "confirm_admin", takenAdmin) {
				w.WriteHeader(http.StatusAccepted)
			}
			return
		}
		if err := a.ps.SetEmail(id, addr); err != nil {
			switch {
			case errors.Is(err, store.ErrEmailTaken):
				writeError(w, http.StatusConflict, takenAdmin)
			case errors.Is(err, sql.ErrNoRows):
				writeError(w, http.StatusNotFound, "participant not found")
			default:
				writeError(w, http.StatusInternalServerError, "failed to set email")
			}
			return
		}
		if addr == "" || addr != old.Email {
			// Whoever had access before loses it; the admin who does this
			// for their own account stays logged in.
			if err := a.endAccess(id, sessionToken(r)); err != nil {
				writeError(w, http.StatusInternalServerError, "failed to end sessions")
				return
			}
		}
		p, err := a.ps.GetByID(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get participant")
			return
		}
		writeJSON(w, http.StatusOK, a.withCanEmail(p))
	})

	// Step 1 of a magic link login: browser A asks for a link. A gets a
	// binding cookie so that the server can recognise it later.
	mux.HandleFunc("POST "+apiPrefix+"login/email", func(w http.ResponseWriter, r *http.Request) {
		if a.mailer == nil {
			writeError(w, http.StatusConflict, "email is not configured")
			return
		}
		var req struct {
			ParticipantID int `json:"participant_id"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		p, err := a.ps.GetByID(req.ParticipantID)
		if err != nil {
			writeError(w, http.StatusNotFound, "participant not found")
			return
		}
		if p.Email == "" {
			writeError(w, http.StatusBadRequest, "this participant has no email address")
			return
		}
		binding, err := store.NewToken()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create login request")
			return
		}
		token, err := a.lr.Create(p.ID, binding)
		if err != nil {
			if errors.Is(err, store.ErrRateLimited) {
				writeError(w, http.StatusTooManyRequests, "an email was sent recently; wait a minute and try again")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to create login request")
			return
		}
		if !a.sendLink(w, r, p.Email, p.Language, "login", a.baseURL+"/"+a.club+"/login/"+token) {
			return
		}
		setBindingCookie(w, r, binding, int(store.LoginRequestTTL.Seconds()))
		w.WriteHeader(http.StatusAccepted)
	})

	// Step 2: the link is opened. In browser A this logs in. In another
	// browser it shows a code to type into A; that browser is not logged in.
	mux.HandleFunc("POST "+apiPrefix+"login/link/{token}", func(w http.ResponseWriter, r *http.Request) {
		lr, err := a.lr.ByToken(r.PathValue("token"))
		if err != nil {
			writeError(w, http.StatusNotFound, invalidLink)
			return
		}
		if b := bindingValue(r); b != "" && store.HashToken(b) == lr.BindingHash {
			if err := a.lr.Use(lr.ID); err != nil {
				writeError(w, http.StatusNotFound, invalidLink)
				return
			}
			a.loginWithLink(w, r, lr.ParticipantID)
			return
		}
		code, err := newCode()
		if err == nil {
			err = a.lr.SetCode(lr, code)
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create code")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"result": "code", "code": code})
	})

	// "Log in on this device instead": the browser that opened the link logs in.
	mux.HandleFunc("POST "+apiPrefix+"login/link/{token}/here", func(w http.ResponseWriter, r *http.Request) {
		lr, err := a.lr.ByToken(r.PathValue("token"))
		if err == nil {
			err = a.lr.Use(lr.ID)
		}
		if err != nil {
			writeError(w, http.StatusNotFound, invalidLink)
			return
		}
		a.loginWithLink(w, r, lr.ParticipantID)
	})

	// Step 3 (other device): browser A enters the code shown on the other device.
	mux.HandleFunc("POST "+apiPrefix+"login/email/code", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Code string `json:"code"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		b := bindingValue(r)
		if b == "" {
			writeError(w, http.StatusUnauthorized, "invalid_code")
			return
		}
		pid, err := a.lr.ConsumeCode(b, req.Code)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusUnauthorized, "invalid_code")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to check code")
			return
		}
		if err := a.startSession(w, r, pid); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create session")
			return
		}
		setBindingCookie(w, r, "", -1)
		p, err := a.ps.GetByID(pid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get participant")
			return
		}
		writeJSON(w, http.StatusOK, a.withCanEmail(p))
	})
}
