package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/Dominga/cards/internal/auth"
	"github.com/Dominga/cards/internal/config"
	"github.com/Dominga/cards/internal/store"
)

const (
	adminName    = "admin"
	adminPass    = "Changeme123!"
	mashaName    = "masha"
	mashaPass    = "Changeme123!"
	mashaNewPass = "NewPassword1!"
)

// env is a test installation: an in-memory store behind a real HTTP server and
// a client that keeps cookies.
type env struct {
	t      *testing.T
	srv    *httptest.Server
	client *http.Client
	store  *store.Store
	csrf   string
	// files is the directory the uploaded files of this installation live in.
	files string
}

// newEnv builds a test installation. A number given becomes the upload limit
// in bytes.
func newEnv(t *testing.T, maxBytes ...int64) *env {
	t.Helper()

	st, err := store.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	// The uploaded files of the tests live in a directory of their own.
	cfg := testConfig(t, config.Development)
	if len(maxBytes) > 0 {
		cfg.MaxAttachmentBytes = maxBytes[0]
	}
	if err := os.MkdirAll(cfg.FilesDir(), 0o755); err != nil {
		t.Fatalf("create files directory: %v", err)
	}

	s := New(st, cfg, discardLogger(), "test")
	mux := http.NewServeMux()
	s.Mount(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return &env{t: t, srv: srv, client: newJarClient(), store: st, files: cfg.FilesDir()}
}

// testConfig is a configuration whose data directory is emptied when the test ends.
func testConfig(t *testing.T, env string) config.Config {
	t.Helper()
	return config.Config{
		Env:                env,
		DataDir:            t.TempDir(),
		SessionTTL:         time.Hour,
		AllDayReminder:     "09:00",
		MaxAttachmentBytes: 25 << 20,
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newJarClient() *http.Client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		panic(err)
	}
	return &http.Client{Jar: jar}
}

// reply is the answer to a test request.
type reply struct {
	status int
	body   map[string]any
}

// want asserts the status of the answer and returns the decoded body.
func (r reply) want(e *env, status int) map[string]any {
	e.t.Helper()
	if r.status != status {
		e.t.Errorf("status %d, want %d (body %v)", r.status, status, r.body)
	}
	return r.body
}

// call sends a JSON request with the session and the CSRF token, as the SPA does.
func (e *env) call(method, path string, body any) reply {
	e.t.Helper()
	return e.raw(method, path, body, e.csrf)
}

// raw sends a request with the given CSRF token (empty sends none).
func (e *env) raw(method, path string, body any, csrf string) reply {
	e.t.Helper()
	res := doRequest(e.t, e.client, method, e.srv.URL+path, body, csrf)
	return res.reply
}

// answer is what a request came back with; csrf is the token a sign-in handed out.
type answer struct {
	reply
	csrf string
}

// doRequest sends a JSON request as the SPA does: with the cookies of the
// client and the CSRF token of its session.
func doRequest(t *testing.T, client *http.Client, method, url string, body any, csrf string) answer {
	t.Helper()

	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, url, payload)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" && method != http.MethodGet {
		req.Header.Set("X-CSRF-Token", csrf)
	}

	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}

	out := map[string]any{}
	if len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatalf("%s %s: body is not JSON: %q", method, url, data)
		}
	}
	token, _ := out["csrf"].(string)
	return answer{reply: reply{status: res.StatusCode, body: out}, csrf: token}
}

// setupAdmin creates the first admin through the setup endpoint and signs the client in.
func (e *env) setupAdmin() {
	e.t.Helper()

	token, err := e.store.EnsureSetupToken(e.t.Context(), "")
	if err != nil {
		e.t.Fatalf("no setup token: %v", err)
	}
	body := e.call("POST", "/api/v1/setup/admin", map[string]any{
		"token":        token,
		"username":     adminName,
		"display_name": "Alex",
		"password":     adminPass,
	}).want(e, http.StatusOK)
	if e.csrf, _ = body["csrf"].(string); e.csrf == "" {
		e.t.Fatal("the setup answer carries no CSRF token")
	}
}

// login signs in as an existing user and returns the status.
func (e *env) login(username, password string) int {
	e.t.Helper()

	res := e.call("POST", "/api/v1/auth/login", map[string]any{
		"username": username,
		"password": password,
	})
	if res.status == http.StatusOK {
		e.csrf, _ = res.body["csrf"].(string)
	}
	return res.status
}

