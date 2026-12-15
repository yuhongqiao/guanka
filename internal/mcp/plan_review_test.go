package mcp_test

import (
	"context"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/store/storetest"
)

func TestPlanToolErrorsNameTheItem(t *testing.T) {
	_, session, ctx := planReviewDesk(t)
	batch := toolValue[struct {
		Tasks []app.Task `json:"tasks"`
	}](t, ctx, session, "create_task", map[string]any{
		"tasks": []map[string]any{
			{"version": "v1.0", "phase": "development", "name": "开户", "line": "收银", "wbs": "1.1", "dueOn": "2026-12-08"},
			{"version": "v1.0", "phase": "development", "name": "商品", "line": "收银", "wbs": "1.2", "dueOn": "2026-12-12", "predecessors": []string{"1.1 FS"}},
		},
	})
	if len(batch.Tasks) != 2 {
		t.Fatalf("batch %+v", batch.Tasks)
	}
	assertPlanText(t, toolErr(t, ctx, session, "update_task_plan", map[string]any{
		"tasks": []map[string]any{{"task": "v1.0/T99", "dueOn": "2026-12-09"}},
	}), "VALIDATION_FAILED", "tasks[0].task", "v1.0/T99")
	assertPlanText(t, toolErr(t, ctx, session, "update_task_plan", map[string]any{
		"tasks": []map[string]any{{"task": "1.1", "dueOn": "12-20"}},
	}), "VALIDATION_FAILED", "tasks[0].dueOn", "12-20")
	assertPlanText(t, toolErr(t, ctx, session, "update_task_plan", map[string]any{
		"tasks": []map[string]any{{"task": "1.1", "startsOn": "2026-12-20", "dueOn": "2026-12-04"}},
	}), "VALIDATION_FAILED", "tasks[0].startsOn", "2026-12-20", "2026-12-04")
	assertPlanText(t, toolErr(t, ctx, session, "update_task_plan", map[string]any{
		"tasks": []map[string]any{{"task": "1.2", "predecessors": []string{"9.9"}}},
	}), "VALIDATION_FAILED", "tasks[0].predecessors[0]", "9.9")
	third := toolValue[struct {
		Tasks []app.Task `json:"tasks"`
	}](t, ctx, session, "create_task", map[string]any{
		"tasks": []map[string]any{
			{"version": "v1.0", "phase": "development", "name": "对账", "line": "收银", "wbs": "1.3", "dueOn": "2026-12-14"},
		},
	})
	if len(third.Tasks) != 1 || third.Tasks[0].WBS != "1.3" {
		t.Fatalf("third %+v", third.Tasks)
	}
	cycleText := toolErr(t, ctx, session, "update_task_plan", map[string]any{
		"tasks": []map[string]any{
			{"task": "1.2", "dueOn": "2026-12-15"},
			{"task": "1.1", "predecessors": []string{"1.2 FS"}},
			{"task": "1.3", "predecessors": []string{"1.2 FS"}},
		},
	})
	assertPlanText(t, cycleText, "PLAN_CYCLE", "tasks[1].predecessors", "→", "remove one predecessor on this cycle")
	if strings.Contains(cycleText, "第") {
		t.Fatalf("cycle still names a row in Chinese: %s", cycleText)
	}
	milestone := toolValue[app.MilestoneView](t, ctx, session, "create_milestone", map[string]any{
		"version": "v1.0", "name": "上线", "date": "2026-12-20",
	})
	assertPlanText(t, toolErr(t, ctx, session, "update_milestone", map[string]any{
		"id": milestone.ID.String(), "date": "2026-12-22",
	}), "REASON_REQUIRED", "call update_milestone again with a reason")
	assertPlanText(t, toolErr(t, ctx, session, "create_task", map[string]any{
		"tasks": []map[string]any{
			{"version": "v1.0", "phase": "development", "name": "甲", "wbs": "甲", "dueOn": "2026-12-08"},
			{"version": "v1.0", "phase": "development", "name": "乙", "wbs": "乙", "dueOn": "2026-12-09", "predecessors": []string{"9.9"}},
		},
	}), "VALIDATION_FAILED", "tasks[1].predecessors[0]", "9.9")
}

