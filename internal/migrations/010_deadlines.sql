-- Migration 010: optional phase deadlines (Unix seconds, UTC) and the club
-- time zone (IANA name; NULL = the server default).
ALTER TABLE settings ADD COLUMN timezone TEXT;
ALTER TABLE settings ADD COLUMN nominating_deadline INTEGER;
ALTER TABLE settings ADD COLUMN voting_deadline INTEGER;
