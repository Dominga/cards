// Package ics writes the calendar objects a CalDAV client reads and reads the
// one thing a client may write back: whether a task is completed.
//
// The objects are written here rather than by a library: the standard asks for
// lines folded at 75 octets and for texts escaped in a particular way, and the
// same data must always give the same bytes, because a client keeps them apart
// by a hash of the body. The library reads what a client sends.
package ics

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	ics "github.com/emersion/go-ical"

	"github.com/Dominga/cards/internal/store"
)

// KindEvent and KindTask are the kinds of objects, as the standard names the components.
const (
	KindEvent = "VEVENT"
	KindTask  = "VTODO"
)

// productID names the software that wrote an object.
const productID = "-//Cards//Cards//EN"

// Object is one calendar resource: a VEVENT or a VTODO in a calendar of its own.
type Object struct {
	// UID names the object; its file is named after it.
	UID string
	// Data is the whole resource, as it goes to the client.
	Data []byte
	// Kind is Event or Task.
	Kind string
	// Start and End bound the object for a time range a client asks about.
	// All-day items count from midnight UTC; End is exclusive.
	Start, End time.Time
}

// ETag is the hash of the body, quoted the way the header carries it.
func (o *Object) ETag() string {
	sum := sha256.Sum256(o.Data)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// Stored layouts: days and clocks of a card, and timestamps.
const (
	dayLayout    = "2006-01-02"
	clockLayout  = "15:04"
	dateLayout   = "20060102"
	floatingTime = "20060102T150405"
	utcTime      = "20060102T150405Z"
)

// Style is what an object needs to know about the account it is written for.
type Style struct {
	// Morning is the wall-clock time (HH:MM) at which a day rings that has no time of its own.
	Morning string
	// Base is the public address of the server; empty when it is not known, and then an object carries no link.
	Base string
	// Zone is the time zone of the account, nil when it has none. In a zone the
	// time of a card and the morning of a day are told on the clock of the zone,
	// and the object defines the zone for the client. Without one they are told
	// as a local time that names no zone: a client would label a zoned one.
	Zone *time.Location
}

// EventUID names an event of the calendar in a client.
func EventUID(id int64) string { return fmt.Sprintf("event-%d@cards", id) }

// CardUID names a card in a client: as an event, and as a task.
func CardUID(id int64) string { return fmt.Sprintf("card-%d@cards", id) }

// Extension ends the name of the file of an object.
const Extension = ".ics"

// Resource is the name of the file of an object.
func Resource(uid string) string { return uid + Extension }

// ErrNoID is returned for a name that is not the UID of an event or a card.
var ErrNoID = errors.New("not the name of an event or a card")

// SplitUID tells an event from a card and gives the id of the thing.
func SplitUID(uid string) (kind string, id int64, err error) {
	for _, known := range []struct{ prefix, kind string }{{"event-", KindEvent}, {"card-", KindTask}} {
		if !strings.HasPrefix(uid, known.prefix) || !strings.HasSuffix(uid, "@cards") {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(uid, known.prefix), "@cards"), 10, 64)
		if err != nil || n <= 0 {
			break
		}
		return known.kind, n, nil
	}
	return "", 0, ErrNoID
}

// Event writes an event of the calendar. An all-day event stores its days, the
// last one included; an event with a time stores instants in UTC. The reminder
// of an all-day event is a moment of the clock: in the zone of the account
// when it has one, a local one otherwise.
func Event(e *store.Event, st Style) *Object {
	var w writer
	// The zone is defined when the morning the event rings at is told in it.
	w.calendar(st.Zone, e.AllDay && rings(e.ReminderMinutes))
	o := w.begin(KindEvent)
	o.text("UID", EventUID(e.ID))
	o.raw("DTSTAMP", "", stamp(e.CreatedAt))
	o.text("SUMMARY", e.Title)
	o.text("DESCRIPTION", e.Notes)
	o.text("LOCATION", e.Location)
	o.link(st.Base, fmt.Sprintf("/calendar?event=%d", e.ID))

	var start, end time.Time
	if e.AllDay {
		start, end = day(e.StartAt), day(e.EndAt)
		if end.Before(start) {
			end = start
		}
		// The last day is part of the event; the morning after it is where it ends.
		end = end.AddDate(0, 0, 1)
		o.raw("DTSTART", "VALUE=DATE", compact(e.StartAt))
		o.raw("DTEND", "VALUE=DATE", compact(end.Format(dayLayout)))
		o.raw("TRANSP", "", "TRANSPARENT")
	} else {
		start, end = instant(e.StartAt), instant(e.EndAt)
		o.raw("DTSTART", "", stamp(e.StartAt))
		o.raw("DTEND", "", stamp(e.EndAt))
	}
	o.raw("STATUS", "", "CONFIRMED")

	if rings(e.ReminderMinutes) {
		a := o.begin("VALARM")
		a.raw("ACTION", "", "DISPLAY")
		a.text("DESCRIPTION", e.Title)
		if e.AllDay {
			// The day of an all-day event starts at midnight for a client; the
			// reminder is set to the morning instead.
			a.raw("TRIGGER", trigger(st.Zone), alarmAt(start, st.Morning, *e.ReminderMinutes, st.Zone))
		} else {
			a.raw("TRIGGER", "", fmt.Sprintf("-PT%dM", *e.ReminderMinutes))
		}
		a.end()
	}
	o.end()
	return w.object(EventUID(e.ID), KindEvent, start, end)
}

