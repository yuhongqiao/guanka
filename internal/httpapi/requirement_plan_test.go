package httpapi

import (
	"fmt"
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
	const overview = "/api/projects/shop/requirements?pool=true&overview=true"
	rec = serve(handler, apiJSON(http.MethodGet, overview, "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"bugs":{"total":0,"unclosed":0}`) ||
		strings.Contains(rec.Body.String(), "正文") || strings.Contains(rec.Body.String(), "能退") {
		t.Fatalf("overview %d %s", rec.Code, rec.Body.String())
	}
	if anon := serve(handler, apiJSON(http.MethodGet, overview, "", nil)); anon.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous overview: %d", anon.Code)
	}
	if invalid := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements?overview=bad", "", cookie)); invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad overview parameter: %d", invalid.Code)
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
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements", `{"name":"退差价","pool":true}`)
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements", `{"name":"开票","pool":true}`)
	const list = "/api/projects/shop/requirements"
	const sorted = "?q=退&sort=created&order=desc"
	for i, offset := range []string{"0", "1"} {
		got := string(callOK(t, handler, cookie, http.MethodGet, list+sorted+"&overview=true&limit=1&offset="+offset, ""))
		if !strings.Contains(got, `"total":2`) || !strings.Contains(got, []string{"REQ-002", "REQ-001"}[i]) {
			t.Fatalf("offset %s: %s", offset, got)
		}
	}
	csv := string(callOK(t, handler, cookie, http.MethodGet, list+"-export"+sorted, ""))
	_, afterNewest, found := strings.Cut(csv, "REQ-002")
	if !found || !strings.Contains(afterNewest, "REQ-001") || strings.Contains(csv, "REQ-003") {
		t.Fatalf("export order: %s", csv)
	}
	for _, path := range []string{list + "?sort=created&order=bad", list + "-export?sort=bad"} {
		if bad := serve(handler, apiJSON(http.MethodGet, path, "", cookie)); bad.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid sort %s: %d", path, bad.Code)
		}
	}
}

func TestRequirementLifecycleHTTP(t *testing.T) {
	h, _, manager := scopeAdmin(t)
	const list = "/api/projects/shop/requirements"
	const req = list + "/REQ-001"
	const change = req + "/lifecycle"
	callOK(t, h, manager, "POST", "/api/projects", `{"code":"shop","name":"门店"}`)
	callOK(t, h, manager, "POST", list, `{"name":"退货","pool":true,"body":"正文"}`)
	expectStatus(t, h, manager, "GET", list+"?state=bad", "", 422)
	expectStatus(t, h, manager, "GET", list+"?status=bad", "", 422)
	dev := account(t, h, manager, "worker@example.com", "开发", "user")
	callOK(t, h, manager, "POST", "/api/projects/shop/members", `{"email":"worker@example.com","role":"developer"}`)
	expectStatus(t, h, dev, "GET", list+"?state=trash", "", 403)
	for _, action := range []string{"close", "delete", "restore", "reopen"} {
		expectStatus(t, h, dev, "POST", change, `{"action":"`+action+`","rowVersion":1,"confirm":true}`, 403)
	}
	expectStatus(t, h, manager, "POST", change, `{"action":"close","rowVersion":0}`, 422)
	expectStatus(t, h, manager, "POST", change, `{"action":"restore","rowVersion":1}`, 409)
	callOK(t, h, manager, "POST", change, `{"action":"close","rowVersion":1}`)
	expectStatus(t, h, manager, "POST", change, `{"action":"delete","rowVersion":1,"confirm":true}`, 409)
	expectStatus(t, h, manager, "PATCH", req, `{"name":"覆盖"}`, 404)
	for _, path := range []string{list, "/api/projects/shop/backlog", list + "-export"} {
		if strings.Contains(string(callOK(t, h, manager, "GET", path, "")), "REQ-001") {
			t.Fatal(path)
		}
	}
	check := func(state string, version int) {
		t.Helper()
		var page app.Page[app.Requirement]
		mustJSON(t, callOK(t, h, manager, "GET", list+"?overview=true&limit=1&state="+state, ""), &page)
		if page.Total != 1 || page.Items[0].RowVersion != version || !page.Items[0].NoAcceptance || len(page.Items[0].Phases[0].AllowedActions) != 0 {
			t.Fatal(page)
		}
	}
	check("closed", 2)
	expectStatus(t, h, manager, "POST", change, `{"action":"delete","rowVersion":2}`, 422)
	callOK(t, h, manager, "POST", change, `{"action":"delete","rowVersion":2,"confirm":true}`)
	check("trash", 3)
	expectStatus(t, h, manager, "GET", req, "", 404)
	callOK(t, h, manager, "POST", change, `{"action":"restore","rowVersion":3}`)
	check("closed", 4)
	callOK(t, h, manager, "POST", change, `{"action":"reopen","rowVersion":4}`)
	if body := string(callOK(t, h, manager, "GET", req, "")); !strings.Contains(body, "正文") {
		t.Fatal(body)
	}
}

