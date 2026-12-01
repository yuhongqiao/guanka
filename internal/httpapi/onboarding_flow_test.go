package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"guanka/internal/app"
)

// TestOnboardingFlow walks 产品全貌 §3 steps 1–2: open a project from the template,
// import a requirement and a dependency, record a phase that already passed, import a task, then close the window.
func TestOnboardingFlow(t *testing.T) {
	handler, _, _, admin := repoAdmin(t)
	var project struct {
		Code       string `json:"code"`
		Template   string `json:"template"`
		Onboarding bool   `json:"onboarding"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银","summary":"虚构门店","template":"zh-CN","onboarding":true}`), &project)
	if project.Code != "shop" || project.Template != "zh-CN" || !project.Onboarding {
		t.Fatalf("project %+v", project)
	}

	var phases []struct {
		Phase    string   `json:"phase"`
		Criteria []string `json:"criteria"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/phases", ""), &phases)
	if len(phases) == 0 || !strings.Contains(strings.Join(phases[0].Criteria, "\n"), "每条需求有编号和可检验的验收标准") {
		t.Fatalf("criteria %+v", phases)
	}
	assertTemplateZip(t, handler, admin, "shop")

	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"首版"}`)
	var requirement struct {
		Code   string `json:"code"`
		Source string `json:"source"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"结账","pool":true,"source":"import","body":"晚班结账","acceptance":"能打出小票"}`), &requirement)
	if requirement.Code != "REQ-001" || requirement.Source != "import" {
		t.Fatalf("requirement %+v", requirement)
	}
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/dependencies", `{"name":"收款接口","party":"北境银行","kind":"payment","needed":"测试商户号","requirements":["REQ-001"]}`)
	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/requirements/REQ-001", `{"confirmedBy":"林夏","confirmVia":"会议"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/REQ-001/move", `{"version":"v1.0","codes":["REQ-001"]}`)
	callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/repo", `{"url":"https://example.com/shop.git","convention":"zh","branch":"main","docDir":"docs"}`)

	before := getOnboarding(t, handler, admin, "shop")
	if !before.RepoBound || before.ImportedRequirements != 1 || before.Dependencies != 1 || before.BackfilledPhases != 0 || before.requirement("REQ-001").Version != "v1.0" || before.requirement("REQ-001").Source != "import" {
		t.Fatalf("before %+v", before)
	}
	row := before.phase("REQ-001", "requirement")
	body := `{"items":[{"requirement":"REQ-001","phase":"requirement","passedOn":"2026-11-20","evidence":"甲方 11-20 会议确认","rowVersion":` + itoa(row.RowVersion) + `}]}`
	var after onboardingJSON
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/onboarding/backfill", body), &after)
	passed := after.phase("REQ-001", "requirement")
	if passed.PassedOn != "2026-11-20" || !passed.Backfilled || after.BackfilledPhases != 1 {
		t.Fatalf("passed %+v", passed)
	}

	var board app.Board
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/board?version=v1.0", ""), &board)
	if len(board.Gates) == 0 || board.Gates[0].Phase != "requirement" || board.Gates[0].PassedOn != "2026-11-20" {
		t.Fatalf("board gates %+v", board.Gates)
	}
	var delivery app.Delivery
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery", ""), &delivery)
	if len(delivery.Items) != 1 || delivery.Items[0].Code != "REQ-001" || phasePassedOn(delivery.Items[0], "requirement") != "2026-11-20" || delivery.Items[0].Backfill != "" {
		t.Fatalf("delivery %+v", delivery.Items)
	}
	html := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=html", "", admin))
	if html.Code != http.StatusOK || !strings.Contains(html.Body.String(), "已通过") || !strings.Contains(html.Body.String(), "2026-11-20") {
		t.Fatalf("html %d %s", html.Code, html.Body.String())
	}
	csv := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=csv", "", admin))
	if csv.Code != http.StatusOK || !strings.Contains(csv.Body.String(), "已通过") || !strings.Contains(csv.Body.String(), "2026-11-20") {
		t.Fatalf("csv %d %s", csv.Code, csv.Body.String())
	}

	devBody := `{"items":[` +
		`{"requirement":"REQ-001","phase":"prototype","passedOn":"2026-11-21","evidence":"原型已看过","rowVersion":` + itoa(after.phase("REQ-001", "prototype").RowVersion) + `},` +
		`{"requirement":"REQ-001","phase":"design","passedOn":"2026-11-21","evidence":"方案已定","rowVersion":` + itoa(after.phase("REQ-001", "design").RowVersion) + `},` +
		`{"requirement":"REQ-001","phase":"development","passedOn":"2026-11-22","evidence":"代码已在仓库","rowVersion":` + itoa(after.phase("REQ-001", "development").RowVersion) + `}` +
		`]}`
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/onboarding/backfill", devBody), &after)
	if !after.phase("REQ-001", "development").Backfilled || after.BackfilledPhases != 4 {
		t.Fatalf("development %+v", after.phase("REQ-001", "development"))
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery", ""), &delivery)
	wantBackfill := "补录：2026-11-22，代码已在仓库"
	if len(delivery.Items) != 1 || delivery.Items[0].Backfill != wantBackfill || delivery.Items[0].DoneTasks != 0 {
		t.Fatalf("backfill delivery %+v", delivery.Items[0])
	}
	html = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=html", "", admin))
	if html.Code != http.StatusOK || !strings.Contains(html.Body.String(), wantBackfill) || strings.Contains(html.Body.String(), "任务 0") {
		t.Fatalf("backfill html %d %s", html.Code, html.Body.String())
	}
	csv = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=csv", "", admin))
	if csv.Code != http.StatusOK || !strings.Contains(csv.Body.String(), wantBackfill) {
		t.Fatalf("backfill csv %d %s", csv.Code, csv.Body.String())
	}

	// Prototype, design and development are already passed, so the imported task
	// has to land on a phase that still accepts work. A testing task does not
	// hide the development backfill.
	csvText := "需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期\nREQ-001,测试,画收银台,能点开结账页,,,"
	raw, err := json.Marshal(map[string]string{"version": "v1.0", "text": csvText})
	if err != nil {
		t.Fatal(err)
	}
	var preview app.TaskImport
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/task-imports", string(raw)), &preview)
	if len(preview.Lines) != 1 || !preview.Lines[0].OK || preview.Lines[0].Name != "画收银台" {
		t.Fatalf("preview %+v", preview.Lines)
	}
	var committed app.TaskImport
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/task-imports/commit", string(raw)), &committed)
	if len(committed.Tasks) != 1 || committed.Tasks[0].Name != "画收银台" || committed.Tasks[0].Phase != "testing" {
		t.Fatalf("tasks %+v", committed.Tasks)
	}
	if !strings.Contains(string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/tasks", "")), "画收银台") {
		t.Fatal("task list missed the imported task")
	}
	var afterTask app.Delivery
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery", ""), &afterTask)
	if afterTask.Items[0].Backfill != wantBackfill || afterTask.Items[0].DoneTasks != 0 {
		t.Fatalf("a testing task keeps the backfill %+v", afterTask.Items[0])
	}

	var finished onboardingJSON
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/onboarding/finish", `{}`), &finished)
	if finished.Onboarding || finished.BackfilledPhases != 4 || finished.ImportedRequirements != 1 || finished.Dependencies != 1 || !finished.RepoBound {
		t.Fatalf("finished %+v", finished)
	}
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/onboarding/backfill", `{"items":[{"requirement":"REQ-001","phase":"prototype","passedOn":"2026-11-21","evidence":"原型已看过","rowVersion":`+itoa(after.phase("REQ-001", "prototype").RowVersion)+`}]}`, http.StatusConflict, "ONBOARDING_CLOSED")
	assertTemplateZip(t, handler, admin, "shop")
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/board?version=v1.0", ""), &board)
	if board.Gates[0].PassedOn != "2026-11-20" {
		t.Fatalf("board after finish %+v", board.Gates[0])
	}
}

func phasePassedOn(item app.DeliveryItem, phase string) string {
	for _, one := range item.Phases {
		if one.Phase == phase {
			return one.PassedOn
		}
	}
	return ""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
