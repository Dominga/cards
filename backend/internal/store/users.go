package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// DefaultLocale is assigned to new accounts.
const DefaultLocale = "ru"

// Reminder scopes: every visible card, or only the cards the user is a member of.
const (
	ScopeAll  = "all"
	ScopeMine = "mine"
)

// ErrConflict is returned when a unique value already exists.
var ErrConflict = errors.New("already exists")

// User is an account. The password hash is unexported, so a User can never be
// marshalled or logged with it.
type User struct {
	ID             int64
	Username       string
	DisplayName    string
	IsAdmin        bool
	Locale         string
	RemindersScope string
	// TimeZone is the zone of the account as the tz database names it; empty
	// until the user picks one.
	TimeZone  string
	CreatedAt string
	// DisabledAt is empty while the account is active.
	DisabledAt string

	passwordHash string
}

// PasswordHash returns the stored Argon2id hash. It is for verification only.
func (u *User) PasswordHash() string { return u.passwordHash }

// Active reports whether the account may sign in.
func (u *User) Active() bool { return u.DisabledAt == "" }

const userColumns = `id, username, display_name, is_admin, locale, reminders_scope, time_zone, created_at,
	COALESCE(disabled_at, ''), password_hash`

func scanUser(row interface{ Scan(dest ...any) error }) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.IsAdmin, &u.Locale, &u.RemindersScope,
		&u.TimeZone, &u.CreatedAt, &u.DisabledAt, &u.passwordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan user: %w", err)
	}
	return &u, nil
}

// isUniqueViolation reports the SQLite error raised by a UNIQUE or PRIMARY KEY constraint.
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// CreateUser stores a new user with the given password hash and fills in its id and creation time.
func (s *Store) CreateUser(ctx context.Context, u *User, passwordHash string) error {
	if u.Locale == "" {
		u.Locale = DefaultLocale
	}
	if u.RemindersScope == "" {
		u.RemindersScope = ScopeAll
	}
	u.CreatedAt = Now()
	res, err := s.db.ExecContext(ctx, `INSERT INTO users
		(username, display_name, password_hash, is_admin, locale, reminders_scope, time_zone, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		u.Username, u.DisplayName, passwordHash, u.IsAdmin, u.Locale, u.RemindersScope, u.TimeZone, u.CreatedAt)
	if isUniqueViolation(err) {
		return ErrConflict
	}
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	u.ID, err = res.LastInsertId()
	return err
}

// UserByID returns the user with the given id.
func (s *Store) UserByID(ctx context.Context, id int64) (*User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id))
}

// UserByUsername returns the user with the given (case-insensitive) name.
func (s *Store) UserByUsername(ctx context.Context, username string) (*User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE username = ?`, username))
}

// Users returns every user ordered by display name.
func (s *Store) Users(ctx context.Context) ([]*User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+userColumns+` FROM users ORDER BY display_name COLLATE NOCASE, username`)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	var users []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// UpdateUser saves the profile fields, the admin flag and the disabled state of a user.
func (s *Store) UpdateUser(ctx context.Context, u *User) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `UPDATE users SET
		display_name = ?, is_admin = ?, locale = ?, reminders_scope = ?, time_zone = ?, disabled_at = NULLIF(?, '')
		WHERE id = ?`,
		u.DisplayName, u.IsAdmin, u.Locale, u.RemindersScope, u.TimeZone, u.DisabledAt, u.ID)
	if err != nil {
		return fmt.Errorf("update user: %w", err)
	}
	if err := touched(res, "user", u.ID); err != nil {
		return err
	}
	// Which cards are the tasks of the user in a calendar client may have changed,
	// and in which zone their times are told.
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// SetPassword replaces the password hash of a user and ends their sessions,
// except the one named in keepSessionID (empty keeps none).
func (s *Store) SetPassword(ctx context.Context, userID int64, passwordHash, keepSessionID string) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, userID); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND id <> ?`, userID, keepSessionID); err != nil {
		return fmt.Errorf("delete sessions: %w", err)
	}
	return tx.Commit()
}

// DeleteUser removes a user for good.
//
// A private board, card or event loses its members as users go. One that would
// be left without a single member becomes visible to the whole family instead
// of disappearing for everybody.
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	tx, err := s.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	private := []struct{ table, members, column string }{
		{"boards", "board_members", "board_id"},
		{"cards", "card_members", "card_id"},
		{"events", "event_members", "event_id"},
	}
	for _, p := range private {
		if _, err := tx.ExecContext(ctx, `UPDATE `+p.table+` SET visibility = 'all'
			WHERE visibility = 'members' AND NOT EXISTS
			(SELECT 1 FROM `+p.members+` m WHERE m.`+p.column+` = `+p.table+`.id AND m.user_id <> ?)`, id); err != nil {
			return fmt.Errorf("open what only %d could see: %w", id, err)
		}
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	if err := touched(res, "user", id); err != nil {
		return err
	}
	// What each remaining user sees has changed.
	if err := TouchSync(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// CountAdmins returns the number of active admins.
func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE is_admin = 1 AND disabled_at IS NULL`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count admins: %w", err)
	}
	return n, nil
}

// touched turns "no row changed" into ErrNotFound. what and id only build the error message.
func touched(res sql.Result, what string, id int64) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%s %d: %w", what, id, ErrNotFound)
	}
	return nil
}
