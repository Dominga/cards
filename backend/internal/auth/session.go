package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/web"
)

// CookieName is the session cookie.
const CookieName = "cards_session"

// refreshAfter is how long a session goes without being prolonged; a session in
// daily use never expires.
const refreshAfter = time.Hour

// Session is the signed-in user of the current request.
type Session struct {
	ID        string
	CSRF      string
	ExpiresAt time.Time
	User      *store.User
}

type sessionKey struct{}

// SessionFrom returns the session of the request, or nil when there is none.
func SessionFrom(ctx context.Context) *Session {
	sess, _ := ctx.Value(sessionKey{}).(*Session)
	return sess
}

// ErrNoCSRF is returned when a mutating request lacks the CSRF header.
var ErrNoCSRF = errors.New("missing or mismatching CSRF token")

// CheckCSRF verifies the header of a mutating request against the session.
func (s *Session) CheckCSRF(r *http.Request) error {
	if s != nil && Equal(r.Header.Get("X-CSRF-Token"), s.CSRF) {
		return nil
	}
	return ErrNoCSRF
}

// IsSafe reports whether an HTTP method changes nothing.
func IsSafe(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

// Sessions creates and validates cookie sessions.
type Sessions struct {
	store  *store.Store
	ttl    time.Duration
	secure bool
}

// NewSessions creates sessions that live ttl without activity. With secure set,
// the cookie is only sent over HTTPS.
func NewSessions(st *store.Store, ttl time.Duration, secure bool) *Sessions {
	return &Sessions{store: st, ttl: ttl, secure: secure}
}

// Start signs a user in: it stores a session and sets the cookie.
func (s *Sessions) Start(w http.ResponseWriter, r *http.Request, userID int64) (*Session, error) {
	token := NewToken()
	csrf := NewCSRF()
	now := time.Now()
	expires := now.Add(s.ttl)

	err := s.store.CreateSession(r.Context(), &store.Session{
		ID:         TokenID(token),
		UserID:     userID,
		CSRF:       csrf,
		CreatedAt:  store.FormatTime(now),
		LastSeenAt: store.FormatTime(now),
		ExpiresAt:  store.FormatTime(expires),
	})
	if err != nil {
		return nil, err
	}
	s.setCookie(w, token, expires)
	return &Session{ID: TokenID(token), CSRF: csrf, ExpiresAt: expires}, nil
}

// End deletes the session and clears the cookie.
func (s *Sessions) End(w http.ResponseWriter, r *http.Request, sessionID string) error {
	if err := s.store.DeleteSession(r.Context(), sessionID); err != nil {
		return err
	}
	s.setCookie(w, "", time.Unix(1, 0))
	return nil
}

func (s *Sessions) setCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
	})
}

// Load resolves the cookie of the request into a session. It returns nil (and
// no error) when there is no valid session: no cookie, unknown, expired, or a
// disabled user.
func (s *Sessions) Load(r *http.Request) (*Session, string, error) {
	cookie, err := r.Cookie(CookieName)
	if err != nil || cookie.Value == "" {
		return nil, "", nil
	}
	stored, err := s.store.SessionByID(r.Context(), TokenID(cookie.Value))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, "", nil
		}
		return nil, "", err
	}
	if stored.Expired(store.Now()) || !stored.User.Active() {
		return nil, "", nil
	}
	expiresAt, _ := store.ParseTime(stored.ExpiresAt)
	sess := &Session{ID: stored.ID, CSRF: stored.CSRF, ExpiresAt: expiresAt, User: stored.User}
	return sess, cookie.Value, nil
}

// prolong pushes the expiry of a session that has not been touched for a while.
func (s *Sessions) prolong(w http.ResponseWriter, r *http.Request, sess *Session, token string) error {
	now := time.Now()
	expires := now.Add(s.ttl)
	err := s.store.TouchSession(r.Context(), sess.ID, store.FormatTime(now), store.FormatTime(expires))
	if err != nil {
		return err
	}
	s.setCookie(w, token, expires)
	sess.ExpiresAt = expires
	return nil
}

// dueForRefresh reports whether the session was last prolonged more than
// refreshAfter ago. The expiry is always "last prolongation + ttl", so the
// remaining time tells when the last prolongation happened.
func (s *Sessions) dueForRefresh(sess *Session) bool {
	return time.Until(sess.ExpiresAt) < s.ttl-refreshAfter
}

// Require is middleware for the JSON API. It puts the session into the request
// context and answers 401 without a valid session. Mutating requests must also
// carry the CSRF header.
func (s *Sessions) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, token, err := s.Load(r)
		if err != nil {
			web.Error(w, http.StatusInternalServerError, "internal", "Could not read the session.")
			return
		}
		if sess == nil {
			web.Error(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
			return
		}
		if s.dueForRefresh(sess) {
			if err := s.prolong(w, r, sess, token); err != nil {
				web.Error(w, http.StatusInternalServerError, "internal", "Could not update the session.")
				return
			}
		}
		if !IsSafe(r.Method) && sess.CheckCSRF(r) != nil {
			web.Error(w, http.StatusForbidden, "csrf", "Missing or invalid CSRF token.")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, sess)))
	})
}
