package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Attachment is a file kept on a card.
type Attachment struct {
	ID     int64
	CardID int64
	// StoredName is the name of the file on disk; FileName is what it was called by the user.
	StoredName string
	FileName   string
	MimeType   string
	Size       int64
	// CreatedBy is 0 once the uploading user is gone.
	CreatedBy int64
	CreatedAt string
}

const attachmentColumns = `id, card_id, stored_name, file_name, mime_type, size, COALESCE(created_by, 0), created_at`

func scanAttachment(row interface{ Scan(dest ...any) error }) (*Attachment, error) {
	var a Attachment
	err := row.Scan(&a.ID, &a.CardID, &a.StoredName, &a.FileName, &a.MimeType, &a.Size, &a.CreatedBy, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan attachment: %w", err)
	}
	return &a, nil
}

// Attachments returns the files on a card, the oldest first.
func (s *Store) Attachments(ctx context.Context, cardID int64) ([]*Attachment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+attachmentColumns+` FROM attachments WHERE card_id = ?
		ORDER BY created_at, id`, cardID)
	if err != nil {
		return nil, fmt.Errorf("list attachments: %w", err)
	}
	defer rows.Close()

	var list []*Attachment
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// AttachmentByID returns one file whoever asks: the caller checks the right to
// see its card.
func (s *Store) AttachmentByID(ctx context.Context, id int64) (*Attachment, error) {
	return scanAttachment(s.db.QueryRowContext(ctx, `SELECT `+attachmentColumns+` FROM attachments WHERE id = ?`, id))
}

// AddAttachment notes a stored file on a card. The card counts as changed.
func (s *Store) AddAttachment(ctx context.Context, a *Attachment) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := Now()
	res, err := tx.ExecContext(ctx, `INSERT INTO attachments (card_id, stored_name, file_name, mime_type, size, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		a.CardID, a.StoredName, a.FileName, a.MimeType, a.Size, nullableID(a.CreatedBy), now)
	if err != nil {
		return fmt.Errorf("add attachment: %w", err)
	}
	if a.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	if err := touchCard(ctx, tx, a.CardID); err != nil {
		return err
	}
	a.CreatedAt = now
	return tx.Commit()
}

// DeleteAttachment forgets a file on a card. The file on disk is the caller's
// to remove.
func (s *Store) DeleteAttachment(ctx context.Context, id int64) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var cardID int64
	err = tx.QueryRowContext(ctx, `SELECT card_id FROM attachments WHERE id = ?`, id).Scan(&cardID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("attachment %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("read attachment %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete attachment: %w", err)
	}
	if err := touchCard(ctx, tx, cardID); err != nil {
		return err
	}
	return tx.Commit()
}

// storedFiles lists the names of the files stored for the attachments a query
// selects, in the column stored_name. Whoever deletes cards asks for them
// first: the rows go with the cards, the files do not.
func storedFiles(ctx context.Context, q queryer, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list stored files: %w", err)
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}
