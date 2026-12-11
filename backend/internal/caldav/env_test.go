package caldav

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Dominga/cards/internal/auth"
	"github.com/Dominga/cards/internal/files"
	"github.com/Dominga/cards/internal/ics"
	"github.com/Dominga/cards/internal/store"
)

// Every account of the installation has this password.
const password = "Changeme123!"

// base is the public address the objects carry their links with.
const base = "https://cards.example.com"

// fedorZone is the time zone of the account that has one.
const fedorZone = "Asia/Yekaterinburg"

// The days the cards of the installation are due on.
const (
	dayDue    = "2026-01-19" // a card with a day and no time
	timeDue   = "2026-01-12" // a card with a time
	theirsDue = "2026-01-14" // a card only Masha sees
	mineDue   = "2026-01-15" // a card Masha is a member of
	weekDue   = "2026-01-10" // a repeating card, a Saturday
)

// What a phone sends when it looks for its calendars: the principal first,
// then the home of the calendars, then what lies in it.
const (
	askPrincipal = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<A:propfind xmlns:A="DAV:">
  <A:prop>
    <A:current-user-principal/>
    <A:resourcetype/>
  </A:prop>
</A:propfind>`

	askHome = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<A:propfind xmlns:A="DAV:">
  <A:prop>
    <A:current-user-principal/>
    <A:resourcetype/>
    <B:calendar-home-set xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <C:calendar-user-address-set xmlns:C="urn:ietf:params:xml:ns:caldav"/>
  </A:prop>
</A:propfind>`

	// Apple asks for the ctag in a namespace of its own, and for a token to
	// synchronize by, which the server does not have.
	askCalendars = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<A:propfind xmlns:A="DAV:">
  <A:prop>
    <A:resourcetype/>
    <A:owner/>
    <B:subscribed xmlns:B="http://apple.com/ns/ical/"/>
    <C:calendar-description xmlns:C="urn:ietf:params:xml:ns:caldav"/>
    <B:refreshrate xmlns:B="http://apple.com/ns/ical/"/>
    <A:displayname/>
    <B:calendar-order xmlns:B="http://apple.com/ns/ical/"/>
    <C:supported-calendar-component-set xmlns:C="urn:ietf:params:xml:ns:caldav"/>
    <A:current-user-privilege-set/>
    <A:current-user-principal/>
    <A:sync-token/>
    <D:getctag xmlns:D="http://calendarserver.org/ns/"/>
  </A:prop>
</A:propfind>`

	// askOwn is what a phone asks about the signed-in account itself, before
	// it looks for the calendars. An iPhone sends it as it is here, line for
	// line, with Brief and Prefer set so as not to hear of what is missing.
	askOwn = `<?xml version="1.0" encoding="UTF-8"?>
<A:propfind xmlns:A="DAV:">
  <A:prop>
    <B:calendar-home-set xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <B:calendar-user-address-set xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <A:current-user-principal/>
    <A:displayname/>
    <C:dropbox-home-URL xmlns:C="http://calendarserver.org/ns/"/>
    <C:email-address-set xmlns:C="http://calendarserver.org/ns/"/>
    <B:max-attendees-per-instance xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <C:notification-URL xmlns:C="http://calendarserver.org/ns/"/>
    <A:principal-collection-set/>
    <A:principal-URL/>
    <A:resource-id/>
    <B:schedule-inbox-URL xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <B:schedule-outbox-URL xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <A:supported-report-set/>
  </A:prop>
</A:propfind>
`

	// askListing is what a phone asks about the home of the calendars and
	// about every calendar in it. An iPhone sends it as it is here, line for
	// line, with Brief and Prefer set.
	askListing = `<?xml version="1.0" encoding="UTF-8"?>
<A:propfind xmlns:A="DAV:">
  <A:prop>
    <A:add-member/>
    <C:allowed-sharing-modes xmlns:C="http://calendarserver.org/ns/"/>
    <D:autoprovisioned xmlns:D="http://apple.com/ns/ical/"/>
    <E:bulk-requests xmlns:E="http://me.com/_namespace/"/>
    <B:calendar-alarm xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <D:calendar-color xmlns:D="http://apple.com/ns/ical/"/>
    <B:calendar-description xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <B:calendar-free-busy-set xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <D:calendar-order xmlns:D="http://apple.com/ns/ical/"/>
    <B:calendar-timezone xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <A:current-user-privilege-set/>
    <B:default-alarm-vevent-date xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <B:default-alarm-vevent-datetime xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <A:displayname/>
    <C:getctag xmlns:C="http://calendarserver.org/ns/"/>
    <D:language-code xmlns:D="http://apple.com/ns/ical/"/>
    <D:location-code xmlns:D="http://apple.com/ns/ical/"/>
    <B:max-attendees-per-instance xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <A:owner/>
    <C:pre-publish-url xmlns:C="http://calendarserver.org/ns/"/>
    <C:publish-url xmlns:C="http://calendarserver.org/ns/"/>
    <C:push-transports xmlns:C="http://calendarserver.org/ns/"/>
    <C:pushkey xmlns:C="http://calendarserver.org/ns/"/>
    <A:quota-available-bytes/>
    <A:quota-used-bytes/>
    <D:refreshrate xmlns:D="http://apple.com/ns/ical/"/>
    <A:resource-id/>
    <A:resourcetype/>
    <B:schedule-calendar-transp xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <B:schedule-default-calendar-URL xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <C:source xmlns:C="http://calendarserver.org/ns/"/>
    <C:subscribed-strip-alarms xmlns:C="http://calendarserver.org/ns/"/>
    <C:subscribed-strip-attachments xmlns:C="http://calendarserver.org/ns/"/>
    <C:subscribed-strip-todos xmlns:C="http://calendarserver.org/ns/"/>
    <B:supported-calendar-component-set xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <B:supported-calendar-component-sets xmlns:B="urn:ietf:params:xml:ns:caldav"/>
    <A:supported-report-set/>
    <A:sync-token/>
  </A:prop>
</A:propfind>
`

	// takePlace is how a client takes the place of a list back off.
	takePlace = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<A:propertyupdate xmlns:A="DAV:">
  <A:remove><A:prop><B:calendar-order xmlns:B="http://apple.com/ns/ical/"/></A:prop></A:remove>
</A:propertyupdate>`

	// askObjects is how a client reads a whole calendar at once.
	askObjects = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<A:propfind xmlns:A="DAV:" xmlns:B="urn:ietf:params:xml:ns:caldav">
  <A:prop>
    <B:calendar-data/>
    <A:getetag/>
    <A:getcontenttype/>
  </A:prop>
</A:propfind>`

	// askLanguage is a report for a property the objects do not have.
	askLanguage = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<B:calendar-query xmlns:A="DAV:" xmlns:B="urn:ietf:params:xml:ns:caldav">
  <A:prop>
    <A:getetag/>
    <A:getcontentlanguage/>
  </A:prop>
</B:calendar-query>`

	// A change to a calendar itself, in both ways a client may try.
	propertyUpdate = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<A:propertyupdate xmlns:A="DAV:">
  <A:set><A:prop><A:displayname>Другое</A:displayname></A:prop></A:set>
</A:propertyupdate>`
	takeOff = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<A:propertyupdate xmlns:A="DAV:">
  <A:remove><A:prop><A:displayname/></A:prop></A:remove>
</A:propertyupdate>`

	// askOrder is what a phone sends to give a list its place among its lists.
	// An iPhone sends it as soon as it sees a list that has no place yet, line
	// for line as it is here.
	askOrder = `<?xml version="1.0" encoding="UTF-8"?>
<A:propertyupdate xmlns:A="DAV:"><A:set><A:prop><D:calendar-order xmlns:D="http://apple.com/ns/ical/">1</D:calendar-order></A:prop></A:set></A:propertyupdate>
`
	makeCalendar = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">
  <D:set><D:prop><D:displayname>Другое</D:displayname></D:prop></D:set>
</C:mkcalendar>`

	// A client that saw a token would ask for changes this way.
	askSync = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<D:sync-collection xmlns:D="DAV:">
  <D:sync-token>1</D:sync-token>
  <D:prop><D:getetag/></D:prop>
</D:sync-collection>`
)

