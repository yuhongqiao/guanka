package httpapi

import (
	"net/http"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestSprintHTTP(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	admin := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.60")

	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`, admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("project %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"首版","status":"open","dates":{}}`, admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("version %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/sprints", "", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous %d", rec.Code)
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/sprints", `{"version":"v1.0","name":"第一周","goal":"退货"}`, admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID     string `json:"id"`
		Code   string `json:"code"`
		Status string `json:"status"`
	}
	mustJSON(t, rec.Body.Bytes(), &created)
	if created.Code != "S1" || created.Status != "planning" {
		t.Fatalf("sprint = %+v", created)
	}
	rec = serve(handler, apiJSON(http.MethodPut, "/api/projects/shop/settings/methodology", `{"skippedPhases":["prototype"],"sprintDays":7,"digestEnabled":false,"digestAt":"09:00","reviewRemindDays":2}`, admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("methodology %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/sprints/"+created.ID+"/plan", "", admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("plan %d %s", rec.Code, rec.Body.String())
	}
}
