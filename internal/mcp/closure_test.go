package mcp_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"guanka/internal/app"
	"guanka/internal/domain"
)

func TestMCPAgentClosure(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	id := agent.Agent.ID
	actor := app.Agent(id, human.UserID, app.SourceMCP)
	yes := true
	toolValue[app.Requirement](t, ctx, c, "create_requirement", args{"name": "结算", "version": "v1.0"})
	task := toolValue[app.Task](t, ctx, c, "create_task", args{"requirement": "REQ-001", "phase": "requirement", "name": "旧规则"})
	bug := toolValue[app.Bug](t, ctx, c, "report_bug", args{"title": "复核金额"})
	cancel := args{"task": task.Ref, "reason": "旧规则已废止", "rowVersion": task.RowVersion}
	closeIn := args{"bug": bug.Code, "reason": "对账回归通过", "rowVersion": bug.RowVersion}
	reject := func(name string, in args, code string) {
		t.Helper()
		if got := toolErr(t, ctx, c, name, in); !strings.Contains(got, code) {
			t.Fatalf("%s: expected %s; %s", name, code, got)
		}
	}
	for name, in := range map[string]args{"cancel_task": cancel, "close_bug": closeIn, "batch_cancel_tasks": {}, "batch_close_bugs": {}} {
		reject(name, in, "FORBIDDEN")
	}
	if _, err := svc.SetAgentGrants(ctx, actor, "shop", id, app.GrantPatch{CancelTasks: &yes}); err == nil {
		t.Fatal("self grant")
	}
	if _, err := svc.SetAgentGrants(ctx, human, "shop", id, app.GrantPatch{CancelTasks: &yes}); err != nil {
		t.Fatal(err)
	}
	reject("close_bug", closeIn, "FORBIDDEN")
	reject("cancel_task", args{"task": task.Ref, "reason": " ", "rowVersion": task.RowVersion}, "REASON_REQUIRED")
	reject("cancel_task", args{"task": task.Ref, "reason": "过时", "rowVersion": 999}, "CONFLICT")
	shown := toolValue[app.Task](t, ctx, c, "get_task", args{"task": task.Ref})
	if !slices.Contains(shown.AllowedActions, "cancel") {
		t.Fatal(shown.AllowedActions)
	}
	if _, err := svc.CancelTask(ctx, actor, "shop", task.Ref, task.RowVersion, "通用接口"); err == nil {
		t.Fatal("human route exposed")
	}
	cancelled := toolValue[app.ClosureRow](t, ctx, c, "cancel_task", cancel)
	if cancelled.Status != "cancelled" || cancelled.RowVersion != task.RowVersion+1 {
		t.Fatal(cancelled)
	}
	cancel["rowVersion"] = cancelled.RowVersion
	reject("cancel_task", cancel, "STATUS_NOT_ALLOWED")
	if _, err := svc.SetAgentGrants(ctx, human, "shop", id, app.GrantPatch{CloseBugs: &yes}); err != nil {
		t.Fatal(err)
	}
	reject("close_bug", closeIn, "STATUS_NOT_ALLOWED")
	resolved := toolValue[app.Bug](t, ctx, c, "resolve_bug", args{"bug": bug.Code, "resolution": "fixed", "rowVersion": bug.RowVersion})
	if !slices.Contains(resolved.AllowedActions, "close") {
		t.Fatal(resolved.AllowedActions)
	}
	reject("close_bug", closeIn, "CONFLICT")
	reject("close_bug", args{"bug": bug.Code, "rowVersion": resolved.RowVersion, "reason": "   "}, "REASON_REQUIRED")
	closeIn["rowVersion"] = resolved.RowVersion
	toolValue[app.ClosureRow](t, ctx, c, "close_bug", closeIn)
	closed := toolValue[app.Bug](t, ctx, c, "get_bug", args{"bug": bug.Code})
	if closed.Status != "closed" || closed.CloserKind != "agent" || closed.CloserName != agent.Agent.Name || closed.CloserOwner == "" || closed.Resolution != "fixed" {
		t.Fatalf("closer: %+v", closed)
	}
	activity, err := svc.ListActivity(ctx, human, "shop", app.ActivityFilter{AgentID: &id})
	if err != nil {
		t.Fatal(err)
	}
	reasons := map[string]string{}
	for _, a := range activity.Items {
		if a.ActorKind == "agent" && a.OwnerName != "" && a.Note != nil {
			reasons[a.Action] = a.Note.Reason
		}
	}
	if reasons["bug.closed"] != closeIn["reason"] || reasons["task.cancelled"] != cancel["reason"] {
		t.Fatal(reasons)
	}
	opened := toolValue[app.Bug](t, ctx, c, "reactivate_bug", args{"bug": bug.Code, "reason": "回归失败", "rowVersion": closed.RowVersion})
	if opened.CloserName != "" || opened.CloserKind != "" || opened.CloserOwner != "" || opened.ClosedAt != "" {
		t.Fatal("stale closer")
	}
}

