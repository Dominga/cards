package calcheck

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Dominga/cards/internal/api"
	"github.com/Dominga/cards/internal/auth"
	"github.com/Dominga/cards/internal/config"
	"github.com/Dominga/cards/internal/store"
)

// installation is a server with one account, as the check needs it.
func installation(t *testing.T, username, password string) (*store.Store, *httptest.Server) {
	t.Helper()
	st, err := store.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateUser(t.Context(), &store.User{Username: username, DisplayName: username}, hash); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		Env:            config.Development,
		DataDir:        t.TempDir(),
		SessionTTL:     time.Hour,
		AllDayReminder: "09:00",
	}
	if err := os.MkdirAll(cfg.FilesDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	api.New(st, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), "test").Mount(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return st, srv
}

func TestTheCheckPassesAgainstTheServer(t *testing.T) {
	st, srv := installation(t, "lex", "Changeme123!")
	var out bytes.Buffer
	err := Run(t.Context(), Options{URL: srv.URL + "/", Username: "lex", Password: "Changeme123!"}, &out)
	if err != nil {
		t.Fatalf("the check failed: %v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "FAIL") || !strings.Contains(out.String(), "CalDAV check passed") {
		t.Errorf("the check did not pass:\n%s", out.String())
	}
	// The board of the check is gone, and so is its event.
	boards, err := st.Boards(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(boards) != 0 {
		t.Errorf("the check left %d board behind", len(boards))
	}
	events, err := st.Events(t.Context(), 1, "1970-01-01T00:00:00Z", "9999-12-31T00:00:00Z", "1970-01-01", "9999-12-31")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Errorf("the check left %d events behind", len(events))
	}
}

func TestTheCheckSaysWhatWasNotAnswered(t *testing.T) {
	_, srv := installation(t, "lex", "Changeme123!")

	// Another password opens no session, and the walk says so before it starts.
	var out bytes.Buffer
	err := Run(t.Context(), Options{URL: srv.URL, Username: "lex", Password: "AnotherPass1!"}, &out)
	if err == nil || !strings.Contains(err.Error(), "could not sign in as lex") {
		t.Errorf("the check answered %v", err)
	}
	if strings.Contains(out.String(), "CalDAV check passed") {
		t.Errorf("the check says it passed:\n%s", out.String())
	}

	// A site that is not the app fails the first step and nothing is signed in.
	somewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer somewhere.Close()
	out.Reset()
	err = Run(t.Context(), Options{URL: somewhere.URL, Username: "lex", Password: "Changeme123!"}, &out)
	if err == nil || !strings.Contains(err.Error(), "could not sign in") {
		t.Errorf("the check answered %v", err)
	}
	if !strings.Contains(out.String(), "FAIL  OPTIONS /") {
		t.Errorf("the first step is not named:\n%s", out.String())
	}
}
