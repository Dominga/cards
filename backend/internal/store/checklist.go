package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Labels returns the labels of a board in their order.
func (s *Store) Labels(ctx context.Context, boardID int64) ([]*Label, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, board_id, name, color FROM labels WHERE board_id = ?
		ORDER BY position, id`, boardID)
	if err != nil {
		return nil, fmt.Errorf("list labels: %w", err)
	}
	defer rows.Close()

	var labels []*Label
	for rows.Next() {
		var l Label
		if err := rows.Scan(&l.ID, &l.BoardID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		labels = append(labels, &l)
	}
	return labels, rows.Err()
}

// LabelByID returns a label whoever asks: the caller checks the right to see
// its board.
func (s *Store) LabelByID(ctx context.Context, id int64) (*Label, error) {
	var l Label
	err := s.db.QueryRowContext(ctx, `SELECT id, board_id, name, color FROM labels WHERE id = ?`, id).
		Scan(&l.ID, &l.BoardID, &l.Name, &l.Color)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read label %d: %w", id, err)
	}
	return &l, nil
}

// CreateLabel adds a label at the end of the labels of the board.
func (s *Store) CreateLabel(ctx context.Context, l *Label) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	position, err := endPosition(ctx, tx, labelSeq, l.BoardID)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO labels (board_id, name, color, position) VALUES (?, ?, ?, ?)`,
		l.BoardID, l.Name, l.Color, position)
	if err != nil {
		return fmt.Errorf("create label: %w", err)
	}
	if l.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	l.Position = position
	return tx.Commit()
}

// UpdateLabel renames or recolors a label. The name of a label is a category
// of its cards in a calendar client.
func (s *Store) UpdateLabel(ctx context.Context, l *Label) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `UPDATE labels SET name = ?, color = ? WHERE id = ?`, l.Name, l.Color, l.ID)
	if err != nil {
		return fmt.Errorf("update label: %w", err)
	}
	if err := touched(res, "label", l.ID); err != nil {
		return err
	}
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteLabel removes a label from its board and from every card.
func (s *Store) DeleteLabel(ctx context.Context, id int64) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `DELETE FROM labels WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete label: %w", err)
	}
	if err := touched(res, "label", id); err != nil {
		return err
	}
	// The labels go off the cards in every calendar client.
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

const itemColumns = `id, card_id, text, position, COALESCE(done_at, '')`

// Checklist returns the checklist of a card in its order.
func (s *Store) Checklist(ctx context.Context, cardID int64) ([]ChecklistItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+itemColumns+` FROM checklist_items WHERE card_id = ?`+checklistSeq.order(), cardID)
	if err != nil {
		return nil, fmt.Errorf("list checklist: %w", err)
	}
	defer rows.Close()

	var items []ChecklistItem
	for rows.Next() {
		var it ChecklistItem
		if err := rows.Scan(&it.ID, &it.CardID, &it.Text, &it.Position, &it.DoneAt); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// ChecklistItemByID returns one item of a checklist whoever asks: the caller
// checks the right to see its card.
func (s *Store) ChecklistItemByID(ctx context.Context, id int64) (*ChecklistItem, error) {
	var it ChecklistItem
	err := s.db.QueryRowContext(ctx, `SELECT `+itemColumns+` FROM checklist_items WHERE id = ?`, id).
		Scan(&it.ID, &it.CardID, &it.Text, &it.Position, &it.DoneAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("checklist item %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("read checklist item %d: %w", id, err)
	}
	return &it, nil
}

// AddChecklistItem appends an item to the checklist of a card.
func (s *Store) AddChecklistItem(ctx context.Context, cardID int64, text string) (*ChecklistItem, error) {
	tx, err := s.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	position, err := endPosition(ctx, tx, checklistSeq, cardID)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO checklist_items (card_id, text, position) VALUES (?, ?, ?)`, cardID, text, position)
	if err != nil {
		return nil, fmt.Errorf("add checklist item: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	if err := touchCard(ctx, tx, cardID); err != nil {
		return nil, err
	}
	return &ChecklistItem{ID: id, CardID: cardID, Text: text, Position: position}, tx.Commit()
}

// UpdateChecklistItem changes the text of an item and ticks or unticks it.
func (s *Store) UpdateChecklistItem(ctx context.Context, id int64, text *string, checked *bool) (*ChecklistItem, error) {
	tx, err := s.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	item, err := s.checklistItem(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if text != nil {
		item.Text = *text
	}
	if checked != nil {
		item.DoneAt = ""
		if *checked {
			item.DoneAt = Now()
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE checklist_items SET text = ?, done_at = NULLIF(?, '') WHERE id = ?`,
		item.Text, item.DoneAt, id); err != nil {
		return nil, fmt.Errorf("update checklist item: %w", err)
	}
	if err := touchCard(ctx, tx, item.CardID); err != nil {
		return nil, err
	}
	return item, tx.Commit()
}

// DeleteChecklistItem removes an item.
func (s *Store) DeleteChecklistItem(ctx context.Context, id int64) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	item, err := s.checklistItem(ctx, tx, id)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM checklist_items WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete checklist item: %w", err)
	}
	if err := touchCard(ctx, tx, item.CardID); err != nil {
		return err
	}
	return tx.Commit()
}

// checklistItem reads one item inside a transaction.
func (s *Store) checklistItem(ctx context.Context, tx *sql.Tx, id int64) (*ChecklistItem, error) {
	var it ChecklistItem
	err := tx.QueryRowContext(ctx, `SELECT `+itemColumns+` FROM checklist_items WHERE id = ?`, id).
		Scan(&it.ID, &it.CardID, &it.Text, &it.Position, &it.DoneAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("checklist item %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("read checklist item %d: %w", id, err)
	}
	return &it, nil
}

// touchCard marks the card of a changed checklist as updated.
func touchCard(ctx context.Context, tx *sql.Tx, cardID int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE cards SET updated_at = ?, version = version + 1 WHERE id = ?`, Now(), cardID); err != nil {
		return fmt.Errorf("touch card: %w", err)
	}
	return nil
}
