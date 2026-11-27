// Package config loads the server's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
)

// Config holds every setting the server reads at startup.
type Config struct {
	Host      string
	Port      int
	LogLevel  slog.Level
	PublicURL string
	// DatabaseURL is the PostgreSQL the server migrates and then uses. Required.
	DatabaseURL string
	// AppSecret signs sessions and encrypts stored credentials; required from REQ-002/T1.
	AppSecret string
	// WebDir serves the web app from a folder on disk instead of the copy embedded in
	// the binary. Useful during development.
	WebDir string
}

// Load reads the configuration through getenv: os.Getenv in production, a map in tests.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Host:        envOr(getenv, "HOST", "0.0.0.0"),
		PublicURL:   envOr(getenv, "PUBLIC_URL", "http://localhost:3000"),
		DatabaseURL: strings.TrimSpace(getenv("DATABASE_URL")),
		AppSecret:   strings.TrimSpace(getenv("APP_SECRET")),
		WebDir:      strings.TrimSpace(getenv("WEB_DIR")),
	}

	var problems []error
	port, err := strconv.Atoi(envOr(getenv, "PORT", "3000"))
	if err != nil || port < 1 || port > 65535 {
		problems = append(problems, errors.New("PORT must be a number from 1 to 65535"))
	}
	cfg.Port = port

	if err := cfg.LogLevel.UnmarshalText([]byte(envOr(getenv, "LOG_LEVEL", "info"))); err != nil {
		problems = append(problems, errors.New("LOG_LEVEL must be debug, info, warn or error"))
	}
	if u, err := url.Parse(cfg.PublicURL); err != nil || u.Scheme == "" || u.Host == "" {
		problems = append(problems, errors.New("PUBLIC_URL must be an absolute URL"))
	}
	if err := checkDatabaseURL(cfg.DatabaseURL); err != nil {
		problems = append(problems, err)
	}
	if cfg.AppSecret != "" && len(cfg.AppSecret) < 32 {
		problems = append(problems, errors.New("APP_SECRET must be at least 32 characters"))
	}

	if len(problems) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(problems...))
	}
	return cfg, nil
}

func checkDatabaseURL(raw string) error {
	if raw == "" {
		return errors.New("DATABASE_URL is required")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
		return errors.New("DATABASE_URL must be a postgres URL")
	}
	return nil
}

func envOr(getenv func(string) string, key, fallback string) string {
	if v := strings.TrimSpace(getenv(key)); v != "" {
		return v
	}
	return fallback
}
