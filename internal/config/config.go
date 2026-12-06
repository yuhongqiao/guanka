// Package config loads the server's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
)

// Config holds every setting the server reads at startup.
type Config struct {
	// Host is the listen address. It defaults to 0.0.0.0 so a machine on the LAN can
	// open the app; set 127.0.0.1 when a reverse proxy on this machine terminates TLS.
	Host string
	// Port is the listen port. It defaults to 3000.
	Port int
	// LogLevel is the slog level. It defaults to info.
	LogLevel slog.Level
	// PublicURL is the absolute http or https URL users open. Required; there is no default.
	PublicURL string
	// PrototypeURL is an optional separate origin that serves HTML prototypes.
	// Empty means prototypes can be downloaded but not previewed. It must not
	// share an origin with PublicURL. It is the address browsers open. When
	// PrototypeListen is set it may be a portless https URL.
	PrototypeURL string
	// PrototypeListen is an optional host:port the preview server binds.
	// Empty means it listens on the host and port of PrototypeURL.
	PrototypeListen string
	// DatabaseURL is the PostgreSQL the server migrates and then uses. Required.
	// Any string pgconn.ParseConfig accepts is valid, including a Unix socket and
	// keyword/value form.
	DatabaseURL string
	// AppSecret encrypts stored credentials. Required, at least 32 characters.
	// Sessions themselves are random tokens stored as SHA-256.
	AppSecret string
	// DataDir is where uploaded files are stored, one copy per SHA-256. Default ./data.
	DataDir string
	// MaxUploadMB is the largest single upload. Default 20.
	MaxUploadMB int
	// AdminEmail and AdminPassword create the first administrator when the database
	// has no users. Set both, or neither. Neither means the process generates
	// admin@guanka.local and logs the password once. The password is not trimmed.
	AdminEmail    string
	AdminPassword string
	// TrustedProxies is a comma-separated list of IPs and CIDRs that may set
	// X-Forwarded-For. Empty means the peer address is the client.
	TrustedProxies string
	// WebDir serves the web app from a folder on disk instead of the copy embedded in
	// the binary. Useful during development. When set, it must be an existing directory.
	WebDir string
	// AllowSignup opens self-service registration. It is off unless ALLOW_SIGNUP=true.
	AllowSignup bool
}

// Load reads the configuration through getenv: os.Getenv in production, a map in tests.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Host:            envOr(getenv, "HOST", "0.0.0.0"),
		PublicURL:       strings.TrimSpace(getenv("PUBLIC_URL")),
		PrototypeURL:    strings.TrimSpace(getenv("PROTOTYPE_URL")),
		PrototypeListen: strings.TrimSpace(getenv("PROTOTYPE_LISTEN")),
		DatabaseURL:     strings.TrimSpace(getenv("DATABASE_URL")),
		AppSecret:       strings.TrimSpace(getenv("APP_SECRET")),
		DataDir:         envOr(getenv, "DATA_DIR", "./data"),
		WebDir:          strings.TrimSpace(getenv("WEB_DIR")),
		AdminEmail:      strings.TrimSpace(getenv("ADMIN_EMAIL")),
		AdminPassword:   getenv("ADMIN_PASSWORD"),
		TrustedProxies:  getenv("TRUSTED_PROXIES"),
		AllowSignup:     strings.EqualFold(strings.TrimSpace(getenv("ALLOW_SIGNUP")), "true"),
	}

	var problems []error
	port, err := strconv.Atoi(envOr(getenv, "PORT", "3000"))
	if err != nil || port < 1 || port > 65535 {
		problems = append(problems, errors.New("PORT must be a number from 1 to 65535"))
	}
	cfg.Port = port
	upload, err := strconv.Atoi(envOr(getenv, "MAX_UPLOAD_MB", "20"))
	if err != nil || upload < 1 || upload > 1024 {
		problems = append(problems, errors.New("MAX_UPLOAD_MB must be a number from 1 to 1024"))
	}
	cfg.MaxUploadMB = upload

	if err := cfg.LogLevel.UnmarshalText([]byte(envOr(getenv, "LOG_LEVEL", "info"))); err != nil {
		problems = append(problems, errors.New("LOG_LEVEL must be debug, info, warn or error"))
	}
	if err := checkPublicURL(cfg.PublicURL); err != nil {
		problems = append(problems, err)
	}
	problems = append(problems, checkPrototype(cfg)...)
	if err := checkDatabaseURL(cfg.DatabaseURL); err != nil {
		problems = append(problems, err)
	}
	if err := checkWebDir(cfg.WebDir); err != nil {
		problems = append(problems, err)
	}
	if utf8.RuneCountInString(cfg.AppSecret) < 32 {
		problems = append(problems, errors.New("APP_SECRET is required and must be at least 32 characters"))
	}
	if err := checkAdmin(cfg.AdminEmail, cfg.AdminPassword); err != nil {
		problems = append(problems, err)
	}
	if err := checkProxies(cfg.TrustedProxies); err != nil {
		problems = append(problems, err)
	}

	if len(problems) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(problems...))
	}
	return cfg, nil
}

