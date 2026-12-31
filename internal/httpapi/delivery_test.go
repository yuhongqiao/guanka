package httpapi

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestDeliveryAPI(t *testing.T) {
	handler, admin := deskAdmin(t)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"首版","dates":{"development":"2026-12-01"}}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"结账","version":"v1.0"}`)

	outsider := account(t, handler, admin, "out@example.com", "外人", "user")
	expectCode(t, handler, outsider, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery", "", http.StatusNotFound, "NOT_FOUND")
	expectCode(t, handler, nil, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=html", "", http.StatusUnauthorized, "UNAUTHENTICATED")

	developer := account(t, handler, admin, "dev@example.com", "开发", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"dev@example.com","role":"developer"}`)
	if !strings.Contains(string(callOK(t, handler, developer, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery", "")), `"code":"REQ-001"`) {
		t.Fatal("developer cannot read the delivery list")
	}
	expectCode(t, handler, developer, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"development":"2026-12-08"},"reason":"想改"}`, http.StatusForbidden, "FORBIDDEN")

	guest := account(t, handler, admin, "guest@example.com", "访客", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"guest@example.com","role":"guest"}`)
	callOK(t, handler, guest, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery", "")

	expectCode(t, handler, admin, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=pdf", "", http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"launch":"2026-12-08"}}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"development":"2026-13-01"}}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"development":"2026-12-08"},"reason":"`+strings.Repeat("理", 501)+`"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"development":"2026-12-08"}}`, http.StatusConflict, "REASON_REQUIRED")
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"development":"2026-12-08"},"reason":" "}`, http.StatusConflict, "REASON_REQUIRED")

	created := versionBody(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions", ""))
	if created.PlanChanges != 0 || phaseOf(created, "development").BaselineOn != "2026-12-01" || phaseOf(created, "development").Adjusted {
		t.Fatalf("first date is the baseline: %+v", created)
	}

	changed := versionBody(t, callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"development":"2026-12-08","testing":"2026-12-20"},"reason":"排期后移"}`))
	if changed.PlanChanges != 1 || phaseOf(changed, "development").BaselineOn != "2026-12-01" || phaseOf(changed, "development").PlannedOn != "2026-12-08" || !phaseOf(changed, "development").Adjusted {
		t.Fatalf("adjustment %+v", changed)
	}
	if phaseOf(changed, "testing").BaselineOn != "2026-12-20" || phaseOf(changed, "testing").Adjusted || changed.PlanChanges != 1 {
		t.Fatalf("first testing date %+v", changed)
	}
	same := versionBody(t, callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"development":"2026-12-08"},"reason":"没改"}`))
	if same.PlanChanges != 1 {
		t.Fatalf("same date counted again: %+v", same)
	}
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"development":""}}`, http.StatusConflict, "REASON_REQUIRED")
	cleared := versionBody(t, callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"development":""},"reason":"这关先不定"}`))
	if cleared.PlanChanges != 2 || phaseOf(cleared, "development").PlannedOn != "" || phaseOf(cleared, "development").BaselineOn != "2026-12-01" {
		t.Fatalf("clear %+v", cleared)
	}
	history := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions/v1.0/plan-changes", ""))
	if !strings.Contains(history, "排期后移") || !strings.Contains(history, "2026-12-01") || !strings.Contains(history, "2026-12-08") {
		t.Fatalf("history %s", history)
	}
	decisions := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/decisions", ""))
	if !strings.Contains(decisions, "调整计划：v1.0") || !strings.Contains(decisions, "开发：2026-12-01 → 2026-12-08") {
		t.Fatalf("decision %s", decisions)
	}
}

func TestDeliveryFlow(t *testing.T) {
	handler, admin := deliveryAdmin(t)
	me := decodeID(t, callOK(t, handler, admin, http.MethodGet, "/api/auth/me", ""))
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银","summary":"虚构门店"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"收银上线","dates":{"requirement":"2026-12-01"}}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"<script>alert(1)</script>","version":"v1.0","acceptance":"能打出小票"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货","version":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/phases/requirement", fmt.Sprintf(`{"passRule":"all","criteria":["能结账"],"approverIds":[%q]}`, me))

	task := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/REQ-001/tasks", `{"phase":"requirement","name":"写标准"}`))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/tasks/"+task+"/assign", fmt.Sprintf(`{"userId":%q}`, me))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/tasks/"+task+"/complete", `{"evidence":"完成依据 https://example.com/commit/abc 以及 javascript:alert(1)"}`)

	reviewRaw := callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/reviews", `{"version":"v1.0","phase":"requirement","selfCheck":"已自查","items":[{"requirement":"REQ-001","links":["https://example.com/doc"]}]}`)
	var review struct {
		ID       string   `json:"id"`
		Criteria []string `json:"criteria"`
	}
	mustJSON(t, reviewRaw, &review)
	checks := make([]string, 0, len(review.Criteria))
	for _, text := range review.Criteria {
		checks = append(checks, fmt.Sprintf(`{"text":%q,"result":"pass"}`, text))
	}
	deadline := time.Now().AddDate(0, 0, 7).Format(time.DateOnly)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/reviews/"+review.ID+"/votes", fmt.Sprintf(
		`{"conclusion":"conditional","comment":"先上线收银","issues":"小票抬头以后再改","deadline":%q,"checks":[%s]}`, deadline, strings.Join(checks, ",")))

	report := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/reviews/"+review.ID+"/report", "", admin))
	if report.Code != http.StatusOK || !strings.Contains(report.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("report %d %s %s", report.Code, report.Header().Get("Content-Type"), report.Body.String())
	}
	page := report.Body.String()
	for _, want := range []string{"门店收银", "v1.0", "需求", "REQ-001", "能结账", "能打出小票", "有条件通过", "小票抬头以后再改", deadline, "甲方签字", "日期", "&lt;script&gt;"} {
		if !strings.Contains(page, want) {
			t.Fatalf("report missing %s", want)
		}
	}
	if strings.Contains(page, "<script>alert") || strings.Contains(page, `href="javascript:`) {
		t.Fatal("report ran user content")
	}
	uploaded := serve(handler, reviewUpload(t, review.ID, admin))
	if uploaded.Code != http.StatusOK {
		t.Fatalf("upload %d %s", uploaded.Code, uploaded.Body.String())
	}
	listed := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/attachments?objectType=review&objectId="+review.ID, ""))
	if !strings.Contains(listed, "签字扫描.txt") {
		t.Fatalf("scan %s", listed)
	}

	req := callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/requirements/REQ-002", "")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/REQ-002/phases/prototype/skip", fmt.Sprintf(`{"rowVersion":%d,"reason":"这版不做原型"}`, phaseVersion(t, req, "prototype")))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/blockers", `{"summary":"等对方接口","waitingOn":"对方","requirements":["REQ-002"]}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/dependencies", `{"name":"收款接口","party":"北境银行","kind":"payment","needed":"测试商户号","requirements":["REQ-001"]}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/cases", `{"title":"能结账","requirement":"REQ-001","steps":[{"action":"点结账","expected":"出小票"}]}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/test-runs", `{"name":"第一轮","version":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/test-runs/TR-1/cases", `{"cases":["C-1"]}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/test-runs/TR-1/results", `{"items":[{"case":"C-1","result":"pass"}]}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/bugs", fmt.Sprintf(
		`{"title":"小票重叠","steps":"连续打两张","severity":2,"priority":2,"kind":"code","version":"v1.0","requirement":"REQ-001","userId":%q}`, me))
	env := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/environments", `{"name":"测试环境","purpose":"test","url":"https://shop.example.com"}`))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(
		`{"environmentId":%q,"commit":"abc1234","result":"success","version":"v1.0","requirements":["REQ-001"],"deployedAt":"2026-11-27T16:40"}`, env))

	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"requirement":"2026-12-08"}}`, http.StatusConflict, "REASON_REQUIRED")
	adjusted := versionBody(t, callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"requirement":"2026-12-08"},"reason":"排期后移"}`))
	if adjusted.PlanChanges != 1 || phaseOf(adjusted, "requirement").BaselineOn != "2026-12-01" || !phaseOf(adjusted, "requirement").Adjusted {
		t.Fatalf("plan %+v", adjusted)
	}

	raw := callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery", "")
	var list deliveryBody
	mustJSON(t, raw, &list)
	if list.Project != "shop" || list.Released != 0 || list.InProgress != 2 || list.Skipped != 0 || len(list.Items) != 2 {
		t.Fatalf("stats %+v", list)
	}
	first := list.Items[0]
	if first.Code != "REQ-001" || first.Class != "in_progress" || first.DoneTasks != 1 || first.CaseCount != 1 || first.Passed != 1 || first.PassRate != 100 || first.OpenBugs != 1 {
		t.Fatalf("REQ-001 %+v", first)
	}
	if !hasLink(first.Links, "https://example.com/commit/abc") || !hasLink(first.Links, "https://example.com/doc") || hasLink(first.Links, "javascript:alert(1)") {
		t.Fatalf("links %+v", first.Links)
	}
	if !hasBoundary(first, "leftover", "小票抬头以后再改") || !hasBoundary(first, "dependency", "测试商户号") {
		t.Fatalf("boundaries %+v", first.Boundaries)
	}
	depBound := boundaryOf(first, "dependency")
	if depBound.Name != "收款接口" || depBound.Party != "北境银行" || depBound.Status != "waiting" || depBound.Needed != "测试商户号" {
		t.Fatalf("dependency boundary %+v", depBound)
	}
	if len(first.Deployments) != 1 || first.Deployments[0].Environment != "测试环境" || first.Deployments[0].At != "2026-11-27 16:40" || first.Backfill != "" {
		t.Fatalf("deploy %+v backfill %q", first.Deployments, first.Backfill)
	}
	second := list.Items[1]
	if second.Code != "REQ-002" || !hasBoundary(second, "skipped", "这版不做原型") || !hasBoundary(second, "blocker", "等对方接口") {
		t.Fatalf("REQ-002 %+v", second)
	}
	skipBound := boundaryOf(second, "skipped")
	if skipBound.Phase != "prototype" || skipBound.Note != "这版不做原型" {
		t.Fatalf("skipped boundary %+v", skipBound)
	}
	blockBound := boundaryOf(second, "blocker")
	if blockBound.Summary != "等对方接口" || blockBound.WaitingOn != "对方" {
		t.Fatalf("blocker boundary %+v", blockBound)
	}
	if phaseStatus(first, "requirement") != "passed" || phaseStatus(second, "prototype") != "skipped" {
		t.Fatalf("phases %+v %+v", first.Phases, second.Phases)
	}

	html := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=html", "", admin))
	if html.Code != http.StatusOK || !strings.Contains(html.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("html %d %s", html.Code, html.Body.String())
	}
	shopPlan := "需求：计划 2026-12-08 · 实际 —（基线 2026-12-01）"
	if strings.Contains(html.Body.String(), "<script>alert") || strings.Contains(html.Body.String(), `href="javascript:`) || !strings.Contains(html.Body.String(), "https://example.com/commit/abc") || !strings.Contains(html.Body.String(), "2026-11-27 16:40") || !strings.Contains(html.Body.String(), shopPlan) {
		t.Fatal("delivery html")
	}
	csv := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=csv", "", admin))
	if csv.Code != http.StatusOK || !strings.HasPrefix(csv.Body.String(), "\uFEFF需求编号") || !strings.Contains(csv.Body.String(), "REQ-001") || !strings.Contains(csv.Body.String(), "2026-11-27 16:40") || !strings.Contains(csv.Body.String(), shopPlan) || !strings.Contains(csv.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("csv %d %s %s", csv.Code, csv.Header().Get("Content-Disposition"), csv.Body.String())
	}
	if deliveryPhase(list, "requirement").PassedOn != "" || deliveryPhase(list, "requirement").PlannedOn != "2026-12-08" {
		t.Fatalf("unpassed gate %+v", list.Phases)
	}

	// Development was recorded as already passed. A testing task still shows the
	// backfill. A development task shows the completed-task count instead.
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"stall","name":"夜市摊","summary":"虚构夜市","onboarding":true}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/stall/versions", `{"code":"v1.0","scope":"夜班"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/stall/requirements", `{"name":"夜班结账","version":"v1.0"}`)
	backfillPhases(t, handler, admin, "stall", "REQ-001", [][3]string{
		{"requirement", "2026-11-20", "需求已确认"},
		{"prototype", "2026-11-21", "原型已看过"},
		{"design", "2026-11-21", "方案已定"},
		{"development", "2026-11-22", "代码已在仓库"},
	})
	callOK(t, handler, admin, http.MethodPost, "/api/projects/stall/requirements/REQ-001/tasks", `{"phase":"testing","name":"业务验收"}`)

	callOK(t, handler, admin, http.MethodPost, "/api/projects/stall/requirements", `{"name":"退款","version":"v1.0","join":"change","reason":"夜班后再加退款"}`)
	backfillPhases(t, handler, admin, "stall", "REQ-002", [][3]string{
		{"requirement", "2026-11-20", "需求已确认"},
		{"prototype", "2026-11-21", "原型已看过"},
		{"design", "2026-11-21", "方案已定"},
	})
	devTask := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/stall/requirements/REQ-002/tasks", `{"phase":"development","name":"写退款"}`))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/stall/tasks/"+devTask+"/assign", fmt.Sprintf(`{"userId":%q}`, me))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/stall/tasks/"+devTask+"/complete", `{"evidence":"退款功能已写完"}`)
	backfillPhases(t, handler, admin, "stall", "REQ-002", [][3]string{
		{"development", "2026-11-23", "退款已上线"},
	})

	raw = callOK(t, handler, admin, http.MethodGet, "/api/projects/stall/versions/v1.0/delivery", "")
	var stall deliveryBody
	mustJSON(t, raw, &stall)
	night := deliveryItem(t, stall, "REQ-001")
	wantBackfill := "补录：2026-11-22，代码已在仓库"
	if night.Backfill != wantBackfill || night.DoneTasks != 0 {
		t.Fatalf("testing task keeps the backfill %+v", night)
	}
	refund := deliveryItem(t, stall, "REQ-002")
	if refund.Backfill != "" || refund.DoneTasks != 1 {
		t.Fatalf("development task keeps the count %+v", refund)
	}
	if deliveryPhase(stall, "requirement").PassedOn != "2026-11-20" || deliveryPhase(stall, "development").PassedOn != "2026-11-22" || deliveryPhase(stall, "testing").PassedOn != "" {
		t.Fatalf("gate dates %+v", stall.Phases)
	}
	stallHTML := serve(handler, apiJSON(http.MethodGet, "/api/projects/stall/versions/v1.0/delivery?format=html", "", admin))
	if stallHTML.Code != http.StatusOK || !strings.Contains(stallHTML.Body.String(), wantBackfill) || !strings.Contains(stallHTML.Body.String(), "任务 1") || strings.Contains(stallHTML.Body.String(), "任务 0") || strings.Contains(stallHTML.Body.String(), "补录：2026-11-23，退款已上线") {
		t.Fatalf("backfill html %d %s", stallHTML.Code, stallHTML.Body.String())
	}
	stallCSV := serve(handler, apiJSON(http.MethodGet, "/api/projects/stall/versions/v1.0/delivery?format=csv", "", admin))
	if stallCSV.Code != http.StatusOK || !strings.Contains(stallCSV.Body.String(), wantBackfill) || strings.Contains(stallCSV.Body.String(), "补录：2026-11-23，退款已上线") || !strings.HasPrefix(stallCSV.Body.String(), "\uFEFF需求编号") {
		t.Fatalf("backfill csv %d %s", stallCSV.Code, stallCSV.Body.String())
	}
	for _, want := range []string{"需求：计划 — · 实际 2026-11-20", "开发：计划 — · 实际 2026-11-22", "测试：计划 — · 实际 —"} {
		if !strings.Contains(stallHTML.Body.String(), want) || !strings.Contains(stallCSV.Body.String(), want) {
			t.Fatalf("stall plan missing %s\nhtml %s\ncsv %s", want, stallHTML.Body.String(), stallCSV.Body.String())
		}
	}

	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"closed"}`)
	callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery", "")
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"dates":{"requirement":"2026-12-15"},"reason":"关闭后"}`, http.StatusConflict, "PROJECT_NOT_ACTIVE")
}

