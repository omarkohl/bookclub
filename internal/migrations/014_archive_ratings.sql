-- Migration 014: books that the club has read, with ratings and reviews.
-- An archived book keeps status 'backlog' (the status CHECK cannot change
-- without a rebuild of the table, which would delete votes); archived_at
-- marks it and queries show it as 'archived'.
ALTER TABLE books ADD COLUMN archived_at INTEGER;

CREATE TABLE ratings (
    participant_id INTEGER NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
    book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    stars INTEGER NOT NULL CHECK(stars BETWEEN 1 AND 10),
    review TEXT NOT NULL DEFAULT '' CHECK(length(review) <= 10000),
    PRIMARY KEY (participant_id, book_id)
);

-- How often a member saw the reminder to rate a book.
CREATE TABLE rating_reminders (
    participant_id INTEGER NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
    book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    shown INTEGER NOT NULL,
    last_shown_at INTEGER NOT NULL,
    PRIMARY KEY (participant_id, book_id)
);

-- The votes a book had when it was archived. A separate table, so that they
-- are history only and never count against anyone's credits.
CREATE TABLE archived_votes (
    participant_id INTEGER NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
    book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    credits INTEGER NOT NULL CHECK(credits > 0),
    PRIMARY KEY (participant_id, book_id)
);
