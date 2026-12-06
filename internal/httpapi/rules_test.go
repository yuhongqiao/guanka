package httpapi

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestClientIPWalksForwardedFor(t *testing.T) {
	deps := Deps{Config: config.Config{TrustedProxies: "10.0.0.1"}}
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	r.Header.Add("X-Forwarded-For", "6.6.6.6")
	r.Header.Add("X-Forwarded-For", "203.0.113.9")
	if got := deps.ClientIP(r); got != "203.0.113.9" {
		t.Fatalf("client ip = %q", got)
	}

	bad := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	bad.RemoteAddr = "10.0.0.1:5555"
	bad.Header.Set("X-Forwarded-For", "203.0.113.9, not-an-ip")
	if got := deps.ClientIP(bad); got != "10.0.0.1" {
		t.Fatalf("garbage client ip = %q", got)
	}

	peer := httptest.NewRequest(http.MethodPost, "/", nil)
	peer.RemoteAddr = "198.51.100.7:1"
	peer.Header.Set("X-Forwarded-For", "6.6.6.6")
	if got := deps.ClientIP(peer); got != "198.51.100.7" {
		t.Fatalf("untrusted peer = %q", got)
	}
}

func TestSessionCookieRefreshesAndDatabaseErrorsStay500(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(context.Background(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	h := New(Deps{Service: svc, Config: config.Config{PublicURL: "https://pm.example.com"}, Logger: logger})

	login := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"email":"ada@example.com","password":"correct-horse-1"}`))
	login.Header.Set("Content-Type", "application/json")
	login.RemoteAddr = "192.0.2.1:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, login)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Set-Cookie"), "Secure") || !strings.Contains(rec.Header().Get("Set-Cookie"), "SameSite=Lax") {
		t.Fatalf("login %d %s", rec.Code, rec.Header().Get("Set-Cookie"))
	}
	cookie := rec.Result().Cookies()[0]

	svc.SetNow(func() time.Time { return time.Now().Add(2 * time.Hour) })
	me := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	me.AddCookie(cookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, me)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Set-Cookie"), "guanka_session=") {
		t.Fatalf("refresh %d cookie %q", rec.Code, rec.Header().Get("Set-Cookie"))
	}

	pool.Close()
	me = httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	me.AddCookie(cookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, me)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "closed pool") {
		t.Fatalf("database down %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(logs.String(), "closed pool") && !strings.Contains(logs.String(), "error") {
		t.Fatalf("log = %s", logs.String())
	}
}

func TestJSONContentTypeAndHiddenValues(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	h := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	typed := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	typed.Header.Set("Content-Type", "application/json; charset=utf-8")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, typed)
	if rec.Code == http.StatusUnsupportedMediaType {
		t.Fatalf("charset was refused: %s", rec.Body.String())
	}
	patch := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	patch.Header.Set("Content-Type", "application/json-patch+json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, patch)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("patch type %d", rec.Code)
	}

	bad := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"email":"ada@example.com","password":12345}`))
	bad.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, bad)
	if rec.Code != http.StatusUnprocessableEntity || strings.Contains(rec.Body.String(), `"value"`) || strings.Contains(rec.Body.String(), "12345") {
		t.Fatalf("validation body = %d %s", rec.Code, rec.Body.String())
	}
}
