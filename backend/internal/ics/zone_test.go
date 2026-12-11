package ics

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	ics "github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"

	"github.com/Dominga/cards/internal/store"
)

// june is a fixed moment to read the zones around: the first of June 2026.
var june = time.Date(2026, time.June, 1, 12, 0, 0, 0, time.UTC)

func mustZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return loc
}

// said is an observance as a line: its component, when it begins, how it goes
// on, and the clocks on both sides.
func said(o observance) string {
	kind := "STANDARD"
	if o.daylight {
		kind = "DAYLIGHT"
	}
	rule := " once"
	if o.rule != "" {
		rule = " " + o.rule
	}
	return kind + " " + o.start.Format(floatingTime) + rule + " " + offset(o.from) + " > " + offset(o.to) + " " + o.name
}

func saidAll(def *zoneDef) []string {
	all := make([]string, len(def.observances))
	for i, o := range def.observances {
		all[i] = said(o)
	}
	return all
}

func TestAClockThatStoppedChanging(t *testing.T) {
	// Moscow last changed its clocks in 2014: from then on the definition is exact, and before it a client reads the old clock.
	moscow := define("Europe/Moscow", mustZone(t, "Europe/Moscow"), june)
	if got, want := strings.Join(saidAll(moscow), ";"), "STANDARD 20141026T020000 once +0400 > +0300 MSK"; got != want {
		t.Errorf("Moscow is told as %s, want %s", got, want)
	}
	// Greenwich has not changed since the clocks are counted from.
	utc := define("UTC", mustZone(t, "UTC"), june)
	if got, want := strings.Join(saidAll(utc), ";"), "STANDARD 19700101T000000 once +0000 > +0000 UTC"; got != want {
		t.Errorf("Greenwich is told as %s, want %s", got, want)
	}
}

func TestAClockThatChangesTheSameWayEveryYear(t *testing.T) {
	for name, want := range map[string][]string{
		// The span begins in 2016: the first changes of a zone in it are the ones told, with the rule they follow.
		"Europe/Berlin": {
			"DAYLIGHT 20160327T020000 FREQ=YEARLY;BYDAY=-1SU;BYMONTH=3 +0100 > +0200 CEST",
			"STANDARD 20161030T030000 FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10 +0200 > +0100 CET",
		},
		// The second Sunday of March is counted from the first of the month.
		"America/New_York": {
			"DAYLIGHT 20160313T020000 FREQ=YEARLY;BYDAY=2SU;BYMONTH=3 -0500 > -0400 EDT",
			"STANDARD 20161106T020000 FREQ=YEARLY;BYDAY=1SU;BYMONTH=11 -0400 > -0500 EST",
		},
		// South of the equator the year begins in summer time.
		"Australia/Sydney": {
			"STANDARD 20160403T030000 FREQ=YEARLY;BYDAY=1SU;BYMONTH=4 +1100 > +1000 AEST",
			"DAYLIGHT 20161002T020000 FREQ=YEARLY;BYDAY=1SU;BYMONTH=10 +1000 > +1100 AEDT",
		},
		// The database keeps the summer of Dublin as its standard and its winter under the flag of summer time. A client is told the clock that is ahead as the summer one.
		"Europe/Dublin": {
			"DAYLIGHT 20160327T010000 FREQ=YEARLY;BYDAY=-1SU;BYMONTH=3 +0000 > +0100 IST",
			"STANDARD 20161030T020000 FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10 +0100 > +0000 GMT",
		},
		// Half an hour of summer time, at a quarter to the hour.
		"Pacific/Chatham": {
			"STANDARD 20160403T034500 FREQ=YEARLY;BYDAY=1SU;BYMONTH=4 +1345 > +1245 +1245",
			"DAYLIGHT 20160925T024500 FREQ=YEARLY;BYDAY=-1SU;BYMONTH=9 +1245 > +1345 +1345",
		},
	} {
		def := define(name, mustZone(t, name), june)
		if got := strings.Join(saidAll(def), "\n"); got != strings.Join(want, "\n") {
			t.Errorf("%s is told as\n%s\nwant\n%s", name, got, strings.Join(want, "\n"))
		}
	}
}

