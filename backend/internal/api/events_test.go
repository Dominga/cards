package api

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// eventPath is the address of an event.
func eventPath(id int64) string { return "/api/v1/events/" + strconv.FormatInt(id, 10) }

// december is the calendar of December 2026 as seen from UTC+3: the days it
// shows and the instants at which they begin and end.
const december = "/api/v1/calendar?from_date=2026-12-01&to_date=2026-12-31" +
	"&from=2026-11-30T21:00:00Z&to=2026-12-31T21:00:00Z"

// allDay is the body of a new all-day event.
func allDay(title, from, to string) map[string]any {
	return map[string]any{"title": title, "start_at": from, "end_at": to, "all_day": true}
}

// addEvent creates an event and returns its id.
func (e *env) addEvent(body map[string]any) int64 {
	e.t.Helper()
	return idOf(e.call("POST", "/api/v1/events", body).want(e, http.StatusCreated))
}

// addDated creates a card with the dates given.
func (e *env) addDated(listID int64, body map[string]any) int64 {
	e.t.Helper()
	return idOf(e.call("POST", listPath(listID)+"/cards", body).want(e, http.StatusCreated))
}

// caller is anybody who may ask the server.
type caller interface {
	call(method, path string, body any) reply
}

// calendar reads December 2026 for a user.
func calendarOf(e *env, c caller) map[string]any {
	e.t.Helper()
	return c.call("GET", december, nil).want(e, http.StatusOK)
}

// titled reads the titles of every object of a list in an answer.
func titled(list any) []string {
	items, _ := list.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.(map[string]any)["title"].(string))
	}
	return out
}

// A family event is there for everybody; a private one only for its members.
// Whoever makes it private is its first member, and the last one cannot leave.
func TestEventVisibility(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	masha := e.addMember(mashaName, "Маша")

	family := e.addEvent(allDay("Dinner", "2026-12-10", "2026-12-10"))
	private := e.addEvent(allDay("Surprise", "2026-12-12", "2026-12-12"))
	e.call("PATCH", eventPath(private), map[string]any{"visibility": "members"}).want(e, http.StatusOK)

	// The maker is the first member of a private event.
	body := e.call("GET", eventPath(private), nil).want(e, http.StatusOK)
	if members := idsOf(body["members"]); !equalInts(members, []int64{e.userID(adminName)}) {
		t.Errorf("members of a private event = %v", members)
	}

	// Somebody who is not a member does not get to see it, change it or delete it.
	if got := titled(calendarOf(e, masha)["events"]); !equalStrings(got, []string{"Dinner"}) {
		t.Errorf("masha sees %v", got)
	}
	masha.call("GET", eventPath(private), nil).want(e, http.StatusNotFound)
	masha.call("PATCH", eventPath(private), map[string]any{"title": "Mine"}).want(e, http.StatusNotFound)
	masha.call("DELETE", eventPath(private), nil).want(e, http.StatusNotFound)

	// Once added, a member sees it and may change it like everybody else.
	e.call("PATCH", eventPath(private), map[string]any{
		"member_ids": []int64{e.userID(adminName), masha.id},
	}).want(e, http.StatusOK)
	body = masha.call("PATCH", eventPath(private), map[string]any{"title": "Party"}).want(e, http.StatusOK)
	if body["title"] != "Party" || len(idsOf(body["members"])) != 2 {
		t.Errorf("edited event = %v", body)
	}
	if got := titled(calendarOf(e, masha)["events"]); !equalStrings(got, []string{"Dinner", "Party"}) {
		t.Errorf("masha sees %v", got)
	}

	// A private event keeps at least one member.
	body = masha.call("PATCH", eventPath(private), map[string]any{"member_ids": []int64{}}).want(e, http.StatusConflict)
	if body["error"] != "last_member" {
		t.Errorf("removing the last member: %v", body)
	}

	// A member may leave; whoever then cuts themselves off gets no event back to look at.
	e.call("PATCH", eventPath(private), map[string]any{
		"member_ids": []int64{e.userID(adminName), masha.id},
	}).want(e, http.StatusOK)
	e.call("PATCH", eventPath(private), map[string]any{"member_ids": []int64{masha.id}}).want(e, http.StatusNoContent)
	e.call("GET", eventPath(private), nil).want(e, http.StatusNotFound)
	if got := titled(calendarOf(e, e)["events"]); !equalStrings(got, []string{"Dinner"}) {
		t.Errorf("admin sees %v", got)
	}

	// Made private without naming members: whoever did it is the member.
	body = e.call("PATCH", eventPath(family), map[string]any{"visibility": "members"}).want(e, http.StatusOK)
	if members := idsOf(body["members"]); !equalInts(members, []int64{e.userID(adminName)}) {
		t.Errorf("members after making the event private = %v", members)
	}
}

