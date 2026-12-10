package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Event is an entry of the calendar. For an event with a time StartAt and EndAt
// are instants (RFC 3339, UTC); for an all-day event they are dates
// (YYYY-MM-DD) and EndAt is its last day.
type Event struct {
	ID       int64
	Title    string
	Notes    string
	Location string
	StartAt  string
	EndAt    string
	AllDay   bool
	Color    string
	// ReminderMinutes is how long before the event its reminder rings; nil when it has none.
	ReminderMinutes *int
	Visibility      string
	// CreatedBy is 0 once the creating user is gone.
	CreatedBy int64
	CreatedAt string
	UpdatedAt string
	Version   int
	Members   []int64
}

const eventColumns = `e.id, e.title, e.notes, e.location, e.start_at, e.end_at, e.all_day, e.color,
	e.reminder_minutes, e.visibility, COALESCE(e.created_by, 0), e.created_at, e.updated_at, e.version`

// eventVisible is true for the events a user may see. It takes the user id.
const eventVisible = `(e.visibility = 'all' OR EXISTS
	(SELECT 1 FROM event_members m WHERE m.event_id = e.id AND m.user_id = ?))`

func scanEvent(row interface{ Scan(dest ...any) error }) (*Event, error) {
	var e Event
	var reminder sql.NullInt64
	err := row.Scan(&e.ID, &e.Title, &e.Notes, &e.Location, &e.StartAt, &e.EndAt, &e.AllDay, &e.Color,
		&reminder, &e.Visibility, &e.CreatedBy, &e.CreatedAt, &e.UpdatedAt, &e.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan event: %w", err)
	}
	if reminder.Valid {
		minutes := int(reminder.Int64)
		e.ReminderMinutes = &minutes
	}
	return &e, nil
}

// Events returns the events the user may see that touch the days from fromDate
// to toDate, both inclusive. from and to are the instants at which that span of
// days begins and ends, to being exclusive. All-day events come first.
func (s *Store) Events(ctx context.Context, userID int64, from, to, fromDate, toDate string) ([]*Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+` FROM events e
		WHERE `+eventVisible+` AND (
			(e.all_day = 0 AND e.start_at < ? AND e.end_at > ?)
			OR (e.all_day = 1 AND e.start_at <= ? AND e.end_at >= ?))
		ORDER BY e.all_day DESC, e.start_at, e.id`, userID, to, from, toDate, fromDate)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	var events []*Event
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		events = append(events, e)
	}
	// One connection: the cursor is closed before anything else is asked.
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}

	ids := make([]int64, len(events))
	for i, e := range events {
		ids[i] = e.ID
		e.Members = []int64{}
	}
	members, err := memberIDs(ctx, s.db, "event_members", "event_id", ids)
	if err != nil {
		return nil, err
	}
	for _, e := range events {
		e.Members = members[e.ID]
	}
	return events, nil
}

// EventByID returns an event if the user may see it. One they may not see is
// not there for them.
func (s *Store) EventByID(ctx context.Context, id, userID int64) (*Event, error) {
	e, err := scanEvent(s.db.QueryRowContext(ctx,
		`SELECT `+eventColumns+` FROM events e WHERE e.id = ? AND `+eventVisible, id, userID))
	if err != nil {
		return nil, err
	}
	members, err := memberIDs(ctx, s.db, "event_members", "event_id", []int64{id})
	if err != nil {
		return nil, err
	}
	e.Members = members[id]
	return e, nil
}

// CreateEvent stores a new event with its members.
func (s *Store) CreateEvent(ctx context.Context, e *Event, memberIDs []int64) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := Now()
	var reminder any
	if e.ReminderMinutes != nil {
		reminder = *e.ReminderMinutes
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO events
		(title, notes, location, start_at, end_at, all_day, color, reminder_minutes, visibility, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Title, e.Notes, e.Location, e.StartAt, e.EndAt, e.AllDay, e.Color, reminder, e.Visibility,
		nullableID(e.CreatedBy), now, now)
	if err != nil {
		return fmt.Errorf("create event: %w", err)
	}
	if e.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	if err := setMembers(ctx, tx, "event_members", "event_id", e.ID, memberIDs); err != nil {
		return err
	}
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	e.CreatedAt, e.UpdatedAt, e.Version = now, now, 1
	return tx.Commit()
}

// EventChanges is what an update changes on an event. A nil pointer leaves the
// field as it is. Version, when given, must be the version the change is based on.
type EventChanges struct {
	Title    *string
	Notes    *string
	Location *string
	StartAt  *string
	EndAt    *string
	AllDay   *bool
	Color    *string
	// Visibility is "all" or "members".
	Visibility *string
	// Reminder is the new number of minutes; nil takes the reminder off.
	// It only counts when ReminderSet is true.
	Reminder    *int
	ReminderSet bool
	// Members replaces the whole list when given.
	Members *[]int64
	Version *int
}

// UpdateEvent changes an event and bumps its version.
func (s *Store) UpdateEvent(ctx context.Context, id int64, ch EventChanges) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version int
	err = tx.QueryRowContext(ctx, `SELECT version FROM events WHERE id = ?`, id).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("event %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("read event %d: %w", id, err)
	}
	if ch.Version != nil && *ch.Version != version {
		return ErrStale
	}

	var sets []string
	var args []any
	set := func(column string, value *string) {
		if value != nil {
			sets = append(sets, column+` = ?`)
			args = append(args, *value)
		}
	}
	set("title", ch.Title)
	set("notes", ch.Notes)
	set("location", ch.Location)
	set("start_at", ch.StartAt)
	set("end_at", ch.EndAt)
	if ch.AllDay != nil {
		sets = append(sets, `all_day = ?`)
		args = append(args, *ch.AllDay)
	}
	set("color", ch.Color)
	set("visibility", ch.Visibility)
	if ch.ReminderSet {
		sets = append(sets, `reminder_minutes = ?`)
		if ch.Reminder == nil {
			args = append(args, nil)
		} else {
			args = append(args, *ch.Reminder)
		}
	}
	if len(sets) > 0 {
		sets = append(sets, `updated_at = ?`, `version = version + 1`)
		args = append(args, Now(), id)
		if _, err := tx.ExecContext(ctx, `UPDATE events SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...); err != nil {
			return fmt.Errorf("update event: %w", err)
		}
	}
	if ch.Members != nil {
		if err := setMembers(ctx, tx, "event_members", "event_id", id, *ch.Members); err != nil {
			return err
		}
	}
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteEvent removes an event.
func (s *Store) DeleteEvent(ctx context.Context, id int64) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `DELETE FROM events WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete event: %w", err)
	}
	if err := touched(res, "event", id); err != nil {
		return err
	}
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}
