package config

import (
	"strings"
	"testing"
)

func TestAdminAndProxiesAreNamed(t *testing.T) {
	base := map[string]string{
		"DATABASE_URL": testDatabaseURL,
		"PUBLIC_URL":   "http://localhost:3000",
	}
	cases := []struct {
		name string
		set  map[string]string
		want string
	}{
		{name: "password without email", set: map[string]string{"ADMIN_PASSWORD": "correct-horse-1"}, want: "ADMIN_EMAIL"},
		{name: "email without password", set: map[string]string{"ADMIN_EMAIL": "ada@example.com"}, want: "ADMIN_PASSWORD"},
		{name: "short password", set: map[string]string{"ADMIN_EMAIL": "ada@example.com", "ADMIN_PASSWORD": "1234567"}, want: "ADMIN_PASSWORD must be at least 8 characters"},
		{name: "bad proxy", set: map[string]string{"TRUSTED_PROXIES": "10.0.0.0/33"}, want: "TRUSTED_PROXIES"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			env := map[string]string{}
			for k, v := range base {
				env[k] = v
			}
			for k, v := range tt.set {
				env[k] = v
			}
			_, err := Load(func(key string) string { return env[key] })
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Load() error = %v, want %s", err, tt.want)
			}
		})
	}
}

func TestAdminPasswordOfEightCharactersLoads(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"DATABASE_URL":   testDatabaseURL,
		"PUBLIC_URL":     "http://localhost:3000",
		"ADMIN_EMAIL":    "ada@example.com",
		"ADMIN_PASSWORD": "12345678",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AdminEmail != "ada@example.com" || cfg.AdminPassword != "12345678" {
		t.Fatalf("admin = %s / %s", cfg.AdminEmail, cfg.AdminPassword)
	}
}
