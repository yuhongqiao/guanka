package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestTaskPlanHTTP(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	cookie := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.70")

	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("project %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"首版","dates":{},"status":"open"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("version %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货","priority":"medium","version":"v1.0","pool":false,"docPath":"","ownerId":""}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("requirement %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/tasks", `{"phase":"requirement","name":"写标准","doneWhen":"可检验"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("task %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &created)

	rec = serve(handler, apiJSON(http.MethodGet, "/api/auth/me", "", cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("me %d %s", rec.Code, rec.Body.String())
	}
	var me struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &me)

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/tasks/"+created.ID+"/assign", `{"userId":"`+me.ID+`","agentId":""}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"in_progress"`) {
		t.Fatalf("assign %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/tasks/"+created.ID+"/efforts", `{"hours":2,"spentOn":"2026-11-01","remainingHours":5,"note":"写了"}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"spentHours":2`) {
		t.Fatalf("effort %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/tasks/"+created.ID, `{"priority":1,"dueOn":"2000-01-01"}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"overdue":true`) {
		t.Fatalf("patch %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/tasks?overdue=true", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), created.ID) {
		t.Fatalf("overdue list %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/tasks-export", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "code,name,requirement") {
		t.Fatalf("export %d %s", rec.Code, rec.Body.String())
	}
	body, err := json.Marshal(map[string]string{
		"version": "v1.0",
		"text":    "需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期\n,development,版本任务,完成,,,\nREQ-404,development,没有,完成,,,",
	})
	if err != nil {
		t.Fatal(err)
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/task-imports", string(body), cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"reason":"unknown_requirement"`) {
		t.Fatalf("preview %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/task-imports/commit", string(body), cookie))
	if rec.Code == http.StatusOK {
		t.Fatalf("bad commit stored rows: %s", rec.Body.String())
	}
}