func TestRequirementArchiveApprovedScope(t *testing.T) {
	h, _, manager := scopeAdmin(t)
	const root = "/api/projects/shop"
	const change = root + "/requirements/REQ-001/lifecycle"
	me := decodeID(t, callOK(t, h, manager, "GET", "/api/auth/me", ""))
	callOK(t, h, manager, "POST", "/api/projects", `{"code":"shop","name":"门店"}`)
	callOK(t, h, manager, "POST", root+"/versions", `{"code":"v1.0","scope":"首版"}`)
	for _, name := range []string{"结账", "查询"} {
		callOK(t, h, manager, "POST", root+"/requirements", fmt.Sprintf(`{"name":%q,"version":"v1.0"}`, name))
	}
	callOK(t, h, manager, "PUT", root+"/phases/requirement", fmt.Sprintf(
		`{"passRule":"all","criteria":["描述明确"],"approverIds":[%q]}`, me))
	review := passReviewOpen(t, h, manager, "requirement", "REQ-001", "REQ-002")
	const closeBody = `{"action":"close","rowVersion":1}`
	expectCode(t, h, manager, "POST", change, closeBody, 409, "REQUIREMENT_BUSY")
	votePass(t, h, manager, review)
	expectCode(t, h, manager, "POST", change, closeBody, 409, "REASON_REQUIRED")
	const closeWithReason = `{"action":"close","rowVersion":1,"reason":"范围缩减"}`
	const reopen = `{"action":"reopen","rowVersion":2,"reason":"恢复原范围"}`
	callOK(t, h, manager, "POST", change, closeWithReason)
	callOK(t, h, manager, "POST", change, reopen)
	board := boardBody(t, callOK(t, h, manager, "GET", root+"/board?version=v1.0", ""))
	if gate := gateOf(board, "requirement"); gate.Passed != 2 || gate.Total != 2 || gate.Appended != 0 {
		t.Errorf("reopened original no longer counts: %+v", gate)
	}
	history := string(callOK(t, h, manager, "GET", root+"/versions/v1.0/plan-changes", ""))
	if strings.Count(history, `"archiveChange":true`) != 2 || !strings.Contains(history, "恢复原范围") {
		t.Fatal(history)
	}
	decisions := string(callOK(t, h, manager, "GET", root+"/decisions", ""))
	if !strings.Contains(decisions, "归档 → v1.0") || !strings.Contains(decisions, "v1.0 → 归档") {
		t.Fatal(decisions)
	}
	callOK(t, h, manager, "POST", change, `{"action":"close","rowVersion":3,"reason":"暂停首版"}`)
	last := root + "/requirements/REQ-002/lifecycle"
	callOK(t, h, manager, "POST", last, closeWithReason)
	expectCode(t, h, manager, "POST", last, `{"action":"reopen","rowVersion":2}`, 409, "REASON_REQUIRED")
	callOK(t, h, manager, "POST", last, reopen)
}

