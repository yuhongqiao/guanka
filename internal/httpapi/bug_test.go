package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/domain"
	"guanka/internal/store/storetest"
)

func TestBugHTTP(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	cookie := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.81")
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("project %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/bugs", `{"title":"打不开","steps":"见 <script>alert(1)</script>","severity":2,"priority":1,"kind":"code"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("report %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Code      string `json:"code"`
		Steps     string `json:"steps"`
		StepsHTML string `json:"stepsHtml"`
		Version   int    `json:"rowVersion"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Code != "BUG-1" {
		t.Fatalf("created %s", rec.Body.String())
	}
	if strings.Contains(strings.ToLower(created.StepsHTML), "<script") || !strings.Contains(created.Steps, "<script>") {
		t.Fatalf("html %s", created.StepsHTML)
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/bugs?search=打不开", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "BUG-1") {
		t.Fatalf("list %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"steps"`) {
		t.Fatal("normal list should not include the body")
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/bugs?ledger=true&search=ALERT", "", cookie))
	var ledger app.Page[app.Bug]
	if err := json.Unmarshal(rec.Body.Bytes(), &ledger); err != nil || rec.Code != http.StatusOK || ledger.Total != 1 || len(ledger.Items) != 1 || ledger.Items[0].Steps != created.Steps || ledger.Items[0].StepsHTML != "" {
		t.Fatalf("ledger %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/bugs-export", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "BUG-1") {
		t.Fatalf("export %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/bugs/BUG-1", `{"title":"改了","steps":"","severity":2,"priority":1,"kind":"code","rowVersion":9}`, cookie))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "CONFLICT") {
		t.Fatalf("conflict %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/bugs/BUG-1/resolve", `{"resolution":"fixed","rowVersion":1}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve %d %s", rec.Code, rec.Body.String())
	}
}

func TestBugReleases(t *testing.T) {
	h, user := shopHandler(t, "192.0.2.83")
	const project = "/api/projects/shop"
	const ledger = project + "/bugs"
	const releases = project + "/deployments"
	const first = ledger + "/BUG-1"
	post := func(path, body string) []byte {
		t.Helper()
		return callOK(t, h, user, "POST", path, body)
	}
	qa := decodeID(t, post(project+"/environments", `{"name":"QA","purpose":"test"}`))
	prod := decodeID(t, post(project+"/environments", `{"name":"Live","purpose":"production"}`))
	post(ledger, `{"title":"显示异常"}`)
	post(ledger, `{"title":"重复打印"}`)
	post(first+"/resolve", `{"resolution":"fixed","rowVersion":1}`)
	count := func(filter string, want int) {
		t.Helper()
		var page app.Page[app.Bug]
		mustJSON(t, callOK(t, h, user, "GET", ledger+"?release="+filter+"&limit=1", ""), &page)
		if page.Total != want {
			t.Fatalf("%s got %d want %d", filter, page.Total, want)
		}
	}
	record := func(env, result, bugs string) string {
		return fmt.Sprintf(`{"environmentId":%q,"result":%q,"bugs":[%s]}`, env, result, bugs)
	}
	count("waiting", 1)
	count("unpublished", 2)
	expectStatus(t, h, user, "GET", ledger+"?release=invalid", "", 422)
	expectStatus(t, h, user, "GET", ledger+"?releaseEnvironment=no", "", 422)
	both := `{"code":"BUG-1","rowVersion":2},{"code":"BUG-2","rowVersion":1}`
	expectStatus(t, h, user, "POST", releases, record(qa, "success", both), 409)
	count("published", 0)
	post(ledger+"/BUG-2/resolve", `{"resolution":"fixed","rowVersion":1}`)
	batch := record(qa, "success", strings.Replace(both, `"rowVersion":1`, `"rowVersion":2`, 1))
	post(releases, batch)
	expectStatus(t, h, user, "POST", releases, batch, 409)
	count("verifiable&resolver=me", 2)
	count("waiting&releaseEnvironment="+prod, 2)
	expectStatus(t, h, user, "POST", releases, record(prod, "rolled_back", `{"code":"BUG-1","rowVersion":3}`), 422)
	release := func(env, result string, v int) {
		post(releases, record(env, result, fmt.Sprintf(`{"code":"BUG-1","rowVersion":%d}`, v)))
	}
	release(prod, "failed", 3)
	count("published&releaseEnvironment="+prod, 0)
	post(first+"/close", `{"rowVersion":4}`)
	count("preproduction", 1)
	release(prod, "success", 5)
	count("preproduction", 0)
	release(qa, "rolled_back", 6)
	expectStatus(t, h, user, "POST", releases, record(qa, "rolled_back", `{"code":"BUG-1","rowVersion":7},{"code":"BUG-2","rowVersion":3}`), 422)
	count("published&releaseEnvironment="+qa, 1)
	count("published&releaseEnvironment="+prod, 1)
	post(first+"/reactivate", `{"reason":"仍有问题","rowVersion":7}`)
	post(first+"/resolve", `{"resolution":"fixed","rowVersion":8}`)
	count("waiting", 1)
	var b app.Bug
	mustJSON(t, callOK(t, h, user, "GET", first, ""), &b)
	if len(b.ReleaseHistory) != 4 || b.ReleaseStatus != "unpublished" || len(b.ReleaseEnvironments) != 0 {
		t.Fatal(b)
	}
	post(ledger, `{"title":"按设计显示"}`)
	post(ledger+"/BUG-3/resolve", `{"resolution":"by_design","rowVersion":1}`)
	count("unnecessary", 1)
	count("unpublished", 1)
}

func TestBugTrashHTTP(t *testing.T) {
	handler, cookie := shopHandler(t, "192.0.2.82")
	const base = "/api/projects/shop/bugs"
	const path = base + "/BUG-1"
	if rec := serve(handler, apiJSON(http.MethodPost, base, `{"title":"重复提交"}`, cookie)); rec.Code != http.StatusOK {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	for _, tc := range []struct {
		method, url, body string
		status            int
	}{
		{"DELETE", path, "{}", 422},
		{"DELETE", path + "?rowVersion=2", "{}", 409},
		{"POST", path + "/restore", `{"rowVersion":1}`, 409},
		{"DELETE", path + "?rowVersion=1", "{}", 204},
		{"GET", path, "", 404},
		{"POST", path + "/restore", `{"rowVersion":0}`, 422},
		{"POST", path + "/restore", `{"rowVersion":1}`, 409},
		{"POST", path + "/restore", `{"rowVersion":2}`, 204},
		{"GET", path, "", 200},
	} {
		if tc.status == http.StatusNoContent {
			if anon := serve(handler, apiJSON(tc.method, tc.url, tc.body, nil)); anon.Code != http.StatusUnauthorized {
				t.Fatalf("anonymous %s %s: %d", tc.method, tc.url, anon.Code)
			}
		}
		rec := serve(handler, apiJSON(tc.method, tc.url, tc.body, cookie))
		if rec.Code != tc.status {
			t.Fatalf("%s %s: %d %s", tc.method, tc.url, rec.Code, rec.Body.String())
		}
	}
}

func TestOpenSevereBugsIsConflict(t *testing.T) {
	err := fail(t.Context(), &domain.Violation{Code: domain.CodeOpenSevereBugs, Message: "BUG-1, BUG-2"})
	body, ok := err.(*ErrorBody)
	if !ok || body.status != http.StatusConflict || body.Err.Code != "OPEN_SEVERE_BUGS" || !strings.Contains(body.Err.Message, "BUG-1") {
		t.Fatalf("%#v", err)
	}
}

func TestBugModulesHTTP(t *testing.T) {
	handler, cookie := shopHandler(t, "192.0.2.83")
	const root = "/api/projects/shop/"
	const modules = root + "bug-modules"
	const bugs = root + "bugs"
	req := func(method, path, data string, want int, contains string) string {
		t.Helper()
		rec := serve(handler, apiJSON(method, path, data, cookie))
		if rec.Code != want || !strings.Contains(rec.Body.String(), contains) {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	req("GET", modules, "", 200, `"items":[]`)
	var mod app.BugModule
	if err := json.Unmarshal([]byte(req("POST", modules, `{"name":" PC "}`, 200, `"name":"PC"`)), &mod); err != nil {
		t.Fatal(err)
	}
	id := mod.ID.String()
	path := modules + "/" + id
	for _, tc := range []struct{ method, path, data string }{
		{"GET", modules, ""}, {"POST", modules, `{"name":"新模块"}`}, {"PATCH", path, `{"name":"门店","rowVersion":1}`}, {"DELETE", path + "?rowVersion=1", "{}"},
	} {
		if rec := serve(handler, apiJSON(tc.method, tc.path, tc.data, nil)); rec.Code != 401 {
			t.Fatalf("anonymous %s: %d", tc.method, rec.Code)
		}
	}
	req("POST", modules, `{"name":"pc"}`, 409, "ALREADY_EXISTS")
	req("POST", modules, `{"name":" "}`, 422, "")
	req("PATCH", path, `{"name":" ","rowVersion":1}`, 422, "")
	req("DELETE", path, "{}", 422, "")
	req("GET", bugs+"?moduleId=bad", "", 422, "")
	req("POST", bugs, `{"title":"未知","moduleId":"00000000-0000-0000-0000-000000000001"}`, 422, "body.moduleId")
	req("POST", bugs, `{"title":"报错","moduleId":"`+id+`"}`, 200, `"moduleName":"PC"`)
	req("PATCH", path, `{"name":"门店","rowVersion":1}`, 200, `"rowVersion":2`)
	req("PATCH", path, `{"name":"过期","rowVersion":1}`, 409, "CONFLICT")
	req("GET", bugs+"?moduleId="+id, "", 200, `"moduleName":"门店"`)
	req("GET", bugs+"?moduleId=none", "", 200, `"total":0`)
	req("PATCH", bugs+"/BUG-1", `{"title":"改名","rowVersion":1}`, 200, id)
	req("DELETE", bugs+"/BUG-1?rowVersion=2", "{}", 204, "")
	req("DELETE", path+"?rowVersion=2", "{}", 409, "BUG_MODULE_IN_USE")
	req("POST", bugs+"/BUG-1/restore", `{"rowVersion":3}`, 204, "")
	req("PATCH", bugs+"/BUG-1", `{"title":"改名","moduleId":"","rowVersion":4}`, 200, `"rowVersion":5`)
	req("GET", bugs+"?moduleId=none", "", 200, `"total":1`)
	req("DELETE", path+"?rowVersion=1", "{}", 409, "CONFLICT")
	req("DELETE", path+"?rowVersion=2", "{}", 204, "")
	req("GET", modules, "", 200, `"items":[]`)
}

func TestBugWorkflowHTTP(t *testing.T) {
	handler, cookie := shopHandler(t, "192.0.2.84")
	const root = "/api/projects/shop/"
	for _, tc := range []struct {
		path, data string
		want       int
		contains   string
	}{
		{"bugs", `{"title":"金额不准"}`, 200, "BUG-1"},
		{"bugs/BUG-1/confirm", `{"rowVersion":0}`, 422, "rowVersion"},
		{"bugs/BUG-1/confirm", `{"rowVersion":1}`, 200, "confirmedAt"},
		{"bugs/BUG-1/confirm", `{"rowVersion":1}`, 409, "CONFLICT"},
		{"bugs/BUG-1/copy", `{"rowVersion":2,"title":" "}`, 422, "title"},
		{"bugs/BUG-1/copy", `{"rowVersion":2,"title":"数量不准"}`, 200, "BUG-2"},
		{"bugs/BUG-1/convert", `{"rowVersion":1,"title":"调整算法"}`, 409, "CONFLICT"},
		{"bugs/BUG-1/convert", `{"rowVersion":2,"title":"调整算法"}`, 200, "REQ-001"},
		{"bugs/BUG-1/convert", `{"rowVersion":3,"title":"重复提交"}`, 409, "CONFLICT"},
		{"bug-batches/update", `{"items":[{"code":"BUG-1","rowVersion":3}],"priority":5}`, 422, "priority"},
		{"bug-batches/update", `{"items":[{"code":"BUG-1","rowVersion":3}],"priority":1}`, 200, `"priority":1`},
		{"bug-batches/close", `{"items":[{"code":"BUG-1","rowVersion":4}]}`, 409, "STATUS_NOT_ALLOWED"},
		{"bugs/BUG-1/resolve", `{"rowVersion":4,"resolution":"fixed","fixedVersion":"unknown"}`, 422, "fixedVersion"},
		{"bugs/BUG-1/resolve", `{"rowVersion":4,"resolution":"fixed"}`, 200, `"status":"resolved"`},
		{"bug-batches/close", `{"items":[{"code":"BUG-1","rowVersion":5}]}`, 200, `"status":"closed"`},
		{"bug-batches/reactivate", `{"items":[],"reason":"复现"}`, 422, "items"},
		{"bug-batches/reactivate", `{"items":[{"code":"BUG-1","rowVersion":6}],"reason":"复现"}`, 200, `"status":"active"`},
	} {
		if tc.want == 200 {
			if rec := serve(handler, apiJSON(http.MethodPost, root+tc.path, tc.data, nil)); rec.Code != 401 {
				t.Fatalf("anonymous %s: %d", tc.path, rec.Code)
			}
		}
		rec := serve(handler, apiJSON(http.MethodPost, root+tc.path, tc.data, cookie))
		if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.contains) {
			t.Fatalf("%s: want %d %s, got %d %s", tc.path, tc.want, tc.contains, rec.Code, rec.Body.String())
		}
	}
}
