package app

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cards/internal/config"
)

func testConfig(env, dir string) config.Config {
	return config.Config{
		Env:                env,
		Addr:               "127.0.0.1:0",
		DataDir:            dir,
		SessionTTL:         time.Hour,
		AllDayReminder:     "09:00",
		MaxAttachmentBytes: 25 << 20,
	}
}

func newTestApp(t *testing.T, env, dir string) *App {
	t.Helper()
	a, err := New(t.Context(), testConfig(env, dir), quietLogger(), "test")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { a.Close() })
	return a
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// login posts credentials and returns the status.
func login(handler http.Handler, username, password string) int {
	payload, _ := json.Marshal(map[string]string{"username": username, "password": password})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(payload)))
	return rec.Code
}

func TestDevelopmentSeedsDevAdmin(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t, config.Development, dir)

	if status := login(a.Handler(), DevAdmin.Username, DevAdmin.Password); status != http.StatusOK {
		t.Errorf("dev admin login: status %d, want 200", status)
	}

	// Restarting on the same data creates neither a second admin nor a new password.
	a = newTestApp(t, config.Development, dir)
	users, err := a.Store().Users(t.Context())
	if err != nil || len(users) != 1 {
		t.Errorf("users after restart = %d (%v), want 1", len(users), err)
	}
	if status := login(a.Handler(), DevAdmin.Username, DevAdmin.Password); status != http.StatusOK {
		t.Errorf("dev admin login after restart: status %d, want 200", status)
	}
}

func TestProductionHasNoAccounts(t *testing.T) {
	a := newTestApp(t, config.Production, t.TempDir())

	users, err := a.Store().Users(t.Context())
	if err != nil || len(users) != 0 {
		t.Errorf("a production installation starts with %d users (%v), want 0", len(users), err)
	}
	if status := login(a.Handler(), DevAdmin.Username, DevAdmin.Password); status != http.StatusUnauthorized {
		t.Errorf("dev admin login in production: status %d, want 401", status)
	}

	// Instead, a one-time token waits for the first admin.
	token, ok, err := a.Store().SetupToken(t.Context())
	if err != nil || !ok || len(token) != 32 {
		t.Errorf("setup token = (%q, %v, %v), want 32 hex characters", token, ok, err)
	}
}

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestApp(t, config.Development, t.TempDir()).Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"status":"ok"`)) {
		t.Errorf("health: status %d, body %s", rec.Code, rec.Body)
	}
}
