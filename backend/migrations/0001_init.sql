-- Cards initial schema.
-- Timestamps are RFC 3339 UTC strings, dates are YYYY-MM-DD, card times are HH:MM.

CREATE TABLE users (
    id             INTEGER PRIMARY KEY,
    username       TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    display_name   TEXT    NOT NULL DEFAULT '',
    password_hash  TEXT    NOT NULL,
    is_admin       INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1)),
    locale         TEXT    NOT NULL DEFAULT 'ru',
    reminders_scope TEXT   NOT NULL DEFAULT 'all' CHECK (reminders_scope IN ('all', 'mine')),
    created_at     TEXT    NOT NULL,
    disabled_at    TEXT
);

-- id is the SHA-256 of the session token stored in the cookie; the token itself is never persisted.
CREATE TABLE sessions (
    id           TEXT PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    csrf         TEXT    NOT NULL,
    created_at   TEXT    NOT NULL,
    expires_at   TEXT    NOT NULL
);
CREATE INDEX sessions_user ON sessions (user_id);

CREATE TABLE boards (
    id          INTEGER PRIMARY KEY,
    name        TEXT    NOT NULL,
    description TEXT    NOT NULL DEFAULT '',
    visibility  TEXT    NOT NULL DEFAULT 'all' CHECK (visibility IN ('all', 'members')),
    position    REAL    NOT NULL,
    created_by  INTEGER REFERENCES users (id) ON DELETE SET NULL,
    created_at  TEXT    NOT NULL,
    archived_at TEXT
);
CREATE INDEX boards_position ON boards (position);

CREATE TABLE board_members (
    board_id INTEGER NOT NULL REFERENCES boards (id) ON DELETE CASCADE,
    user_id  INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (board_id, user_id)
);

CREATE TABLE lists (
    id         INTEGER PRIMARY KEY,
    board_id   INTEGER NOT NULL REFERENCES boards (id) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    position   REAL    NOT NULL,
    created_at TEXT    NOT NULL
);
CREATE INDEX lists_board ON lists (board_id, position);

CREATE TABLE labels (
    id       INTEGER PRIMARY KEY,
    board_id INTEGER NOT NULL REFERENCES boards (id) ON DELETE CASCADE,
    name     TEXT    NOT NULL DEFAULT '',
    color    TEXT    NOT NULL,
    position REAL    NOT NULL
);
CREATE INDEX labels_board ON labels (board_id);

CREATE TABLE cards (
    id          INTEGER PRIMARY KEY,
    board_id    INTEGER NOT NULL REFERENCES boards (id) ON DELETE CASCADE,
    list_id     INTEGER NOT NULL REFERENCES lists (id) ON DELETE CASCADE,
    title       TEXT    NOT NULL,
    description TEXT    NOT NULL DEFAULT '',
    position    REAL    NOT NULL,
    visibility  TEXT    NOT NULL DEFAULT 'all' CHECK (visibility IN ('all', 'members')),
    start_date  TEXT,
    start_time  TEXT,
    due_date    TEXT,
    due_time    TEXT,
    -- RRULE without DTSTART, e.g. FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE. NULL when the card does not repeat.
    recurrence  TEXT,
    done_at     TEXT,
    prev_list_id INTEGER REFERENCES lists (id) ON DELETE SET NULL,
    created_by  INTEGER REFERENCES users (id) ON DELETE SET NULL,
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    version     INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX cards_board ON cards (board_id);
CREATE INDEX cards_list ON cards (list_id, position);
CREATE INDEX cards_due ON cards (due_date);

CREATE TABLE card_labels (
    card_id  INTEGER NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
    label_id INTEGER NOT NULL REFERENCES labels (id) ON DELETE CASCADE,
    PRIMARY KEY (card_id, label_id)
);

CREATE TABLE card_members (
    card_id INTEGER NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (card_id, user_id)
);

CREATE TABLE checklist_items (
    id        INTEGER PRIMARY KEY,
    card_id   INTEGER NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
    text      TEXT    NOT NULL,
    position  REAL    NOT NULL,
    done_at   TEXT
);
CREATE INDEX checklist_card ON checklist_items (card_id, position);

CREATE TABLE attachments (
    id          INTEGER PRIMARY KEY,
    card_id     INTEGER NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
    stored_name TEXT    NOT NULL,
    file_name   TEXT    NOT NULL,
    mime_type   TEXT    NOT NULL,
    size        INTEGER NOT NULL,
    created_by  INTEGER REFERENCES users (id) ON DELETE SET NULL,
    created_at  TEXT    NOT NULL
);
CREATE INDEX attachments_card ON attachments (card_id);

CREATE TABLE events (
    id              INTEGER PRIMARY KEY,
    title           TEXT    NOT NULL,
    notes           TEXT    NOT NULL DEFAULT '',
    location        TEXT    NOT NULL DEFAULT '',
    -- For timed events both are RFC 3339 UTC instants; for all-day events both are dates
    -- (YYYY-MM-DD) and end_at is the last day included.
    start_at        TEXT    NOT NULL,
    end_at          TEXT    NOT NULL,
    all_day         INTEGER NOT NULL DEFAULT 0 CHECK (all_day IN (0, 1)),
    color           TEXT    NOT NULL DEFAULT '',
    reminder_minutes INTEGER,
    visibility      TEXT    NOT NULL DEFAULT 'all' CHECK (visibility IN ('all', 'members')),
    created_by      INTEGER REFERENCES users (id) ON DELETE SET NULL,
    created_at      TEXT    NOT NULL,
    updated_at      TEXT    NOT NULL,
    version         INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX events_range ON events (start_at);

CREATE TABLE event_members (
    event_id INTEGER NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    user_id  INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (event_id, user_id)
);

-- Small key/value table: sync_seq is the change counter behind the CalDAV ctag.
CREATE TABLE kv (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
