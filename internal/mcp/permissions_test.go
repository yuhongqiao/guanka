package mcp_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/domain"
	"guanka/internal/store/storetest"
)

func rejectOperation(t *testing.T, c *sdkmcp.ClientSession, name string, in args, code string) {
	t.Helper()
	if msg := toolErr(t, t.Context(), c, name, in); !strings.Contains(msg, code) {
		t.Fatalf("%s: want %s, got %s", name, code, msg)
	}
}

func TestMCPRequirementMetadata(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	module := toolValue[app.BugModule](t, ctx, c, "create_bug_module", args{"name": "支付"})
	item := toolValue[app.Requirement](t, ctx, c, "create_requirement", args{"name": "分批退货", "moduleId": module.ID, "dueOn": "2027-03-01", "pool": true, "confirmedAt": "2026-12-10T09:15:00+08:00"})
	if item.QuickTarget != "" {
		t.Fatal("agents must not be offered a review shortcut")
	}
	if _, err := svc.QuickRequirementPhase(ctx, app.Agent(agent.Agent.ID, human.UserID, app.SourceMCP), "shop", item.Code, app.QuickPhaseInput{
		Target: "development", Version: "v1", Reason: "quick", RowVersion: 1, PhaseVersions: []int{1, 1, 1, 1, 1, 1},
	}); err == nil || !strings.Contains(err.Error(), "FORBIDDEN") {
		t.Fatalf("agent bypassed review: %v", err)
	}
	if item.RaisedBy != "" || item.RegisteredKind != "agent" || item.RegisteredBy != agent.Agent.Name || item.ModuleName != module.Name || item.DueOn != "2027-03-01" {
		t.Fatal(item)
	}
	updated := toolValue[app.Requirement](t, ctx, c, "update_requirement", args{"requirement": item.Code, "source": "wechat", "raisedBy": "小林", "rowVersion": item.RowVersion, "confirmedBy": "外部代表"})
	if updated.BusinessConfirmedAt != "" || updated.ConfirmedBy != "外部代表" || updated.ConfirmedAt != "2026-12-10T01:15:00Z" {
		t.Fatal(updated)
	}
	rejectOperation(t, c, "update_requirement", args{"requirement": item.Code, "rowVersion": item.RowVersion, "priority": "low"}, "CONFLICT")
	rejectOperation(t, c, "update_requirement", args{"requirement": item.Code, "rowVersion": 0, "priority": "low"}, "VALIDATION_FAILED")
	if _, err := svc.ConfirmRequirement(ctx, app.Agent(agent.Agent.ID, human.UserID, app.SourceMCP), "shop", item.Code, updated.RowVersion); err == nil {
		t.Fatal("agent confirmed")
	}
	page := toolValue[app.Page[app.Requirement]](t, ctx, c, "list_requirements", args{"moduleId": module.ID, "overview": true})
	if page.Total != 1 || page.Items[0].RaisedBy != "小林" || page.Items[0].Source != "wechat" || page.Items[0].RegisteredBy != agent.Agent.Name {
		t.Fatal(page)
	}
	if _, err := svc.CreateProject(ctx, human, "another", "另一店"); err != nil {
		t.Fatal(err)
	}
	other, err := svc.SaveBugModule(ctx, human, "another", nil, "其他", 0)
	if err != nil {
		t.Fatal(err)
	}
	rejectOperation(t, c, "update_requirement", args{"requirement": item.Code, "moduleId": other.ID}, "VALIDATION_FAILED")
	rejectOperation(t, c, "create_requirement", args{"name": "不跨项目", "pool": true, "moduleId": other.ID}, "VALIDATION_FAILED")
	moved := toolValue[app.Requirement](t, ctx, c, "update_requirement", args{"requirement": item.Code, "moduleId": "", "dueOn": ""})
	if moved.ModuleID != nil || moved.DueOn != "" {
		t.Fatal(moved)
	}
	page = toolValue[app.Page[app.Requirement]](t, ctx, c, "list_requirements", args{"moduleId": "none"})
	if page.Total != 1 {
		t.Fatal(page)
	}
}

