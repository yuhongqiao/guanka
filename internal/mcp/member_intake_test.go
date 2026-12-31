package mcp_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"guanka/internal/app"
)

func TestMCPMemberIntake(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	agentID := agent.Agent.ID
	actor := app.Agent(agentID, human.UserID, app.SourceMCP)
	yes, no := true, false
	all := app.GrantPatch{CreateUsers: &yes, AddMembers: &yes, EditRoles: &yes, RemoveMembers: &yes}
	grant := func(p app.GrantPatch) {
		t.Helper()
		if _, err := svc.SetAgentGrants(ctx, human, "shop", agentID, p); err != nil {
			t.Fatal(err)
		}
	}
	lookup := args{"emails": []string{"mei@example.com"}}
	people := args{"mode": "onboard", "people": []args{
		{"name": "梅", "email": " MEI@example.com ", "role": "tester"},
		{"name": "明", "email": "ming@example.com", "role": "developer"},
		{"email": "broken", "role": "guest"},
		{"email": "boss@example.com", "role": "manager", "name": "经理"},
		{"name": "空", "email": "none@example.com", "department": "未知", "role": "tester"},
		{"name": "重复", "email": "dup@example.com", "role": "developer"},
		{"name": "重复", "email": "DUP@example.com", "role": "tester"},
	}}
	for name, in := range map[string]args{"lookup_users": lookup, "list_departments": {}, "preview_member_import": people, "remove_member": {"memberId": agent.Agent.MemberID}} {
		if !strings.Contains(toolErr(t, ctx, c, name, in), "FORBIDDEN") {
			t.Errorf("default access: %s", name)
		}
	}
	if _, err := svc.SetAgentGrants(ctx, actor, "shop", agentID, all); err == nil {
		t.Fatal("agent granted itself access")
	}
	if _, err := svc.CreateProject(ctx, human, "other", "另一个项目"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetAgentGrants(ctx, human, "other", agentID, all); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("cross-project grant: %v", err)
	}
	grant(all)
	toolValue[args](t, ctx, c, "list_departments", args{})
	preview := toolValue[app.MemberImport](t, ctx, c, "preview_member_import", people)
	if preview.Count != 2 || preview.Items[2].Action != "invalid_email" || preview.Items[3].Action != "invalid_role" || preview.Items[4].Action != "unknown_department" || preview.Items[5].Action != "duplicate" {
		t.Fatalf("preview %+v", preview)
	}
	if current := toolValue[app.Page[app.AccountMatch]](t, ctx, c, "lookup_users", lookup); current.Items[0].Status != "missing" {
		t.Fatal("preview wrote users")
	}
	commit := args{"previewId": preview.PreviewID, "confirm": true}
	if !strings.Contains(toolErr(t, ctx, c, "batch_add_members", commit), "CONFLICT") {
		t.Fatal("wrong mode")
	}
	if !strings.Contains(toolErr(t, ctx, c, "onboard_members", args{"previewId": preview.PreviewID, "confirm": false}), "VALIDATION_FAILED") {
		t.Fatal("missing confirmation")
	}
	if _, err := svc.ImportMembers(ctx, human, "shop", "onboard", nil, preview.PreviewID); !errors.Is(err, app.ErrConflict) {
		t.Fatal("another caller reused preview")
	}
	grant(app.GrantPatch{AddMembers: &no})
	if !strings.Contains(toolErr(t, ctx, c, "onboard_members", commit), "FORBIDDEN") {
		t.Fatal("revocation not honored")
	}
	grant(all)
	result := toolValue[args](t, ctx, c, "onboard_members", commit)
	if result["committed"] != true || structuredContains(t, result, "password") {
		t.Fatalf("unexpected result %+v", result)
	}
	if !strings.Contains(toolErr(t, ctx, c, "onboard_members", commit), "CONFLICT") {
		t.Fatal("replay")
	}
	if again := toolValue[app.MemberImport](t, ctx, c, "preview_member_import", people); again.Count != 0 || again.Items[0].Action != "member" {
		t.Fatal("duplicate account or membership")
	}
	setup, err := svc.MemberSetup(ctx, human, "shop")
	if err != nil || len(setup.Initial) != 2 {
		t.Fatalf("setup %+v %v", setup, err)
	}
	ids := []uuid.UUID{setup.Initial[0].ID, setup.Initial[1].ID}
	if _, err = svc.IssueInitialPasswords(ctx, actor, "shop", ids); err == nil {
		t.Fatal("AI obtained passwords")
	}
	passwords, err := svc.IssueInitialPasswords(ctx, human, "shop", ids)
	if err != nil || len(passwords) != 2 || passwords[0].Password == passwords[1].Password {
		t.Fatalf("password issuance %v", err)
	}
	if _, err = svc.IssueInitialPasswords(ctx, human, "shop", ids); !errors.Is(err, app.ErrConflict) {
		t.Fatal("password reissued")
	}
	login, err := svc.Login(ctx, passwords[0].Email, passwords[0].Password, "127.0.0.1")
	if err != nil || !login.User.MustChangePassword || login.User.IsAdmin {
		t.Fatalf("ordinary first login %v", err)
	}
	var target, owner uuid.UUID
	for _, item := range toolValue[app.Page[app.Member]](t, ctx, c, "list_members", args{}).Items {
		if item.Email == "mei@example.com" {
			target = item.ID
		}
		if item.UserID != nil && *item.UserID == human.UserID {
			owner = item.ID
		}
	}
	for _, id := range []uuid.UUID{owner, agent.Agent.MemberID} {
		if !strings.Contains(toolErr(t, ctx, c, "update_member_role", args{"memberId": id, "role": "manager"}), "FORBIDDEN") {
			t.Fatal("modified agent or owner")
		}
	}
	toolValue[args](t, ctx, c, "update_member_role", args{"memberId": target, "role": "business"})
	request := toolValue[app.MemberChange](t, ctx, c, "update_member_role", args{"memberId": target, "role": "manager"})
	setup, err = svc.MemberSetup(ctx, human, "shop")
	if err != nil || request.RequestID == nil || len(setup.Requests) != 1 || setup.Requests[0].CurrentRole != "business" {
		t.Fatal("promotion not pending")
	}
	if _, err = svc.DecideMemberChange(ctx, actor, "shop", *request.RequestID, true); err == nil {
		t.Fatal("agent self-approved")
	}
	if _, err = svc.DecideMemberChange(ctx, human, "shop", *request.RequestID, true); err != nil {
		t.Fatal(err)
	}
	removal := toolValue[app.MemberChange](t, ctx, c, "remove_member", args{"memberId": target})
	grant(app.GrantPatch{RemoveMembers: &no})
	if _, err = svc.DecideMemberChange(ctx, human, "shop", *removal.RequestID, true); err == nil {
		t.Fatal("removal after revocation")
	}
	if _, err = svc.DecideMemberChange(ctx, human, "shop", *removal.RequestID, false); err != nil {
		t.Fatal(err)
	}
	grant(all)
	removal = toolValue[app.MemberChange](t, ctx, c, "remove_member", args{"memberId": target})
	if _, err = svc.DecideMemberChange(ctx, human, "shop", *removal.RequestID, true); err != nil {
		t.Fatal(err)
	}
	if current := toolValue[app.Page[app.AccountMatch]](t, ctx, c, "lookup_users", lookup); current.Items[0].Status != "disabled" {
		t.Fatal("not disabled")
	}
}

