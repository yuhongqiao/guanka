package mcp_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/domain"
	"guanka/internal/mcp"
	"guanka/internal/store/storetest"
)

func TestToolNames(t *testing.T) {
	names := mcp.ToolNames()
	want := []string{
		"get_board", "get_requirement", "get_rules", "move_requirement",
		"start_phase", "create_task", "claim_task", "log_effort",
		"get_doc", "sync_repo", "save_doc", "upload_attachment",
		"complete_task", "cancel_task", "batch_cancel_tasks", "release_task", "request_review", "add_comment",
		"report_blocker",
		"list_bug_modules", "create_bug_module", "import_bugs", "list_bugs", "export_bugs", "get_bug", "report_bug",
		"confirm_bug", "copy_bug", "convert_bug_to_requirement", "update_bugs", "reactivate_bugs",
		"update_bug", "assign_bug", "assign_bugs", "resolve_bug",
		"resolve_bugs", "close_bug", "batch_close_bugs", "reactivate_bug",
		"list_test_cases", "get_test_case", "create_test_case", "update_test_case",
		"case_coverage", "list_test_gaps", "list_test_runs", "get_test_run",
		"create_test_run", "update_test_run", "record_test_results", "file_run_bug",
		"complete_test_run",
		"create_dependency", "update_dependency",
		"list_docs", "preview_doc", "list_doc_versions", "compare_docs",
		"get_master_docs", "compare_master_docs", "download_master_doc", "list_attachments",
		"download_attachment", "delete_attachment", "get_repo", "list_repo_docs",
		"get_repo_doc", "download_repo_doc", "download_repo_template", "export_plan",
		"export_delivery", "get_review_report",
		"record_deployment", "get_test_credential",
		"get_master_doc", "submit_master_doc", "list_baselines",
		"get_plan", "update_task_plan", "save_plan_line", "create_milestone",
		"update_milestone",
		"get_project", "list_members", "list_versions", "list_templates", "get_onboarding",
		"lookup_code", "list_activity", "list_comments", "list_decisions",
		"list_blockers", "clear_blocker", "list_dependencies", "get_dependency",
		"list_reviews", "get_review", "list_plan_changes", "get_delivery",
		"list_environments", "list_deployments", "list_credentials",
		"get_methodology", "list_sprints", "get_sprint", "update_sprint",
		"get_sprint_plan", "change_sprint_items", "get_sprint_burndown", "get_sprint_review",
		"sprint_actions_to_tasks",
		"close_requirement", "reopen_requirement", "delete_requirement", "restore_requirement",
		"handoff_requirements", "list_requirements", "export_requirements", "create_requirement", "update_requirement",
		"batch_move_requirements", "rank_requirement", "start_next_phases", "list_tasks",
		"export_tasks", "get_task", "update_task", "assign_task", "list_my_todos",
		"list_efforts", "preview_task_import", "commit_task_import",
		"lookup_users", "list_departments", "preview_member_import", "batch_create_users",
		"batch_add_members", "onboard_members", "update_member_role", "remove_member",
		"get_agent_permissions", "rename_bug_module", "delete_bug_module", "delete_bug", "restore_bug",
		"delete_plan_line", "delete_milestone", "create_department", "rename_department", "delete_department", "update_user_profile", "disable_user",
		"update_project", "create_version", "update_version", "add_decision", "create_baseline", "withdraw_review",
		"reach_milestone", "unreach_milestone", "create_environment", "update_environment",
		"create_sprint", "start_sprint", "close_sprint", "update_methodology",
	}
	if !slices.Equal(names, want) {
		t.Fatalf("tools = %v", names)
	}
}

