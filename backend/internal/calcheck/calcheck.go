// Package calcheck walks through the requests a calendar application sends to
// the CalDAV endpoint of Cards, the way the Calendar and the Reminders of an
// iPhone do, and tells whether each was answered as a phone needs.
package calcheck

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/Dominga/cards/internal/ics"
)

// The endpoint as a calendar application sees it.
const (
	home         = "/caldav/"
	eventsPath   = home + "events/"
	tasksPath    = home + "tasks/"
	capability   = "calendar-access"
	calendarType = "text/calendar"

	// The board of the check and what it holds; all of it goes away again.
	boardName = "CalDAV check"
	// renamed is what the phone tries to make of the title, and may not.
	renamed = "Renamed by the phone"
)

// What a phone sends when it looks for its calendars.
const (
	askPrincipal = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<A:propfind xmlns:A="DAV:">
  <A:prop>
    <A:current-user-principal/>
    <A:resourcetype/>
  </A:prop>
</A:propfind>`

	askCalendars = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<A:propfind xmlns:A="DAV:" xmlns:B="urn:ietf:params:xml:ns:caldav">
  <A:prop>
    <A:resourcetype/>
    <A:displayname/>
    <B:supported-calendar-component-set/>
    <A:current-user-privilege-set/>
  </A:prop>
</A:propfind>`

	// What a client sends to change a calendar itself.
	propertyUpdate = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<A:propertyupdate xmlns:A="DAV:">
  <A:set><A:prop><A:displayname>Other</A:displayname></A:prop></A:set>
</A:propertyupdate>`
	makeCalendar = `<?xml version="1.0" encoding="UTF-8"?>` + "\r\n" + `<C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">
  <D:set><D:prop><D:displayname>Other</D:displayname></D:prop></D:set>
</C:mkcalendar>`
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
  </A:prop>
  <B:filter>
    <B:comp-filter name="VCALENDAR">
      <B:comp-filter name="` + kind + `">` + span + `
      </B:comp-filter>
    </B:comp-filter>
  </B:filter>
</B:calendar-query>`
}

// Options are what the check needs: the address of the app as a phone opens
// it, and an account. The check makes a board of its own and removes it.
type Options struct {
	URL      string
	Username string
	Password string
}

// ErrFailed is returned when a request was not answered as a phone needs.
var ErrFailed = errors.New("the check failed")

// Run performs the check and writes a line for every step.
func Run(ctx context.Context, opts Options, out io.Writer) error {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return err
	}
	c := &check{
		base:     strings.TrimRight(opts.URL, "/"),
		out:      out,
		name:     opts.Username,
		password: opts.Password,
		// user is the app itself, with the session of a page.
		user: &http.Client{Jar: jar, Timeout: 15 * time.Second},
		// phone is a calendar application, which follows no redirect on its own.
		phone: &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	return c.walk(ctx)
}

// check is one run against one installation.
type check struct {
	base     string
	out      io.Writer
	user     *http.Client
	phone    *http.Client
	csrf     string
	name     string
	password string
	steps    int
	failed   int
	// board is the board of the check, 0 once it is gone; task and event are
	// the addresses of its card and its event on the calendars.
	board int64
	// cardID is the card of the check on the board; task is its address among
	// the reminders, onCalendar the same card on the calendar. ideaID is a card
	// of the board without a day that stands among the reminders, and idea its
	// address there. eventID is the event of the check, which stands on its own
	// and so goes away on its own, and event is its address.
	cardID     int64
	ideaID     int64
	eventID    int64
	task       string
	idea       string
	onCalendar string
	event      string
	title      string
}

