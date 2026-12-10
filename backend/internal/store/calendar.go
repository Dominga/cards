package store

import (
	"context"
	"fmt"
)

// CalendarSettings returns what a calendar application set for a calendar of a
// user, by the name of the property. Nothing was set when the map is empty.
func (s *Store) CalendarSettings(ctx context.Context, userID int64, calendar string) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT name, value FROM calendar_settings WHERE user_id = ? AND calendar = ?`, userID, calendar)
	if err != nil {
		return nil, fmt.Errorf("read calendar settings of user %d: %w", userID, err)
	}
	defer rows.Close()
	settings := map[string]string{}
	for rows.Next() {
		var name, value string
		if err := rows.Scan(&name, &value); err != nil {
			return nil, fmt.Errorf("read calendar settings of user %d: %w", userID, err)
		}
		settings[name] = value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read calendar settings of user %d: %w", userID, err)
	}
	return settings, nil
}

// SetCalendarSetting keeps what a calendar application set for a calendar of a
// user, in place of what it set before.
func (s *Store) SetCalendarSetting(ctx context.Context, userID int64, calendar, name, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO calendar_settings (user_id, calendar, name, value) VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id, calendar, name) DO UPDATE SET value = excluded.value`, userID, calendar, name, value)
	if err != nil {
		return fmt.Errorf("write calendar setting %s of user %d: %w", name, userID, err)
	}
	return nil
}

// DeleteCalendarSetting takes what a calendar application set for a calendar
// of a user away. What was never there is no error.
func (s *Store) DeleteCalendarSetting(ctx context.Context, userID int64, calendar, name string) error {
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM calendar_settings WHERE user_id = ? AND calendar = ? AND name = ?`, userID, calendar, name); err != nil {
		return fmt.Errorf("delete calendar setting %s of user %d: %w", name, userID, err)
	}
	return nil
}
