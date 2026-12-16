-- Migration 006: optional passwords replace the unused PIN columns.
ALTER TABLE participants RENAME COLUMN pin_hash TO password_hash;
ALTER TABLE settings DROP COLUMN pins_enabled;
ALTER TABLE settings DROP COLUMN admin_pin_hash;
ALTER TABLE settings ADD COLUMN require_login_method BOOLEAN NOT NULL DEFAULT 0;
