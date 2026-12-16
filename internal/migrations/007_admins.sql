-- Migration 007: admins are participants; one-time setup links replace the admin URL secret.
ALTER TABLE participants ADD COLUMN is_admin BOOLEAN NOT NULL DEFAULT 0;

-- participant_id NULL = bootstrap link (create the first admin; valid while no admin exists).
-- participant_id set  = reset link for that participant (set a new password).
CREATE TABLE IF NOT EXISTS setup_tokens (
    token_hash TEXT PRIMARY KEY,
    participant_id INTEGER REFERENCES participants(id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL
);
