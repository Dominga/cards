-- What a calendar application set for a calendar of one user, such as the
-- place of a list of reminders among the lists of that user. The app does not
-- read it: it is the client's own, and it goes with the user.
CREATE TABLE calendar_settings (
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    calendar TEXT NOT NULL,
    name     TEXT NOT NULL,
    value    TEXT NOT NULL,
    PRIMARY KEY (user_id, calendar, name)
);
