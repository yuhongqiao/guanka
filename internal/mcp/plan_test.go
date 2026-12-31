package mcp_test

import (
	"context"
	"strings"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/store/storetest"
)

func TestPlanTools(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	// Keep the clock between M1 and M2 so the board has a next milestone.
	svc.SetNow(func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local) })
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
	session := mcpSession(t, ctx, svc, created.Token)

	rules := toolValue[struct {
		PlanRules []string `json:"planRules"`
	}](t, ctx, session, "get_rules", map[string]any{})
	joined := strings.Join(rules.PlanRules, "\n")
	if !strings.Contains(joined, "不能删除主线") || !strings.Contains(joined, "不能把里程碑标为已达成") {
		t.Fatalf("rules %v", rules.PlanRules)
	}

	batch := toolValue[struct {
		Tasks []app.Task `json:"tasks"`
	}](t, ctx, session, "create_task", map[string]any{
		"tasks": []map[string]any{
			{"version": "v1.0", "phase": "development", "name": "开户", "line": "收银", "wbs": "1.1", "startsOn": "2026-11-24", "dueOn": "2026-11-28"},
			{"version": "v1.0", "phase": "development", "name": "商品", "line": "收银", "wbs": "1.2", "startsOn": "2026-11-25", "dueOn": "2026-12-04", "predecessors": []string{"1.1 FS"}},
			{"version": "v1.0", "phase": "development", "name": "对接", "line": "支付", "wbs": "2.1", "dueOn": "2026-12-09"},
		},
	})
	if len(batch.Tasks) != 3 || batch.Tasks[0].WBS != "1.1" || batch.Tasks[1].WBS != "1.2" || batch.Tasks[2].WBS != "2.1" {
		t.Fatalf("batch %+v", batch.Tasks)
	}
	due := batch.Tasks[0].DueOn
	refused, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "update_task_plan", Arguments: map[string]any{
		"tasks": []map[string]any{
			{"task": batch.Tasks[0].Ref, "dueOn": "2026-12-01"},
			{"task": batch.Tasks[1].Ref, "startsOn": "2026-12-20"},
		},
	}})
	if err != nil || refused == nil || !refused.IsError {
		t.Fatalf("partial edit %v %s", err, toolText(refused))
	}
	plan := toolValue[app.Plan](t, ctx, session, "get_plan", map[string]any{"version": "v1.0"})
	if plan.Progress.Total != 3 || plan.Progress.Done != 0 || len(plan.Lines) != 2 || len(plan.AllowedActions) != 1 || plan.AllowedActions[0] != "edit" {
		t.Fatalf("progress %+v lines %d actions %v", plan.Progress, len(plan.Lines), plan.AllowedActions)
	}
	for _, task := range plan.Tasks {
		if task.Ref == batch.Tasks[0].Ref && task.DueOn != due {
			t.Fatalf("rolled back due %s, was %s", task.DueOn, due)
		}
	}
	if len(plan.Tasks) < 2 || len(plan.Tasks[1].Conflicts) == 0 || plan.Tasks[1].Workdays == 0 {
		t.Fatalf("warnings %+v", plan.Tasks)
	}

	line := toolValue[app.PlanLineView](t, ctx, session, "save_plan_line", map[string]any{"version": "v1.0", "name": "验收"})
	if line.Name != "验收" || line.Position != 3 {
		t.Fatalf("line %+v", line)
	}
	m1 := toolValue[app.MilestoneView](t, ctx, session, "create_milestone", map[string]any{
		"version": "v1.0", "name": "功能冻结", "date": "2026-12-01", "tasks": []string{"1.1", "1.2"},
	})
	m2 := toolValue[app.MilestoneView](t, ctx, session, "create_milestone", map[string]any{
		"version": "v1.0", "name": "上线", "date": "2026-12-20", "tasks": []string{batch.Tasks[2].Ref},
	})
	if m1.Code != "M1" || m1.Linked != 2 || m2.Code != "M2" || m2.Linked != 1 {
		t.Fatalf("milestones %+v %+v", m1, m2)
	}
	noReason, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "update_milestone", Arguments: map[string]any{
		"id": m1.ID.String(), "date": "2026-12-06",
	}})
	if err != nil || noReason == nil || !noReason.IsError || !strings.Contains(toolText(noReason), "REASON_REQUIRED") {
		t.Fatalf("missing reason %v %s", err, toolText(noReason))
	}
	reach, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "update_milestone", Arguments: map[string]any{
		"id": m2.ID.String(), "name": "上线",
	}})
	if err != nil || reach == nil || reach.IsError {
		t.Fatalf("rename %v %s", err, toolText(reach))
	}
	seen := toolValue[app.Plan](t, ctx, session, "get_plan", map[string]any{"version": "v1.0"})
	if seen.Milestones[0].Code != "M1" || seen.Milestones[0].Date != "2026-12-01" || seen.Progress.Total != 3 {
		t.Fatalf("after refusal %+v progress %+v", seen.Milestones, seen.Progress)
	}
	board := toolValue[app.Board](t, ctx, session, "get_board", map[string]any{"version": "v1.0"})
	if board.Milestones.Next == nil || board.Milestones.Next.Code != "M2" {
		t.Fatalf("board %+v", board.Milestones)
	}
}
