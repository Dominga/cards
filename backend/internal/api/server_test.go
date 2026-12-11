package api

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Dominga/cards/internal/config"
	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/web"
)

// A page reload or a closed tab cancels the requests it started. That is not a
// failure of the server and must not be logged as one.
func TestCanceledRequestIsNotAFailure(t *testing.T) {
	st, err := store.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	var logs bytes.Buffer
	s := New(st, testConfig(t, config.Development), slog.New(slog.NewTextHandler(&logs, nil)), "test")

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/meta", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	s.meta(w, r)

	if w.Code != web.StatusClientClosed {
		t.Errorf("status %d, want %d", w.Code, web.StatusClientClosed)
	}
	if strings.Contains(logs.String(), "level=ERROR") {
		t.Errorf("a canceled request is logged as a failure: %s", logs.String())
	}
}