func TestMCPSeparateImportGrants(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	yes, no := true, false
	people := args{"mode": "create", "people": []args{{"name": "小花", "email": "hua@example.com"}}}
	grant := func(create bool) {
		t.Helper()
		if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{CreateUsers: &create, AddMembers: &yes, EditRoles: &no, RemoveMembers: &no}); err != nil {
			t.Fatal(err)
		}
	}
	grant(true)
	plan := toolValue[app.MemberImport](t, ctx, c, "preview_member_import", people)
	toolValue[args](t, ctx, c, "batch_create_users", args{"previewId": plan.PreviewID, "confirm": true})
	grant(false)
	if !strings.Contains(toolErr(t, ctx, c, "preview_member_import", people), "FORBIDDEN") {
		t.Fatal("created without grant")
	}
	people = args{"mode": "add", "people": []args{{"email": "hua@example.com", "role": "developer"}}}
	plan = toolValue[app.MemberImport](t, ctx, c, "preview_member_import", people)
	toolValue[args](t, ctx, c, "batch_add_members", args{"previewId": plan.PreviewID, "confirm": true})
	plan = toolValue[app.MemberImport](t, ctx, c, "preview_member_import", people)
	now := svc.Now()
	svc.SetNow(func() time.Time { return now.Add(16 * time.Minute) })
	if !strings.Contains(toolErr(t, ctx, c, "batch_add_members", args{"previewId": plan.PreviewID, "confirm": true}), "CONFLICT") {
		t.Fatal("expired preview")
	}
}

