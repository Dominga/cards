package auth

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/web"
)

// basicRealm names the area the credentials of a client are good for.
const basicRealm = `Basic realm="Cards", charset="UTF-8"`

// BasicTTL is how long a verified name and password are remembered. A client
// sends them with every request of a sync, and one verification costs as much
// as a sign-in.
const BasicTTL = time.Minute

// Basic authenticates a client that sends its name and password with every
// request, as a calendar application does.
type Basic struct {
	store   *store.Store
	limiter *Limiter
	ttl     time.Duration

	mu    sync.Mutex
	known map[[sha256.Size]byte]time.Time
}

// NewBasic builds a Basic authenticator. A name and password that checked out
// are remembered for ttl; with zero they are checked every time.
func NewBasic(st *store.Store, limiter *Limiter, ttl time.Duration) *Basic {
	return &Basic{store: st, limiter: limiter, ttl: ttl, known: map[[sha256.Size]byte]time.Time{}}
}

// User answers the user who sent the request, or nil after answering 401
// itself: without credentials, with wrong ones, or for an account that is
// disabled. key tells apart the places the failures are counted for, such as
// the address of the client.
func (b *Basic) User(w http.ResponseWriter, r *http.Request, key string) *store.User {
	name, password, ok := r.BasicAuth()
	if !ok || name == "" || password == "" {
		b.challenge(w, 0)
		return nil
	}
	name = NormalizeUsername(name)
	user, err := b.store.UserByUsername(r.Context(), name)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		// A storage problem is not a wrong password: the client must not be
		// told to ask for new credentials, nor that a change went through.
		web.Unavailable(w, r)
		return nil
	}

	credential := sha256.Sum256([]byte(name + "\x00" + password))
	if user != nil && user.Active() && b.remembered(credential) {
		return user
	}
	if wait := b.limiter.BlockedFor(key); wait > 0 {
		b.challenge(w, wait)
		return nil
	}

	if user == nil || !user.Active() {
		// An unknown account costs the same as a wrong password.
		Burn(password)
		b.failed(key, w)
		return nil
	}
	if !VerifyPassword(user.PasswordHash(), password) {
		b.failed(key, w)
		return nil
	}
	b.limiter.Reset(key)
	b.remember(credential)
	return user
}

func (b *Basic) failed(key string, w http.ResponseWriter) {
	b.challenge(w, b.limiter.Fail(key))
}

// challenge answers 401 and asks for credentials, after wait when the client
// has tried too often.
func (b *Basic) challenge(w http.ResponseWriter, wait time.Duration) {
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Round(time.Second)/time.Second)))
	}
	w.Header().Set("WWW-Authenticate", basicRealm)
	http.Error(w, "Sign in with the name and the password of your account.", http.StatusUnauthorized)
}

// remembered reports whether the credentials checked out lately.
func (b *Basic) remembered(credential [sha256.Size]byte) bool {
	if b.ttl <= 0 {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	until, ok := b.known[credential]
	if !ok {
		return false
	}
	if time.Now().After(until) {
		delete(b.known, credential)
		return false
	}
	return true
}

func (b *Basic) remember(credential [sha256.Size]byte) {
	if b.ttl <= 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	// A map that nobody cleans grows with every password ever tried.
	if len(b.known) > 1024 {
		for key, until := range b.known {
			if time.Now().After(until) {
				delete(b.known, key)
			}
		}
	}
	b.known[credential] = time.Now().Add(b.ttl)
}
