package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// keep puts a variable back as it was at the end of the test.
func keep(t *testing.T, key string) {
	t.Helper()
	value, set := os.LookupEnv(key)
	t.Cleanup(func() {
		if set {
			os.Setenv(key, value)
		} else {
			os.Unsetenv(key)
		}
	})
}

func TestReadEnvFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cards.env")
	content := strings.Join([]string{
		"# the comment of systemd",
		"",
		"; another one",
		"CARDS_ENV=production",
		`CARDS_PUBLIC_URL="https://cards.example.com"`,
		"CARDS_DATA_DIR='/opt/cards/data'",
		"CARDS_BACKUP_KEEP=7",
		"CARDS_ADDR=127.0.0.1:9999",
		"not an assignment, and nothing to systemd either",
		"GODEBUG=http2client=0",
	}, "\n")
	if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}

	// What the environment carries is kept; an empty value is as good as none.
	t.Setenv("CARDS_ENV", "development")
	t.Setenv("CARDS_ADDR", "")
	for _, key := range []string{"CARDS_PUBLIC_URL", "CARDS_DATA_DIR", "CARDS_BACKUP_KEEP", "GODEBUG"} {
		keep(t, key)
		os.Unsetenv(key)
	}

	if err := readEnvFile(path); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"CARDS_ENV":         "development",
		"CARDS_ADDR":        "127.0.0.1:9999",
		"CARDS_PUBLIC_URL":  "https://cards.example.com",
		"CARDS_DATA_DIR":    "/opt/cards/data",
		"CARDS_BACKUP_KEEP": "7",
		"GODEBUG":           "http2client=0",
	} {
		if got := os.Getenv(key); got != want {
			t.Errorf("%s is %q, wanted %q", key, got, want)
		}
	}
}

func TestReadEnvFileAbsent(t *testing.T) {
	if err := readEnvFile(filepath.Join(t.TempDir(), "cards.env")); err != nil {
		t.Fatalf("a file that is not there is no mistake, got %v", err)
	}
}

func TestReadEnvFileMistake(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cards.env")
	keep(t, "CARDS_ENV")
	os.Unsetenv("CARDS_ENV")
	if err := os.WriteFile(path, []byte("CARDS_ENV=production\nCARDS-DATA=x\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	err := readEnvFile(path)
	if err == nil || !strings.Contains(err.Error(), "CARDS-DATA=x") {
		t.Fatalf("wanted a mistake that names the line, got %v", err)
	}
	// The lines before the mistake are read already, as systemd would have them.
	if got := os.Getenv("CARDS_ENV"); got != "production" {
		t.Errorf("CARDS_ENV is %q", got)
	}
}