func TestRequirementMetadataHTTP(t *testing.T) {
	h, _, manager := scopeAdmin(t)
	const root = "/api/projects/shop"
	const list = root + "/requirements"
	const req = list + "/REQ-001"
	const confirm = req + "/business-confirmation"
	callOK(t, h, manager, "POST", "/api/projects", `{"code":"shop","name":"门店"}`)
	var row map[string]any
	read := func(method, path, body string) {
		t.Helper()
		row = nil
		mustJSON(t, callOK(t, h, manager, method, path, body), &row)
	}
	read("POST", list, `{"name":"退货","pool":true}`)
	if row["registeredKind"] != "human" || row["raisedBy"] == "" || row["registeredBy"] != row["raisedBy"] || row["source"] != "internal" {
		t.Fatal(row)
	}
	var module app.BugModule
	mustJSON(t, callOK(t, h, manager, "POST", root+"/bug-modules", `{"name":"结算"}`), &module)
	mid := module.ID.String()
	read("PATCH", req, `{"rowVersion":1,"moduleId":"`+mid+`","dueOn":"2027-02-01","source":"customer","raisedBy":"客户代表"}`)
	if row["moduleName"] != "结算" || row["dueOn"] != "2027-02-01" || row["registeredBy"] == row["raisedBy"] {
		t.Fatal(row)
	}
	expectStatus(t, h, manager, "PATCH", req, `{"rowVersion":1,"priority":"low"}`, 409)
	expectStatus(t, h, manager, "DELETE", root+"/bug-modules/"+mid+"?rowVersion=1", "{}", 409)
	expectStatus(t, h, manager, "POST", list, `{"name":"测试","pool":true,"dueOn":"2027-02-29"}`, 422)
	expectStatus(t, h, manager, "GET", list+"?moduleId=bad", "", 422)
	read("POST", list, `{"name":"导入","pool":true,"source":"import"}`)
	if row["raisedBy"] != "" {
		t.Fatal(row)
	}
	read("POST", list, `{"name":"外部提出","pool":true,"source":"customer","raisedBy":"柜台","confirmedAt":"2026-12-23T23:15:00Z","confirmedBy":"代表","confirmVia":"邮件"}`)
	if row["raisedBy"] != "柜台" || row["confirmedAt"] != "2026-12-23T23:15:00Z" || row["businessConfirmedAt"] != nil {
		t.Fatal(row)
	}
	read("PATCH", list+"/REQ-003", `{"priority":"high"}`)
	if row["confirmedAt"] != "2026-12-23T23:15:00Z" || row["confirmedBy"] != "代表" || row["confirmVia"] != "邮件" {
		t.Fatal(row)
	}
	read("PATCH", list+"/REQ-003", `{"clearConfirmed":true}`)
	if row["confirmedAt"] != nil {
		t.Fatal(row)
	}
	exported := string(callOK(t, h, manager, "GET", list+"-export?moduleId="+mid, ""))
	if !strings.Contains(exported, "REQ-001") || strings.Contains(exported, "REQ-002") || strings.Contains(exported, "REQ-003") {
		t.Fatal(exported)
	}
	expectStatus(t, h, manager, "POST", confirm, `{}`, 422)
	expectStatus(t, h, manager, "POST", confirm, `{"rowVersion":1}`, 409)
	guest := account(t, h, manager, "guest@example.com", "访客", "user")
	callOK(t, h, manager, "POST", root+"/members", `{"email":"guest@example.com","role":"guest"}`)
	expectStatus(t, h, guest, "POST", confirm, `{"rowVersion":2}`, 403)
	read("POST", confirm, `{"rowVersion":2}`)
	if row["businessConfirmedBy"] != row["registeredBy"] || row["businessConfirmedAt"] == nil || row["currentPhase"] != "requirement" || row["bodyLocked"] != false {
		t.Fatal(row)
	}
	expectStatus(t, h, manager, "POST", confirm, `{"rowVersion":3}`, 409)
	read("PATCH", req, `{"rowVersion":3,"priority":"low","moduleId":"","dueOn":""}`)
	if row["businessConfirmedAt"] == nil || row["moduleId"] != nil || row["dueOn"] != nil {
		t.Fatal(row)
	}
	read("PATCH", req, `{"rowVersion":4,"body":"规则已变"}`)
	if row["businessConfirmedAt"] != nil || row["businessConfirmedBy"] != nil {
		t.Fatal(row)
	}
}

