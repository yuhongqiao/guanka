package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

const caseStep = `{"title":"能退货","requirement":"REQ-001","precondition":"已登录","steps":[{"action":"点退货","expected":"出现表单"}]}`

func TestCaseAndRunHTTP(t *testing.T) {
	handler, cookie := caseShop(t)

	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/cases", `{"title":"","requirement":"REQ-001","steps":[{"action":"点","expected":"开"}]}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" {
		t.Fatalf("blank title %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/cases", `{"title":"没步骤","requirement":"REQ-001","steps":[]}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.steps") {
		t.Fatalf("no steps %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/cases", `{"title":"没需求","requirement":"","steps":[{"action":"点","expected":"开"}]}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.requirement") {
		t.Fatalf("no requirement %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/cases", `{"title":"坏类型","requirement":"REQ-001","kind":"load","steps":[{"action":"点","expected":"开"}]}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.kind") {
		t.Fatalf("kind %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/cases?sort=name", "", cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "query.sort") {
		t.Fatalf("sort %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/test-runs?sort=later", "", cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "query.sort") {
		t.Fatalf("run sort %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/cases", caseStep, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Code       string `json:"code"`
		Kind       string `json:"kind"`
		Priority   int    `json:"priority"`
		RowVersion int    `json:"rowVersion"`
	}
	mustJSON(t, rec.Body.Bytes(), &created)
	if created.Code != "C-1" || created.Kind != "functional" || created.Priority != 3 || created.RowVersion != 1 {
		t.Fatalf("created %+v", created)
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/cases?requirement=REQ-001", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"code":"C-1"`) {
		t.Fatalf("list %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/cases?run=TR-9", "", cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "query.run") {
		t.Fatalf("unknown run filter %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/lookup?code=c-1", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kind":"case"`) || !strings.Contains(rec.Body.String(), "/cases/C-1") {
		t.Fatalf("lookup case %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/cases/C-1", `{"title":"改了","requirement":"REQ-001","steps":[{"action":"点退货","expected":"出现表单"}],"status":"active","rowVersion":9}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "CONFLICT" {
		t.Fatalf("conflict %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/cases/C-1", `{"title":"能退货","requirement":"REQ-001","kind":"api","priority":1,"precondition":"已登录","steps":[{"action":"点退货","expected":"出现表单"}],"status":"active","rowVersion":1}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kind":"api"`) {
		t.Fatalf("update %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/case-coverage?version=nope", "", cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "query.version") {
		t.Fatalf("coverage version %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/case-coverage?version=v1.0", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"caseCount":1`) || !strings.Contains(rec.Body.String(), `"notRun":1`) {
		t.Fatalf("coverage %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs", `{"name":"第一轮"}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.version") {
		t.Fatalf("run version %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs", `{"name":"第一轮","version":"missing"}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "unknown version") {
		t.Fatalf("unknown version %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs", `{"name":"第一轮","version":"v1.0","startsOn":"2026-12-02","endsOn":"2026-12-01"}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.endsOn") {
		t.Fatalf("dates %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs", `{"name":"第一轮","version":"v1.0","startsOn":"2026-12-01","endsOn":"2026-12-02"}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"code":"TR-1"`) || !strings.Contains(rec.Body.String(), `"status":"not_started"`) {
		t.Fatalf("create run %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/test-runs/TR-1", `{"name":"第一轮退货","startsOn":"2026-12-01","endsOn":"2026-12-02"}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"第一轮退货"`) {
		t.Fatalf("rename run %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/lookup?code=tr-1", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kind":"run"`) {
		t.Fatalf("lookup run %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/cases", `{}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.cases") {
		t.Fatalf("add nothing %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/cases", `{"cases":["C-9"]}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "unknown case") {
		t.Fatalf("unknown case %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/complete", `{}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "RESULTS_INCOMPLETE" {
		t.Fatalf("empty complete %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/cases", `{"requirement":"REQ-001"}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("add by requirement %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/results", `{"items":[]}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "body.items") {
		t.Fatalf("empty results %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/results", `{"items":[{"case":"C-1","result":"fail"}]}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "REASON_REQUIRED" {
		t.Fatalf("fail without actual %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/results", `{"items":[{"case":"C-1","result":"pending"}]}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "STATUS_NOT_ALLOWED" {
		t.Fatalf("pending result %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/results", `{"items":[{"case":"C-1","result":"pass"},{"case":"c-1","result":"fail","actual":"又失败"}]}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "name each case once") {
		t.Fatalf("duplicate %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/results", `{"items":[{"case":"C-1","result":"fail","actual":"按钮没反应","fileBug":true}]}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" || !strings.Contains(rec.Body.String(), "body.severity") {
		t.Fatalf("fileBug without severity %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/results", `{"items":[{"case":"C-1","result":"fail","actual":"按钮没反应","fileBug":true,"severity":5}]}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" || !strings.Contains(rec.Body.String(), "body.severity") {
		t.Fatalf("fileBug severity 5 %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/results", `{"items":[{"case":"C-1","result":"fail","actual":"按钮没反应"}]}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"in_progress"`) || !strings.Contains(rec.Body.String(), `"failed":1`) {
		t.Fatalf("record fail %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/cases/C-1/bug", `{}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" || !strings.Contains(rec.Body.String(), "severity") {
		t.Fatalf("bug without severity %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/cases/C-1/bug", `{"severity":0}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" || !strings.Contains(rec.Body.String(), "severity") {
		t.Fatalf("bug severity 0 %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/cases/C-1/bug", `{"severity":1}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"bug":"BUG-1"`) {
		t.Fatalf("file bug %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/bugs/BUG-1", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"sourceCase":"C-1"`) || !strings.Contains(rec.Body.String(), `"requirement":"REQ-001"`) ||
		!strings.Contains(rec.Body.String(), "预期：出现表单") || !strings.Contains(rec.Body.String(), "**实际结果**：按钮没反应") || !strings.Contains(rec.Body.String(), `"severity":1`) {
		t.Fatalf("bug from case %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/cases/C-1/bug", `{"severity":2}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "STATUS_NOT_ALLOWED" {
		t.Fatalf("second bug %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/complete", `{}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"completed"`) || !strings.Contains(rec.Body.String(), `"passRate":0`) {
		t.Fatalf("complete %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/results", `{"items":[{"case":"C-1","result":"pass"}]}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "STATUS_NOT_ALLOWED" {
		t.Fatalf("frozen %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/cases/C-9", "", cookie))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing case %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/activity?limit=200", "", cookie))
	body := rec.Body.String()
	for _, action := range []string{"test_case.created", "test_case.updated", "test_run.created", "test_run.updated", "test_run.cases_added", "test_run.executed", "test_run.bug_filed", "test_run.completed"} {
		if rec.Code != http.StatusOK || !strings.Contains(body, action) {
			t.Fatalf("activity %s %d %s", action, rec.Code, body)
		}
	}

	guest := memberCookie(t, handler, cookie, "guest@example.com", "访客", "guest", "192.0.2.91")
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/cases", caseStep, guest))
	if rec.Code != http.StatusForbidden || decodeError(t, rec).Code != "FORBIDDEN" {
		t.Fatalf("guest write %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/cases", "", guest))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "C-1") {
		t.Fatalf("guest read %d %s", rec.Code, rec.Body.String())
	}
	business := memberCookie(t, handler, cookie, "lee@example.com", "业务", "business", "192.0.2.92")
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs", `{"name":"业务轮","version":"v1.0"}`, business))
	if rec.Code != http.StatusForbidden || decodeError(t, rec).Code != "FORBIDDEN" {
		t.Fatalf("business write %d %s", rec.Code, rec.Body.String())
	}
	anon := apiJSON(http.MethodGet, "/api/projects/shop/cases", "", nil)
	rec = serve(handler, anon)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anon %d %s", rec.Code, rec.Body.String())
	}
}

func TestClosedVersionRejectsCases(t *testing.T) {
	handler, cookie := caseShop(t)
	raw := callOK(t, handler, cookie, http.MethodGet, "/api/projects/shop/requirements/REQ-001", "")
	for _, phase := range []string{"requirement", "prototype", "design", "development", "testing", "release"} {
		raw = callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/"+phase+"/skip",
			fmt.Sprintf(`{"rowVersion":%d,"reason":"这版不做"}`, phaseVersion(t, raw, phase)))
	}
	rec := serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"status":"closed"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("close %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/cases", caseStep, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "VERSION_CLOSED" {
		t.Fatalf("closed case %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs", `{"name":"收尾","version":"v1.0"}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "VERSION_CLOSED" {
		t.Fatalf("closed run %d %s", rec.Code, rec.Body.String())
	}
}

func TestTestingGateFlow(t *testing.T) {
	handler, cookie := caseShop(t)
	me := serve(handler, apiJSON(http.MethodGet, "/api/auth/me", "", cookie))
	var user struct {
		ID string `json:"id"`
	}
	mustJSON(t, me.Body.Bytes(), &user)
	phases := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/phases", "", cookie))
	var configs []struct {
		Phase    string `json:"phase"`
		PassRule string `json:"passRule"`
	}
	mustJSON(t, phases.Body.Bytes(), &configs)
	for _, cfg := range configs {
		body := fmt.Sprintf(`{"passRule":%q,"criteria":[],"approverIds":[%q]}`, cfg.PassRule, user.ID)
		rec := serve(handler, apiJSON(http.MethodPut, "/api/projects/shop/phases/"+cfg.Phase, body, cookie))
		if rec.Code != http.StatusOK {
			t.Fatalf("phase %s %d %s", cfg.Phase, rec.Code, rec.Body.String())
		}
	}

	var requirementReview string
	for _, phase := range []string{"requirement", "prototype", "design", "development"} {
		if phase != "requirement" {
			rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/"+phase+"/start", `{}`, cookie))
			if rec.Code != http.StatusOK {
				t.Fatalf("start %s %d %s", phase, rec.Code, rec.Body.String())
			}
		}
		rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews", fmt.Sprintf(`{"version":"v1.0","phase":%q,"selfCheck":"已自查","items":[{"requirement":"REQ-001"}]}`, phase), cookie))
		if rec.Code != http.StatusOK {
			t.Fatalf("review %s %d %s", phase, rec.Code, rec.Body.String())
		}
		var review struct {
			ID      string `json:"id"`
			Testing []any  `json:"testing"`
		}
		mustJSON(t, rec.Body.Bytes(), &review)
		if review.Testing == nil || len(review.Testing) != 0 {
			t.Fatalf("%s testing %s", phase, rec.Body.String())
		}
		if requirementReview == "" {
			requirementReview = review.ID
		}
		rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews/"+review.ID+"/votes", `{"conclusion":"pass"}`, cookie))
		if rec.Code != http.StatusOK {
			t.Fatalf("vote %s %d %s", phase, rec.Code, rec.Body.String())
		}
	}
	got := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/reviews/"+requirementReview, "", cookie))
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"testing":[]`) {
		t.Fatalf("requirement review testing %d %s", got.Code, got.Body.String())
	}
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/testing/start", `{}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("start testing %d %s", rec.Code, rec.Body.String())
	}

	for i, title := range []string{"能退货", "能看记录", "能导出"} {
		body := fmt.Sprintf(`{"title":%q,"requirement":"REQ-001","precondition":"已登录","steps":[{"action":"操作%d","expected":"结果%d"}]}`, title, i+1, i+1)
		if i == 0 {
			body = `{"title":"能退货","requirement":"REQ-001","precondition":"已登录","steps":[{"action":"点退货","expected":"出现表单"}]}`
		}
		rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/cases", body, cookie))
		if rec.Code != http.StatusOK {
			t.Fatalf("case %d %d %s", i, rec.Code, rec.Body.String())
		}
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs", `{"name":"第一轮","version":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("run %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/cases", `{"requirement":"REQ-001","cases":["C-1","C-2"]}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":3`) {
		t.Fatalf("add both ways %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/results", `{"items":[{"case":"C-1","result":"fail","actual":"按钮没反应","fileBug":true,"severity":1},{"case":"C-2","result":"pass"}]}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"bug":"BUG-1"`) || !strings.Contains(rec.Body.String(), `"pending":1`) {
		t.Fatalf("execute %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/bugs/BUG-1", "", cookie))
	bug := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(bug, `"sourceCase":"C-1"`) || !strings.Contains(bug, `"requirement":"REQ-001"`) ||
		!strings.Contains(bug, "预期：出现表单") || !strings.Contains(bug, "**实际结果**：按钮没反应") || !strings.Contains(bug, "已登录") || !strings.Contains(bug, `"severity":1`) {
		t.Fatalf("linked bug %d %s", rec.Code, bug)
	}
	var filed struct {
		RowVersion int `json:"rowVersion"`
	}
	mustJSON(t, rec.Body.Bytes(), &filed)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/complete", `{}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "RESULTS_INCOMPLETE" {
		t.Fatalf("incomplete %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/results", `{"items":[{"case":"C-3","result":"skipped"}]}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("skip %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/complete", `{}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"completed"`) || !strings.Contains(rec.Body.String(), `"passRate":50`) || !strings.Contains(rec.Body.String(), `"skipped":1`) {
		t.Fatalf("complete %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/cases/C-1", `{"title":"能退货","requirement":"REQ-001","precondition":"已登录","steps":[{"action":"点退货","expected":"改过的预期"}],"status":"active","rowVersion":1}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("edit case %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/test-runs/TR-1", "", cookie))
	runBody := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(runBody, "出现表单") || strings.Contains(runBody, "改过的预期") {
		t.Fatalf("snapshot %d %s", rec.Code, runBody)
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/activity?limit=200", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "test_case.created") || !strings.Contains(rec.Body.String(), "test_run.executed") {
		t.Fatalf("activity %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/case-coverage?version=v1.0", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"caseCount":3`) || !strings.Contains(rec.Body.String(), `"failed":1`) || !strings.Contains(rec.Body.String(), `"passed":1`) {
		t.Fatalf("coverage %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews", `{"version":"v1.0","phase":"testing","selfCheck":"已自查","items":[{"requirement":"REQ-001"}]}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "OPEN_SEVERE_BUGS" || !strings.Contains(rec.Body.String(), "BUG-1") {
		t.Fatalf("gate %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/bugs/BUG-1/resolve", fmt.Sprintf(`{"resolution":"fixed","rowVersion":%d}`, filed.RowVersion), cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve %d %s", rec.Code, rec.Body.String())
	}
	var resolved struct {
		RowVersion int `json:"rowVersion"`
	}
	mustJSON(t, rec.Body.Bytes(), &resolved)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/bugs/BUG-1/close", fmt.Sprintf(`{"rowVersion":%d}`, resolved.RowVersion), cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("close bug %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews", `{"version":"v1.0","phase":"testing","selfCheck":"已自查","items":[{"requirement":"REQ-001"}]}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("testing review %d %s", rec.Code, rec.Body.String())
	}
	var opened struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &opened)
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/reviews/"+opened.ID, "", cookie))
	var detail struct {
		Testing []struct {
			Requirement string `json:"requirement"`
			CaseCount   int    `json:"caseCount"`
			Run         string `json:"run"`
			PassRate    int    `json:"passRate"`
			OpenBugs    int    `json:"openBugs"`
			Passed      int    `json:"passed"`
			Failed      int    `json:"failed"`
			Skipped     int    `json:"skipped"`
		} `json:"testing"`
	}
	mustJSON(t, rec.Body.Bytes(), &detail)
	if len(detail.Testing) != 1 || detail.Testing[0].Requirement != "REQ-001" || detail.Testing[0].CaseCount != 3 ||
		detail.Testing[0].Run != "TR-1" || detail.Testing[0].PassRate != 50 || detail.Testing[0].OpenBugs != 0 ||
		detail.Testing[0].Passed != 1 || detail.Testing[0].Failed != 1 || detail.Testing[0].Skipped != 1 {
		t.Fatalf("testing facts %+v", detail.Testing)
	}
}

func caseShop(t *testing.T) (http.Handler, *http.Cookie) {
	t.Helper()
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	cookie := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.80")
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("project %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"首版"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("version %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货","version":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("requirement %d %s", rec.Code, rec.Body.String())
	}
	return handler, cookie
}

func memberCookie(t *testing.T, handler http.Handler, admin *http.Cookie, email, name, role, ip string) *http.Cookie {
	t.Helper()
	body, err := json.Marshal(map[string]string{"email": email, "name": name, "password": "correct-horse-1"})
	if err != nil {
		t.Fatal(err)
	}
	rec := serve(handler, apiJSON(http.MethodPost, "/api/users", string(body), admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("user %d %s", rec.Code, rec.Body.String())
	}
	first := loginCookie(t, handler, email, "correct-horse-1", ip)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/me/password", `{"oldPassword":"correct-horse-1","password":"battery-staple"}`, first))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("password %d %s", rec.Code, rec.Body.String())
	}
	cookie := loginCookie(t, handler, email, "battery-staple", ip+"1")
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/members", fmt.Sprintf(`{"email":%q,"role":%q}`, email, role), admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("member %d %s", rec.Code, rec.Body.String())
	}
	return cookie
}
