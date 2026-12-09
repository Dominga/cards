package auth

import (
	"strings"
	"testing"
	"time"
)

func TestHashAndVerifyPassword(t *testing.T) {
	const password = "correct horse battery staple"

	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Errorf("hash = %q, want an Argon2id PHC string", hash)
	}
	if VerifyPassword(hash, password) != true {
		t.Error("the right password is rejected")
	}
	if VerifyPassword(hash, "wrong password") {
		t.Error("a wrong password is accepted")
	}

	// The salt is random, so two hashes of one password differ.
	other, _ := HashPassword(password)
	if other == hash {
		t.Error("two hashes of the same password are equal: the salt is not random")
	}
	if VerifyPassword(other, password) != true {
		t.Error("the second hash does not verify")
	}
}

func TestVerifyPasswordRejectsMalformedHashes(t *testing.T) {
	for _, hash := range []string{
		"",
		"not-a-hash",
		"$argon2i$v=19$m=65536,t=2,p=1$abc$def",
		"$argon2id$v=99$m=65536,t=2,p=1$abc$def",
		"$argon2id$v=19$m=0,t=2,p=1$abc$def",
		"$argon2id$v=19$m=65536,t=99999,p=1$abc$def",
		"$argon2id$v=19$m=65536,t=2,p=1$!!!$def",
	} {
		if VerifyPassword(hash, "anything") {
			t.Errorf("malformed hash %q is accepted", hash)
		}
	}
}

func TestPasswordPolicy(t *testing.T) {
	for _, bad := range []string{"", "short", strings.Repeat("x", 7), strings.Repeat("x", 129)} {
		if _, err := HashPassword(bad); err != ErrInvalidPassword {
			t.Errorf("HashPassword(%q) error = %v, want ErrInvalidPassword", bad, err)
		}
	}
	if _, err := HashPassword(strings.Repeat("x", 8)); err != nil {
		t.Errorf("an 8-character password is rejected: %v", err)
	}
}

func TestValidateUsername(t *testing.T) {
	valid := []string{"lex", "masha", "admin@cards.local", "user.name_01-x"}
	for _, name := range valid {
		if err := ValidateUsername(name); err != nil {
			t.Errorf("ValidateUsername(%q) = %v, want nil", name, err)
		}
	}

	invalid := map[string]string{
		"too short":        "ab",
		"too long":         strings.Repeat("a", 65),
		"inner space":      "two words",
		"uppercase":        "Lex",
		"leading dash":     "-lex",
		"leading dot":      ".lex",
		"percent sign":     "lex50%",
		"non-latin letter": "лекс",
	}
	for why, name := range invalid {
		if err := ValidateUsername(name); err == nil {
			t.Errorf("ValidateUsername(%q) accepts a name that is %s", name, why)
		}
	}
}

func TestNormalizeUsername(t *testing.T) {
	if got := NormalizeUsername("  Lex@Cards.Local "); got != "lex@cards.local" {
		t.Errorf("NormalizeUsername = %q, want %q", got, "lex@cards.local")
	}
}

func TestTokenID(t *testing.T) {
	a, b := NewToken(), NewToken()
	if a == b {
		t.Fatal("two tokens are equal")
	}
	if len(a) != 43 || strings.ContainsAny(a, "+/=") {
		t.Errorf("token = %q, want 43 URL-safe characters", a)
	}
	if TokenID(a) == TokenID(b) {
		t.Error("different tokens hash to the same id")
	}
	if len(TokenID(a)) != 64 {
		t.Errorf("TokenID = %q, want 64 hex characters", TokenID(a))
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(3, time.Minute)
	const key = "lex|127.0.0.1"

	if retry := l.Fail(key); retry != 0 {
		t.Errorf("first failure blocks for %v, want no block", retry)
	}
	if l.BlockedFor(key) != 0 {
		t.Error("blocked after one failure")
	}
	l.Fail(key)
	if l.BlockedFor(key) != 0 {
		t.Error("blocked after two failures with a limit of three")
	}
	if retry := l.Fail(key); retry <= 0 || retry > time.Minute {
		t.Errorf("third failure returns %v, want the remaining lock-out time", retry)
	}
	if remaining := l.BlockedFor(key); remaining <= 0 || remaining > time.Minute {
		t.Errorf("BlockedFor = %v, want the remaining lock-out time", remaining)
	}

	// Another key is not affected.
	if l.BlockedFor("masha|127.0.0.1") != 0 {
		t.Error("another key is blocked")
	}

	l.Reset(key)
	if l.BlockedFor(key) != 0 {
		t.Error("still blocked after Reset")
	}
}

func TestLimiterWindowExpires(t *testing.T) {
	l := NewLimiter(1, 10*time.Millisecond)
	if retry := l.Fail("k"); retry <= 0 {
		t.Fatalf("first failure with limit one should block, got %v", retry)
	}
	time.Sleep(20 * time.Millisecond)
	if l.BlockedFor("k") != 0 {
		t.Error("still blocked after the window is over")
	}
	if retry := l.Fail("k"); retry <= 0 {
		t.Error("a new window does not block again")
	}
}