type versionList struct {
	Items []struct {
		Code        string `json:"code"`
		PlanChanges int    `json:"planChanges"`
		Phases      []struct {
			Phase      string `json:"phase"`
			PlannedOn  string `json:"plannedOn"`
			BaselineOn string `json:"baselineOn"`
			Adjusted   bool   `json:"adjusted"`
		} `json:"phases"`
	} `json:"items"`
}

func versionBody(t *testing.T, raw []byte) versionListItem {
	t.Helper()
	var list versionList
	mustJSON(t, raw, &list)
	if len(list.Items) != 1 {
		var one versionListItem
		mustJSON(t, raw, &one)
		if one.Code == "" && len(one.Phases) == 0 {
			t.Fatalf("version %s", raw)
		}
		return one
	}
	return list.Items[0]
}

type versionListItem = struct {
	Code        string `json:"code"`
	PlanChanges int    `json:"planChanges"`
	Phases      []struct {
		Phase      string `json:"phase"`
		PlannedOn  string `json:"plannedOn"`
		BaselineOn string `json:"baselineOn"`
		Adjusted   bool   `json:"adjusted"`
	} `json:"phases"`
}

func phaseOf(item versionListItem, phase string) struct {
	Phase      string `json:"phase"`
	PlannedOn  string `json:"plannedOn"`
	BaselineOn string `json:"baselineOn"`
	Adjusted   bool   `json:"adjusted"`
} {
	for _, row := range item.Phases {
		if row.Phase == phase {
			return row
		}
	}
	return struct {
		Phase      string `json:"phase"`
		PlannedOn  string `json:"plannedOn"`
		BaselineOn string `json:"baselineOn"`
		Adjusted   bool   `json:"adjusted"`
	}{}
}

