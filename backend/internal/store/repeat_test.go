package store

import (
	"context"
	"testing"
	"time"
)

// setClock stops the clock of the store at a moment, for the time of the test.
func setClock(t *testing.T, now time.Time) {
	t.Helper()
	before := clock
	clock = func() time.Time { return now }
	t.Cleanup(func() { clock = before })
}

// dailyCard makes a card that repeats every day and was last due long before.
func dailyCard(t *testing.T, s *Store, board, list int64, owner *User) *Card {
	t.Helper()
	c := &Card{BoardID: board, ListID: list, Title: "Take the medicine", Visibility: VisibilityAll, DueDate: "2026-06-01",
		Recurrence: "FREQ=DAILY", CreatedBy: owner.ID}
	if err := s.CreateCard(t.Context(), c, nil, nil); err != nil {
		t.Fatal(err)
	}
	return c
}

// nextDue is the day the copy of a finished repeating card is due on.
func nextDue(t *testing.T, s *Store, origin *Card) string {
	t.Helper()
	var due string
	if err := s.db.QueryRowContext(t.Context(), `SELECT due_date FROM cards WHERE source_id = ?`, origin.ID).Scan(&due); err != nil {
		t.Fatalf("the card made for the next time: %v", err)
	}
	return due
}

func TestARepeatingCardCountsTodayWhereTheUserIs(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	// Half past ten by Greenwich on 10 June: the 11th already in Kiritimati,
	// the 10th on a server three hours ahead of Greenwich, the 9th still in Niue.
	setClock(t, time.Date(2026, 6, 10, 10, 30, 0, 0, time.UTC))
	server := time.Local
	time.Local = time.FixedZone("server", 3*60*60)
	t.Cleanup(func() { time.Local = server })
	user := func(name, zone string) *User {
		u := &User{Username: name, DisplayName: name, TimeZone: zone}
		if err := s.CreateUser(ctx, u, "hash"); err != nil {
			t.Fatal(err)
		}
		return u
	}
	board := &Board{Name: "Home", Visibility: VisibilityAll}
	if err := s.CreateBoard(ctx, board, nil); err != nil {
		t.Fatal(err)
	}
	list := &List{BoardID: board.ID, Name: "To do"}
	if err := s.CreateList(ctx, list); err != nil {
		t.Fatal(err)
	}

	east, west := user("kiritimati", "Pacific/Kiritimati"), user("niue", "Pacific/Niue")
	a, b := dailyCard(t, s, board.ID, list.ID, east), dailyCard(t, s, board.ID, list.ID, west)
	// A daily card that was missed jumps over the missed days to the first one
	// after today, and today is the day of the one who finished the card.
	if _, err := s.SetCardDone(ctx, a.ID, true, east.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetCardDone(ctx, b.ID, true, west.ID); err != nil {
		t.Fatal(err)
	}
	if got := nextDue(t, s, a); got != "2026-06-12" {
		t.Errorf("the copy for the user in Kiritimati is due on %s, want 2026-06-12", got)
	}
	if got := nextDue(t, s, b); got != "2026-06-10" {
		t.Errorf("the copy for the user in Niue is due on %s, want 2026-06-10", got)
	}

	// An account without a zone, or with one the server does not know, counts by the clock of the server.
	for name, zone := range map[string]string{"plain": "", "martian": "Mars/Olympus"} {
		plain := user(name, zone)
		c := dailyCard(t, s, board.ID, list.ID, plain)
		if _, err := s.SetCardDone(ctx, c.ID, true, plain.ID); err != nil {
			t.Fatal(err)
		}
		if got := nextDue(t, s, c); got != "2026-06-11" {
			t.Errorf("the copy for an account with zone %q is due on %s, want 2026-06-11, the day after the one of the server", zone, got)
		}
	}
}
