// Package backup copies the database into files of its own, so that a broken
// file, a mistaken deletion or a bad upgrade costs a day at most.
package backup

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	// The pure Go driver keeps the binary free of cgo.
	_ "modernc.org/sqlite"
)

// Name is a backup file: the moment, in UTC, when it was made. A second copy
// made in the same second carries a number after it.
var Name = regexp.MustCompile(`^cards-(\d{8})-(\d{6})(?:-\d+)?\.db$`)

// stamp is the moment in the name of a backup.
const stamp = "20060102-150405"

// Result is what one run did.
type Result struct {
	// Written is the copy that was made.
	Written string
	// Removed are the copies that were too many to keep, oldest first.
	Removed []string
}

// Run copies the database at dbPath into dir and keeps the last keep copies
// there; the others go away, the oldest first. With zero or less, every copy
// stays. Files that are not backups are never touched.
func Run(ctx context.Context, dbPath, dir string, keep int) (Result, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return Result{}, fmt.Errorf("create backup directory: %w", err)
	}
	path, err := free(dir)
	if err != nil {
		return Result{}, err
	}
	if err := copyFile(ctx, dbPath, path); err != nil {
		return Result{}, err
	}
	// A copy that does not read is no copy: it goes before it is counted on.
	if err := check(ctx, path); err != nil {
		_ = os.Remove(path)
		return Result{}, fmt.Errorf("the copy does not read: %w", err)
	}
	removed, err := Prune(dir, keep)
	return Result{Written: path, Removed: removed}, err
}

// free is the name of the next copy in dir: the moment it is made, with a
// number after it when another copy was made in the same second.
func free(dir string) (string, error) {
	moment := time.Now().UTC().Format(stamp)
	for n := 1; ; n++ {
		name := fmt.Sprintf("cards-%s.db", moment)
		if n > 1 {
			name = fmt.Sprintf("cards-%s-%d.db", moment, n)
		}
		_, err := os.Stat(filepath.Join(dir, name))
		switch {
		case os.IsNotExist(err):
			return filepath.Join(dir, name), nil
		case err != nil:
			return "", err
		}
	}
}

// copyFile writes a consistent copy of the database to path while the server
// may keep writing to it: the database makes the copy itself, from one moment.
func copyFile(ctx context.Context, dbPath, path string) error {
	db, err := open(dbPath, true)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("copy the database: %w", err)
	}
	return nil
}

// check tells whether the copy reads: the database goes over its pages.
func check(ctx context.Context, path string) error {
	db, err := open(path, true)
	if err != nil {
		return err
	}
	defer db.Close()
	var verdict string
	if err := db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&verdict); err != nil {
		return err
	}
	if verdict != "ok" {
		return fmt.Errorf("quick_check says %q", verdict)
	}
	return nil
}

// open opens a database file through one connection, read-only when asked.
func open(path string, readOnly bool) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	query := url.Values{"_pragma": {"busy_timeout(5000)"}}
	if readOnly {
		query.Set("mode", "ro")
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: abs, RawQuery: query.Encode()}).String())
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", abs, err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	return db, nil
}

// Prune takes away the copies beyond the last keep, the oldest first, and
// names them. With zero or less nothing goes.
func Prune(dir string, keep int) ([]string, error) {
	if keep < 1 {
		return nil, nil
	}
	copies, err := copies(dir)
	if err != nil || len(copies) <= keep {
		return nil, err
	}
	var removed []string
	for _, name := range copies[keep:] {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return removed, err
		}
		removed = append(removed, name)
	}
	return removed, nil
}

// copies are the backups of a directory, the newest first.
func copies(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && Name.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	// The name starts with the moment of the copy, so the order of the names is
	// the order of time.
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	return names, nil
}

// Latest is the moment of the newest copy in dir, false when there is none.
func Latest(dir string) (time.Time, bool) {
	names, err := copies(dir)
	if err != nil || len(names) == 0 {
		return time.Time{}, false
	}
	parts := Name.FindStringSubmatch(names[0])
	moment, err := time.ParseInLocation(stamp, parts[1]+"-"+parts[2], time.UTC)
	if err != nil {
		return time.Time{}, false
	}
	return moment, true
}

// Daily makes a copy every day while ctx lives. The first one comes a minute
// after the start, unless one was made during the last day: a server that is
// restarted often does not make a copy at every start.
func Daily(ctx context.Context, dbPath, dir string, keep int, log *slog.Logger) {
	wait := firstWait(dir, time.Now())
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		res, err := Run(ctx, dbPath, dir, keep)
		switch {
		case err != nil && ctx.Err() == nil:
			// A copy that could not be made is tried again long before a day is over.
			log.Error("could not back the database up", "err", err)
			wait = time.Hour
		case err == nil:
			log.Info("database backed up", "file", res.Written, "removed", len(res.Removed))
			wait = 24 * time.Hour
		default:
			return
		}
	}
}

// firstWait is how long the daily run waits before its first copy.
func firstWait(dir string, now time.Time) time.Duration {
	const day = 24 * time.Hour
	if last, ok := Latest(dir); ok {
		if age := now.Sub(last); age >= 0 && age < day {
			return day - age
		}
	}
	return time.Minute
}