// The calendar answers what touches its days: a timed event by the instants of
// the zone asking, an all-day one by its days, a card from its first to its
// last day.
func TestCalendarRange(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	masha := e.addMember(mashaName, "Маша")
	board := e.makeBoard("Home", "To do")
	list := idOf(listAt(e.detail(board), 0))

	for _, event := range []map[string]any{
		{"title": "Crosses midnight", "start_at": "2026-11-30T23:00:00+03:00", "end_at": "2026-12-01T01:00:00+03:00"},
		{"title": "Late", "start_at": "2026-12-01T00:30:00+03:00", "end_at": "2026-12-01T02:00:00+03:00"},
		{"title": "Ends as the month begins", "start_at": "2026-11-30T23:00:00+03:00", "end_at": "2026-12-01T00:00:00+03:00"},
		{"title": "Starts as the month is over", "start_at": "2027-01-01T00:00:00+03:00", "end_at": "2027-01-01T01:00:00+03:00"},
		allDay("Trip", "2026-12-28", "2027-01-03"),
		allDay("November", "2026-11-20", "2026-11-30"),
		allDay("New year", "2027-01-01", "2027-01-01"),
	} {
		e.addEvent(event)
	}

	e.addCard(list, "Undated")
	e.addDated(list, map[string]any{"title": "Starts", "start_date": "2026-12-05"})
	e.addDated(list, map[string]any{"title": "Due", "due_date": "2026-12-10", "due_time": "18:00"})
	e.addDated(list, map[string]any{"title": "Due next year", "start_date": "2026-12-20", "due_date": "2027-01-05"})
	e.addDated(list, map[string]any{"title": "Started in November", "start_date": "2026-11-20", "due_date": "2026-12-03"})
	e.addDated(list, map[string]any{"title": "Last day", "due_date": "2026-12-31"})
	e.addDated(list, map[string]any{"title": "Next year", "due_date": "2027-01-01"})
	finished := e.addDated(list, map[string]any{"title": "Finished", "due_date": "2026-12-15"})
	e.call("POST", cardPath(finished)+"/done", nil).want(e, http.StatusOK)
	e.addDated(list, map[string]any{"title": "Secret", "due_date": "2026-12-15", "visibility": "members"})

	diary := idOf(e.call("POST", "/api/v1/boards", map[string]any{"name": "Diary", "visibility": "members"}).
		want(e, http.StatusCreated))
	entries := idOf(e.call("POST", boardPath(diary)+"/lists", map[string]any{"name": "Notes"}).want(e, http.StatusCreated))
	e.addDated(entries, map[string]any{"title": "Diary entry", "due_date": "2026-12-02"})

	// All-day events come first, the rest by the time they start.
	body := calendarOf(e, e)
	if got := titled(body["events"]); !equalStrings(got, []string{"Trip", "Crosses midnight", "Late"}) {
		t.Errorf("events = %v", got)
	}
	// A card is there for every day from the one it starts to the one it is due.
	if got := titled(body["cards"]); !equalStrings(got, []string{
		"Started in November", "Diary entry", "Starts", "Due", "Secret", "Due next year", "Last day",
	}) {
		t.Errorf("cards = %v", got)
	}
	// A card of the calendar names its board, so that it can be opened from there.
	for _, item := range body["cards"].([]any) {
		card := item.(map[string]any)
		if card["title"] == "Diary entry" && (card["board_id"] != float64(diary) || card["done_at"] != nil) {
			t.Errorf("a card of the calendar = %v", card)
		}
	}

	// A private card and a private board are not in the calendar of an outsider.
	body = calendarOf(e, masha)
	if got := titled(body["cards"]); !equalStrings(got, []string{
		"Started in November", "Starts", "Due", "Due next year", "Last day",
	}) {
		t.Errorf("masha sees the cards %v", got)
	}

	// One day of the same month, the last one in another zone.
	day := "/api/v1/calendar?from_date=2026-12-01&to_date=2026-12-01" +
		"&from=2026-11-30T21:00:00Z&to=2026-12-01T21:00:00Z"
	body = e.call("GET", day, nil).want(e, http.StatusOK)
	if got := titled(body["events"]); !equalStrings(got, []string{"Crosses midnight", "Late"}) {
		t.Errorf("events of the first day = %v", got)
	}
	if got := titled(body["cards"]); !equalStrings(got, []string{"Started in November"}) {
		t.Errorf("cards of the first day = %v", got)
	}
}