// CardEvent writes an open card with dates as an event. A card without times
// lasts its whole days; one with a time starts and ends at the times it has,
// where a card with one time lasts an hour from it.
func CardEvent(c *store.Card, st Style) *Object {
	zone := st.Zone
	first, last := c.StartDate, c.DueDate
	if first == "" {
		first = c.DueDate
	}
	if last == "" {
		last = c.StartDate
	}
	from, to := day(first), day(last)
	if to.Before(from) {
		to = from
	}
	firstClock, lastClock := "", ""
	switch {
	case c.StartDate != "":
		firstClock = c.StartTime
	case c.DueDate != "":
		firstClock = c.DueTime
	}
	if c.DueDate != "" {
		lastClock = c.DueTime
	} else {
		lastClock = c.StartTime
	}

	var w writer
	// The days of a card need no clock; its times are told in the zone of the account when it has one.
	w.calendar(zone, firstClock != "" || lastClock != "")
	o := w.begin(KindEvent)
	o.text("UID", CardUID(c.ID))
	o.raw("DTSTAMP", "", stamp(c.CreatedAt))
	o.text("SUMMARY", c.Title)
	o.text("DESCRIPTION", c.Description)
	o.categories(c.Labels)
	o.link(st.Base, fmt.Sprintf("/boards/%d?card=%d", c.BoardID, c.ID))

	if firstClock == "" && lastClock == "" {
		o.raw("DTSTART", "VALUE=DATE", compact(first))
		o.raw("DTEND", "VALUE=DATE", compact(to.AddDate(0, 0, 1).Format(dayLayout)))
		o.raw("TRANSP", "", "TRANSPARENT")
		o.raw("STATUS", "", "CONFIRMED")
		o.end()
		return w.object(CardUID(c.ID), KindEvent, from, to.AddDate(0, 0, 1))
	}

	start, end := clock(from, firstClock, zone), clock(to, lastClock, zone)
	if !end.After(start) {
		// A card due at a time on one day is on the calendar for an hour.
		end = start.Add(time.Hour)
	}
	o.raw("DTSTART", zoneParam(zone), start.Format(floatingTime))
	o.raw("DTEND", zoneParam(zone), end.Format(floatingTime))
	o.raw("STATUS", "", "CONFIRMED")
	o.end()
	return w.object(CardUID(c.ID), KindEvent, start, end)
}

