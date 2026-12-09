package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
)

// randomBytes returns cryptographically secure random bytes.
func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

// equalBytes compares byte slices without leaking where they differ.
func equalBytes(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }

// NewToken returns a session token: 256 bits, URL-safe.
func NewToken() string { return base64.RawURLEncoding.EncodeToString(randomBytes(32)) }

// TokenID is what gets stored for a token: its SHA-256, so a leak of the
// database does not expose live sessions.
func TokenID(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// NewCSRF returns the token a session client must repeat in a header.
func NewCSRF() string { return hex.EncodeToString(randomBytes(16)) }

// Equal compares two strings without leaking where they differ.
func Equal(a, b string) bool { return equalBytes([]byte(a), []byte(b)) }
