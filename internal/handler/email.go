package handler

import (
	"net/http"
	netmail "net/mail"

	"github.com/omar/bookclub/internal/mail"
)

func registerEmailRoutes(adminMux *http.ServeMux, adminPrefix string, mailer mail.Sender) {
	// Admin: send a test email to check the SMTP settings.
	adminMux.HandleFunc("POST "+adminPrefix+"test-email", func(w http.ResponseWriter, r *http.Request) {
		if mailer == nil {
			writeError(w, http.StatusConflict, "email is not configured (set BOOKCLUB_SMTP_HOST)")
			return
		}
		var req struct {
			To string `json:"to"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if _, err := netmail.ParseAddress(req.To); err != nil {
			writeError(w, http.StatusBadRequest, "invalid email address")
			return
		}
		err := mailer.Send(r.Context(), mail.Message{
			To:      req.To,
			Subject: "Book Club test email",
			Text:    "This is a test email from your Book Club. Email sending works.",
			HTML:    "<p>This is a test email from your Book Club. Email sending works.</p>",
		})
		if err != nil {
			// The admin needs the SMTP error to fix the configuration.
			writeError(w, http.StatusBadGateway, "sending failed: "+err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