func TestMCPTrashAndModuleGrants(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	yes, no := true, false
	patch := func(p app.GrantPatch) {
		t.Helper()
		if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, p); err != nil {
			t.Fatal(err)
		}
	}
	grants := func() domain.MemberGrants {
		return toolValue[domain.MemberGrants](t, ctx, c, "get_agent_permissions", args{})
	}
	if g := grants(); g != (domain.MemberGrants{}) {
		t.Fatalf("not default off: %+v", g)
	}
	module := toolValue[app.BugModule](t, ctx, c, "create_bug_module", args{"name": "收银"})
	target := args{"id": module.ID, "rowVersion": module.RowVersion, "confirm": true}
	bug := toolValue[app.Bug](t, ctx, c, "report_bug", args{"title": "无法退款", "moduleId": module.ID})
	trash := args{"bug": bug.Code, "rowVersion": bug.RowVersion, "confirm": true}
	rejectOperation(t, c, "delete_bug", trash, "FORBIDDEN")
	rejectOperation(t, c, "list_bugs", args{"trash": true}, "FORBIDDEN")
	patch(app.GrantPatch{DeleteBugs: &yes})
	if g := grants(); !g.DeleteBugs || g.DeleteBugModules || g.CloseBugs {
		t.Fatal(g)
	}
	rejectOperation(t, c, "delete_bug_module", target, "FORBIDDEN")
	rejectOperation(t, c, "delete_bug", args{"bug": bug.Code, "rowVersion": bug.RowVersion, "confirm": false}, "VALIDATION_FAILED")
	toolValue[args](t, ctx, c, "delete_bug", trash)
	rejectOperation(t, c, "delete_bug", trash, "CONFLICT")
	hidden := toolValue[app.Page[app.Bug]](t, ctx, c, "list_bugs", args{"trash": true})
	if hidden.Total != 1 || hidden.Items[0].ID != bug.ID {
		t.Fatal(hidden)
	}
	recover := args{"bug": bug.Code, "rowVersion": hidden.Items[0].RowVersion}
	patch(app.GrantPatch{DeleteBugs: &no, DeleteBugModules: &yes})
	rejectOperation(t, c, "restore_bug", recover, "FORBIDDEN")
	rejectOperation(t, c, "delete_bug_module", target, "BUG_MODULE_IN_USE")
	patch(app.GrantPatch{DeleteBugs: &yes})
	toolValue[args](t, ctx, c, "restore_bug", recover)
	if got := toolValue[app.Bug](t, ctx, c, "get_bug", args{"bug": bug.Code}); got.ID != bug.ID {
		t.Fatal(got)
	}
	if _, err := svc.CreateProject(ctx, human, "another", "另一店"); err != nil {
		t.Fatal(err)
	}
	other, err := svc.SaveBugModule(ctx, human, "another", nil, "跨项目", 0)
	if err != nil {
		t.Fatal(err)
	}
	rejectOperation(t, c, "delete_bug_module", args{"id": other.ID, "rowVersion": other.RowVersion, "confirm": true}, "CONFLICT")
	empty := toolValue[app.BugModule](t, ctx, c, "create_bug_module", args{"name": "待清理"})
	target["id"] = empty.ID
	target["rowVersion"] = empty.RowVersion + 1
	rejectOperation(t, c, "delete_bug_module", target, "CONFLICT")
	target["rowVersion"] = empty.RowVersion
	toolValue[args](t, ctx, c, "delete_bug_module", target)
	paused := "paused"
	if _, err := svc.PatchProject(ctx, human, "shop", app.ProjectPatch{Status: &paused}); err != nil {
		t.Fatal(err)
	}
	if g := grants(); g.DeleteBugs || g.DeleteBugModules {
		t.Fatal("write grants on paused project")
	}
	list, err := svc.ListAgents(ctx, human, "shop")
	if err != nil || len(list.Items) != 1 || !list.Items[0].Grants.DeleteBugs || list.Items[0].EffectiveGrants == nil || *list.Items[0].EffectiveGrants != (domain.MemberGrants{}) {
		t.Fatalf("paused project: %+v %v", list, err)
	}
	rejectOperation(t, c, "delete_bug_module", target, "PROJECT_NOT_ACTIVE")
	active := "active"
	if _, err := svc.PatchProject(ctx, human, "shop", app.ProjectPatch{Status: &active}); err != nil {
		t.Fatal(err)
	}
	patch(app.GrantPatch{DeleteBugModules: &no})
	rejectOperation(t, c, "delete_bug_module", target, "FORBIDDEN")
}