func TestQuickIterationHTTP(t *testing.T) {
	h, _, manager := scopeAdmin(t)
	const root = "/api/projects/shop"
	const list = root + "/requirements"
	const req = list + "/REQ-001"
	const run = req + "/quick-phase"
	callOK(t, h, manager, "POST", "/api/projects", `{"code":"shop","name":"书店"}`)
	callOK(t, h, manager, "POST", root+"/versions", `{"code":"v1","scope":"门店"}`)
	callOK(t, h, manager, "POST", list, `{"name":"退货","body":"原始说明","pool":true}`)
	member := func(role string) *http.Cookie {
		email := role + "@example.com"
		cookie := account(t, h, manager, email, role, "user")
		callOK(t, h, manager, "POST", root+"/members", fmt.Sprintf(`{"email":%q,"role":%q}`, email, role))
		return cookie
	}
	dev, tester, guest := member("developer"), member("tester"), member("guest")
	const start = `{"target":"development","version":"v1","rowVersion":1,"phaseVersions":[1,1,1,1,1,1],"reason":"快速迭代"}`
	expectStatus(t, h, guest, "POST", run, start, 403)
	expectStatus(t, h, dev, "POST", run, strings.Replace(start, "development", "release", 1), 422)
	expectStatus(t, h, dev, "POST", run, strings.Replace(start, "快速迭代", "  ", 1), 422)
	expectStatus(t, h, dev, "POST", run, strings.Replace(start, "[1,1,1", "[1,1,2", 1), 409)
	expectStatus(t, h, dev, "POST", run, strings.Replace(start, "development", "testing", 1), 409)
	var before app.Requirement
	mustJSON(t, callOK(t, h, dev, "GET", req, ""), &before)
	if before.Version != "" || before.CurrentPhase != "requirement" || before.Phases[0].Status != "in_progress" {
		t.Fatal("failed transition changed backlog data")
	}
	var row app.Requirement
	mustJSON(t, callOK(t, h, dev, "POST", run, start), &row)
	if row.Version != "v1" || row.CurrentPhase != "development" || row.Body != "原始说明" || row.Phases[3].Status != "in_progress" {
		t.Fatal(row)
	}
	for _, p := range row.Phases[:3] {
		if p.Status != "skipped" {
			t.Fatal(p)
		}
	}
	expectStatus(t, h, dev, "POST", run, start, 409)
	const test = `{"target":"testing","version":"v1","rowVersion":2,"phaseVersions":[2,2,2,2,1,1],"reason":"开发自测完毕"}`
	var tested app.Requirement
	mustJSON(t, callOK(t, h, tester, "POST", run, test), &tested)
	if tested.CurrentPhase != "testing" || tested.Phases[3].Status != "skipped" || tested.Phases[4].Status != "in_progress" || tested.Phases[5].Status != "not_started" || tested.BusinessConfirmedAt != "" {
		t.Fatal(tested)
	}
	expectStatus(t, h, tester, "POST", run, test, 409)
	expectStatus(t, h, tester, "POST", req+"/phases/testing/skip", `{"rowVersion":2,"reason":"普通跳过仍需经理"}`, 403)
	callOK(t, h, manager, "POST", list, `{"name":"盘点","version":"v1"}`)
	const second = list + "/REQ-002"
	callOK(t, h, manager, "POST", second+"/tasks", `{"name":"核对库存","phase":"requirement"}`)
	expectCode(t, h, manager, "POST", second+"/quick-phase", strings.Replace(start, `"rowVersion":1`, `"rowVersion":2`, 1), 409, "STATUS_NOT_ALLOWED")
	var blocked app.Requirement
	mustJSON(t, callOK(t, h, dev, "GET", second, ""), &blocked)
	if blocked.QuickBlocked != "tasks" || blocked.CurrentPhase != "requirement" {
		t.Fatal(blocked)
	}
	callOK(t, h, manager, "POST", list, `{"name":"收款","version":"v1"}`)
	const third = list + "/REQ-003"
	callOK(t, h, manager, "POST", third+"/phases/prototype/skip", `{"reason":"复用原型","rowVersion":1}`)
	expectCode(t, h, dev, "POST", third+"/quick-phase", start, 409, "CONFLICT")
	var moved app.Requirement
	mustJSON(t, callOK(t, h, manager, "POST", third+"/quick-phase", strings.Replace(start, "[1,1,1", "[1,2,1", 1)), &moved)
	if moved.Phases[1].RowVersion != 2 || moved.CurrentPhase != "development" {
		t.Fatal(moved)
	}
}

