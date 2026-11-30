package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestDeskRejectsBadInputAndClosedProjects(t *testing.T) {
	handler, admin := deskAdmin(t)

	rec := serve(handler, apiJSON(http.MethodGet, "/api/my", "", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous desk %d", rec.Code)
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/portfolio", "", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous portfolio %d", rec.Code)
	}

	dept := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/departments", `{"name":"门店部"}`))
	created := callOK(t, handler, admin, http.MethodPost, "/api/projects", fmt.Sprintf(
		`{"code":"shop","name":"门店收银","summary":"虚构门店","departmentId":%q,"startsOn":"2026-01-01","endsOn":"2026-06-01"}`, dept))
	var project struct {
		Status         string   `json:"status"`
		Summary        string   `json:"summary"`
		DepartmentName string   `json:"departmentName"`
		StartsOn       string   `json:"startsOn"`
		Health         string   `json:"health"`
		HealthReasons  []string `json:"healthReasons"`
		AllowedActions []string `json:"allowedActions"`
	}
	mustJSON(t, created, &project)
	if project.Status != "active" || project.Summary != "虚构门店" || project.DepartmentName != "门店部" || project.StartsOn != "2026-01-01" || project.Health != "green" || len(project.HealthReasons) != 0 || !hasAction(project.AllowedActions, "edit") {
		t.Fatalf("created project %+v", project)
	}

	listed := callOK(t, handler, admin, http.MethodGet, "/api/projects", "")
	var page struct {
		AllowedActions []string `json:"allowedActions"`
		Items          []struct {
			Code   string `json:"code"`
			Health string `json:"health"`
		} `json:"items"`
	}
	mustJSON(t, listed, &page)
	if !hasAction(page.AllowedActions, "create") || !hasAction(page.AllowedActions, "overview") || page.Items[0].Health != "green" {
		t.Fatalf("list %+v", page)
	}

	expectStatus(t, handler, admin, http.MethodGet, "/api/projects?status=later", "", http.StatusUnprocessableEntity)
	expectStatus(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"bad","name":"坏","startsOn":"2026-06-01","endsOn":"2026-01-01"}`, http.StatusUnprocessableEntity)
	expectStatus(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"bad","name":"坏","departmentId":"00000000-0000-0000-0000-000000000099"}`, http.StatusUnprocessableEntity)
	expectStatus(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{}`, http.StatusUnprocessableEntity)
	expectStatus(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"name":""}`, http.StatusUnprocessableEntity)
	expectStatus(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"later"}`, http.StatusUnprocessableEntity)
	expectStatus(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"startsOn":"2026-12-01","endsOn":"2026-01-01"}`, http.StatusUnprocessableEntity)
	expectStatus(t, handler, admin, http.MethodGet, "/api/my?kind=later", "", http.StatusUnprocessableEntity)
	expectStatus(t, handler, admin, http.MethodGet, "/api/my?sprint=later", "", http.StatusUnprocessableEntity)
	expectStatus(t, handler, admin, http.MethodGet, "/api/portfolio?sort=later", "", http.StatusUnprocessableEntity)
	expectStatus(t, handler, admin, http.MethodGet, "/api/portfolio?health=later", "", http.StatusUnprocessableEntity)
	expectStatus(t, handler, admin, http.MethodGet, "/api/portfolio?limit=9999", "", http.StatusUnprocessableEntity)

	dev := account(t, handler, admin, "zhou@example.com", "周宁", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"zhou@example.com","role":"developer"}`)
	expectCode(t, handler, dev, http.MethodPatch, "/api/projects/shop", `{"status":"paused"}`, http.StatusForbidden, "FORBIDDEN")

	boss := account(t, handler, admin, "guan@example.com", "管事", "manager")
	expectCode(t, handler, boss, http.MethodPatch, "/api/projects/shop", `{"name":"改名"}`, http.StatusForbidden, "FORBIDDEN")
	bossList := callOK(t, handler, boss, http.MethodGet, "/api/projects", "")
	var seen struct {
		Items []struct {
			Code        string `json:"code"`
			MyTodoCount int    `json:"myTodoCount"`
		} `json:"items"`
	}
	mustJSON(t, bossList, &seen)
	if len(seen.Items) != 1 || seen.Items[0].Code != "shop" || seen.Items[0].MyTodoCount != 0 {
		t.Fatalf("manager sees %+v", seen.Items)
	}

	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"paused"}`)
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"暂停后","version":"v1.0"}`, http.StatusConflict, "PROJECT_NOT_ACTIVE")
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"closed"}`, http.StatusConflict, "PROJECT_NOT_ACTIVE")
	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"active","summary":"重新开工"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"恢复后","version":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"closed"}`)
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"关闭后","version":"v1.0"}`, http.StatusConflict, "PROJECT_NOT_ACTIVE")

	paused := callOK(t, handler, admin, http.MethodGet, "/api/projects?status=closed", "")
	var closed struct {
		Items []struct {
			Code   string `json:"code"`
			Health string `json:"health"`
		} `json:"items"`
	}
	mustJSON(t, paused, &closed)
	if len(closed.Items) != 1 || closed.Items[0].Code != "shop" || closed.Items[0].Health != "" {
		t.Fatalf("closed list %+v", closed.Items)
	}
}