func TestMCPBatchCancelTasks(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	grant := func(on bool) {
		t.Helper()
		if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{CancelTasks: &on}); err != nil {
			t.Fatal(err)
		}
	}
	grant(true)
	drafts := make([]app.TaskDraft, 66)
	for i := range drafts {
		drafts[i] = app.TaskDraft{Version: "v1.0", Input: app.TaskInput{Phase: "requirement", Name: fmt.Sprintf("旧任务 %d", i+1)}}
	}
	tasks, err := svc.CreateTasks(ctx, human, "shop", drafts)
	if err != nil {
		t.Fatal(err)
	}
	items := make([]app.ClosureTarget, len(tasks))
	for i, row := range tasks {
		items[i] = app.ClosureTarget{Ref: row.Ref, RowVersion: row.RowVersion}
	}
	const tool = "batch_cancel_tasks"
	const reason = "本期已移除"
	input := args{"items": items, "reason": reason}
	alias := app.ClosureTarget{Ref: tasks[0].ID.String(), RowVersion: tasks[0].RowVersion}
	for _, bad := range [][]app.ClosureTarget{{}, {items[0], alias}, make([]app.ClosureTarget, 101), {{Ref: items[0].Ref}}} {
		if !strings.Contains(toolErr(t, ctx, c, tool, args{"items": bad, "reason": reason}), "VALIDATION_FAILED") {
			t.Fatal("invalid batch")
		}
	}
	preview := func() args {
		t.Helper()
		plan := toolValue[app.ClosureBatch](t, ctx, c, tool, input)
		if plan.Committed || plan.PreviewID == nil || plan.Count != 66 || plan.Items[0].Title != tasks[0].Name || plan.ExpiresAt == nil {
			t.Fatalf("unexpected preview: %+v", plan.Items[0])
		}
		return args{"previewId": plan.PreviewID, "confirm": true}
	}
	commit := preview()
	for _, bad := range []args{{"confirm": true}, {"previewId": commit["previewId"]}, {"confirm": true, "previewId": commit["previewId"], "reason": "篡改"}, {"confirm": true, "previewId": commit["previewId"], "items": items}} {
		if !strings.Contains(toolErr(t, ctx, c, tool, bad), "VALIDATION_FAILED") {
			t.Fatal("bad confirmation")
		}
	}
	grant(false)
	if !strings.Contains(toolErr(t, ctx, c, tool, commit), "FORBIDDEN") {
		t.Fatal("revoked")
	}
	grant(true)
	if !strings.Contains(toolErr(t, ctx, c, tool, commit), "CONFLICT") {
		t.Fatal("revived preview")
	}
	commit = preview()
	later := svc.Now().Add(11 * time.Minute)
	svc.SetNow(func() time.Time { return later })
	if !strings.Contains(toolErr(t, ctx, c, tool, commit), "CONFLICT") {
		t.Fatal("expired preview")
	}
	commit = preview()
	last, err := svc.ClaimTask(ctx, human, "shop", tasks[65].Ref)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(toolErr(t, ctx, c, tool, commit), "CONFLICT") {
		t.Fatal("stale batch")
	}
	plan := toolValue[app.ClosureBatch](t, ctx, c, tool, input)
	if plan.PreviewID != nil || plan.Items[65].Problem == "" || plan.Items[0].Status != "not_started" {
		t.Fatal("partial change or invalid preview")
	}
	items[65].RowVersion = last.RowVersion
	commit = preview()
	result := toolValue[app.ClosureBatch](t, ctx, c, tool, commit)
	if !result.Committed || len(result.Items) != 66 {
		t.Fatal("not committed")
	}
	if !strings.Contains(toolErr(t, ctx, c, tool, commit), "CONFLICT") {
		t.Fatal("replay")
	}
	list, err := svc.ListTasks(ctx, human, "shop", app.TaskFilter{Status: "cancelled"})
	if err != nil || list.Total != 66 {
		t.Fatalf("cancelled=%d %v", list.Total, err)
	}
	feed, err := svc.ListActivity(ctx, human, "shop", app.ActivityFilter{AgentID: &agent.Agent.ID, Limit: 100})
	if err != nil || feed.Total != 66 {
		t.Fatalf("activities=%d %v", feed.Total, err)
	}
	for _, a := range feed.Items {
		if a.Action != "task.cancelled" || a.Note == nil || a.Note.Reason != reason {
			t.Fatal(a)
		}
	}
}

