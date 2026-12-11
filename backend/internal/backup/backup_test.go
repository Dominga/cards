package backup

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Dominga/cards/internal/store"
)

// source is a database on disk with a user in it, still open as the one of a
// running server is.
func source(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cards.db")
	st, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.CreateUser(t.Context(), &store.User{Username: "lex"}, "not-a-hash"); err != nil {
		t.Fatal(err)
	}
	return path
}

// users are the rows of the user table of a database file: what tells whether
// a copy holds what the original does.
func users(t *testing.T, path string) int {
	t.Helper()
	db, err := open(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM users`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// touch makes the files of a directory.
func touch(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunCopiesTheDatabaseWhileItIsOpen(t *testing.T) {
	db := source(t)
	dir := t.TempDir()

	res, err := Run(t.Context(), db, dir, 14)
	if err != nil {
		t.Fatal(err)
	}
	if name := filepath.Base(res.Written); !Name.MatchString(name) {
		t.Errorf("the copy is called %q", name)
	}
	if got := users(t, res.Written); got != 1 {
		t.Errorf("the copy holds %d users, want 1", got)
	}
	// The original is where it was.
	if got := users(t, db); got != 1 {
		t.Errorf("the original holds %d users, want 1", got)
	}
}

func TestRunTwiceInASecondMakesTwoCopies(t *testing.T) {
	db := source(t)
	dir := t.TempDir()

	first, err := Run(t.Context(), db, dir, 14)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Run(t.Context(), db, dir, 14)
	if err != nil {
		t.Fatal(err)
	}
	if first.Written == second.Written {
		t.Errorf("both copies are %q", first.Written)
	}
	copies, err := copies(dir)
	if err != nil || len(copies) != 2 {
		t.Errorf("the directory holds %d copies (%v)", len(copies), err)
	}
}

func TestRunKeepsTheLastCopies(t *testing.T) {
	db := source(t)
	dir := t.TempDir()
	touch(t, dir,
		"cards-20260101-030000.db",
		"cards-20260102-030000.db",
		"cards-20260103-030000.db",
		"cards-20260104-030000.db",
		"notes.txt", // not a copy, and not touched
	)
	if err := os.Mkdir(filepath.Join(dir, "cards-20250101-030000.db"), 0o755); err != nil {
		t.Fatal(err)
	}

	// The copy of today makes five; three stay.
	res, err := Run(t.Context(), db, dir, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"cards-20260101-030000.db", "cards-20260102-030000.db"}
	if len(res.Removed) != len(want) {
		t.Errorf("removed %v, want %v", res.Removed, want)
	}
	for _, name := range want {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s is still there", name)
		}
	}
	for _, name := range []string{"cards-20260103-030000.db", "cards-20260104-030000.db", "notes.txt", "cards-20250101-030000.db"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s is gone: %v", name, err)
		}
	}
}

func TestCopiesOfOneSecondGoInTheOrderTheyWereMade(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir,
		"cards-20260101-030000.db",
		"cards-20260101-030000-2.db",
		"cards-20260101-030000-10.db",
		"cards-20260102-030000.db",
	)
	// Only the copy of the second day stays; the three of the day before go,
	// the one made first of them first.
	want := []string{
		"cards-20260101-030000.db",
		"cards-20260101-030000-2.db",
		"cards-20260101-030000-10.db",
	}
	removed, err := Prune(dir, 1)
	if err != nil || !slices.Equal(removed, want) {
		t.Errorf("removed %v (%v), want %v", removed, err, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "cards-20260102-030000.db")); err != nil {
		t.Errorf("the copy of the second day is gone: %v", err)
	}
}

func TestNothingIsTakenWhenNothingIsAsked(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "cards-20260101-030000.db", "cards-20260102-030000.db")

	for _, keep := range []int{0, -1} {
		if removed, err := Prune(dir, keep); err != nil || len(removed) != 0 {
			t.Errorf("keep %d: removed %v (%v)", keep, removed, err)
		}
	}
	// A directory that was never made holds nothing and fails nobody.
	if removed, err := Prune(filepath.Join(dir, "nowhere"), 1); err != nil || removed != nil {
		t.Errorf("removed %v from a missing directory (%v)", removed, err)
	}
}

func TestRunRefusesADatabaseThatIsNotThere(t *testing.T) {
	dir := t.TempDir()

	if _, err := Run(t.Context(), filepath.Join(dir, "nowhere.db"), dir, 14); err == nil {
		t.Error("a copy was made of nothing")
	}
	if copies, _ := copies(dir); len(copies) != 0 {
		t.Errorf("a copy of nothing is there: %v", copies)
	}
}

func TestTheFirstCopyWaitsForTheLast(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()

	// With no copy yet, the first one comes a minute after the start...
	if got := firstWait(dir, now); got != time.Minute {
		t.Errorf("with no copy the wait is %v, want a minute", got)
	}
	// ...and after one that is more than a day old.
	touch(t, dir, "cards-20260530-120000.db")
	if got := firstWait(dir, now); got != time.Minute {
		t.Errorf("after an old copy the wait is %v, want a minute", got)
	}
	// A copy of two hours ago says the next one is due in twenty-two.
	touch(t, dir, "cards-20260601-100000.db")
	if got, want := firstWait(dir, now), 22*time.Hour; got != want {
		t.Errorf("the wait is %v, want %v", got, want)
	}
	if last, ok := Latest(dir); !ok || !last.Equal(time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("the latest copy is %v (%v)", last, ok)
	}
}

func TestTheDailyRunStopsWhenAsked(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		Daily(ctx, source(t), dir, 14, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the daily run did not stop")
	}
	if copies, _ := copies(dir); len(copies) != 0 {
		t.Errorf("a copy was made after the stop: %v", copies)
	}
}