// logout ends the current session.
func (e *env) logout() {
	e.t.Helper()
	e.call("POST", "/api/v1/auth/logout", nil).want(e, http.StatusNoContent)
	e.csrf = ""
}

// asAdmin makes the client a fresh admin session.
func (e *env) asAdmin() {
	e.t.Helper()
	if e.login(adminName, adminPass) != http.StatusOK {
		e.t.Fatalf("could not sign in as %s", adminName)
	}
}

// userID returns the id of a user from a GET /users body.
func userID(body map[string]any, username string) string {
	users, _ := body["users"].([]any)
	for _, item := range users {
		user, _ := item.(map[string]any)
		if user["username"] == username {
			return strconv.FormatInt(int64(user["id"].(float64)), 10)
		}
	}
	return ""
}

func usersPath(id string) string { return "/api/v1/users/" + id }

func TestFirstRunSetup(t *testing.T) {
	e := newEnv(t)

	body := e.call("GET", "/api/v1/setup", nil).want(e, http.StatusOK)
	if body["required"] != true {
		t.Fatalf("setup.required = %v, want true", body["required"])
	}
	body = e.call("GET", "/api/v1/meta", nil).want(e, http.StatusOK)
	if body["setup_required"] != true || body["user"] != nil {
		t.Fatalf("fresh meta = %v", body)
	}

	// A wrong token is refused and creates nothing.
	body = e.call("POST", "/api/v1/setup/admin", setupBody("nope")).want(e, http.StatusUnauthorized)
	if body["error"] != "invalid_token" {
		t.Errorf("error = %v, want invalid_token", body["error"])
	}

	token, _, err := e.store.SetupToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	body = e.call("POST", "/api/v1/setup/admin", setupBody(token)).want(e, http.StatusOK)
	user, _ := body["user"].(map[string]any)
	if user["username"] != adminName || user["is_admin"] != true || user["locale"] != "ru" {
		t.Errorf("created user = %v", user)
	}

	// Setup is over and the token is spent.
	if body := e.call("GET", "/api/v1/setup", nil).want(e, http.StatusOK); body["required"] != false {
		t.Errorf("setup.required = %v, want false", body["required"])
	}
	e.call("POST", "/api/v1/setup/admin", setupBody(token)).want(e, http.StatusNotFound)
	if _, ok, err := e.store.SetupToken(t.Context()); err != nil || ok {
		t.Errorf("setup token still stored after use (ok = %v, err = %v)", ok, err)
	}

	body = e.call("GET", "/api/v1/meta", nil).want(e, http.StatusOK)
	if body["setup_required"] != false || field(body, "user", "username") != adminName {
		t.Errorf("meta after setup = %v", body)
	}
}

func setupBody(token string) map[string]any {
	return map[string]any{"token": token, "username": adminName, "display_name": "Alex", "password": adminPass}
}

func field(body map[string]any, path ...string) any {
	var node any = body
	for _, key := range path {
		object, ok := node.(map[string]any)
		if !ok {
			return nil
		}
		node = object[key]
	}
	return node
}

func TestSessionNeedsCSRFForChanges(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()

	// A mutating request without the CSRF header is refused and does nothing.
	body := e.raw("POST", "/api/v1/users", newUser(mashaName), "").want(e, http.StatusForbidden)
	if body["error"] != "csrf" {
		t.Errorf("error = %v, want csrf", body["error"])
	}
	body = e.raw("POST", "/api/v1/users", newUser(mashaName), "bogus").want(e, http.StatusForbidden)
	if body["error"] != "csrf" {
		t.Errorf("error with a wrong token = %v, want csrf", body["error"])
	}
	e.call("GET", "/api/v1/auth/me", nil).want(e, http.StatusOK)

	// Without a session every protected route answers 401.
	e.logout()
	e.call("GET", "/api/v1/auth/me", nil).want(e, http.StatusUnauthorized)
	e.call("GET", "/api/v1/users", nil).want(e, http.StatusUnauthorized)

	// A logged-out session stays logged out: the id was deleted.
	if e.login(adminName, adminPass) != http.StatusOK {
		t.Fatal("login failed")
	}
	e.logout()
	e.csrf = "anything"
	e.call("GET", "/api/v1/users", nil).want(e, http.StatusUnauthorized)
}

