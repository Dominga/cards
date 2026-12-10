package api

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

// The board page with the cards of its first list.
func firstList(e *env, board int64) map[string]any {
	e.t.Helper()
	return listAt(e.detail(board), 0)
}

// The rule of a repeating card is kept as it is written. What a card cannot
// repeat by is refused, and a repeating card needs a day to count from.
func TestRepeatRule(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	board := e.makeBoard("Home", "To do")
	list := idOf(listAt(e.detail(board), 0))

	body := e.call("POST", listPath(list)+"/cards", map[string]any{
		"title": "Water the flowers", "due_date": "2026-12-10", "recurrence": "FREQ=WEEKLY;BYDAY=TH,MO;INTERVAL=1",
	}).want(e, http.StatusCreated)
	if body["recurrence"] != "FREQ=WEEKLY;BYDAY=MO,TH" {
		t.Errorf("the rule of the new card = %v", body["recurrence"])
	}
	if rule := firstList(e, board)["cards"].([]any)[0].(map[string]any)["recurrence"]; rule != "FREQ=WEEKLY;BYDAY=MO,TH" {
		t.Errorf("the rule on the board page = %v", rule)
	}
	card := idOf(body)

	for _, rule := range []string{"every week", "FREQ=WEEKLY;COUNT=5", "FREQ=MONTHLY;BYDAY=1MO", "FREQ=HOURLY", "FREQ=DAILY;INTERVAL=0", "FREQ"} {
		body := e.call("PATCH", cardPath(card), map[string]any{"recurrence": rule}).want(e, http.StatusBadRequest)
		if body["error"] != "validation" {
			t.Errorf("the rule %q: %v", rule, body)
		}
	}
	// A refused rule leaves the card as it was.
	body = e.call("PATCH", cardPath(card), map[string]any{"title": "Water the plants"}).want(e, http.StatusOK)
	if body["recurrence"] != "FREQ=WEEKLY;BYDAY=MO,TH" {
		t.Errorf("the rule after a refused one = %v", body["recurrence"])
	}

	// A repeating card needs a day.
	body = e.call("PATCH", cardPath(card), map[string]any{"due_date": ""}).want(e, http.StatusBadRequest)
	if body["error"] != "needs_date" {
		t.Errorf("taking the day off a repeating card: %v", body)
	}
	body = e.call("POST", listPath(list)+"/cards", map[string]any{"title": "No day", "recurrence": "FREQ=DAILY"}).
		want(e, http.StatusBadRequest)
	if body["error"] != "needs_date" {
		t.Errorf("a repeating card without a day: %v", body)
	}
	// A day to start on is a day too.
	e.call("POST", listPath(list)+"/cards", map[string]any{"title": "Starts", "start_date": "2026-12-10", "recurrence": "FREQ=DAILY"}).
		want(e, http.StatusCreated)

	// Turning the repeat off frees the day.
	body = e.call("PATCH", cardPath(card), map[string]any{"recurrence": "", "due_date": ""}).want(e, http.StatusOK)
	if body["recurrence"] != "" || body["due_date"] != "" {
		t.Errorf("the card without a repeat = %v", body)
	}
}

