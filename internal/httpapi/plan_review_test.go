package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestPlanHTTPErrorsNameTheItem(t *testing.T) {
	handler, admin := deskAdmin(t)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`)
	first := taskID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions/v1.0/tasks", `{"phase":"development","name":"开户","line":"收银","dueOn":"2026-12-08","wbs":"1.1"}`))
	second := taskID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions/v1.0/tasks", `{"phase":"development","name":"商品","line":"收银","dueOn":"2026-12-12","predecessors":["1.1 FS"]}`))
	expectField(t, handler, admin, http.MethodPatch, "/api/projects/shop/tasks/"+first, `{"dueOn":"12-20"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "body.dueOn", "12-20")
	expectField(t, handler, admin, http.MethodPatch, "/api/projects/shop/tasks/"+first, `{"startsOn":"2026-12-20","dueOn":"2026-12-04"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "body.startsOn", "2026-12-20")
	expectField(t, handler, admin, http.MethodPost, "/api/projects/shop/versions/v1.0/tasks", `{"phase":"development","name":"只有开始","startsOn":"2026-12-20"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "body.startsOn", "2026-12-20")
	expectField(t, handler, admin, http.MethodPatch, "/api/projects/shop/tasks/"+second, `{"predecessors":["9.9"]}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "body.predecessors[0]", "9.9")
	rec := serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/tasks/"+first, `{"predecessors":["1.2 FS"]}`, admin))
	got := decodeError(t, rec)
	if rec.Code != http.StatusConflict || got.Code != "PLAN_CYCLE" || !strings.Contains(got.Message, "→") {
		t.Fatalf("cycle %d %+v", rec.Code, got)
	}
	expectField(t, handler, admin, http.MethodPost, "/api/projects/shop/milestones", `{"version":"v1.0","name":"上线","date":"12-20"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "body.date", "12-20")
	expectField(t, handler, admin, http.MethodPost, "/api/projects/shop/milestones", `{"version":"v1.0","name":"上线","date":"2026-12-20","tasks":["v1.0/T99"]}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "body.tasks[0]", "v1.0/T99")
	line := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/plan-lines", `{"version":"v1.0","name":"后端"}`))
	expectField(t, handler, admin, http.MethodPatch, "/api/projects/shop/plan-lines/"+line, `{"after":"没有这条"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "body.after", "没有这条")
	sheet := `{"version":"v1.0","text":"需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期,WBS,主线,开始日期,前置\n,开发,甲,好,,,2026-12-20,1.1,收银,,9.9\n"}`
	expectField(t, handler, admin, http.MethodPost, "/api/projects/shop/task-imports/commit", sheet, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "body.lines[0].predecessors[0]", "9.9")
	cycle := `{"version":"v1.0","text":"需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期,WBS,主线,开始日期,前置\n,开发,甲,好,,,2026-12-20,1.1,收银,,1.2 FS\n,开发,乙,好,,,2026-12-21,1.2,收银,,1.1 FS\n"}`
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/task-imports/commit", cycle, admin))
	got = decodeError(t, rec)
	if rec.Code != http.StatusConflict || got.Code != "PLAN_CYCLE" || strings.Contains(got.Message, "第") || !strings.Contains(got.Message, "→") {
		t.Fatalf("import cycle %d %+v", rec.Code, got)
	}
	located := false
	for _, detail := range got.Details {
		if detail != nil && detail.Location == "body.lines[0].predecessors" && strings.Contains(detail.Message, "→") {
			located = true
		}
	}
	if !located {
		t.Fatalf("import cycle detail %+v", got)
	}
}

func expectField(t *testing.T, handler http.Handler, cookie *http.Cookie, method, path, body string, status int, code, location, message string) {
	t.Helper()
	rec := serve(handler, apiJSON(method, path, body, cookie))
	got := decodeError(t, rec)
	if rec.Code != status || got.Code != code {
		t.Fatalf("%s %s %d %+v, want %d %s", method, path, rec.Code, got, status, code)
	}
	for _, detail := range got.Details {
		if detail != nil && detail.Location == location && strings.Contains(detail.Message, message) {
			return
		}
	}
	t.Fatalf("missing %s %s in %+v", location, message, got)
}
