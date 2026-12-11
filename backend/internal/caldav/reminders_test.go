package caldav

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Dominga/cards/internal/ics"
	"github.com/Dominga/cards/internal/store"
)

// A card without a day may stand among the reminders: it is a task with
// nothing due, for everybody who sees it whatever reminders they asked for, it
// is not on the calendar, and a tick completes it as any task.
func TestACardWithoutADayAmongTheReminders(t *testing.T) {
	e := newEnv(t)
	undated := e.cards["undated"]
	idea := &store.Card{BoardID: undated.BoardID, ListID: undated.ListID, Title: "Придумать подарок", Visibility: store.VisibilityAll, InReminders: true, CreatedBy: e.lex.ID}
	if err := e.store.CreateCard(t.Context(), idea, nil, nil); err != nil {
		t.Fatal(err)
	}
	name, path := ics.CardUID(idea.ID), TasksPath+ics.Resource(ics.CardUID(idea.ID))
	asLex := ics.Style{Morning: "09:00", Base: base}

	// Masha asks for her own cards only: the card is hers all the same, and the card with a day she is no member of stays out.
	e.lists(e.report("lex", ics.KindTask), TasksPath, e.card("day"), e.card("timed"), e.card("mine"), e.card("weekly"), e.card("finished"), name)
	e.lists(e.report("masha", ics.KindTask), TasksPath, e.card("mine"), e.card("theirs"), name)
	// It is not on the calendar.
	if listed(t, e.report("lex", ics.KindEvent))[EventsPath+ics.Resource(name)] != nil {
		t.Error("a card without a day is on the calendar")
	}

	res := e.ask("lex", "GET", path, "").want(t, http.StatusOK)
	body := string(ics.CardTask(idea, asLex).Data)
	if res.body != body || strings.Contains(body, "DUE") || strings.Contains(body, "VALARM") {
		t.Errorf("the task is written as:\n%s", res.body)
	}
	held := res.header.Get("ETag")

	// A tick completes the card, and the answer names the object the server made of it.
	res = e.ask("lex", "PUT", path, sent(idea, "COMPLETED"), "If-Match: "+held, "Content-Type: text/calendar").want(t, http.StatusNoContent)
	if fresh := e.freshCard(idea.ID); !fresh.Done() {
		t.Error("the card is not done")
	} else if want := ics.CardTask(fresh, asLex).ETag(); res.header.Get("ETag") != want {
		t.Errorf("the etag is %q, want %q", res.header.Get("ETag"), want)
	}
	e.ask("lex", "PUT", path, sent(idea, "NEEDS-ACTION"), "If-Match: "+res.header.Get("ETag"), "Content-Type: text/calendar").want(t, http.StatusNoContent)
	if e.freshCard(idea.ID).Done() {
		t.Error("the card is not open again")
	}

	// Taken out of the reminders, it is not a task any more; a card that never stood there never was.
	off := false
	if err := e.store.UpdateCard(t.Context(), idea.ID, store.CardChanges{InReminders: &off}); err != nil {
		t.Fatal(err)
	}
	e.ask("lex", "GET", path, "").want(t, http.StatusNotFound)
	e.ask("lex", "GET", e.task("undated"), "").want(t, http.StatusNotFound)
}
