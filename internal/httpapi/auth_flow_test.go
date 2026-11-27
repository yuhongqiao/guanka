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
	if err := svc.BootstrapAdmin(context.Background(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})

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
	if len(cookie) != 1 || cookie[0].Name != "guanka_session" || !cookie[0].HttpOnly || cookie[0].Secure {
		t.Fatalf("cookie = %+v", cookie)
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

	logout := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	logout.Header.Set("Content-Type", "application/json")
	logout.AddCookie(cookie[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, logout)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d body = %s", rec.Code, rec.Body.String())
	}
}
