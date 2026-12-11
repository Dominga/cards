package caldav

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Dominga/cards/internal/ics"
	"github.com/Dominga/cards/internal/store"
)

func TestAPhoneFindsItsCalendars(t *testing.T) {
	e := newEnv(t)

	// It asks what the server speaks before it sends a name.
	res := e.ask("", "OPTIONS", "/", "").want(t, http.StatusOK)
	if res.header.Get("DAV") != capabilities {
		t.Errorf("DAV is %q", res.header.Get("DAV"))
	}
	if res.header.Get("Allow") != "OPTIONS, PROPFIND" {
		t.Errorf("Allow is %q", res.header.Get("Allow"))
	}

	// Then it asks the root for the principal...
	res = e.ask("lex", "PROPFIND", "/", askPrincipal, "Depth: 0").want(t, http.StatusMultiStatus)
	if !strings.HasPrefix(res.header.Get("Content-Type"), "application/xml") {
		t.Errorf("Content-Type is %q", res.header.Get("Content-Type"))
	}
	root := listed(t, res)["/"]
	if root == nil {
		t.Fatalf("no answer for the root:\n%s", res.body)
	}
	if href := dig(found(root, "current-user-principal"), "href"); href == nil || href.text != Home {
		t.Errorf("the principal is %q", text(root, "current-user-principal"))
	}
	if dig(found(root, "resourcetype"), "collection") == nil {
		t.Errorf("the root does not say it is a collection:\n%s", res.body)
	}

	// ...and follows the well-known address to the home of the calendars.
	for _, path := range []string{"/.well-known/caldav", "/caldav"} {
		res := e.ask("lex", "PROPFIND", path, askPrincipal, "Depth: 0").want(t, http.StatusPermanentRedirect)
		if res.header.Get("Location") != Home {
			t.Errorf("%s leads to %q", path, res.header.Get("Location"))
		}
	}
	// A client that follows the redirect lands in the home, with its method.
	res = e.send(e.follow, "lex", "PROPFIND", e.srv.URL+"/.well-known/caldav", askPrincipal, "Depth: 0")
	res.want(t, http.StatusMultiStatus)
	if listed(t, res)[Home] == nil {
		t.Errorf("the well-known address does not lead to the home:\n%s", res.body)
	}

	// The home says where the calendars are...
	res = e.ask("lex", "PROPFIND", Home, askHome, "Depth: 0").want(t, http.StatusMultiStatus)
	home := listed(t, res)[Home]
	if href := dig(found(home, "calendar-home-set"), "href"); href == nil || href.text != Home {
		t.Errorf("the home of the calendars is %q", text(home, "calendar-home-set"))
	}

	// ...and what lies in them: the calendar, which only reads, and the
	// reminders, which take the tick off a task.
	res = e.ask("lex", "PROPFIND", Home, askCalendars, "Depth: 1").want(t, http.StatusMultiStatus)
	if got := order(t, res); !slices.Equal(got, []string{Home, EventsPath, TasksPath}) {
		t.Errorf("the home lists %v", got)
	}
	calendars := listed(t, res)
	calendar := calendars[EventsPath]
	if calendar == nil {
		t.Fatalf("no answer for the calendar:\n%s", res.body)
	}
	if dig(found(calendar, "resourcetype"), "calendar") == nil {
		t.Errorf("the calendar is not said to be one:\n%s", res.body)
	}
	if got := text(calendar, "displayname"); got != "Cards: Календарь" {
		t.Errorf("the calendar is called %q", got)
	}
	if got := dig(found(calendar, "supported-calendar-component-set"), "comp").attr("name"); got != ics.KindEvent {
		t.Errorf("the calendar holds %s", got)
	}
	if got := privileges(calendar); got != "read" {
		t.Errorf("the calendar may be %s", got)
	}
	tasks := calendars[TasksPath]
	if tasks == nil {
		t.Fatalf("no answer for the reminders:\n%s", res.body)
	}
	if got := text(tasks, "displayname"); got != "Cards: Напоминания" {
		t.Errorf("the reminders are called %q", got)
	}
	if got := dig(found(tasks, "supported-calendar-component-set"), "comp").attr("name"); got != ics.KindTask {
		t.Errorf("the reminders hold %s", got)
	}
	if got := privileges(tasks); got != "read write write-content" {
		t.Errorf("the reminders may be %s", got)
	}
	// A client tells whether anything changed from the ctag. It asks for it
	// in a namespace of its own and gets it back in the same one.
	ctag := found(tasks, "getctag")
	if ctag == nil || ctag.text != strconv.FormatInt(e.ctag(), 10) {
		t.Errorf("the ctag is %q, want %d", text(tasks, "getctag"), e.ctag())
	}
	if ctag != nil && ctag.space != "http://calendarserver.org/ns/" {
		t.Errorf("the ctag is answered in the namespace %q", ctag.space)
	}
	// There is no token to synchronize by: a client that saw one would ask
	// for changes in a way the server does not answer.
	if !lacks(tasks, "sync-token") {
		t.Errorf("the reminders claim a sync token:\n%s", res.body)
	}

	// The names follow the language of the account.
	res = e.ask("masha", "PROPFIND", Home, askCalendars, "Depth: 1").want(t, http.StatusMultiStatus)
	calendars = listed(t, res)
	if got := text(calendars[EventsPath], "displayname"); got != "Cards: Calendar" {
		t.Errorf("for Masha the calendar is called %q", got)
	}
	if got := text(calendars[TasksPath], "displayname"); got != "Cards: Reminders" {
		t.Errorf("for Masha the reminders are called %q", got)
	}
}

