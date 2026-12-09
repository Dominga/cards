package app

import (
	"context"
	"log/slog"

	"cards/internal/auth"
	"cards/internal/config"
	"cards/internal/store"
)

// DevAdmin is the administrator seeded in development mode.
var DevAdmin = struct {
	Username    string
	Password    string
	DisplayName string
}{
	Username:    "admin@cards.local",
	Password:    "Changeme123!",
	DisplayName: "Admin",
}

// prepareFirstRun makes sure the first-run token exists while no admin does,
// logs how to use it and removes it once an admin exists.
func prepareFirstRun(ctx context.Context, st *store.Store, cfg config.Config, log *slog.Logger) error {
	required, err := st.SetupRequired(ctx)
	if err != nil {
		return err
	}
	if !required {
		return st.ClearSetupToken(ctx)
	}
	token, err := st.EnsureSetupToken(ctx, cfg.SetupToken)
	if err != nil {
		return err
	}

	where := "the app"
	if cfg.PublicURL != "" {
		where = cfg.PublicURL + "/setup"
	}
	log.Warn("no admin yet: create the first one with this one-time setup token",
		"url", where, "token", token)
	return nil
}

// seedDevelopment fills an empty database in development mode with a dev admin
// and sample content. It never runs in production.
func seedDevelopment(ctx context.Context, st *store.Store, log *slog.Logger) error {
	users, err := st.Users(ctx)
	if err != nil {
		return err
	}
	if len(users) > 0 {
		return nil
	}
	hash, err := auth.HashPassword(DevAdmin.Password)
	if err != nil {
		return err
	}
	admin := &store.User{
		Username:       DevAdmin.Username,
		DisplayName:    DevAdmin.DisplayName,
		IsAdmin:        true,
		Locale:         store.DefaultLocale,
		RemindersScope: store.ScopeAll,
	}
	if err := st.CreateUser(ctx, admin, hash); err != nil {
		return err
	}
	log.Warn("development mode: created the dev admin", "username", DevAdmin.Username, "password", DevAdmin.Password)
	return nil
}
