package store

import (
	"slices"
	"testing"
	"time"
)

func TestACardStandsAmongTheRemindersWhateverDayItHas(t *testing.T) {
	ctx := t.Context()
	s := openTest(t)
	account := func(name, scope string) *User {
		u := &User{Username: name, DisplayName: name, RemindersScope: scope}
		if err := s.CreateUser(ctx, u, "hash"); err != nil {
			t.Fatal(err)
		}
		return u
	}
	lex, masha := account("lex", ScopeAll), account("masha", ScopeMine)
	board := &Board{Name: "Home", Visibility: VisibilityAll}
	if err := s.CreateBoard(ctx, board, nil); err != nil {
		t.Fatal(err)
	}
	list := &List{BoardID: board.ID, Name: "To do"}
	if err := s.CreateList(ctx, list); err != nil {
		t.Fatal(err)
	}
	make := func(card *Card, members ...int64) *Card {
		card.BoardID, card.ListID, card.Visibility = board.ID, list.ID, VisibilityAll
		if err := s.CreateCard(ctx, card, nil, members); err != nil {
			t.Fatal(err)
		}
		return card
	}
	dated := make(&Card{Title: "Pay the bills", DueDate: "2026-12-12"})
	idea := make(&Card{Title: "Think of a gift", InReminders: true})
	make(&Card{Title: "Something else"})

	since := FormatTime(time.Now().Add(-30 * 24 * time.Hour))
	tasks := func(u *User) []int64 {
		cards, err := s.TaskCards(ctx, u.ID, u.RemindersScope, since)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, c := range cards {
			ids = append(ids, c.ID)
		}
		return ids
	}
	// A card with a day is a task by the scope of the user, and one that stands among the reminders for everybody; a card without a day is none.
	if got := tasks(lex); !slices.Equal(got, []int64{dated.ID, idea.ID}) {
		t.Errorf("with the scope all the tasks are %v, want the card with a day and the one among the reminders", got)
	}
	if got := tasks(masha); !slices.Equal(got, []int64{idea.ID}) {
		t.Errorf("with the scope mine the tasks are %v, want the one among the reminders only", got)
	}

	// A card is read with it, alone and on its board.
	if got, err := s.CardByID(ctx, idea.ID, lex.ID); err != nil || !got.InReminders {
		t.Errorf("the card alone among the reminders = %+v, %v", got, err)
	}
	if cards, err := s.CardsOfBoard(ctx, board.ID, lex.ID); err != nil || len(cards) != 3 || !cards[1].InReminders || cards[0].InReminders {
		t.Errorf("the cards of the board = %+v, %v", cards, err)
	}

	// A member of a card with a day sees it under the scope of their own.
	members := []int64{masha.ID}
	if err := s.UpdateCard(ctx, dated.ID, CardChanges{Members: &members}); err != nil {
		t.Fatal(err)
	}
	if got := tasks(masha); !slices.Equal(got, []int64{dated.ID, idea.ID}) {
		t.Errorf("with the scope mine the tasks are %v, want both", got)
	}

	// Taken out of the reminders, a card without a day leaves them; put back, it returns.
	off, on := false, true
	for _, want := range []bool{false, true} {
		state := on
		if !want {
			state = off
		}
		if err := s.UpdateCard(ctx, idea.ID, CardChanges{InReminders: &state}); err != nil {
			t.Fatal(err)
		}
		got := tasks(lex)
		if want && !slices.Equal(got, []int64{dated.ID, idea.ID}) || !want && !slices.Equal(got, []int64{dated.ID}) {
			t.Errorf("among the reminders %v: the tasks are %v", want, got)
		}
	}

	// A finished card stays a task for a while and then is gone, as any other.
	if _, err := s.db.ExecContext(ctx, `UPDATE cards SET done_at = ? WHERE id = ?`,
		FormatTime(time.Now().Add(-45*24*time.Hour)), idea.ID); err != nil {
		t.Fatal(err)
	}
	if got := tasks(lex); !slices.Equal(got, []int64{dated.ID}) {
		t.Errorf("the tasks are %v, want the card with a day only", got)
	}

	// The card made for the next time of a repeating one stands among the reminders with it.
	repeat := make(&Card{Title: "Water the flowers", DueDate: "2026-06-01", Recurrence: "FREQ=MONTHLY", InReminders: true})
	if _, err := s.SetCardDone(ctx, repeat.ID, true, lex.ID); err != nil {
		t.Fatal(err)
	}
	var carried bool
	if err := s.db.QueryRowContext(ctx, `SELECT in_reminders FROM cards WHERE source_id = ?`, repeat.ID).Scan(&carried); err != nil || !carried {
		t.Errorf("the next card of a repeating one among the reminders = %v, %v", carried, err)
	}
}