func TestMCPProjectActionsFollowGrants(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	for _, tc := range []struct {
		role           string
		grant, canEdit bool
	}{
		{"developer", true, true},
		{"manager", false, false},
		{"manager", true, true},
		{"guest", true, false},
	} {
		if _, err := svc.UpdateMember(ctx, human, "shop", agent.Agent.MemberID, tc.role, "active"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{EditProject: &tc.grant}); err != nil {
			t.Fatal(err)
		}
		read := toolValue[app.Project](t, ctx, c, "get_project", args{})
		if slices.Contains(read.AllowedActions, "edit") != tc.canEdit {
			t.Errorf("%s: actions %v", tc.role, read.AllowedActions)
		}
		input := args{"summary": "资料已更新"}
		if !tc.canEdit {
			rejectOperation(t, c, "update_project", input, "FORBIDDEN")
			continue
		}
		saved := toolValue[app.Project](t, ctx, c, "update_project", input)
		if !slices.Equal(saved.AllowedActions, []string{"edit"}) {
			t.Errorf("updated project: %v", saved.AllowedActions)
		}
	}
}

func TestMCPMethodologyPreservesConcurrentReminder(t *testing.T) {
	ctx := t.Context()
	pool := storetest.Pool(t)
	svc := app.New(pool)
	human, agent, server := setupMCPShop(t, svc, nil)
	c := connectMCP(t, ctx, server.URL, agent.Token)
	yes := true
	if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{ManageSprints: &yes}); err != nil {
		t.Fatal(err)
	}
	// Keep the reminder update uncommitted until MCP is waiting for the project lock.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "UPDATE project SET review_remind_days=3, digest_enabled=true WHERE code='shop'"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		result, err := c.CallTool(ctx, &sdkmcp.CallToolParams{Name: "update_methodology", Arguments: args{"sprintDays": 10}})
		if err == nil && result.IsError {
			t.Errorf("update_methodology: %s", toolText(result))
		}
		done <- err
	}()
	const waitSQL = `SELECT EXISTS (
		SELECT 1 FROM pg_locks
		WHERE locktype = 'transactionid' AND transactionid = pg_current_xact_id()::xid AND NOT granted
	)`
	for deadline := time.Now().Add(5 * time.Second); ; {
		var waiting bool
		if err := tx.QueryRow(ctx, waitSQL).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("MCP did not reach the project lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	current := toolValue[app.Methodology](t, ctx, c, "get_methodology", args{})
	if current.SprintDays != 10 || current.ReviewRemindDays != 3 || !current.DigestEnabled {
		t.Fatalf("concurrent edit overwritten: %+v", current)
	}
	saved := toolValue[app.Methodology](t, ctx, c, "update_methodology", args{"digestEnabled": false, "reviewRemindDays": 0})
	if saved.SprintDays != 10 || saved.ReviewRemindDays != 0 || saved.DigestEnabled {
		t.Fatal(saved)
	}
}

func TestMCPPlanAndManagementGrants(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	yes := true
	line := toolValue[app.PlanLineView](t, ctx, c, "save_plan_line", args{"name": "主线"})
	ms := toolValue[app.MilestoneView](t, ctx, c, "create_milestone", args{"name": "样品", "date": "2026-10-01"})
	ref := args{"id": line.ID, "confirm": true}
	milestone := args{"id": ms.ID, "confirm": true}
	rejectOperation(t, c, "delete_plan_line", ref, "FORBIDDEN")
	rejectOperation(t, c, "delete_milestone", milestone, "FORBIDDEN")
	rejectOperation(t, c, "create_sprint", args{"name": "冲刺", "version": "v1.0"}, "FORBIDDEN")
	rejectOperation(t, c, "create_version", args{"code": "v2"}, "FORBIDDEN")
	if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{ManageMilestones: &yes, DeletePlanLines: &yes, EditProject: &yes, ManageVersions: &yes, CreateBaselines: &yes, AddDecisions: &yes, ManageSprints: &yes, EditEnvironments: &yes}); err != nil {
		t.Fatal(err)
	}
	toolValue[args](t, ctx, c, "delete_plan_line", ref)
	reached := toolValue[app.MilestoneView](t, ctx, c, "reach_milestone", args{"id": ms.ID, "rowVersion": ms.RowVersion})
	toolValue[args](t, ctx, c, "unreach_milestone", args{"id": ms.ID, "rowVersion": reached.RowVersion, "reason": "待复核"})
	rejectOperation(t, c, "delete_milestone", milestone, "FORBIDDEN")
	if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{DeleteMilestones: &yes}); err != nil {
		t.Fatal(err)
	}
	toolValue[args](t, ctx, c, "delete_milestone", milestone)
	toolValue[args](t, ctx, c, "update_project", args{"summary": "更新范围"})
	toolValue[args](t, ctx, c, "create_version", args{"code": "v2", "dates": args{"requirement": "2026-10-01"}})
	toolValue[args](t, ctx, c, "update_version", args{"code": "v2", "dates": args{"requirement": "2026-10-02"}, "reason": "计划变更"})
	toolValue[args](t, ctx, c, "create_baseline", args{"name": "首版", "version": "v2"})
	decision := toolValue[app.Decision](t, ctx, c, "add_decision", args{"summary": "延后", "reason": "同步测试"})
	if !strings.Contains(decision.Summary, "[AI]") {
		t.Fatal(decision)
	}
	env := toolValue[app.Environment](t, ctx, c, "create_environment", args{"name": "验证", "purpose": "test"})
	for _, action := range env.AllowedActions {
		if action == "credential" {
			t.Fatal("credential management was advertised")
		}
	}
	toolValue[args](t, ctx, c, "update_environment", args{"id": env.ID, "rowVersion": env.RowVersion, "name": "验证二"})
	toolValue[args](t, ctx, c, "update_methodology", args{"sprintDays": 10})
	sprint := toolValue[app.Sprint](t, ctx, c, "create_sprint", args{"version": "v2", "name": "首轮"})
	active := toolValue[app.Sprint](t, ctx, c, "start_sprint", args{"sprint": sprint.ID, "rowVersion": sprint.RowVersion})
	toolValue[args](t, ctx, c, "close_sprint", args{"sprint": sprint.ID, "rowVersion": active.RowVersion, "move": "unscheduled"})
	ai := app.Agent(agent.Agent.ID, human.UserID, app.SourceMCP)
	if _, err := svc.SetAgentGrants(ctx, ai, "shop", agent.Agent.ID, app.GrantPatch{DisableUsers: &yes}); err == nil {
		t.Fatal("agent delegated to itself")
	}
	status := "closed"
	if _, err := svc.PatchProject(ctx, ai, "shop", app.ProjectPatch{Status: &status}); err == nil {
		t.Fatal("profile grant allowed closing the project")
	}
	if _, err := svc.UpdateMethodology(ctx, ai, "shop", app.Methodology{SkippedPhases: []string{"prototype"}, SprintDays: 7}); err == nil {
		t.Fatal("changed skipped phases")
	}
}