// askSpan is what a phone asks for the objects of a calendar that run through
// a span of time. Without a span, everything is asked for.
func askSpan(kind, from, to string) string {
	span := ""
	if from != "" {
		span = `
        <B:time-range start="` + from + `" end="` + to + `"/>`
	}
	return `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<B:calendar-query xmlns:A="DAV:" xmlns:B="urn:ietf:params:xml:ns:caldav">
  <A:prop>
    <B:calendar-data/>
    <A:getetag/>
    <A:getcontenttype/>
  </A:prop>
  <B:filter>
    <B:comp-filter name="VCALENDAR">
      <B:comp-filter name="` + kind + `">` + span + `
      </B:comp-filter>
    </B:comp-filter>
  </B:filter>
</B:calendar-query>`
}

// env is a test installation: an in-memory store with a family on it, behind
// the endpoint and a real HTTP server.
type env struct {
	t      *testing.T
	srv    *httptest.Server
	client *http.Client
	// follow is a client that follows a redirect, as a calendar application does.
	follow   *http.Client
	store    *store.Store
	sessions *auth.Sessions
	lex      *store.User
	masha    *store.User
	// ghost is an account that was disabled.
	ghost *store.User
	// fedor keeps a time zone in the account: five hours ahead of Greenwich, all year.
	fedor *store.User
	// cards are the cards of the family board by name.
	cards map[string]*store.Card
	// secret is the card of a board only Masha sees.
	secret *store.Card
	// picnic and holiday are events of the family; own is Masha's own.
	picnic, holiday, own *store.Event
}

