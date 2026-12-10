package zone

import (
	"testing"
	"time"
)

func TestTheZonesOfTheDatabaseAreKnown(t *testing.T) {
	for _, name := range []string{"UTC", "Europe/Moscow", "America/Argentina/Buenos_Aires", "America/Port-au-Prince", "Etc/GMT+3"} {
		loc, err := Load(name)
		if err != nil || loc == nil {
			t.Errorf("%s = (%v, %v), want a zone", name, loc, err)
			continue
		}
		if !Valid(name) {
			t.Errorf("%s is not valid", name)
		}
	}
	// Europe/Moscow is three hours ahead of Greenwich all year.
	moscow, _ := Load("Europe/Moscow")
	summer := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC).In(moscow)
	winter := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC).In(moscow)
	if _, offset := summer.Zone(); offset != 3*60*60 || summer.Format("15:04") != "15:00" || winter.Format("15:04") != "15:00" {
		t.Errorf("noon in Moscow is %s in summer and %s in winter, want 15:00 both", summer.Format(time.RFC1123), winter.Format(time.RFC1123))
	}
	// Germany changes its clocks: the last Sunday of March, at one in the
	// morning by Greenwich, is the first of summer time.
	berlin, _ := Load("Europe/Berlin")
	march := time.Date(2026, 3, 29, 1, 30, 0, 0, time.UTC).In(berlin)
	if _, offset := march.Zone(); offset != 2*60*60 {
		t.Errorf("Berlin is %d seconds from Greenwich on 29 March 2026 at 01:30 UTC, want 7200", offset)
	}
}

func TestAnAccountMayHaveNoZone(t *testing.T) {
	loc, err := Load("")
	if loc != nil || err != nil {
		t.Errorf("no zone = (%v, %v), want (nil, nil)", loc, err)
	}
	if !Valid("") {
		t.Error("no zone is not valid")
	}
}

func TestNothingElsePassesForAZone(t *testing.T) {
	// A file of the host, the clock of the server, a path that climbs, and
	// what was never a zone at all.
	for _, name := range []string{
		"Local", "/etc/localtime", "/usr/share/zoneinfo/Europe/Moscow", "../Europe/Moscow", ".", "Europe/../Moscow",
		"Mars/Olympus_Mons", "Europe/Moscow\n", "Etc/GMT+3\x00", string(make([]byte, 300)),
	} {
		if Valid(name) {
			t.Errorf("%q passes for a zone", name)
		}
		if loc, err := Load(name); err != ErrUnknown || loc != nil {
			t.Errorf("Load(%q) = (%v, %v), want (nil, ErrUnknown)", name, loc, err)
		}
	}
}