// Events are stored in one form whatever zone they came from; a change leaves
// out what it does not name; two people editing one event do not overwrite
// each other.
func TestEventChanges(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()

	// A time with a zone is kept as an instant in UTC.
	body := e.call("POST", "/api/v1/events", map[string]any{
		"title": "Dentist", "start_at": "2026-12-10T10:00:00+03:00", "end_at": "2026-12-10T11:00:00+03:00",
		"location": "  Clinic  ", "notes": "Take the card", "color": "#AaBbCc", "reminder_minutes": 30,
	}).want(e, http.StatusCreated)
	if body["start_at"] != "2026-12-10T07:00:00Z" || body["end_at"] != "2026-12-10T08:00:00Z" {
		t.Errorf("times of the new event = %v .. %v", body["start_at"], body["end_at"])
	}
	if body["location"] != "Clinic" || body["notes"] != "Take the card" || body["color"] != "#aabbcc" {
		t.Errorf("text of the new event = %v", body)
	}
	if body["reminder_minutes"] != float64(30) || body["all_day"] != false || body["visibility"] != "all" {
		t.Errorf("flags of the new event = %v", body)
	}
	event := idOf(body)

	// A change that leaves the reminder out keeps it; null takes it off.
	body = e.call("PATCH", eventPath(event), map[string]any{"title": "Dentist", "version": 1}).want(e, http.StatusOK)
	if body["reminder_minutes"] != float64(30) || body["location"] != "Clinic" || body["version"] != float64(2) {
		t.Errorf("after renaming = %v", body)
	}
	body = e.call("PATCH", eventPath(event), map[string]any{"reminder_minutes": nil, "color": ""}).want(e, http.StatusOK)
	if body["reminder_minutes"] != nil || body["color"] != "" {
		t.Errorf("after clearing = %v", body)
	}

	// A change based on a version the event has left behind is refused.
	body = e.call("PATCH", eventPath(event), map[string]any{"title": "Moved", "version": 2}).want(e, http.StatusConflict)
	if body["error"] != "stale" {
		t.Errorf("a change based on an old version: %v", body)
	}

	// Between an all-day event and one with a time both times change their form.
	body = e.call("PATCH", eventPath(event), map[string]any{"all_day": true}).want(e, http.StatusBadRequest)
	body = e.call("PATCH", eventPath(event), map[string]any{
		"all_day": true, "start_at": "2026-12-11", "end_at": "2026-12-12",
	}).want(e, http.StatusOK)
	if body["all_day"] != true || body["start_at"] != "2026-12-11" || body["end_at"] != "2026-12-12" {
		t.Errorf("as an all-day event = %v", body)
	}
	body = e.call("PATCH", eventPath(event), map[string]any{
		"all_day": false, "start_at": "2026-12-11T09:00:00Z", "end_at": "2026-12-11T09:30:00Z",
	}).want(e, http.StatusOK)
	if body["all_day"] != false || body["start_at"] != "2026-12-11T09:00:00Z" {
		t.Errorf("back to a time = %v", body)
	}

	// Deleted is gone.
	e.call("DELETE", eventPath(event), nil).want(e, http.StatusNoContent)
	e.call("GET", eventPath(event), nil).want(e, http.StatusNotFound)
	e.call("DELETE", eventPath(event), nil).want(e, http.StatusNotFound)
}

