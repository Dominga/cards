package store

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Dominga/cards/migrations"
)

// openTest returns a store in a fresh temporary directory.
func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "data", "cards.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestOpenAppliesMigrations(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)

	// Every table of the schema exists and is empty on a fresh database.
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()

	want := []string{
		"attachments", "board_members", "boards", "calendar_settings", "card_labels", "card_members", "cards",
		"checklist_items", "event_members", "events", "kv", "labels", "lists", "schema_migrations",
		"sessions", "users",
	}
	if len(tables) != len(want) {
		t.Fatalf("got %d tables (%v), want %d", len(tables), tables, len(want))
	}
	for i := range want {
		if tables[i] != want[i] {
			t.Errorf("table %d = %q, want %q", i, tables[i], want[i])
		}
	}

	// Every embedded migration is recorded exactly once.
	names, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	var applied int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != len(names) {
		t.Errorf("applied migrations = %d, want %d", applied, len(names))
	}
}

func TestOpenUpgradesAnOlderDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cards.db")

	// A database as the first release left it: sessions without last_seen_at.
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := migrations.FS.ReadFile("0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, string(first)); err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, `CREATE TABLE schema_migrations (
		version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, applied_at)
		VALUES (1, '0001_init.sql', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, `INSERT INTO users (id, username, password_hash, created_at)
		VALUES (1, 'admin', 'hash', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, `INSERT INTO sessions (id, user_id, csrf, created_at, expires_at)
		VALUES ('session', 1, 'csrf', '2026-01-01T00:00:00Z', '2026-02-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	// A board with a card on it, from before cards could repeat.
	for _, query := range []string{
		`INSERT INTO boards (id, name, visibility, position, created_at) VALUES (1, 'Home', 'all', 65536, '2026-01-01T00:00:00Z')`,
		`INSERT INTO lists (id, board_id, name, position, created_at) VALUES (1, 1, 'To do', 65536, '2026-01-01T00:00:00Z')`,
		`INSERT INTO cards (id, board_id, list_id, title, position, created_at, updated_at)
			VALUES (1, 1, 1, 'Task', 65536, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
	} {
		if _, err := old.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	// Opening applies what is missing and keeps the data.
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open an older database: %v", err)
	}
	defer s.Close()

	// The session from before is still there and has the new column.
	sess, err := s.SessionByID(ctx, "session")
	if err != nil {
		t.Fatalf("session after the upgrade: %v", err)
	}
	if sess.LastSeenAt != "" || sess.User.Username != "admin" {
		t.Errorf("session after the upgrade = %+v (user %s)", sess, sess.User.Username)
	}
	card, err := s.CardByID(ctx, 1, 1)
	if err != nil || card.Title != "Task" || card.Recurrence != "" {
		t.Errorf("card after the upgrade = %+v (%v)", card, err)
	}
	// The card was not made from another one.
	var made int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM cards WHERE source_id IS NOT NULL`).Scan(&made); err != nil || made != 0 {
		t.Errorf("cards made from another one after the upgrade = %d (%v)", made, err)
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cards.db")

	first, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	if err := first.SetKV(ctx, "probe", "kept"); err != nil {
		t.Fatal(err)
	}
	first.Close()

	second, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer second.Close()

	// Opening again neither fails nor resets existing data.
	value, ok, err := second.GetKV(ctx, "probe")
	if err != nil || !ok || value != "kept" {
		t.Errorf("kv after reopen = (%q, %v, %v), want (\"kept\", true, nil)", value, ok, err)
	}
}

func TestOpenSetsPragmas(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)

	var journal string
	if err := s.db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journal); err != nil {
		t.Fatal(err)
	}
	if journal != "wal" {
		t.Errorf("journal_mode = %q, want wal", journal)
	}

	var foreignKeys int
	if err := s.db.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatal(err)
	}
	if foreignKeys != 1 {
		t.Errorf("foreign_keys = %d, want 1", foreignKeys)
	}
}