func checkPublicURL(raw string) error {
	if raw == "" {
		return errors.New("PUBLIC_URL is required")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("PUBLIC_URL must be an absolute http or https URL")
	}
	return nil
}

func checkPrototype(cfg Config) []error {
	var problems []error
	raw := cfg.PrototypeURL
	listen := cfg.PrototypeListen
	if listen != "" && raw == "" {
		problems = append(problems, errors.New("PROTOTYPE_URL is required when PROTOTYPE_LISTEN is set"))
	}
	var parsed *url.URL
	if raw != "" {
		candidate, err := url.Parse(raw)
		if err != nil || candidate.Host == "" || (candidate.Scheme != "http" && candidate.Scheme != "https") {
			problems = append(problems, errors.New("PROTOTYPE_URL must be an absolute http or https URL"))
		} else {
			parsed = candidate
			public, err := url.Parse(cfg.PublicURL)
			if err == nil && public.Host != "" && strings.EqualFold(candidate.Scheme, public.Scheme) && strings.EqualFold(candidate.Host, public.Host) {
				problems = append(problems, errors.New("PROTOTYPE_URL must use a different origin than PUBLIC_URL"))
			}
		}
	}
	if listen != "" {
		host, port, ok := splitListen(listen)
		if !ok {
			problems = append(problems, errors.New("PROTOTYPE_LISTEN must be host:port with a port from 1 to 65535"))
		} else if strings.EqualFold(host, strings.Trim(cfg.Host, "[]")) && port == cfg.Port {
			problems = append(problems, errors.New("PROTOTYPE_LISTEN must not be the same address as HOST:PORT"))
		}
	} else if parsed != nil && parsed.Port() == "" {
		problems = append(problems, errors.New("PROTOTYPE_URL must include a port when PROTOTYPE_LISTEN is not set"))
	}
	return problems
}

// splitListen accepts host:port, including [ipv6]:port. The host must not be
// empty and the port must be 1..65535. It does not resolve names.
func splitListen(raw string) (string, int, bool) {
	host, portText, err := net.SplitHostPort(raw)
	if err != nil || host == "" {
		return "", 0, false
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, false
	}
	return host, port, true
}

func checkDatabaseURL(raw string) error {
	if raw == "" {
		return errors.New("DATABASE_URL is required")
	}
	// ParseConfig accepts URLs, keyword/value strings, and Unix sockets. Its own
	// error quotes the string, so the message here stays generic.
	if _, err := pgconn.ParseConfig(raw); err != nil {
		return errors.New("DATABASE_URL is not a valid PostgreSQL connection string")
	}
	return nil
}

func checkWebDir(dir string) error {
	if dir == "" {
		return nil
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return errors.New("WEB_DIR must be an existing directory")
	}
	return nil
}

func checkAdmin(email, password string) error {
	if email == "" && password == "" {
		return nil
	}
	if email == "" {
		return errors.New("ADMIN_EMAIL is required when ADMIN_PASSWORD is set")
	}
	if password == "" {
		return errors.New("ADMIN_PASSWORD is required when ADMIN_EMAIL is set")
	}
	if !strings.Contains(email, "@") || strings.HasPrefix(email, "@") || strings.HasSuffix(email, "@") {
		return errors.New("ADMIN_EMAIL must be an email address")
	}
	if utf8.RuneCountInString(password) < 12 {
		return errors.New("ADMIN_PASSWORD must be at least 12 characters")
	}
	return nil
}

func checkProxies(raw string) error {
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "/") {
			if _, err := netip.ParsePrefix(part); err != nil {
				return errors.New("TRUSTED_PROXIES has an entry that is not an IP or CIDR")
			}
			continue
		}
		if _, err := netip.ParseAddr(part); err != nil {
			return errors.New("TRUSTED_PROXIES has an entry that is not an IP or CIDR")
		}
	}
	return nil
}

func envOr(getenv func(string) string, key, fallback string) string {
	if v := strings.TrimSpace(getenv(key)); v != "" {
		return v
	}
	return fallback
}