func TestRequestReviewRefusesAPrototypeLink(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	svc.SetPrototype("https://preview.example", "preview-secret")
	ctx := context.Background()
	if _, err := svc.BootstrapAdmin(ctx, "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	logged, err := svc.Login(ctx, "ada@example.com", "correct-horse-1", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	who := app.Human(logged.User.ID, app.SourceWeb)
	if _, err := svc.CreateProject(ctx, who, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, who, "shop", app.VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, who, "shop", app.RequirementInput{Name: "退货"}); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, who, "shop", app.AgentInput{Name: "助手", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	task, err := svc.CreateRequirementTask(ctx, who, "shop", "REQ-001", app.TaskInput{
		Phase: "requirement", Name: "写标准", DoneWhen: "可检验", AssigneeAgent: &created.Agent.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CompleteTask(ctx, app.Agent(created.Agent.ID, who.UserID, app.SourceMCP), "shop", task.Ref, "写完了"); err != nil {
		t.Fatal(err)
	}
	configs, err := svc.ListPhaseConfigs(ctx, who, "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range configs {
		if cfg.Phase == "requirement" {
			if _, err := svc.UpdatePhaseConfig(ctx, who, "shop", "requirement", "all", cfg.Criteria, []uuid.UUID{who.UserID}); err != nil {
				t.Fatal(err)
			}
		}
	}
	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint: server.URL, HTTPClient: &http.Client{Transport: bearerTrip{base: http.DefaultTransport, token: created.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	refused, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "request_review", Arguments: map[string]any{
		"phase": "requirement", "selfCheck": "已自查",
		"items": []map[string]any{{"requirement": "REQ-001", "links": []string{"https://preview.example/p/token/index.html"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	text := toolText(refused)
	if !refused.IsError || !strings.Contains(text, "VALIDATION_FAILED: items[0].links[0]") || strings.Contains(text, "body.") || !strings.Contains(text, "原型预览地址会过期，不能当产物链接。评审页会列出当前的原型版本；要指到某一页，在自查说明里写页面名。") {
		t.Fatalf("preview link: %s", text)
	}
}

func TestCreateTaskNamesTheBlockingPhase(t *testing.T) {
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
	who := app.Human(logged.User.ID, app.SourceWeb)
	if _, err := svc.CreateProject(ctx, who, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, who, "shop", app.VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, who, "shop", app.RequirementInput{Name: "退货"}); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, who, "shop", app.AgentInput{Name: "助手", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint: server.URL, HTTPClient: &http.Client{Transport: bearerTrip{base: http.DefaultTransport, token: created.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	refused, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "create_task", Arguments: map[string]any{
		"requirement": "REQ-001", "phase": "development", "name": "写结账",
	}})
	if err != nil {
		t.Fatal(err)
	}
	text := toolText(refused)
	if !refused.IsError || !strings.Contains(text, "PREVIOUS_PHASE_NOT_PASSED") || !strings.Contains(text, "Next: 前面的关（需求）通过后才能建这一关的任务。开发任务可以先写进开发方案的任务拆分里，方案关通过后再建") {
		t.Fatalf("create task: %s", text)
	}
}

func TestCreateTaskBatchReturnsAnObject(t *testing.T) {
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
	who := app.Human(logged.User.ID, app.SourceWeb)
	if _, err := svc.CreateProject(ctx, who, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, who, "shop", app.VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, who, "shop", app.RequirementInput{Name: "退货"}); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, who, "shop", app.AgentInput{Name: "助手", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint: server.URL, HTTPClient: &http.Client{Transport: bearerTrip{base: http.DefaultTransport, token: created.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	assertCreateTaskSchema(t, ctx, session)
	for _, call := range []struct {
		name string
		args map[string]any
		want string
	}{
		{name: "neither", args: map[string]any{}, want: "建一条时给 phase 和 name；一次建多条时只给 tasks"},
		{
			name: "both",
			args: map[string]any{
				"phase": "requirement", "name": "批量",
				"tasks": []map[string]any{{"requirement": "REQ-001", "phase": "requirement", "name": "多"}},
			},
			want: "用 tasks 时不要再给最外层的 phase 或 name",
		},
		{
			name: "phase with tasks",
			args: map[string]any{
				"phase": "requirement",
				"tasks": []map[string]any{{"requirement": "REQ-001", "phase": "requirement", "name": "多"}},
			},
			want: "用 tasks 时不要再给最外层的 phase 或 name",
		},
	} {
		refused, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "create_task", Arguments: call.args})
		text := toolText(refused)
		if err != nil || !refused.IsError || !strings.Contains(text, "VALIDATION_FAILED") || !strings.Contains(text, call.want) {
			t.Fatalf("%s: %v %s", call.name, err, text)
		}
	}
	batch := toolValue[struct {
		Tasks []app.Task `json:"tasks"`
	}](t, ctx, session, "create_task", map[string]any{
		"tasks": []map[string]any{
			{"requirement": "REQ-001", "phase": "requirement", "name": "甲", "doneWhen": "好"},
			{"requirement": "REQ-001", "phase": "requirement", "name": "乙", "doneWhen": "好"},
		},
	})
	if len(batch.Tasks) != 2 || batch.Tasks[0].Ref != "REQ-001/T1" || batch.Tasks[1].Ref != "REQ-001/T2" {
		t.Fatalf("batch %+v", batch.Tasks)
	}
}

func assertCreateTaskSchema(t *testing.T, ctx context.Context, session *sdkmcp.ClientSession) {
	t.Helper()
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var schema any
	for _, tool := range listed.Tools {
		if tool.Name == "create_task" {
			schema = tool.InputSchema
		}
	}
	if schema == nil {
		t.Fatal("create_task is not listed")
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Required   []string `json:"required"`
		Properties map[string]struct {
			Description string          `json:"description"`
			Items       json.RawMessage `json:"items"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(parsed.Required, "phase") || slices.Contains(parsed.Required, "name") {
		t.Fatalf("required = %v", parsed.Required)
	}
	const want = "建一条时必填；用 tasks 时不填"
	if parsed.Properties["phase"].Description != want || parsed.Properties["name"].Description != want {
		t.Fatalf("descriptions phase %q name %q", parsed.Properties["phase"].Description, parsed.Properties["name"].Description)
	}
	var items struct {
		Required []string `json:"required"`
	}
	if err := json.Unmarshal(parsed.Properties["tasks"].Items, &items); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(items.Required, "phase") || !slices.Contains(items.Required, "name") {
		t.Fatalf("task item required = %v", items.Required)
	}
}

func TestAgentCanReadTheBoard(t *testing.T) {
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
	who := app.Human(logged.User.ID, app.SourceWeb)
	if _, err := svc.CreateProject(ctx, who, "shop", "Shop"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, who, "shop", app.VersionInput{Code: "v1.0", Scope: "first"}); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, who, "shop", app.AgentInput{Name: "Claude", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint:   server.URL,
		HTTPClient: &http.Client{Transport: bearerTrip{base: http.DefaultTransport, token: created.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		got = append(got, tool.Name)
	}
	slices.Sort(got)
	want := append([]string(nil), mcp.ToolNames()...)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("listed %v, want %v", got, want)
	}

	result, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "get_board", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("get_board error: %+v", result)
	}
	reported, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "report_bug", Arguments: map[string]any{"title": "打不开", "severity": 2},
	})
	if err != nil || reported.IsError {
		t.Fatalf("report_bug: %v %+v", err, reported)
	}
	resolved, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "resolve_bug", Arguments: map[string]any{"bug": "BUG-1", "resolution": "fixed", "rowVersion": 1},
	})
	if err != nil || resolved.IsError {
		t.Fatalf("resolve_bug: %v %+v", err, resolved)
	}

	missing, err := http.NewRequest(http.MethodPost, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	missing.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(missing)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d body = %s", response.StatusCode, body)
	}

	// A forged session id and a non-local Host are both accepted: the endpoint is stateless and token-only.
	initBody := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`)
	forged, err := http.NewRequest(http.MethodPost, server.URL, bytes.NewReader(initBody))
	if err != nil {
		t.Fatal(err)
	}
	forged.Host = "evil.example"
	forged.Header.Set("Content-Type", "application/json")
	forged.Header.Set("Accept", "application/json, text/event-stream")
	forged.Header.Set("Authorization", "Bearer "+created.Token)
	forged.Header.Set("Mcp-Session-Id", "forged-session")
	response, err = http.DefaultClient.Do(forged)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ = io.ReadAll(response.Body)
	if response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusNotFound {
		t.Fatalf("stateless mcp status = %d body = %s", response.StatusCode, body)
	}
}

func TestAgentWalksFromARequirementToTheNextPhase(t *testing.T) {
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
	if _, err := svc.CreateProject(ctx, admin, "shop", "Shop"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", app.VersionInput{Code: "v1.0", Scope: "first"}); err != nil {
		t.Fatal(err)
	}
	approver, err := svc.CreateUser(ctx, admin, "lee@example.com", "李四", "battery-staple", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "lee@example.com", "business"); err != nil {
		t.Fatal(err)
	}
	configs, err := svc.ListPhaseConfigs(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"requirement", "prototype"} {
		criteria := []string{}
		for _, cfg := range configs {
			if cfg.Phase == phase {
				criteria = cfg.Criteria
			}
		}
		if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", phase, "all", criteria, []uuid.UUID{approver.ID}); err != nil {
			t.Fatal(err)
		}
	}
	created, err := svc.CreateAgent(ctx, admin, "shop", app.AgentInput{Name: "Cursor", Kind: "other", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint:   server.URL,
		HTTPClient: &http.Client{Transport: bearerTrip{base: http.DefaultTransport, token: created.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	registered := toolValue[app.Requirement](t, ctx, session, "create_requirement", map[string]any{
		"name": "退货", "version": "v1.0",
	})
	if registered.Code != "REQ-001" || registered.Phases[0].Status != "in_progress" {
		t.Fatalf("registered %+v", registered)
	}
	refused, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "start_phase", Arguments: map[string]any{"requirement": "REQ-001", "phase": "requirement"},
	})
	if err != nil || !refused.IsError || !strings.Contains(toolText(refused), "Next:") {
		t.Fatalf("starting an open phase: %v %+v", err, refused)
	}
	task := toolValue[app.Task](t, ctx, session, "create_task", map[string]any{
		"requirement": "REQ-001", "phase": "requirement", "name": "写需求", "doneWhen": "写完",
	})
	if task.Ref != "REQ-001/T1" {
		t.Fatalf("task %+v", task)
	}
	claimed := toolValue[app.Task](t, ctx, session, "claim_task", map[string]any{"task": "REQ-001/T1"})
	if claimed.Status != "in_progress" {
		t.Fatalf("claimed %+v", claimed)
	}
	done := toolValue[app.Task](t, ctx, session, "complete_task", map[string]any{
		"task": "REQ-001/T1", "evidence": "go test ./...",
	})
	if done.Status != "pending_review" {
		t.Fatalf("completed %+v", done)
	}
	review := toolValue[app.Review](t, ctx, session, "request_review", map[string]any{
		"version": "v1.0", "phase": "requirement", "selfCheck": "已自查",
		"items": []map[string]any{{"requirement": "REQ-001", "links": []string{"https://example.com/req"}}},
	})
	detail := toolValue[app.Review](t, ctx, session, "get_review", args{"id": review.ID})
	if detail.ID != review.ID {
		t.Fatalf("review %+v", detail)
	}
	checks := make([]app.Check, len(review.Criteria))
	for i, text := range review.Criteria {
		checks[i] = app.Check{Text: text, Result: "pass"}
	}
	if _, err := svc.Vote(ctx, app.Human(approver.ID, app.SourceWeb), "shop", review.ID, app.VoteInput{
		Conclusion: "pass", Checks: checks,
	}); err != nil {
		t.Fatal(err)
	}
	toolValue[args](t, ctx, session, "get_review_report", args{"id": review.ID})
	stale, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "start_phase", Arguments: args{"requirement": "REQ-001", "phase": "prototype", "rowVersion": registered.Phases[1].RowVersion + 1},
	})
	if err != nil || !stale.IsError || !strings.Contains(toolText(stale), "CONFLICT") {
		t.Fatalf("starting from a stale phase: %v %+v", err, stale)
	}
	next := toolValue[app.Requirement](t, ctx, session, "start_phase", map[string]any{
		"requirement": "REQ-001", "phase": "prototype", "rowVersion": registered.Phases[1].RowVersion,
	})
	if len(next.Phases) < 2 || next.Phases[1].Status != "in_progress" {
		t.Fatalf("prototype %+v", next.Phases)
	}
	grant := true
	if _, err := svc.SetAgentGrants(ctx, admin, "shop", created.Agent.ID, app.GrantPatch{CloseRequirements: &grant, DeleteRequirements: &grant}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"close_requirement", "delete_requirement"} {
		rejectOperation(t, session, name, args{"requirement": next.Code, "rowVersion": next.RowVersion, "confirm": true}, "FORBIDDEN")
	}
	agents, err := svc.ListAgents(ctx, admin, "shop")
	if err != nil || len(agents.Items) != 1 || agents.Items[0].LastUsedAt == nil {
		t.Fatalf("connection %+v %v", agents.Items, err)
	}
	who, _, err := svc.AuthenticateAgent(ctx, created.Token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, who, "shop", "ada@example.com", "developer"); !errors.As(err, new(*domain.Violation)) {
		t.Fatalf("agent manages members: %v", err)
	}
}

func TestAgentListsCasesAndRecordsResults(t *testing.T) {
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
	if _, err := svc.CreateProject(ctx, admin, "shop", "Shop"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", app.VersionInput{Code: "v1.0", Scope: "first"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", app.RequirementInput{Name: "退货", Version: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateCase(ctx, admin, "shop", app.CaseInput{
		Title: "能退货", Requirement: "REQ-001", Precondition: "已登录",
		Steps: []app.CaseStep{{Action: "点退货", Expected: "出现表单"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateRun(ctx, admin, "shop", app.RunInput{Name: "第一轮", Version: "v1.0", OwnerID: logged.User.ID.String()}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddCases(ctx, admin, "shop", "TR-1", app.AddCasesInput{Requirement: "REQ-001"}); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, admin, "shop", app.AgentInput{Name: "Claude", Kind: "claude", Role: "tester"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint:   server.URL,
		HTTPClient: &http.Client{Transport: bearerTrip{base: http.DefaultTransport, token: created.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	listed := toolValue[app.Page[app.TestCase]](t, ctx, session, "list_test_cases", map[string]any{"requirement": "REQ-001"})
	if listed.Total != 1 || len(listed.Items) != 1 || listed.Items[0].Code != "C-1" {
		t.Fatalf("listed %+v", listed)
	}
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var described string
	for _, tool := range tools.Tools {
		if tool.Name == "record_test_results" {
			described = tool.Description
		}
	}
	if !strings.Contains(described, "1、2 级会挡测试关") {
		t.Fatalf("record_test_results description %q", described)
	}
	refused, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "record_test_results", Arguments: map[string]any{
			"run": "TR-1", "items": []map[string]any{{"case": "C-1", "result": "fail"}},
		},
	})
	if err != nil || !refused.IsError || !strings.Contains(toolText(refused), "REASON_REQUIRED") {
		t.Fatalf("fail without actual: %v %s", err, toolText(refused))
	}
	missingSeverity, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "record_test_results", Arguments: map[string]any{
			"run": "TR-1", "items": []map[string]any{{"case": "C-1", "result": "fail", "actual": "按钮没反应", "fileBug": true}},
		},
	})
	if err != nil || !missingSeverity.IsError || !strings.Contains(toolText(missingSeverity), "VALIDATION_FAILED") || !strings.Contains(toolText(missingSeverity), "severity") || strings.Contains(toolText(missingSeverity), "body.") {
		t.Fatalf("fileBug without severity: %v %s", err, toolText(missingSeverity))
	}
	run := toolValue[app.TestRun](t, ctx, session, "record_test_results", map[string]any{
		"run": "TR-1", "items": []map[string]any{{"case": "C-1", "result": "fail", "actual": "按钮没反应", "fileBug": true, "severity": 1}},
	})
	if run.Code != "TR-1" || run.Failed != 1 || run.PassRate != 0 || len(run.Cases) != 1 || run.Cases[0].Bug != "BUG-1" {
		t.Fatalf("recorded %+v", run)
	}
	bugs := toolValue[app.Page[app.Bug]](t, ctx, session, "list_bugs", map[string]any{})
	if bugs.Total != 1 || len(bugs.Items) != 1 || bugs.Items[0].Code != "BUG-1" || bugs.Items[0].Severity != 1 {
		t.Fatalf("filed bug %+v", bugs)
	}
	pending := toolValue[app.Page[app.TestCase]](t, ctx, session, "list_test_cases", map[string]any{"run": "TR-1", "pending": true})
	if pending.Total != 0 {
		t.Fatalf("pending %+v", pending)
	}
}

func toolValue[T any](t *testing.T, ctx context.Context, session *sdkmcp.ClientSession, name string, args map[string]any) T {
	t.Helper()
	result, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || result.IsError {
		t.Fatalf("%s: %v %s", name, err, toolText(result))
	}
	var out T
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s payload %s: %v", name, raw, err)
	}
	return out
}

func toolText(result *sdkmcp.CallToolResult) string {
	if result == nil {
		return ""
	}
	raw, _ := json.Marshal(result)
	return string(raw)
}

func TestAgentWritesCasesAndRuns(t *testing.T) {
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
	if _, err := svc.CreateProject(ctx, admin, "shop", "Shop"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", app.VersionInput{Code: "v1.0", Scope: "first"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", app.RequirementInput{Name: "退货", Version: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateCase(ctx, admin, "shop", app.CaseInput{
		Title: "已有的", Requirement: "REQ-001", Steps: []app.CaseStep{{Action: "打开", Expected: "看到"}},
	}); err != nil {
		t.Fatal(err)
	}
	tester, err := svc.CreateAgent(ctx, admin, "shop", app.AgentInput{Name: "Claude", Kind: "claude", Role: "tester"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	guest, err := svc.CreateAgent(ctx, admin, "shop", app.AgentInput{Name: "Visitor", Kind: "other", Role: "guest"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	session := mcpSession(t, ctx, svc, tester.Token)
	guestSession := mcpSession(t, ctx, svc, guest.Token)

	refused, err := guestSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "create_test_case", Arguments: map[string]any{
			"requirement": "REQ-001", "title": "访客写的",
			"steps": []map[string]any{{"action": "点", "expected": "开"}},
		},
	})
	if err != nil || !refused.IsError || !strings.Contains(toolText(refused), "FORBIDDEN") {
		t.Fatalf("guest case: %v %s", err, toolText(refused))
	}

	created := toolValue[app.TestCase](t, ctx, session, "create_test_case", map[string]any{
		"requirement": "REQ-001", "title": "能退货", "precondition": "已登录",
		"steps": []map[string]any{{"action": "点退货", "expected": "出现表单"}},
	})
	if created.Code != "C-2" || created.Requirement != "REQ-001" {
		t.Fatalf("case %+v", created)
	}
	missing, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "create_test_run", Arguments: map[string]any{
			"name": "空的", "version": "v1.0", "cases": []string{"C-404"},
		},
	})
	if err != nil || !missing.IsError {
		t.Fatalf("missing case: %v %s", err, toolText(missing))
	}
	left, err := svc.ListRuns(ctx, admin, "shop", app.RunFilter{})
	if err != nil || left.Total != 0 {
		t.Fatalf("run left behind: %+v %v", left, err)
	}
	run := toolValue[app.TestRun](t, ctx, session, "create_test_run", map[string]any{
		"name": "第一轮", "version": "v1.0", "requirements": []string{"REQ-001"},
	})
	if run.Code != "TR-1" || run.Total != 2 || run.OwnerID != logged.User.ID.String() {
		t.Fatalf("run %+v", run)
	}
	extra := toolValue[app.TestCase](t, ctx, session, "create_test_case", map[string]any{
		"requirement": "REQ-001", "title": "后补的",
		"steps": []map[string]any{{"action": "再点", "expected": "还在"}},
	})
	if extra.Code != "C-3" {
		t.Fatalf("extra %+v", extra)
	}
	appended := toolValue[app.TestRun](t, ctx, session, "create_test_run", map[string]any{
		"run": "TR-1", "cases": []string{"C-3"},
	})
	if appended.Code != "TR-1" || appended.Total != 3 {
		t.Fatalf("append %+v", appended)
	}
	recorded := toolValue[app.TestRun](t, ctx, session, "record_test_results", map[string]any{
		"run": "TR-1", "items": []map[string]any{{"case": "C-2", "result": "pass"}},
	})
	if recorded.Passed != 1 || recorded.PassRate != 100 {
		t.Fatalf("recorded %+v", recorded)
	}
}

func mcpSession(t *testing.T, ctx context.Context, svc *app.Service, token string) *sdkmcp.ClientSession {
	t.Helper()
	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint:   server.URL,
		HTTPClient: &http.Client{Transport: bearerTrip{base: http.DefaultTransport, token: token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestAgentSeesAnExternalDependency(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	svc.SetFiles(t.TempDir(), 64)
	ctx := context.Background()
	if _, err := svc.BootstrapAdmin(ctx, "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	logged, err := svc.Login(ctx, "ada@example.com", "correct-horse-1", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	who := app.Human(logged.User.ID, app.SourceWeb)
	if _, err := svc.CreateProject(ctx, who, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, who, "shop", app.VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, who, "shop", app.RequirementInput{Version: "v1.0", Name: "银行卡收款"}); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateDependency(ctx, who, "shop", app.DependencyInput{
		Name: "收款接口", Party: "北境银行", Kind: "payment", Needed: "测试商户号", Requirements: []string{"REQ-001"},
	})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := svc.CreateAgent(ctx, who, "shop", app.AgentInput{Name: "Claude", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint:   server.URL,
		HTTPClient: &http.Client{Transport: bearerTrip{base: http.DefaultTransport, token: agent.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	board, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "get_board", Arguments: map[string]any{}})
	if err != nil || board.IsError || !structuredContains(t, board.StructuredContent, "收款接口") {
		t.Fatalf("board %v %+v", err, board)
	}
	requirement, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "get_requirement", Arguments: map[string]any{"requirement": "REQ-001"}})
	if err != nil || requirement.IsError || !structuredContains(t, requirement.StructuredContent, "测试商户号") {
		t.Fatalf("requirement %v %+v", err, requirement)
	}
	reported, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "report_blocker", Arguments: map[string]any{
		"summary": "等银行测试账号", "waitingOn": "北境银行", "requirements": []string{"REQ-001"}, "dependencyId": created.ID.String(),
	}})
	if err != nil || reported.IsError || !structuredContains(t, reported.StructuredContent, created.ID.String()) {
		t.Fatalf("blocker %v %+v", err, reported)
	}
	comment, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "add_comment", Arguments: map[string]any{
		"target": "dependency:" + created.ID.String(), "body": "联调记录：先对报文",
	}})
	if err != nil || comment.IsError {
		t.Fatalf("comment %v %+v", err, comment)
	}
	toolValue[app.Dependency](t, ctx, session, "get_dependency", args{"id": created.ID})
	comments := toolValue[app.Page[app.Comment]](t, ctx, session, "list_comments", args{"target": "dependency:" + created.ID.String()})
	if comments.Total != 1 {
		t.Fatalf("discussion %+v", comments)
	}
	blockers := toolValue[app.Page[app.Blocker]](t, ctx, session, "list_blockers", args{"status": "open"})
	if len(blockers.Items) != 1 {
		t.Fatalf("blockers %+v", blockers)
	}
	toolValue[app.Blocker](t, ctx, session, "clear_blocker", args{"id": blockers.Items[0].ID})
	uploaded, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "upload_attachment", Arguments: map[string]any{
		"objectType": "dependency", "objectId": created.ID.String(), "filename": "note.txt",
		"content": base64.StdEncoding.EncodeToString([]byte("虚构的接口说明")),
	}})
	if err != nil || uploaded.IsError || !structuredContains(t, uploaded.StructuredContent, "dependency") {
		t.Fatalf("upload %v %+v", err, uploaded)
	}
}

func TestAgentUpdatesRequirementAndLogsEffort(t *testing.T) {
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
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", app.VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", app.RequirementInput{Version: "v1.0", Name: "退货"}); err != nil {
		t.Fatal(err)
	}
	task, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", app.TaskInput{Phase: "requirement", Name: "写标准"})
	if err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, admin, "shop", app.AgentInput{Name: "助手", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	session := mcpSession(t, ctx, svc, created.Token)

	updated := toolValue[app.Requirement](t, ctx, session, "update_requirement", map[string]any{
		"requirement": "REQ-001", "name": "换货",
	})
	if updated.Name != "换货" || updated.Code != "REQ-001" {
		t.Fatalf("update returned %+v", updated)
	}
	type requirementView struct {
		Requirement app.Requirement `json:"requirement"`
	}
	again := toolValue[requirementView](t, ctx, session, "get_requirement", map[string]any{"requirement": "REQ-001"})
	if again.Requirement.Name != "换货" {
		t.Fatalf("read back %+v", again.Requirement)
	}
	loggedTask := toolValue[app.Task](t, ctx, session, "log_effort", map[string]any{
		"task": task.Ref, "hours": 1.5, "note": "写验收标准",
	})
	if loggedTask.SpentHours == nil || *loggedTask.SpentHours != 1.5 {
		t.Fatalf("log returned %+v", loggedTask)
	}
	listed := toolValue[app.Page[app.Task]](t, ctx, session, "list_tasks", map[string]any{"requirement": "REQ-001"})
	var found bool
	for _, item := range listed.Items {
		if item.Ref == task.Ref && item.SpentHours != nil && *item.SpentHours == 1.5 {
			found = true
		}
	}
	if !found {
		t.Fatalf("tasks %+v", listed.Items)
	}

	feed, err := svc.ListActivity(ctx, admin, "shop", app.ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	sawUpdate, sawEffort := false, false
	for _, item := range feed.Items {
		if item.ActorKind != "agent" || item.ActorName != "助手" || item.OwnerName != "ada" {
			continue
		}
		if item.Action == "requirement.updated" && item.Label == "REQ-001" {
			sawUpdate = true
		}
		if item.Action == "effort.logged" && item.Label == task.Ref {
			sawEffort = true
		}
	}
	if !sawUpdate || !sawEffort {
		t.Fatalf("activity update %v effort %v %+v", sawUpdate, sawEffort, feed.Items)
	}
}

func TestListTasksFiltersTheCurrentSprint(t *testing.T) {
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
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", app.VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", app.RequirementInput{Version: "v1.0", Name: "退货"}); err != nil {
		t.Fatal(err)
	}
	inside, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", app.TaskInput{Phase: "requirement", Name: "本迭代"})
	if err != nil {
		t.Fatal(err)
	}
	outside, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", app.TaskInput{Phase: "requirement", Name: "未排期"})
	if err != nil {
		t.Fatal(err)
	}
	sprint, err := svc.CreateSprint(ctx, admin, "shop", app.SprintInput{Version: "v1.0", Name: "第一周"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChangeSprintItems(ctx, admin, "shop", sprint.ID.String(), app.SprintItems{AddTasks: []uuid.UUID{inside.ID}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartSprint(ctx, admin, "shop", sprint.ID.String(), sprint.RowVersion); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, admin, "shop", app.AgentInput{Name: "助手", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	session := mcpSession(t, ctx, svc, created.Token)

	all := toolValue[app.Page[app.Task]](t, ctx, session, "list_tasks", map[string]any{})
	names := map[string]bool{}
	for _, item := range all.Items {
		names[item.Name] = true
	}
	if len(all.Items) != 2 || !names["本迭代"] || !names["未排期"] {
		t.Fatalf("all %+v", all.Items)
	}
	current := toolValue[app.Page[app.Task]](t, ctx, session, "list_tasks", map[string]any{"sprint": "current"})
	if len(current.Items) != 1 || current.Items[0].Name != "本迭代" || current.Items[0].Ref != inside.Ref || current.Total != 1 {
		t.Fatalf("current %+v", current)
	}
	if current.Items[0].Ref == outside.Ref {
		t.Fatalf("unscheduled task returned: %+v", current.Items)
	}
}

func structuredContains(t *testing.T, value any, needle string) bool {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(string(raw), needle)
}

type bearerTrip struct {
	base  http.RoundTripper
	token string
}

func (b bearerTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(clone)
}
