package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
)

// setupTokenKey holds the one-time token that allows creating the first admin.
const setupTokenKey = "setup_token"

// EnsureSetupToken returns the first-run token and creates it when it is
// missing. A fixed token may be given instead of a generated one (for tests
// and scripted installations).
func (s *Store) EnsureSetupToken(ctx context.Context, fixed string) (string, error) {
	if token, ok, err := s.GetKV(ctx, setupTokenKey); err != nil || ok {
		return token, err
	}
	token := fixed
	if token == "" {
		raw := make([]byte, 16)
		_, _ = rand.Read(raw)
		token = hex.EncodeToString(raw)
	}
	if err := s.SetKV(ctx, setupTokenKey, token); err != nil {
		return "", err
	}
	return token, nil
}

// SetupRequired reports whether no active admin exists, so the first one still has to be created.
func (s *Store) SetupRequired(ctx context.Context) (bool, error) {
	n, err := s.CountAdmins(ctx)
	return n == 0, err
}

// SetupToken returns the stored first-run token; ok is false when there is none.
func (s *Store) SetupToken(ctx context.Context) (string, bool, error) {
	return s.GetKV(ctx, setupTokenKey)
}

// ClearSetupToken invalidates the first-run token for good.
func (s *Store) ClearSetupToken(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM kv WHERE key = ?`, setupTokenKey)
	if err != nil {
		return fmt.Errorf("clear setup token: %w", err)
	}
	return nil
}

// ErrSetupDone is returned when the first admin already exists.
var ErrSetupDone = errors.New("the first admin already exists")