func deskAdmin(t *testing.T) (http.Handler, *http.Cookie) {
	t.Helper()
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	return handler, loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.81")
}

func account(t *testing.T, handler http.Handler, admin *http.Cookie, email, name, role string) *http.Cookie {
	t.Helper()
	callOK(t, handler, admin, http.MethodPost, "/api/users", fmt.Sprintf(
		`{"email":%q,"name":%q,"password":"correct-horse-2","globalRole":%q}`, email, name, role))
	cookie := loginCookie(t, handler, email, "correct-horse-2", "192.0.2.82")
	rec := serve(handler, apiJSON(http.MethodPost, "/api/me/password", `{"oldPassword":"correct-horse-2","password":"correct-horse-3"}`, cookie))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("password %s %d %s", email, rec.Code, rec.Body.String())
	}
	return cookie
}

func callOK(t *testing.T, handler http.Handler, cookie *http.Cookie, method, path, body string) []byte {
	t.Helper()
	rec := serve(handler, apiJSON(method, path, body, cookie))
	if rec.Code != http.StatusOK && rec.Code != http.StatusNoContent {
		t.Fatalf("%s %s %d %s", method, path, rec.Code, rec.Body.String())
	}
	return rec.Body.Bytes()
}

func expectStatus(t *testing.T, handler http.Handler, cookie *http.Cookie, method, path, body string, status int) {
	t.Helper()
	rec := serve(handler, apiJSON(method, path, body, cookie))
	if rec.Code != status {
		t.Fatalf("%s %s %d %s, want %d", method, path, rec.Code, rec.Body.String(), status)
	}
}

func expectCode(t *testing.T, handler http.Handler, cookie *http.Cookie, method, path, body string, status int, code string) {
	t.Helper()
	rec := serve(handler, apiJSON(method, path, body, cookie))
	if rec.Code != status || decodeError(t, rec).Code != code {
		t.Fatalf("%s %s %d %s, want %d %s", method, path, rec.Code, rec.Body.String(), status, code)
	}
}

func decodeID(t *testing.T, raw []byte) string {
	t.Helper()
	var body struct {
		ID string `json:"id"`
	}
	mustJSON(t, raw, &body)
	if body.ID == "" {
		t.Fatalf("missing id in %s", raw)
	}
	return body.ID
}

func hasAction(actions []string, want string) bool {
	for _, action := range actions {
		if action == want {
			return true
		}
	}
	return false
}

func TestDeskJSONShape(t *testing.T) {
	handler, admin := deskAdmin(t)
	raw := callOK(t, handler, admin, http.MethodGet, "/api/my", "")
	var desk struct {
		Counts struct {
			Tasks int `json:"tasks"`
		} `json:"counts"`
		Groups   []any `json:"groups"`
		Projects []any `json:"projects"`
		Activity []any `json:"activity"`
	}
	if err := json.Unmarshal(raw, &desk); err != nil {
		t.Fatal(err)
	}
	if desk.Groups == nil || desk.Projects == nil || desk.Activity == nil {
		t.Fatalf("null lists: %s", raw)
	}
}
