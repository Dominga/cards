package caldav

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Dominga/cards/internal/ics"
	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/zone"
)

// collection is one of the calendars a client shows.
type collection struct {
	path string
	// kind is the component its objects are made of.
	kind string
	// color is the color a client gives the calendar.
	color string
	// writable lets a client change the completion of its tasks.
	writable bool
	name     map[string]string
	note     map[string]string
}

// The two collections: what is on the calendar, and what is to be done.
var (
	events = &collection{
		path: EventsPath, kind: ics.KindEvent, color: "#228BE6",
		name: map[string]string{"ru": "Cards: Календарь", "en": "Cards: Calendar"},
		note: map[string]string{"ru": "События и карточки с датами с доски семьи", "en": "Events and dated cards of the family board"},
	}
	tasks = &collection{
		path: TasksPath, kind: ics.KindTask, color: "#40C057", writable: true,
		name: map[string]string{"ru": "Cards: Напоминания", "en": "Cards: Reminders"},
		note: map[string]string{"ru": "Карточки со сроком и добавленные в Напоминания с доски семьи", "en": "Cards with a due date or added to Reminders from the family board"},
	}
	both = []*collection{events, tasks}
)

func (c *collection) title(locale string) string       { return said(c.name, locale) }
func (c *collection) description(locale string) string { return said(c.note, locale) }

// said is the text of a collection in the language of the user.
func said(texts map[string]string, locale string) string {
	if text, ok := texts[locale]; ok {
		return text
	}
	return texts[store.DefaultLocale]
}

// A client is given the whole calendar and asks for a span of time itself.
const (
	allFrom     = "1970-01-01T00:00:00Z"
	allTo       = "9999-12-31T00:00:00Z"
	allDaysFrom = "1970-01-01"
	allDaysTo   = "9999-12-31"
)

// taskKept is how long a completed card stays a task: long enough for a
// client to see it completed before it disappears.
const taskKept = 30 * 24 * time.Hour

// objects returns everything a collection holds for a user, in the order of
// the time each object starts.
func (s *Server) objects(ctx context.Context, user *store.User, c *collection) ([]*ics.Object, error) {
	st := s.style(user)
	var objects []*ics.Object
	if c == events {
		happening, err := s.store.Events(ctx, user.ID, allFrom, allTo, allDaysFrom, allDaysTo)
		if err != nil {
			return nil, err
		}
		for _, e := range happening {
			objects = append(objects, ics.Event(e, st))
		}
		cards, err := s.store.DatedCards(ctx, user.ID, allDaysFrom, allDaysTo)
		if err != nil {
			return nil, err
		}
		for _, card := range cards {
			objects = append(objects, ics.CardEvent(card, st))
		}
	} else {
		cards, err := s.store.TaskCards(ctx, user.ID, user.RemindersScope, store.FormatTime(time.Now().Add(-taskKept)))
		if err != nil {
			return nil, err
		}
		for _, card := range cards {
			objects = append(objects, ics.CardTask(card, st))
		}
	}
	sort.SliceStable(objects, func(i, j int) bool {
		if !objects[i].Start.Equal(objects[j].Start) {
			return objects[i].Start.Before(objects[j].Start)
		}
		return objects[i].UID < objects[j].UID
	})
	return objects, nil
}

// object returns one object of a collection, or ErrNotFound when there is no
// such object for the user.
func (s *Server) object(ctx context.Context, user *store.User, c *collection, uid string) (*ics.Object, error) {
	kind, id, err := ics.SplitUID(uid)
	if err != nil {
		return nil, store.ErrNotFound
	}
	if kind == ics.KindEvent {
		if c != events {
			return nil, store.ErrNotFound
		}
		event, err := s.store.EventByID(ctx, id, user.ID)
		if err != nil {
			return nil, err
		}
		return ics.Event(event, s.style(user)), nil
	}
	card, err := s.store.CardByID(ctx, id, user.ID)
	if err != nil {
		return nil, err
	}
	o := cardObject(c, card, s.style(user))
	if o == nil {
		return nil, store.ErrNotFound
	}
	return o, nil
}

// cardObject is a card as a collection shows it. On the calendar it is an
// event while it is open and has dates. It is a task while it has a due day or
// stands among the reminders, and for a while after it was completed; nil when
// the collection does not show it.
func cardObject(c *collection, card *store.Card, st ics.Style) *ics.Object {
	if c == events {
		if card.Done() || (card.StartDate == "" && card.DueDate == "") {
			return nil
		}
		return ics.CardEvent(card, st)
	}
	if (card.DueDate == "" && !card.InReminders) || (card.Done() && card.DoneAt < store.FormatTime(time.Now().Add(-taskKept))) {
		return nil
	}
	return ics.CardTask(card, st)
}

