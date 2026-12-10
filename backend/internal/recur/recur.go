// Package recur reads the repeat rules of cards and tells the days a rule
// falls on.
package recur

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/teambition/rrule-go"
)

// DayLayout is the form the days of a card take: YYYY-MM-DD.
const DayLayout = "2006-01-02"

// maxInterval is the longest gap, in the units of the rule, a card can ask for.
const maxInterval = 365

// maxRuleLength leaves no room for a rule with a long list of options.
const maxRuleLength = 100

// ErrRule is returned for a rule that is not one a card can repeat by.
var ErrRule = errors.New("not a repeat rule")

// Canonical returns the rule as it is stored: a frequency of DAILY, WEEKLY,
// MONTHLY or YEARLY, an interval, and the days of the week for a weekly one,
// written always the same way. A calendar client may write much more into a
// rule; here it is refused with ErrRule. An empty rule is a card that does
// not repeat.
func Canonical(rule string) (string, error) {
	if strings.TrimSpace(rule) == "" {
		return "", nil
	}
	opt, err := parse(rule)
	if err != nil {
		return "", err
	}
	parts := []string{"FREQ=" + opt.Freq.String()}
	if opt.Interval > 1 {
		parts = append(parts, "INTERVAL="+strconv.Itoa(opt.Interval))
	}
	if len(opt.Byweekday) > 0 {
		days := slices.Clone(opt.Byweekday)
		slices.SortFunc(days, func(a, b rrule.Weekday) int { return a.Day() - b.Day() })
		days = slices.CompactFunc(days, func(a, b rrule.Weekday) bool { return a.Day() == b.Day() })
		names := make([]string, len(days))
		for i, day := range days {
			names[i] = day.String()
		}
		parts = append(parts, "BYDAY="+strings.Join(names, ","))
	}
	return strings.Join(parts, ";"), nil
}

var weekdays = map[string]rrule.Weekday{
	"MO": rrule.MO, "TU": rrule.TU, "WE": rrule.WE, "TH": rrule.TH, "FR": rrule.FR, "SA": rrule.SA, "SU": rrule.SU,
}

var frequencies = map[string]rrule.Frequency{
	"DAILY": rrule.DAILY, "WEEKLY": rrule.WEEKLY, "MONTHLY": rrule.MONTHLY, "YEARLY": rrule.YEARLY,
}

// parse reads a rule into the options of the library. Only FREQ, INTERVAL and
// BYDAY are known here, each once: the rule never ends and selects nothing
// else, and only a weekly rule names days of the week, plain ones at that.
func parse(rule string) (*rrule.ROption, error) {
	if len(rule) > maxRuleLength || rule == "" {
		return nil, ErrRule
	}
	opt := &rrule.ROption{Interval: 1}
	seen := map[string]bool{}
	for _, part := range strings.Split(strings.TrimPrefix(rule, "RRULE:"), ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok || seen[key] {
			return nil, ErrRule
		}
		seen[key] = true
		switch key {
		case "FREQ":
			freq, known := frequencies[value]
			if !known {
				return nil, ErrRule
			}
			opt.Freq = freq
		case "INTERVAL":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > maxInterval {
				return nil, ErrRule
			}
			opt.Interval = n
		case "BYDAY":
			if opt.Freq != rrule.WEEKLY {
				return nil, ErrRule
			}
			// The days come as MO,TU; a number in front of one is not read here.
			for _, name := range strings.Split(value, ",") {
				day, known := weekdays[name]
				if !known {
					return nil, ErrRule
				}
				opt.Byweekday = append(opt.Byweekday, day)
			}
		default:
			return nil, ErrRule
		}
	}
	// FREQ is what makes it a rule at all: without it the options above would
	// read as a yearly rule, the zero frequency.
	if !seen["FREQ"] {
		return nil, ErrRule
	}
	return opt, nil
}

// Next returns the first day the rule falls on after the day given, counted
// from the anchor: a monthly rule keeps its day of the month and a weekly one
// its weekday, whatever day the card was completed on. False when the rule is
// not understood.
func Next(rule string, anchor, after time.Time) (time.Time, bool) {
	opt, err := parse(rule)
	if err != nil {
		return time.Time{}, false
	}
	opt.Dtstart = anchor
	r, err := rrule.NewRRule(*opt)
	if err != nil {
		return time.Time{}, false
	}
	next := r.After(after, false)
	return next, !next.IsZero()
}

// ParseDay reads the day of a card.
func ParseDay(day string) (time.Time, error) {
	return time.Parse(DayLayout, day)
}

// AddDays moves a day by whole days. Both take the form of a card's day.
func AddDays(day string, n int) string {
	t, err := ParseDay(day)
	if err != nil {
		return day
	}
	return t.UTC().AddDate(0, 0, n).Format(DayLayout)
}
