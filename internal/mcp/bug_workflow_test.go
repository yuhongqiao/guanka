package mcp_test

import (
	"testing"

	"guanka/internal/app"
)

func TestMCPBugRelease(t *testing.T) {
	ctx := t.Context()
	svc, user, _, c := projectSession(t)
	env, err := svc.CreateEnvironment(ctx, user, "shop", app.EnvironmentInput{Name: "QA", Purpose: "test"})
	if err != nil {
		t.Fatal(err)
	}
	b := toolValue[app.Bug](t, ctx, c, "report_bug", args{"title": "库存有误"})
	fixed := toolValue[app.Bug](t, ctx, c, "resolve_bug", args{"bug": b.Code, "resolution": "fixed", "rowVersion": b.RowVersion})
	d := toolValue[app.Deployment](t, ctx, c, "record_deployment", args{"environment": env.ID.String(), "result": "success", "bugs": []args{{"code": b.Code, "rowVersion": fixed.RowVersion}}})
	if len(d.Bugs) != 1 || d.Bugs[0] != b.Code || len(d.Requirements) != 0 {
		t.Fatal(d)
	}
	page := toolValue[app.Page[app.Bug]](t, ctx, c, "list_bugs", args{"release": "verifiable", "releaseEnvironment": env.ID.String(), "resolver": "me"})
	if page.Total != 1 || page.Items[0].ReleaseStatus != "published" || page.Items[0].ReleaseEnvironments[0].Name != "QA" {
		t.Fatal(page)
	}
}

func TestMCPBugWorkflow(t *testing.T) {
	ctx := t.Context()
	svc, user, agent, c := projectSession(t)
	b := toolValue[app.Bug](t, ctx, c, "report_bug", args{"title": "原问题"})
	confirmed := toolValue[app.Bug](t, ctx, c, "confirm_bug", args{"bug": b.Code, "rowVersion": b.RowVersion})
	if confirmed.ConfirmerName != agent.Agent.Name {
		t.Fatal(confirmed)
	}
	copied := toolValue[app.Bug](t, ctx, c, "copy_bug", args{"bug": b.Code, "rowVersion": confirmed.RowVersion, "title": "类似问题"})
	req := toolValue[app.Requirement](t, ctx, c, "convert_bug_to_requirement", args{"bug": copied.Code, "rowVersion": copied.RowVersion, "title": "调整流程"})
	if req.Version != "" || req.Name != "调整流程" {
		t.Fatal(req)
	}
	items := func(b app.Bug) []args { return []args{{"code": b.Code, "rowVersion": b.RowVersion}} }
	edited := toolValue[app.Page[app.Bug]](t, ctx, c, "update_bugs", args{"items": items(confirmed), "priority": 1}).Items[0]
	if edited.Priority != 1 {
		t.Fatal(edited)
	}
	fixed := toolValue[app.Bug](t, ctx, c, "resolve_bug", args{"bug": b.Code, "rowVersion": edited.RowVersion, "resolution": "fixed", "fixedVersion": "v1.0"})
	if fixed.FixedVersion != "v1.0" {
		t.Fatal(fixed)
	}
	actor := app.Agent(agent.Agent.ID, user.UserID, app.SourceMCP)
	if _, err := svc.CloseBugs(ctx, actor, "shop", []app.BugChange{{Code: b.Code, RowVersion: fixed.RowVersion}}); err == nil {
		t.Fatal("agent closed via human route")
	}
	reopened := toolValue[app.Page[app.Bug]](t, ctx, c, "reactivate_bugs", args{"items": items(fixed), "reason": "复测失败"}).Items[0]
	if reopened.AssigneeID != agent.Agent.ID.String() || reopened.FixedVersion != "" {
		t.Fatal(reopened)
	}
}
