package caldav

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Dominga/cards/internal/ics"
	"github.com/Dominga/cards/internal/zone"
)

// The phone asks for the time zone of a calendar in the namespace of the
// calendar, as askListing says. An account with a zone is told it as the
// definition of the zone; an account without one is told it is not there.
func TestAPhoneIsToldTheZoneOfTheCalendar(t *testing.T) {
	e := newEnv(t)
	res := e.ask("fedor", "PROPFIND", Home, askListing, "Depth: 1", "Brief: t", "Prefer: return=minimal").want(t, http.StatusMultiStatus)
	calendars := listed(t, res)
	for _, path := range []string{EventsPath, TasksPath} {
		told := found(calendars[path], "calendar-timezone")
		if told == nil || told.space != nsCalDAV {
			t.Fatalf("the calendar %s is not told its zone in the namespace of the calendar:\n%s", path, res.body)
		}
		for _, want := range []string{"BEGIN:VTIMEZONE", "TZID:" + fedorZone, "TZOFFSETTO:+0500", "END:VTIMEZONE"} {
			if !strings.Contains(told.text, want) {
				t.Errorf("the zone of %s does not say %q:\n%s", path, want, told.text)
			}
		}
	}

	// An account without a zone: asked plainly, the property is named as missing.
	res = e.ask("lex", "PROPFIND", TasksPath, askListing, "Depth: 0").want(t, http.StatusMultiStatus)
	if told := missing(listed(t, res)[TasksPath], "calendar-timezone"); told == nil || told.space != nsCalDAV {
		t.Errorf("an account without a zone is told %q, want the property missing:\n%s", text(listed(t, res)[TasksPath], "calendar-timezone"), res.body)
	}
	// In the namespace of Apple the time zone of a calendar is a name, not a definition. No name is told: the property is said to be missing, in the namespace it was asked in.
	apple := `<A:propfind xmlns:A="DAV:"><A:prop><B:calendar-timezone xmlns:B="http://apple.com/ns/ical/"/></A:prop></A:propfind>`
	res = e.ask("fedor", "PROPFIND", TasksPath, apple, "Depth: 0").want(t, http.StatusMultiStatus)
	if told := found(listed(t, res)[TasksPath], "calendar-timezone"); told != nil {
		t.Errorf("in the namespace of Apple the zone is told as %q", told.text)
	}
	if told := missing(listed(t, res)[TasksPath], "calendar-timezone"); told == nil || told.space != nsApple {
		t.Errorf("in the namespace of Apple the zone is not named missing:\n%s", res.body)
	}
}

func TestTheTimesOfACardAreToldInTheZoneOfTheAccount(t *testing.T) {
	e := newEnv(t)
	loc, err := zone.Load(fedorZone)
	if err != nil {
		t.Fatal(err)
	}
	ofFedor := ics.Style{Morning: "09:00", Base: base, Zone: loc}
	day, evening := strings.ReplaceAll(dayDue, "-", ""), strings.ReplaceAll(timeDue, "-", "")+"T183000"

	// The reminders: a time and the morning of a day are told on the clock of the zone, and the zone is defined.
	res := e.report("fedor", ics.KindTask).want(t, http.StatusMultiStatus)
	answers := listed(t, res)
	answer := answers[e.task("timed")]
	if answer == nil {
		t.Fatalf("no answer for the card:\n%s", res.body)
	}
	body := text(answer, "calendar-data")
	if want := string(ics.CardTask(e.fresh("timed"), ofFedor).Data); body != want {
		t.Errorf("the reminders hold another object:\n%s", body)
	}
	for _, want := range []string{"BEGIN:VTIMEZONE", "TZID:" + fedorZone, "DUE;TZID=" + fedorZone + ":" + evening, "TRIGGER;VALUE=DATE-TIME;TZID=" + fedorZone + ":" + evening} {
		if !strings.Contains(body, want) {
			t.Errorf("the object does not say %q:\n%s", want, body)
		}
	}
	// The etag is the hash of the body it was told.
	if etag := text(answer, "getetag"); etag != (&ics.Object{Data: []byte(body)}).ETag() {
		t.Errorf("the etag is %s, want the hash of the body", etag)
	}
	if body := text(answers[e.task("day")], "calendar-data"); !strings.Contains(body, "DUE;VALUE=DATE:"+day) || !strings.Contains(body, "TRIGGER;VALUE=DATE-TIME;TZID="+fedorZone+":"+day+"T090000") {
		t.Errorf("a card of a day is told as:\n%s", body)
	}

	// An account without a zone is told a local time, as before, and no zone.
	res = e.report("lex", ics.KindTask).want(t, http.StatusMultiStatus)
	body = text(listed(t, res)[e.task("timed")], "calendar-data")
	if !strings.Contains(body, "DUE:"+evening) || strings.Contains(body, "VTIMEZONE") || strings.Contains(body, "TZID") {
		t.Errorf("an account without a zone is told:\n%s", body)
	}

	// The calendar of the account with a zone stands the card at the moment the time names there: half past six there is half past one by Greenwich.
	res = e.ask("fedor", "REPORT", EventsPath, askSpan(ics.KindEvent, "20260112T133000Z", "20260112T133100Z"), "Depth: 1").want(t, http.StatusMultiStatus)
	e.lists(res, EventsPath, e.card("timed"))
	if body := text(listed(t, res)[EventsPath+ics.Resource(e.card("timed"))], "calendar-data"); !strings.Contains(body, "DTSTART;TZID="+fedorZone+":"+evening) {
		t.Errorf("the calendar tells the card as:\n%s", body)
	}
	// Without a zone the time is read by Greenwich: the same span of time does not hold it.
	res = e.ask("lex", "REPORT", EventsPath, askSpan(ics.KindEvent, "20260112T133000Z", "20260112T133100Z"), "Depth: 1").want(t, http.StatusMultiStatus)
	e.lists(res, EventsPath)

	// A tick is taken in the zone as anywhere else, and the etag is that of the object as the account is told it.
	path := e.task("timed")
	held := e.ask("fedor", "GET", path, "").want(t, http.StatusOK).header.Get("ETag")
	res = e.ask("fedor", "PUT", path, sent(e.cards["timed"], "COMPLETED"), "If-Match: "+held, "Content-Type: text/calendar").want(t, http.StatusNoContent)
	if object := ics.CardTask(e.fresh("timed"), ofFedor); res.header.Get("ETag") != object.ETag() || object.ETag() == held {
		t.Errorf("the etag is %q, want %q, other than %q", res.header.Get("ETag"), object.ETag(), held)
	}
}

func TestAZoneTheServerDoesNotKnowIsLeftOut(t *testing.T) {
	e := newEnv(t)
	e.masha.TimeZone = "Mars/Olympus"
	if err := e.store.UpdateUser(t.Context(), e.masha); err != nil {
		t.Fatal(err)
	}
	// The times are told as a local time, and nothing names a zone.
	res := e.report("masha", ics.KindTask).want(t, http.StatusMultiStatus)
	if body := text(listed(t, res)[e.task("mine")], "calendar-data"); !strings.Contains(body, "TRIGGER;VALUE=DATE-TIME:") || strings.Contains(body, "TZID") || strings.Contains(body, "VTIMEZONE") {
		t.Errorf("a zone the server does not know is told as:\n%s", body)
	}
}