// walk sends the requests of a phone, one after the other, and says how each
// was answered. It stops where nothing further could be asked.
func (c *check) walk(ctx context.Context) error {
	fmt.Fprintf(c.out, "CalDAV check of %s as %s\n\n", c.base, c.name)

	// What the server speaks is told before anything else, and without a name.
	res := c.davAs(ctx, "", "", http.MethodOptions, "/", "")
	c.step(res.status == http.StatusOK && strings.Contains(res.header.Get("DAV"), capability),
		"OPTIONS /", "status %d, DAV %q", res.status, res.header.Get("DAV"))

	// The board of the check is made through the app, as a family member makes one.
	if err := c.signIn(ctx); err != nil {
		return err
	}
	if err := c.makeBoard(ctx); err != nil {
		return err
	}
	defer c.removeBoard(ctx)

	// A phone asks the root for the principal...
	res = c.dav(ctx, "PROPFIND", "/", askPrincipal, "Depth: 0")
	root := c.xml(res)
	principal := answered(root, "/")
	principalAt := held(principal, "current-user-principal").first("href").Text
	c.step(res.status == http.StatusMultiStatus && principalAt == home, "PROPFIND /",
		"status %d, the principal is at %q", res.status, principalAt)
	if principalAt != home {
		return ErrFailed
	}

	// ...follows the well-known address to the home of the calendars...
	// A proxy in front of the server may name the place by its full address.
	res = c.dav(ctx, "PROPFIND", "/.well-known/caldav", "", "Depth: 0")
	leads := res.header.Get("Location")
	if full, err := url.Parse(leads); err == nil && full.IsAbs() {
		leads = full.Path
	}
	c.step(res.status == http.StatusPermanentRedirect && leads == home,
		"the well-known address", "status %d, leads to %q", res.status, res.header.Get("Location"))

	// ...and finds two calendars there: one to read, one to tick in.
	res = c.dav(ctx, "PROPFIND", home, askCalendars, "Depth: 1")
	root = c.xml(res)
	heldKind := func(path string) string {
		return held(answered(root, path), "supported-calendar-component-set").first("comp").attr("name")
	}
	c.step(res.status == http.StatusMultiStatus && heldKind(eventsPath) == ics.KindEvent && heldKind(tasksPath) == ics.KindTask,
		"PROPFIND "+home, "status %d, the calendars hold %q and %q", res.status, heldKind(eventsPath), heldKind(tasksPath))

	// The card and the event of the board are on the calendar, the card among the reminders.
	today := time.Now()
	day := func(days int) string { return today.AddDate(0, 0, days).Format("20060102") + "T000000Z" }
	res = c.dav(ctx, "REPORT", eventsPath, askSpan(ics.KindEvent, day(-30), day(30)), "Depth: 1")
	root = c.xml(res)
	hasEvent, hasCard := listed(root, c.event), listed(root, c.onCalendar)
	c.step(res.status == http.StatusMultiStatus && hasEvent && hasCard, "REPORT "+eventsPath,
		"status %d, the event is there: %v, the card is there: %v", res.status, hasEvent, hasCard)
	res = c.dav(ctx, "REPORT", tasksPath, askSpan(ics.KindTask, "", ""), "Depth: 1")
	root = c.xml(res)
	inReminders, hasIdea := listed(root, c.task), listed(root, c.idea)
	c.step(res.status == http.StatusMultiStatus && inReminders, "REPORT "+tasksPath,
		"status %d, the card is there: %v", res.status, inReminders)
	// A card without a day stands among the reminders when it was put there.
	c.step(res.status == http.StatusMultiStatus && hasIdea, "a card without a day among the reminders",
		"status %d, it is there: %v", res.status, hasIdea)
	thought := c.dav(ctx, http.MethodGet, c.idea, "")
	c.step(thought.status == http.StatusOK && strings.Contains(thought.body, "BEGIN:VTODO") && !strings.Contains(thought.body, "\r\nDUE"),
		"GET "+c.idea, "status %d, a task with nothing due: %v", thought.status, !strings.Contains(thought.body, "\r\nDUE"))

	// A task is read with the etag of its body.
	kept := c.dav(ctx, http.MethodGet, c.task, "")
	etag := kept.header.Get("ETag")
	c.step(kept.status == http.StatusOK && etag != "" && strings.Contains(kept.body, "BEGIN:VTODO"),
		"GET "+c.task, "status %d, etag %q", kept.status, etag)
	if kept.status != http.StatusOK {
		return ErrFailed
	}

	// Ticked on the phone: the task comes back completed...
	res = c.dav(ctx, http.MethodPut, c.task, sent(kept.body, "COMPLETED"),
		"If-Match: "+etag, "Content-Type: "+calendarType)
	done, err := c.cardIsDone(ctx, c.cardID)
	c.step(err == nil && done && res.status == http.StatusNoContent && res.header.Get("ETag") != "" && res.header.Get("ETag") != etag,
		"PUT STATUS:COMPLETED", "status %d, on the board the card is done: %v (%v)", res.status, done, err)
	finished := res.header.Get("ETag")

	// ...stays among the reminders, completed, with the etag the PUT gave...
	res = c.dav(ctx, "REPORT", tasksPath, askSpan(ics.KindTask, "", ""), "Depth: 1")
	still := answered(c.xml(res), c.task)
	stays := strings.Contains(held(still, "calendar-data").Text, "STATUS:COMPLETED") &&
		still.there() && held(still, "getetag").Text == finished
	c.step(stays, "the finished task stays among the reminders",
		"completed: %v, etag %q, want %q", strings.Contains(held(still, "calendar-data").Text, "STATUS:COMPLETED"),
		held(still, "getetag").Text, finished)

	// ...and is off the calendar.
	res = c.dav(ctx, "REPORT", eventsPath, askSpan(ics.KindEvent, day(-30), day(30)), "Depth: 1")
	c.step(!listed(c.xml(res), c.onCalendar), "the finished task is off the calendar", "it is still listed")

	// Unticked: the task is back on the board.
	res = c.dav(ctx, http.MethodPut, c.task, sent(kept.body, "NEEDS-ACTION"), "If-Match: "+finished)
	done, err = c.cardIsDone(ctx, c.cardID)
	c.step(err == nil && !done && res.status == http.StatusNoContent,
		"PUT STATUS:NEEDS-ACTION", "status %d, on the board the card is done: %v (%v)", res.status, done, err)

	// A card without a day is ticked the same way, and comes back the same way.
	res = c.dav(ctx, http.MethodPut, c.idea, sent(thought.body, "COMPLETED"), "If-Match: "+thought.header.Get("ETag"),
		"Content-Type: "+calendarType)
	done, err = c.cardIsDone(ctx, c.ideaID)
	c.step(err == nil && done && res.status == http.StatusNoContent && res.header.Get("ETag") != "",
		"PUT STATUS:COMPLETED to the card without a day", "status %d, on the board the card is done: %v (%v)", res.status, done, err)
	res = c.dav(ctx, http.MethodPut, c.idea, sent(thought.body, "NEEDS-ACTION"), "If-Match: "+res.header.Get("ETag"),
		"Content-Type: "+calendarType)
	done, err = c.cardIsDone(ctx, c.ideaID)
	c.step(err == nil && !done && res.status == http.StatusNoContent,
		"PUT STATUS:NEEDS-ACTION to the card without a day", "status %d, on the board the card is done: %v (%v)", res.status, done, err)

	// Another change is answered with success and with the object as the server
	// keeps it, and is not taken.
	res = c.dav(ctx, http.MethodPut, c.task, sent(kept.body, "", "SUMMARY:"+renamed), "If-Match: "+etag)
	title, err := c.cardTitle(ctx)
	c.step(err == nil && res.status == http.StatusOK && res.body == kept.body && res.header.Get("ETag") == "" && title == c.title,
		"PUT with another name", "status %d, the board keeps the title %q (%v)", res.status, title, err)

	// What may not change is refused: a phone then takes its change back.
	for _, r := range []struct{ method, path, body, name string }{
		{http.MethodPut, c.event, kept.body, "PUT to the calendar"},
		{http.MethodDelete, c.task, "", "DELETE a task"},
		{"MKCALENDAR", home + "extra/", makeCalendar, "MKCALENDAR"},
		{http.MethodPut, tasksPath + "card-999999@cards.ics", sent(kept.body, "COMPLETED", "UID:card-999999@cards"), "PUT a task that is not there"},
	} {
		res := c.dav(ctx, r.method, r.path, r.body)
		c.step(res.status == http.StatusForbidden, r.name, "status %d, want 403", res.status)
	}

	// A change to the properties of a calendar is refused one property at a
	// time, each said to be protected: a phone keeps its change to itself.
	res = c.dav(ctx, "PROPPATCH", tasksPath, propertyUpdate)
	c.step(res.status == http.StatusMultiStatus && strings.Contains(res.body, "cannot-modify-protected-property"),
		"PROPPATCH", "status %d, the refusal says why: %v", res.status, strings.Contains(res.body, "cannot-modify-protected-property"))

	// Without a name, or with another password, nothing is said.
	res = c.davAs(ctx, "", "", "PROPFIND", home, "", "Depth: 0")
	c.step(res.status == http.StatusUnauthorized && strings.HasPrefix(res.header.Get("WWW-Authenticate"), `Basic realm="Cards"`),
		"without a name", "status %d, the challenge is %q", res.status, res.header.Get("WWW-Authenticate"))
	res = c.davAs(ctx, c.name, "not "+c.password, "PROPFIND", home, "", "Depth: 0")
	c.step(res.status == http.StatusUnauthorized, "with another password", "status %d, want 401", res.status)

	c.removeBoard(ctx)
	if c.failed > 0 {
		fmt.Fprintf(c.out, "\nCalDAV check failed: %d of %d steps.\n", c.failed, c.steps)
		return ErrFailed
	}
	fmt.Fprintf(c.out, "\nCalDAV check passed: %d steps.\n", c.steps)
	return nil
}