func TestAPhoneIsToldAboutItself(t *testing.T) {
	e := newEnv(t)
	if len(askOwn) != 819 {
		t.Errorf("the body is %d bytes, want the 819 a phone sends", len(askOwn))
	}

	// A phone asks about the account with Brief and Prefer set, so as to hear
	// only of the properties there are, and the answer says that it listened.
	res := e.ask("lex", "PROPFIND", Home, askOwn, "Depth: 0", "Brief: t", "Prefer: return=minimal")
	res.want(t, http.StatusMultiStatus)
	home := listed(t, res)[Home]
	if home == nil {
		t.Fatalf("no answer for the home:\n%s", res.body)
	}
	if got := res.header.Get("Preference-Applied"); got != "return=minimal" {
		t.Errorf("Preference-Applied is %q", got)
	}
	// The home is the principal of the user: it says where the calendars are
	// and by what address the user is known.
	for name, want := range map[string]string{
		"calendar-home-set": Home, "calendar-user-address-set": Home, "current-user-principal": Home,
		"principal-URL": Home, "principal-collection-set": Home,
	} {
		if got := leadsTo(home, name); got != want {
			t.Errorf("%s leads to %q, want %q", name, got, want)
		}
	}
	if got := text(home, "displayname"); got != "Cards" {
		t.Errorf("the home is called %q", got)
	}
	// Each property comes back in the namespace it was asked in.
	for name, want := range map[string]string{
		"calendar-home-set": nsCalDAV, "calendar-user-address-set": nsCalDAV, "principal-URL": nsDAV,
		"principal-collection-set": nsDAV, "supported-report-set": nsDAV,
	} {
		if p := found(home, name); p == nil {
			t.Errorf("%s is not answered:\n%s", name, res.body)
		} else if p.space != want {
			t.Errorf("%s is answered in %q, want %q", name, p.space, want)
		}
	}
	// The reports are named as RFC 3253 says: supported-report and report are
	// of DAV, and only the report itself may be of the calendar namespace.
	var reports []string
	for _, one := range found(home, "supported-report-set").all("supported-report") {
		report := one.get("report")
		if one.space != nsDAV || report == nil || report.space != nsDAV || len(report.children) != 1 {
			t.Errorf("a report is named amiss:\n%s", res.body)
			continue
		}
		kind := report.children[0]
		reports = append(reports, kind.space+kind.name)
	}
	slices.Sort(reports)
	want := []string{nsDAV + "expand-property", nsDAV + "principal-property-search", nsDAV + "principal-search-property-set",
		nsCalDAV + "calendar-multiget", nsCalDAV + "calendar-query"}
	slices.Sort(want)
	if !slices.Equal(reports, want) {
		t.Errorf("the reports are %v, want %v", reports, want)
	}
	// What the home has not is not spoken of at all.
	for _, name := range []string{"schedule-inbox-URL", "schedule-outbox-URL", "dropbox-home-URL", "notification-URL",
		"email-address-set", "resource-id", "max-attendees-per-instance"} {
		if found(home, name) != nil || missing(home, name) != nil {
			t.Errorf("the home speaks of %s, which it has not:\n%s", name, res.body)
		}
	}

	// Asked plainly, the answer names every property that is missing, in the
	// namespace it was asked in.
	res = e.ask("lex", "PROPFIND", Home, askOwn, "Depth: 0").want(t, http.StatusMultiStatus)
	home = listed(t, res)[Home]
	if got := res.header.Get("Preference-Applied"); got != "" {
		t.Errorf("Preference-Applied is %q", got)
	}
	if leadsTo(home, "calendar-user-address-set") != Home {
		t.Errorf("the user has no address:\n%s", res.body)
	}
	for name, want := range map[string]string{
		"schedule-inbox-URL": nsCalDAV, "schedule-outbox-URL": nsCalDAV, "max-attendees-per-instance": nsCalDAV,
		"dropbox-home-URL": nsCTag, "notification-URL": nsCTag, "email-address-set": nsCTag, "resource-id": nsDAV,
	} {
		p := missing(home, name)
		if p == nil {
			t.Errorf("%s is not named as missing:\n%s", name, res.body)
		} else if p.space != want {
			t.Errorf("%s is missing in %q, want %q", name, p.space, want)
		}
	}

	// The home is said to be the principal; the root of the site is a
	// collection that points at it and speaks of nothing else of the user.
	res = e.ask("lex", "PROPFIND", Home, askPrincipal, "Depth: 0").want(t, http.StatusMultiStatus)
	if dig(found(listed(t, res)[Home], "resourcetype"), "principal") == nil {
		t.Errorf("the home is not said to be a principal:\n%s", res.body)
	}
	res = e.ask("lex", "PROPFIND", "/", askHome, "Depth: 0").want(t, http.StatusMultiStatus)
	root := listed(t, res)["/"]
	if dig(found(root, "resourcetype"), "principal") != nil || leadsTo(root, "current-user-principal") != Home ||
		found(root, "calendar-home-set") != nil || found(root, "calendar-user-address-set") != nil {
		t.Errorf("the root speaks of the user as the principal would:\n%s", res.body)
	}

	// A report is answered the same way: asked briefly, it speaks of what the
	// objects have; asked plainly, it names the rest as missing.
	res = e.ask("lex", "REPORT", TasksPath, askLanguage, "Depth: 1", "Brief: t").want(t, http.StatusMultiStatus)
	if got := res.header.Get("Preference-Applied"); got != "return=minimal" {
		t.Errorf("Preference-Applied is %q", got)
	}
	for href, r := range listed(t, res) {
		if found(r, "getetag") == nil || missing(r, "getcontentlanguage") != nil {
			t.Errorf("%s is answered amiss:\n%s", href, res.body)
		}
	}
	res = e.ask("lex", "REPORT", TasksPath, askLanguage, "Depth: 1").want(t, http.StatusMultiStatus)
	if res.header.Get("Preference-Applied") != "" {
		t.Errorf("Preference-Applied is %q", res.header.Get("Preference-Applied"))
	}
	for href, r := range listed(t, res) {
		if found(r, "getetag") == nil || missing(r, "getcontentlanguage") == nil {
			t.Errorf("%s is answered amiss:\n%s", href, res.body)
		}
	}
}