func newUser(name string) map[string]any {
	return map[string]any{"username": name, "display_name": name, "password": mashaPass}
}

func TestAdminManagesUsers(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()

	body := e.call("POST", "/api/v1/users", map[string]any{
		"username":     "Masha",
		"display_name": "Маша",
		"password":     mashaPass,
	}).want(e, http.StatusCreated)
	if body["username"] != mashaName || body["is_admin"] != false || body["disabled"] != false {
		t.Errorf("created user = %v", body)
	}

	body = e.call("POST", "/api/v1/users", map[string]any{"username": "x", "password": mashaPass}).want(e, http.StatusBadRequest)
	if body["error"] != "invalid_username" {
		t.Errorf("error = %v, want invalid_username", body["error"])
	}
	body = e.call("POST", "/api/v1/users", map[string]any{"username": "olya", "password": "short"}).want(e, http.StatusBadRequest)
	if body["error"] != "weak_password" {
		t.Errorf("error = %v, want weak_password", body["error"])
	}
	body = e.call("POST", "/api/v1/users", newUser(mashaName)).want(e, http.StatusConflict)
	if body["error"] != "username_taken" {
		t.Errorf("error = %v, want username_taken", body["error"])
	}

	body = e.call("GET", "/api/v1/users", nil).want(e, http.StatusOK)
	adminID, mashaID := userID(body, adminName), userID(body, mashaName)
	if adminID == "" || mashaID == "" {
		t.Fatalf("users = %v", body)
	}

	// The last admin can neither be demoted nor disabled.
	body = e.call("PATCH", usersPath(adminID), map[string]any{"is_admin": false}).want(e, http.StatusConflict)
	if body["error"] != "last_admin" {
		t.Errorf("error = %v, want last_admin", body["error"])
	}
	e.call("PATCH", usersPath(adminID), map[string]any{"disabled": true}).want(e, http.StatusConflict)
	e.call("DELETE", usersPath(adminID), nil).want(e, http.StatusConflict)

	// User names are immutable.
	e.call("PATCH", usersPath(mashaID), map[string]any{"username": "maria"}).want(e, http.StatusBadRequest)
	body = e.call("PATCH", usersPath(mashaID), map[string]any{"display_name": "Maria"}).want(e, http.StatusOK)
	if body["display_name"] != "Maria" || body["username"] != mashaName {
		t.Errorf("updated user = %v", body)
	}

	// A second admin lifts the guard: the first one may step back.
	e.call("POST", "/api/v1/users", map[string]any{
		"username": "papa", "password": mashaPass, "is_admin": true,
	}).want(e, http.StatusCreated)
	body = e.call("PATCH", usersPath(adminID), map[string]any{"is_admin": false}).want(e, http.StatusOK)
	if body["is_admin"] != false {
		t.Errorf("user after demotion = %v", body)
	}

	// The demoted admin has just lost the admin rights, also for this very session.
	e.call("PATCH", usersPath(adminID), map[string]any{"is_admin": true}).want(e, http.StatusForbidden)

	// The second admin restores the first one.
	e.logout()
	if e.login("papa", mashaPass) != http.StatusOK {
		t.Fatal("login as the second admin failed")
	}
	body = e.call("PATCH", usersPath(adminID), map[string]any{"is_admin": true}).want(e, http.StatusOK)
	if body["is_admin"] != true {
		t.Errorf("user after promotion = %v", body)
	}

	// A plain user sees the list but changes nothing.
	e.logout()
	if e.login(mashaName, mashaPass) != http.StatusOK {
		t.Fatal("login failed")
	}
	e.call("GET", "/api/v1/users", nil).want(e, http.StatusOK)
	body = e.call("POST", "/api/v1/users", newUser("olya")).want(e, http.StatusForbidden)
	if body["error"] != "forbidden" {
		t.Errorf("error = %v, want forbidden", body["error"])
	}
	e.call("PATCH", usersPath(mashaID), map[string]any{"is_admin": true}).want(e, http.StatusForbidden)

	// A new password set by an admin ends the user's sessions.
	e.logout()
	e.asAdmin()
	body = e.call("PATCH", usersPath(mashaID), map[string]any{"password": mashaNewPass}).want(e, http.StatusOK)
	if body["password"] != nil {
		t.Errorf("the answer leaks a password field: %v", body)
	}

	// A disabled user cannot sign in; an enabled one can.
	e.call("PATCH", usersPath(mashaID), map[string]any{"disabled": true}).want(e, http.StatusOK)
	e.logout()
	e.call("POST", "/api/v1/auth/login", map[string]any{
		"username": mashaName, "password": mashaNewPass,
	}).want(e, http.StatusUnauthorized)
	e.asAdmin()
	e.call("PATCH", usersPath(mashaID), map[string]any{"disabled": false}).want(e, http.StatusOK)

	e.call("DELETE", usersPath(mashaID), nil).want(e, http.StatusNoContent)
	body = e.call("GET", "/api/v1/users", nil).want(e, http.StatusOK)
	if userID(body, mashaName) != "" {
		t.Errorf("user still listed after deletion: %v", body)
	}

	e.call("PATCH", usersPath("9999"), map[string]any{"display_name": "x"}).want(e, http.StatusNotFound)
	e.call("PATCH", usersPath("abc"), map[string]any{"display_name": "x"}).want(e, http.StatusBadRequest)
}