func TestMCPOrganizationGrants(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	yes := true
	grant := func(p app.GrantPatch) {
		t.Helper()
		if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, p); err != nil {
			t.Fatal(err)
		}
	}
	grant(app.GrantPatch{EditDepartments: &yes, RemoveMembers: &yes})
	dept := toolValue[app.Department](t, ctx, c, "create_department", args{"name": "原部门"})
	toolValue[args](t, ctx, c, "rename_department", args{"id": dept.ID, "name": "新部门"})
	target := args{"id": dept.ID, "name": "原部门", "confirm": true}
	rejectOperation(t, c, "delete_department", target, "FORBIDDEN")
	grant(app.GrantPatch{DeleteDepartments: &yes})
	rejectOperation(t, c, "delete_department", target, "CONFLICT")
	target["name"] = "新部门"
	id := dept.ID.String()
	if _, err := svc.PatchProject(ctx, human, "shop", app.ProjectPatch{DepartmentID: &id}); err != nil {
		t.Fatal(err)
	}
	rejectOperation(t, c, "delete_department", target, "DEPARTMENT_IN_USE")
	id = ""
	if _, err := svc.PatchProject(ctx, human, "shop", app.ProjectPatch{DepartmentID: &id}); err != nil {
		t.Fatal(err)
	}
	toolValue[args](t, ctx, c, "delete_department", target)
	const password = "sample-long-passphrase"
	member := func(email, role string) app.User {
		t.Helper()
		u, err := svc.CreateUser(ctx, human, email, "成员", password, false)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = svc.AddMember(ctx, human, "shop", email, role); err != nil {
			t.Fatal(err)
		}
		return u
	}
	user := member("member@example.com", "developer")
	logged, err := svc.Login(ctx, user.Email, password, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	stop := func(u app.User) args {
		return args{"userId": u.ID, "login": u.Email, "confirm": true, "reason": "账号停用"}
	}
	rejectOperation(t, c, "disable_user", stop(user), "FORBIDDEN")
	profile := args{"userId": user.ID, "login": user.Email, "name": "成员一", "jobTitle": "研发"}
	rejectOperation(t, c, "update_user_profile", profile, "FORBIDDEN")
	grant(app.GrantPatch{EditUsers: &yes})
	toolValue[args](t, ctx, c, "update_user_profile", profile)
	if saved, err := svc.GetAccount(ctx, human, user.ID); err != nil || saved.Name != "成员一" || saved.JobTitle != "研发" || saved.Status != "active" {
		t.Fatal(saved.Name, err)
	}
	rejectOperation(t, c, "disable_user", stop(user), "FORBIDDEN")
	grant(app.GrantPatch{DisableUsers: &yes})
	rejectOperation(t, c, "disable_user", stop(member("pm@example.com", "manager")), "FORBIDDEN")
	rejectOperation(t, c, "disable_user", args{"userId": human.UserID, "login": "ada@example.com", "confirm": true, "reason": "停用"}, "FORBIDDEN")
	other := member("shared@example.com", "tester")
	if _, err = svc.CreateProject(ctx, human, "another", "另一店"); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.AddMember(ctx, human, "another", other.Email, "developer"); err != nil {
		t.Fatal(err)
	}
	rejectOperation(t, c, "disable_user", stop(other), "FORBIDDEN")
	approver := member("reviewer@example.com", "business")
	if _, err = svc.UpdatePhaseConfig(ctx, human, "shop", "requirement", "all", nil, []uuid.UUID{approver.ID}); err != nil {
		t.Fatal(err)
	}
	rejectOperation(t, c, "disable_user", stop(approver), "FORBIDDEN")
	wrong := stop(user)
	wrong["login"] = other.Email
	rejectOperation(t, c, "disable_user", wrong, "CONFLICT")
	wrong = stop(user)
	wrong["confirm"] = false
	rejectOperation(t, c, "disable_user", wrong, "VALIDATION_FAILED")
	if _, err = svc.CurrentUser(ctx, logged.Token); err != nil {
		t.Fatal(err)
	}
	toolValue[args](t, ctx, c, "disable_user", stop(user))
	history, err := svc.ListActivity(ctx, human, "shop", app.ActivityFilter{ObjectType: "user", ObjectID: &user.ID})
	if err != nil || len(history.Items) < 2 || history.Items[0].ActorKind != "agent" || history.Items[0].Action != "user.updated" {
		t.Fatalf("user action missing attribution: %+v %v", history, err)
	}
	if _, err = svc.CurrentUser(ctx, logged.Token); err == nil {
		t.Fatal("session survived deactivation")
	}
	if saved, err := svc.GetAccount(ctx, human, user.ID); err != nil || saved.Status != "disabled" {
		t.Fatal(saved.Status, err)
	}
}

