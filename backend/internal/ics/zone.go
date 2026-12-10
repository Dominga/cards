package ics

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"time"
)

// A client that reads a time with a TZID needs the zone defined in the object
// it reads: a VTIMEZONE that says how the clocks of the zone change. The
// changes are read from the tz database as the server has it, once per zone.

// observance is one spell of a clock: when it began, read on the clock it came
// from, and the clocks on both sides of the change.
type observance struct {
	// daylight says the component: DAYLIGHT for the summer clock, STANDARD for the rest.
	daylight bool
	// start is the first moment of the observance, on the clock it came from.
	start time.Time
	// from and to are the offsets of the clock before and after, in seconds.
	from, to int
	// name is what the clock is called once it has changed.
	name string
	// rule repeats the observance every year; empty when it happened once.
	rule string
}

// zoneDef is a zone as a client needs it defined.
type zoneDef struct {
	id          string
	observances []observance
}

// change is one change of the clocks of a zone.
type change struct {
	// at is the moment of the change; start is the same moment on the clock it came from.
	at, start time.Time
	o         observance
	// day is the day of the month it fell on, as a rule counts it from the
	// first of the month ("3SU") and from the last one ("-1SU"). A side is
	// empty where the count would say another thing in a month of another length.
	fromFirst, fromLast string
}

// The years a zone is read over, counting from the current one. A rule that
// holds through the longer span is told as a rule that goes on for ever. A
// zone without one is told change by change over the shorter span, which keeps
// an object small; before and after it a client goes on with the clock it read
// last.
const (
	ruleBack, ruleAhead   = 10, 10
	plainBack, plainAhead = 1, 3
)

var (
	zonesMu sync.Mutex
	zones   = map[string]*zoneDef{}
)

// defined is the zone as a client needs it, read once and kept.
func defined(loc *time.Location) *zoneDef {
	zonesMu.Lock()
	defer zonesMu.Unlock()
	def := zones[loc.String()]
	if def == nil {
		def = define(loc.String(), loc, time.Now())
		zones[loc.String()] = def
	}
	return def
}

// define tells the changes of the clocks of a zone around a moment as a client
// needs them. In most zones every year changes its clocks the same way, and
// there a rule per change is the whole zone. The others change them on days
// that move from year to year, and there every change near the moment is told.
func define(id string, loc *time.Location, now time.Time) *zoneDef {
	def := &zoneDef{id: id}
	year := now.Year()
	january := func(y int) time.Time { return time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC) }
	years := ruleBack + ruleAhead + 1
	changes := changesBetween(loc, january(year-ruleBack), january(year+ruleAhead+1))
	if sides := yearly(changes, years); len(sides) > 0 {
		for i, c := range changes[:len(sides)] {
			o := c.o
			o.start, o.rule = c.start, rule(c, sides[i] == "first")
			def.observances = append(def.observances, o)
		}
		byOffset(def.observances)
		return def
	}
	// No rule: the changes near the moment, one by one. The one before them
	// comes first, so that a client knows the clock of the zone from then on.
	plain, end := january(year-plainBack), january(year+plainAhead+1)
	near := changesBetween(loc, plain, end)
	if last, ok := changeBefore(loc, plain); ok {
		near = append([]change{last}, near...)
	}
	for _, c := range near {
		o := c.o
		o.start = c.start
		def.observances = append(def.observances, o)
	}
	byOffset(def.observances)
	if len(def.observances) == 0 {
		// The clock has not changed since 1970: it is what it is now, and has been since then.
		name, offset := now.In(loc).Zone()
		def.observances = []observance{{
			daylight: now.In(loc).IsDST(), start: time.Date(1970, time.January, 1, 0, 0, 0, 0, time.UTC),
			from: offset, to: offset, name: name,
		}}
	}
	return def
}

// byOffset says which spells of a zone are its summer ones for a client: the
// ones with the greater offset. A few zones keep a clock under the flag of
// summer time that is behind their other one (Dublin counts its summer as the
// standard and the time of Ramadan in Morocco as the summer), and a client
// that expects the summer to be ahead of the winter would read them an hour off.
// A zone of one spell is left as it is flagged.
func byOffset(observances []observance) {
	if len(observances) < 2 {
		return
	}
	lowest := observances[0].to
	for _, o := range observances[1:] {
		lowest = min(lowest, o.to)
	}
	for i := range observances {
		observances[i].daylight = observances[i].to > lowest
	}
}

// changeBefore is the last change of the clocks of a zone before a moment.
// False when the zone has not changed since the clocks are counted from.
func changeBefore(loc *time.Location, before time.Time) (change, bool) {
	start, _ := before.Add(-time.Second).In(loc).ZoneBounds()
	if start.IsZero() || start.Before(countedFrom) {
		return change{}, false
	}
	return changeAt(start), true
}

// countedFrom is where the changes of a clock are read from: an object of this
// app has nothing older.
var countedFrom = time.Date(1970, time.January, 1, 0, 0, 0, 0, time.UTC)

