package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(values map[string]string) func(string) string {
	return func(key string) string {
		if value, ok := values[key]; ok {
			return value
		}
		if key == "APP_SECRET" {
			return strings.Repeat("s", 32)
		}
		return ""
	}
}

const testDatabaseURL = "postgres://guanka:guanka@localhost:5432/guanka"

func TestDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"DATABASE_URL": testDatabaseURL,
		"PUBLIC_URL":   "http://localhost:3000",
	}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != 3000 || cfg.Host != "0.0.0.0" || cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.PublicURL != "http://localhost:3000" {
		t.Fatalf("PublicURL = %q", cfg.PublicURL)
	}
	if cfg.PrototypeURL != "" {
		t.Fatalf("PrototypeURL = %q", cfg.PrototypeURL)
	}
	if cfg.DatabaseURL != testDatabaseURL {
		t.Fatalf("DatabaseURL = %q", cfg.DatabaseURL)
	}
	if cfg.AllowSignup {
		t.Fatal("signup is open by default")
	}
}

func TestPrototypeURL(t *testing.T) {
	base := map[string]string{"DATABASE_URL": testDatabaseURL, "PUBLIC_URL": "http://localhost:3000"}
	ok, err := Load(env(merge(base, "PROTOTYPE_URL", "http://localhost:3999")))
	if err != nil || ok.PrototypeURL != "http://localhost:3999" {
		t.Fatal(err, ok.PrototypeURL)
	}
	for _, raw := range []string{"http://localhost:3000", "http://localhost:3000/preview", "not a url", "javascript:alert(1)"} {
		_, err := Load(env(merge(base, "PROTOTYPE_URL", raw)))
		if err == nil || !strings.Contains(err.Error(), "PROTOTYPE_URL") {
			t.Fatalf("PROTOTYPE_URL %q error = %v", raw, err)
		}
	}
}

func merge(base map[string]string, key, value string) map[string]string {
	out := map[string]string{}
	for k, v := range base {
		out[k] = v
	}
	out[key] = value
	return out
}

func TestSignupOpensOnlyForTrue(t *testing.T) {
	for _, raw := range []string{"", "false", "1", "yes", "on"} {
		cfg, err := Load(env(map[string]string{
			"DATABASE_URL": testDatabaseURL,
			"PUBLIC_URL":   "http://localhost:3000",
			"ALLOW_SIGNUP": raw,
		}))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.AllowSignup {
			t.Fatalf("ALLOW_SIGNUP %q opened signup", raw)
		}
	}
	for _, raw := range []string{"true", "True", " true ", "TRUE "} {
		cfg, err := Load(env(map[string]string{
			"DATABASE_URL": testDatabaseURL,
			"PUBLIC_URL":   "http://localhost:3000",
			"ALLOW_SIGNUP": raw,
		}))
		if err != nil {
			t.Fatal(err)
		}
		if !cfg.AllowSignup {
			t.Fatalf("ALLOW_SIGNUP %q left signup closed", raw)
		}
	}
}

func TestDatabaseURLIsRequired(t *testing.T) {
	_, err := Load(env(map[string]string{"PUBLIC_URL": "http://localhost:3000"}))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("Load() error = %v, want DATABASE_URL", err)
	}
}

func TestPublicURLIsRequired(t *testing.T) {
	_, err := Load(env(map[string]string{"DATABASE_URL": testDatabaseURL}))
	if err == nil || !strings.Contains(err.Error(), "PUBLIC_URL") {
		t.Fatalf("Load() error = %v, want PUBLIC_URL", err)
	}
}

func TestPublicURLMustBeHTTP(t *testing.T) {
	base := map[string]string{"DATABASE_URL": testDatabaseURL}
	for _, raw := range []string{"localhost:3000", "ftp://example.com", "/tmp", "http:///missing-host"} {
		values := map[string]string{"DATABASE_URL": base["DATABASE_URL"], "PUBLIC_URL": raw}
		_, err := Load(env(values))
		if err == nil || !strings.Contains(err.Error(), "PUBLIC_URL") {
			t.Errorf("PUBLIC_URL %q error = %v", raw, err)
		}
	}
	cfg, err := Load(env(map[string]string{
		"DATABASE_URL": testDatabaseURL,
		"PUBLIC_URL":   "https://example.com/guanka",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicURL != "https://example.com/guanka" {
		t.Fatalf("PublicURL = %q", cfg.PublicURL)
	}
}

func TestDatabaseURLAcceptsWhatPgconnParses(t *testing.T) {
	secret := "s3cret-token"
	_, err := Load(env(map[string]string{
		"PUBLIC_URL":   "http://localhost:3000",
		"DATABASE_URL": "this is not a connection string " + secret,
	}))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("Load() error = %v", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error includes the connection string: %v", err)
	}

	for _, raw := range []string{
		testDatabaseURL,
		"host=localhost user=guanka dbname=guanka",
		"host=/var/run/postgresql dbname=guanka",
		"postgres:///guanka?host=/var/run/postgresql",
	} {
		if _, err := Load(env(map[string]string{"PUBLIC_URL": "http://localhost:3000", "DATABASE_URL": raw})); err != nil {
			t.Errorf("DATABASE_URL %q: %v", raw, err)
		}
	}
}

func TestWebDirMustExist(t *testing.T) {
	_, err := Load(env(map[string]string{
		"PUBLIC_URL":   "http://localhost:3000",
		"DATABASE_URL": testDatabaseURL,
		"WEB_DIR":      filepath.Join(t.TempDir(), "missing"),
	}))
	if err == nil || !strings.Contains(err.Error(), "WEB_DIR") {
		t.Fatalf("Load() error = %v", err)
	}

	file := filepath.Join(t.TempDir(), "file")
	if writeErr := os.WriteFile(file, []byte("x"), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	_, err = Load(env(map[string]string{
		"PUBLIC_URL":   "http://localhost:3000",
		"DATABASE_URL": testDatabaseURL,
		"WEB_DIR":      file,
	}))
	if err == nil || !strings.Contains(err.Error(), "WEB_DIR") {
		t.Fatalf("file WEB_DIR error = %v", err)
	}
}

func TestInvalidSettingsAreAllReported(t *testing.T) {
	_, err := Load(env(map[string]string{
		"PORT":         "70000",
		"LOG_LEVEL":    "loud",
		"PUBLIC_URL":   "not a url",
		"APP_SECRET":   "too-short",
		"DATABASE_URL": testDatabaseURL,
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
	dir := t.TempDir()
	cfg, err := Load(env(map[string]string{
		"PORT":         "8080",
		"LOG_LEVEL":    "debug",
		"PUBLIC_URL":   "http://localhost:3000",
		"APP_SECRET":   strings.Repeat("x", 32),
		"WEB_DIR":      dir,
		"DATABASE_URL": testDatabaseURL,
	}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != 8080 || cfg.LogLevel != slog.LevelDebug || cfg.WebDir != dir {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
