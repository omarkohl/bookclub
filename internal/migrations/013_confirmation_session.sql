-- Migration 013: the session that asked to change the address. It stays
-- logged in when the address is confirmed; all others end.
ALTER TABLE email_confirmations ADD COLUMN session_hash TEXT NOT NULL DEFAULT '';