func TestTheCalendarHoldsEventsAndOpenCards(t *testing.T) {
	e := newEnv(t)

	res := e.ask("lex", "REPORT", EventsPath, askSpan(ics.KindEvent, "20260101T000000Z", "20260301T000000Z"), "Depth: 1")
	res.want(t, http.StatusMultiStatus)
	// A finished card is off the calendar, and a card without a day was never on it.
	e.lists(res, EventsPath, e.card("day"), e.card("timed"), e.card("mine"), e.card("weekly"),
		e.happening(e.picnic), e.happening(e.holiday))

	// Every object comes with the etag of its body...
	answer := listed(t, res)[EventsPath+ics.Resource(e.card("day"))]
	if answer == nil {
		t.Fatalf("no answer for the card:\n%s", res.body)
	}
	body := text(answer, "calendar-data")
	if etag := text(answer, "getetag"); etag != (&ics.Object{Data: []byte(body)}).ETag() {
		t.Errorf("the etag is %s, want the hash of the body", etag)
	}
	// ...and the body is the object as the server writes it, line by line.
	if body != string(ics.CardEvent(e.fresh("day"), ics.Style{Morning: "09:00", Base: base}).Data) {
		t.Errorf("the calendar holds another object:\n%s", body)
	}
	if got := text(answer, "getcontenttype"); got != calendarType {
		t.Errorf("the object is of type %q", got)
	}

	// A span of time holds only what runs through it.
	res = e.ask("lex", "REPORT", EventsPath, askSpan(ics.KindEvent, "20260112T000000Z", "20260114T000000Z"), "Depth: 1")
	res.want(t, http.StatusMultiStatus)
	e.lists(res, EventsPath, e.card("timed"), e.happening(e.picnic))

	// What is private stays with its members, and a board of one's own is on
	// its owner's calendar alone.
	res = e.ask("masha", "REPORT", EventsPath, askSpan(ics.KindEvent, "20260101T000000Z", "20260301T000000Z"), "Depth: 1")
	res.want(t, http.StatusMultiStatus)
	e.lists(res, EventsPath, e.card("day"), e.card("timed"), e.card("mine"), e.card("theirs"), e.card("weekly"),
		ics.CardUID(e.secret.ID), e.happening(e.picnic), e.happening(e.holiday), e.happening(e.own))
	e.lists(e.report("lex", ics.KindEvent), EventsPath, e.card("day"), e.card("timed"), e.card("mine"), e.card("weekly"),
		e.happening(e.picnic), e.happening(e.holiday))
}

func TestTheRemindersHoldTheCardsWithADueDay(t *testing.T) {
	e := newEnv(t)

	res := e.ask("lex", "PROPFIND", TasksPath, askObjects, "Depth: 1").want(t, http.StatusMultiStatus)
	// The collection itself comes first, and then only the cards with a day.
	if got := order(t, res); got[0] != TasksPath {
		t.Errorf("the collection is not the first answer: %v", got)
	}
	e.lists(res, TasksPath, e.card("day"), e.card("timed"), e.card("mine"), e.card("weekly"), e.card("finished"))
	// The one that was finished stays a while and says so, with its day.
	answer := listed(t, res)[e.task("finished")]
	if answer == nil {
		t.Fatalf("no answer for the finished card:\n%s", res.body)
	}
	if data := text(answer, "calendar-data"); !strings.Contains(data, "STATUS:COMPLETED\r\n") ||
		!strings.Contains(data, "DUE;VALUE=DATE:20260108\r\n") {
		t.Errorf("the finished task is:\n%s", data)
	}

	// Masha asks for the cards she is a member of only: the private one that is
	// hers, and the family one she takes part in. A card of her own board is not
	// hers while she is not a member of it.
	res = e.ask("masha", "PROPFIND", TasksPath, askObjects, "Depth: 1").want(t, http.StatusMultiStatus)
	e.lists(res, TasksPath, e.card("mine"), e.card("theirs"))

	// A report without a span asks for all of them the same way.
	e.lists(e.report("lex", ics.KindTask), TasksPath, e.card("day"), e.card("timed"), e.card("mine"),
		e.card("weekly"), e.card("finished"))
}

