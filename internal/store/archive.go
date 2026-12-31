package store

import (
	"database/sql"
	"fmt"
	"math"
	"time"

	"github.com/omar/bookclub/internal/model"
)

// reminderGap is the minimum time between the first and the second reminder
// to rate a book.
const reminderGap = 7 * 24 * time.Hour

// ArchiveStore holds the books the club has read and their ratings.
type ArchiveStore struct {
	db *sql.DB
}

func NewArchiveStore(db *sql.DB) *ArchiveStore {
	return &ArchiveStore{db: db}
}

// Archive marks a book as read and removes its nominator. Its votes become
// history, which frees the credits. It returns sql.ErrNoRows if there is no such book outside the archive.
func (s *ArchiveStore) Archive(bookID int, now time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.Exec(
		`UPDATE books SET status = 'backlog', nominated_by = NULL, archived_at = ?
		 WHERE id = ? AND archived_at IS NULL`, now.Unix(), bookID)
	if err != nil {
		return fmt.Errorf("archive book %d: %w", bookID, err)
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.Exec(
		`INSERT INTO archived_votes (participant_id, book_id, credits)
		 SELECT participant_id, book_id, credits FROM votes WHERE book_id = ?`, bookID); err != nil {
		return fmt.Errorf("keep votes of book %d: %w", bookID, err)
	}
	if _, err := tx.Exec("DELETE FROM votes WHERE book_id = ?", bookID); err != nil {
		return fmt.Errorf("delete votes for book %d: %w", bookID, err)
	}
	return tx.Commit()
}

// List returns the archive as the participant may see it, latest first. The
// ratings of others are only read for books the participant has rated.
func (s *ArchiveStore) List(participantID int) ([]model.ArchivedBook, error) {
	rows, err := s.db.Query(
		`SELECT ` + bookColumns + ` FROM books
		 WHERE archived_at IS NOT NULL ORDER BY archived_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list archive: %w", err)
	}
	defer func() { _ = rows.Close() }()

	books := []model.ArchivedBook{}
	index := map[int]int{}
	for rows.Next() {
		b := model.ArchivedBook{Ratings: []model.Rating{}, Votes: []model.VoteDetail{}}
		if err := rows.Scan(&b.ID, &b.Title, &b.Authors, &b.Description, &b.Link,
			&b.NominatedBy, &b.Status, &b.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan archived book: %w", err)
		}
		index[b.ID] = len(books)
		books = append(books, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list archive: %w", err)
	}

	if err := s.addVotes(books, index); err != nil {
		return nil, err
	}

	// The join with "own" is what enforces "rate first, then see".
	ratings, err := s.db.Query(
		`SELECT r.book_id, r.participant_id, p.name, r.stars, r.review
		 FROM ratings own
		 JOIN ratings r ON r.book_id = own.book_id
		 JOIN participants p ON p.id = r.participant_id
		 WHERE own.participant_id = ?
		 ORDER BY p.name`, participantID)
	if err != nil {
		return nil, fmt.Errorf("list ratings: %w", err)
	}
	defer func() { _ = ratings.Close() }()

	for ratings.Next() {
		var bookID, pid int
		var r model.Rating
		if err := ratings.Scan(&bookID, &pid, &r.Name, &r.Stars, &r.Review); err != nil {
			return nil, fmt.Errorf("scan rating: %w", err)
		}
		i, ok := index[bookID]
		if !ok {
			continue
		}
		if pid == participantID {
			r.Name = ""
			books[i].MyRating = &r
		} else {
			books[i].Ratings = append(books[i].Ratings, r)
		}
	}
	return books, ratings.Err()
}

// addVotes fills in the vote history; index maps book IDs to books.
func (s *ArchiveStore) addVotes(books []model.ArchivedBook, index map[int]int) error {
	rows, err := s.db.Query(
		`SELECT v.book_id, p.name, v.credits
		 FROM archived_votes v JOIN participants p ON p.id = v.participant_id
		 ORDER BY v.credits DESC, p.name`)
	if err != nil {
		return fmt.Errorf("list archived votes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var bookID int
		var v model.VoteDetail
		if err := rows.Scan(&bookID, &v.ParticipantName, &v.Credits); err != nil {
			return fmt.Errorf("scan archived vote: %w", err)
		}
		if i, ok := index[bookID]; ok {
			books[i].Votes = append(books[i].Votes, v)
			books[i].Score += math.Sqrt(float64(v.Credits))
		}
	}
	return rows.Err()
}

// Rate creates or replaces a rating. It returns sql.ErrNoRows if the book is
// not archived.
func (s *ArchiveStore) Rate(participantID, bookID, stars int, review string) error {
	result, err := s.db.Exec(
		`INSERT INTO ratings (participant_id, book_id, stars, review)
		 SELECT ?, id, ?, ? FROM books WHERE id = ? AND archived_at IS NOT NULL
		 ON CONFLICT (participant_id, book_id)
		 DO UPDATE SET stars = excluded.stars, review = excluded.review`,
		participantID, stars, review, bookID)
	if err != nil {
		return fmt.Errorf("rate book %d: %w", bookID, err)
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteRating removes a rating and its review, if there is one.
func (s *ArchiveStore) DeleteRating(participantID, bookID int) error {
	if _, err := s.db.Exec("DELETE FROM ratings WHERE participant_id = ? AND book_id = ?",
		participantID, bookID); err != nil {
		return fmt.Errorf("delete rating of book %d: %w", bookID, err)
	}
	return nil
}

// TakeReminders returns the books to remind the participant of now, and counts
// them as shown. Each book is returned at most twice: at once, and again after
// reminderGap. Members who joined after a book was archived get no reminder.
func (s *ArchiveStore) TakeReminders(participantID int, now time.Time) ([]int, error) {
	// One statement, so that two tabs cannot both take the same reminder.
	rows, err := s.db.Query(
		`INSERT INTO rating_reminders (participant_id, book_id, shown, last_shown_at)
		 SELECT p.id, b.id, 1, ?
		 FROM books b JOIN participants p ON p.id = ?
		 WHERE b.archived_at >= CAST(strftime('%s', p.created_at) AS INTEGER)
		   AND NOT EXISTS (SELECT 1 FROM ratings r
		                   WHERE r.participant_id = p.id AND r.book_id = b.id)
		 ON CONFLICT (participant_id, book_id)
		 DO UPDATE SET shown = 2, last_shown_at = excluded.last_shown_at
		 WHERE shown < 2 AND excluded.last_shown_at - last_shown_at >= ?
		 RETURNING book_id`,
		now.Unix(), participantID, int64(reminderGap.Seconds()))
	if err != nil {
		return nil, fmt.Errorf("take reminders: %w", err)
	}
	defer func() { _ = rows.Close() }()

	ids := []int{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan reminder: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