func TestMCPBatchCloseBugs(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	yes := true
	both := app.GrantPatch{CloseBugs: &yes, CancelTasks: &yes}
	if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, both); err != nil {
		t.Fatal(err)
	}
	const tool = "batch_close_bugs"
	var items []args
	for _, title := range []string{"小数位", "汇总"} {
		b := toolValue[app.Bug](t, ctx, c, "report_bug", args{"title": title})
		items = append(items, args{"code": b.Code, "rowVersion": b.RowVersion})
	}
	in := args{"items": items, "reason": "回归结果与预期一致"}
	if invalid := toolValue[app.ClosureBatch](t, ctx, c, tool, in); invalid.PreviewID != nil || invalid.Items[0].Problem == "" {
		t.Fatal("active bug accepted")
	}
	resolved := toolValue[app.Page[app.Bug]](t, ctx, c, "resolve_bugs", args{"items": items, "resolution": "fixed"})
	for i, row := range resolved.Items {
		items[i] = args{"code": row.Code, "rowVersion": row.RowVersion}
	}
	plan := toolValue[app.ClosureBatch](t, ctx, c, tool, in)
	if plan.PreviewID == nil || plan.Count != 2 {
		t.Fatal(plan)
	}
	commit := args{"previewId": plan.PreviewID, "confirm": true}
	if !strings.Contains(toolErr(t, ctx, c, "batch_cancel_tasks", commit), "CONFLICT") {
		t.Fatal("wrong operation")
	}
	for _, code := range []string{"shop", "other"} {
		if code == "other" {
			if _, err := svc.CreateProject(ctx, human, code, "另一项目"); err != nil {
				t.Fatal(err)
			}
		}
		other, err := svc.CreateAgent(ctx, human, code, app.AgentInput{Name: "另一助手", Role: "tester"}, "http://localhost:3000")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = svc.SetAgentGrants(ctx, human, code, other.Agent.ID, both); err != nil {
			t.Fatal(err)
		}
		if _, err = svc.BatchClosure(ctx, app.Agent(other.Agent.ID, human.UserID, app.SourceMCP), code, domain.CloseBug, nil, "", plan.PreviewID, true); !errors.Is(err, app.ErrConflict) {
			t.Fatalf("wrong caller/project %v", err)
		}
	}
	result := toolValue[app.ClosureBatch](t, ctx, c, tool, commit)
	if !result.Committed || result.Items[1].Status != "closed" {
		t.Fatal(result)
	}
	if _, err := svc.PatchProject(ctx, human, "shop", app.ProjectPatch{Status: new(domain.ProjectPaused)}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(toolErr(t, ctx, c, tool, in), "PROJECT_NOT_ACTIVE") {
		t.Fatal("paused project")
	}
}
