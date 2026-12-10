// Package store is the SQLite persistence layer: schema migrations and typed queries.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	// The pure Go driver keeps the binary free of cgo.
	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Store wraps the SQLite database.
//
// It keeps a single connection: the whole application is one process with a
// handful of users, and one connection makes every transaction serial and
// free of "database is locked" errors. Queries must therefore never run
// inside an open Rows cursor; read the rows into a slice first.
type Store struct {
	db *sql.DB
}

// Open opens (creating when needed) the database at path and applies pending
// migrations. The special path ":memory:" gives a private in-memory database.
func Open(ctx context.Context, path string) (*Store, error) {
	// The pragmas are applied to every connection the pool opens, the private
	// in-memory database of the tests included: without foreign keys nothing
	// would be deleted together with what it belongs to.
	pragma := url.Values{}
	for _, setting := range []string{"busy_timeout(5000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(NORMAL)"} {
		pragma.Add("_pragma", setting)
	}
	dsn := "file::memory:?" + pragma.Encode()
	if path != ":memory:" {
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, fmt.Errorf("resolve database path: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, fmt.Errorf("create data directory: %w", err)
		}
		dsn = (&url.URL{Scheme: "file", Path: abs, RawQuery: pragma.Encode()}).String()
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	s := &Store{db: db}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("reach database: %w", err)
	}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close releases the database connection.
func (s *Store) Close() error { return s.db.Close() }

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// Begin starts a transaction. Every write that touches more than one statement
// goes through one, so partial updates are impossible.
func (s *Store) Begin(ctx context.Context) (*sql.Tx, error) { return s.db.BeginTx(ctx, nil) }

// Now returns the current time in the storage format.
func Now() string { return FormatTime(time.Now()) }

// FormatTime formats t as the stored timestamp: RFC 3339 UTC with second resolution.
func FormatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// ParseTime parses a stored timestamp.
func ParseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }

// syncSeqKey is the kv entry holding the change counter behind the CalDAV ctag.
const syncSeqKey = "sync_seq"

// TouchSync bumps the change counter. Call it in the transaction that changes
// anything a CalDAV client can see.
func TouchSync(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO kv (key, value) VALUES (?, '1')
		ON CONFLICT (key) DO UPDATE SET value = CAST(CAST(value AS INTEGER) + 1 AS TEXT)`, syncSeqKey)
	if err != nil {
		return fmt.Errorf("bump sync sequence: %w", err)
	}
	return nil
}

// SyncSeq returns the current change counter; it starts at 0.
func (s *Store) SyncSeq(ctx context.Context) (int64, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM kv WHERE key = ?`, syncSeqKey).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read sync sequence: %w", err)
	}
	var n int64
	_, err = fmt.Sscanf(value, "%d", &n)
	return n, err
}

// GetKV returns a kv value, or false when the key is not set.
func (s *Store) GetKV(ctx context.Context, key string) (string, bool, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM kv WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", key, err)
	}
	return value, true, nil
}

// SetKV stores a kv value.
func (s *Store) SetKV(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO kv (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("write %s: %w", key, err)
	}
	return nil
}
