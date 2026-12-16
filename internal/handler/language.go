package handler

import (
	"net/http"

	"github.com/omar/bookclub/internal/i18n"
)

func (a *auth) registerLanguageRoutes(mux *http.ServeMux, apiPrefix string) {
	// The UI reports its language, so that emails use it too.
	mux.HandleFunc("PUT "+apiPrefix+"language", requireUser(a.sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		var req struct {
			Language string `json:"language"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if !i18n.Valid(req.Language) {
			writeError(w, http.StatusBadRequest, "unsupported language")
			return
		}
		if err := a.ps.SetLanguage(pid, req.Language); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to set language")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
