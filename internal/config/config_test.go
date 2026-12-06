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
	if cfg.PrototypeURL != "" || cfg.PrototypeListen != "" {
		t.Fatalf("PrototypeURL = %q listen = %q", cfg.PrototypeURL, cfg.PrototypeListen)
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

func TestPrototypeListen(t *testing.T) {
	base := func(extra map[string]string) func(string) string {
		values := map[string]string{
			"DATABASE_URL": testDatabaseURL,
			"PUBLIC_URL":   "http://localhost:3000",
		}
		for key, value := range extra {
			values[key] = value
		}
		return env(values)
	}
	ok, err := Load(base(map[string]string{
		"PROTOTYPE_URL":    "https://preview.guanka.example.com",
		"PROTOTYPE_LISTEN": "127.0.0.1:3001",
	}))
	if err != nil || ok.PrototypeURL != "https://preview.guanka.example.com" || ok.PrototypeListen != "127.0.0.1:3001" {
		t.Fatalf("https behind a proxy: %v url=%q listen=%q", err, ok.PrototypeURL, ok.PrototypeListen)
	}
	ok, err = Load(base(map[string]string{
		"HOST":             "::1",
		"PORT":             "3000",
		"PROTOTYPE_URL":    "https://preview.guanka.example.com",
		"PROTOTYPE_LISTEN": "[::1]:3001",
	}))
	if err != nil || ok.PrototypeListen != "[::1]:3001" {
		t.Fatalf("ipv6 listen: %v %q", err, ok.PrototypeListen)
	}
	// A name and a numeric address are not the same. Nothing here looks them up.
	if _, err := Load(base(map[string]string{
		"HOST":             "127.0.0.1",
		"PORT":             "3000",
		"PROTOTYPE_URL":    "http://localhost:3999",
		"PROTOTYPE_LISTEN": "localhost:3000",
	})); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"listen without a url", map[string]string{"PROTOTYPE_LISTEN": "127.0.0.1:3001"}, "PROTOTYPE_URL is required when PROTOTYPE_LISTEN is set"},
		{"listen is not host:port", map[string]string{"PROTOTYPE_URL": "https://preview.guanka.example.com", "PROTOTYPE_LISTEN": "3001"}, "PROTOTYPE_LISTEN must be host:port with a port from 1 to 65535"},
		{"listen port is zero", map[string]string{"PROTOTYPE_URL": "https://preview.guanka.example.com", "PROTOTYPE_LISTEN": "127.0.0.1:0"}, "PROTOTYPE_LISTEN must be host:port with a port from 1 to 65535"},
		{"listen host is empty", map[string]string{"PROTOTYPE_URL": "https://preview.guanka.example.com", "PROTOTYPE_LISTEN": ":3001"}, "PROTOTYPE_LISTEN must be host:port with a port from 1 to 65535"},
		{"listen port is too high", map[string]string{"PROTOTYPE_URL": "https://preview.guanka.example.com", "PROTOTYPE_LISTEN": "127.0.0.1:65536"}, "PROTOTYPE_LISTEN must be host:port with a port from 1 to 65535"},
		{"url has no port", map[string]string{"PROTOTYPE_URL": "https://preview.guanka.example.com"}, "PROTOTYPE_URL must include a port when PROTOTYPE_LISTEN is not set"},
		{"same address as the main server", map[string]string{"PROTOTYPE_URL": "https://preview.guanka.example.com", "PROTOTYPE_LISTEN": "0.0.0.0:3000"}, "PROTOTYPE_LISTEN must not be the same address as HOST:PORT"},
		{"ipv6 same address", map[string]string{"HOST": "::1", "PORT": "3001", "PROTOTYPE_URL": "https://preview.guanka.example.com", "PROTOTYPE_LISTEN": "[::1]:3001"}, "PROTOTYPE_LISTEN must not be the same address as HOST:PORT"},
		{"bracketed host matches", map[string]string{"HOST": "[::1]", "PORT": "3001", "PROTOTYPE_URL": "https://preview.guanka.example.com", "PROTOTYPE_LISTEN": "[::1]:3001"}, "PROTOTYPE_LISTEN must not be the same address as HOST:PORT"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(base(tt.env))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}

	_, err = Load(base(map[string]string{"PROTOTYPE_LISTEN": "nope"}))
	if err == nil || !strings.Contains(err.Error(), "PROTOTYPE_URL is required when PROTOTYPE_LISTEN is set") || !strings.Contains(err.Error(), "PROTOTYPE_LISTEN must be host:port with a port from 1 to 65535") {
		t.Fatal(err)
	}
	_, err = Load(base(map[string]string{
		"PROTOTYPE_URL":    "http://localhost:3000",
		"PROTOTYPE_LISTEN": "127.0.0.1:3001",
	}))
	if err == nil || !strings.Contains(err.Error(), "PROTOTYPE_URL must use a different origin than PUBLIC_URL") {
		t.Fatal(err)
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
