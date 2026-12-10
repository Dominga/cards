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
	"cards/internal/store"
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

func TestDevelopmentSeedsSampleBoard(t *testing.T) {
	a := newTestApp(t, config.Development, t.TempDir())
	st := a.Store()
	ctx := t.Context()
	admin, err := st.UserByUsername(ctx, DevAdmin.Username)
	if err != nil {
		t.Fatal(err)
	}

	boards, err := st.Boards(ctx, admin.ID)
	if err != nil || len(boards) != 1 || boards[0].Name != "Семья" {
		t.Fatalf("boards = %v (%v)", boards, err)
	}
	board := boards[0]
	lists, err := st.Lists(ctx, board.ID)
	if err != nil || len(lists) != 3 {
		t.Fatalf("lists = %v (%v)", lists, err)
	}
	cards, err := st.CardsOfBoard(ctx, board.ID, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	// One card is private, and the dev admin is its member.
	private := 0
	for _, c := range cards {
		if c.Visibility == store.VisibilityMembers {
			private++
			if len(c.Members) != 1 || c.Members[0] != admin.ID {
				t.Errorf("members of the private card %q = %v", c.Title, c.Members)
			}
		}
	}
	if private != 1 {
		t.Errorf("private cards on the sample board = %d, want 1", private)
	}

	done, err := st.DoneCardsOfBoard(ctx, board.ID, admin.ID, 10)
	if err != nil || len(done) != 1 || done[0].ChecklistDone != 2 || done[0].ChecklistTotal != 2 {
		t.Errorf("completed cards = %v (%v)", done, err)
	}
	labels, err := st.Labels(ctx, board.ID)
	if err != nil || len(labels) != 4 {
		t.Errorf("labels = %v (%v)", labels, err)
	}
	// Ten cards were put on the board, one of them completed.
	// Ten cards were put on the board, one of them completed.
	if total := len(cards) + len(done); total != 10 {
		t.Errorf("cards on the sample board = %d, want 10", total)
	}
}

func TestSampleLanguage(t *testing.T) {
	dir := t.TempDir()
	cfg := testConfig(config.Development, dir)
	cfg.SeedLang = "en"
	a, err := New(t.Context(), cfg, quietLogger(), "test")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer a.Close()
	admin, err := a.Store().UserByUsername(t.Context(), DevAdmin.Username)
	if err != nil {
		t.Fatal(err)
	}
	boards, err := a.Store().Boards(t.Context(), admin.ID)
	if err != nil || len(boards) != 1 || boards[0].Name != "Family" {
		t.Errorf("boards in English = %v (%v)", boards, err)
	}
}

// Both languages describe the same board: the same lists, the same number of
// cards in each, and only labels that exist.
func TestSamplesHaveTheSameShape(t *testing.T) {
	shape := func(s sample) []int {
		shape := []int{len(s.lists)}
		for _, list := range s.lists {
			shape = append(shape, len(list.cards))
			for _, card := range list.cards {
				for _, l := range card.labels {
					if l >= len(s.labels) {
						t.Errorf("card %q uses label %d of %d", card.title, l, len(s.labels))
					}
				}
			}
		}
		return shape
	}
	if ru, en := shape(samples["ru"]), shape(samples["en"]); len(ru) != len(en) {
		t.Errorf("the samples differ: %v vs %v", ru, en)
	} else {
		for i := range ru {
			if ru[i] != en[i] {
				t.Errorf("the samples differ: %v vs %v", ru, en)
			}
		}
	}
}
