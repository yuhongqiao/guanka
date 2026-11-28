package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestLookupHTTP(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	ctx := context.Background()
	if _, err := svc.BootstrapAdmin(ctx, "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	login := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"email":"ada@example.com","password":"correct-horse-1"}`))
	login.Header.Set("Content-Type", "application/json")
	login.RemoteAddr = "192.0.2.20:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, login)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %d %s", rec.Code, rec.Body.String())
	}
	cookie := rec.Result().Cookies()[0]
	var logged struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &logged); err != nil {
		t.Fatal(err)
	}
	userID, err := uuid.Parse(logged.ID)
	if err != nil {
		t.Fatal(err)
	}
	actor := app.Human(userID, app.SourceWeb)
	if _, err := svc.CreateProject(ctx, actor, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, actor, "shop", app.VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, actor, "shop", app.RequirementInput{Version: "v1.0", Name: "退货"}); err != nil {
		t.Fatal(err)
	}

	ok := httptest.NewRequest(http.MethodGet, "/api/projects/shop/lookup?code=req-001", nil)
	ok.AddCookie(cookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, ok)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"kind":"requirement"`)) {
		t.Fatalf("lookup %d %s", rec.Code, rec.Body.String())
	}

	missing := httptest.NewRequest(http.MethodGet, "/api/projects/shop/lookup?code=BUG-9", nil)
	missing.AddCookie(cookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, missing)
	if rec.Code != http.StatusNotFound || decodeError(t, rec).Code != "NOT_FOUND" {
		t.Fatalf("missing %d %s", rec.Code, rec.Body.String())
	}

	blank := httptest.NewRequest(http.MethodGet, "/api/projects/shop/lookup?code=", nil)
	blank.AddCookie(cookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, blank)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank %d %s", rec.Code, rec.Body.String())
	}

	anon := httptest.NewRequest(http.MethodGet, "/api/projects/shop/lookup?code=REQ-001", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, anon)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anon %d", rec.Code)
	}
}
