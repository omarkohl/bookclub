-- The language of a participant's emails; the UI sets it from its own choice.
ALTER TABLE participants ADD COLUMN language TEXT NOT NULL DEFAULT 'en' CHECK (language IN ('en', 'de'));