// yearly tells whether every year changes its clocks the same way. It gives,
// for each change of a year in order, the side of the month its day is counted
// from ("first" or "last"), and nil when there is no such rule: a change has to
// fall on the same day of the year every time, in the same way, between the
// same clocks.
func yearly(changes []change, years int) []string {
	per := len(changes) / years
	if per == 0 || len(changes) != per*years {
		return nil
	}
	// The years pass in order, each change at its place in its year.
	for i, c := range changes {
		if c.at.Year() != changes[0].at.Year()+i/per {
			return nil
		}
	}
	sides := make([]string, per)
	for place := range sides {
		if sides[place] = sideOf(changes, per, place); sides[place] == "" {
			return nil
		}
	}
	return sides
}

// sideOf is from which side of the month the day of a change is counted, so
// that every year falls on it; "" when no side says the same day every year.
// The month, the time of day and the clocks on both sides are the same too.
func sideOf(changes []change, per, place int) string {
	day := func(c change, side string) string {
		if side == "first" {
			return c.fromFirst
		}
		return c.fromLast
	}
	rest := func(c change) string {
		return fmt.Sprintf("%d %s %d %d %s %v", c.start.Month(), c.start.Format("150405"), c.o.from, c.o.to, c.o.name, c.o.daylight)
	}
	for _, side := range []string{"first", "last"} {
		alike := day(changes[place], side) != ""
		for i := place + per; alike && i < len(changes); i += per {
			alike = day(changes[i], side) == day(changes[place], side) && rest(changes[i]) == rest(changes[place])
		}
		if alike {
			return side
		}
	}
	return ""
}

// rule is how an observance repeats every year: on the day of the month it
// fell on, counted from the side that tells the same day every year.
func rule(c change, fromFirst bool) string {
	day := c.fromLast
	if fromFirst {
		day = c.fromFirst
	}
	return fmt.Sprintf("FREQ=YEARLY;BYDAY=%s;BYMONTH=%d", day, c.start.Month())
}

// changesBetween are the changes of the clocks of a zone from one moment up to
// another, in order.
func changesBetween(loc *time.Location, from, to time.Time) []change {
	var out []change
	for at := from.In(loc); at.Before(to); {
		_, end := at.ZoneBounds()
		if end.IsZero() || !end.Before(to) || !end.After(at) {
			break
		}
		out = append(out, changeAt(end))
		at = end
	}
	return out
}

// changeAt is the change of the clocks of a zone at the moment of the change,
// which is on the clock of the zone.
func changeAt(end time.Time) change {
	_, before := end.Add(-time.Second).Zone()
	name, after := end.Zone()
	// The same moment on the clock it came from: the hands of Greenwich, moved by the old offset.
	start := end.UTC().Add(time.Duration(before) * time.Second)
	c := change{at: end, start: start, o: observance{daylight: end.IsDST(), from: before, to: after, name: name}}
	d, weekday := start.Day(), strings.ToUpper(start.Weekday().String()[:2])
	if d <= 28 {
		// At most the fourth of its weekday: which one it is does not depend on how long the month is.
		c.fromFirst = fmt.Sprintf("%d%s", (d-1)/7+1, weekday)
	}
	month := time.Date(start.Year(), start.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	if left := month.AddDate(0, 0, -1).Day() - d; left <= 27 {
		c.fromLast = fmt.Sprintf("-%d%s", left/7+1, weekday)
	}
	return c
}

// offset is an offset of a clock the way the standard writes it: +0300, -1130.
func offset(seconds int) string {
	sign := "+"
	if seconds < 0 {
		sign, seconds = "-", -seconds
	}
	return fmt.Sprintf("%s%02d%02d", sign, seconds/3600, seconds%3600/60)
}

// ZoneDefinition is the zone as the standard defines it for a client: one
// VTIMEZONE component, its lines ended by LF.
func ZoneDefinition(loc *time.Location) string {
	var w writer
	w.zone(loc)
	return string(bytes.ReplaceAll(w.buf.Bytes(), []byte("\r\n"), []byte("\n")))
}

// zone writes the definition of a zone, before the object that names it.
func (w *writer) zone(loc *time.Location) {
	def := defined(loc)
	w.line("BEGIN:VTIMEZONE")
	w.line("TZID:" + def.id)
	for _, o := range def.observances {
		kind := "STANDARD"
		if o.daylight {
			kind = "DAYLIGHT"
		}
		w.line("BEGIN:" + kind)
		w.line("DTSTART:" + o.start.Format(floatingTime))
		if o.rule != "" {
			w.line("RRULE:" + o.rule)
		}
		w.line("TZOFFSETFROM:" + offset(o.from))
		w.line("TZOFFSETTO:" + offset(o.to))
		w.line("TZNAME:" + o.name)
		w.line("END:" + kind)
	}
	w.line("END:VTIMEZONE")
}
