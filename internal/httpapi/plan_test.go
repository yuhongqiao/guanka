package httpapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestBoardCountsVersionTasks(t *testing.T) {
	handler, admin := deskAdmin(t)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货","priority":"medium","version":"v1.0","pool":false}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/REQ-001/tasks", `{"phase":"requirement","name":"写标准"}`)
	done := taskID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions/v1.0/tasks", `{"phase":"development","name":"已做完"}`))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions/v1.0/tasks", `{"phase":"development","name":"还没做"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/tasks/"+done+"/claim", "{}")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/tasks/"+done+"/complete", `{"evidence":"go test"}`)
	body := callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/board?version=v1.0", "")
	var board struct {
		VersionTaskDone  int `json:"versionTaskDone"`
		VersionTaskTotal int `json:"versionTaskTotal"`
		Requirements     []struct {
			Code      string `json:"code"`
			TaskDone  int    `json:"taskDone"`
			TaskTotal int    `json:"taskTotal"`
		} `json:"requirements"`
	}
	if err := json.Unmarshal(body, &board); err != nil {
		t.Fatal(err)
	}
	if board.VersionTaskDone != 1 || board.VersionTaskTotal != 2 {
		t.Fatalf("version tasks %+v", board)
	}
	if len(board.Requirements) != 1 || board.Requirements[0].Code != "REQ-001" || board.Requirements[0].TaskDone != 0 || board.Requirements[0].TaskTotal != 1 {
		t.Fatalf("requirement row %+v", board.Requirements)
	}
}

func TestPlanAPI(t *testing.T) {
	handler, admin := deskAdmin(t)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v9"}`)

	expectCode(t, handler, nil, http.MethodGet, "/api/projects/shop/plan?version=v1.0", "", http.StatusUnauthorized, "UNAUTHENTICATED")
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/plan-lines", `{"version":"v1.0","name":" "}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop/plan-lines/not-an-id", `{"name":"后端"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/milestones", `{"version":"v1.0","name":"上线","date":"12-20"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")

	guest := account(t, handler, admin, "guest@example.com", "访客", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"guest@example.com","role":"guest"}`)
	callOK(t, handler, guest, http.MethodGet, "/api/projects/shop/plan?version=v1.0", "")
	expectCode(t, handler, guest, http.MethodPost, "/api/projects/shop/plan-lines", `{"version":"v1.0","name":"访客"}`, http.StatusForbidden, "FORBIDDEN")

	biz := account(t, handler, admin, "biz@example.com", "业务", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"biz@example.com","role":"business"}`)
	expectCode(t, handler, biz, http.MethodPost, "/api/projects/shop/milestones", `{"version":"v1.0","name":"上线","date":"2026-12-20"}`, http.StatusForbidden, "FORBIDDEN")

	dev := account(t, handler, admin, "dev@example.com", "开发", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"dev@example.com","role":"developer"}`)
	qa := account(t, handler, admin, "qa@example.com", "测试", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"qa@example.com","role":"tester"}`)

	back := decodeID(t, callOK(t, handler, dev, http.MethodPost, "/api/projects/shop/plan-lines", `{"version":"v1.0","name":"后端"}`))
	first := taskID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions/v1.0/tasks", `{"phase":"development","name":"开户","line":"后端","dueOn":"2026-12-08","wbs":"1.1"}`))
	second := taskID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions/v1.0/tasks", `{"phase":"development","name":"商品","line":"后端","startsOn":"2026-12-08","dueOn":"2026-12-12","predecessors":["1.1 FS"]}`))
	patched := string(callOK(t, handler, dev, http.MethodPatch, "/api/projects/shop/tasks/"+second, `{"dueOn":"2026-12-15"}`))
	if !strings.Contains(patched, `"wbs":"1.2"`) || !strings.Contains(patched, "2026-12-15") {
		t.Fatalf("patch %s", patched)
	}
	expectCode(t, handler, dev, http.MethodPatch, "/api/projects/shop/tasks/"+first, `{"predecessors":["1.2 FS"]}`, http.StatusConflict, "PLAN_CYCLE")
	plan := string(callOK(t, handler, guest, http.MethodGet, "/api/projects/shop/plan?version=v1.0", ""))
	if !strings.Contains(plan, `"wbs":"1.2"`) || !strings.Contains(plan, "就开始了") || !strings.Contains(plan, `"allowedActions":[]`) {
		t.Fatalf("plan %s", plan)
	}
	front := decodeID(t, callOK(t, handler, qa, http.MethodPost, "/api/projects/shop/plan-lines", `{"version":"v1.0","name":"终端"}`))
	expectCode(t, handler, dev, http.MethodDelete, "/api/projects/shop/plan-lines/"+back, "{}", http.StatusForbidden, "FORBIDDEN")
	moved := callOK(t, handler, dev, http.MethodPatch, "/api/projects/shop/plan-lines/"+front, `{"first":true}`)
	if !strings.Contains(string(moved), `"position":1`) {
		t.Fatalf("move %s", moved)
	}

	ms := decodeMilestone(t, callOK(t, handler, qa, http.MethodPost, "/api/projects/shop/milestones", `{"version":"v1.0","name":"上线","date":"2026-12-20","tasks":["`+first+`"]}`))
	if ms.Code != "M1" || ms.Linked != 1 {
		t.Fatalf("milestone %+v", ms)
	}
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop/milestones/"+ms.ID, `{"date":"2026-12-22","rowVersion":`+strconv.Itoa(ms.RowVersion)+`}`, http.StatusConflict, "REASON_REQUIRED")
	changed := decodeMilestone(t, callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/milestones/"+ms.ID, `{"date":"2026-12-22","reason":"门店还没准备好","rowVersion":`+strconv.Itoa(ms.RowVersion)+`}`))
	if changed.Date != "2026-12-22" || changed.OriginalOn != "2026-12-20" || len(changed.Changes) != 1 || changed.Changes[0].Kind != "milestone" || changed.Changes[0].MilestoneCode != "M1" {
		t.Fatalf("changed %+v", changed)
	}
	history := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions/v1.0/plan-changes", ""))
	if !strings.Contains(history, `"kind":"milestone"`) || !strings.Contains(history, `"milestoneCode":"M1"`) || !strings.Contains(history, "门店还没准备好") {
		t.Fatalf("history %s", history)
	}
	versions := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions", ""))
	if !strings.Contains(versions, `"planChanges":1`) {
		t.Fatalf("versions %s", versions)
	}
	decisions := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/decisions", ""))
	if !strings.Contains(decisions, "调整里程碑：v1.0 M1") {
		t.Fatalf("decision %s", decisions)
	}
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/milestones/"+ms.ID+"/unreach", `{"reason":"撤销","rowVersion":`+strconv.Itoa(changed.RowVersion)+`}`, http.StatusConflict, "STATUS_NOT_ALLOWED")
	reached := decodeMilestone(t, callOK(t, handler, dev, http.MethodPost, "/api/projects/shop/milestones/"+ms.ID+"/reach", `{"rowVersion":`+strconv.Itoa(changed.RowVersion)+`,"note":"关联的还没做完"}`))
	if reached.Status != "reached" {
		t.Fatalf("reached %+v", reached)
	}
	expectCode(t, handler, dev, http.MethodPost, "/api/projects/shop/milestones/"+ms.ID+"/unreach", `{"reason":"看错了","rowVersion":`+strconv.Itoa(reached.RowVersion)+`}`, http.StatusForbidden, "FORBIDDEN")
	expectCode(t, handler, qa, http.MethodDelete, "/api/projects/shop/milestones/"+ms.ID, "{}", http.StatusForbidden, "FORBIDDEN")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/milestones/"+ms.ID+"/unreach", `{"reason":"还没到","rowVersion":`+strconv.Itoa(reached.RowVersion)+`}`)
	callOK(t, handler, admin, http.MethodDelete, "/api/projects/shop/milestones/"+ms.ID, "{}")
	again := decodeMilestone(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/milestones", `{"version":"v1.0","name":"再来","date":"2026-12-28"}`))
	if again.Code != "M2" {
		t.Fatalf("reused %s", again.Code)
	}

	board := string(callOK(t, handler, guest, http.MethodGet, "/api/projects/shop/board?version=v1.0", ""))
	if !strings.Contains(board, `"milestones"`) || !strings.Contains(board, `"code":"M2"`) {
		t.Fatalf("board %s", board)
	}
	exported := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/plan-export?version=v1.0", ""))
	if !strings.Contains(exported, "需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期,WBS,主线,开始日期,前置,状态") {
		t.Fatalf("export %s", exported)
	}
	preview := string(callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/task-imports", `{"version":"v9","text":"需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期,WBS,主线,开始日期,前置\n,开发,甲,好,,,2026-12-20,1.1,后端,,\n"}`))
	if !strings.Contains(preview, `"wbs":"1.1"`) || !strings.Contains(preview, `"newLines"`) || !strings.Contains(preview, "后端") {
		t.Fatalf("preview %s", preview)
	}

	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v9", `{"status":"closed"}`)
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/plan-lines", `{"version":"v9","name":"关掉的"}`, http.StatusConflict, "VERSION_CLOSED")
	callOK(t, handler, guest, http.MethodGet, "/api/projects/shop/plan?version=v9", "")
	callOK(t, handler, admin, http.MethodDelete, "/api/projects/shop/plan-lines/"+back, "{}")
	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"paused"}`)
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/plan-lines", `{"version":"v1.0","name":"暂停后"}`, http.StatusConflict, "PROJECT_NOT_ACTIVE")
}

type milestoneJSON struct {
	ID         string `json:"id"`
	Code       string `json:"code"`
	Date       string `json:"date"`
	OriginalOn string `json:"originalOn"`
	Status     string `json:"status"`
	RowVersion int    `json:"rowVersion"`
	Linked     int    `json:"linked"`
	OwnerID    string `json:"ownerId"`
	OwnerName  string `json:"ownerName"`
	Changes    []struct {
		Kind          string `json:"kind"`
		MilestoneCode string `json:"milestoneCode"`
	} `json:"changes"`
}

func decodeMilestone(t *testing.T, raw []byte) milestoneJSON {
	t.Helper()
	var body milestoneJSON
	mustJSON(t, raw, &body)
	if body.ID == "" {
		t.Fatalf("milestone %s", raw)
	}
	return body
}

func TestPlanAllowedActionsAndClearOwner(t *testing.T) {
	handler, admin := deskAdmin(t)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v9"}`)
	dev := account(t, handler, admin, "dev@example.com", "开发", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"dev@example.com","role":"developer"}`)
	guest := account(t, handler, admin, "guest@example.com", "访客", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"guest@example.com","role":"guest"}`)
	boss := account(t, handler, admin, "boss@example.com", "总管", "admin")

	if got := planActionsOf(t, callOK(t, handler, guest, http.MethodGet, "/api/projects/shop/plan?version=v1.0", "")); len(got) != 0 {
		t.Fatalf("guest %v", got)
	}
	if got := planActionsOf(t, callOK(t, handler, dev, http.MethodGet, "/api/projects/shop/plan?version=v1.0", "")); !slices.Equal(got, []string{"edit", "reach"}) {
		t.Fatalf("developer %v", got)
	}
	if got := planActionsOf(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/plan?version=v1.0", "")); !slices.Equal(got, []string{"edit", "reach", "manage"}) {
		t.Fatalf("manager %v", got)
	}
	if got := planActionsOf(t, callOK(t, handler, boss, http.MethodGet, "/api/projects/shop/plan?version=v1.0", "")); !slices.Equal(got, []string{"manage"}) {
		t.Fatalf("oversight %v", got)
	}

	var plan struct {
		People []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"people"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/plan?version=v1.0", ""), &plan)
	owner := ""
	for _, person := range plan.People {
		if person.Name == "开发" {
			owner = person.ID
		}
	}
	if owner == "" {
		t.Fatalf("people %+v", plan.People)
	}
	ms := decodeMilestone(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/milestones", `{"version":"v1.0","name":"上线","date":"2026-12-20","ownerId":"`+owner+`"}`))
	if ms.OwnerName != "开发" {
		t.Fatalf("owner %+v", ms)
	}
	cleared := decodeMilestone(t, callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/milestones/"+ms.ID, `{"ownerId":"","date":"2026-12-22","reason":"改期并清空","rowVersion":`+strconv.Itoa(ms.RowVersion)+`}`))
	if cleared.Date != "2026-12-22" || cleared.OwnerName != "" || cleared.OwnerID != "" {
		t.Fatalf("cleared %+v", cleared)
	}
	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/versions/v9", `{"status":"closed"}`)
	if got := planActionsOf(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/plan?version=v9", "")); len(got) != 0 {
		t.Fatalf("closed %v", got)
	}
	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"paused"}`)
	if got := planActionsOf(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/plan?version=v1.0", "")); len(got) != 0 {
		t.Fatalf("paused %v", got)
	}
}

func planActionsOf(t *testing.T, raw []byte) []string {
	t.Helper()
	var body struct {
		AllowedActions []string `json:"allowedActions"`
	}
	mustJSON(t, raw, &body)
	if body.AllowedActions == nil {
		t.Fatalf("allowedActions is null: %s", raw)
	}
	return body.AllowedActions
}

func taskID(t *testing.T, raw []byte) string {
	t.Helper()
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.ID == "" {
		t.Fatalf("task %s %v", raw, err)
	}
	return body.ID
}
