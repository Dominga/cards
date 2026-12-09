// Package auth holds password hashing, login throttling and cookie sessions.
package auth

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	// MinPasswordLength is the shortest password accepted.
	MinPasswordLength = 8
	// MaxPasswordLength bounds the work a single login may ask of the server.
	MaxPasswordLength = 128

	// Argon2id parameters: 64 MiB, two passes, one thread.
	argonMemory  = 64 * 1024 // KiB
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
	saltLen      = 16
)

// ErrInvalidPassword is returned for passwords outside the allowed length range.
var ErrInvalidPassword = errors.New("password must be between 8 and 128 characters long")

// usernameRe accepts lowercase letters, digits, dot, underscore, dash and at-sign.
// A percent sign is deliberately not allowed: Apple's CalDAV client cannot send it.
var usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._@-]{2,63}$`)

// HashPassword derives the Argon2id hash of a password in PHC string format.
func HashPassword(password string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	salt := make([]byte, saltLen)
	_, _ = rand.Read(salt)
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword reports whether a password matches a stored PHC hash. A
// malformed hash counts as a mismatch.
func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version, memory, timeCost, threads int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &timeCost, &threads); err != nil {
		return false
	}
	if memory <= 0 || memory > 1<<20 || timeCost <= 0 || timeCost > 100 || threads <= 0 || threads > 64 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, uint32(timeCost), uint32(memory), uint8(threads), uint32(len(want)))
	return equalBytes(got, want)
}

// Burn spends the time a password verification would take. Call it when the
// account does not exist, so an unknown user and a wrong password are
// indistinguishable by timing.
func Burn(password string) { VerifyPassword(dummyHash, password) }

// dummyHash is a valid hash of a random value that is never disclosed.
var dummyHash, _ = HashPassword("dummy-" + hex.EncodeToString(randomBytes(16)))

// ValidatePassword enforces the length limits.
func ValidatePassword(password string) error {
	if len(password) < MinPasswordLength || len(password) > MaxPasswordLength {
		return ErrInvalidPassword
	}
	return nil
}

// NormalizeUsername trims and lowercases a user name.
func NormalizeUsername(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// ValidateUsername checks the normalized user name and returns a message when it is not acceptable.
func ValidateUsername(name string) error {
	if len(name) < 3 || len(name) > 64 {
		return errors.New("user name must be between 3 and 64 characters long")
	}
	if !usernameRe.MatchString(name) {
		return errors.New("user name may contain only lowercase letters, digits, '.', '_', '-' and '@' and must start with a letter or a digit")
	}
	return nil
}
