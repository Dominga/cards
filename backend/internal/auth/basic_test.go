package auth

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Dominga/cards/internal/store"
)

// basicEnv is a store with one active account and an authenticator in front of it.
type basicEnv struct {
	store *store.Store
	basic *Basic
	user  *store.User
}

func newBasicEnv(t *testing.T, ttl time.Duration) *basicEnv {
	t.Helper()
	st, err := store.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hash, err := HashPassword("Changeme123!")
	if err != nil {
		t.Fatal(err)
	}
	user := &store.User{Username: "masha", DisplayName: "Маша"}
	if err := st.CreateUser(t.Context(), user, hash); err != nil {
		t.Fatal(err)
	}
	return &basicEnv{store: st, basic: NewBasic(st, NewLimiter(3, time.Minute), ttl), user: user}
}

// ask sends a request with the credentials given, empty for none.
func (e *basicEnv) ask(name, password string) (*store.User, *httptest.ResponseRecorder) {
	r := httptest.NewRequest(http.MethodGet, "/caldav/", nil)
	if name != "" {
		r.SetBasicAuth(name, password)
	}
	w := httptest.NewRecorder()
	return e.basic.User(w, r, "test"), w
}

func TestBasicAsksForCredentials(t *testing.T) {
	e := newBasicEnv(t, BasicTTL)
	for _, credentials := range [][2]string{{"", ""}, {"masha", ""}} {
		user, w := e.ask(credentials[0], credentials[1])
		if user != nil || w.Result().StatusCode != http.StatusUnauthorized {
			t.Errorf("credentials %v: user %v, status %d", credentials, user, w.Result().StatusCode)
		}
		if w.Header().Get("WWW-Authenticate") != basicRealm {
			t.Errorf("the challenge is %q", w.Header().Get("WWW-Authenticate"))
		}
	}
}

func TestBasicKnowsTheRightPassword(t *testing.T) {
	e := newBasicEnv(t, BasicTTL)
	// The name is not case-sensitive, as at the sign-in page.
	user, w := e.ask("Masha", "Changeme123!")
	if user == nil || user.ID != e.user.ID || w.Result().StatusCode != 200 {
		t.Errorf("user %v, status %d", user, w.Result().StatusCode)
	}
}

func TestBasicRefusesWhatIsNotRight(t *testing.T) {
	e := newBasicEnv(t, 0)
	for name, password := range map[string]string{"masha": "wrong", "nobody": "Changeme123!"} {
		if user, w := e.ask(name, password); user != nil || w.Result().StatusCode != http.StatusUnauthorized {
			t.Errorf("%s with %q: user %v, status %d", name, password, user, w.Result().StatusCode)
		}
	}
	// A disabled account is closed, whatever its password.
	e.user.DisabledAt = store.Now()
	if err := e.store.UpdateUser(t.Context(), e.user); err != nil {
		t.Fatal(err)
	}
	if user, w := e.ask("masha", "Changeme123!"); user != nil || w.Result().StatusCode != http.StatusUnauthorized {
		t.Errorf("a disabled account: user %v, status %d", user, w.Result().StatusCode)
	}
}

func TestBasicLocksOutAfterTooManyFailures(t *testing.T) {
	e := newBasicEnv(t, BasicTTL)
	for i := 0; i < 3; i++ {
		e.ask("masha", "wrong")
	}
	// The right password does not help while the lock lasts; the client is told how long.
	user, w := e.ask("masha", "Changeme123!")
	if user != nil || w.Result().StatusCode != http.StatusUnauthorized {
		t.Errorf("while locked out: user %v, status %d", user, w.Result().StatusCode)
	}
	if seconds, err := strconv.Atoi(w.Header().Get("Retry-After")); err != nil || seconds <= 0 || seconds > 60 {
		t.Errorf("Retry-After is %q", w.Header().Get("Retry-After"))
	}
}

func TestBasicRemembersAPasswordForATime(t *testing.T) {
	// With a new password the old one stops at once when nothing is remembered...
	e := newBasicEnv(t, 0)
	if user, _ := e.ask("masha", "Changeme123!"); user == nil {
		t.Fatal("the password was refused")
	}
	hash, err := HashPassword("NewPassword1!")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.store.SetPassword(t.Context(), e.user.ID, hash, ""); err != nil {
		t.Fatal(err)
	}
	if user, w := e.ask("masha", "Changeme123!"); user != nil || w.Result().StatusCode != http.StatusUnauthorized {
		t.Errorf("the old password still works: user %v, status %d", user, w.Result().StatusCode)
	}
	if user, _ := e.ask("masha", "NewPassword1!"); user == nil {
		t.Error("the new password is refused")
	}

	// ...and for a short while longer when it is.
	e = newBasicEnv(t, BasicTTL)
	if user, _ := e.ask("masha", "Changeme123!"); user == nil {
		t.Fatal("the password was refused")
	}
	if err := e.store.SetPassword(t.Context(), e.user.ID, hash, ""); err != nil {
		t.Fatal(err)
	}
	if user, _ := e.ask("masha", "Changeme123!"); user == nil {
		t.Error("a password that checked out a moment ago is forgotten at once")
	}
}
