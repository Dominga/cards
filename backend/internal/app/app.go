// Package app wires the server together: configuration, storage, logging and HTTP routes.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/Dominga/cards/internal/api"
	"github.com/Dominga/cards/internal/backup"
	"github.com/Dominga/cards/internal/config"
	"github.com/Dominga/cards/internal/store"
	"github.com/Dominga/cards/internal/web"
)

// App is the server: its dependencies and the HTTP handler built on them.
type App struct {
	cfg   config.Config
	log   *slog.Logger
	store *store.Store

	handler http.Handler
}

// New opens storage and builds the HTTP handler.
func New(ctx context.Context, cfg config.Config, log *slog.Logger, version string) (*App, error) {
	st, err := store.Open(ctx, cfg.DBPath())
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.FilesDir(), 0o755); err != nil {
		st.Close()
		return nil, fmt.Errorf("create files directory: %w", err)
	}
	if err := prepareFirstRun(ctx, st, cfg, log); err != nil {
		st.Close()
		return nil, err
	}
	if !cfg.IsProduction() {
		if err := seedDevelopment(ctx, st, cfg, log); err != nil {
			st.Close()
			return nil, fmt.Errorf("seed development data: %w", err)
		}
	}

	a := &App{cfg: cfg, log: log, store: st}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", a.health)
	api.New(st, cfg, log, version).Mount(mux)

	a.handler = web.Log(log, web.Recover(log, mux))
	return a, nil
}

// Handler returns the root HTTP handler.
func (a *App) Handler() http.Handler { return a.handler }

// Store exposes the persistence layer to CLI commands.
func (a *App) Store() *store.Store { return a.store }

// Close releases the resources held by the app.
func (a *App) Close() error { return a.store.Close() }

// health answers GET /health: the process is up and the database answers.
func (a *App) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := a.store.Ping(ctx); err != nil {
		web.Error(w, http.StatusServiceUnavailable, "unavailable", "The database does not answer.")
		return
	}
	web.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Run serves until ctx is cancelled, then shuts down gracefully.
func (a *App) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", a.cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", a.cfg.Addr, err)
	}
	srv := &http.Server{
		Handler:           a.handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()
	go a.housekeeping(ctx)
	// A copy of the database a day, for as long as the server runs.
	if a.cfg.BackupKeep > 0 {
		go backup.Daily(ctx, a.cfg.DBPath(), a.cfg.BackupDir(), a.cfg.BackupKeep, a.log)
	}

	a.log.Info("cards is listening", "addr", a.cfg.Addr, "env", a.cfg.Env)

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// housekeeping removes ended sessions once a day while the server runs.
func (a *App) housekeeping(ctx context.Context) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := a.store.DeleteExpiredSessions(ctx, store.Now())
			if err != nil {
				if ctx.Err() == nil {
					a.log.Error("could not remove expired sessions", "err", err)
				}
				continue
			}
			if n > 0 {
				a.log.Info("removed expired sessions", "count", n)
			}
		}
	}
}

// NewLogger builds the application logger from the configuration.
func NewLogger(level, format string) *slog.Logger {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lvl}
	if format == "json" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}
