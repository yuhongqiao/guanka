package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestResetPasswordDropsTheOldSession(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	ctx := context.Background()
	if _, err := svc.BootstrapAdmin(ctx, "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	admin := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.70")

	rec := serve(handler, apiJSON(http.MethodPost, "/api/users", `{"email":"lin@example.com","name":"林夏","password":"correct-horse-1"}`, admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &created)
	old := loginCookie(t, handler, "lin@example.com", "correct-horse-1", "192.0.2.71")

	rec = serve(handler, apiJSON(http.MethodPatch, "/api/users/"+created.ID, `{"password":"correct-horse-2"}`, admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("reset %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, withCookie(httptest.NewRequest(http.MethodGet, "/api/auth/me", nil), old))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("old session %d %s", rec.Code, rec.Body.String())
	}
	loginCookie(t, handler, "lin@example.com", "correct-horse-2", "192.0.2.72")
}
