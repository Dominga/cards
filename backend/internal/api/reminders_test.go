package api

import (
	"net/http"
	"testing"
)

// A card may stand among the reminders of a calendar client whatever day it has.
func TestACardAmongTheReminders(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	board := e.makeBoard("Home", "A")
	list := idOf(listAt(e.detail(board), 0))

	// A new card may be made to stand among them.
	made := e.call("POST", listPath(list)+"/cards", map[string]any{"title": "Придумать подарок", "in_reminders": true}).want(e, http.StatusCreated)
	if made["in_reminders"] != true {
		t.Errorf("a new card among the reminders = %v", made)
	}

	// One that exists may be put there and taken out again, and the change is a change of the card.
	card := e.addCard(list, "Полить цветы")
	if got := e.call("GET", cardPath(card), nil).want(e, http.StatusOK); got["in_reminders"] != false {
		t.Errorf("a card = %v", got)
	}
	if got := e.call("PATCH", cardPath(card), map[string]any{"in_reminders": true}).want(e, http.StatusOK); got["in_reminders"] != true || got["version"].(float64) != 2 {
		t.Errorf("the card among the reminders = %v", got)
	}
	// The board page tells of it too.
	onBoard := false
	for _, entry := range listAt(e.detail(board), 0)["cards"].([]any) {
		if c := entry.(map[string]any); int64(c["id"].(float64)) == card {
			onBoard = c["in_reminders"] == true
		}
	}
	if !onBoard {
		t.Error("the board page does not tell that the card is among the reminders")
	}
	// A change that says nothing about it leaves it as it is.
	if got := e.call("PATCH", cardPath(card), map[string]any{"description": "Утром"}).want(e, http.StatusOK); got["in_reminders"] != true {
		t.Errorf("another change took the card out of the reminders: %v", got)
	}
	if got := e.call("PATCH", cardPath(card), map[string]any{"in_reminders": false}).want(e, http.StatusOK); got["in_reminders"] != false {
		t.Errorf("the card out of the reminders = %v", got)
	}
}