type deliveryBody struct {
	Project    string `json:"project"`
	Released   int    `json:"released"`
	InProgress int    `json:"inProgress"`
	Skipped    int    `json:"skipped"`
	Phases     []struct {
		Phase      string `json:"phase"`
		PlannedOn  string `json:"plannedOn"`
		BaselineOn string `json:"baselineOn"`
		Adjusted   bool   `json:"adjusted"`
		PassedOn   string `json:"passedOn"`
	} `json:"phases"`
	Items []deliveryBodyItem `json:"items"`
}

func deliveryPhase(list deliveryBody, phase string) struct {
	Phase      string `json:"phase"`
	PlannedOn  string `json:"plannedOn"`
	BaselineOn string `json:"baselineOn"`
	Adjusted   bool   `json:"adjusted"`
	PassedOn   string `json:"passedOn"`
} {
	for _, row := range list.Phases {
		if row.Phase == phase {
			return row
		}
	}
	return struct {
		Phase      string `json:"phase"`
		PlannedOn  string `json:"plannedOn"`
		BaselineOn string `json:"baselineOn"`
		Adjusted   bool   `json:"adjusted"`
		PassedOn   string `json:"passedOn"`
	}{}
}

func hasLink(links []string, want string) bool {
	for _, link := range links {
		if link == want {
			return true
		}
	}
	return false
}