// CardTask writes a card as a task. A task that is due at a time rings at that
// time; one that is due on a day rings in the morning of that day, at Morning
// (HH:MM). Both are told on the clock of the zone of the account when it has
// one, and as a local time without a zone otherwise: a client would label a
// zoned one with that zone. A card without a day to be due is a task with
// nothing due, and it rings at no moment.
func CardTask(c *store.Card, st Style) *Object {
	zone := st.Zone
	var w writer
	// The zone is defined when a time of the task or of the alarm it rings is told in it.
	w.calendar(zone, c.DueTime != "" || (c.DueDate != "" && !c.Done()))
	o := w.begin(KindTask)
	o.text("UID", CardUID(c.ID))
	o.raw("DTSTAMP", "", stamp(c.CreatedAt))
	o.text("SUMMARY", c.Title)
	o.text("DESCRIPTION", c.Description)
	o.categories(c.Labels)
	o.link(st.Base, fmt.Sprintf("/boards/%d?card=%d", c.BoardID, c.ID))

	due := day(c.DueDate)
	switch {
	case c.DueTime != "":
		o.raw("DUE", zoneParam(zone), clock(due, c.DueTime, zone).Format(floatingTime))
	case c.DueDate != "":
		o.raw("DUE", "VALUE=DATE", compact(c.DueDate))
	}
	if c.Done() {
		o.raw("STATUS", "", "COMPLETED")
		o.raw("PERCENT-COMPLETE", "", "100")
		o.raw("COMPLETED", "", stamp(c.DoneAt))
	} else {
		o.raw("STATUS", "", "NEEDS-ACTION")
		o.raw("PERCENT-COMPLETE", "", "0")
		// A card without a day to be due has no moment to ring at.
		if c.DueDate != "" {
			a := o.begin("VALARM")
			a.raw("ACTION", "", "DISPLAY")
			a.text("DESCRIPTION", c.Title)
			at := clock(due, c.DueTime, zone)
			if c.DueTime == "" {
				at = clock(due, st.Morning, zone)
			}
			a.raw("TRIGGER", trigger(zone), at.Format(floatingTime))
			a.end()
		}
	}
	o.end()
	return w.object(CardUID(c.ID), KindTask, due, due)
}

// Task is what a client says about a task when it sends one back.
type Task struct {
	UID string
	// Done is the state the client asks for; Says is false when the body says
	// nothing about it.
	Done bool
	Says bool
}

// ErrNoTask is returned for a body that holds no task.
var ErrNoTask = errors.New("no task in the body")

// ReadTask reads the task of a calendar a client sent. A client marks a task
// done in any of three ways, and asks it back with a status that is not
// completed and no completion of its own. A body that says nothing about the
// completion changes nothing: a card is not opened back by a client that left
// the status out.
func ReadTask(data []byte) (task *Task, err error) {
	// The decoder gives up on a malformed line with a panic; a client may send
	// anything, and it is not a failure of the server.
	defer func() {
		if v := recover(); v != nil {
			task, err = nil, ErrNoTask
		}
	}()
	cal, err := ics.NewDecoder(bytes.NewReader(data)).Decode()
	if err != nil {
		return nil, err
	}
	for _, comp := range cal.Children {
		if comp.Name != ics.CompToDo {
			continue
		}
		t := &Task{}
		if p := comp.Props.Get(ics.PropUID); p != nil {
			t.UID = strings.TrimSpace(p.Value)
		}
		status, percent := "", -1
		if p := comp.Props.Get(ics.PropStatus); p != nil {
			status = strings.ToUpper(strings.TrimSpace(p.Value))
		}
		if p := comp.Props.Get(ics.PropPercentComplete); p != nil {
			percent, _ = strconv.Atoi(strings.TrimSpace(p.Value))
		}
		switch {
		case status == "COMPLETED" || comp.Props.Get(ics.PropCompleted) != nil || percent == 100:
			t.Done, t.Says = true, true
		case status != "" || percent >= 0:
			t.Says = true
		}
		return t, nil
	}
	return nil, ErrNoTask
}

// In reports whether the object runs through the span from start to end.
func (o *Object) In(start, end time.Time) bool {
	if o.Kind != KindEvent || o.Start.IsZero() {
		return true
	}
	return o.Start.Before(end) && o.End.After(start)
}

// rings tells whether a reminder is set: a number of minutes, and more than none.
func rings(minutes *int) bool { return minutes != nil && *minutes > 0 }

// zoneParam is the parameter that names the zone of a time; empty without a zone.
func zoneParam(zone *time.Location) string {
	if zone == nil {
		return ""
	}
	return "TZID=" + zone.String()
}

// trigger is the parameter of an alarm set to a moment: a date and a time, in
// the zone of the account when it has one.
func trigger(zone *time.Location) string {
	if zone == nil {
		return "VALUE=DATE-TIME"
	}
	return "VALUE=DATE-TIME;" + zoneParam(zone)
}

// alarmAt is the moment an all-day event rings: the morning of its first day,
// minutes earlier, told on the clock of the zone of the account when it has one.
func alarmAt(first time.Time, morning string, minutes int, zone *time.Location) string {
	// The minutes are counted on the clock, not on the moments: a day before
	// nine in the morning is nine in the morning, in a day with a change of the clocks too.
	before := clock(first, morning, nil).Add(-time.Duration(minutes) * time.Minute)
	return clock(before, before.Format(clockLayout), zone).Format(floatingTime)
}

