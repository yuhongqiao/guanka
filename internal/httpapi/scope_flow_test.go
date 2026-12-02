package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/domain"
	"guanka/internal/store/storetest"
)

// TestScopeChangeFlow walks the second-walkthrough rules in one project:
// a version past the requirement gate, an appended requirement, a move out,
// a production release that opens the release phase, and a sprint that ends
// with the version.
func TestScopeChangeFlow(t *testing.T) {
	handler, svc, admin := scopeAdmin(t)
	me := decodeID(t, callOK(t, handler, admin, http.MethodGet, "/api/auth/me", ""))
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银","summary":"虚构门店"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"收银上线"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"结账","version":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/phases/requirement", fmt.Sprintf(
		`{"passRule":"all","criteria":["说得清"],"approverIds":[%q]}`, me))
	passReview(t, handler, admin, "requirement", "REQ-001")

	developer := account(t, handler, admin, "dev@example.com", "开发", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"dev@example.com","role":"developer"}`)
	business := account(t, handler, admin, "biz@example.com", "业务", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"biz@example.com","role":"business"}`)
	bizID := decodeID(t, callOK(t, handler, business, http.MethodGet, "/api/auth/me", ""))

	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements",
		`{"name":"没选","version":"v1.0"}`, http.StatusConflict, "JOIN_REQUIRED")
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements",
		`{"name":"变更没原因","version":"v1.0","join":"change"}`, http.StatusConflict, "REASON_REQUIRED")
	expectCode(t, handler, developer, http.MethodPost, "/api/projects/shop/requirements",
		`{"name":"开发来加","version":"v1.0","join":"change","reason":"客户临时要"}`, http.StatusForbidden, "FORBIDDEN")
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements",
		`{"name":"新需求还停在本版","version":"v1.0","join":"new"}`, http.StatusConflict, "STATUS_NOT_ALLOWED")

	added := requirementBody(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements",
		`{"name":"退货","version":"v1.0","join":"change","reason":"客户临时要退货"}`))
	if added.Code != "REQ-002" || !added.Appended || added.AppendReason != "客户临时要退货" || added.Version != "v1.0" {
		t.Fatalf("appended %+v", added)
	}
	board := boardBody(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/board?version=v1.0", ""))
	requirementGate := gateOf(board, "requirement")
	if requirementGate.Status != "passed" || requirementGate.Appended != 1 || requirementGate.Passed != 1 || requirementGate.Total != 1 {
		t.Fatalf("gate stayed passed with the append excluded: %+v", board.Gates)
	}
	if row := boardRow(board, "REQ-002"); !row.Appended || row.AppendReason != "客户临时要退货" {
		t.Fatalf("board row %+v", row)
	}
	history := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions/v1.0/plan-changes", ""))
	if !strings.Contains(history, `"kind":"scope"`) || !strings.Contains(history, `"action":"add"`) || !strings.Contains(history, "REQ-002") || !strings.Contains(history, "客户临时要退货") || !strings.Contains(history, `"fromKind":"new"`) || strings.Contains(history, "需求池") || strings.Contains(history, `"fromVersion"`) {
		t.Fatalf("plan change %s", history)
	}
	decisions := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/decisions", ""))
	if !strings.Contains(decisions, "范围变更：加入 REQ-002") || !strings.Contains(decisions, "需求池 → v1.0") {
		t.Fatalf("decision %s", decisions)
	}
	beforeAgent := strings.Count(decisions, "范围变更：")

	created := struct {
		Token string `json:"token"`
	}{}
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/agents", `{"name":"店员","kind":"other","role":"developer"}`), &created)
	actor, project, err := svc.AuthenticateAgent(t.Context(), created.Token)
	if err != nil || project != "shop" {
		t.Fatal(err)
	}
	placed, err := svc.RegisterRequirement(t.Context(), actor, project, app.RequirementInput{
		Version: "v1.0", Name: "AI 想加的", Join: "change", Reason: "AI 自己决定",
	})
	if err != nil || placed.Code != "REQ-003" || placed.Version != "" || placed.Appended || placed.PlacementNote != "由项目经理决定是否加入本版本" {
		t.Fatalf("agent placement %+v %v", placed, err)
	}
	_, err = svc.MoveRequirements(t.Context(), actor, project, []string{"REQ-003"}, "v1.0", "想加回去")
	var violation *domain.Violation
	if !errors.As(err, &violation) || violation.Code != domain.CodeForbidden {
		t.Fatalf("agent move %v", err)
	}
	afterAgent := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/decisions", ""))
	if strings.Count(afterAgent, "范围变更：") != beforeAgent {
		t.Fatalf("agent wrote a scope decision: %s", afterAgent)
	}
	pool := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/requirements?pool=true", ""))
	if !strings.Contains(pool, "REQ-003") {
		t.Fatalf("backlog %s", pool)
	}

	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/REQ-002/move",
		`{"version":""}`, http.StatusConflict, "REASON_REQUIRED")
	expectCode(t, handler, developer, http.MethodPost, "/api/projects/shop/requirements/REQ-002/move",
		`{"version":"","reason":"这版不做了"}`, http.StatusForbidden, "FORBIDDEN")
	moved := requirementBody(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/REQ-002/move",
		`{"version":"","reason":"这版不做了"}`))
	if moved.Version != "" || moved.Appended {
		t.Fatalf("moved out %+v", moved)
	}
	decisions = string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/decisions", ""))
	if !strings.Contains(decisions, "范围变更：移出 REQ-002") || !strings.Contains(decisions, "v1.0 → 需求池") {
		t.Fatalf("remove decision %s", decisions)
	}

	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/bugs", fmt.Sprintf(
		`{"title":"小票重叠","steps":"连续打两张","severity":3,"priority":3,"kind":"code","version":"v1.0","requirement":"REQ-001","userId":%q}`, me))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/dependencies", `{"name":"收款接口","party":"北境银行","kind":"payment","needed":"测试商户号","requirements":["REQ-001"]}`)

	rawDelivery := callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery", "")
	var list deliveryView
	mustJSON(t, rawDelivery, &list)
	if list.BaselineLine != "需求说明 — · 原型 — · 开发方案 — · 测试方案 —" {
		t.Fatalf("baseline line %q", list.BaselineLine)
	}
	if len(list.Removed) != 1 || list.Removed[0].Code != "REQ-002" || list.Removed[0].To != "需求池" || list.Removed[0].Reason != "这版不做了" {
		t.Fatalf("removed %+v", list.Removed)
	}
	if len(list.Leftovers.Removed) != 1 || list.Leftovers.Removed[0].Code != "REQ-002" || len(list.Leftovers.Bugs) != 1 || list.Leftovers.Bugs[0].Name != "小票重叠" || len(list.Leftovers.Dependencies) != 1 || list.Leftovers.Dependencies[0].Name != "收款接口" {
		t.Fatalf("leftovers %+v", list.Leftovers)
	}
	for _, item := range list.Items {
		if item.Code == "REQ-002" {
			t.Fatal("moved requirement is still on the list")
		}
	}
	html := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=html", "", admin))
	page := html.Body.String()
	for _, want := range []string{"本版本移出的需求", "REQ-002", "这版不做了", "需求池", "遗留", "小票重叠", "收款接口", "乙方签字", "甲方签字", "需求说明 — · 原型 — · 开发方案 — · 测试方案 —"} {
		if !strings.Contains(page, want) {
			t.Fatalf("html missing %s", want)
		}
	}
	csv := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=csv", "", admin))
	csvText := csv.Body.String()
	if !strings.HasPrefix(csvText, "\uFEFF需求编号") || !strings.Contains(csvText, "本版本移出的需求") || !strings.Contains(csvText, "REQ-002") || !strings.Contains(csvText, "遗留") || !strings.Contains(csvText, "需求说明 — · 原型 — · 开发方案 — · 测试方案 —") {
		t.Fatalf("csv %s", csvText)
	}
	board = boardBody(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/board?version=v1.0", ""))
	afterMove := gateOf(board, "requirement")
	if afterMove.Status != "passed" || afterMove.Appended != 0 || afterMove.Passed != 1 || afterMove.Total != 1 {
		t.Fatalf("gate after the move %+v", board.Gates)
	}

	var started struct {
		Started []struct {
			Code string `json:"code"`
		} `json:"started"`
		Failed []struct {
			Code   string `json:"code"`
			Error  string `json:"error"`
			Status string `json:"status"`
		} `json:"failed"`
	}
	startRaw := callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/start-next", `{"codes":["REQ-001","REQ-404"]}`)
	if strings.Contains(string(startRaw), "that requirement is not in this project") {
		t.Fatalf("start next returned a rule sentence: %s", startRaw)
	}
	mustJSON(t, startRaw, &started)
	if len(started.Started) != 1 || started.Started[0].Code != "REQ-001" || len(started.Failed) != 1 || started.Failed[0].Code != "REQ-404" || started.Failed[0].Error != "NOT_FOUND" || started.Failed[0].Status != "" {
		t.Fatalf("start next %+v", started)
	}
	var again struct {
		Failed []struct {
			Code   string `json:"code"`
			Error  string `json:"error"`
			Status string `json:"status"`
		} `json:"failed"`
	}
	againRaw := callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/start-next", `{"codes":["REQ-001"]}`)
	if strings.Contains(string(againRaw), "the current phase has already started") {
		t.Fatalf("start next returned a rule sentence: %s", againRaw)
	}
	mustJSON(t, againRaw, &again)
	if len(again.Failed) != 1 || again.Failed[0].Code != "REQ-001" || again.Failed[0].Error != "PHASE_ALREADY_STARTED" || again.Failed[0].Status != "in_progress" {
		t.Fatalf("already started %+v", again.Failed)
	}
	req := callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/requirements/REQ-001", "")
	if phaseStatusOf(t, req, "prototype") != "in_progress" || phaseStatusOf(t, req, "requirement") != "passed" {
		t.Fatalf("prototype did not start %s", req)
	}

	var task struct {
		ID         string `json:"id"`
		RowVersion int    `json:"rowVersion"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/REQ-001/tasks", `{"phase":"prototype","name":"画原型"}`), &task)
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/tasks/"+task.ID+"/assign", fmt.Sprintf(`{"userId":%q}`, bizID), admin))
	assignErr := decodeError(t, rec)
	if rec.Code != http.StatusConflict || assignErr.Code != "ASSIGNEE_CANNOT_WORK" || assignErr.Message != "业务 has the business role and cannot work on prototype-phase tasks" {
		t.Fatalf("assign %d %s", rec.Code, rec.Body.String())
	}
	details := map[string]string{}
	for _, detail := range assignErr.Details {
		details[detail.Location] = detail.Message
	}
	if details["name"] != "业务" || details["role"] != "business" || details["phase"] != "prototype" {
		t.Fatalf("assign details %+v", assignErr.Details)
	}

	var sprint struct {
		ID         string `json:"id"`
		Code       string `json:"code"`
		RowVersion int    `json:"rowVersion"`
		Status     string `json:"status"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/sprints", `{"version":"v1.0","name":"第一周","goal":"收银"}`), &sprint)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/sprints/"+sprint.ID+"/items", fmt.Sprintf(`{"addTasks":[%q]}`, task.ID))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/sprints/"+sprint.ID+"/start", fmt.Sprintf(`{"rowVersion":%d}`, sprint.RowVersion))
	open := versionOf(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions", ""), "v1.0")
	if !open.RequirementPassed || len(open.ActiveSprints) != 1 || open.ActiveSprints[0].Code != sprint.Code || open.ActiveSprints[0].OpenTasks != 1 {
		t.Fatalf("active sprint %+v", open)
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"status":"closed"}`, admin))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "SPRINTS_UNFINISHED" || !strings.Contains(decodeError(t, rec).Message, sprint.Code+": 1 tasks, 0 bugs") {
		t.Fatalf("close %d %s", rec.Code, rec.Body.String())
	}

	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/tasks/"+task.ID+"/cancel", fmt.Sprintf(`{"rowVersion":%d,"reason":"这版不做原型"}`, task.RowVersion))
	ready := versionOf(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions", ""), "v1.0")
	if len(ready.ActiveSprints) != 1 || ready.ActiveSprints[0].OpenTasks != 0 || ready.ActiveSprints[0].OpenBugs != 0 {
		t.Fatalf("sprint still listed %+v", ready.ActiveSprints)
	}
	for _, phase := range []string{"prototype", "design", "development", "testing"} {
		req = callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/"+phase+"/skip",
			fmt.Sprintf(`{"rowVersion":%d,"reason":"这版先不上这关"}`, phaseVersion(t, req, phase)))
	}

	prod := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/environments", `{"name":"生产环境","purpose":"production","url":"https://shop.example.com"}`))
	testEnv := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/environments", `{"name":"测试环境","purpose":"test","url":"https://test.example.com"}`))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(
		`{"environmentId":%q,"commit":"failed1","result":"failed","version":"v1.0","requirements":["REQ-001"]}`, prod))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(
		`{"environmentId":%q,"commit":"testok1","result":"success","version":"v1.0","requirements":["REQ-001"]}`, testEnv))
	req = callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/requirements/REQ-001", "")
	if phaseStatusOf(t, req, "release") != "not_started" {
		t.Fatalf("release started too early %s", req)
	}
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(
		`{"environmentId":%q,"commit":"prodok1","result":"success","version":"v1.0","requirements":["REQ-001"]}`, prod))
	req = callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/requirements/REQ-001", "")
	if phaseStatusOf(t, req, "release") != "in_progress" {
		t.Fatalf("release did not start %s", req)
	}
	activity := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/activity", ""))
	if !strings.Contains(activity, "phase.started") {
		t.Fatalf("activity %s", activity)
	}

	callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/phases/release", fmt.Sprintf(
		`{"passRule":"all","criteria":["能上线"],"approverIds":[%q]}`, me))
	reviewID := passReviewOpen(t, handler, admin, "release", "REQ-001")
	report := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/reviews/"+reviewID+"/report", "", admin))
	if report.Code != http.StatusOK || !strings.Contains(report.Body.String(), "版本遗留") || !strings.Contains(report.Body.String(), "REQ-002") || !strings.Contains(report.Body.String(), "小票重叠") {
		t.Fatalf("release report %d %s", report.Code, report.Body.String())
	}
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/reviews/"+reviewID+"/withdraw", `{}`)
	req = callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/requirements/REQ-001", "")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/release/skip",
		fmt.Sprintf(`{"rowVersion":%d,"reason":"这版先不上线"}`, phaseVersion(t, req, "release")))

	closed := versionBodyOne(t, callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"status":"closed"}`))
	if closed.Status != "closed" || len(closed.ActiveSprints) != 0 {
		t.Fatalf("closed %+v", closed)
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/sprints/"+sprint.ID, ""), &sprint)
	if sprint.Status != "closed" {
		t.Fatalf("sprint %s", sprint.Status)
	}

	supplement := requirementBody(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements",
		`{"name":"补充小票抬头","pool":true,"related":"REQ-001","relation":"supplement","affectedDocs":["requirements"]}`))
	if supplement.Related != "REQ-001" || supplement.Relation != "supplement" || len(supplement.AffectedDocs) != 1 || supplement.AffectedDocs[0] != "requirements" || supplement.Version != "" {
		t.Fatalf("supplement %+v", supplement)
	}
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements",
		`{"name":"不能进关闭版","version":"v1.0","join":"change","reason":"还想加"}`, http.StatusConflict, "VERSION_CLOSED")
}