func TestAMultigetReturnsTheObjectsItNames(t *testing.T) {
	e := newEnv(t)
	ask := `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<C:calendar-multiget xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">
  <D:prop>
    <D:getetag/>
    <C:calendar-data/>
  </D:prop>
  <D:href>` + e.task("day") + `</D:href>
  <D:href>` + e.srv.URL + e.task("timed") + `</D:href>
  <D:href>/caldav/tasks/card-9999@cards.ics</D:href>
</C:calendar-multiget>`

	res := e.ask("lex", "REPORT", TasksPath, ask, "Depth: 0").want(t, http.StatusMultiStatus)
	answers := listed(t, res)
	// The second one was named by its full address, as a client may.
	for _, href := range []string{e.task("day"), e.task("timed")} {
		if answer := answers[href]; answer == nil || found(answer, "calendar-data") == nil {
			t.Errorf("nothing came back for %s:\n%s", href, res.body)
		}
	}
	// What is not there says so: that is how a client learns that an object is gone.
	status := dig(answers["/caldav/tasks/card-9999@cards.ics"], "status")
	if status == nil || !strings.Contains(status.text, "404") {
		t.Errorf("an object that is gone is answered %q", status.text)
	}
}

func TestAnObjectIsReadAsItIsKept(t *testing.T) {
	e := newEnv(t)
	path := e.event(e.picnic)
	res := e.ask("lex", "GET", path, "").want(t, http.StatusOK)
	picnic, err := e.store.EventByID(t.Context(), e.picnic.ID, e.lex.ID)
	if err != nil {
		t.Fatal(err)
	}
	object := ics.Event(picnic, ics.Style{Morning: "09:00", Base: base})
	if res.body != string(object.Data) {
		t.Errorf("the object is another one:\n%s", res.body)
	}
	if res.header.Get("ETag") != object.ETag() {
		t.Errorf("the etag is %q, want %q", res.header.Get("ETag"), object.ETag())
	}
	if res.header.Get("Content-Type") != calendarType {
		t.Errorf("the object is of type %q", res.header.Get("Content-Type"))
	}

	// With the etag it has, a client is told it has the object already.
	res = e.ask("lex", "GET", path, "", "If-None-Match: "+object.ETag()).want(t, http.StatusNotModified)
	if res.body != "" {
		t.Errorf("a 304 came with a body:\n%s", res.body)
	}
	// HEAD names the object and sends nothing of it.
	res = e.ask("lex", "HEAD", path, "").want(t, http.StatusOK)
	if res.body != "" || res.header.Get("ETag") != object.ETag() {
		t.Errorf("HEAD sent %q with the etag %q", res.body, res.header.Get("ETag"))
	}

	// An address of what is not there, or not for this user, has nothing.
	for _, path := range []string{
		EventsPath + "card-9999@cards.ics",              // never made
		EventsPath + ics.Resource(e.card("finished")),   // a finished card
		EventsPath + ics.Resource(e.card("undated")),    // a card without a day
		e.task("undated"),                               // the same, among the tasks
		TasksPath + ics.Resource(e.happening(e.picnic)), // an event among the tasks
		Home + "nowhere.ics",
	} {
		e.ask("lex", "GET", path, "").want(t, http.StatusNotFound)
	}
	// What is private stays with its members.
	e.ask("lex", "GET", e.task("theirs"), "").want(t, http.StatusNotFound)
	e.ask("lex", "GET", e.event(e.own), "").want(t, http.StatusNotFound)
	e.ask("masha", "GET", e.task("theirs"), "").want(t, http.StatusOK)
}

