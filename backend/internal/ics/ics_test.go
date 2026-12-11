package ics

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	ics "github.com/emersion/go-ical"

	"github.com/Dominga/cards/internal/store"
)

const (
	created = "2026-12-01T08:00:00Z"
	base    = "https://cards.example.com"
)

// How objects are written for an account without a zone: its days ring at
// nine, with a link when the server knows its address.
var (
	plain  = Style{Morning: "09:00"}
	linked = Style{Morning: "09:00", Base: base}
)

// lines splits an object into the lines a client reads, after unfolding them.
// Every line must end the way the standard asks, with CRLF and nothing else.
func lines(t *testing.T, data []byte) []string {
	t.Helper()
	raw := string(data)
	if !strings.HasSuffix(raw, "\r\n") || strings.Count(raw, "\n") != strings.Count(raw, "\r\n") {
		t.Fatalf("the object does not end its lines with CRLF:\n%q", raw)
	}
	return strings.Split(strings.ReplaceAll(strings.TrimSuffix(raw, "\r\n"), "\r\n ", ""), "\r\n")
}

// has looks for whole lines in an object.
func has(t *testing.T, data []byte, want ...string) {
	t.Helper()
	all := lines(t, data)
	for _, w := range want {
		if !contains(all, w) {
			t.Errorf("no line %q in:\n%s", w, strings.Join(all, "\n"))
		}
	}
}

func hasNot(t *testing.T, data []byte, prefix string) {
	t.Helper()
	for _, l := range lines(t, data) {
		if strings.HasPrefix(l, prefix) {
			t.Errorf("a line starts with %q in an object that should not have it", prefix)
		}
	}
}

func contains(all []string, line string) bool {
	for _, l := range all {
		if l == line {
			return true
		}
	}
	return false
}

func TestEventLastsWholeDays(t *testing.T) {
	minutes := 1440
	o := Event(&store.Event{
		ID: 7, Title: "Отпуск", Notes: "Взять купальник", StartAt: "2026-12-24", EndAt: "2026-12-30",
		AllDay: true, ReminderMinutes: &minutes, CreatedAt: created,
	}, linked)
	has(t, o.Data,
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Cards//Cards//EN", "CALSCALE:GREGORIAN",
		"BEGIN:VEVENT", "UID:event-7@cards", "DTSTAMP:20261201T080000Z", "SUMMARY:Отпуск", "DESCRIPTION:Взять купальник",
		"DTSTART;VALUE=DATE:20261224", "DTEND;VALUE=DATE:20261231", "STATUS:CONFIRMED",
		"BEGIN:VALARM", "ACTION:DISPLAY", "DESCRIPTION:Отпуск",
		// A day before, at nine in the morning.
		"TRIGGER;VALUE=DATE-TIME:20261223T090000",
		"END:VALARM", "END:VEVENT", "END:VCALENDAR",
		"URL:https://cards.example.com/calendar?event=7",
	)
	if o.UID != "event-7@cards" || o.Kind != KindEvent {
		t.Errorf("the object is %s of kind %s", o.UID, o.Kind)
	}
	// The end of the last day is where the event is over.
	if o.Start.Format(time.RFC3339) != "2026-12-24T00:00:00Z" || o.End.Format(time.RFC3339) != "2026-12-31T00:00:00Z" {
		t.Errorf("the event runs from %s to %s", o.Start, o.End)
	}
}

func TestEventWithATime(t *testing.T) {
	minutes := 60
	o := Event(&store.Event{
		ID: 2, Title: "Кино всей семьёй", Location: "Кинотеатр в торговом центре",
		StartAt: "2026-12-12T16:00:00Z", EndAt: "2026-12-12T18:00:00Z", AllDay: false, ReminderMinutes: &minutes, CreatedAt: created,
	}, plain)
	has(t, o.Data, "DTSTART:20261212T160000Z", "DTEND:20261212T180000Z", "TRIGGER:-PT60M", "LOCATION:Кинотеатр в торговом центре")
	// Without a reminder there is no alarm, and without a public address no link.
	hasNot(t, o.Data, "URL:")
	hasNot(t, Event(&store.Event{ID: 2, Title: "x", StartAt: "2026-12-12T16:00:00Z", EndAt: "2026-12-12T17:00:00Z", CreatedAt: created}, plain).Data, "BEGIN:VALARM")
	if o.Start.UTC() != time.Date(2026, 12, 12, 16, 0, 0, 0, time.UTC) {
		t.Errorf("the event starts at %s", o.Start)
	}
}