// writer builds one object, line by line.
type writer struct {
	buf bytes.Buffer
}

// calendar opens the calendar around the object and, when told so, defines
// the zone the times of the object are told in: before the object that names it.
func (w *writer) calendar(zone *time.Location, toldIn bool) {
	w.line("BEGIN:VCALENDAR")
	w.line("VERSION:2.0")
	w.line("PRODID:" + productID)
	w.line("CALSCALE:GREGORIAN")
	if zone != nil && toldIn {
		w.zone(zone)
	}
}

// lineLimit is how many octets a line may have.
const lineLimit = 75

// line writes one line, folded where it is longer than the standard allows.
// A continuation line starts with a space; a character is never cut in two.
func (w *writer) line(text string) {
	rest := []byte(text)
	for {
		limit, prefix := lineLimit, ""
		if len(rest) != len(text) {
			limit, prefix = lineLimit-1, " "
		}
		n := len(rest)
		if n > limit {
			n = limit
			for n > 0 && !utf8.RuneStart(rest[n]) {
				n--
			}
		}
		w.buf.WriteString(prefix)
		w.buf.Write(rest[:n])
		w.buf.WriteString("\r\n")
		if rest = rest[n:]; len(rest) == 0 {
			return
		}
	}
}

// part is a component of the object being written.
type part struct {
	w    *writer
	name string
}

func (w *writer) begin(name string) *part {
	w.line("BEGIN:" + name)
	return &part{w: w, name: name}
}

// begin opens a component inside this one, such as an alarm.
func (p *part) begin(name string) *part { return p.w.begin(name) }

func (p *part) end() { p.w.line("END:" + p.name) }

// raw writes a property whose value needs no escaping. params is empty or
// "NAME=VALUE" in front of it.
func (p *part) raw(name, params, value string) {
	sep := ":"
	if params != "" {
		sep = ";" + params + ":"
	}
	p.w.line(name + sep + value)
}

// text writes a property whose value is a text. Nothing is written for an empty one.
func (p *part) text(name, value string) {
	if value != "" {
		p.raw(name, "", escape(value))
	}
}

// categories writes the names of the labels of a card.
func (p *part) categories(labels []store.Label) {
	names := make([]string, 0, len(labels))
	for _, l := range labels {
		names = append(names, escape(l.Name))
	}
	if len(names) > 0 {
		p.raw("CATEGORIES", "", strings.Join(names, ","))
	}
}

// link points at the place of the object in the app, when the server knows
// its public address.
func (p *part) link(base, path string) {
	if base != "" {
		p.raw("URL", "", base+path)
	}
}

func (w *writer) object(uid, kind string, start, end time.Time) *Object {
	w.line("END:VCALENDAR")
	return &Object{UID: uid, Data: w.buf.Bytes(), Kind: kind, Start: start, End: end}
}

// escape escapes a text the way the standard asks.
func escape(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, ";", "\\;")
	s = strings.ReplaceAll(s, ",", "\\,")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "\\n")
}

// compact turns the day of a card into the day of the standard.
func compact(day string) string { return strings.ReplaceAll(day, "-", "") }

// stamp turns a stored timestamp into the form of the standard, in UTC.
func stamp(rfc3339 string) string {
	t, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return rfc3339
	}
	return t.UTC().Format(utcTime)
}

func instant(rfc3339 string) time.Time {
	t, _ := time.Parse(time.RFC3339, rfc3339)
	return t.UTC()
}

// day reads the day of a card as midnight UTC.
func day(date string) time.Time {
	t, err := time.Parse(dayLayout, date)
	if err != nil {
		return time.Time{}
	}
	return t
}

// clock is a day at a wall-clock time. Without a zone it is a local time that
// names no moment, read as if Greenwich showed it; with a zone it is the moment
// the clock of the zone names.
func clock(day time.Time, hhmm string, zone *time.Location) time.Time {
	at, err := time.Parse(clockLayout, hhmm)
	if err != nil {
		at, _ = time.Parse(clockLayout, "00:00")
	}
	if zone == nil {
		zone = time.UTC
	}
	return time.Date(day.Year(), day.Month(), day.Day(), at.Hour(), at.Minute(), 0, 0, zone)
}
