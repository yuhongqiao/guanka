package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestRequirementBacklogHTTP(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	cookie := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.60")

	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("project %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"首版","dates":{},"status":"open"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("version %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货","priority":"medium","version":"","pool":true,"docPath":"","ownerId":"","body":"正文","acceptance":"能退"}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"code":"REQ-001"`) {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/backlog", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version":""`) {
		t.Fatalf("backlog %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/requirements/REQ-001", `{"name":"","priority":"","version":"","pool":true,"docPath":"","ownerId":"","body":"新正文"}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"body":"新正文"`) {
		t.Fatalf("patch %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/move", `{"version":"v1.0","codes":["REQ-001"]}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version":"v1.0"`) {
		t.Fatalf("move %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements-export?version=v1.0", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "REQ-001") {
		t.Fatalf("export %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/batch-move", `{"version":"","codes":["REQ-001"]}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version":""`) {
		t.Fatalf("batch %d %s", rec.Code, rec.Body.String())
	}
}