func TestTextIsEscapedAndFolded(t *testing.T) {
	title := "Полить цветы; проверить фильтр, и ещё " + strings.Repeat("очень длинный текст ", 8) + "\r\nи новая строка"
	o := Event(&store.Event{ID: 3, Title: title, StartAt: "2026-12-10", EndAt: "2026-12-10", AllDay: true, CreatedAt: created}, plain)

	folded := strings.Split(strings.TrimSuffix(string(o.Data), "\r\n"), "\r\n")
	continued := false
	for i, line := range folded {
		if len(line) > lineLimit {
			t.Errorf("line %d has %d octets: %q", i, len(line), line)
		}
		if i > 0 && strings.HasPrefix(line, " ") {
			continued = true
			// The line before was cut because it was full.
			if len(folded[i-1]) != lineLimit {
				t.Errorf("line %d was folded early, after %d octets", i-1, len(folded[i-1]))
			}
		}
	}
	if !continued {
		t.Error("a long text was not folded")
	}

	// A reader gets the text back whole.
	cal, err := ics.NewDecoder(bytes.NewReader(o.Data)).Decode()
	if err != nil {
		t.Fatal(err)
	}
	summary, _ := cal.Children[0].Props.Get(ics.PropSummary).Text()
	if summary != strings.ReplaceAll(title, "\r\n", "\n") {
		t.Errorf("the title read back as %q", summary)
	}
}

func TestCardEvent(t *testing.T) {
	// Whole days, from the day it starts to the day it is due.
	o := CardEvent(&store.Card{ID: 4, BoardID: 1, Title: "Полить цветы", StartDate: "2026-12-10", DueDate: "2026-12-12"}, plain)
	has(t, o.Data, "UID:card-4@cards", "DTSTART;VALUE=DATE:20261210", "DTEND;VALUE=DATE:20261213")
	// One day, the next one excluded.
	o = CardEvent(&store.Card{ID: 4, Title: "x", DueDate: "2026-12-12"}, plain)
	has(t, o.Data, "DTSTART;VALUE=DATE:20261212", "DTEND;VALUE=DATE:20261213")
	// A card due at a time is on the calendar for an hour from it.
	o = CardEvent(&store.Card{ID: 5, BoardID: 1, Title: "Оплатить", DueDate: "2026-12-12", DueTime: "18:00"}, linked)
	has(t, o.Data, "DTSTART:20261212T180000", "DTEND:20261212T190000", "URL:https://cards.example.com/boards/1?card=5")
	// From a time to a time.
	o = CardEvent(&store.Card{ID: 6, BoardID: 1, Title: "x", StartDate: "2026-12-10", StartTime: "09:00", DueDate: "2026-12-12", DueTime: "10:30"}, plain)
	has(t, o.Data, "DTSTART:20261210T090000", "DTEND:20261212T103000")
	// The labels of the card are its categories.
	o = CardEvent(&store.Card{ID: 6, BoardID: 1, Title: "x", DueDate: "2026-12-12", Labels: []store.Label{{Name: "Дом"}, {Name: "Срочно, деньги"}}}, plain)
	has(t, o.Data, "CATEGORIES:Дом,Срочно\\, деньги")
}

func TestCardTask(t *testing.T) {
	card := &store.Card{ID: 8, BoardID: 1, Title: "Оплатить коммунальные счета", DueDate: "2026-12-12", CreatedAt: created}

	// A task due on a day rings in the morning of that day.
	o := CardTask(card, plain)
	has(t, o.Data, "BEGIN:VTODO", "UID:card-8@cards", "SUMMARY:Оплатить коммунальные счета", "DUE;VALUE=DATE:20261212",
		"STATUS:NEEDS-ACTION", "PERCENT-COMPLETE:0", "BEGIN:VALARM", "TRIGGER;VALUE=DATE-TIME:20261212T090000", "END:VTODO")
	// The morning is a setting of the server.
	o = CardTask(card, Style{Morning: "10:30"})
	has(t, o.Data, "TRIGGER;VALUE=DATE-TIME:20261212T103000")

	// A task due at a time rings at that time. The time is a local one, with no zone.
	o = CardTask(&store.Card{ID: 9, BoardID: 1, Title: "Записаться к стоматологу", DueDate: "2026-12-17", DueTime: "10:30", CreatedAt: created}, plain)
	has(t, o.Data, "DUE:20261217T103000", "TRIGGER;VALUE=DATE-TIME:20261217T103000")

	// A completed task says so and rings no more.
	o = CardTask(&store.Card{ID: 10, BoardID: 1, Title: "Вернуть книги", DueDate: "2026-12-08", DoneAt: "2026-12-10T07:30:00Z", CreatedAt: created}, plain)
	has(t, o.Data, "STATUS:COMPLETED", "PERCENT-COMPLETE:100", "COMPLETED:20261210T073000Z")
	hasNot(t, o.Data, "BEGIN:VALARM")
	if o.Kind != KindTask {
		t.Errorf("the kind of a task is %s", o.Kind)
	}
}

func TestETagIsTheHashOfTheBody(t *testing.T) {
	card := &store.Card{ID: 8, BoardID: 1, Title: "Оплатить коммунальные счета", DueDate: "2026-12-12", CreatedAt: created}
	first := CardTask(card, plain)
	again := CardTask(card, plain)
	other := CardTask(&store.Card{ID: 8, BoardID: 1, Title: "Оплатить все счета", DueDate: "2026-12-12", CreatedAt: created}, plain)
	if first.ETag() != again.ETag() || first.ETag() == other.ETag() {
		t.Errorf("the same data gives %q and %q, other data gives %q", first.ETag(), again.ETag(), other.ETag())
	}
	if !regexp.MustCompile(`^"[0-9a-f]{32}"$`).MatchString(first.ETag()) {
		t.Errorf("an ETag looks like %q", first.ETag())
	}
}

