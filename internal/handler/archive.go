package handler

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/omar/bookclub/internal/model"
	"github.com/omar/bookclub/internal/store"
)

// maxReviewLength is in characters; the database has the same limit.
const maxReviewLength = 10000

func registerArchiveRoutes(mux, adminMux *http.ServeMux, apiPrefix, adminPrefix string,
	sess *store.SessionStore, bs *store.BookStore, as *store.ArchiveStore, now func() time.Time,
) {
	adminMux.HandleFunc("POST "+adminPrefix+"books/{id}/archive", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		if err := as.Archive(id, now()); err != nil {
			writeArchiveError(w, err, "book not found", "failed to archive book")
			return
		}
		book, err := bs.GetByID(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get book")
			return
		}
		writeJSON(w, http.StatusOK, book)
	})

	mux.HandleFunc("GET "+apiPrefix+"archive", requireUser(sess, func(w http.ResponseWriter, _ *http.Request, pid int) {
		books, err := as.List(pid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list archive")
			return
		}
		writeJSON(w, http.StatusOK, books)
	}))

	mux.HandleFunc("PUT "+apiPrefix+"books/{id}/rating", requireUser(sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var req model.Rating
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		req.Review = strings.TrimSpace(req.Review)
		if req.Stars < 1 || req.Stars > 10 {
			writeError(w, http.StatusBadRequest, "stars must be from 1 to 10")
			return
		}
		if utf8.RuneCountInString(req.Review) > maxReviewLength {
			writeError(w, http.StatusBadRequest, "review too long (max 10000 chars)")
			return
		}
		if err := as.Rate(pid, id, req.Stars, req.Review); err != nil {
			writeArchiveError(w, err, "book not found in archive", "failed to save rating")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("DELETE "+apiPrefix+"books/{id}/rating", requireUser(sess, func(w http.ResponseWriter, r *http.Request, pid int) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		if err := as.DeleteRating(pid, id); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to delete rating")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	// POST because it counts the returned reminders as shown.
	mux.HandleFunc("POST "+apiPrefix+"rating-reminders", requireUser(sess, func(w http.ResponseWriter, _ *http.Request, pid int) {
		ids, err := as.TakeReminders(pid, now())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get reminders")
			return
		}
		books := []model.Book{}
		for _, id := range ids {
			book, err := bs.GetByID(id)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to get book")
				return
			}
			books = append(books, *book)
		}
		writeJSON(w, http.StatusOK, books)
	}))
}

// pathID reads the {id} of the route. It writes 400 and returns ok=false if
// it is not a number.
func pathID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid book ID")
		return 0, false
	}
	return id, true
}

func writeArchiveError(w http.ResponseWriter, err error, notFound, failed string) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, notFound)
		return
	}
	writeError(w, http.StatusInternalServerError, failed)
}