func TestPasswordChange(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()

	// A second device of the same user.
	other := newJarClient()
	if status, body, err := post(other, e.srv.URL+"/api/v1/auth/login", map[string]any{
		"username": adminName, "password": adminPass,
	}); err != nil || status != http.StatusOK {
		t.Fatalf("second login: status %d, body %v, err %v", status, body, err)
	}

	body := e.call("POST", "/api/v1/auth/password", map[string]any{
		"current_password": "wrong", "new_password": mashaNewPass,
	}).want(e, http.StatusBadRequest)
	if body["error"] != "wrong_password" {
		t.Errorf("error = %v, want wrong_password", body["error"])
	}
	body = e.call("POST", "/api/v1/auth/password", map[string]any{
		"current_password": adminPass, "new_password": "short",
	}).want(e, http.StatusBadRequest)
	if body["error"] != "weak_password" {
		t.Errorf("error = %v, want weak_password", body["error"])
	}

	const newPass = "AnotherPass1!"
	e.call("POST", "/api/v1/auth/password", map[string]any{
		"current_password": adminPass, "new_password": newPass,
	}).want(e, http.StatusNoContent)

	// The current session survives, the other device is signed out.
	e.call("GET", "/api/v1/auth/me", nil).want(e, http.StatusOK)
	status, _, _ := get(other, e.srv.URL+"/api/v1/auth/me")
	if status != http.StatusUnauthorized {
		t.Errorf("other device status = %d, want 401", status)
	}

	e.logout()
	e.call("POST", "/api/v1/auth/login", map[string]any{
		"username": adminName, "password": adminPass,
	}).want(e, http.StatusUnauthorized)
	if status := e.login(adminName, newPass); status != http.StatusOK {
		t.Errorf("login with the new password: status %d, want 200", status)
	}
}

func TestPreferences(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()

	body := e.call("PATCH", "/api/v1/auth/preferences", map[string]any{
		"display_name": "Alex M", "locale": "en", "reminders_scope": "mine", "time_zone": "Europe/Berlin",
	}).want(e, http.StatusOK)
	if body["display_name"] != "Alex M" || body["locale"] != "en" || body["reminders_scope"] != "mine" || body["time_zone"] != "Europe/Berlin" {
		t.Errorf("user = %v", body)
	}
	// The zone is part of what the app learns about the session, and it stays.
	meta := e.call("GET", "/api/v1/meta", nil).want(e, http.StatusOK)
	if user, _ := meta["user"].(map[string]any); user == nil || user["time_zone"] != "Europe/Berlin" {
		t.Errorf("meta = %v, want the zone of the user", meta)
	}
	body = e.call("PATCH", "/api/v1/auth/preferences", map[string]any{"locale": "de"}).want(e, http.StatusBadRequest)
	if body["error"] != "invalid_locale" {
		t.Errorf("error = %v, want invalid_locale", body["error"])
	}
	e.call("PATCH", "/api/v1/auth/preferences", map[string]any{"reminders_scope": "yours"}).want(e, http.StatusBadRequest)
	e.call("PATCH", "/api/v1/auth/preferences", map[string]any{"nosuchfield": 1}).want(e, http.StatusBadRequest)

	// A zone is one of the tz database, by its name: not a file of the host, and not the clock of the server.
	for _, name := range []string{"Mars/Olympus", "/etc/localtime", "Local", "Europe/Moscow "} {
		body = e.call("PATCH", "/api/v1/auth/preferences", map[string]any{"time_zone": name}).want(e, http.StatusBadRequest)
		if body["error"] != "invalid_time_zone" {
			t.Errorf("%q: error = %v, want invalid_time_zone", name, body["error"])
		}
	}
	// The zone may be taken away again.
	body = e.call("PATCH", "/api/v1/auth/preferences", map[string]any{"time_zone": ""}).want(e, http.StatusOK)
	if body["time_zone"] != "" {
		t.Errorf("user = %v, want no zone", body)
	}
}

