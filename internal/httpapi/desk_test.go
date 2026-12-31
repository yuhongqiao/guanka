package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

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

	expectCode(t, handler, admin, http.MethodDelete, "/api/departments/"+dept, "{}", http.StatusConflict, "DEPARTMENT_IN_USE")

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
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"name":"暂停中改名"}`, http.StatusConflict, "PROJECT_NOT_ACTIVE")
	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"closed"}`)
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"关闭后仍不能写","version":"v1.0"}`, http.StatusConflict, "PROJECT_NOT_ACTIVE")
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"paused"}`, http.StatusConflict, "PROJECT_NOT_ACTIVE")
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

// TestHealthFollowsLinkedDependency is the case a long wait on a bank or a vendor
// should not paint the overview red until the agreed date has passed.
func TestHealthFollowsLinkedDependency(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	now := time.Now()
	svc.SetNow(func() time.Time { return now })
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	admin := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.83")

	svc.SetNow(func() time.Time { return now.AddDate(0, 0, -5) })
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"银行卡收款","version":"v1.0"}`)
	later := now.AddDate(0, 0, 30).Format("2006-01-02")
	soon := now.AddDate(0, 0, 2).Format("2006-01-02")
	created := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/dependencies", fmt.Sprintf(
		`{"name":"收款接口","party":"北境银行","kind":"payment","agreedOn":%q}`, later)))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/dependencies", fmt.Sprintf(
		`{"name":"读卡器","party":"北境设备","kind":"hardware","agreedOn":%q}`, soon))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/blockers", fmt.Sprintf(
		`{"summary":"等银行测试账号","waitingOn":"北境银行","requirements":["REQ-001"],"dependencyId":%q}`, created))

	svc.SetNow(func() time.Time { return now })
	level, reasons := projectHealth(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop", ""))
	if level != "yellow" || !hasReason(reasons, "waiting_dependency") || !hasReason(reasons, "dependency_due_soon") || hasReason(reasons, "blocker_stale") {
		t.Fatalf("while the dependency is on time: %s %v", level, reasons)
	}
	if boardLevel, boardReasons := portfolioHealth(t, callOK(t, handler, admin, http.MethodGet, "/api/portfolio", "")); boardLevel != level || !sameReasons(boardReasons, reasons) {
		t.Fatalf("portfolio %s %v, project %s %v", boardLevel, boardReasons, level, reasons)
	}
	if myLevel, myReasons := myHealth(t, callOK(t, handler, admin, http.MethodGet, "/api/my", "")); myLevel != level || !sameReasons(myReasons, reasons) {
		t.Fatalf("workbench %s %v, project %s %v", myLevel, myReasons, level, reasons)
	}

	past := now.AddDate(0, 0, -10).Format("2006-01-02")
	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/dependencies/"+created, fmt.Sprintf(
		`{"agreedOn":%q,"rowVersion":1}`, past))
	level, reasons = projectHealth(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop", ""))
	if level != "red" || !hasReason(reasons, "dependency_overdue") || !hasReason(reasons, "blocker_stale") || hasReason(reasons, "waiting_dependency") || hasReason(reasons, "dependency_due_soon") {
		t.Fatalf("after the agreed date: %s %v", level, reasons)
	}
	if boardLevel, boardReasons := portfolioHealth(t, callOK(t, handler, admin, http.MethodGet, "/api/portfolio", "")); boardLevel != "red" || !hasReason(boardReasons, "dependency_overdue") || !hasReason(boardReasons, "blocker_stale") {
		t.Fatalf("portfolio after the agreed date: %s %v", boardLevel, boardReasons)
	}
}

func projectHealth(t *testing.T, raw []byte) (string, []string) {
	t.Helper()
	var body struct {
		Health        string   `json:"health"`
		HealthReasons []string `json:"healthReasons"`
	}
	mustJSON(t, raw, &body)
	return body.Health, body.HealthReasons
}

func portfolioHealth(t *testing.T, raw []byte) (string, []string) {
	t.Helper()
	var body struct {
		Items []struct {
			Code          string   `json:"code"`
			Health        string   `json:"health"`
			HealthReasons []string `json:"healthReasons"`
		} `json:"items"`
	}
	mustJSON(t, raw, &body)
	for _, item := range body.Items {
		if item.Code == "shop" {
			return item.Health, item.HealthReasons
		}
	}
	t.Fatalf("portfolio has no shop: %s", raw)
	return "", nil
}

func myHealth(t *testing.T, raw []byte) (string, []string) {
	t.Helper()
	var body struct {
		Projects []struct {
			Code          string   `json:"code"`
			Health        string   `json:"health"`
			HealthReasons []string `json:"healthReasons"`
		} `json:"projects"`
	}
	mustJSON(t, raw, &body)
	for _, item := range body.Projects {
		if item.Code == "shop" {
			return item.Health, item.HealthReasons
		}
	}
	t.Fatalf("workbench has no shop: %s", raw)
	return "", nil
}

func hasReason(reasons []string, want string) bool {
	for _, reason := range reasons {
		if reason == want {
			return true
		}
	}
	return false
}

func sameReasons(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
