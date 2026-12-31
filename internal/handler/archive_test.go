package handler_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omar/bookclub/internal/handler"
	"github.com/omar/bookclub/internal/model"
)

const userBase = "/api/testclub/"

func addBacklogBook(t *testing.T, srv *httptest.Server, c *http.Client, title string) model.Book {
	t.Helper()
	resp := postJSON(t, c, srv.URL+userBase+"backlog", fmt.Sprintf(`{"title":%q,"authors":"Someone"}`, title))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add book: %d", resp.StatusCode)
	}
	var b model.Book
	json.NewDecoder(resp.Body).Decode(&b)
	return b
}

func archive(t *testing.T, srv *httptest.Server, bookID int) {
	t.Helper()
	url := fmt.Sprintf("%s%sbooks/%d/archive", srv.URL, adminBase, bookID)
	if st := status(t, adminC(t, srv), http.MethodPost, url, ""); st != http.StatusOK {
		t.Fatalf("archive: %d", st)
	}
}

// getInto decodes a 200 response of a request and returns the raw body.
func getInto(t *testing.T, c *http.Client, method, url string, v any) string {
	t.Helper()
	resp := doJSON(t, c, method, url, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s %s: %d", method, url, resp.StatusCode)
	}
	var raw json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func rate(t *testing.T, srv *httptest.Server, c *http.Client, bookID int, body string) int {
	t.Helper()
	return status(t, c, http.MethodPut, fmt.Sprintf("%s%sbooks/%d/rating", srv.URL, userBase, bookID), body)
}

func TestArchive_OnlyAdminsAndBookLeavesNominations(t *testing.T) {
	srv := setupTestServer(t)
	ac := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	resp := postJSON(t, ac, srv.URL+userBase+"books", `{"title":"Dune","authors":"Frank Herbert"}`)
	var dune model.Book
	json.NewDecoder(resp.Body).Decode(&dune)
	resp.Body.Close()
	status(t, ac, http.MethodPost, srv.URL+userBase+"votes", fmt.Sprintf(`{"votes":[{"book_id":%d,"credits":4}]}`, dune.ID))

	url := fmt.Sprintf("%s%sbooks/%d/archive", srv.URL, adminBase, dune.ID)
	if st := status(t, ac, http.MethodPost, url, ""); st != http.StatusForbidden {
		t.Errorf("member archives: expected 403, got %d", st)
	}
	archive(t, srv, dune.ID)

	for _, list := range []string{"books", "backlog"} {
		var books []model.Book
		getInto(t, ac, http.MethodGet, srv.URL+userBase+list, &books)
		if len(books) != 0 {
			t.Errorf("%s: expected no books, got %+v", list, books)
		}
	}
	var votes []model.Vote
	getInto(t, ac, http.MethodGet, srv.URL+userBase+"votes", &votes)
	if len(votes) != 0 {
		t.Errorf("expected votes removed, got %+v", votes)
	}
	var archived []model.ArchivedBook
	getInto(t, ac, http.MethodGet, srv.URL+userBase+"archive", &archived)
	if len(archived) != 1 || archived[0].Title != "Dune" || archived[0].Status != "archived" {
		t.Errorf("expected Dune in the archive, got %+v", archived)
	}
	if st := status(t, adminC(t, srv), http.MethodPost, url, ""); st != http.StatusNotFound {
		t.Errorf("archive twice: expected 404, got %d", st)
	}
}

func TestArchive_MembersCannotChangeArchivedBooks(t *testing.T) {
	srv := setupTestServer(t)
	ac := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	b := addBacklogBook(t, srv, ac, "Dune")
	archive(t, srv, b.ID)
	url := fmt.Sprintf("%s%sbooks/%d", srv.URL, userBase, b.ID)

	if st := status(t, ac, http.MethodPut, url, `{"title":"X","authors":"Y"}`); st != http.StatusForbidden {
		t.Errorf("edit: expected 403, got %d", st)
	}
	if st := status(t, ac, http.MethodDelete, url, ""); st != http.StatusForbidden {
		t.Errorf("delete: expected 403, got %d", st)
	}
	if st := status(t, ac, http.MethodPost, srv.URL+userBase+"books/nominate-from-backlog", fmt.Sprintf(`{"book_id":%d}`, b.ID)); st != http.StatusNotFound {
		t.Errorf("nominate: expected 404, got %d", st)
	}
	moveURL := fmt.Sprintf("%s%sbooks/%d/move-to-backlog", srv.URL, adminBase, b.ID)
	if st := status(t, adminC(t, srv), http.MethodPost, moveURL, ""); st != http.StatusNotFound {
		t.Errorf("admin move to backlog: expected 404, got %d", st)
	}
	if st := status(t, adminC(t, srv), http.MethodDelete, fmt.Sprintf("%s%sbooks/%d", srv.URL, adminBase, b.ID), ""); st != http.StatusNoContent {
		t.Errorf("admin delete: expected 204, got %d", st)
	}
}

func TestRating_OthersVisibleOnlyAfterOwnRating(t *testing.T) {
	srv := setupTestServer(t)
	alice := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	bob := loginAs(t, srv, createParticipant(t, srv, "Bob").ID)
	b := addBacklogBook(t, srv, alice, "Dune")
	archive(t, srv, b.ID)

	if st := rate(t, srv, alice, b.ID, `{"stars":9,"review":"  Sandy.  "}`); st != http.StatusNoContent {
		t.Fatalf("rate: %d", st)
	}

	var books []model.ArchivedBook
	raw := getInto(t, bob, http.MethodGet, srv.URL+userBase+"archive", &books)
	if books[0].MyRating != nil || len(books[0].Ratings) != 0 || strings.Contains(raw, "Sandy") || strings.Contains(raw, "Alice") {
		t.Errorf("Bob must see nothing before rating: %s", raw)
	}

	rate(t, srv, bob, b.ID, `{"stars":3}`)
	getInto(t, bob, http.MethodGet, srv.URL+userBase+"archive", &books)
	want := model.Rating{Name: "Alice", Stars: 9, Review: "Sandy."}
	if len(books[0].Ratings) != 1 || books[0].Ratings[0] != want {
		t.Errorf("expected Alice's rating, got %+v", books[0].Ratings)
	}
	if books[0].MyRating == nil || books[0].MyRating.Stars != 3 {
		t.Errorf("expected own rating of 3, got %+v", books[0].MyRating)
	}

	// Deleting the rating removes the access again.
	url := fmt.Sprintf("%s%sbooks/%d/rating", srv.URL, userBase, b.ID)
	if st := status(t, bob, http.MethodDelete, url, ""); st != http.StatusNoContent {
		t.Fatalf("delete rating: %d", st)
	}
	raw = getInto(t, bob, http.MethodGet, srv.URL+userBase+"archive", &books)
	if strings.Contains(raw, "Sandy") {
		t.Errorf("Bob must see nothing after deleting: %s", raw)
	}
}

func TestRating_Validation(t *testing.T) {
	srv := setupTestServer(t)
	ac := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	b := addBacklogBook(t, srv, ac, "Dune")

	if st := rate(t, srv, ac, b.ID, `{"stars":5}`); st != http.StatusNotFound {
		t.Errorf("book not archived: expected 404, got %d", st)
	}
	archive(t, srv, b.ID)
	for _, body := range []string{
		`{"stars":0}`, `{"stars":11}`, `{"review":"no stars"}`, `nope`,
		fmt.Sprintf(`{"stars":5,"review":%q}`, strings.Repeat("a", 10001)),
	} {
		if st := rate(t, srv, ac, b.ID, body); st != http.StatusBadRequest {
			t.Errorf("%.40s: expected 400, got %d", body, st)
		}
	}
	for _, body := range []string{`{"stars":1}`, `{"stars":10,"review":"` + strings.Repeat("ä", 10000) + `"}`} {
		if st := rate(t, srv, ac, b.ID, body); st != http.StatusNoContent {
			t.Errorf("%.40s: expected 204, got %d", body, st)
		}
	}
}

func TestRatingReminders_AtMostTwice(t *testing.T) {
	clock := &fakeClock{now: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)}
	srv := setupTestServerWith(t, func(c *handler.Config) { c.Now = clock.Now })
	id := createParticipant(t, srv, "Alice").ID
	b := addBacklogBook(t, srv, loginAs(t, srv, id), "Dune")
	archive(t, srv, b.ID)

	remindersAt := func(day int) int {
		t.Helper()
		clock.Set(time.Date(2030, 1, 1+day, 0, 0, 0, 0, time.UTC))
		var books []model.Book
		// A new session each time: old ones expire.
		getInto(t, loginAs(t, srv, id), http.MethodPost, srv.URL+userBase+"rating-reminders", &books)
		return len(books)
	}
	for _, step := range []struct{ day, want int }{
		{0, 1}, {1, 0}, {6, 0}, {7, 1}, {8, 0}, {30, 0}, {100, 0},
	} {
		if got := remindersAt(step.day); got != step.want {
			t.Errorf("day %d: expected %d reminders, got %d", step.day, step.want, got)
		}
	}
}