func TestLoginThrottle(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	e.logout()

	wrong := map[string]any{"username": adminName, "password": "wrong-password"}
	for attempt := 1; attempt < loginMaxFailures; attempt++ {
		e.call("POST", "/api/v1/auth/login", wrong).want(e, http.StatusUnauthorized)
	}
	status, res, err := post(e.client, e.srv.URL+"/api/v1/auth/login", wrong)
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusTooManyRequests || res.Header.Get("Retry-After") == "" {
		t.Errorf("after %d failures: status %d, Retry-After %q", loginMaxFailures, status, res.Header.Get("Retry-After"))
	}

	// While locked out even the right password is refused.
	status, _, _ = post(e.client, e.srv.URL+"/api/v1/auth/login", map[string]any{
		"username": adminName, "password": adminPass,
	})
	if status != http.StatusTooManyRequests {
		t.Errorf("right password while locked out: status %d, want 429", status)
	}
}

func TestLoginFailures(t *testing.T) {
	e := newEnv(t)
	e.setupAdmin()
	e.logout()

	body := e.call("POST", "/api/v1/auth/login", map[string]any{
		"username": "nobody", "password": adminPass,
	}).want(e, http.StatusUnauthorized)
	if body["error"] != "invalid_credentials" || body["csrf"] != nil {
		t.Errorf("answer for an unknown user = %v", body)
	}
	e.call("POST", "/api/v1/auth/login", map[string]any{
		"username": adminName, "password": "wrong-password",
	}).want(e, http.StatusUnauthorized)
	e.call("POST", "/api/v1/auth/login", map[string]any{
		"username": adminName, "password": adminPass, "extra": true,
	}).want(e, http.StatusBadRequest)

	// The name is case-insensitive and surrounded spaces are ignored.
	if status := e.login("  Admin ", adminPass); status != http.StatusOK {
		t.Errorf("login with another case and spaces: status %d, want 200", status)
	}
}

func TestMetaIsPublic(t *testing.T) {
	e := newEnv(t)

	body := e.call("GET", "/api/v1/meta", nil).want(e, http.StatusOK)
	if body["app"] != "cards" || body["version"] != "test" || body["user"] != nil || body["max_attachment_bytes"] != float64(25<<20) {
		t.Errorf("meta = %v", body)
	}
}

func TestProductionCookie(t *testing.T) {
	st, err := store.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	hash, err := auth.HashPassword(adminPass)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateUser(t.Context(), &store.User{Username: adminName, IsAdmin: true}, hash); err != nil {
		t.Fatal(err)
	}

	s := New(st, testConfig(t, config.Production), discardLogger(), "test")
	mux := http.NewServeMux()
	s.Mount(mux)

	payload, _ := json.Marshal(map[string]string{"username": adminName, "password": adminPass})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(payload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	cookie := cookies[0]
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Errorf("cookie attributes: Secure=%v HttpOnly=%v SameSite=%v Path=%q", cookie.Secure, cookie.HttpOnly, cookie.SameSite, cookie.Path)
	}
}

// post and get are one-shot requests that bypass the helpers; they return the response.
func post(client *http.Client, url string, body any) (int, *http.Response, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return 0, nil, err
	}
	res, err := client.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode, res, nil
}

func get(client *http.Client, url string) (int, *http.Response, error) {
	res, err := client.Get(url)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode, res, nil
}
