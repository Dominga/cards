-- A card that stands among the reminders of a calendar whatever day it has:
-- for a card without a due day, the only way there. Off for every card that is
-- among the reminders by its due day alone.
ALTER TABLE cards ADD COLUMN in_reminders INTEGER NOT NULL DEFAULT 0;
