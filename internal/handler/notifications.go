package handler

import (
	"net/http"

	"github.com/omar/bookclub/internal/model"
	"github.com/omar/bookclub/internal/scheduler"
	"github.com/omar/bookclub/internal/store"
)

func registerNotificationRoutes(mux *http.ServeMux, apiPrefix string, sess *store.SessionStore, ns *store.NotificationStore) {
	// Which reminder emails the participant gets.
	mux.HandleFunc("GET "+apiPrefix+"notifications", requireUser(sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		prefs, err := ns.Prefs(pid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get notification settings")
			return
		}
		writeJSON(w, http.StatusOK, prefs)
	}))

	mux.HandleFunc("PUT "+apiPrefix+"notifications", requireUser(sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		var req model.NotificationPref
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if _, ok := model.NotificationDefault(req.Kind); !ok {
			writeError(w, http.StatusBadRequest, "unknown kind")
			return
		}
		if err := ns.SetPref(pid, req.Kind, req.Enabled); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save notification settings")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	// Unsubscribe link from a reminder email: works without login. Mail
	// clients also POST here for one-click unsubscribe (List-Unsubscribe-Post).
	mux.HandleFunc("POST "+apiPrefix+"unsubscribe/{token}", func(w http.ResponseWriter, r *http.Request) {
		secret, err := scheduler.UnsubscribeSecret(ns)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to check link")
			return
		}
		pid, kind, ok := scheduler.ParseUnsubscribeToken(secret, r.PathValue("token"))
		if !ok {
			writeError(w, http.StatusNotFound, "this link is not valid")
			return
		}
		if err := ns.SetPref(pid, kind, false); err != nil {
			// The participant may have been removed.
			writeError(w, http.StatusNotFound, "this link is not valid")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"kind": kind})
	})
}