// step notes how one request was answered. The walk goes on: one bad answer
// says more next to the others than alone.
func (c *check) step(ok bool, name, detail string, args ...any) {
	c.steps++
	if ok {
		fmt.Fprintf(c.out, "  ok    %s\n", name)
		return
	}
	c.failed++
	fmt.Fprintf(c.out, "  FAIL  %s: %s\n", name, fmt.Sprintf(detail, args...))
}

// answer is what a request came back with; a status below zero means the
// request did not reach the server.
type answer struct {
	status int
	header http.Header
	body   string
}

// dav sends a request the way a calendar application does: with the name and
// the password on every request. A header comes as "Name: value".
func (c *check) dav(ctx context.Context, method, path, body string, header ...string) answer {
	return c.davAs(ctx, c.name, c.password, method, path, body, header...)
}

// davAs is dav with other credentials, none when the name is empty.
func (c *check) davAs(ctx context.Context, name, password, method, path, body string, header ...string) answer {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, strings.NewReader(body))
	if err != nil {
		return answer{status: -1, body: err.Error()}
	}
	if name != "" {
		req.SetBasicAuth(name, password)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	}
	for _, h := range header {
		key, value, _ := strings.Cut(h, ":")
		req.Header.Set(strings.TrimSpace(key), strings.TrimSpace(value))
	}
	res, err := c.phone.Do(req)
	if err != nil {
		return answer{status: -1, body: err.Error()}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return answer{status: res.StatusCode, header: res.Header, body: err.Error()}
	}
	return answer{status: res.StatusCode, header: res.Header, body: string(data)}
}