// style is what the objects of a user are written with: the morning of a day,
// the public address of the server, and the zone of the account.
func (s *Server) style(user *store.User) ics.Style {
	st := ics.Style{Morning: s.morning, Base: s.base}
	// A zone the server does not know is left out, and the times are told as before.
	st.Zone, _ = zone.Load(user.TimeZone)
	return st
}

// What a client may do with a collection.
const (
	readOnly = `<D:privilege><D:read/></D:privilege>`
	canWrite = readOnly + `<D:privilege><D:write/></D:privilege><D:privilege><D:write-content/></D:privilege>`
)

// The XML of the properties that do not depend on a request. The reports are
// named as RFC 3253 says: supported-report and report are of DAV, and only
// the report itself may be of the calendar namespace.
const (
	supportedReports = `<D:supported-report><D:report><C:calendar-query/></D:report></D:supported-report>` +
		`<D:supported-report><D:report><C:calendar-multiget/></D:report></D:supported-report>` +
		`<D:supported-report><D:report><D:expand-property/></D:report></D:supported-report>` +
		`<D:supported-report><D:report><D:principal-property-search/></D:report></D:supported-report>` +
		`<D:supported-report><D:report><D:principal-search-property-set/></D:report></D:supported-report>`
	supportedData = `<C:calendar-data content-type="text/calendar" version="2.0"/>`
)

// rootProps are what the root of the site tells about itself: a collection,
// and nothing of the user but where the principal of the user is.
func rootProps() map[string]string {
	return map[string]string{
		"resourcetype":           "<D:collection/>",
		"current-user-principal": `<D:href>` + Home + `</D:href>`,
		"displayname":            "Cards",
		"supported-report-set":   supportedReports,
	}
}

// principalProps are what the home of the calendars tells about itself. The
// home is the principal of the signed-in user at the same time: a phone asks
// it for the calendars of the user, and for the addresses the user is known
// by. The user has no address of the server's own, so the principal itself
// stands for one.
func principalProps() map[string]string {
	self := `<D:href>` + Home + `</D:href>`
	return map[string]string{
		"resourcetype":              "<D:collection/><D:principal/>",
		"current-user-principal":    self,
		"principal-URL":             self,
		"principal-collection-set":  self,
		"calendar-home-set":         self,
		"calendar-user-address-set": self,
		"displayname":               "Cards",
		"supported-report-set":      supportedReports,
	}
}

// kept are the properties of a calendar that a client may set for its user
// alone, by the namespace each is asked in. The place of a list among the
// lists of the user is one: a phone gives a list of reminders its place as
// soon as it sees the list, and asks again and again until the place is kept.
var kept = map[string]string{
	"calendar-order": nsApple,
}

// longest is the most that is kept of such a property: a place is a short thing.
const longest = 64

// collectionProps is what a collection tells about itself. ctag is the change
// counter of the server: a client asks for it to know whether to ask for more.
// What a client set on the collection for this user is told with the rest, and
// in which namespace the client asks decides between properties that differ by it.
func (s *Server) collectionProps(ctx context.Context, user *store.User, c *collection, ctag int64, req *request) (map[string]string, error) {
	privileges := readOnly
	if c.writable {
		privileges = canWrite
	}
	settings, err := s.store.CalendarSettings(ctx, user.ID, c.path)
	if err != nil {
		return nil, err
	}
	props := map[string]string{
		"resourcetype":                     "<D:collection/><C:calendar/>",
		"displayname":                      escape(c.title(user.Locale)),
		"calendar-description":             escape(c.description(user.Locale)),
		"calendar-color":                   c.color,
		"supported-calendar-component-set": `<C:comp name="` + c.kind + `"/>`,
		"supported-calendar-data":          supportedData,
		"current-user-privilege-set":       privileges,
		"getctag":                          strconv.FormatInt(ctag, 10),
		"getetag":                          `"` + strconv.FormatInt(ctag, 10) + `"`,
		"owner":                            `<D:href>` + Home + `</D:href>`,
		"supported-report-set":             supportedReports,
	}
	// The time zone of a calendar is a definition of the zone in the namespace of
	// the calendar, and a name alone in the one of Apple. An iPhone asks for the
	// first, and is told it; a name for the other is not kept.
	if loc, _ := zone.Load(user.TimeZone); loc != nil {
		if p, ok := req.askedIn("calendar-timezone"); !ok || req.all || req.names || p.space == "" || p.space == nsCalDAV {
			props["calendar-timezone"] = escape(ics.ZoneDefinition(loc))
		}
	}
	for name, value := range settings {
		if _, ok := kept[name]; ok {
			props[name] = escape(value)
		}
	}
	return props, nil
}

// objectProps is what one object tells about itself.
func objectProps(o *ics.Object) map[string]string {
	return map[string]string{
		"resourcetype":     "",
		"getetag":          escape(o.ETag()),
		"getcontenttype":   "text/calendar; charset=utf-8",
		"getcontentlength": strconv.Itoa(len(o.Data)),
		"calendar-data":    escape(string(o.Data)),
	}
}

