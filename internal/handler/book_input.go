package handler

import (
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Limits of book fields in characters; the database has the same ones.
const (
	maxTitleLength       = 500
	maxAuthorsLength     = 500
	maxDescriptionLength = 5000
	maxLinkLength        = 2000
)

// bookInput holds the fields of a book that a client can set.
type bookInput struct {
	Title       string `json:"title"`
	Authors     string `json:"authors"`
	Description string `json:"description"`
	Link        string `json:"link"`
}

// validate trims the fields and returns an error message, or "" if they are valid.
func (b *bookInput) validate() string {
	b.Title = strings.TrimSpace(b.Title)
	b.Authors = strings.TrimSpace(b.Authors)
	b.Link = strings.TrimSpace(b.Link)
	switch {
	case b.Title == "":
		return "title is required"
	case b.Authors == "":
		return "authors is required"
	case utf8.RuneCountInString(b.Title) > maxTitleLength:
		return "title too long (max 500 chars)"
	case utf8.RuneCountInString(b.Authors) > maxAuthorsLength:
		return "authors too long (max 500 chars)"
	case utf8.RuneCountInString(b.Description) > maxDescriptionLength:
		return "description too long (max 5000 chars)"
	case utf8.RuneCountInString(b.Link) > maxLinkLength:
		return "link too long (max 2000 chars)"
	case b.Link != "" && !isWebLink(b.Link):
		return "link must start with http:// or https://"
	}
	return ""
}

// isWebLink refuses other schemes: other members click on the link, and
// javascript: would run as them.
func isWebLink(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// decodeBook reads a book from the request. It writes 400 and returns
// ok=false if it is not valid.
func decodeBook(w http.ResponseWriter, r *http.Request) (b bookInput, ok bool) {
	if err := decodeJSON(r, &b); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return b, false
	}
	if msg := b.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return b, false
	}
	return b, true
}