func TestMCPWithdrawOnlyOwnReview(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	if _, err := svc.UpdatePhaseConfig(ctx, human, "shop", "requirement", "all", nil, []uuid.UUID{human.UserID}); err != nil {
		t.Fatal(err)
	}
	req := toolValue[app.Requirement](t, ctx, c, "create_requirement", args{"name": "对账", "version": "v1.0"})
	request := app.ReviewRequest{Version: "v1.0", Phase: "requirement", Items: []app.ReviewRequestItem{{Requirement: req.Code, Links: []string{"https://example.com/req"}}}}
	ai := app.Agent(agent.Agent.ID, human.UserID, app.SourceMCP)
	first, err := svc.RequestReview(ctx, ai, "shop", request)
	if err != nil {
		t.Fatal(err)
	}
	rejectOperation(t, c, "withdraw_review", args{"id": first.ID}, "FORBIDDEN")
	yes := true
	if _, err = svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{WithdrawReviews: &yes}); err != nil {
		t.Fatal(err)
	}
	result := toolValue[app.Review](t, ctx, c, "withdraw_review", args{"id": first.ID})
	if result.Status != "withdrawn" {
		t.Fatal(result.Status)
	}
	second, err := svc.RequestReview(ctx, human, "shop", request)
	if err != nil {
		t.Fatal(err)
	}
	rejectOperation(t, c, "withdraw_review", args{"id": second.ID}, "FORBIDDEN")
	if _, err = svc.Vote(ctx, ai, "shop", second.ID, app.VoteInput{Conclusion: "pass"}); err == nil {
		t.Fatal("review withdrawal allowed a vote")
	}
}