// TestPlanChangeFromPool checks a backlog move. The plan change names the
// source as pool and leaves the version fields empty of any Chinese label.
func TestPlanChangeFromPool(t *testing.T) {
	handler, _, admin := scopeAdmin(t)
	me := decodeID(t, callOK(t, handler, admin, http.MethodGet, "/api/auth/me", ""))
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银","summary":"虚构门店"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"收银上线"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"结账","version":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/phases/requirement", fmt.Sprintf(
		`{"passRule":"all","criteria":["说得清"],"approverIds":[%q]}`, me))
	passReview(t, handler, admin, "requirement", "REQ-001")

	pooled := requirementBody(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"排队","pool":true}`))
	if pooled.Code != "REQ-002" || pooled.Version != "" {
		t.Fatalf("pool %+v", pooled)
	}
	moved := requirementBody(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/REQ-002/move",
		`{"version":"v1.0","reason":"排进这版"}`))
	if moved.Version != "v1.0" || !moved.Appended {
		t.Fatalf("moved %+v", moved)
	}

	raw := callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions/v1.0/plan-changes", "")
	if strings.Contains(string(raw), "需求池") || strings.Contains(string(raw), `"fromVersion"`) {
		t.Fatalf("plan change used a Chinese source: %s", raw)
	}
	var history struct {
		Items []struct {
			Kind         string   `json:"kind"`
			Action       string   `json:"action"`
			FromKind     string   `json:"fromKind"`
			FromVersion  string   `json:"fromVersion"`
			ToVersion    string   `json:"toVersion"`
			Requirements []string `json:"requirements"`
		} `json:"items"`
	}
	mustJSON(t, raw, &history)
	if len(history.Items) != 1 {
		t.Fatalf("plan changes %+v", history.Items)
	}
	item := history.Items[0]
	if item.Kind != "scope" || item.Action != "add" || item.FromKind != "pool" || item.FromVersion != "" || item.ToVersion != "v1.0" || len(item.Requirements) != 1 || item.Requirements[0] != "REQ-002" {
		t.Fatalf("pool source %+v", item)
	}
}

func scopeAdmin(t *testing.T) (http.Handler, *app.Service, *http.Cookie) {
	t.Helper()
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	return handler, svc, loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.81")
}

type requirementView struct {
	Code          string   `json:"code"`
	Version       string   `json:"version"`
	Appended      bool     `json:"appended"`
	AppendReason  string   `json:"appendReason"`
	Related       string   `json:"related"`
	Relation      string   `json:"relation"`
	AffectedDocs  []string `json:"affectedDocs"`
	PlacementNote string   `json:"placementNote"`
}

func requirementBody(t *testing.T, raw []byte) requirementView {
	t.Helper()
	var body requirementView
	mustJSON(t, raw, &body)
	return body
}

type boardView struct {
	Gates []struct {
		Phase    string `json:"phase"`
		Status   string `json:"status"`
		Appended int    `json:"appended"`
		Passed   int    `json:"passed"`
		Total    int    `json:"total"`
	} `json:"gates"`
	Requirements []struct {
		Code         string `json:"code"`
		Appended     bool   `json:"appended"`
		AppendReason string `json:"appendReason"`
	} `json:"requirements"`
}

func boardBody(t *testing.T, raw []byte) boardView {
	t.Helper()
	var body boardView
	mustJSON(t, raw, &body)
	return body
}

func gateOf(board boardView, phase string) (out struct {
	Phase    string
	Status   string
	Appended int
	Passed   int
	Total    int
}) {
	for _, gate := range board.Gates {
		if gate.Phase == phase {
			out.Phase = gate.Phase
			out.Status = gate.Status
			out.Appended = gate.Appended
			out.Passed = gate.Passed
			out.Total = gate.Total
		}
	}
	return out
}

func boardRow(board boardView, code string) (out struct {
	Code         string
	Appended     bool
	AppendReason string
}) {
	for _, row := range board.Requirements {
		if row.Code == code {
			out.Code = row.Code
			out.Appended = row.Appended
			out.AppendReason = row.AppendReason
		}
	}
	return out
}

type deliveryView struct {
	BaselineLine string `json:"baselineLine"`
	Items        []struct {
		Code string `json:"code"`
	} `json:"items"`
	Removed []struct {
		Code   string `json:"code"`
		To     string `json:"to"`
		Reason string `json:"reason"`
	} `json:"removed"`
	Leftovers struct {
		Bugs []struct {
			Name string `json:"name"`
		} `json:"bugs"`
		Dependencies []struct {
			Name string `json:"name"`
		} `json:"dependencies"`
		Removed []struct {
			Code string `json:"code"`
		} `json:"removed"`
	} `json:"leftovers"`
}

type versionSnap struct {
	Code              string `json:"code"`
	Status            string `json:"status"`
	RequirementPassed bool   `json:"requirementPassed"`
	ActiveSprints     []struct {
		Code      string `json:"code"`
		OpenTasks int    `json:"openTasks"`
		OpenBugs  int    `json:"openBugs"`
	} `json:"activeSprints"`
}

func versionOf(t *testing.T, raw []byte, code string) versionSnap {
	t.Helper()
	var page struct {
		Items []versionSnap `json:"items"`
	}
	mustJSON(t, raw, &page)
	for _, item := range page.Items {
		if item.Code == code {
			return item
		}
	}
	t.Fatalf("version %s missing in %s", code, raw)
	return versionSnap{}
}

func versionBodyOne(t *testing.T, raw []byte) versionSnap {
	t.Helper()
	var body versionSnap
	mustJSON(t, raw, &body)
	return body
}
