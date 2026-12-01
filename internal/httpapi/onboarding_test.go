package httpapi

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestOnboardingAPI(t *testing.T) {
	handler, _, _, admin := repoAdmin(t)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银","template":"zh-CN","onboarding":true}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"quiet","name":"静室"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/quiet/versions", `{"code":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"结账","pool":true,"source":"import","body":"晚班结账","acceptance":"能打出小票"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/quiet/requirements", `{"name":"结账","version":"v1.0"}`)

	var created struct {
		Template   string `json:"template"`
		Onboarding bool   `json:"onboarding"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop", ""), &created)
	if created.Template != "zh-CN" || !created.Onboarding {
		t.Fatalf("project %+v", created)
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/quiet", ""), &created)
	if created.Template != "zh-CN" || created.Onboarding {
		t.Fatalf("default project %+v", created)
	}

	var templates struct {
		Items []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Directory string `json:"directory"`
		} `json:"items"`
		Total int `json:"total"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/templates", ""), &templates)
	if templates.Total != 1 || len(templates.Items) != 1 || templates.Items[0].ID != "zh-CN" || templates.Items[0].Directory != "zh" || templates.Items[0].Name == "" {
		t.Fatalf("templates %+v", templates)
	}
	expectCode(t, handler, nil, http.MethodGet, "/api/templates", "", http.StatusUnauthorized, "UNAUTHENTICATED")
	expectCode(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"later","name":"晚班","template":"en"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")

	var phases []struct {
		Phase    string   `json:"phase"`
		PassRule string   `json:"passRule"`
		Criteria []string `json:"criteria"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/phases", ""), &phases)
	if len(phases) != 6 || phases[0].Phase != "requirement" || phases[0].PassRule != "all" || !strings.Contains(strings.Join(phases[0].Criteria, " "), "每条需求有编号和可检验的验收标准") {
		t.Fatalf("phases %+v", phases)
	}

	dev := account(t, handler, admin, "dev@example.com", "开发", "user")
	guest := account(t, handler, admin, "guest@example.com", "访客", "user")
	outsider := account(t, handler, admin, "out@example.com", "外人", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"dev@example.com","role":"developer"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"guest@example.com","role":"guest"}`)

	expectCode(t, handler, nil, http.MethodGet, "/api/projects/shop/onboarding", "", http.StatusUnauthorized, "UNAUTHENTICATED")
	expectCode(t, handler, outsider, http.MethodGet, "/api/projects/shop/onboarding", "", http.StatusNotFound, "NOT_FOUND")
	expectCode(t, handler, nil, http.MethodGet, "/api/projects/shop/repo-template", "", http.StatusUnauthorized, "UNAUTHENTICATED")
	expectCode(t, handler, outsider, http.MethodGet, "/api/projects/shop/repo-template", "", http.StatusNotFound, "NOT_FOUND")

	view := getOnboarding(t, handler, admin, "shop")
	if !view.Onboarding || view.Template != "zh-CN" || view.PublicURL != "http://localhost:3000" || view.RepoBound || view.ImportedRequirements != 1 {
		t.Fatalf("window %+v", view)
	}
	if !strings.Contains(view.Instructions, "GUANKA_TOKEN") || !strings.Contains(view.Instructions, "create_requirement") || !strings.Contains(view.Instructions, "import") || !strings.Contains(view.Instructions, "create_dependency") || !strings.Contains(view.Instructions, "create_task") {
		t.Fatalf("instructions %s", view.Instructions)
	}
	if !hasAction(view.AllowedActions, "download") || !hasAction(view.AllowedActions, "backfill") || !hasAction(view.AllowedActions, "finish") {
		t.Fatalf("actions %+v", view.AllowedActions)
	}
	reqPhase := view.phase("REQ-001", "requirement")
	if reqPhase.Status != "in_progress" || reqPhase.RowVersion != 1 || reqPhase.PassedOn != "" || view.requirement("REQ-001").Version != "" {
		t.Fatalf("phase %+v", reqPhase)
	}

	item := func(phase, passedOn, evidence string, version int) string {
		return fmt.Sprintf(`{"requirement":"REQ-001","phase":%q,"passedOn":%q,"evidence":%q,"rowVersion":%d}`, phase, passedOn, evidence, version)
	}
	post := func(project, body string, status int, code string) {
		t.Helper()
		expectCode(t, handler, admin, http.MethodPost, "/api/projects/"+project+"/onboarding/backfill", body, status, code)
	}
	post("shop", `{"items":[]}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	post("shop", `{"items":[{"requirement":"REQ-001","phase":"requirement","passedOn":"later","evidence":"会议","rowVersion":1}]}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	post("shop", `{"items":[{"requirement":"REQ-001","phase":"requirement","passedOn":"","evidence":"会议","rowVersion":1}]}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	post("shop", `{"items":[`+item("requirement", "2026-11-20", "会议", 0)+`]}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	post("shop", `{"items":[`+item("requirement", "2026-11-20", strings.Repeat("证", 501), 1)+`]}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	post("shop", `{"items":[`+item("requirement", "2026-11-20", "会议", 1)+`,`+item("requirement", "2026-11-20", "另一份", 1)+`]}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	post("shop", `{"items":[{"requirement":"","phase":"requirement","passedOn":"2026-11-20","evidence":"会议","rowVersion":1}]}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	post("shop", `{"items":[{"requirement":"REQ-001","phase":"later","passedOn":"2026-11-20","evidence":"会议","rowVersion":1}]}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")

	valid := `{"items":[` + item("requirement", "2026-11-20", "甲方 11-20 会议确认", 1) + `]}`
	expectCode(t, handler, dev, http.MethodPost, "/api/projects/shop/onboarding/backfill", valid, http.StatusForbidden, "FORBIDDEN")
	expectCode(t, handler, guest, http.MethodPost, "/api/projects/shop/onboarding/backfill", valid, http.StatusForbidden, "FORBIDDEN")
	expectCode(t, handler, outsider, http.MethodPost, "/api/projects/shop/onboarding/backfill", valid, http.StatusNotFound, "NOT_FOUND")
	expectCode(t, handler, nil, http.MethodPost, "/api/projects/shop/onboarding/backfill", valid, http.StatusUnauthorized, "UNAUTHENTICATED")

	post("shop", `{"items":[{"requirement":"REQ-404","phase":"requirement","passedOn":"2026-11-20","evidence":"会议","rowVersion":1}]}`, http.StatusNotFound, "NOT_FOUND")
	post("shop", valid, http.StatusConflict, "STATUS_NOT_ALLOWED")
	post("quiet", `{"items":[{"requirement":"REQ-001","phase":"requirement","passedOn":"2026-11-20","evidence":"会议","rowVersion":1}]}`, http.StatusConflict, "ONBOARDING_CLOSED")

	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/requirements/REQ-001", `{"confirmedBy":"林夏","confirmVia":"会议"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/REQ-001/move", `{"version":"v1.0","codes":["REQ-001"]}`)
	post("shop", `{"items":[`+item("requirement", "2026-11-20", "   ", 1)+`]}`, http.StatusConflict, "EVIDENCE_REQUIRED")
	post("shop", `{"items":[`+item("requirement", "2099-01-01", "甲方 11-20 会议确认", 1)+`]}`, http.StatusConflict, "STATUS_NOT_ALLOWED")
	post("shop", `{"items":[`+item("prototype", "2026-11-20", "甲方 11-20 会议确认", 1)+`]}`, http.StatusConflict, "PREVIOUS_PHASE_NOT_PASSED")
	post("shop", `{"items":[`+item("requirement", "2026-11-20", "甲方 11-20 会议确认", 9)+`]}`, http.StatusConflict, "CONFLICT")

	var saved onboardingJSON
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/onboarding/backfill", valid), &saved)
	got := saved.phase("REQ-001", "requirement")
	if got.Status != "passed" || got.PassedOn != "2026-11-20" || !got.Backfilled || got.RowVersion != 2 || saved.BackfilledPhases != 1 || saved.requirement("REQ-001").Version != "v1.0" {
		t.Fatalf("backfill %+v counts %d", got, saved.BackfilledPhases)
	}
	post("shop", valid, http.StatusConflict, "CONFLICT")
	post("shop", `{"items":[`+item("requirement", "2026-11-20", "甲方 11-20 会议确认", 2)+`]}`, http.StatusConflict, "STATUS_NOT_ALLOWED")

	decisions := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/decisions", ""))
	if !strings.Contains(decisions, "补录 REQ-001 的需求阶段") || !strings.Contains(decisions, "甲方 11-20 会议确认") || !strings.Contains(decisions, "通过日期 2026-11-20") {
		t.Fatalf("decision %s", decisions)
	}
	activity := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/activity?limit=200", ""))
	if !strings.Contains(activity, `"action":"phase.backfilled"`) {
		t.Fatalf("activity %s", activity)
	}

	expectCode(t, handler, dev, http.MethodPost, "/api/projects/shop/onboarding/finish", `{}`, http.StatusForbidden, "FORBIDDEN")
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/onboarding/finish", `{}`), &saved)
	if saved.Onboarding || hasAction(saved.AllowedActions, "backfill") || !hasAction(saved.AllowedActions, "download") || saved.BackfilledPhases != 1 || saved.phase("REQ-001", "requirement").PassedOn != "2026-11-20" {
		t.Fatalf("finished %+v", saved)
	}
	if !strings.Contains(string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/activity?limit=200", "")), `"action":"onboarding.finished"`) {
		t.Fatal("finish was not recorded")
	}
	post("shop", `{"items":[{"requirement":"REQ-001","phase":"prototype","passedOn":"2026-11-21","evidence":"原型已看过","rowVersion":1}]}`, http.StatusConflict, "ONBOARDING_CLOSED")
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/onboarding/finish", `{}`, http.StatusConflict, "ONBOARDING_CLOSED")

	for _, who := range []*http.Cookie{admin, dev, guest} {
		assertTemplateZip(t, handler, who, "shop")
	}
}

type onboardingJSON struct {
	Onboarding           bool     `json:"onboarding"`
	Template             string   `json:"template"`
	PublicURL            string   `json:"publicUrl"`
	Instructions         string   `json:"instructions"`
	RepoBound            bool     `json:"repoBound"`
	ImportedRequirements int      `json:"importedRequirements"`
	BackfilledPhases     int      `json:"backfilledPhases"`
	Dependencies         int      `json:"dependencies"`
	AllowedActions       []string `json:"allowedActions"`
	Requirements         []struct {
		Code    string `json:"code"`
		Name    string `json:"name"`
		Version string `json:"version"`
		Source  string `json:"source"`
		Phases  []struct {
			Phase      string `json:"phase"`
			Status     string `json:"status"`
			PassedOn   string `json:"passedOn"`
			RowVersion int    `json:"rowVersion"`
			Backfilled bool   `json:"backfilled"`
		} `json:"phases"`
	} `json:"requirements"`
}

func (o onboardingJSON) requirement(code string) (out struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Source  string `json:"source"`
	Phases  []struct {
		Phase      string `json:"phase"`
		Status     string `json:"status"`
		PassedOn   string `json:"passedOn"`
		RowVersion int    `json:"rowVersion"`
		Backfilled bool   `json:"backfilled"`
	} `json:"phases"`
}) {
	for _, item := range o.Requirements {
		if item.Code == code {
			return item
		}
	}
	return out
}

func (o onboardingJSON) phase(code, phase string) struct {
	Phase      string `json:"phase"`
	Status     string `json:"status"`
	PassedOn   string `json:"passedOn"`
	RowVersion int    `json:"rowVersion"`
	Backfilled bool   `json:"backfilled"`
} {
	for _, item := range o.requirement(code).Phases {
		if item.Phase == phase {
			return item
		}
	}
	return struct {
		Phase      string `json:"phase"`
		Status     string `json:"status"`
		PassedOn   string `json:"passedOn"`
		RowVersion int    `json:"rowVersion"`
		Backfilled bool   `json:"backfilled"`
	}{}
}

func getOnboarding(t *testing.T, handler http.Handler, cookie *http.Cookie, project string) onboardingJSON {
	t.Helper()
	var view onboardingJSON
	mustJSON(t, callOK(t, handler, cookie, http.MethodGet, "/api/projects/"+project+"/onboarding", ""), &view)
	return view
}

func assertTemplateZip(t *testing.T, handler http.Handler, cookie *http.Cookie, project string) {
	t.Helper()
	rec := serve(handler, apiJSON(http.MethodGet, "/api/projects/"+project+"/repo-template", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "application/zip") || !strings.Contains(rec.Header().Get("Content-Disposition"), project+`-template.zip`) {
		t.Fatalf("zip %d %s %s", rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Content-Disposition"))
	}
	files := readZip(t, rec.Body.Bytes())
	if _, ok := files["template.json"]; ok {
		t.Fatal("template.json was packed")
	}
	agents := files["AGENTS.md"]
	if !strings.Contains(agents, "进度与验收（本项目由 Guanka 管理）") {
		t.Fatalf("agents %s", agents)
	}
	mcp := files[".mcp.json"]
	if !strings.Contains(mcp, "http://localhost:3000/mcp") || !strings.Contains(mcp, "${GUANKA_TOKEN}") || strings.Contains(mcp, "correct-horse") {
		t.Fatalf("mcp %s", mcp)
	}
	readme := files["docs/README.md"]
	if !strings.Contains(readme, "http://localhost:3000/projects/"+project) {
		t.Fatalf("readme %s", readme)
	}
	for _, dir := range []string{"0_管理", "1_需求", "2_原型", "3_方案", "4_开发", "5_测试", "6_上线"} {
		if strings.TrimSpace(files["docs/"+dir+"/README.md"]) == "" {
			t.Fatalf("missing docs/%s", dir)
		}
	}
}

func readZip(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, file := range reader.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[file.Name] = string(body)
	}
	return out
}
