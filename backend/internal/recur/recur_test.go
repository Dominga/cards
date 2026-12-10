package recur

import (
	"errors"
	"testing"
	"time"
)

func day(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := ParseDay(s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return d
}

func TestCanonicalKeepsTheRuleAndWritesItAlike(t *testing.T) {
	for in, want := range map[string]string{
		"FREQ=DAILY":                      "FREQ=DAILY",
		"FREQ=DAILY;INTERVAL=3":           "FREQ=DAILY;INTERVAL=3",
		"FREQ=WEEKLY;INTERVAL=1":          "FREQ=WEEKLY",
		"FREQ=WEEKLY;BYDAY=WE,MO":         "FREQ=WEEKLY;BYDAY=MO,WE",
		"FREQ=WEEKLY;BYDAY=MO,MO":         "FREQ=WEEKLY;BYDAY=MO",
		"FREQ=WEEKLY;INTERVAL=2;BYDAY=TU": "FREQ=WEEKLY;INTERVAL=2;BYDAY=TU",
		"FREQ=MONTHLY":                    "FREQ=MONTHLY",
		"FREQ=MONTHLY;INTERVAL=6":         "FREQ=MONTHLY;INTERVAL=6",
		"FREQ=YEARLY":                     "FREQ=YEARLY",
		"FREQ=YEARLY;INTERVAL=2":          "FREQ=YEARLY;INTERVAL=2",
	} {
		got, err := Canonical(in)
		if err != nil || got != want {
			t.Errorf("Canonical(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestCanonicalRefusesWhatACardDoesNotRepeatBy(t *testing.T) {
	for _, rule := range []string{
		"DAILY",
		"INTERVAL=2",
		"BYDAY=MO",
		"FREQ=DAILY;FREQ=WEEKLY",
		"FREQ=HOURLY",
		"FREQ=SECONDLY",
		"FREQ=MONTHLY;INTERVAL=2;BYDAY=1MO",
		"FREQ=MONTHLY;INTERVAL=0",
		"FREQ=MONTHLY;BYMONTHDAY=13",
		"FREQ=DAILY;BYDAY=MO",
		"FREQ=WEEKLY;BYDAY=+1MO",
		"FREQ=WEEKLY;BYDAY=XX",
		"FREQ=WEEKLY;COUNT=10",
		"FREQ=WEEKLY;UNTIL=20270101",
		"FREQ=WEEKLY;WKST=SU",
		"FREQ=DAILY;INTERVAL=-1",
		"FREQ=DAILY;INTERVAL=366",
		"FREQ=DAILY;BYSETPOS=1",
		"FREQ=DAILY;BYHOUR=9",
		"DTSTART:20260101T000000\nRRULE:FREQ=DAILY",
		"RRULE:FREQ=DAILY\nRRULE:FREQ=DAILY",
		"freq=daily",
	} {
		if _, err := Canonical(rule); !errors.Is(err, ErrRule) {
			t.Errorf("Canonical(%q) = %v, want ErrRule", rule, err)
		}
	}
	// RRULE: in front is how the rule travels in a calendar; it is fine here too.
	if got, err := Canonical("RRULE:FREQ=WEEKLY"); err != nil || got != "FREQ=WEEKLY" {
		t.Errorf("a rule with the RRULE: prefix = %q, %v", got, err)
	}
	// An empty rule is a card that does not repeat.
	if got, err := Canonical("  "); err != nil || got != "" {
		t.Errorf("an empty rule = %q, %v", got, err)
	}
}

func TestNextCountsFromTheAnchor(t *testing.T) {
	anchor := day(t, "2026-12-10") // a Thursday
	for _, tc := range []struct {
		rule  string
		after string
		want  string
	}{
		{"FREQ=DAILY", "2026-12-10", "2026-12-11"},
		{"FREQ=DAILY", "2026-12-25", "2026-12-26"},
		// Asked from a day before the anchor, the anchor itself is the next one.
		{"FREQ=WEEKLY", "2026-12-08", "2026-12-10"},
		// Asked from a late day, the missed weeks are jumped over.
		{"FREQ=WEEKLY", "2026-12-29", "2026-12-31"},
		{"FREQ=WEEKLY;INTERVAL=2", "2026-12-10", "2026-12-24"},
		{"FREQ=WEEKLY;INTERVAL=2", "2026-12-11", "2026-12-24"},
		{"FREQ=WEEKLY;BYDAY=MO,WE,FR", "2026-12-10", "2026-12-11"},
		{"FREQ=WEEKLY;BYDAY=MO,WE,FR", "2026-12-11", "2026-12-14"},
		{"FREQ=WEEKLY;BYDAY=TU", "2026-12-10", "2026-12-15"},
		{"FREQ=MONTHLY", "2026-12-10", "2027-01-10"},
		{"FREQ=MONTHLY;INTERVAL=3", "2026-12-10", "2027-03-10"},
		// The day of the month comes from the card, not from the day it was completed.
		{"FREQ=MONTHLY", "2026-12-25", "2027-01-10"},
		// A rule on the 31st skips the months that have no such day.
		{"FREQ=MONTHLY", "2026-11-15", "2026-12-31"},
		{"FREQ=YEARLY", "2026-12-10", "2027-12-10"},
		{"FREQ=YEARLY;INTERVAL=2", "2026-12-10", "2028-12-10"},
	} {
		rule, after, want := tc.rule, tc.after, tc.want
		if rule == "FREQ=MONTHLY" && after == "2026-11-15" {
			anchor = day(t, "2026-10-31")
		} else {
			anchor = day(t, "2026-12-10")
		}
		next, ok := Next(rule, anchor, day(t, after))
		if !ok || next.Format(DayLayout) != want {
			t.Errorf("Next(%q, %s, %s) = %s, %v; want %s", rule, anchor.Format(DayLayout), after, next.Format(DayLayout), ok, want)
		}
	}
}

func TestNextCountsTheLeapDayFromFebruary(t *testing.T) {
	next, ok := Next("FREQ=YEARLY", day(t, "2028-02-29"), day(t, "2028-02-29"))
	if !ok || next.Format(DayLayout) != "2032-02-29" {
		t.Errorf("a yearly rule from the leap day goes to %s, %v; want 2032-02-29", next.Format(DayLayout), ok)
	}
}

func TestNextRefusesWhatItDoesNotUnderstand(t *testing.T) {
	if _, ok := Next("every tuesday", day(t, "2026-12-10"), day(t, "2026-12-10")); ok {
		t.Error("a rule in words has a next day")
	}
	if _, ok := Next("", day(t, "2026-12-10"), day(t, "2026-12-10")); ok {
		t.Error("an empty rule has a next day")
	}
}

func TestAddDaysMovesByWholeDays(t *testing.T) {
	if got := AddDays("2026-12-31", 1); got != "2027-01-01" {
		t.Errorf("the day after New Year's Eve is %s", got)
	}
	if got := AddDays("2028-02-28", 1); got != "2028-02-29" {
		t.Errorf("the day after the 28th of February in a leap year is %s", got)
	}
	if got := AddDays("2026-03-01", -365); got != "2025-03-01" {
		t.Errorf("a year back is %s", got)
	}
	if got := AddDays("not a day", 3); got != "not a day" {
		t.Errorf("something that is not a day became %q", got)
	}
}
