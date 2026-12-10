-- A card made for the next time a repeating card is due remembers the card it
-- was made from, so that reopening that card takes the copy away again.
ALTER TABLE cards ADD COLUMN source_id INTEGER REFERENCES cards (id) ON DELETE SET NULL;
CREATE INDEX cards_source ON cards (source_id);