func TestSyncSeqCountsChanges(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)

	seq, err := s.SyncSeq(ctx)
	if err != nil || seq != 0 {
		t.Fatalf("initial sync seq = (%d, %v), want (0, nil)", seq, err)
	}

	for i := int64(1); i <= 3; i++ {
		tx, err := s.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := TouchSync(ctx, tx); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if seq, err := s.SyncSeq(ctx); err != nil || seq != i {
			t.Errorf("sync seq after change %d = (%d, %v), want (%d, nil)", i, seq, err, i)
		}
	}
}

func TestCalendarSettingsAreKeptPerUser(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	user := func(name string) *User {
		u := &User{Username: name}
		if err := s.CreateUser(ctx, u, "hash"); err != nil {
			t.Fatal(err)
		}
		return u
	}
	lex, masha := user("lex"), user("masha")
	const tasks, events = "/caldav/tasks/", "/caldav/events/"

	// Nothing was set, then a setting is kept for one calendar of one user,
	// and the next one takes the place of the one before.
	settings, err := s.CalendarSettings(ctx, lex.ID, tasks)
	if err != nil || len(settings) != 0 {
		t.Fatalf("settings of a new account = (%v, %v), want none", settings, err)
	}
	seq, err := s.SyncSeq(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, set := range []struct {
		user                  int64
		calendar, name, value string
	}{
		{lex.ID, tasks, "calendar-order", "1"},
		{lex.ID, tasks, "calendar-order", "2"},
		{lex.ID, events, "calendar-order", "3"},
		{masha.ID, tasks, "calendar-order", "7"},
	} {
		if err := s.SetCalendarSetting(ctx, set.user, set.calendar, set.name, set.value); err != nil {
			t.Fatalf("set %+v: %v", set, err)
		}
	}
	for _, want := range []struct {
		user            int64
		calendar, value string
	}{{lex.ID, tasks, "2"}, {lex.ID, events, "3"}, {masha.ID, tasks, "7"}} {
		settings, err := s.CalendarSettings(ctx, want.user, want.calendar)
		if err != nil || len(settings) != 1 || settings["calendar-order"] != want.value {
			t.Errorf("settings of user %d for %s = (%v, %v), want calendar-order %q",
				want.user, want.calendar, settings, err, want.value)
		}
	}
	// What a client set is not a change on the board.
	if after, err := s.SyncSeq(ctx); err != nil || after != seq {
		t.Errorf("sync seq = (%d, %v) after settings were set, want %d", after, err, seq)
	}

	// Taken away, it is gone for that one calendar; what was never there is no error.
	if err := s.DeleteCalendarSetting(ctx, lex.ID, tasks, "calendar-order"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCalendarSetting(ctx, lex.ID, tasks, "calendar-order"); err != nil {
		t.Fatal(err)
	}
	if settings, err := s.CalendarSettings(ctx, lex.ID, tasks); err != nil || len(settings) != 0 {
		t.Errorf("settings = (%v, %v) after they were taken away, want none", settings, err)
	}
	if settings, err := s.CalendarSettings(ctx, masha.ID, tasks); err != nil || settings["calendar-order"] != "7" {
		t.Errorf("settings of another user = (%v, %v), want calendar-order 7", settings, err)
	}
	// They go with the user.
	if err := s.DeleteUser(ctx, masha.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM calendar_settings`).Scan(&left); err != nil || left != 1 {
		t.Errorf("%d settings are left with a user gone (%v), want 1", left, err)
	}
}

func TestOpenRejectsBadPath(t *testing.T) {
	// A path under a regular file cannot become a directory.
	file := filepath.Join(t.TempDir(), "file")
	if err := writeFile(file); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(context.Background(), filepath.Join(file, "sub", "cards.db")); err == nil {
		t.Fatal("Open under a file succeeded, want an error")
	}
}

// writeFile creates an empty file at path.
func writeFile(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	return f.Close()
}