// taskBody is a calendar a client sends back, with the properties given on its task.
func taskBody(props ...string) []byte {
	lines := append([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Example//Example//EN", "BEGIN:VTODO"}, props...)
	return []byte(strings.Join(append(lines, "END:VTODO", "END:VCALENDAR"), "\r\n") + "\r\n")
}

func TestReadTaskSeesItDoneThreeWays(t *testing.T) {
	for _, prop := range []string{"STATUS:COMPLETED", "COMPLETED:20261210T073000Z", "PERCENT-COMPLETE:100"} {
		task, err := ReadTask(taskBody("UID:card-8@cards", prop))
		if err != nil || task.UID != "card-8@cards" || !task.Done || !task.Says {
			t.Errorf("%s: read %+v, %v", prop, task, err)
		}
	}
}

func TestReadTaskSeesItOpenAgain(t *testing.T) {
	for _, prop := range []string{"STATUS:NEEDS-ACTION", "STATUS:IN-PROCESS", "PERCENT-COMPLETE:0", "status:needs-action"} {
		task, err := ReadTask(taskBody("UID:card-8@cards", prop))
		if err != nil || task.Done || !task.Says {
			t.Errorf("%s: read %+v, %v", prop, task, err)
		}
	}
}

func TestReadTaskReadsWhatWasFolded(t *testing.T) {
	body := []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VTODO\r\nUID:card-8@cards\r\nSTAT\r\n US:COMPLETED\r\nSUMMARY:Оплатить\r\n  счёт\r\nEND:VTODO\r\nEND:VCALENDAR\r\n")
	task, err := ReadTask(body)
	if err != nil || !task.Done || task.UID != "card-8@cards" {
		t.Errorf("read %+v, %v", task, err)
	}
}

func TestReadTaskWhenNothingIsSaid(t *testing.T) {
	task, err := ReadTask(taskBody("UID:card-8@cards", "SUMMARY:Оплатить счёт"))
	if err != nil || task.Says {
		t.Errorf("a task without a state read as %+v, %v", task, err)
	}
}

func TestReadTaskRefusesWhatIsNotOne(t *testing.T) {
	if _, err := ReadTask([]byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")); !errors.Is(err, ErrNoTask) {
		t.Errorf("a calendar without a task: %v", err)
	}
	if _, err := ReadTask([]byte("not a calendar")); err == nil {
		t.Error("something that is not a calendar reads as a task")
	}
	// A task written here reads back with the same state.
	done := CardTask(&store.Card{ID: 8, BoardID: 1, Title: "x", DueDate: "2026-12-12", DoneAt: created, CreatedAt: created}, plain)
	task, err := ReadTask(done.Data)
	if err != nil || !task.Done || task.UID != "card-8@cards" {
		t.Errorf("a task written here reads back as %+v, %v", task, err)
	}
}

func TestSplitUID(t *testing.T) {
	for uid, want := range map[string]struct {
		kind string
		id   int64
	}{
		"event-12@cards": {KindEvent, 12},
		"card-34@cards":  {KindTask, 34},
	} {
		kind, id, err := SplitUID(uid)
		if err != nil || kind != want.kind || id != want.id {
			t.Errorf("SplitUID(%q) = %s, %d, %v", uid, kind, id, err)
		}
	}
	for _, uid := range []string{"", "board-3@cards", "card-x@cards", "card-3@example", "card-@cards", "card-0@cards", "cards-3@cards"} {
		if _, _, err := SplitUID(uid); !errors.Is(err, ErrNoID) {
			t.Errorf("SplitUID(%q) = %v, want ErrNoID", uid, err)
		}
	}
}

func TestObjectsInATimeRange(t *testing.T) {
	trip := Event(&store.Event{ID: 7, Title: "Отпуск", StartAt: "2026-12-24", EndAt: "2026-12-30", AllDay: true, CreatedAt: created}, plain)
	day := func(d string) time.Time { return instant(d) }
	for _, tc := range []struct {
		from, to string
		want     bool
	}{
		{"2026-12-01T00:00:00Z", "2026-12-25T00:00:00Z", true},
		{"2026-12-30T00:00:00Z", "2027-01-15T00:00:00Z", true},
		{"2026-12-01T00:00:00Z", "2026-12-24T00:00:00Z", false},
		{"2026-12-31T00:00:00Z", "2027-01-15T00:00:00Z", false},
		{"2027-01-01T00:00:00Z", "2027-02-01T00:00:00Z", false},
	} {
		if got := trip.In(day(tc.from), day(tc.to)); got != tc.want {
			t.Errorf("the trip from %s to %s: in = %v, want %v", tc.from, tc.to, got, tc.want)
		}
	}
	// A task is never left out by a time range.
	task := CardTask(&store.Card{ID: 8, BoardID: 1, Title: "x", DueDate: "2026-12-12", CreatedAt: created}, plain)
	if !task.In(day("2027-01-01T00:00:00Z"), day("2027-02-01T00:00:00Z")) {
		t.Error("a task is left out of a time range")
	}
}