// call sends a request to the JSON API as the app does, with the session and
// the CSRF token, and decodes the answer into out.
func (c *check) call(ctx context.Context, method, path string, body, out any) error {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, payload)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.csrf != "" && method != http.MethodGet {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	res, err := c.user.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		text, _ := io.ReadAll(res.Body)
		return fmt.Errorf("%d %s", res.StatusCode, bytes.TrimSpace(text))
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// signIn opens a session, as the page of the app does.
func (c *check) signIn(ctx context.Context) error {
	var session struct {
		CSRF string `json:"csrf"`
	}
	err := c.call(ctx, http.MethodPost, "/api/v1/auth/login",
		map[string]string{"username": c.name, "password": c.password}, &session)
	if err != nil {
		return fmt.Errorf("could not sign in as %s: %w", c.name, err)
	}
	if session.CSRF == "" {
		return fmt.Errorf("could not sign in as %s: the app opened no session", c.name)
	}
	c.csrf = session.CSRF
	return nil
}

// makeBoard makes a board with a dated card, a card without a day that stands
// among the reminders, and an event, through the app. The board is remembered
// as soon as it exists, so that it goes away whatever happens next.
func (c *check) makeBoard(ctx context.Context) error {
	type identified struct {
		ID int64 `json:"id"`
	}
	var board, list, card, idea, event identified
	c.title = "CalDAV check: pay the bill"
	// The event is a while from now: it is on the calendar for a day either way.
	start := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	steps := []struct {
		path func() string
		body map[string]any
		out  *identified
	}{
		{func() string { return "/api/v1/boards" }, map[string]any{"name": boardName}, &board},
		{func() string { return fmt.Sprintf("/api/v1/boards/%d/lists", board.ID) }, map[string]any{"name": "Check"}, &list},
		{func() string { return fmt.Sprintf("/api/v1/lists/%d/cards", list.ID) },
			map[string]any{"title": c.title, "due_date": time.Now().Format("2006-01-02")}, &card},
		{func() string { return fmt.Sprintf("/api/v1/lists/%d/cards", list.ID) },
			map[string]any{"title": "CalDAV check: think it over", "in_reminders": true}, &idea},
		{func() string { return "/api/v1/events" }, map[string]any{
			"title":    "CalDAV check: meeting",
			"start_at": start.Format(time.RFC3339),
			"end_at":   start.Add(time.Hour).Format(time.RFC3339),
		}, &event},
	}
	for i, s := range steps {
		if err := c.call(ctx, http.MethodPost, s.path(), s.body, s.out); err != nil {
			if i == 0 {
				return fmt.Errorf("could not make the board of the check: %w", err)
			}
			c.board, c.eventID = board.ID, event.ID
			c.removeBoard(ctx)
			return fmt.Errorf("could not fill the board of the check: %w", err)
		}
	}
	c.board, c.cardID, c.ideaID, c.eventID = board.ID, card.ID, idea.ID, event.ID
	c.task = tasksPath + ics.Resource(ics.CardUID(card.ID))
	c.idea = tasksPath + ics.Resource(ics.CardUID(idea.ID))
	c.onCalendar = eventsPath + ics.Resource(ics.CardUID(card.ID))
	c.event = eventsPath + ics.Resource(ics.EventUID(event.ID))
	return nil
}

// removeBoard takes the board and the event of the check away again and signs
// out. It is called when the walk ends, however it ends, and takes what it is
// given even when the other part is already gone.
func (c *check) removeBoard(ctx context.Context) {
	board, event := c.board, c.eventID
	c.board, c.eventID = 0, 0
	if board == 0 && event == 0 {
		return
	}
	var failed error
	if board != 0 {
		failed = c.call(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/boards/%d", board), nil, nil)
	}
	if event != 0 {
		if err := c.call(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/events/%d", event), nil, nil); failed == nil {
			failed = err
		}
	}
	_ = c.call(ctx, http.MethodPost, "/api/v1/auth/logout", nil, nil)
	c.step(failed == nil, "the board and the event of the check are removed", "%v", failed)
}

// card is the card of the check as the app shows it.
type card struct {
	Title string `json:"title"`
	// DoneAt is set while the card is completed.
	DoneAt string `json:"done_at"`
}

// readCard reads a card of the check through the app: what the phone did must
// have reached the board.
func (c *check) readCard(ctx context.Context, id int64) (card, error) {
	var got card
	err := c.call(ctx, http.MethodGet, fmt.Sprintf("/api/v1/cards/%d", id), nil, &got)
	return got, err
}

func (c *check) cardIsDone(ctx context.Context, id int64) (bool, error) {
	got, err := c.readCard(ctx, id)
	return got.DoneAt != "", err
}

func (c *check) cardTitle(ctx context.Context) (string, error) {
	got, err := c.readCard(ctx, c.cardID)
	return got.Title, err
}

// item is an element of an XML answer.
type item struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Items   []item     `xml:",any"`
	Text    string     `xml:",chardata"`
}

// xml parses the body of an answer, into nothing when it is not XML.
func (c *check) xml(res answer) (root item) {
	if err := xml.Unmarshal([]byte(res.body), &root); err != nil {
		return item{}
	}
	return root
}

// there tells whether an element was found at all.
func (n item) there() bool { return n.XMLName.Local != "" }

// first follows a path of elements, each the first child of that name.
func (n item) first(names ...string) item {
	for _, name := range names {
		next := item{}
		for _, child := range n.Items {
			if child.XMLName.Local == name {
				next = child
				break
			}
		}
		if !next.there() {
			return item{}
		}
		n = next
	}
	return n
}

// every returns the children of that name.
func (n item) every(name string) []item {
	var found []item
	for _, child := range n.Items {
		if child.XMLName.Local == name {
			found = append(found, child)
		}
	}
	return found
}

// attr returns an attribute of the element, "" when it is not there.
func (n item) attr(name string) string {
	for _, a := range n.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// answered is the response of a multistatus for an address, or nothing. The
// multistatus is the root of the answer.
func answered(root item, href string) item {
	for _, r := range root.every("response") {
		if r.first("href").Text == href {
			return r
		}
	}
	return item{}
}

// listed tells whether a multistatus names an address.
func listed(root item, href string) bool { return answered(root, href).there() }

// held is a property a response of a multistatus holds; a property asked for
// and missing is listed under its own status, and does not count.
func held(response item, name string) item {
	for _, stat := range response.every("propstat") {
		if strings.Contains(stat.first("status").Text, "200") {
			if p := stat.first("prop").first(name); p.there() {
				return p
			}
		}
	}
	return item{}
}

// completionLine names what says whether a task is done; a phone sends its own.
func completionLine(line string) bool {
	return strings.HasPrefix(line, "STATUS:") || strings.HasPrefix(line, "PERCENT-COMPLETE:") ||
		strings.HasPrefix(line, "COMPLETED:")
}

// sent is the task a phone sends back: the object the server gave, with its
// completion as iOS writes it. status is "" to say nothing about it. more
// replaces a line by its name, or is added before the task ends.
func sent(object, status string, more ...string) string {
	var lines []string
	for _, line := range strings.Split(strings.TrimRight(object, "\r\n"), "\r\n") {
		if completionLine(line) {
			continue
		}
		if line == "END:VTODO" {
			switch status {
			case "COMPLETED":
				lines = append(lines, "COMPLETED:"+time.Now().UTC().Format("20060102T150405Z"),
					"PERCENT-COMPLETE:100", "STATUS:COMPLETED")
			case "NEEDS-ACTION":
				lines = append(lines, "PERCENT-COMPLETE:0", "STATUS:NEEDS-ACTION")
			}
		}
		lines = append(lines, line)
	}
	for _, line := range more {
		name, _, _ := strings.Cut(line, ":")
		at := len(lines)
		for i, have := range lines {
			if other, _, _ := strings.Cut(have, ":"); other == name {
				at = i
				break
			}
		}
		lines = append(lines[:at], append([]string{line}, lines[at:]...)...)
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}
