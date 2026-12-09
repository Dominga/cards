package auth

import (
	"sync"
	"time"
)

// Limiter counts failed attempts per key (such as "user|ip") and blocks the
// key once there are too many of them inside the window. It lives in memory:
// the server is a single process, and losing the counters on a restart is fine.
type Limiter struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	entries map[string]*attempts
}

type attempts struct {
	count   int
	resetAt time.Time
}

// NewLimiter allows max failures per window and key.
func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, entries: map[string]*attempts{}}
}

// BlockedFor returns how long the key stays locked out; zero when it is not blocked.
func (l *Limiter) BlockedFor(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	a, ok := l.entries[key]
	if !ok || a.count < l.max {
		return 0
	}
	remaining := time.Until(a.resetAt)
	if remaining < 0 {
		return 0
	}
	return remaining
}

// Fail records a failed attempt and returns how long the key stays blocked when it just hit the limit.
func (l *Limiter) Fail(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	for k, a := range l.entries {
		if now.After(a.resetAt) {
			delete(l.entries, k)
		}
	}

	a, ok := l.entries[key]
	if !ok {
		a = &attempts{resetAt: now.Add(l.window)}
		l.entries[key] = a
	}
	a.count++

	if a.count < l.max {
		return 0
	}
	return a.resetAt.Sub(now)
}

// Reset forgets the failures of a key, after a successful login.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}
