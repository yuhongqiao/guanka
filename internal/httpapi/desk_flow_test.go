package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// TestDeskFlow walks the daily entry in 产品全貌 §3: work created in earlier modules
// shows on the workbench and the project overview, and a paused project stops the next write.
func TestDeskFlow(t *testing.T) {
	handler, admin := deskAdmin(t)
	me := decodeID(t, callOK(t, handler, admin, http.MethodGet, "/api/auth/me", ""))
	dept := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/departments", `{"name":"门店部"}`))
	callOK(t, handler, admin, http.MethodPost, "/api/projects", fmt.Sprintf(
		`{"code":"shop","name":"门店收银","summary":"虚构门店","departmentId":%q,"startsOn":"2026-01-01","endsOn":"2026-12-31"}`, dept))
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"late","name":"晚班"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"quiet","name":"静室"}`)

	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","dates":{"requirement":"2000-01-01"}}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"结账","version":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货","version":"v1.0"}`)
	var phases []struct {
		Phase    string `json:"phase"`
		PassRule string `json:"passRule"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/phases", ""), &phases)
	for _, phase := range phases {
		if phase.Phase != "requirement" {
			continue
		}
		body := fmt.Sprintf(`{"passRule":%q,"criteria":["能结账"],"approverIds":[%q]}`, phase.PassRule, me)
		callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/phases/requirement", body)
	}
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/reviews", `{"version":"v1.0","phase":"requirement","selfCheck":"已自查","items":[{"requirement":"REQ-001"}]}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/blockers", `{"summary":"等对方接口","waitingOn":"对方","requirements":["REQ-002"]}`)

	sprintTask := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions/v1.0/tasks", fmt.Sprintf(
		`{"phase":"development","name":"收银","doneWhen":"能收银","assigneeUserId":%q}`, me)))
	otherTask := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions/v1.0/tasks", fmt.Sprintf(
		`{"phase":"development","name":"对账","doneWhen":"能对账","assigneeUserId":%q}`, me)))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/late/versions", `{"code":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/late/versions/v1.0/tasks", fmt.Sprintf(
		`{"phase":"development","name":"盘点","doneWhen":"点完","dueOn":"2000-01-01","assigneeUserId":%q}`, me))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/quiet/versions", `{"code":"v1.0"}`)

	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/bugs", fmt.Sprintf(
		`{"title":"结账失败","steps":"点结账","severity":1,"priority":2,"kind":"code","version":"v1.0","userId":%q}`, me))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/cases", `{"title":"能结账","requirement":"REQ-001","steps":[{"action":"点结账","expected":"成功"}]}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/test-runs", `{"name":"第一轮","version":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/test-runs/TR-1/cases", `{"cases":["C-1"]}`)
	var createdAgent struct {
		Agent struct {
			ID string `json:"id"`
		} `json:"agent"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/agents", `{"name":"店员"}`), &createdAgent)
	agent := createdAgent.Agent.ID
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions/v1.0/tasks", fmt.Sprintf(
		`{"phase":"development","name":"自动对账","doneWhen":"对上了","assigneeAgentId":%q}`, agent))

	var sprint struct {
		ID         string `json:"id"`
		RowVersion int    `json:"rowVersion"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/sprints", `{"version":"v1.0","name":"第一周","goal":"收银"}`), &sprint)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/sprints/"+sprint.ID+"/items", fmt.Sprintf(`{"addTasks":[%q]}`, sprintTask))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/sprints/"+sprint.ID+"/start", fmt.Sprintf(`{"rowVersion":%d}`, sprint.RowVersion))

	lin := account(t, handler, admin, "lin@example.com", "林夏", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/quiet/members", `{"email":"lin@example.com","role":"developer"}`)

	full := readDesk(t, callOK(t, handler, admin, http.MethodGet, "/api/my", ""))
	if full.Counts.Tasks < 3 || full.Counts.Bugs < 1 || full.Counts.Reviews < 1 || full.Counts.Cases < 1 || full.Counts.Blockers < 1 || full.Counts.AgentTasks < 1 {
		t.Fatalf("counts %+v", full.Counts)
	}
	if !deskHas(full, "shop", "T1") || !deskHas(full, "shop", "T2") || !deskHas(full, "late", "T1") {
		t.Fatalf("task groups %+v", full.Groups)
	}
	shop := projectOf(full, "shop")
	if shop.Health != "red" || shop.CurrentVersion != "v1.0" || shop.CurrentPhase != "requirement" || shop.MyTodoCount < 5 {
		t.Fatalf("shop card %+v", shop)
	}
	if projectOf(full, "late").Health != "yellow" || projectOf(full, "quiet").Health != "green" || projectOf(full, "quiet").MyTodoCount != 0 {
		t.Fatalf("cards late %+v quiet %+v", projectOf(full, "late"), projectOf(full, "quiet"))
	}
	if len(full.Activity) == 0 || full.Activity[0].Project == "" {
		t.Fatalf("activity %+v", full.Activity)
	}

	current := readDesk(t, callOK(t, handler, admin, http.MethodGet, "/api/my?kind=tasks&sprint=current", ""))
	if current.Counts.Tasks != 1 || current.Counts.Bugs < 1 || !deskHas(current, "shop", "T1") || deskHas(current, "shop", "T2") {
		t.Fatalf("sprint filter counts %+v groups %+v", current.Counts, current.Groups)
	}
	if projectOf(current, "shop").MyTodoCount != projectOf(full, "shop").MyTodoCount-1 {
		t.Fatalf("sprint todo full %d current %d", projectOf(full, "shop").MyTodoCount, projectOf(current, "shop").MyTodoCount)
	}
	for _, kind := range []string{"bugs", "reviews", "cases", "blockers", "agentTasks"} {
		got := readDesk(t, callOK(t, handler, admin, http.MethodGet, "/api/my?kind="+kind, ""))
		if len(got.Groups) == 0 || got.Groups[0].Project != "shop" {
			t.Fatalf("%s groups %+v", kind, got.Groups)
		}
	}
	cases := readDesk(t, callOK(t, handler, admin, http.MethodGet, "/api/my?kind=cases", ""))
	if cases.Groups[0].Items[0].Ref != "TR-1" {
		t.Fatalf("case ref %+v", cases.Groups[0].Items[0])
	}
	agents := readDesk(t, callOK(t, handler, admin, http.MethodGet, "/api/my?kind=agentTasks", ""))
	if agents.Groups[0].Items[0].Ref != "店员" {
		t.Fatalf("agent ref %+v", agents.Groups[0].Items[0])
	}

	board := readPortfolio(t, callOK(t, handler, admin, http.MethodGet, "/api/portfolio?sort=health&order=asc", ""))
	if board.ActiveProjects != 3 || board.RedProjects != 1 || board.PendingReviews < 1 || board.SevereBugs < 1 || board.Items[0].Code != "shop" {
		t.Fatalf("portfolio %+v", board)
	}
	row := board.Items[0]
	if row.Health != "red" || !strings.Contains(strings.Join(row.HealthReasons, ","), "phase_overdue") || !strings.Contains(strings.Join(row.HealthReasons, ","), "severity_1") || row.RequirementTotal < 2 || row.Blockers < 1 || row.DepartmentName != "门店部" {
		t.Fatalf("shop row %+v", row)
	}
	redOnly := readPortfolio(t, callOK(t, handler, admin, http.MethodGet, "/api/portfolio?health=red", ""))
	if redOnly.Total != 1 || redOnly.Items[0].Code != "shop" || redOnly.RedProjects != 1 {
		t.Fatalf("red filter %+v", redOnly)
	}
	linBoard := readPortfolio(t, callOK(t, handler, lin, http.MethodGet, "/api/portfolio", ""))
	if linBoard.Total != 1 || linBoard.Items[0].Code != "quiet" {
		t.Fatalf("lin portfolio %+v", linBoard)
	}

	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"paused"}`)
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"暂停后","version":"v1.0"}`, http.StatusConflict, "PROJECT_NOT_ACTIVE")
	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"active"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"恢复后","version":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop", `{"status":"closed"}`)
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"关闭后","version":"v1.0"}`, http.StatusConflict, "PROJECT_NOT_ACTIVE")

	_ = otherTask
}