func TestAClockThatChangesOnDaysThatMove(t *testing.T) {
	// Morocco goes by Ramadan: the days move from year to year, and no rule says them.
	casablanca := define("Africa/Casablanca", mustZone(t, "Africa/Casablanca"), june)
	from, to := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC), time.Date(2030, time.January, 1, 0, 0, 0, 0, time.UTC)
	if len(casablanca.observances) < 6 {
		t.Errorf("Casablanca is told by %d changes, want one for every change near now", len(casablanca.observances))
	}
	for i, o := range casablanca.observances {
		if o.rule != "" {
			t.Errorf("a change of Casablanca is told as a rule: %s", said(o))
		}
		// Morocco calls the time of Ramadan its summer, though the clock stands behind the other one. A client is told the other way round.
		if o.daylight != (offset(o.to) == "+0100") {
			t.Errorf("a spell of Casablanca at %s is told as the summer one: %v", offset(o.to), o.daylight)
		}
		// The first change is the one before the span, so that the clock before the rest is known; every other lies in the span.
		if at := o.start.Add(-time.Duration(o.from) * time.Second); at.After(to) || i > 0 && at.Before(from) || i == 0 && !at.Before(from) {
			t.Errorf("a change of Casablanca is told at %s, which is not where it belongs", at)
		}
	}
	// The span is short enough to keep an object small: under two thousand octets.
	if n := len(ZoneDefinition(mustZone(t, "Africa/Casablanca"))); n > 2000 {
		t.Errorf("the definition of Casablanca is %d octets", n)
	}
}

// readRule turns the rule of an observance into the options the library reads.
func readRule(t *testing.T, o observance) rrule.ROption {
	t.Helper()
	opt := rrule.ROption{Freq: rrule.YEARLY, Dtstart: o.start.UTC()}
	for _, part := range strings.Split(o.rule, ";") {
		key, value, _ := strings.Cut(part, "=")
		switch key {
		case "FREQ":
		case "BYDAY":
			// A day comes as -1SU, 2SU or SU.
			day := strings.TrimLeft(value, "-0123456789")
			n := 0
			if head := strings.TrimSuffix(value, day); head != "" {
				var err error
				if n, err = strconv.Atoi(head); err != nil {
					t.Fatalf("the rule of a day: %s", o.rule)
				}
			}
			weekday := map[string]rrule.Weekday{"MO": rrule.MO, "TU": rrule.TU, "WE": rrule.WE, "TH": rrule.TH, "FR": rrule.FR, "SA": rrule.SA, "SU": rrule.SU}[day]
			opt.Byweekday = []rrule.Weekday{weekday.Nth(n)}
		case "BYMONTH":
			month, err := strconv.Atoi(value)
			if err != nil {
				t.Fatalf("the rule of a month: %s", o.rule)
			}
			opt.Bymonth = []int{month}
		default:
			t.Fatalf("a rule says %s", part)
		}
	}
	return opt
}

