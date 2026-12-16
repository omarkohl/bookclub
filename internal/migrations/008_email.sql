-- Migration 008: optional email addresses (confirmed only) and magic link login.
-- Addresses are stored trimmed and lower-case; unique across participants.
ALTER TABLE participants ADD COLUMN email TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS idx_participants_email ON participants(email) WHERE email IS NOT NULL;

-- Pending address changes; the address becomes active when the link is opened.
CREATE TABLE IF NOT EXISTS email_confirmations (
    token_hash TEXT PRIMARY KEY,
    participant_id INTEGER NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
    email TEXT NOT NULL,
    expires_at INTEGER NOT NULL
);

-- Magic link login requests. binding_hash identifies the browser that asked;
-- code_hash is set when the link is opened in another browser.
-- Rows are kept (used = 1) for an hour so that rate limits can count them.
CREATE TABLE IF NOT EXISTS login_requests (
    id INTEGER PRIMARY KEY,
    participant_id INTEGER NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    binding_hash TEXT NOT NULL,
    code_hash TEXT,
    attempts INTEGER NOT NULL DEFAULT 0,
    used INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_login_requests_participant ON login_requests(participant_id, created_at);
CREATE INDEX IF NOT EXISTS idx_login_requests_binding ON login_requests(binding_hash);
