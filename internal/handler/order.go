package handler

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"

	"github.com/omar/bookclub/internal/model"
)

// shuffle orders books randomly but stably for one member in one phase, so
// list position does not bias votes and the list does not jump on reload.
// Each book's key depends only on its own id, so new books do not reorder
// the others.
func shuffle(books []model.Book, pid, phaseChangeID int) {
	key := func(b model.Book) uint64 {
		h := sha256.Sum256(fmt.Appendf(nil, "%d:%d:%d", pid, phaseChangeID, b.ID))
		return binary.BigEndian.Uint64(h[:8])
	}
	slices.SortStableFunc(books, func(a, b model.Book) int {
		ka, kb := key(a), key(b)
		switch {
		case ka < kb:
			return -1
		case ka > kb:
			return 1
		}
		return a.ID - b.ID
	})
}

// votingOrder shuffles the nominations and pins the member's own one first.
func votingOrder(books []model.Book, pid, phaseChangeID int) {
	shuffle(books, pid, phaseChangeID)
	if i := slices.IndexFunc(books, func(b model.Book) bool {
		return b.NominatedBy != nil && *b.NominatedBy == pid
	}); i > 0 {
		own := books[i]
		copy(books[1:i+1], books[:i])
		books[0] = own
	}
}