func TestCreateTaskNamesAClosedPhase(t *testing.T) {
	svc, session, ctx := planReviewDesk(t)
	admin := planReviewAdmin(t, svc)
	req, err := svc.RegisterRequirement(ctx, admin, "shop", app.RequirementInput{Name: "退货", Version: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}
	rowVersion := 0
	for _, phase := range req.Phases {
		if phase.Phase == "prototype" {
			rowVersion = phase.RowVersion
		}
	}
	if _, err := svc.SkipPhase(ctx, admin, "shop", req.Code, "prototype", app.PhaseChange{RowVersion: &rowVersion, Reason: "这版不做"}); err != nil {
		t.Fatal(err)
	}
	text := toolErr(t, ctx, session, "create_task", map[string]any{
		"tasks": []map[string]any{
			{"version": "v1.0", "phase": "development", "name": "甲"},
			{"version": "v1.0", "phase": "prototype", "name": "乙"},
		},
	})
	assertPlanText(t, text,
		"STATUS_NOT_ALLOWED",
		"tasks[1].phase",
		"phase prototype of v1.0 is skipped and takes no new tasks",
		"phases that still take new tasks: requirement, design, development, testing, release",
		"Next: use a phase the message lists",
	)
	tasks, err := svc.ListTasks(ctx, admin, "shop", app.TaskFilter{})
	if err != nil || tasks.Total != 0 {
		t.Fatalf("created %d %v", tasks.Total, err)
	}
}

func TestPlanToolsAcceptCodesAndNames(t *testing.T) {
	svc, session, ctx := planReviewDesk(t)
	admin := planReviewAdmin(t, svc)
	if _, err := svc.CreateUser(ctx, admin, "zhou@example.com", "周宁", "battery-staple", false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "zhou@example.com", "developer"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateUser(ctx, admin, "lin1@example.com", "林夏", "battery-staple", false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "lin1@example.com", "tester"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateUser(ctx, admin, "lin2@example.com", "林夏", "battery-staple", false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "lin2@example.com", "developer"); err != nil {
		t.Fatal(err)
	}
	made := toolValue[struct {
		Tasks []app.Task `json:"tasks"`
	}](t, ctx, session, "create_task", map[string]any{
		"tasks": []map[string]any{
			{"version": "v1.0", "phase": "development", "name": "开户", "line": "Pay", "wbs": "1.1", "dueOn": "2026-12-08"},
			{"version": "v1.0", "phase": "development", "name": "商品", "line": "Pay", "wbs": "1.2", "dueOn": "2026-12-12"},
		},
	})
	changed := toolValue[struct {
		Tasks []app.Task `json:"tasks"`
	}](t, ctx, session, "update_task_plan", map[string]any{
		"tasks": []map[string]any{{"task": "1.2", "dueOn": "2026-12-15"}},
	})
	if len(changed.Tasks) != 1 || changed.Tasks[0].DueOn != "2026-12-15" || changed.Tasks[0].WBS != "1.2" {
		t.Fatalf("wbs edit %+v", changed.Tasks)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", app.VersionInput{Code: "v1.1"}); err != nil {
		t.Fatal(err)
	}
	assertPlanText(t, toolErr(t, ctx, session, "update_task_plan", map[string]any{
		"version": "v1.1", "tasks": []map[string]any{{"task": made.Tasks[1].Ref, "dueOn": "2026-12-16"}},
	}), "VALIDATION_FAILED", "tasks[0].task", made.Tasks[1].Ref, "v1.1")
	byCode := toolValue[app.MilestoneView](t, ctx, session, "create_milestone", map[string]any{
		"version": "v1.0", "name": "功能冻结", "date": "2026-12-20", "ownerId": "周宁",
	})
	if byCode.Code != "M1" || byCode.OwnerName != "周宁" {
		t.Fatalf("owner name %+v", byCode)
	}
	byEmail := toolValue[app.MilestoneView](t, ctx, session, "update_milestone", map[string]any{
		"version": "v1.0", "id": "M1", "ownerId": "zhou@example.com", "reason": "换人不改日期",
	})
	if byEmail.OwnerName != "周宁" || byEmail.Code != "M1" {
		t.Fatalf("owner email %+v", byEmail)
	}
	assertPlanText(t, toolErr(t, ctx, session, "update_milestone", map[string]any{
		"version": "v1.0", "id": "M99", "name": "没有",
	}), "VALIDATION_FAILED", "id", "M99")
	assertPlanText(t, toolErr(t, ctx, session, "create_milestone", map[string]any{
		"version": "v1.0", "name": "上线", "date": "2026-12-28", "ownerId": "没有这个人",
	}), "VALIDATION_FAILED", "ownerId", "没有这个人", "周宁")
	assertPlanText(t, toolErr(t, ctx, session, "create_milestone", map[string]any{
		"version": "v1.0", "name": "再来", "date": "2026-12-28", "ownerId": "林夏",
	}), "VALIDATION_FAILED", "ownerId", "matches more than one", "lin1@example.com", "lin2@example.com")
	renamed := toolValue[app.PlanLineView](t, ctx, session, "save_plan_line", map[string]any{
		"version": "v1.0", "id": " pay ", "name": "收银",
	})
	if renamed.Name != "收银" || renamed.Position != 1 {
		t.Fatalf("rename %+v", renamed)
	}
	toolValue[app.PlanLineView](t, ctx, session, "save_plan_line", map[string]any{"version": "v1.0", "name": "终端"})
	moved := toolValue[app.PlanLineView](t, ctx, session, "save_plan_line", map[string]any{
		"version": "v1.0", "id": "收银", "after": "终端",
	})
	if moved.Name != "收银" || moved.Position != 2 {
		t.Fatalf("after name %+v", moved)
	}
	assertPlanText(t, toolErr(t, ctx, session, "save_plan_line", map[string]any{
		"version": "v1.0", "id": "没有这条", "name": "别的",
	}), "VALIDATION_FAILED", "id", "没有这条")
	plan := toolValue[app.Plan](t, ctx, session, "get_plan", map[string]any{"version": "v1.0"})
	names := map[string]bool{}
	for _, person := range plan.People {
		if person.ID.String() == "" || person.Name == "" {
			t.Fatalf("person %+v", person)
		}
		names[person.Name] = true
	}
	lin1 := ""
	labeled := ""
	for _, person := range plan.People {
		if strings.Contains(person.Name, "lin1@example.com") {
			lin1 = person.ID.String()
			labeled = person.Name
		}
	}
	if !names["周宁"] || !names["ada"] || !names["林夏 <lin1@example.com>"] || !names["林夏 <lin2@example.com>"] || lin1 == "" {
		t.Fatalf("people %+v", plan.People)
	}
	picked := toolValue[app.MilestoneView](t, ctx, session, "update_milestone", map[string]any{
		"version": "v1.0", "id": "M1", "ownerId": labeled, "reason": "换成带邮箱的名字",
	})
	if picked.OwnerID != lin1 || picked.OwnerName != "林夏" {
		t.Fatalf("labeled owner %+v", picked)
	}
}

func TestMoveRequirementToolDetachesTasks(t *testing.T) {
	svc, session, ctx := planReviewDesk(t)
	admin := planReviewAdmin(t, svc)
	if _, err := svc.CreateVersion(ctx, admin, "shop", app.VersionInput{Code: "v1.1"}); err != nil {
		t.Fatal(err)
	}
	req := toolValue[app.Requirement](t, ctx, session, "create_requirement", map[string]any{
		"name": "退款", "version": "v1.0",
	})
	made := toolValue[struct {
		Tasks []app.Task `json:"tasks"`
	}](t, ctx, session, "create_task", map[string]any{
		"tasks": []map[string]any{
			{"version": "v1.0", "phase": "development", "name": "开户", "line": "收银", "wbs": "1.1", "dueOn": "2026-12-08"},
			{"requirement": req.Code, "phase": "requirement", "name": "登记", "line": "收银", "wbs": "1.2", "startsOn": "2026-12-02", "dueOn": "2026-12-08"},
			{"version": "v1.0", "phase": "development", "name": "对账", "line": "收银", "wbs": "1.3", "dueOn": "2026-12-08", "predecessors": []string{"1.2 FS"}},
		},
	})
	if len(made.Tasks) != 3 {
		t.Fatalf("tasks %+v", made.Tasks)
	}
	moved := toolValue[app.Requirement](t, ctx, session, "move_requirement", map[string]any{
		"requirement": req.Code, "version": "v1.1",
	})
	if moved.Version != "v1.1" {
		t.Fatalf("moved %+v", moved)
	}
	old := toolValue[app.Plan](t, ctx, session, "get_plan", map[string]any{"version": "v1.0"})
	wbs := map[string]string{}
	preds := map[string]int{}
	for _, task := range old.Tasks {
		wbs[task.Name] = task.WBS
		preds[task.Name] = len(task.Predecessors)
	}
	if wbs["开户"] != "1.1" || wbs["对账"] != "1.2" || preds["对账"] != 0 {
		t.Fatalf("old %+v %+v", wbs, preds)
	}
	next := toolValue[app.Plan](t, ctx, session, "get_plan", map[string]any{"version": "v1.1"})
	kept := false
	for _, task := range next.Tasks {
		if task.Name == "登记" {
			kept = task.Line == "" && task.StartsOn == "2026-12-02" && len(task.Predecessors) == 0
		}
	}
	if !kept {
		t.Fatalf("new %+v", next.Tasks)
	}
	feed, err := svc.ListActivity(ctx, admin, "shop", app.ActivityFilter{Limit: 30})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range feed.Items {
		if item.Action == "requirement.moved" && item.Note != nil && strings.Contains(item.Note.Reason, "REQ-001 的 1 个任务移出了 v1.0 的进度计划") {
			found = true
		}
	}
	if !found {
		t.Fatalf("activity %+v", feed.Items)
	}
}

func planReviewDesk(t *testing.T) (*app.Service, *sdkmcp.ClientSession, context.Context) {
	t.Helper()
	pool := storetest.Pool(t)
	svc := app.New(pool)
	ctx := context.Background()
	if _, err := svc.BootstrapAdmin(ctx, "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	logged, err := svc.Login(ctx, "ada@example.com", "correct-horse-1", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	admin := app.Human(logged.User.ID, app.SourceWeb)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", app.VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, admin, "shop", app.AgentInput{Name: "助手", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	return svc, mcpSession(t, ctx, svc, created.Token), ctx
}

func planReviewAdmin(t *testing.T, svc *app.Service) app.Actor {
	t.Helper()
	logged, err := svc.Login(context.Background(), "ada@example.com", "correct-horse-1", "127.0.0.8")
	if err != nil {
		t.Fatal(err)
	}
	return app.Human(logged.User.ID, app.SourceWeb)
}

func toolErr(t *testing.T, ctx context.Context, session *sdkmcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	result, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || result == nil || !result.IsError {
		t.Fatalf("%s: %v %s", name, err, toolText(result))
	}
	return toolText(result)
}

func assertPlanText(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q in %s", part, text)
		}
	}
	if strings.Contains(text, "get_requirement") || strings.Contains(text, "needs a person on the web") {
		t.Fatalf("bad hint %s", text)
	}
}
