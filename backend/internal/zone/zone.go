// Package zone keeps the time zone of an account: the name the tz database
// gives it, and what the server makes of it. The database travels inside the
// binary, so that a host without it counts the same.
package zone

import (
	"errors"
	"strings"
	"time"
	_ "time/tzdata"
)

// ErrUnknown is returned for a name that is not a zone of the tz database.
var ErrUnknown = errors.New("unknown time zone")

// Longest is how long the name of a zone may be.
const Longest = 64

// Load returns the zone of an account by its name: nil when the account has
// none. Only a zone of the database, named by that name alone, is one: not a
// file on the host, and not the clock of the server.
func Load(name string) (*time.Location, error) {
	if name == "" {
		return nil, nil
	}
	if !named(name) {
		return nil, ErrUnknown
	}
	loc, err := time.LoadLocation(name)
	if err != nil || loc == nil {
		return nil, ErrUnknown
	}
	return loc, nil
}

// Valid tells whether a name may be the zone of an account.
func Valid(name string) bool {
	_, err := Load(name)
	return err == nil
}

// named tells whether a name is put the way the database names its zones.
func named(name string) bool {
	if len(name) > Longest || name == "Local" || strings.ContainsAny(name[:1], "/.") || strings.Contains(name, "/.") {
		return false
	}
	for _, r := range name {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune("/_-+.", r)) {
			return false
		}
	}
	return true
}
