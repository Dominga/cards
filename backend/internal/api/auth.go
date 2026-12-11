package api

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Dominga/cards/internal/auth"
	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/web"
	"github.com/Dominga/cards/internal/zone"
)

// supportedLocales must match the dictionaries of the frontend.
var supportedLocales = map[string]bool{"ru": true, "en": true}

const maxNameLength = 64

// setupStatus answers GET /api/v1/setup with whether the first admin still has to be created.
func (s *Server) setupStatus(w http.ResponseWriter, r *http.Request) {
	required, err := s.store.SetupRequired(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, struct {
		Required bool `json:"required"`
	}{required})
}

// setupAdmin creates the first administrator. It is open only while no admin
// exists and only with the one-time token printed to the server log.
func (s *Server) setupAdmin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}

	required, err := s.store.SetupRequired(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Once an admin exists the endpoint is gone, whatever token is sent.
	if !required {
		web.Error(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}

	// The token is created on first use, so setup survives a server restart
	// between printing the token and using it.
	token, err := s.store.EnsureSetupToken(r.Context(), s.cfg.SetupToken)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !auth.Equal(token, req.Token) {
		s.tooManyOrUnauthorized(w, s.limiter.Fail("setup|"+s.clientIP(r)), "invalid_token", "The setup token is wrong.")
		return
	}

	user := &store.User{
		Username:       auth.NormalizeUsername(req.Username),
		DisplayName:    strings.TrimSpace(req.DisplayName),
		IsAdmin:        true,
		Locale:         store.DefaultLocale,
		RemindersScope: store.ScopeAll,
	}
	hash, ok := s.credentials(w, user.Username, req.Password)
	if !ok {
		return
	}
	if err := s.store.CreateUser(r.Context(), user, hash); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.ClearSetupToken(r.Context()); err != nil {
		s.log.Error("could not clear the setup token", "err", err)
	}
	s.log.Info("first admin created", "username", user.Username)
	s.startSession(w, r, user)
}

// login signs a user in with name and password.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}

	username := auth.NormalizeUsername(req.Username)
	key := "login|" + username + "|" + s.clientIP(r)
	if retry := s.limiter.BlockedFor(key); retry > 0 {
		s.tooManyOrUnauthorized(w, retry, "invalid_credentials", "Wrong user name or password.")
		return
	}

	user, err := s.store.UserByUsername(r.Context(), username)
	switch {
	case errors.Is(err, store.ErrNotFound):
		auth.Burn(req.Password)
	case err != nil:
		s.fail(w, r, err)
		return
	case !user.Active():
		auth.Burn(req.Password)
	case verify(user, req.Password):
		s.limiter.Reset(key)
		s.startSession(w, r, user)
		return
	}

	// The message is the same for every failure: which part was wrong is nobody's business.
	retry := s.limiter.Fail(key)
	s.tooManyOrUnauthorized(w, retry, "invalid_credentials", "Wrong user name or password.")
}

// verify checks a password of at most the allowed length.
func verify(user *store.User, password string) bool {
	if len(password) > auth.MaxPasswordLength {
		return false
	}
	return auth.VerifyPassword(user.PasswordHash(), password)
}

// credentials validates a new user name and password and returns the password hash.
// On a problem it answers the request itself and reports false.
func (s *Server) credentials(w http.ResponseWriter, username, password string) (string, bool) {
	if err := auth.ValidateUsername(username); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid_username", err.Error())
		return "", false
	}
	if err := auth.ValidatePassword(password); err != nil {
		web.Error(w, http.StatusBadRequest, "weak_password", err.Error())
		return "", false
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		web.Error(w, http.StatusBadRequest, "weak_password", err.Error())
		return "", false
	}
	return hash, true
}

// startSession signs the user in and answers with the user and the CSRF token.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user *store.User) {
	sess, err := s.sessions.Start(w, r, user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, sessionResponse{User: toPublicUser(user), CSRF: sess.CSRF})
}

// tooManyOrUnauthorized answers 429 while the key is locked out and 401 otherwise.
func (s *Server) tooManyOrUnauthorized(w http.ResponseWriter, retry time.Duration, code, message string) {
	if retry > 0 {
		seconds := int64(math.Ceil(retry.Seconds()))
		w.Header().Set("Retry-After", strconv.FormatInt(seconds, 10))
		web.Error(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Try again later.")
		return
	}
	web.Error(w, http.StatusUnauthorized, code, message)
}

// logout ends the current session.
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	sess := auth.SessionFrom(r.Context())
	if err := s.sessions.End(w, r, sess.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// me answers GET /api/v1/auth/me with the current user and CSRF token.
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	sess := auth.SessionFrom(r.Context())
	web.JSON(w, http.StatusOK, sessionResponse{User: toPublicUser(sess.User), CSRF: sess.CSRF})
}

// changePassword replaces the password of the current user and ends the
// user's other sessions.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}
	sess := auth.SessionFrom(r.Context())
	if !verify(sess.User, req.CurrentPassword) {
		web.Error(w, http.StatusBadRequest, "wrong_password", "The current password is wrong.")
		return
	}
	if err := auth.ValidatePassword(req.NewPassword); err != nil {
		web.Error(w, http.StatusBadRequest, "weak_password", err.Error())
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.SetPassword(r.Context(), sess.User.ID, hash, sess.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// preferences updates what a user may change about their own account.
func (s *Server) preferences(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DisplayName    *string `json:"display_name"`
		Locale         *string `json:"locale"`
		RemindersScope *string `json:"reminders_scope"`
		TimeZone       *string `json:"time_zone"`
	}
	if err := web.Decode(r, &req); err != nil {
		badRequest(w, err)
		return
	}

	user := current(r)
	if req.DisplayName != nil {
		user.DisplayName = strings.TrimSpace(*req.DisplayName)
		if len([]rune(user.DisplayName)) > maxNameLength {
			web.Error(w, http.StatusBadRequest, "validation", "The display name is too long.")
			return
		}
	}
	if req.Locale != nil && !supportedLocales[*req.Locale] {
		web.Error(w, http.StatusBadRequest, "invalid_locale", "Unsupported language.")
		return
	}
	if req.RemindersScope != nil && *req.RemindersScope != store.ScopeAll && *req.RemindersScope != store.ScopeMine {
		web.Error(w, http.StatusBadRequest, "validation", "Unknown reminder scope.")
		return
	}
	// The zone may be taken away again with an empty name; what stays must be one of the database.
	if req.TimeZone != nil && !zone.Valid(*req.TimeZone) {
		web.Error(w, http.StatusBadRequest, "invalid_time_zone", "Unknown time zone.")
		return
	}
	if req.Locale != nil {
		user.Locale = *req.Locale
	}
	if req.RemindersScope != nil {
		user.RemindersScope = *req.RemindersScope
	}
	if req.TimeZone != nil {
		user.TimeZone = *req.TimeZone
	}

	if err := s.store.UpdateUser(r.Context(), user); err != nil {
		s.fail(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, toPublicUser(user))
}