func TestATaskIsMarkedDone(t *testing.T) {
	e := newEnv(t)
	path := e.task("day")

	before := e.ctag()
	held := e.ask("lex", "GET", path, "").want(t, http.StatusOK).header.Get("ETag")
	res := e.ask("lex", "PUT", path, sent(e.cards["day"], "COMPLETED"), "If-Match: "+held, "Content-Type: text/calendar")
	res.want(t, http.StatusNoContent)
	card := e.fresh("day")
	if !card.Done() {
		t.Fatal("the card is not done")
	}
	// The etag is that of what the server made of the card, and of nothing the client sent.
	object := ics.CardTask(card, ics.Style{Morning: "09:00", Base: base})
	if res.header.Get("ETag") != object.ETag() || object.ETag() == held {
		t.Errorf("the etag is %q, want %q, other than %q", res.header.Get("ETag"), object.ETag(), held)
	}
	if res.body != "" {
		t.Errorf("a 204 came with a body:\n%s", res.body)
	}
	// The counter moved: a client that compares the ctag asks what changed.
	if e.ctag() == before {
		t.Errorf("the ctag did not move from %d", before)
	}

	// Among the tasks it stays, completed...
	res = e.report("lex", ics.KindTask).want(t, http.StatusMultiStatus)
	e.lists(res, TasksPath, e.card("day"), e.card("timed"), e.card("mine"), e.card("weekly"), e.card("finished"))
	answer := listed(t, res)[path]
	if answer == nil {
		t.Fatalf("the finished task is gone from the reminders:\n%s", res.body)
	}
	if data := text(answer, "calendar-data"); data != string(object.Data) {
		t.Errorf("the finished task is:\n%s", data)
	}
	if got := text(answer, "getetag"); got != object.ETag() {
		t.Errorf("the etag of the finished task is %s", got)
	}
	// ...and it is off the calendar.
	e.lists(e.report("lex", ics.KindEvent), EventsPath, e.card("timed"), e.card("mine"), e.card("weekly"),
		e.happening(e.picnic), e.happening(e.holiday))
}

func TestATaskIsOpenedBack(t *testing.T) {
	e := newEnv(t)
	path := e.task("finished")

	held := e.ask("lex", "GET", path, "").want(t, http.StatusOK).header.Get("ETag")
	e.ask("lex", "PUT", path, sent(e.cards["finished"], "NEEDS-ACTION"), "If-Match: "+held).want(t, http.StatusNoContent)
	if e.fresh("finished").Done() {
		t.Error("the card is still done")
	}
	// It is back on the calendar, as the card it is.
	res := e.report("lex", ics.KindEvent).want(t, http.StatusMultiStatus)
	e.lists(res, EventsPath, e.card("day"), e.card("timed"), e.card("finished"), e.card("mine"), e.card("weekly"),
		e.happening(e.picnic), e.happening(e.holiday))
}

func TestAChangeOtherThanCompletionIsNotTaken(t *testing.T) {
	e := newEnv(t)
	path := e.task("timed")
	before := e.ctag()
	kept := e.ask("lex", "GET", path, "").want(t, http.StatusOK)

	// A phone sends the task back with another name and another day, as open
	// as it was.
	res := e.ask("lex", "PUT", path, sent(e.cards["timed"], "NEEDS-ACTION", "SUMMARY:Оплатить всё", "DUE:20270202T100000"),
		"If-Match: "+kept.header.Get("ETag")).want(t, http.StatusOK)
	// The client is answered with success, and with the object as the server
	// keeps it...
	if res.body != kept.body || res.header.Get("Content-Type") != calendarType {
		t.Errorf("the client is given another object:\n%s", res.body)
	}
	// ...but without an etag, so that it does not take its own copy for the
	// current one. A finished task that is renamed is answered the same way.
	if res.header.Get("ETag") != "" {
		t.Errorf("the answer carries the etag %q", res.header.Get("ETag"))
	}
	res = e.ask("lex", "PUT", e.task("finished"), sent(e.cards["finished"], "COMPLETED", "SUMMARY:Другое")).want(t, http.StatusOK)
	if res.header.Get("ETag") != "" {
		t.Errorf("the answer carries the etag %q", res.header.Get("ETag"))
	}

	// Nothing of it reached the board, and the counter says so.
	card := e.fresh("timed")
	if card.Title != "Оплатить счета" || card.DueDate != timeDue || card.Done() {
		t.Errorf("the card was changed: %q, due %s", card.Title, card.DueDate)
	}
	if !e.fresh("finished").Done() {
		t.Error("the finished card was opened")
	}
	if e.ctag() != before {
		t.Errorf("the ctag moved from %d to %d", before, e.ctag())
	}
}

func TestARepeatingTaskMakesTheNextOne(t *testing.T) {
	e := newEnv(t)
	path := e.task("weekly")
	before := names(t, e.report("lex", ics.KindTask), TasksPath)

	// What the board does with a repeating card, the phone does too.
	e.ask("lex", "PUT", path, sent(e.cards["weekly"], "COMPLETED")).want(t, http.StatusNoContent)
	after := names(t, e.report("lex", ics.KindTask), TasksPath)
	var made []string
	for _, uid := range after {
		if !slices.Contains(before, uid) {
			made = append(made, uid)
		}
	}
	if len(made) != 1 {
		t.Fatalf("the tasks made: %v, from %v to %v", made, before, after)
	}
	_, id, err := ics.SplitUID(made[0])
	if err != nil {
		t.Fatal(err)
	}
	next, err := e.store.CardByID(t.Context(), id, e.lex.ID)
	if err != nil {
		t.Fatal(err)
	}
	if next.Title != "Убрать квартиру" || next.Recurrence != "FREQ=WEEKLY;BYDAY=SA" || next.Done() || next.DueDate <= weekDue {
		t.Errorf("the next task is %q, due %s, repeating %q", next.Title, next.DueDate, next.Recurrence)
	}

	// Opened back, the next one goes away again.
	e.ask("lex", "PUT", path, sent(e.cards["weekly"], "NEEDS-ACTION")).want(t, http.StatusNoContent)
	if got := names(t, e.report("lex", ics.KindTask), TasksPath); !slices.Equal(got, before) {
		t.Errorf("the reminders are %v, want %v", got, before)
	}
}

