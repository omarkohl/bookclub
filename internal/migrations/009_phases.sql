-- Migration 009: three phases (nominating, voting, revealed) replace
-- voting_state (open, revealed). Every phase change is recorded; its id
-- seeds per-round things such as the order of the voting list.
ALTER TABLE settings ADD COLUMN phase TEXT NOT NULL DEFAULT 'nominating'
    CHECK(phase IN ('nominating', 'voting', 'revealed'));
UPDATE settings SET phase = CASE voting_state WHEN 'revealed' THEN 'revealed' ELSE 'nominating' END;
ALTER TABLE settings DROP COLUMN voting_state;

CREATE TABLE IF NOT EXISTS phase_changes (
    id INTEGER PRIMARY KEY,
    phase TEXT NOT NULL,
    changed_at INTEGER NOT NULL
);
INSERT INTO phase_changes (phase, changed_at) SELECT phase, CAST(strftime('%s', 'now') AS INTEGER) FROM settings WHERE id = 1;