func TestQuickIterationApprovedScope(t *testing.T) {
	h, _, manager := scopeAdmin(t)
	const root = "/api/projects/shop"
	const list = root + "/requirements"
	me := decodeID(t, callOK(t, h, manager, "GET", "/api/auth/me", ""))
	callOK(t, h, manager, "POST", "/api/projects", `{"code":"shop","name":"书店"}`)
	callOK(t, h, manager, "POST", root+"/versions", `{"code":"v1.0","scope":"门店"}`)
	callOK(t, h, manager, "POST", list, `{"name":"结账","version":"v1.0"}`)
	callOK(t, h, manager, "PUT", root+"/phases/requirement", fmt.Sprintf(`{"passRule":"all","criteria":["说得清"],"approverIds":[%q]}`, me))
	review := passReviewOpen(t, h, manager, "requirement", "REQ-001")
	const start = `{"target":"development","version":"v1.0","rowVersion":1,"phaseVersions":[1,1,1,1,1,1],"reason":"快速迭代"}`
	expectCode(t, h, manager, "POST", list+"/REQ-001/quick-phase", strings.Replace(start, "[1,1,1", "[2,1,1", 1), 409, "STATUS_NOT_ALLOWED")
	votePass(t, h, manager, review)
	callOK(t, h, manager, "POST", list, `{"name":"退款","pool":true}`)
	dev := account(t, h, manager, "dev@example.com", "开发", "user")
	callOK(t, h, manager, "POST", root+"/members", `{"email":"dev@example.com","role":"developer"}`)
	const url = list + "/REQ-002/quick-phase"
	expectStatus(t, h, dev, "POST", url, start, 403)
	var row app.Requirement
	mustJSON(t, callOK(t, h, manager, "POST", url, start), &row)
	if !row.Appended || row.AppendReason != "快速迭代" || row.CurrentPhase != "development" {
		t.Fatal(row)
	}
}

