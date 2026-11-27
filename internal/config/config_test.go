package config

import (
	"log/slog"
	"strings"
	"testing"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

const testDatabaseURL = "postgres://guanka:guanka@localhost:5432/guanka"

func TestDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": testDatabaseURL}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != 3000 || cfg.Host != "0.0.0.0" || cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.PublicURL != "http://localhost:3000" {
		t.Fatalf("PublicURL = %q", cfg.PublicURL)
	}
	if cfg.DatabaseURL != testDatabaseURL {
		t.Fatalf("DatabaseURL = %q", cfg.DatabaseURL)
	}
}

func TestDatabaseURLIsRequired(t *testing.T) {
	_, err := Load(env(nil))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("Load() error = %v, want DATABASE_URL", err)
	}
}

func TestDatabaseURLMustBePostgres(t *testing.T) {
	_, err := Load(env(map[string]string{"DATABASE_URL": "mysql://localhost/guanka"}))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("Load() error = %v, want DATABASE_URL", err)
	}
}

func TestInvalidSettingsAreAllReported(t *testing.T) {
	_, err := Load(env(map[string]string{
		"PORT":       "70000",
		"LOG_LEVEL":  "loud",
		"PUBLIC_URL": "not a url",
		"APP_SECRET": "too-short",
	}))
	if err == nil {
		t.Fatal("Load() succeeded, want an error")
	}
	for _, key := range []string{"PORT", "LOG_LEVEL", "PUBLIC_URL", "APP_SECRET"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error does not mention %s: %v", key, err)
		}
	}
}

func TestValuesAreRead(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"PORT":         "8080",
		"LOG_LEVEL":    "debug",
		"APP_SECRET":   strings.Repeat("x", 32),
		"WEB_DIR":      "web/dist",
		"DATABASE_URL": testDatabaseURL,
	}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != 8080 || cfg.LogLevel != slog.LevelDebug || cfg.WebDir != "web/dist" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
