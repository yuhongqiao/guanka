package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestLoginCookieAndCurrentUser(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(context.Background(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000", AllowSignup: true}})

	noType := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"email":"ada@example.com","password":"correct-horse-1"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, noType)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("missing content type status = %d body = %s", rec.Code, rec.Body.String())
	}

	login := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"email":"ada@example.com","password":"nope-nope-nope"}`))
	login.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, login)
	if rec.Code != http.StatusUnauthorized || decodeError(t, rec).Code != "INVALID_CREDENTIALS" {
		t.Fatalf("bad password status = %d body = %s", rec.Code, rec.Body.String())
	}

	login = httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"email":"ada@example.com","password":"correct-horse-1"}`))
	login.Header.Set("Content-Type", "application/json")
	login.RemoteAddr = "192.0.2.10:1234"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, login)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d body = %s", rec.Code, rec.Body.String())
	}
	cookie := rec.Result().Cookies()
	if len(cookie) != 1 || cookie[0].Name != "guanka_session" || !cookie[0].HttpOnly || cookie[0].Secure || cookie[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie = %+v", cookie)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("cors = %q", rec.Header().Get("Access-Control-Allow-Origin"))
	}
	var user app.User
	if err := json.Unmarshal(rec.Body.Bytes(), &user); err != nil {
		t.Fatal(err)
	}
	if user.Email != "ada@example.com" || !user.IsAdmin {
		t.Fatalf("user = %+v", user)
	}

	me := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, me)
	if rec.Code != http.StatusUnauthorized || decodeError(t, rec).Code != "UNAUTHENTICATED" {
		t.Fatalf("anonymous me status = %d body = %s", rec.Code, rec.Body.String())
	}

	me = httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	me.AddCookie(cookie[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, me)
	if rec.Code != http.StatusOK {
		t.Fatalf("me status = %d body = %s", rec.Code, rec.Body.String())
	}

	register := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewBufferString(`{"name":"林夏","email":"lin@example.com","password":"correct-horse-9"}`))
	register.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, register)
	if rec.Code != http.StatusOK {
		t.Fatalf("register status = %d body = %s", rec.Code, rec.Body.String())
	}
	registered := rec.Result().Cookies()
	if len(registered) != 1 || registered[0].Name != "guanka_session" {
		t.Fatalf("register cookie = %+v", registered)
	}
	var created app.User
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.IsAdmin || created.MustChangePassword || created.Email != "lin@example.com" {
		t.Fatalf("registered = %+v", created)
	}
	again := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewBufferString(`{"name":"林夏","email":"lin@example.com","password":"correct-horse-9"}`))
	again.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, again)
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "ALREADY_EXISTS" {
		t.Fatalf("duplicate status = %d body = %s", rec.Code, rec.Body.String())
	}

	logout := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	logout.Header.Set("Content-Type", "application/json")
	logout.AddCookie(cookie[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, logout)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestSignupStaysClosedUnlessEnabled(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(context.Background(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	closed := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})

	options := httptest.NewRequest(http.MethodGet, "/api/auth/options", nil)
	rec := httptest.NewRecorder()
	closed.ServeHTTP(rec, options)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"allowSignup":false`)) {
		t.Fatalf("options %d %s", rec.Code, rec.Body.String())
	}

	register := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewBufferString(`{"name":"林夏","email":"lin@example.com","password":"correct-horse-9"}`))
	register.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	closed.ServeHTTP(rec, register)
	if rec.Code != http.StatusForbidden || decodeError(t, rec).Code != "FORBIDDEN" {
		t.Fatalf("closed register %d %s", rec.Code, rec.Body.String())
	}

	open := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000", AllowSignup: true}})
	rec = httptest.NewRecorder()
	open.ServeHTTP(rec, options)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"allowSignup":true`)) {
		t.Fatalf("open options %d %s", rec.Code, rec.Body.String())
	}
}