func TestRequirementHandoff(t *testing.T) {
	h, _, manager := scopeAdmin(t)
	const root = "/api/projects/shop"
	const list = root + "/requirements"
	const req = list + "/REQ-001"
	const change = list + "/handoff"
	callOK(t, h, manager, "POST", "/api/projects", `{"code":"shop","name":"书店"}`)
	callOK(t, h, manager, "POST", root+"/versions", `{"code":"v1","scope":"门店"}`)
	member := func(role string) (*http.Cookie, string) {
		email := role + "@example.com"
		cookie := account(t, h, manager, email, role, "user")
		callOK(t, h, manager, "POST", root+"/members", fmt.Sprintf(`{"email":%q,"role":%q}`, email, role))
		var me struct {
			ID string `json:"id"`
		}
		mustJSON(t, callOK(t, h, cookie, "GET", "/api/auth/me", ""), &me)
		return cookie, me.ID
	}
	product, pid := member("product")
	dev, did := member("developer")
	tester, tid := member("tester")
	guest, gid := member("guest")
	var item app.Requirement
	read := func(who *http.Cookie, method, path, body string) app.Requirement {
		t.Helper()
		var x app.Requirement
		mustJSON(t, callOK(t, h, who, method, path, body), &x)
		return x
	}
	expectStatus(t, h, guest, "POST", list, `{"name":"退款","version":"v1"}`, 403)
	expectStatus(t, h, product, "POST", list, fmt.Sprintf(`{"name":"退款","version":"v1","team":{"testerId":%q}}`, gid), 422)
	item = read(product, "POST", list, fmt.Sprintf(`{"name":"退款","version":"v1","team":{"developerId":%q}}`, did))
	if item.ProductID == nil || item.ProductID.String() != pid || item.QuickTarget != "" {
		t.Fatal(item)
	}
	quick := func(target, id string) string {
		vs := []string{}
		for _, p := range item.Phases {
			vs = append(vs, fmt.Sprint(p.RowVersion))
		}
		b := fmt.Sprintf(`{"target":%q,"version":"v1","rowVersion":%d,"phaseVersions":[%s],"reason":"快速迭代"`, target, item.RowVersion, strings.Join(vs, ","))
		if id != "" {
			b += fmt.Sprintf(`,"team":{"testerId":%q},"note":"核对退款","environment":"sandbox"`, id)
		}
		return b + "}"
	}
	desk := func(who *http.Cookie, n int) {
		t.Helper()
		var d app.Desk
		mustJSON(t, callOK(t, h, who, "GET", "/api/my?kind=handoffs", ""), &d)
		if d.Counts.Handoffs != n || len(d.Groups) != n || len(d.Projects) != 1 || d.Projects[0].MyTodoCount != n {
			t.Fatalf("want %d: %+v", n, d.Groups)
		}
	}
	desk(dev, 1)
	expectStatus(t, h, product, "POST", req+"/quick-phase", quick("development", ""), 403)
	item = read(dev, "POST", req+"/quick-phase", quick("development", ""))
	expectStatus(t, h, dev, "POST", req+"/quick-phase", quick("testing", gid), 422)
	item = read(dev, "POST", req+"/quick-phase", quick("testing", tid))
	if item.Handoff != "pending" || item.HandoffNote != "核对退款" || item.TestEnvironment != "sandbox" {
		t.Fatal(item)
	}
	desk(dev, 0)
	desk(tester, 1)
	input := func(action, note string) string {
		return fmt.Sprintf(`{"action":%q,"items":[{"code":"REQ-001","rowVersion":%d}],"note":%q}`, action, item.RowVersion, note)
	}
	act := func(who *http.Cookie, action, note, state string) {
		t.Helper()
		old := input(action, note)
		callOK(t, h, who, "POST", change, old)
		expectStatus(t, h, who, "POST", change, old, 409)
		item = read(manager, "GET", req, "")
		if item.Handoff != state || item.CurrentPhase != "testing" || item.Phases[4].Status != "in_progress" {
			t.Fatal(item)
		}
	}
	expectStatus(t, h, dev, "POST", change, input("start", ""), 403)
	act(tester, "start", "", "testing")
	if item.HandoffNote != "核对退款" || item.TestEnvironment != "sandbox" {
		t.Fatal(item)
	}
	expectStatus(t, h, tester, "POST", change, input("return", ""), 422)
	act(tester, "return", "退款仍成功", "returned")
	desk(dev, 1)
	desk(tester, 0)
	act(dev, "submit", "已修复", "retest")
	if item.TestEnvironment != "sandbox" {
		t.Error("resubmission without an environment erased the previous one")
	}
	act(tester, "start", "", "testing")
	act(tester, "pass", "通过", "verified")
	desk(product, 1)
	desk(tester, 0)
	expectStatus(t, h, tester, "POST", change, input("accept", ""), 403)
	act(product, "accept", "已确认", "accepted")
	desk(product, 0)
	item = read(product, "PATCH", req, fmt.Sprintf(`{"rowVersion":%d,"acceptance":"不能重复退款"}`, item.RowVersion))
	if item.Handoff != "retest" {
		t.Fatal(item)
	}
	desk(tester, 1)
	var page app.Page[app.Requirement]
	mustJSON(t, callOK(t, h, tester, "GET", list+"?handoff=retest&participantId="+tid+"&overview=true", ""), &page)
	if page.Total != 1 || page.Items[0].Handoff != "retest" {
		t.Fatal(page)
	}
	batch := fmt.Sprintf(`{"action":"assign","team":{"testerId":%q},"items":[{"code":"REQ-001","rowVersion":%d},{"code":"REQ-999","rowVersion":1}]}`, did, item.RowVersion)
	expectStatus(t, h, manager, "POST", change, batch, 404)
	desk(tester, 1)

	// Entering the formal testing phase alone must not lose the developer's work.
	const second = list + "/REQ-002"
	item = read(dev, "POST", list, fmt.Sprintf(`{"name":"对账","version":"v1","team":{"developerId":%q}}`, did))
	item = read(dev, "POST", second+"/quick-phase", quick("development", ""))
	item = read(dev, "POST", second+"/quick-phase", quick("testing", ""))
	desk(dev, 1)
	step := func(who *http.Cookie, action, team string, status int) {
		t.Helper()
		body := fmt.Sprintf(`{"action":%q,"team":%s,"note":"复核","items":[{"code":"REQ-002","rowVersion":%d}]}`, action, team, item.RowVersion)
		expectStatus(t, h, who, "POST", change, body, status)
		item = read(manager, "GET", second, "")
	}
	step(dev, "submit", fmt.Sprintf(`{"testerId":%q,"developerId":""}`, tid), 204)
	desk(dev, 0)
	step(tester, "start", "{}", 204)
	step(tester, "return", fmt.Sprintf(`{"developerId":%q,"testerId":%q}`, did, did), 422)
	step(tester, "return", fmt.Sprintf(`{"developerId":%q}`, did), 204)
	desk(dev, 1)
	step(dev, "submit", "{}", 204)
	step(tester, "start", "{}", 204)
	step(tester, "pass", fmt.Sprintf(`{"productId":%q}`, gid), 422)
	step(tester, "pass", fmt.Sprintf(`{"productId":%q}`, pid), 204)
	desk(product, 1)
	step(product, "return", fmt.Sprintf(`{"developerId":%q}`, tid), 422)
}