// Bad input is refused with 400 and changes nothing.
func TestEventValidation(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	e.addMember(mashaName, "Маша")

	for name, body := range map[string]map[string]any{
		"without a title":              {"start_at": "2026-12-10", "end_at": "2026-12-10", "all_day": true},
		"without the start":            {"title": "X", "end_at": "2026-12-10", "all_day": true},
		"without the end":              {"title": "X", "start_at": "2026-12-10", "all_day": true},
		"an all-day end before start":  {"title": "X", "start_at": "2026-12-11", "end_at": "2026-12-10", "all_day": true},
		"a timed end at the start":     {"title": "X", "start_at": "2026-12-10T10:00:00Z", "end_at": "2026-12-10T10:00:00Z"},
		"a time of another form":       {"title": "X", "start_at": "2026-12-10 10:00", "end_at": "2026-12-10 11:00"},
		"an instant on an all-day one": {"title": "X", "start_at": "2026-12-10T10:00:00Z", "end_at": "2026-12-10", "all_day": true},
		"a date on a timed one":        {"title": "X", "start_at": "2026-12-10", "end_at": "2026-12-11"},
		"a color of another form":      {"title": "X", "start_at": "2026-12-10", "end_at": "2026-12-10", "all_day": true, "color": "red"},
		"a reminder too far ahead":     {"title": "X", "start_at": "2026-12-10", "end_at": "2026-12-10", "all_day": true, "reminder_minutes": 7*24*60 + 1},
		"a negative reminder":          {"title": "X", "start_at": "2026-12-10", "end_at": "2026-12-10", "all_day": true, "reminder_minutes": -1},
		"a reminder in words":          {"title": "X", "start_at": "2026-12-10", "end_at": "2026-12-10", "all_day": true, "reminder_minutes": "soon"},
		"unknown visibility":           {"title": "X", "start_at": "2026-12-10", "end_at": "2026-12-10", "all_day": true, "visibility": "secret"},
		"unknown member":               {"title": "X", "start_at": "2026-12-10", "end_at": "2026-12-10", "all_day": true, "member_ids": []int64{999}},
		"a title too long":             {"title": strings.Repeat("я", 201), "start_at": "2026-12-10", "end_at": "2026-12-10", "all_day": true},
		"notes too long":               {"title": "X", "notes": strings.Repeat("n", 5001), "start_at": "2026-12-10", "end_at": "2026-12-10", "all_day": true},
		"an unknown field":             {"title": "X", "start_at": "2026-12-10", "end_at": "2026-12-10", "all_day": true, "start": "x"},
		"no body at all":               nil,
	} {
		body := e.call("POST", "/api/v1/events", body).want(e, http.StatusBadRequest)
		if body["error"] != "validation" {
			t.Errorf("%s: error = %v", name, body["error"])
		}
	}
	// A reminder of exactly a week is fine, and the fields go through the update too.
	event := e.addEvent(map[string]any{
		"title": "X", "start_at": "2026-12-10", "end_at": "2026-12-10", "all_day": true, "reminder_minutes": 7 * 24 * 60,
	})
	for name, body := range map[string]map[string]any{
		"empty title on update":      {"title": " "},
		"end before start":           {"start_at": "2026-12-12"},
		"unknown member on update":   {"member_ids": []int64{999}},
		"reminder too far on update": {"reminder_minutes": 10081},
		"an unknown field on update": {"start": "x"},
	} {
		got := e.call("PATCH", eventPath(event), body).want(e, http.StatusBadRequest)
		if got["error"] != "validation" {
			t.Errorf("%s: error = %v", name, got["error"])
		}
	}
	if got := titled(calendarOf(e, e)["events"]); !equalStrings(got, []string{"X"}) {
		t.Errorf("refused requests changed the calendar: %v", got)
	}

	// The calendar takes four bounds, all of the right form.
	for name, query := range map[string]string{
		"nothing":                   "",
		"no days":                   "?from=2026-11-30T21:00:00Z&to=2026-12-31T21:00:00Z",
		"no instants":               "?from_date=2026-12-01&to_date=2026-12-31",
		"days of another form":      "?from_date=01.12.2026&to_date=2026-12-31&from=2026-11-30T21:00:00Z&to=2026-12-31T21:00:00Z",
		"last day before the first": "?from_date=2026-12-31&to_date=2026-12-01&from=2026-11-30T21:00:00Z&to=2026-12-31T21:00:00Z",
		"instants in another form":  "?from_date=2026-12-01&to_date=2026-12-31&from=2026-12-01&to=2026-12-31",
		"to not after from":         "?from_date=2026-12-01&to_date=2026-12-31&from=2026-12-01T00:00:00Z&to=2026-12-01T00:00:00Z",
	} {
		body := e.call("GET", "/api/v1/calendar"+query, nil).want(e, http.StatusBadRequest)
		if body["error"] != "validation" {
			t.Errorf("%s: error = %v", name, body["error"])
		}
	}

	// Without a session there is no calendar and no event.
	e.logout()
	e.call("GET", december, nil).want(e, http.StatusUnauthorized)
	e.call("POST", "/api/v1/events", allDay("X", "2026-12-10", "2026-12-10")).want(e, http.StatusUnauthorized)
	e.call("GET", eventPath(event), nil).want(e, http.StatusUnauthorized)
}

// A private event whose last member goes away is opened like a board or a card.
func TestDeletingUserOpensWhatOnlyTheySawInEvents(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	masha := e.addMember(mashaName, "Маша")
	e.call("POST", "/api/v1/users", map[string]any{
		"username": "root", "display_name": "Root", "password": mashaPass, "is_admin": true,
	}).want(e, http.StatusCreated)
	root := e.signInAs("root")

	secret := idOf(root.call("POST", "/api/v1/events", map[string]any{
		"title": "Present for masha", "start_at": "2026-12-20", "end_at": "2026-12-20", "all_day": true,
		"visibility": "members",
	}).want(e, http.StatusCreated))
	masha.call("GET", eventPath(secret), nil).want(e, http.StatusNotFound)

	e.call("DELETE", "/api/v1/users/"+strconv.FormatInt(root.id, 10), nil).want(e, http.StatusNoContent)

	body := masha.call("GET", eventPath(secret), nil).want(e, http.StatusOK)
	if body["visibility"] != "all" {
		t.Errorf("the event of the deleted user = %v", body)
	}
	if got := titled(calendarOf(e, masha)["events"]); !equalStrings(got, []string{"Present for masha"}) {
		t.Errorf("masha sees %v", got)
	}
}
