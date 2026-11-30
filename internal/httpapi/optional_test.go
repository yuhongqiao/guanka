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

func TestOptionalFieldsUseDefaults(t *testing.T) {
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
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"open"`) {
		t.Fatalf("version without dates %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("requirement %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Code     string `json:"code"`
		Version  string `json:"version"`
		Priority string `json:"priority"`
		DocPath  string `json:"docPath"`
	}
	mustJSON(t, rec.Body.Bytes(), &created)
	if created.Code != "REQ-001" || created.Version != "v1.0" || created.Priority != "medium" || created.DocPath == "" {
		t.Fatalf("created = %+v", created)
	}

	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/requirements/REQ-001", `{"priority":"high"}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"退货"`) || !strings.Contains(rec.Body.String(), `"priority":"high"`) {
		t.Fatalf("patch only priority %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/prototype/start", `{}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "PREVIOUS_PHASE_NOT_PASSED" {
		t.Fatalf("start without force %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/prototype/skip", `{"reason":"不做"}`, cookie))
	skipped := decodeError(t, rec)
	if rec.Code != http.StatusUnprocessableEntity || skipped.Code != "VALIDATION_FAILED" {
		t.Fatalf("skip without rowVersion %d %s", rec.Code, rec.Body.String())
	}
	foundVersion := false
	for _, detail := range skipped.Details {
		if detail != nil && detail.Location == "body.rowVersion" {
			foundVersion = true
		}
	}
	if !foundVersion {
		t.Fatalf("skip details %s", rec.Body.String())
	}

	me := serve(handler, apiJSON(http.MethodGet, "/api/auth/me", "", cookie))
	var user struct {
		ID string `json:"id"`
	}
	mustJSON(t, me.Body.Bytes(), &user)
	rec = serve(handler, apiJSON(http.MethodPut, "/api/projects/shop/phases/requirement", fmt.Sprintf(`{"passRule":"all","criteria":[],"approverIds":[%q]}`, user.ID), cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("phase %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews", `{"phase":"requirement","items":[{"requirement":"REQ-001"}]}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("review without optional fields %d %s", rec.Code, rec.Body.String())
	}
	var review struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &review)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews/"+review.ID+"/votes", `{"conclusion":"pass"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("vote without comment %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements/REQ-001", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"currentPhase":"prototype"`) {
		t.Fatalf("current phase %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/tasks", `{"phase":"prototype","name":"画退货页"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("task without doneWhen %d %s", rec.Code, rec.Body.String())
	}
	var task struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &task)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/tasks/"+task.ID+"/efforts", `{"hours":1}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("effort without spentOn %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/agents", `{"name":"助手"}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kind":"claude"`) || !strings.Contains(rec.Body.String(), `"role":"developer"`) {
		t.Fatalf("agent without kind %d %s", rec.Code, rec.Body.String())
	}
}