// TestEveryZoneOfTheHostIsToldAsItChanges reads every zone the server can
// reach on this machine and looks that what a client is told is what the zone does.
func TestEveryZoneOfTheHostIsToldAsItChanges(t *testing.T) {
	const root = "/usr/share/zoneinfo"
	if _, err := os.Stat(root); err != nil {
		t.Skip("the host has no tz database to read")
	}
	var names []string
	// Aliases and the files that are not a zone are left out; the zones behind the aliases are there by their own names.
	skip := func(rel string) bool {
		return strings.Contains(rel, "/") && (strings.HasPrefix(rel, "posix/") || strings.HasPrefix(rel, "right/")) ||
			!strings.Contains(rel, "/") || strings.HasSuffix(rel, ".tab") || strings.Contains(rel, "leap") || rel == "posixrules" || rel == "localtime"
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if !skip(rel) {
			names = append(names, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)

	for _, name := range names {
		loc, err := time.LoadLocation(name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		def := define(name, loc, june)
		if len(def.observances) == 0 {
			t.Errorf("%s is told as nothing", name)
			continue
		}
		year := june.Year()
		rules := time.Date(year-ruleBack, time.January, 1, 0, 0, 0, 0, time.UTC)
		plain := time.Date(year-plainBack, time.January, 1, 0, 0, 0, 0, time.UTC)
		// What the zone really does: the changes in the span its definition covers.
		span, told := rules, def.observances[0].rule != ""
		if !told {
			span = plain
		}
		end := time.Date(year+ruleAhead+1, time.January, 1, 0, 0, 0, 0, time.UTC)
		if !told {
			end = time.Date(year+plainAhead+1, time.January, 1, 0, 0, 0, 0, time.UTC)
		}
		var expansions []*rrule.RRule
		for _, o := range def.observances {
			// The change is told as it is: on the moment of the change the clock reads what it is told to read.
			at := o.start.Add(-time.Duration(o.from) * time.Second)
			if _, before := at.In(loc).Add(-time.Second).Zone(); before != o.from {
				t.Errorf("%s: before %s the clock is %s, told %s", name, at, offset(before), offset(o.from))
			}
			if _, after := at.In(loc).Zone(); after != o.to {
				t.Errorf("%s: from %s the clock is %s, told %s", name, at, offset(after), offset(o.to))
			}
			if o.rule == "" {
				continue
			}
			r, err := rrule.NewRRule(readRule(t, o))
			if err != nil {
				t.Errorf("%s: %s: %v", name, o.rule, err)
				continue
			}
			expansions = append(expansions, r)
		}
		changes := changesBetween(loc, span, end)
		if told {
			// Every change of the zone in the span is said by a rule, at the moment it comes.
			for _, c := range changes {
				said := false
				for _, r := range expansions {
					for _, at := range r.Between(c.start.AddDate(0, 0, -1), c.start.AddDate(0, 0, 1), true) {
						said = said || at.Equal(c.start)
					}
				}
				if !said {
					t.Errorf("%s: the change at %s is said by no rule", name, c.start.Format(floatingTime))
				}
			}
		} else {
			// A zone without a rule is told change by change: each one in the span, and no other than the one before them.
			var told []time.Time
			for _, o := range def.observances {
				told = append(told, o.start.Add(-time.Duration(o.from)*time.Second))
			}
			earlier := 0
			for _, at := range told {
				if at.Before(span) {
					earlier++
				}
			}
			if earlier > 1 {
				t.Errorf("%s is told %d changes from before the span", name, earlier)
			}
			for _, c := range changes {
				if !slices.ContainsFunc(told, c.at.Equal) {
					t.Errorf("%s: the change at %s is not told", name, c.start.Format(floatingTime))
				}
			}
		}
	}
}

func TestTheDefinitionOfAZoneReadsBack(t *testing.T) {
	text := ZoneDefinition(mustZone(t, "America/New_York"))
	if !strings.HasPrefix(text, "BEGIN:VTIMEZONE\n") || !strings.HasSuffix(text, "END:VTIMEZONE\n") || strings.Contains(text, "\r") {
		t.Errorf("the definition of a zone is %q", text)
	}
	cal, err := ics.NewDecoder(strings.NewReader("BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" + strings.ReplaceAll(text, "\n", "\r\n") + "END:VCALENDAR\r\n")).Decode()
	if err != nil || len(cal.Children) != 1 || cal.Children[0].Name != ics.CompTimezone {
		t.Fatalf("the definition of a zone reads back as %v, %v", cal, err)
	}
}

func TestATaskInTheZoneOfTheAccount(t *testing.T) {
	moscow, berlin := mustZone(t, "Europe/Moscow"), mustZone(t, "Europe/Berlin")
	card := &store.Card{ID: 9, BoardID: 1, Title: "Записаться к стоматологу", DueDate: "2026-12-17", DueTime: "10:30", CreatedAt: created}

	o := CardTask(card, Style{Morning: "09:00", Zone: moscow})
	has(t, o.Data,
		"BEGIN:VTIMEZONE", "TZID:Europe/Moscow", "BEGIN:STANDARD", "TZOFFSETTO:+0300", "TZNAME:MSK", "END:VTIMEZONE",
		"DUE;TZID=Europe/Moscow:20261217T103000", "TRIGGER;VALUE=DATE-TIME;TZID=Europe/Moscow:20261217T103000",
	)
	// The zone is defined before the task that names it.
	if lines := lines(t, o.Data); indexOf(lines, "END:VTIMEZONE") > indexOf(lines, "BEGIN:VTODO") {
		t.Error("the zone is defined after the task")
	}
	// Without a zone the time is a local one, as before, and the object carries no zone.
	hasNot(t, CardTask(card, plain).Data, "BEGIN:VTIMEZONE")
	has(t, CardTask(card, plain).Data, "DUE:20261217T103000")

	// A day rings in the morning on the clock of the zone; the day itself is a date.
	day := &store.Card{ID: 8, BoardID: 1, Title: "Оплатить", DueDate: "2026-12-12", CreatedAt: created}
	has(t, CardTask(day, Style{Morning: "09:00", Zone: berlin}).Data,
		"BEGIN:VTIMEZONE", "TZID:Europe/Berlin", "DUE;VALUE=DATE:20261212", "TRIGGER;VALUE=DATE-TIME;TZID=Europe/Berlin:20261212T090000",
	)
	// A completed task of a day tells no time at all: nothing names the zone.
	done := CardTask(&store.Card{ID: 10, BoardID: 1, Title: "x", DueDate: "2026-12-12", DoneAt: created, CreatedAt: created}, Style{Morning: "09:00", Zone: berlin})
	if string(done.Data) != string(CardTask(&store.Card{ID: 10, BoardID: 1, Title: "x", DueDate: "2026-12-12", DoneAt: created, CreatedAt: created}, plain).Data) {
		t.Error("a task without a time is written differently for an account with a zone")
	}

	// The client reads it back: the zone is a parameter of the time.
	cal, err := ics.NewDecoder(strings.NewReader(string(o.Data))).Decode()
	if err != nil {
		t.Fatal(err)
	}
	if due := cal.Children[1].Props.Get(ics.PropDue); due == nil || due.Params["TZID"][0] != "Europe/Moscow" || due.Value != "20261217T103000" {
		t.Errorf("the due time reads back as %+v", due)
	}
}

func indexOf(all []string, line string) int {
	for i, l := range all {
		if l == line {
			return i
		}
	}
	return -1
}

func TestATaskWithNothingDue(t *testing.T) {
	idea := &store.Card{ID: 11, BoardID: 1, Title: "Придумать подарок", CreatedAt: created}
	o := CardTask(idea, Style{Morning: "09:00", Zone: mustZone(t, "Europe/Moscow")})
	has(t, o.Data, "BEGIN:VTODO", "UID:card-11@cards", "SUMMARY:Придумать подарок", "STATUS:NEEDS-ACTION", "PERCENT-COMPLETE:0", "END:VTODO")
	// Nothing is due and nothing rings: the zone is not named either.
	hasNot(t, o.Data, "DUE")
	hasNot(t, o.Data, "BEGIN:VALARM")
	hasNot(t, o.Data, "BEGIN:VTIMEZONE")
	if o.Start != (time.Time{}) {
		t.Errorf("a task with nothing due starts at %s", o.Start)
	}
	// Completed, it says so.
	done := CardTask(&store.Card{ID: 11, BoardID: 1, Title: "Придумать подарок", DoneAt: created, CreatedAt: created}, plain)
	has(t, done.Data, "STATUS:COMPLETED", "PERCENT-COMPLETE:100", "COMPLETED:20261201T080000Z")
	hasNot(t, done.Data, "DUE")
	// A client reads it back as a task that is not completed.
	if task, err := ReadTask(o.Data); err != nil || task.UID != "card-11@cards" || task.Done {
		t.Errorf("a task with nothing due reads back as %+v, %v", task, err)
	}
}

func TestACardInTheZoneOfTheAccount(t *testing.T) {
	berlin := mustZone(t, "Europe/Berlin")
	card := &store.Card{ID: 5, BoardID: 1, Title: "Оплатить", DueDate: "2026-12-12", DueTime: "18:00", CreatedAt: created}
	o := CardEvent(card, Style{Morning: "09:00", Zone: berlin})
	has(t, o.Data, "DTSTART;TZID=Europe/Berlin:20261212T180000", "DTEND;TZID=Europe/Berlin:20261212T190000")
	// In December Berlin is an hour ahead of Greenwich: the card stands at the moment it names there.
	if o.Start.UTC() != time.Date(2026, 12, 12, 17, 0, 0, 0, time.UTC) {
		t.Errorf("the card starts at %s", o.Start)
	}
	summer := CardEvent(&store.Card{ID: 5, BoardID: 1, Title: "x", DueDate: "2026-07-01", DueTime: "18:00", CreatedAt: created}, Style{Zone: berlin})
	if summer.Start.UTC() != time.Date(2026, 7, 1, 16, 0, 0, 0, time.UTC) {
		t.Errorf("in summer the card starts at %s", summer.Start)
	}
	// Whole days need no clock: the object is the same as without a zone.
	whole := &store.Card{ID: 4, BoardID: 1, Title: "Полить цветы", StartDate: "2026-12-10", DueDate: "2026-12-12"}
	if string(CardEvent(whole, Style{Zone: berlin}).Data) != string(CardEvent(whole, plain).Data) {
		t.Error("a card of whole days is written differently for an account with a zone")
	}
}

func TestTheMorningOfADayInTheZoneOfTheAccount(t *testing.T) {
	berlin := mustZone(t, "Europe/Berlin")
	minutes := 1440
	// The Sunday on which Berlin goes over to summer time; a day before is the morning before, at nine still.
	trip := &store.Event{ID: 7, Title: "Отпуск", StartAt: "2026-03-29", EndAt: "2026-03-29", AllDay: true, ReminderMinutes: &minutes, CreatedAt: created}
	has(t, Event(trip, Style{Morning: "09:00", Zone: berlin}).Data,
		"BEGIN:VTIMEZONE", "DTSTART;VALUE=DATE:20260329", "TRIGGER;VALUE=DATE-TIME;TZID=Europe/Berlin:20260328T090000",
	)
	// An event with a time needs no clock of its own: its reminder is minutes before the moment.
	party := &store.Event{ID: 2, Title: "x", StartAt: "2026-03-29T16:00:00Z", EndAt: "2026-03-29T18:00:00Z", ReminderMinutes: &minutes, CreatedAt: created}
	hasNot(t, Event(party, Style{Zone: berlin}).Data, "BEGIN:VTIMEZONE")
}
