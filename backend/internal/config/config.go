// Package config loads the server configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Environment names.
const (
	Development = "development"
	Production  = "production"
)

// Config is the complete server configuration. Every field can be set with a
// CARDS_* environment variable of the same name.
type Config struct {
	// Env is "development" or "production". Production turns off dev seeds and secures cookies.
	Env string
	// Addr is the listen address, usually loopback behind nginx.
	Addr string
	// DataDir holds the SQLite database and the uploaded files.
	DataDir string
	// PublicURL is the address users open in a browser, e.g. https://cards.example.com, without a trailing slash.
	PublicURL string
	// SessionTTL is how long a login session lives without being used.
	SessionTTL time.Duration
	// SetupToken replaces the generated first-run token when set.
	SetupToken string
	// AllDayReminder is the wall-clock time at which date-only cards remind on their due day, "HH:MM".
	AllDayReminder string
	// MaxAttachmentBytes is the upload limit for one file.
	MaxAttachmentBytes int64
	// BackupKeep is how many daily backups to keep; zero disables automatic backups.
	BackupKeep int
	// SeedLang is the language of the sample content of development mode, "ru" or "en".
	SeedLang string
	// LogLevel is parsed by log/slog, LogFormat is "text" or "json".
	LogLevel  string
	LogFormat string
}

// Load reads the CARDS_* environment variables and validates them. A server
// finds the ones the environment does not carry in the file next to its binary
// (see readEnvFile).
func Load() (Config, error) {
	if err := readOwnEnvFile(); err != nil {
		return Config{}, err
	}
	cfg := Config{
		Env:                strings.ToLower(env("CARDS_ENV", Development)),
		Addr:               env("CARDS_ADDR", "127.0.0.1:8620"),
		DataDir:            env("CARDS_DATA_DIR", "./data"),
		PublicURL:          strings.TrimRight(env("CARDS_PUBLIC_URL", ""), "/"),
		SessionTTL:         336 * time.Hour,
		SetupToken:         env("CARDS_SETUP_TOKEN", ""),
		AllDayReminder:     env("CARDS_ALLDAY_REMINDER", "09:00"),
		MaxAttachmentBytes: 25 << 20,
		BackupKeep:         14,
		SeedLang:           strings.ToLower(env("CARDS_SEED_LANG", "ru")),
		LogLevel:           env("CARDS_LOG_LEVEL", "info"),
		LogFormat:          strings.ToLower(env("CARDS_LOG_FORMAT", "text")),
	}

	var errs []error
	switch cfg.Env {
	case Development, Production:
	default:
		errs = append(errs, fmt.Errorf("CARDS_ENV must be %q or %q, got %q", Development, Production, cfg.Env))
	}
	if _, _, err := net.SplitHostPort(cfg.Addr); err != nil {
		errs = append(errs, fmt.Errorf("CARDS_ADDR must be host:port: %w", err))
	}
	if cfg.PublicURL != "" {
		u, err := url.Parse(cfg.PublicURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" {
			errs = append(errs, fmt.Errorf("CARDS_PUBLIC_URL must look like https://cards.example.com, got %q", cfg.PublicURL))
		}
	}
	if v, err := envDuration("CARDS_SESSION_TTL", cfg.SessionTTL); err != nil {
		errs = append(errs, err)
	} else if v <= 0 {
		errs = append(errs, errors.New("CARDS_SESSION_TTL must be positive"))
	} else {
		cfg.SessionTTL = v
	}
	if _, err := time.Parse("15:04", cfg.AllDayReminder); err != nil {
		errs = append(errs, fmt.Errorf("CARDS_ALLDAY_REMINDER must be HH:MM: %w", err))
	}
	if mb, err := envInt("CARDS_MAX_ATTACHMENT_MB", int(cfg.MaxAttachmentBytes>>20)); err != nil {
		errs = append(errs, err)
	} else if mb <= 0 {
		errs = append(errs, errors.New("CARDS_MAX_ATTACHMENT_MB must be positive"))
	} else {
		cfg.MaxAttachmentBytes = int64(mb) << 20
	}
	if keep, err := envInt("CARDS_BACKUP_KEEP", cfg.BackupKeep); err != nil {
		errs = append(errs, err)
	} else if keep < 0 {
		errs = append(errs, errors.New("CARDS_BACKUP_KEEP must not be negative"))
	} else {
		cfg.BackupKeep = keep
	}
	switch cfg.SeedLang {
	case "ru", "en":
	default:
		errs = append(errs, fmt.Errorf("CARDS_SEED_LANG must be ru or en, got %q", cfg.SeedLang))
	}
	switch cfg.LogFormat {
	case "text", "json":
	default:
		errs = append(errs, fmt.Errorf("CARDS_LOG_FORMAT must be text or json, got %q", cfg.LogFormat))
	}
	return cfg, errors.Join(errs...)
}

// IsProduction reports whether the server runs in production mode.
func (c Config) IsProduction() bool { return c.Env == Production }

// DBPath is the SQLite database file inside DataDir.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "cards.db") }

// FilesDir is where uploaded attachments live.
func (c Config) FilesDir() string { return filepath.Join(c.DataDir, "files") }

// BackupDir is where automatic backups are written.
func (c Config) BackupDir() string { return filepath.Join(c.DataDir, "backup") }

// envFile is the environment file of a server as infra/prod/install.sh leaves
// it: next to the binary, for systemd to read for the service.
const envFile = "cards.env"

// readOwnEnvFile reads the environment file next to the binary of the server.
// A command run by hand, such as a backup or a new password, has no systemd to
// read the file for it, and would look for the data in the wrong place.
func readOwnEnvFile() error {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	return readEnvFile(filepath.Join(filepath.Dir(exe), envFile))
}

// readEnvFile puts the variables of an environment file into the environment,
// the way systemd reads one for a service: a line is KEY=VALUE, a value may
// stand in quotes, and a line that is empty, a comment or has no "=" is
// nothing. A variable that the environment already carries keeps its value.
// A file that is not there is no mistake.
func readEnvFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read the environment file: %w", err)
	}
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if !envKey(key) {
			return fmt.Errorf("%s: not KEY=VALUE: %q", path, line)
		}
		if v, set := os.LookupEnv(key); set && strings.TrimSpace(v) != "" {
			continue
		}
		if err := os.Setenv(key, unquote(value)); err != nil {
			return err
		}
	}
	return nil
}

// envKey tells whether name may name an environment variable.
func envKey(name string) bool {
	for i, r := range name {
		switch {
		case r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return name != ""
}

// unquote takes a pair of quotes from around a value.
func unquote(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 1 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func envInt(key string, def int) (int, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return n, nil
}

func envDuration(key string, def time.Duration) (time.Duration, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("%s must be a duration such as 24h or 336h: %w", key, err)
	}
	return d, nil
}