// Completing a repeating card makes the card for the next time: the same
// texts, labels, members and checklist, with the days moved on, at the end of
// the list. The completed card stays as history and comes back when it is
// reopened, taking the copy away.
func TestRepeatingCardMakesTheNextOne(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	masha := e.addMember(mashaName, "Маша")
	board := e.makeBoard("Home", "To do")
	list := idOf(listAt(e.detail(board), 0))
	label := idOf(e.call("POST", boardPath(board)+"/labels", map[string]any{"name": "Home", "color": "#AABB00"}).
		want(e, http.StatusCreated))

	card := idOf(e.call("POST", listPath(list)+"/cards", map[string]any{
		"title": "Water the flowers", "description": "Every pot.", "start_date": "2999-01-01", "due_date": "2999-01-03",
		"due_time": "10:00", "recurrence": "FREQ=MONTHLY",
	}).want(e, http.StatusCreated))
	e.call("PATCH", cardPath(card), map[string]any{
		"label_ids": []int64{label}, "visibility": "members", "member_ids": []int64{e.userID(adminName), masha.id},
	}).want(e, http.StatusOK)
	e.call("POST", cardPath(card)+"/checklist", map[string]any{"text": "Kitchen"}).want(e, http.StatusCreated)
	ticked := idOf(e.call("POST", cardPath(card)+"/checklist", map[string]any{"text": "Balcony"}).want(e, http.StatusCreated))
	e.call("PATCH", "/api/v1/checklist/"+strconv.FormatInt(ticked, 10), map[string]any{"checked": true}).want(e, http.StatusOK)
	// A card that does not repeat lies after it: the copy goes to the end of the list.
	other := e.addCard(list, "Something else")

	done := e.call("POST", cardPath(card)+"/done", nil).want(e, http.StatusOK)
	if done["done_at"] == "" || done["recurrence"] != "FREQ=MONTHLY" {
		t.Errorf("the completed card = %v", done)
	}

	// copy is the card that was put at the end of the list for the next time.
	cards := orderOf(e.detail(board), list)
	if len(cards) != 2 || cards[0] != other {
		t.Fatalf("the list after completing a repeating card = %v", cards)
	}
	copy := cards[1]
	next := e.call("GET", cardPath(copy), nil).want(e, http.StatusOK)
	for key, want := range map[string]any{
		"title": "Water the flowers", "description": "Every pot.", "start_date": "2999-02-01", "due_date": "2999-02-03",
		"due_time": "10:00", "recurrence": "FREQ=MONTHLY", "visibility": "members", "list_id": float64(list),
		"done_at": nil,
	} {
		if next[key] != want {
			t.Errorf("the next card has %s = %v, want %v", key, next[key], want)
		}
	}
	if ids := idsOf(next["labels"]); !equalInts(ids, []int64{label}) {
		t.Errorf("the labels of the next card = %v", ids)
	}
	if ids := idsOf(next["members"]); !equalInts(ids, []int64{e.userID(adminName), masha.id}) {
		t.Errorf("the members of the next card = %v", ids)
	}
	// The checklist starts afresh.
	if items := next["checklist"].([]any); len(items) != 2 || next["checklist_done"] != float64(0) {
		t.Errorf("the checklist of the next card = %v (done %v)", items, next["checklist_done"])
	}
	if finished := idsOf(e.detail(board)["done"]); !equalInts(finished, []int64{card}) {
		t.Errorf("the completed cards = %v", finished)
	}
	// A private copy is for the members of the card.
	masha.call("GET", cardPath(copy), nil).want(e, http.StatusOK)

	e.call("POST", cardPath(card)+"/reopen", nil).want(e, http.StatusOK)
	if cards := orderOf(e.detail(board), list); !equalInts(cards, []int64{card, other}) {
		t.Errorf("after reopening the list is %v, want the card back in its place and no copy", cards)
	}
	if finished := idsOf(e.detail(board)["done"]); len(finished) != 0 {
		t.Errorf("completed cards after reopening = %v", finished)
	}
	masha.call("GET", cardPath(copy), nil).want(e, http.StatusNotFound)

	// Completed in the meantime, the copy stays where it is.
	e.call("POST", cardPath(card)+"/done", nil).want(e, http.StatusOK)
	again := orderOf(e.detail(board), list)[1]
	e.call("POST", cardPath(again)+"/done", nil).want(e, http.StatusOK)
	last := orderOf(e.detail(board), list)[1]
	e.call("POST", cardPath(card)+"/reopen", nil).want(e, http.StatusOK)
	detail := e.detail(board)
	if cards := orderOf(detail, list); !equalInts(cards, []int64{card, other, last}) {
		t.Errorf("after reopening the first card the list is %v", cards)
	}
	if finished := idsOf(detail["done"]); !equalInts(finished, []int64{again}) {
		t.Errorf("completed after reopening the first card = %v", finished)
	}
	// Reopening the copy takes the card that was made from it away.
	e.call("POST", cardPath(again)+"/reopen", nil).want(e, http.StatusOK)
	detail = e.detail(board)
	if cards := orderOf(detail, list); !equalInts(cards, []int64{card, other, again}) {
		t.Errorf("after reopening the copy the list is %v", cards)
	}
	if finished := idsOf(detail["done"]); len(finished) != 0 {
		t.Errorf("completed after reopening the copy = %v", finished)
	}
}

// A card completed later than its day jumps over the times that were missed:
// the next one is due after today, not right after the day that has passed.
func TestRepeatingCardCompletedLate(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	board := e.makeBoard("Home", "To do")
	list := idOf(listAt(e.detail(board), 0))

	today := time.Now()
	cases := []struct {
		rule string
		days int // after today
	}{
		{"FREQ=DAILY", 1},
		{"FREQ=WEEKLY", daysUntil(time.Now(), time.Wednesday)},
	}
	for i, tc := range cases {
		card := idOf(e.call("POST", listPath(list)+"/cards", map[string]any{
			"title": "Take out the trash", "due_date": "2020-01-01", "recurrence": tc.rule,
		}).want(e, http.StatusCreated))
		e.call("POST", cardPath(card)+"/done", nil).want(e, http.StatusOK)
		cards := firstList(e, board)["cards"].([]any)
		next := cards[i].(map[string]any)
		want := today.AddDate(0, 0, tc.days).Format("2006-01-02")
		if next["due_date"] != want {
			t.Errorf("%s: the next card is due %v, want %s", tc.rule, next["due_date"], want)
		}
	}
}

// daysUntil is how many days lie between day and the next weekday, at least one.
func daysUntil(day time.Time, weekday time.Weekday) int {
	days := (int(weekday) - int(day.Weekday()) + 7) % 7
	if days == 0 {
		days = 7
	}
	return days
}
