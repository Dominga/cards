-- The time zone of an account, as the tz database names it (Europe/Moscow):
-- the server counts the days of the user in it, and a calendar client gets
-- the times of the cards of the user in it. Empty until the user picks one.
ALTER TABLE users ADD COLUMN time_zone TEXT NOT NULL DEFAULT '';