// newEnv builds the installation: Lex with the cards of the family board, Masha
// with a reminder scope of her own and something private, and a disabled
// account. The client of the tests does not follow a redirect: where one leads
// is a thing to check, not to skip.
func newEnv(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	account := func(name, locale, scope string) *store.User {
		u := &store.User{Username: name, DisplayName: name, Locale: locale, RemindersScope: scope}
		if err := st.CreateUser(t.Context(), u, hash); err != nil {
			t.Fatal(err)
		}
		return u
	}
	e := &env{
		t:        t,
		store:    st,
		cards:    map[string]*store.Card{},
		sessions: auth.NewSessions(st, time.Hour, false),
		lex:      account("lex", "ru", store.ScopeAll),
		masha:    account("masha", "en", store.ScopeMine),
	}
	e.ghost = account("ghost", "ru", store.ScopeAll)
	e.ghost.DisabledAt = store.Now()
	if err := st.UpdateUser(t.Context(), e.ghost); err != nil {
		t.Fatal(err)
	}
	e.fedor = &store.User{Username: "fedor", DisplayName: "fedor", Locale: "ru", RemindersScope: store.ScopeAll, TimeZone: fedorZone}
	if err := st.CreateUser(t.Context(), e.fedor, hash); err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()
	board := &store.Board{Name: "Дом", Visibility: store.VisibilityAll, CreatedBy: e.lex.ID}
	if err := st.CreateBoard(ctx, board, []int64{e.lex.ID}); err != nil {
		t.Fatal(err)
	}
	// surprise is a board only Masha is a member of.
	surprise := &store.Board{Name: "Сюрприз", Visibility: store.VisibilityMembers, CreatedBy: e.masha.ID}
	if err := st.CreateBoard(ctx, surprise, []int64{e.masha.ID}); err != nil {
		t.Fatal(err)
	}
	list := func(boardID int64, name string) *store.List {
		l := &store.List{BoardID: boardID, Name: name}
		if err := st.CreateList(ctx, l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	family := list(board.ID, "Дела")

	type seed struct {
		title string
		// members make the card theirs; with private the card is theirs alone.
		members []int64
		private bool
		due     string
		clock   string
		repeat  string
	}
	card := func(boardID, listID int64, s seed) *store.Card {
		c := &store.Card{
			BoardID: boardID, ListID: listID, Title: s.title, Visibility: store.VisibilityAll,
			DueDate: s.due, DueTime: s.clock, Recurrence: s.repeat, CreatedBy: e.lex.ID,
		}
		if s.private {
			c.Visibility = store.VisibilityMembers
		}
		if err := st.CreateCard(ctx, c, nil, s.members); err != nil {
			t.Fatal(err)
		}
		return c
	}
	e.cards["day"] = card(board.ID, family.ID, seed{title: "Поменять фильтр воды", due: dayDue})
	e.cards["timed"] = card(board.ID, family.ID, seed{title: "Оплатить счета", due: timeDue, clock: "18:30"})
	e.cards["mine"] = card(board.ID, family.ID, seed{title: "Позвонить врачу", due: mineDue, members: []int64{e.masha.ID}})
	e.cards["theirs"] = card(board.ID, family.ID, seed{title: "Полить цветы", due: theirsDue, private: true, members: []int64{e.masha.ID}})
	e.cards["undated"] = card(board.ID, family.ID, seed{title: "Придумать что-то"})
	e.cards["weekly"] = card(board.ID, family.ID, seed{title: "Убрать квартиру", due: weekDue, repeat: "FREQ=WEEKLY;BYDAY=SA"})
	e.cards["finished"] = card(board.ID, family.ID, seed{title: "Вынести мусор", due: "2026-01-08"})
	// A finished card stays a task for a while, so that a client sees it completed.
	if _, err := st.SetCardDone(ctx, e.cards["finished"].ID, true, e.lex.ID); err != nil {
		t.Fatal(err)
	}
	e.secret = card(surprise.ID, list(surprise.ID, "Подарок").ID, seed{title: "Купить подарок", due: "2026-01-20"})

	event := func(title, from, to string, allDay bool, members []int64) *store.Event {
		ev := &store.Event{
			Title: title, StartAt: from, EndAt: to, AllDay: allDay,
			Visibility: store.VisibilityAll, CreatedBy: e.lex.ID,
		}
		if members != nil {
			ev.Visibility = store.VisibilityMembers
		}
		if err := st.CreateEvent(ctx, ev, members); err != nil {
			t.Fatal(err)
		}
		return ev
	}
	e.picnic = event("Пикник", "2026-01-13T10:00:00Z", "2026-01-13T14:00:00Z", false, nil)
	e.holiday = event("Каникулы", "2026-01-31", "2026-02-02", true, nil)
	e.own = event("Визит к врачу", "2026-01-14T09:00:00Z", "2026-01-14T10:00:00Z", false, []int64{e.masha.ID})

	e.srv, e.client, e.follow = e.mount(func(*http.Request) string { return "phone" })
	return e
}

// mount starts the endpoint on the installation. client tells the address a
// request came from.
func (e *env) mount(client func(*http.Request) string) (*httptest.Server, *http.Client, *http.Client) {
	e.t.Helper()
	s := New(e.store,
		auth.NewBasic(e.store, auth.NewLimiter(1000, time.Minute), auth.BasicTTL),
		e.sessions, slog.New(slog.NewTextHandler(io.Discard, nil)),
		Config{
			Files:   files.Dir(e.t.TempDir()),
			Morning: "09:00",
			Base:    base,
			Client:  client,
		})
	mux := http.NewServeMux()
	s.Mount(mux)
	srv := httptest.NewServer(mux)
	e.t.Cleanup(srv.Close)
	stay := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return srv, stay, &http.Client{}
}

// response is the answer to a request of a client.
type response struct {
	status int
	header http.Header
	body   string
}

// ask sends a request as a calendar client does. who is the name of an account;
// a name followed by a space and another password sends that password, and no
// name sends no credentials at all. A header comes as "Name: value".
func (e *env) ask(who, method, path, body string, header ...string) response {
	e.t.Helper()
	return e.send(e.client, who, method, e.srv.URL+path, body, header...)
}

// send is ask against an address of the test server's own, with the client given.
func (e *env) send(client *http.Client, who, method, address, body string, header ...string) response {
	e.t.Helper()
	req, err := http.NewRequest(method, address, strings.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	if name, pass, found := strings.Cut(who, " "); found {
		req.SetBasicAuth(name, pass)
	} else if who != "" {
		req.SetBasicAuth(who, password)
	}
	if body != "" {
		req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	}
	for _, h := range header {
		name, value, _ := strings.Cut(h, ":")
		req.Header.Set(strings.TrimSpace(name), strings.TrimSpace(value))
	}
	res, err := client.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, address, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	return response{status: res.StatusCode, header: res.Header, body: string(data)}
}

// want asserts the status of an answer and returns it.
func (res response) want(t *testing.T, status int) response {
	t.Helper()
	if res.status != status {
		t.Errorf("status %d, want %d; body:\n%s", res.status, status, res.body)
	}
	return res
}

// task is the address of a card among the reminders; event is the address of
// an event on the calendar.
func (e *env) task(name string) string {
	return TasksPath + ics.Resource(ics.CardUID(e.cards[name].ID))
}

func (e *env) event(ev *store.Event) string {
	return EventsPath + ics.Resource(ics.EventUID(ev.ID))
}

// card and happening are the names of a card and an event as a client sees
// them, without the part that names the server and the file.
func (e *env) card(name string) string { return ics.CardUID(e.cards[name].ID) }

func (e *env) happening(ev *store.Event) string { return ics.EventUID(ev.ID) }

// fresh reads a card of the family as it is kept now.
func (e *env) fresh(name string) *store.Card {
	e.t.Helper()
	return e.freshCard(e.cards[name].ID)
}

// freshCard reads a card by its id as Lex is allowed to see it.
func (e *env) freshCard(id int64) *store.Card {
	e.t.Helper()
	card, err := e.store.CardByID(e.t.Context(), id, e.lex.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return card
}

// ctag is the change counter as a client reads it.
func (e *env) ctag() int64 {
	e.t.Helper()
	seq, err := e.store.SyncSeq(e.t.Context())
	if err != nil {
		e.t.Fatal(err)
	}
	return seq
}

// report asks a calendar for all of its objects.
func (e *env) report(who, kind string) response {
	path := map[string]string{ics.KindEvent: EventsPath, ics.KindTask: TasksPath}[kind]
	return e.ask(who, "REPORT", path, askSpan(kind, "", ""), "Depth: 1")
}

// of is the name of an object in the answers: the last part of its address.
func of(path string) string {
	return strings.TrimSuffix(path[strings.LastIndex(path, "/")+1:], ics.Extension)
}

// listed parses a multistatus answer into its responses, by href.
func listed(t *testing.T, res response) map[string]*element {
	t.Helper()
	root, err := readXML([]byte(res.body))
	if err != nil || root.name != "multistatus" {
		t.Fatalf("the answer is not a multistatus: %v\n%s", err, res.body)
	}
	out := map[string]*element{}
	for _, r := range root.all("response") {
		href := r.get("href")
		if href == nil {
			t.Fatalf("a response has no href:\n%s", res.body)
		}
		out[href.text] = r
	}
	return out
}

// order is the order in which an answer lists its addresses.
func order(t *testing.T, res response) []string {
	t.Helper()
	root, err := readXML([]byte(res.body))
	if err != nil {
		t.Fatalf("the answer is not XML:\n%s", res.body)
	}
	var hrefs []string
	for _, r := range root.all("response") {
		hrefs = append(hrefs, r.get("href").text)
	}
	return hrefs
}

// names are the objects an answer lists under a path, sorted.
func names(t *testing.T, res response, path string) []string {
	t.Helper()
	var got []string
	for href := range listed(t, res) {
		if rest, ok := strings.CutPrefix(href, path); ok && rest != "" {
			got = append(got, of(href))
		}
	}
	slices.Sort(got)
	return got
}

// lists checks that an answer names exactly these objects, order aside.
func (e *env) lists(res response, path string, want ...string) {
	e.t.Helper()
	got := names(e.t, res, path)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		e.t.Errorf("listed %v, want %v", got, want)
	}
}

// found returns a property a response has, or nil.
func found(r *element, name string) *element {
	for _, stat := range r.all("propstat") {
		if status := stat.get("status"); status == nil || !strings.Contains(status.text, "200") {
			continue
		}
		if prop := stat.get("prop"); prop != nil {
			if p := prop.get(name); p != nil {
				return p
			}
		}
	}
	return nil
}

// refused returns the property a response says it would not change, or nil.
func refused(r *element, name string) *element {
	for _, stat := range r.all("propstat") {
		if status := stat.get("status"); status == nil || !strings.Contains(status.text, "403") {
			continue
		}
		if prop := stat.get("prop"); prop != nil {
			if p := prop.get(name); p != nil {
				return p
			}
		}
	}
	return nil
}

// missing returns the property a response says it has not, or nil.
func missing(r *element, name string) *element {
	for _, stat := range r.all("propstat") {
		if status := stat.get("status"); status == nil || !strings.Contains(status.text, "404") {
			continue
		}
		if prop := stat.get("prop"); prop != nil {
			if p := prop.get(name); p != nil {
				return p
			}
		}
	}
	return nil
}

// lacks tells whether a response says it has no such property.
func lacks(r *element, name string) bool {
	return missing(r, name) != nil
}

// leadsTo is the address a property names, "" when it names none.
func leadsTo(r *element, name string) string {
	if href := dig(found(r, name), "href"); href != nil {
		return href.text
	}
	return ""
}

// text is the text of a property a response has, "" when it has none.
func text(r *element, name string) string {
	if p := found(r, name); p != nil {
		return p.text
	}
	return ""
}

// dig follows a path of elements, each the first child of that name.
func dig(e *element, names ...string) *element {
	for _, name := range names {
		if e == nil {
			return nil
		}
		e = e.get(name)
	}
	return e
}

// privileges are the names of what a response says a user may do, sorted.
func privileges(r *element) string {
	set := found(r, "current-user-privilege-set")
	if set == nil {
		return ""
	}
	var may []string
	for _, p := range set.all("privilege") {
		for _, what := range p.children {
			may = append(may, what.name)
		}
	}
	slices.Sort(may)
	return strings.Join(may, " ")
}

// sent is the task a phone sends back, in the shape the Reminders of iOS
// write. status is "" for a task that says nothing about its completion. more
// replaces a line, as "SUMMARY:Другое", or adds one.
func sent(card *store.Card, status string, more ...string) string {
	lines := []string{
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Apple Inc.//iOS 17.5//EN",
		"CALSCALE:GREGORIAN", "BEGIN:VTODO",
	}
	if status == "COMPLETED" {
		lines = append(lines, "COMPLETED:20260112T090000Z")
	}
	lines = append(lines,
		"DTSTAMP:20260112T090000Z",
		"UID:"+ics.CardUID(card.ID),
		"X-APPLE-SORT-ORDER:789456",
		"SUMMARY:"+card.Title,
	)
	day := strings.ReplaceAll(card.DueDate, "-", "")
	switch {
	case card.DueTime != "":
		lines = append(lines, "DUE:"+day+"T"+card.DueTime+"00")
	case card.DueDate != "":
		lines = append(lines, "DUE;VALUE=DATE:"+day)
	}
	for _, line := range more {
		name, _, _ := strings.Cut(line, ":")
		for i, have := range lines {
			if other, _, _ := strings.Cut(have, ":"); other == name {
				lines = slices.Delete(lines, i, i+1)
				break
			}
		}
		lines = append(lines, line)
	}
	switch status {
	case "COMPLETED":
		lines = append(lines, "PERCENT-COMPLETE:100")
	case "NEEDS-ACTION":
		lines = append(lines, "PERCENT-COMPLETE:0")
	}
	if status != "" {
		lines = append(lines, "SEQUENCE:1", "STATUS:"+status)
	}
	return strings.Join(append(lines, "END:VTODO", "END:VCALENDAR"), "\r\n") + "\r\n"
}