func TestMemberImportRechecksIdentitiesAndGrantors(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	pm, err := svc.CreateUser(ctx, human, "manager@example.com", "经理", "sample-long-passphrase", false)
	if err != nil {
		t.Fatal(err)
	}
	member, err := svc.AddMember(ctx, human, "shop", pm.Email, "manager")
	if err != nil {
		t.Fatal(err)
	}
	manager := app.Human(pm.ID, app.SourceWeb)
	yes := true
	if _, err = svc.SetAgentGrants(ctx, manager, "shop", agent.Agent.ID, app.GrantPatch{AddMembers: &yes, DeleteBugs: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{CreateUsers: &yes}); err != nil {
		t.Fatal(err)
	}
	person := args{"email": "new@example.com", "name": "新人", "role": "developer"}
	input := args{"mode": "onboard", "people": []args{person}}
	plan := toolValue[app.MemberImport](t, ctx, c, "preview_member_import", input)
	if plan.Count != 1 || plan.Items[0].Action != "onboard" {
		t.Fatal("missing account preview")
	}
	if _, err = svc.CreateUser(ctx, human, "new@example.com", "新人", "sample-long-passphrase", false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(toolErr(t, ctx, c, "onboard_members", args{"previewId": plan.PreviewID, "confirm": true}), "CONFLICT") {
		t.Fatal("committed against changed identity")
	}
	person["name"] = "同邮箱的另一人"
	preview := toolValue[app.MemberImport](t, ctx, c, "preview_member_import", input)
	if preview.Count != 0 || preview.Items[0].Action != "name_mismatch" {
		t.Fatal("mismatched human")
	}
	if _, err = svc.UpdateMember(ctx, human, "shop", member.ID, "developer", "active"); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{EditRoles: &yes}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(toolErr(t, ctx, c, "preview_member_import", input), "FORBIDDEN") {
		t.Fatal("new role grant revived addition after manager demotion")
	}
	grants := toolValue[args](t, ctx, c, "get_agent_permissions", args{})
	if grants["deleteBugs"] != false || grants["createUsers"] != true || grants["editRoles"] != true {
		t.Fatal(grants)
	}
	list, err := svc.ListAgents(ctx, human, "shop")
	if err != nil || len(list.Items) != 1 {
		t.Fatal(err)
	}
	item := list.Items[0]
	if !item.Grants.DeleteBugs || item.EffectiveGrants == nil || item.EffectiveGrants.DeleteBugs || !item.EffectiveGrants.CreateUsers || !item.EffectiveGrants.EditRoles {
		t.Fatalf("wrong grant state after manager demotion: %+v", item.EffectiveGrants)
	}
	guest, err := svc.CreateAgent(ctx, human, "shop", app.AgentInput{Name: "访客", Role: "guest"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SetAgentGrants(ctx, human, "shop", guest.Agent.ID, app.GrantPatch{AddMembers: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.ImportMembers(ctx, app.Agent(guest.Agent.ID, human.UserID, app.SourceMCP), "shop", "add", []app.IntakePerson{{Email: pm.Email, Role: "guest"}}, nil); err == nil {
		t.Fatal("guest applied grant")
	}
	list, err = svc.ListAgents(ctx, human, "shop")
	if err != nil || len(list.Items) != 2 {
		t.Fatal(err)
	}
	for _, row := range list.Items {
		if row.EffectiveGrants == nil || row.EffectiveGrants.CreateUsers != (row.ID == agent.Agent.ID) || row.EffectiveGrants.AddMembers {
			t.Fatalf("grants must be scoped to each eligible agent: %+v", row)
		}
	}
}

func TestMCPOnboardsByUsernameWithoutEmail(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	yes := true
	if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{CreateUsers: &yes, AddMembers: &yes}); err != nil {
		t.Fatal(err)
	}
	plan := toolValue[app.MemberImport](t, ctx, c, "preview_member_import", args{"mode": "onboard", "people": []args{
		{"name": "林夏", "username": "Lin.Xia", "role": "developer"},
		{"name": "李梅", "username": "mei", "email": "mei@example.com", "role": "tester"},
		{"name": "方", "username": "Not Valid", "role": "guest"},
	}})
	if plan.Count != 2 || plan.Items[2].Action != "invalid_username" {
		t.Fatalf("plan %+v", plan)
	}
	toolValue[app.MemberImport](t, ctx, c, "onboard_members", args{"previewId": plan.PreviewID, "confirm": true})
	list := toolValue[app.Page[app.AccountMatch]](t, ctx, c, "lookup_users", args{"usernames": []string{"LIN.XIA", "mei"}})
	if list.Total != 2 || list.Items[0].Username != "lin.xia" || list.Items[0].Role != "developer" || list.Items[1].Email != "" {
		t.Fatal("wrong match or extra data")
	}
	conflict := toolValue[app.MemberImport](t, ctx, c, "preview_member_import", args{"mode": "onboard", "people": []args{
		{"name": "林夏", "username": "lin.xia", "email": "mei@example.com", "role": "tester"},
	}})
	if conflict.Count != 0 || conflict.Items[0].Action != "identity_mismatch" {
		t.Fatal("mismatched identifiers")
	}
	setup, err := svc.MemberSetup(ctx, human, "shop")
	if err != nil || len(setup.Initial) != 2 {
		t.Fatalf("setup: %v", err)
	}
	for _, item := range setup.Initial {
		if item.Username == "lin.xia" {
			pass, err := svc.IssueInitialPasswords(ctx, human, "shop", []uuid.UUID{item.ID})
			if err != nil || len(pass) != 1 || pass[0].Username != item.Username || pass[0].Email != "" {
				t.Fatal("username handoff")
			}
			signed, err := svc.Login(ctx, item.Username, pass[0].Password, "127.0.0.1")
			if err != nil || !signed.User.MustChangePassword {
				t.Fatal("first login")
			}
			return
		}
	}
	t.Fatal("missing initial username")
}
