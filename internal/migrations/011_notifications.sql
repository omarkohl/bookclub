-- Migration 011: reminder emails.
-- Only phase changes made by the app send emails, not the initial row.
ALTER TABLE phase_changes ADD COLUMN notify INTEGER NOT NULL DEFAULT 0;

-- One row per email (kind) per participant per phase change. sent_at is
-- NULL until sending worked; attempts limits retries.
CREATE TABLE IF NOT EXISTS notifications_sent (
    phase_change_id INTEGER NOT NULL REFERENCES phase_changes(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    participant_id INTEGER NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
    attempts INTEGER NOT NULL DEFAULT 0,
    sent_at INTEGER,
    PRIMARY KEY (phase_change_id, kind, participant_id)
);

-- Per-participant choices; a missing row means the default of the kind.
CREATE TABLE IF NOT EXISTS notification_prefs (
    participant_id INTEGER NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    enabled INTEGER NOT NULL,
    PRIMARY KEY (participant_id, kind)
);

-- Server secrets, e.g. the key that signs unsubscribe links.
CREATE TABLE IF NOT EXISTS app_secrets (
    name TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
INSERT OR IGNORE INTO app_secrets (name, value) VALUES ('unsubscribe', lower(hex(randomblob(32))));