func TestMCPRequirementLifecycle(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	grant := func(close, trash bool) {
		t.Helper()
		_, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{CloseRequirements: &close, DeleteRequirements: &trash})
		if err != nil {
			t.Fatal(err)
		}
	}
	row := toolValue[app.Requirement](t, ctx, c, "create_requirement", args{"name": "补录退款", "pool": true, "storyPoints": 3})
	matches := toolValue[app.Page[app.Requirement]](t, ctx, c, "list_requirements", args{"pool": true, "search": "退款", "phase": "requirement", "status": "in_progress"})
	if matches.Total != 1 || matches.Items[0].ID != row.ID {
		t.Fatal(matches)
	}
	missing := toolValue[app.Page[app.Requirement]](t, ctx, c, "list_requirements", args{"search": "退款", "status": "blocked"})
	if missing.Total != 0 {
		t.Fatal(missing)
	}
	edit := args{"requirement": row.Code, "rowVersion": row.RowVersion}
	rejectOperation(t, c, "close_requirement", edit, "FORBIDDEN")
	rejectOperation(t, c, "list_requirements", args{"state": "trash"}, "FORBIDDEN")
	rejectOperation(t, c, "export_requirements", args{"state": "trash"}, "FORBIDDEN")
	grant(true, false)
	toolValue[args](t, ctx, c, "close_requirement", edit)
	closed := toolValue[app.Page[app.Requirement]](t, ctx, c, "list_requirements", args{"state": "closed"})
	if closed.Total != 1 || closed.Items[0].ClosedAt == "" {
		t.Fatal(closed)
	}
	export := toolValue[map[string]string](t, ctx, c, "export_requirements", args{"state": "closed", "search": "退款", "status": "in_progress"})
	if !strings.Contains(export["csv"], row.Code) || !strings.HasSuffix(export["csv"], ",3\n") {
		t.Fatal(export)
	}
	edit["rowVersion"] = closed.Items[0].RowVersion
	toolValue[args](t, ctx, c, "reopen_requirement", edit)
	edit["rowVersion"] = row.RowVersion + 2
	edit["confirm"] = true
	rejectOperation(t, c, "delete_requirement", edit, "FORBIDDEN")
	grant(false, true)
	rejectOperation(t, c, "close_requirement", edit, "FORBIDDEN")
	edit["confirm"] = false
	rejectOperation(t, c, "delete_requirement", edit, "VALIDATION_FAILED")
	edit["confirm"] = true
	toolValue[args](t, ctx, c, "delete_requirement", edit)
	trash := toolValue[app.Page[app.Requirement]](t, ctx, c, "list_requirements", args{"state": "trash"})
	if trash.Total != 1 || trash.Items[0].DeletedAt == "" {
		t.Fatal(trash)
	}
	edit["rowVersion"] = trash.Items[0].RowVersion
	grant(false, false)
	rejectOperation(t, c, "restore_requirement", edit, "FORBIDDEN")
	grant(false, true)
	toolValue[args](t, ctx, c, "restore_requirement", edit)
}