func hasBoundary(item deliveryBodyItem, kind, text string) bool {
	for _, bound := range item.Boundaries {
		if bound.Kind == kind && strings.Contains(bound.Text, text) {
			return true
		}
	}
	return false
}

func boundaryOf(item deliveryBodyItem, kind string) (out struct {
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	Status    string `json:"status"`
	Name      string `json:"name"`
	Party     string `json:"party"`
	Needed    string `json:"needed"`
	Summary   string `json:"summary"`
	WaitingOn string `json:"waitingOn"`
	Phase     string `json:"phase"`
	Note      string `json:"note"`
}) {
	for _, bound := range item.Boundaries {
		if bound.Kind == kind {
			return bound
		}
	}
	return out
}

func phaseStatus(item deliveryBodyItem, phase string) string {
	for _, row := range item.Phases {
		if row.Phase == phase {
			return row.Status
		}
	}
	return ""
}

type deliveryBodyItem = struct {
	Code      string `json:"code"`
	Class     string `json:"class"`
	DoneTasks int    `json:"doneTasks"`
	Links     []string
	CaseCount int `json:"caseCount"`
	Passed    int `json:"passed"`
	PassRate  int `json:"passRate"`
	OpenBugs  int `json:"openBugs"`
	Phases    []struct {
		Phase  string `json:"phase"`
		Status string `json:"status"`
	} `json:"phases"`
	Backfill    string `json:"backfill"`
	Deployments []struct {
		Environment string `json:"environment"`
		At          string `json:"at"`
	} `json:"deployments"`
	Boundaries []struct {
		Kind      string `json:"kind"`
		Text      string `json:"text"`
		Status    string `json:"status"`
		Name      string `json:"name"`
		Party     string `json:"party"`
		Needed    string `json:"needed"`
		Summary   string `json:"summary"`
		WaitingOn string `json:"waitingOn"`
		Phase     string `json:"phase"`
		Note      string `json:"note"`
	} `json:"boundaries"`
}