func TestWhatMayNotChangeIsRefused(t *testing.T) {
	e := newEnv(t)
	task := e.task("day")
	before := e.ctag()
	held := e.ask("lex", "GET", task, "").want(t, http.StatusOK).header.Get("ETag")

	// The calendar only reads, a client makes no task of its own, and a task
	// is not changed by anything but its completion.
	for _, r := range []struct{ method, path, body string }{
		{"PUT", e.event(e.picnic), string(ics.Event(e.picnic, ics.Style{Morning: "09:00", Base: base}).Data)},
		{"PUT", EventsPath, string(ics.CardEvent(e.cards["day"], ics.Style{Morning: "09:00", Base: base}).Data)},
		{"PUT", EventsPath + "card-9999@cards.ics", sent(e.cards["day"], "COMPLETED", "UID:card-9999@cards")},
		{"PUT", task, sent(e.cards["day"], "COMPLETED", "UID:card-9@cards")},
		{"PUT", TasksPath + "card-9999@cards.ics", sent(e.cards["day"], "COMPLETED", "UID:card-9999@cards")},
		{"PUT", TasksPath, sent(e.cards["day"], "COMPLETED")},
		{"PUT", task, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:card-1@cards\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"},
		{"PUT", task, "This is not a calendar."},
		{"DELETE", task, ""},
		{"MKCALENDAR", Home + "extra/", makeCalendar},
		{"MKCOL", Home + "extra/", ""},
		{"POST", TasksPath, ""},
	} {
		res := e.ask("lex", r.method, r.path, r.body, "If-Match: "+held)
		if res.status != http.StatusForbidden {
			t.Errorf("%s %s: status %d, want 403", r.method, r.path, res.status)
		}
	}

	// A change to the properties of a calendar is refused one property at a
	// time: each is said to be protected, which a client takes as final. The
	// name stays, whether it is set or taken off, and neither the home nor an
	// object has a property a client may change, not even the place of a list.
	for _, r := range []struct{ path, body, name, space string }{
		{TasksPath, propertyUpdate, "displayname", nsDAV}, {TasksPath, takeOff, "displayname", nsDAV},
		{EventsPath, propertyUpdate, "displayname", nsDAV}, {Home, propertyUpdate, "displayname", nsDAV},
		{Home, askOrder, "calendar-order", nsApple}, {task, propertyUpdate, "displayname", nsDAV},
		{task, askOrder, "calendar-order", nsApple},
	} {
		res := e.ask("lex", "PROPPATCH", r.path, r.body).want(t, http.StatusMultiStatus)
		if p := refused(listed(t, res)[r.path], r.name); p == nil || p.space != r.space {
			t.Errorf("%s: %s is not refused in %q:\n%s", r.path, r.name, r.space, res.body)
		}
		if !strings.Contains(res.body, "<D:error><D:cannot-modify-protected-property/></D:error>") {
			t.Errorf("%s: the refusal does not say why:\n%s", r.path, res.body)
		}
	}
	// A body that is not a change of properties asks for nothing.
	e.ask("lex", "PROPPATCH", TasksPath, "This is not XML.").want(t, http.StatusBadRequest)
	e.ask("lex", "PROPPATCH", TasksPath, askHome).want(t, http.StatusBadRequest)
	res := e.ask("lex", "PROPFIND", TasksPath, askCalendars, "Depth: 0").want(t, http.StatusMultiStatus)
	if got := text(listed(t, res)[TasksPath], "displayname"); got != "Cards: Напоминания" {
		t.Errorf("the reminders are called %q after a change that was refused", got)
	}

	// A change asked against what the client saw, when that is gone, is not
	// made: the client reads the object again.
	e.ask("lex", "PUT", task, sent(e.cards["day"], "COMPLETED"), `If-Match: "0123456789abcdef"`).want(t, http.StatusPreconditionFailed)
	// A place that is not there cannot be read either, and was not made.
	e.ask("lex", "GET", Home+"extra/", "").want(t, http.StatusNotFound)

	// Nothing of it reached the board, and the counter says so.
	if e.fresh("day").Done() {
		t.Error("the card was done by a refused change")
	}
	if e.ctag() != before {
		t.Errorf("the ctag moved from %d to %d", before, e.ctag())
	}
	// A task another user keeps private is not there to change.
	e.ask("lex", "PUT", e.task("theirs"), sent(e.cards["theirs"], "COMPLETED")).want(t, http.StatusForbidden)
	// What a user may see is theirs to tick, as on the board.
	e.ask("masha", "PUT", task, sent(e.cards["day"], "COMPLETED")).want(t, http.StatusNoContent)
}

func TestAPhoneGivesItsListAPlace(t *testing.T) {
	e := newEnv(t)
	if len(askOrder) != 198 || len(askListing) != 2237 {
		t.Errorf("the bodies are %d and %d bytes, want the 198 and the 2237 a phone sends", len(askOrder), len(askListing))
	}
	before := e.ctag()
	// A calendar says it takes changes to its properties.
	res := e.ask("lex", "OPTIONS", TasksPath, "").want(t, http.StatusOK)
	if got := res.header.Get("Allow"); got != "OPTIONS, GET, HEAD, PROPFIND, PROPPATCH, REPORT" {
		t.Errorf("Allow is %q", got)
	}
	// asPhone asks the way a phone asks about the calendars.
	asPhone := func(who, method, path, body string) response {
		return e.ask(who, method, path, body, "Depth: 1", "Brief: t", "Prefer: return=minimal")
	}

	// A phone gives a list its place as soon as it sees it...
	res = asPhone("lex", "PROPPATCH", TasksPath, askOrder).want(t, http.StatusMultiStatus)
	list := listed(t, res)[TasksPath]
	if found(list, "calendar-order") == nil || len(list.all("propstat")) != 1 {
		t.Fatalf("the place of the list is not taken:\n%s", res.body)
	}
	// ...and finds it again when it asks about the calendars.
	res = asPhone("lex", "PROPFIND", Home, askListing).want(t, http.StatusMultiStatus)
	if got := order(t, res); !slices.Equal(got, []string{Home, EventsPath, TasksPath}) {
		t.Errorf("the home lists %v", got)
	}
	calendars := listed(t, res)
	place := found(calendars[TasksPath], "calendar-order")
	if place == nil || place.text != "1" || place.space != nsApple {
		t.Errorf("the place of the reminders is %q in %q, want 1 in the namespace of Apple:\n%s",
			text(calendars[TasksPath], "calendar-order"), place.space, res.body)
	}
	// A phone asks not to hear of what is missing, and hears only what there is.
	for href, c := range calendars {
		for _, stat := range c.all("propstat") {
			if status := stat.get("status"); status != nil && strings.Contains(status.text, "404") {
				t.Errorf("%s tells of what is missing though the phone asked not to:\n%s", href, res.body)
			}
		}
	}
	if ctag := found(calendars[TasksPath], "getctag"); ctag == nil || ctag.text != strconv.FormatInt(before, 10) {
		t.Errorf("the ctag of the reminders is %q, want %d", text(calendars[TasksPath], "getctag"), before)
	}
	// It is the place of this user alone.
	res = asPhone("masha", "PROPFIND", Home, askListing).want(t, http.StatusMultiStatus)
	if found(listed(t, res)[TasksPath], "calendar-order") != nil {
		t.Errorf("another user is given the place too:\n%s", res.body)
	}

	// Taken off, it is gone. None of it is a change on the board.
	asPhone("lex", "PROPPATCH", TasksPath, takePlace).want(t, http.StatusMultiStatus)
	res = asPhone("lex", "PROPFIND", Home, askListing).want(t, http.StatusMultiStatus)
	if found(listed(t, res)[TasksPath], "calendar-order") != nil {
		t.Errorf("the place is still there:\n%s", res.body)
	}
	if e.ctag() != before {
		t.Errorf("the ctag moved from %d to %d", before, e.ctag())
	}

	// Not a place, not in the namespace of Apple, or too long to be one, is
	// refused like everything else.
	for _, body := range []string{
		`<A:propertyupdate xmlns:A="DAV:"><A:set><A:prop><A:calendar-order>1</A:calendar-order></A:prop></A:set></A:propertyupdate>`,
		strings.Replace(askOrder, ">1<", ">"+strings.Repeat("9", longest+1)+"<", 1),
	} {
		res = asPhone("lex", "PROPPATCH", TasksPath, body).want(t, http.StatusMultiStatus)
		if refused(listed(t, res)[TasksPath], "calendar-order") == nil {
			t.Errorf("what is not a place is taken:\n%s", res.body)
		}
	}
}

func TestReportsTheServerDoesNotSpeak(t *testing.T) {
	e := newEnv(t)

	// There is no token to synchronize by, and a client that asks anyway is
	// told which of its ways the server has.
	res := e.ask("lex", "REPORT", TasksPath, askSync, "Depth: 0").want(t, http.StatusForbidden)
	if !strings.Contains(res.body, "supported-report") {
		t.Errorf("the refusal does not say why:\n%s", res.body)
	}
	// A report outside a calendar is not answered either.
	e.ask("lex", "REPORT", Home, askSpan(ics.KindTask, "", ""), "Depth: 1").want(t, http.StatusForbidden)
	// A body that is not a report asks for nothing.
	e.ask("lex", "REPORT", TasksPath, `<B:calendar-query xmlns:B="urn:ietf:params:xml:ns:caldav"/>`, "Depth: 1").want(t, http.StatusBadRequest)
	e.ask("lex", "REPORT", TasksPath, "This is not XML.", "Depth: 1").want(t, http.StatusBadRequest)
	e.ask("lex", "PROPFIND", TasksPath, "This is not XML.", "Depth: 1").want(t, http.StatusBadRequest)
	// The whole tree at once is not given.
	res = e.ask("lex", "PROPFIND", Home, askObjects, "Depth: infinity").want(t, http.StatusForbidden)
	if !strings.Contains(res.body, "propfind-finite-depth") {
		t.Errorf("the refusal does not say why:\n%s", res.body)
	}
}

func TestTheNameAndPasswordAreAsked(t *testing.T) {
	e := newEnv(t)

	// Without a name, with a wrong password, for an account that is not
	// there or one that was disabled: nothing is said and nothing is taken.
	for _, who := range []string{"", "lex AnotherPass1!", "ghost", "nobody"} {
		for _, r := range []struct{ method, path, body string }{
			{"PROPFIND", Home, askHome},
			{"REPORT", TasksPath, askSpan(ics.KindTask, "", "")},
			{"GET", e.task("day"), ""},
			{"PUT", e.task("day"), sent(e.cards["day"], "COMPLETED")},
			{"PROPPATCH", TasksPath, askOrder},
		} {
			res := e.ask(who, r.method, r.path, r.body, "Depth: 1")
			if res.status != http.StatusUnauthorized {
				t.Errorf("%q: %s %s answered %d, want 401", who, r.method, r.path, res.status)
			}
			if !strings.HasPrefix(res.header.Get("WWW-Authenticate"), `Basic realm="Cards"`) {
				t.Errorf("%q: the challenge is %q", who, res.header.Get("WWW-Authenticate"))
			}
		}
	}
	if e.fresh("day").Done() {
		t.Error("a card was done without a name")
	}
	// What the server speaks is told to anybody.
	e.ask("", "OPTIONS", "/", "").want(t, http.StatusOK)
}

func TestTheSessionOfABrowserMayRead(t *testing.T) {
	e := newEnv(t)

	// The app signs in the way its page does, and keeps the cookie.
	site, err := url.Parse(e.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	if _, err := e.sessions.Start(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil), e.lex.ID); err != nil {
		t.Fatal(err)
	}
	jar.SetCookies(site, w.Result().Cookies())
	browser := &http.Client{Jar: jar}

	// With the session alone the calendars can be looked at, in the language
	// of the account, and an object can be read.
	res := e.send(browser, "", "PROPFIND", e.srv.URL+Home, askCalendars, "Depth: 1").want(t, http.StatusMultiStatus)
	if got := text(listed(t, res)[EventsPath], "displayname"); got != "Cards: Календарь" {
		t.Errorf("the calendar is called %q", got)
	}
	res = e.send(browser, "", "GET", e.srv.URL+TasksPath, "").want(t, http.StatusOK)
	if !strings.Contains(res.body, "CalDAV") {
		t.Errorf("the browser is told:\n%s", res.body)
	}
	e.send(browser, "", "GET", e.srv.URL+e.task("day"), "").want(t, http.StatusOK)
	// A change wants the name and the password, which a browser does not send.
	e.send(browser, "", "PUT", e.srv.URL+e.task("day"), sent(e.cards["day"], "COMPLETED")).want(t, http.StatusUnauthorized)
	if e.fresh("day").Done() {
		t.Error("a card was done with the session of a browser")
	}
}

func TestAFailureIsNeverASavedChange(t *testing.T) {
	e := newEnv(t)

	// A server that breaks while it answers a request does not say 500: on a
	// write a phone would show the change as saved.
	srv, broken, _ := e.mount(func(*http.Request) string { panic("the address of the client is lost") })
	e.send(broken, "lex", "PUT", srv.URL+e.task("day"), sent(e.cards["day"], "COMPLETED")).want(t, http.StatusForbidden)
	if e.fresh("day").Done() {
		t.Error("a card was done by a request that broke the server")
	}
	e.send(broken, "lex", "GET", srv.URL+e.task("day"), "").want(t, http.StatusServiceUnavailable)
	e.send(broken, "lex", "PROPFIND", srv.URL+Home, askHome, "Depth: 0").want(t, http.StatusServiceUnavailable)

	// A storage that went away answers the same way.
	if err := e.store.Close(); err != nil {
		t.Fatal(err)
	}
	e.ask("lex", "PUT", e.task("timed"), sent(e.cards["timed"], "COMPLETED")).want(t, http.StatusForbidden)
	e.ask("lex", "GET", e.task("timed"), "").want(t, http.StatusServiceUnavailable)
}

func TestAnOldTaskIsGone(t *testing.T) {
	// A finished card stays a task for a while, and then leaves the reminders.
	old := &store.Card{DueDate: dayDue, DoneAt: store.FormatTime(time.Now().Add(-taskKept - time.Hour))}
	if cardObject(tasks, old, ics.Style{Morning: "09:00"}) != nil {
		t.Error("a task finished long ago is still a task")
	}
	kept := &store.Card{DueDate: dayDue, DoneAt: store.FormatTime(time.Now().Add(-taskKept + time.Hour))}
	if cardObject(tasks, kept, ics.Style{Morning: "09:00"}) == nil {
		t.Error("a task finished a while ago is gone")
	}
	// A finished card is not on the calendar, recently or not.
	if cardObject(events, kept, ics.Style{Morning: "09:00"}) != nil {
		t.Error("a finished card is on the calendar")
	}
}