func TestMCPRequirementHandoff(t *testing.T) {
	svc, human, _, c := projectSession(t)
	ctx := t.Context()
	item := toolValue[app.Requirement](t, ctx, c, "create_requirement", args{"name": "退款", "pool": true})
	input := args{"action": "assign", "items": []args{{"code": item.Code, "rowVersion": item.RowVersion}}, "team": args{"testerId": human.UserID}}
	toolValue[map[string]bool](t, ctx, c, "handoff_requirements", input)
	page := toolValue[app.Page[app.Requirement]](t, ctx, c, "list_requirements", args{"participantId": human.UserID, "overview": true})
	if page.Total != 1 || page.Items[0].TesterID == nil || *page.Items[0].TesterID != human.UserID {
		t.Fatal(page)
	}
	rejectOperation(t, c, "handoff_requirements", input, "CONFLICT")
	rejectOperation(t, c, "handoff_requirements", args{"action": "accept", "items": []args{{"code": item.Code, "rowVersion": page.Items[0].RowVersion}}}, "FORBIDDEN")
	item = page.Items[0]
	id := human.UserID.String()
	for _, phase := range []string{"development", "testing"} {
		var versions []int
		for _, p := range item.Phases {
			versions = append(versions, p.RowVersion)
		}
		in := app.QuickPhaseInput{Target: phase, Version: "v1.0", Reason: "快速迭代", RowVersion: item.RowVersion, PhaseVersions: versions}
		if phase == "testing" {
			in.Team = app.TeamInput{ProductID: &id, DeveloperID: &id}
		}
		var err error
		item, err = svc.QuickRequirementPhase(ctx, human, "shop", item.Code, in)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, action := range []string{"start", "return", "submit", "start", "pass", "accept"} {
		input := args{"action": action, "items": []args{{"code": item.Code, "rowVersion": item.RowVersion}}, "note": "复核退款"}
		if action == "accept" {
			rejectOperation(t, c, "handoff_requirements", input, "FORBIDDEN")
			break
		}
		toolValue[map[string]bool](t, ctx, c, "handoff_requirements", input)
		item = toolValue[app.Page[app.Requirement]](t, ctx, c, "list_requirements", args{}).Items[0]
	}
	if item.Handoff != "verified" || item.CurrentPhase != "testing" || slices.Contains(item.HandoffActions, "accept") {
		t.Fatal(item)
	}
}