func TestRatingReminders_NotForRatedBooksOrLaterMembers(t *testing.T) {
	// Participants get the real creation time, which is after this clock.
	clock := &fakeClock{now: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)}
	srv := setupTestServerWith(t, func(c *handler.Config) { c.Now = clock.Now })
	ac := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	old := addBacklogBook(t, srv, ac, "Old")
	archive(t, srv, old.ID)

	var books []model.Book
	getInto(t, ac, http.MethodPost, srv.URL+userBase+"rating-reminders", &books)
	if len(books) != 0 {
		t.Errorf("joined after the book was archived: expected none, got %+v", books)
	}

	clock.Set(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	ac = loginAs(t, srv, createParticipant(t, srv, "Bob").ID)
	rated := addBacklogBook(t, srv, ac, "Rated")
	archive(t, srv, rated.ID)
	rate(t, srv, ac, rated.ID, `{"stars":5}`)
	getInto(t, ac, http.MethodPost, srv.URL+userBase+"rating-reminders", &books)
	for _, b := range books {
		if b.ID == rated.ID {
			t.Errorf("rated book must not be reminded")
		}
	}
}

func TestArchive_KeepsVotesAsHistoryOnly(t *testing.T) {
	srv := setupTestServer(t)
	alice := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	bob := loginAs(t, srv, createParticipant(t, srv, "Bob").ID)
	nominate := func(c *http.Client, title string) model.Book {
		resp := postJSON(t, c, srv.URL+userBase+"books", fmt.Sprintf(`{"title":%q,"authors":"A"}`, title))
		defer resp.Body.Close()
		var b model.Book
		json.NewDecoder(resp.Body).Decode(&b)
		return b
	}
	vote := func(c *http.Client, bookID, credits int) int {
		return status(t, c, http.MethodPost, srv.URL+userBase+"votes",
			fmt.Sprintf(`{"votes":[{"book_id":%d,"credits":%d}]}`, bookID, credits))
	}
	dune := nominate(alice, "Dune")
	vote(alice, dune.ID, 64)
	vote(bob, dune.ID, 100)
	archive(t, srv, dune.ID)

	// Visible to everyone, also without a rating.
	var archived []model.ArchivedBook
	getInto(t, bob, http.MethodGet, srv.URL+userBase+"archive", &archived)
	want := []model.VoteDetail{{ParticipantName: "Bob", Credits: 100}, {ParticipantName: "Alice", Credits: 64}}
	if !slices.Equal(archived[0].Votes, want) || archived[0].Score != 18 {
		t.Errorf("expected the votes and score 18, got %+v %v", archived[0].Votes, archived[0].Score)
	}

	// All credits are free again.
	emma := nominate(bob, "Emma")
	if st := vote(bob, emma.ID, 100); st != http.StatusOK {
		t.Errorf("vote with the full budget: expected 200, got %d", st)
	}
	var preview struct {
		AffectedUsers int `json:"affected_users"`
	}
	getInto(t, adminC(t, srv), http.MethodGet, srv.URL+adminBase+"settings/budget-preview?budget=99", &preview)
	if preview.AffectedUsers != 1 {
		t.Errorf("only the vote for Emma counts, got %d affected", preview.AffectedUsers)
	}
}