// request is what a PROPFIND or a REPORT asks about resources.
type request struct {
	// names asks only for the names of the properties.
	names bool
	// all asks for everything a resource has.
	all bool
	// brief asks to hear only of the properties there are and nothing of those
	// that are missing: Prefer: return=minimal, or Brief: t.
	brief bool
	// asked are the properties asked for, in the namespaces of the client.
	asked []property
}

// readRequest reads the body of a PROPFIND. Without a body everything is asked for.
func readRequest(r *http.Request) (*request, error) {
	data, err := readBody(r)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return &request{all: true, brief: askedBriefly(r)}, nil
	}
	root, err := readXML(data)
	if err != nil {
		return nil, err
	}
	if root.name != "propfind" {
		return nil, ErrNotXML
	}
	req := ask(root)
	req.brief = askedBriefly(r)
	return req, nil
}

// askedBriefly tells whether a client asked not to be told of the properties
// that are missing. Prefer: return=minimal says so (RFC 7240); Brief: t said
// so before it came, and a phone sends both.
func askedBriefly(r *http.Request) bool {
	for _, pref := range strings.Split(r.Header.Get("Prefer"), ",") {
		if strings.EqualFold(strings.TrimSpace(pref), "return=minimal") {
			return true
		}
	}
	brief := strings.TrimSpace(r.Header.Get("Brief"))
	return strings.EqualFold(brief, "t") || strings.EqualFold(brief, "true")
}

// ask reads the prop element of a request. Without one, everything is asked for.
func ask(root *element) *request {
	req := &request{}
	switch {
	case root.get("propname") != nil:
		req.names = true
	case root.get("allprop") != nil:
		req.all = true
	case root.get("prop") != nil:
		for _, p := range root.get("prop").children {
			req.asked = append(req.asked, property{name: p.name, space: p.space})
		}
	default:
		req.all = true
	}
	return req
}

// describe answers for one resource: the properties it has of those asked for,
// and the names of the rest, unless the client asked not to hear of them. A
// property is answered in the namespace the client asked it in.
func describe(href string, have map[string]string, req *request) answer {
	a := answer{href: href, bare: req.names}
	for name, inner := range have {
		if req.all || req.names || req.wants(name) {
			space := ""
			if p, ok := req.askedIn(name); ok {
				space = p.space
			}
			a.found = append(a.found, property{name: name, space: space, inner: inner})
		}
	}
	if !req.all && !req.names && !req.brief {
		for _, p := range req.asked {
			if _, ok := have[p.name]; !ok {
				a.missing = append(a.missing, p)
			}
		}
	}
	byName(a.found)
	byName(a.missing)
	return a
}

// wants tells whether the property was asked for.
func (req *request) wants(name string) bool {
	_, ok := req.askedIn(name)
	return ok
}

// askedIn tells in which namespace the property was asked for.
func (req *request) askedIn(name string) (property, bool) {
	for _, p := range req.asked {
		if p.name == name {
			return p, true
		}
	}
	return property{}, false
}

// filter is what a calendar-query selects: the kind of component, and the span
// of time an object runs through.
type filter struct {
	kind string
	// from and to bound the objects; to is exclusive. timed says whether they were given.
	from, to time.Time
	timed    bool
}

// readFilter reads the filter of a calendar-query. Without one everything matches.
func readFilter(root *element) *filter {
	f := &filter{}
	comp := root.get("filter")
	// The calendar holds components; a query names one of them, and a time range for it.
	for comp != nil {
		next := comp.get("comp-filter")
		if next == nil {
			break
		}
		if name := next.attr("name"); name != "" && name != "VCALENDAR" {
			f.kind = name
		}
		if span := next.get("time-range"); span != nil {
			f.from, f.to = moment(span.attr("start")), moment(span.attr("end"))
			f.timed = !f.from.IsZero() || !f.to.IsZero()
		}
		comp = next
	}
	return f
}

// The open ends of a time range: everything there has ever been, and
// everything there ever will be.
var (
	longAgo    = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	farFuture  = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	timeLayout = []string{"20060102T150405Z", "20060102T150405", "20060102"}
)

// matches tells whether an object is what a query asks for.
func (f *filter) matches(o *ics.Object) bool {
	if f.kind != "" && f.kind != o.Kind {
		return false
	}
	if !f.timed {
		return true
	}
	from, to := f.from, f.to
	if from.IsZero() {
		from = longAgo
	}
	if to.IsZero() {
		to = farFuture
	}
	return o.Start.Before(to) && o.End.After(from)
}

// moment reads the time of a time range, in UTC or as a local one.
func moment(value string) time.Time {
	for _, layout := range timeLayout {
		if t, err := time.Parse(layout, value); err == nil {
			return t
		}
	}
	return time.Time{}
}

// pathOf turns the href a client sends into a path: a client writes it from
// the root of the server or as a full address.
func pathOf(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return href
	}
	return u.Path
}