type deskView struct {
	Counts struct {
		Tasks      int `json:"tasks"`
		Bugs       int `json:"bugs"`
		Reviews    int `json:"reviews"`
		Cases      int `json:"cases"`
		Blockers   int `json:"blockers"`
		AgentTasks int `json:"agentTasks"`
	} `json:"counts"`
	Groups []struct {
		Project string `json:"project"`
		Items   []struct {
			Code string `json:"code"`
			Ref  string `json:"ref"`
		} `json:"items"`
	} `json:"groups"`
	Projects []deskProject `json:"projects"`
	Activity []struct {
		Project string `json:"project"`
	} `json:"activity"`
}

type deskProject struct {
	Code           string `json:"code"`
	CurrentVersion string `json:"currentVersion"`
	CurrentPhase   string `json:"currentPhase"`
	Health         string `json:"health"`
	MyTodoCount    int    `json:"myTodoCount"`
}

func readDesk(t *testing.T, raw []byte) deskView {
	t.Helper()
	var desk deskView
	mustJSON(t, raw, &desk)
	return desk
}

func deskHas(desk deskView, project, code string) bool {
	for _, group := range desk.Groups {
		if group.Project != project {
			continue
		}
		for _, item := range group.Items {
			if item.Code == code {
				return true
			}
		}
	}
	return false
}

func projectOf(desk deskView, code string) deskProject {
	for _, project := range desk.Projects {
		if project.Code == code {
			return project
		}
	}
	return deskProject{}
}

type portfolioView struct {
	ActiveProjects int `json:"activeProjects"`
	RedProjects    int `json:"redProjects"`
	PendingReviews int `json:"pendingReviews"`
	SevereBugs     int `json:"severeBugs"`
	Total          int `json:"total"`
	Items          []struct {
		Code             string   `json:"code"`
		DepartmentName   string   `json:"departmentName"`
		Health           string   `json:"health"`
		HealthReasons    []string `json:"healthReasons"`
		RequirementTotal int      `json:"requirementTotal"`
		Blockers         int      `json:"blockers"`
	} `json:"items"`
}

func readPortfolio(t *testing.T, raw []byte) portfolioView {
	t.Helper()
	var view portfolioView
	mustJSON(t, raw, &view)
	return view
}