func deliveryItem(t *testing.T, list deliveryBody, code string) deliveryBodyItem {
	t.Helper()
	for _, item := range list.Items {
		if item.Code == code {
			return item
		}
	}
	t.Fatalf("missing %s in %+v", code, list.Items)
	return deliveryBodyItem{}
}

func backfillPhases(t *testing.T, handler http.Handler, cookie *http.Cookie, project, code string, phases [][3]string) {
	t.Helper()
	raw := callOK(t, handler, cookie, http.MethodGet, "/api/projects/"+project+"/requirements/"+code, "")
	items := make([]string, 0, len(phases))
	for _, phase := range phases {
		items = append(items, fmt.Sprintf(
			`{"requirement":%q,"phase":%q,"passedOn":%q,"evidence":%q,"rowVersion":%d}`,
			code, phase[0], phase[1], phase[2], phaseVersion(t, raw, phase[0]),
		))
	}
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/"+project+"/onboarding/backfill", `{"items":[`+strings.Join(items, ",")+`]}`)
}

func deliveryAdmin(t *testing.T) (http.Handler, *http.Cookie) {
	t.Helper()
	pool := storetest.Pool(t)
	svc := app.New(pool)
	svc.SetFiles(t.TempDir(), 64)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	return handler, loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.81")
}

func reviewUpload(t *testing.T, id string, cookie *http.Cookie) *http.Request {
	t.Helper()
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	if err := form.WriteField("objectType", "review"); err != nil {
		t.Fatal(err)
	}
	if err := form.WriteField("objectId", id); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("file", "签字扫描.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("虚构的签字扫描")); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/projects/shop/attachments", body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("X-Guanka-Upload", "1")
	req.AddCookie(cookie)
	req.RemoteAddr = "192.0.2.91:9"
	return req
}
