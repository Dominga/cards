-- Sessions remember when they were last prolonged, so an idle session can
-- be closed after its full lifetime without activity.
ALTER TABLE sessions ADD COLUMN last_seen_at TEXT NOT NULL DEFAULT '';
