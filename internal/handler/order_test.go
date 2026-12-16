package handler_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/omar/bookclub/internal/model"
)

func bookIDs(t *testing.T, c *http.Client, url string) []int {
	t.Helper()
	resp, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var books []model.Book
	if err := json.NewDecoder(resp.Body).Decode(&books); err != nil {
		t.Fatal(err)
	}
	ids := make([]int, len(books))
	for i, b := range books {
		ids[i] = b.ID
	}
	return ids
}

func without(ids []int, drop ...int) []int {
	return slices.DeleteFunc(slices.Clone(ids), func(id int) bool { return slices.Contains(drop, id) })
}

// nominateAll makes n members who each nominate one book.
func nominateAll(t *testing.T, srv *httptest.Server, n int) (clients []*http.Client, books []int) {
	t.Helper()
	for i := range n {
		p := createParticipant(t, srv, fmt.Sprintf("Member %d", i))
		c := loginAs(t, srv, p.ID)
		resp := doJSON(t, c, http.MethodPost, srv.URL+"/api/testclub/books",
			fmt.Sprintf(`{"title":"Book %d","authors":"Author"}`, i))
		var b model.Book
		json.NewDecoder(resp.Body).Decode(&b)
		resp.Body.Close()
		clients = append(clients, c)
		books = append(books, b.ID)
	}
	return clients, books
}

func TestVotingList_OwnNominationFirstRestShuffledPerMemberAndPhase(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	url := srv.URL + "/api/testclub/books"
	clients, books := nominateAll(t, srv, 8)

	first := bookIDs(t, clients[0], url)
	if first[0] != books[0] {
		t.Fatalf("own nomination not first: %v", first)
	}
	if !slices.Equal(bookIDs(t, clients[0], url), first) {
		t.Fatal("order changed between two requests in the same phase")
	}
	rest := first[1:]
	reversed := slices.Clone(books[1:])
	slices.Reverse(reversed)
	if slices.Equal(rest, books[1:]) || slices.Equal(rest, reversed) {
		t.Fatalf("order is not shuffled: %v", rest)
	}

	other := bookIDs(t, clients[1], url)
	if other[0] != books[1] {
		t.Fatalf("own nomination not first for second member: %v", other)
	}
	if slices.Equal(without(first, books[0], books[1]), without(other, books[0], books[1])) {
		t.Fatal("two members see the same order")
	}

	setPhase(t, srv, model.PhaseVoting)
	next := bookIDs(t, clients[0], url)
	if next[0] != books[0] {
		t.Fatalf("own nomination not first after phase change: %v", next)
	}
	if slices.Equal(next, first) {
		t.Fatal("order did not change with the phase")
	}
}

func TestBacklog_ShuffledPerMemberAndPhase(t *testing.T) {
	srv := setupTestServer(t)
	defer srv.Close()
	url := srv.URL + "/api/testclub/backlog"
	c := loginAs(t, srv, createParticipant(t, srv, "Alice").ID)
	var books []int
	for i := range 8 {
		resp := doJSON(t, c, http.MethodPost, url, fmt.Sprintf(`{"title":"Book %d","authors":"Author"}`, i))
		var b model.Book
		json.NewDecoder(resp.Body).Decode(&b)
		resp.Body.Close()
		books = append(books, b.ID)
	}

	first := bookIDs(t, c, url)
	reversed := slices.Clone(books)
	slices.Reverse(reversed)
	if slices.Equal(first, books) || slices.Equal(first, reversed) {
		t.Fatalf("backlog is not shuffled: %v", first)
	}
	if !slices.Equal(bookIDs(t, c, url), first) {
		t.Fatal("order changed between two requests in the same phase")
	}
	setPhase(t, srv, model.PhaseVoting)
	if slices.Equal(bookIDs(t, c, url), first) {
		t.Fatal("order did not change with the phase")
	}
}
