package mcp_test

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

type args = map[string]any

func projectSession(t *testing.T) (*app.Service, app.Actor, app.CreatedAgent, *sdkmcp.ClientSession) {
	t.Helper()
	svc, human, agent, server := mcpShop(t, nil)
	svc.SetFiles(t.TempDir(), 1024*1024)
	ctx := t.Context()
	if _, err := svc.CreateVersion(ctx, human, "shop", app.VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	return svc, human, agent, connectMCP(t, ctx, server.URL, agent.Token)
}

func TestMCPBacklogToSprint(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	for _, name := range []string{"补录退货", "补录收款"} {
		toolValue[app.Requirement](t, ctx, c, "create_requirement", args{"pool": true, "name": name, "priority": "high", "ownerId": human.UserID, "storyPoints": 3})
	}
	page := toolValue[app.Page[app.Requirement]](t, ctx, c, "list_requirements", args{"pool": true, "search": "补录", "ownerId": human.UserID, "limit": 1, "offset": 1})
	if page.Total != 2 || len(page.Items) != 1 || page.Items[0].StoryPoints == nil {
		t.Fatalf("backlog %+v", page)
	}
	toolValue[app.Requirement](t, ctx, c, "rank_requirement", args{"requirement": "REQ-002", "index": 0})
	moved := toolValue[app.Page[app.Requirement]](t, ctx, c, "batch_move_requirements", args{"codes": []string{"REQ-001", "REQ-002"}, "version": "v1.0"})
	if len(moved.Items) != 2 || moved.Items[0].Version != "v1.0" {
		t.Fatalf("moved %+v", moved)
	}
	updated := toolValue[app.Requirement](t, ctx, c, "update_requirement", args{"requirement": "REQ-001", "priority": "low", "ownerId": "", "clearPoints": true})
	if updated.OwnerID != nil || updated.Priority != "low" || updated.StoryPoints != nil {
		t.Fatalf("updated %+v", updated)
	}
	toolValue[app.LookupHit](t, ctx, c, "lookup_code", args{"code": "REQ-001"})
	toolValue[app.StartNextResult](t, ctx, c, "start_next_phases", args{"codes": []string{"REQ-002"}})
	task := toolValue[app.Task](t, ctx, c, "create_task", args{"requirement": "REQ-001", "phase": "requirement", "name": "复核", "estimateHours": 2, "priority": 2, "line": "验算", "dueOn": "2026-12-24"})
	toolValue[app.Task](t, ctx, c, "update_task", args{"task": task.Ref, "estimateHours": 3, "priority": 1})
	assigned := toolValue[app.Task](t, ctx, c, "assign_task", args{"task": task.Ref, "agentId": agent.Agent.ID})
	todos := toolValue[app.Page[app.WorkItem]](t, ctx, c, "list_my_todos", args{})
	if todos.Total != 1 || todos.Items[0].TaskRef != task.Ref {
		t.Fatalf("agent task %+v", todos)
	}
	mine := toolValue[app.Page[app.Task]](t, ctx, c, "list_tasks", args{"assignee": "me", "search": "复核", "priority": "1"})
	if mine.Total != 1 || mine.Items[0].ID != assigned.ID {
		t.Fatalf("assignment %+v", mine)
	}
	toolValue[app.Task](t, ctx, c, "get_task", args{"task": task.Ref})
	toolValue[args](t, ctx, c, "list_efforts", args{"task": task.Ref})
	sprint, err := svc.CreateSprint(ctx, human, "shop", app.SprintInput{Version: "v1.0", Name: "第一周"})
	if err != nil {
		t.Fatal(err)
	}
	sp := args{"sprint": sprint.ID}
	toolValue[app.Sprint](t, ctx, c, "update_sprint", args{"sprint": sprint.ID, "rowVersion": sprint.RowVersion, "goal": "完成复核"})
	toolValue[app.SprintPlan](t, ctx, c, "change_sprint_items", args{"sprint": sprint.ID, "addTasks": []uuid.UUID{task.ID}})
	for _, tool := range []string{"get_sprint", "get_sprint_plan", "get_sprint_burndown", "get_sprint_review"} {
		toolValue[args](t, ctx, c, tool, sp)
	}
	table := args{"version": "v1.0", "text": "需求编号,阶段,名称\n,原型,画界面\n"}
	toolValue[app.TaskImport](t, ctx, c, "preview_task_import", table)
	imported := toolValue[app.TaskImport](t, ctx, c, "commit_task_import", table)
	if len(imported.Tasks) != 1 {
		t.Fatalf("import %+v", imported)
	}
	for _, tool := range []string{"export_requirements", "export_tasks", "export_plan"} {
		result := toolValue[args](t, ctx, c, tool, args{"version": "v1.0"})
		if !structuredContains(t, result, "复核") && !structuredContains(t, result, "补录") {
			t.Errorf("%s: %v", tool, result)
		}
	}
}

func TestMCPBugBatchAndRetest(t *testing.T) {
	_, human, agent, c := projectSession(t)
	ctx := t.Context()
	toolValue[app.Requirement](t, ctx, c, "create_requirement", args{"name": "结算", "version": "v1.0"})
	tc := toolValue[app.TestCase](t, ctx, c, "create_test_case", args{"requirement": "REQ-001", "title": "合计", "steps": []args{{"action": "保存", "expected": "成功"}}})
	patch := args{"case": tc.Code, "rowVersion": tc.RowVersion, "title": "重新合计"}
	tc = toolValue[app.TestCase](t, ctx, c, "update_test_case", patch)
	if len(tc.Steps) != 1 || tc.Title != "重新合计" {
		t.Fatalf("patch %+v", tc)
	}
	if !strings.Contains(toolErr(t, ctx, c, "update_test_case", patch), "CONFLICT") {
		t.Fatal("stale case edit accepted")
	}
	run := toolValue[app.TestRun](t, ctx, c, "create_test_run", args{"name": "结算", "version": "v1.0", "cases": []string{tc.Code}})
	if !strings.Contains(toolErr(t, ctx, c, "create_test_run", args{"run": run.Code, "ownerId": human.UserID, "cases": []string{tc.Code}}), "update_test_run") {
		t.Fatal("appending silently ignored owner")
	}
	toolValue[app.TestRun](t, ctx, c, "update_test_run", args{"run": run.Code, "name": "验算", "ownerId": human.UserID, "startsOn": "2026-12-12", "endsOn": "2026-12-13"})
	if !strings.Contains(toolErr(t, ctx, c, "complete_test_run", args{"run": run.Code}), "RESULTS_INCOMPLETE") {
		t.Fatal("unfinished run accepted")
	}
	toolValue[app.TestRun](t, ctx, c, "record_test_results", args{"run": run.Code, "items": []args{{"case": tc.Code, "result": "fail", "actual": "结果错误"}}})
	run = toolValue[app.TestRun](t, ctx, c, "file_run_bug", args{"run": run.Code, "case": tc.Code, "severity": 2})
	if run.Cases[0].Bug == "" {
		t.Fatal("missing failed-case bug")
	}
	ref := args{"bug": run.Cases[0].Bug}
	bug := toolValue[app.Bug](t, ctx, c, "get_bug", ref)
	edited := toolValue[app.Bug](t, ctx, c, "update_bug", args{"bug": bug.Code, "rowVersion": bug.RowVersion, "title": "金额不正确"})
	if edited.Steps != bug.Steps || edited.Title != "金额不正确" || edited.Requirement != bug.Requirement {
		t.Fatalf("patch %+v", edited)
	}
	second := toolValue[app.Bug](t, ctx, c, "report_bug", args{"title": "金额小数位", "userId": human.UserID, "dueOn": "2026-12-30"})
	second = toolValue[app.Bug](t, ctx, c, "assign_bug", args{"bug": second.Code, "rowVersion": second.RowVersion, "agentId": agent.Agent.ID})
	todos := toolValue[app.Page[app.WorkItem]](t, ctx, c, "list_my_todos", args{})
	if todos.Total != 1 || todos.Items[0].Code != second.Code || todos.Items[0].RowVersion != second.RowVersion {
		t.Fatalf("agent bug %+v", todos)
	}
	if second.AssigneeID != agent.Agent.ID.String() {
		t.Fatalf("wrong assignment %+v", second)
	}
	changes := []args{{"code": edited.Code, "rowVersion": edited.RowVersion}, {"code": second.Code, "rowVersion": second.RowVersion}}
	assigned := toolValue[app.Page[app.Bug]](t, ctx, c, "assign_bugs", args{"items": changes, "userId": human.UserID})
	if len(assigned.Items) != 2 {
		t.Fatalf("assigned %+v", assigned)
	}
	for i, b := range assigned.Items {
		changes[i] = args{"code": b.Code, "rowVersion": b.RowVersion}
	}
	batch := args{"items": changes, "resolution": "fixed"}
	changes[1]["rowVersion"] = 99
	if !strings.Contains(toolErr(t, ctx, c, "resolve_bugs", batch), "CONFLICT") {
		t.Fatal("stale batch accepted")
	}
	if before := toolValue[app.Bug](t, ctx, c, "get_bug", ref); before.Status != "active" {
		t.Fatalf("partial update: %+v", before)
	}
	changes[1]["rowVersion"] = assigned.Items[1].RowVersion
	toolValue[app.Page[app.Bug]](t, ctx, c, "resolve_bugs", batch)
	retest := toolValue[app.Page[app.TestCase]](t, ctx, c, "list_test_cases", args{"retest": "regression", "requirement": "REQ-001", "search": "重新"})
	if retest.Total != 1 || retest.Items[0].Retest == nil {
		t.Fatalf("regression %+v", retest)
	}
	ledger := toolValue[app.Page[app.Bug]](t, ctx, c, "list_bugs", args{"search": "金额", "status": "resolved", "ledger": true, "offset": 1, "limit": 1})
	if ledger.Total != 2 || len(ledger.Items) != 1 {
		t.Fatalf("ledger %+v", ledger)
	}
	toolValue[args](t, ctx, c, "export_bugs", args{"status": "resolved"})
	fixed := toolValue[app.Bug](t, ctx, c, "get_bug", ref)
	reopened := toolValue[app.Bug](t, ctx, c, "reactivate_bug", args{"bug": fixed.Code, "rowVersion": fixed.RowVersion, "reason": "仍可复现"})
	if reopened.Status != "active" {
		t.Fatalf("reopened %+v", reopened)
	}
	toolValue[app.TestRun](t, ctx, c, "complete_test_run", args{"run": run.Code})
	detail := toolValue[app.TestRun](t, ctx, c, "get_test_run", args{"run": run.Code})
	if detail.Status != "completed" || detail.Name != "验算" || detail.Failed != 1 {
		t.Fatalf("run %+v", detail)
	}
	toolValue[args](t, ctx, c, "list_test_runs", args{"status": "completed"})
	toolValue[args](t, ctx, c, "case_coverage", args{"version": "v1.0"})
	toolValue[args](t, ctx, c, "list_test_gaps", args{"version": "v1.0", "requirements": []string{"REQ-001"}})
	current := toolValue[app.TestCase](t, ctx, c, "get_test_case", args{"case": tc.Code})
	toolValue[app.TestCase](t, ctx, c, "update_test_case", args{"case": tc.Code, "rowVersion": current.RowVersion, "status": "obsolete"})
}

func TestMCPProjectBoundary(t *testing.T) {
	svc, human, _, c := projectSession(t)
	ctx := t.Context()
	for _, tool := range []string{"get_project", "list_members", "list_versions", "list_templates", "get_onboarding", "list_activity", "list_decisions", "list_blockers", "list_dependencies", "list_reviews", "list_environments", "list_deployments", "list_credentials", "get_methodology", "list_sprints", "get_repo", "get_master_docs", "download_repo_template"} {
		t.Run(tool, func(t *testing.T) { toolValue[args](t, ctx, c, tool, args{}) })
	}
	for _, tool := range []string{"list_plan_changes", "get_delivery"} {
		toolValue[args](t, ctx, c, tool, args{"code": "v1.0"})
	}
	toolValue[args](t, ctx, c, "export_delivery", args{"version": "v1.0", "format": "csv"})
	if _, err := svc.CreateProject(ctx, human, "another", "另一个项目"); err != nil {
		t.Fatal(err)
	}
	other, err := svc.CreateDoc(ctx, human, "another", app.DocInput{Path: "test.md", Title: "不应读到", Body: "仅限另一个项目"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(toolErr(t, ctx, c, "list_doc_versions", args{"id": other.ID}), "NOT_FOUND") {
		t.Fatal("cross-project read")
	}
	guest, err := svc.CreateAgent(ctx, human, "shop", app.AgentInput{Name: "访客", Kind: "claude", Role: "guest"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	visitor := mcpSession(t, ctx, svc, guest.Token)
	owner := human.UserID.String()
	for _, project := range []string{"shop", "another"} {
		if project == "another" {
			if _, err := svc.CreateVersion(ctx, human, project, app.VersionInput{Code: "v1.0"}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := svc.RegisterRequirement(ctx, human, project, app.RequirementInput{
			Name: "对账", Version: "v1.0", Team: app.TeamInput{DeveloperID: &owner},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if got := toolValue[app.Page[app.WorkItem]](t, ctx, c, "list_my_todos", args{}); got.Total != 0 {
		t.Fatalf("opt-in required: %+v", got)
	}
	include := args{"includeOwnerHandoffs": true}
	if got := toolValue[app.Page[app.WorkItem]](t, ctx, c, "list_my_todos", include); got.Total != 1 || got.Items[0].Project != "shop" || got.Items[0].Kind != "handoff" {
		t.Fatalf("project handoffs: %+v", got)
	}
	if !strings.Contains(toolErr(t, ctx, visitor, "list_my_todos", include), "FORBIDDEN") {
		t.Fatal("guest got owner handoffs")
	}
	bug := toolValue[app.Bug](t, ctx, c, "report_bug", args{"title": "不能提交"})
	if !strings.Contains(toolErr(t, ctx, visitor, "update_bug", args{"bug": bug.Code, "rowVersion": bug.RowVersion, "title": "越权修改"}), "FORBIDDEN") {
		t.Fatal("guest updated bug")
	}
	for _, name := range []string{"list_bugs", "list_requirements", "list_test_cases", "list_test_runs", "list_tasks", "list_my_todos"} {
		if !strings.Contains(toolErr(t, ctx, c, name, args{"limit": 201}), "VALIDATION_FAILED") {
			t.Fatalf("%s: limit not enforced", name)
		}
	}
}

func TestMCPDocumentAndEvidence(t *testing.T) {
	svc, human, agent, c := projectSession(t)
	ctx := t.Context()
	toolValue[args](t, ctx, c, "preview_doc", args{"body": "# 草稿"})
	toolValue[args](t, ctx, c, "save_doc", args{"title": "草稿", "body": "原文", "path": "draft.md"})
	docs := toolValue[app.Page[app.DocSummary]](t, ctx, c, "list_docs", args{})
	id := docs.Items[0].ID
	toolValue[args](t, ctx, c, "save_doc", args{"id": id, "path": "done.md", "title": "终稿", "body": "修订", "rowVersion": 1})
	toolValue[args](t, ctx, c, "list_doc_versions", args{"id": id})
	diff := toolValue[app.DocCompare](t, ctx, c, "compare_docs", args{"id": id, "from": 1, "to": 2})
	if diff.Right.Title != "终稿" {
		t.Fatalf("compare %+v", diff)
	}
	uploaded := toolValue[app.Attachment](t, ctx, c, "upload_attachment", args{"objectType": "doc", "objectId": id, "filename": "note.txt", "content": "dGVzdA=="})
	list := args{"objectType": "doc", "objectId": id}
	before := toolValue[app.Page[app.Attachment]](t, ctx, c, "list_attachments", list)
	if before.Total != 1 {
		t.Fatalf("attachments %+v", before)
	}
	ref := args{"id": uploaded.ID}
	file := toolValue[args](t, ctx, c, "download_attachment", ref)
	if file["base64"] != "dGVzdA==" {
		t.Fatalf("contents %v", file)
	}
	ref["confirm"] = true
	if got := toolErr(t, ctx, c, "delete_attachment", ref); !strings.Contains(got, "FORBIDDEN") {
		t.Fatal(got)
	}
	yes := true
	if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{DeleteAttachments: &yes}); err != nil {
		t.Fatal(err)
	}
	toolValue[args](t, ctx, c, "delete_attachment", ref)
	if after := toolValue[app.Page[app.Attachment]](t, ctx, c, "list_attachments", list); after.Total != 0 {
		t.Fatalf("attachments %+v", after)
	}
}

func TestMCPRejectsAmbiguousBatch(t *testing.T) {
	_, person, _, c := projectSession(t)
	ctx := t.Context()
	item := args{"version": "v1.0", "phase": "requirement", "name": "核对"}
	for _, input := range []args{
		{"assigneeUserId": person.UserID, "tasks": []args{item}},
		{"estimateHours": 2, "tasks": []args{item}},
		{"version": "v1.0", "phase": "requirement", "name": "不应创建", "tasks": []args{}},
	} {
		result, err := c.CallTool(ctx, &sdkmcp.CallToolParams{Name: "create_task", Arguments: input})
		if err != nil || !result.IsError || !strings.Contains(toolText(result), "VALIDATION_FAILED") {
			t.Error("ambiguous task input was not refused")
		}
	}
	page := toolValue[app.Page[app.Task]](t, ctx, c, "list_tasks", args{})
	if page.Total != 0 {
		t.Errorf("unexpected task count %d", page.Total)
	}
}

func TestMCPFileTransfers(t *testing.T) {
	svc, human, _, c := projectSession(t)
	ctx := t.Context()
	const chunk = 1 << 20
	const maxUpload = 3*chunk + 4 // encoded request exceeds the SDK's default 4 MiB
	svc.SetFiles(t.TempDir(), maxUpload)
	bug := toolValue[app.Bug](t, ctx, c, "report_bug", args{"title": "截图"})
	upload := args{"objectType": "bug", "objectId": bug.ID, "filename": "test.bin"}
	master := args{"kind": "design", "note": "上传设计", "fileName": "design.pdf"}
	for content, code := range map[string]string{
		"dGVz!A==": "VALIDATION_FAILED",
		"dGVzdA":   "VALIDATION_FAILED",
		base64.StdEncoding.EncodeToString(make([]byte, maxUpload+1)): "PAYLOAD_TOO_LARGE",
	} {
		upload["content"], master["file"] = content, content
		if !strings.Contains(toolErr(t, ctx, c, "upload_attachment", upload), code) || !strings.Contains(toolErr(t, ctx, c, "submit_master_doc", master), code) {
			t.Errorf("expected %s", code)
		}
	}
	raw := append(bytes.Repeat([]byte{0xa5}, maxUpload-4), []byte("tail")...)
	upload["content"] = base64.StdEncoding.EncodeToString(raw)
	file := toolValue[app.Attachment](t, ctx, c, "upload_attachment", upload)
	_, original, err := svc.OpenAttachment(ctx, human, "shop", file.ID)
	if err != nil || !bytes.Equal(original, raw) {
		t.Fatalf("whole file changed: %v", err)
	}
	result, err := c.CallTool(ctx, &sdkmcp.CallToolParams{Name: "download_attachment", Arguments: args{"id": file.ID}})
	if err != nil || !result.IsError || !strings.Contains(toolText(result), "offset=0") {
		t.Fatal("unpaged download should explain how to fetch a large file")
	}
	type part struct {
		Data []byte `json:"base64"`
		Next int64  `json:"nextOffset"`
		Size int64  `json:"sizeBytes"`
	}
	var joined []byte
	for len(joined) < len(raw) {
		block := toolValue[part](t, ctx, c, "download_attachment", args{"id": file.ID, "offset": len(joined)})
		if block.Size != maxUpload || len(block.Data) == 0 || len(block.Data) > chunk {
			t.Fatal("wrong block size")
		}
		joined = append(joined, block.Data...)
		wantNext := int64(len(joined))
		if len(joined) == maxUpload {
			wantNext = 0
		}
		if block.Next != wantNext {
			t.Fatalf("bad nextOffset %d after %d bytes", block.Next, len(joined))
		}
	}
	if !bytes.Equal(joined, raw) {
		t.Fatal("chunked file did not round trip")
	}
	for _, request := range []args{{"id": file.ID, "offset": -1}, {"id": file.ID, "offset": maxUpload + 1}, {"id": file.ID, "limit": chunk + 1}} {
		if !strings.Contains(toolErr(t, ctx, c, "download_attachment", request), "VALIDATION_FAILED") {
			t.Error("invalid byte range accepted")
		}
	}
	master["file"] = "dGVzdA=="
	toolValue[args](t, ctx, c, "submit_master_doc", master)
	piece := toolValue[part](t, ctx, c, "download_master_doc", args{"kind": "design", "version": 1, "offset": 1, "limit": 2})
	if string(piece.Data) != "es" || piece.Next != 3 || piece.Size != 4 {
		t.Fatalf("master document range %+v", piece)
	}
}

func TestMCPBugModules(t *testing.T) {
	svc, human, _, c := projectSession(t)
	ctx := t.Context()
	mod, err := svc.SaveBugModule(ctx, human, "shop", nil, "门店", 0)
	if err != nil {
		t.Fatal(err)
	}
	modules := toolValue[app.BugModules](t, ctx, c, "list_bug_modules", args{})
	if modules.CanManage || len(modules.Items) != 1 || modules.Items[0] != mod {
		t.Fatalf("modules %+v", modules)
	}
	row := toolValue[app.Bug](t, ctx, c, "report_bug", args{"title": "报错", "moduleId": mod.ID})
	if row.ModuleName != "门店" {
		t.Fatalf("bug %+v", row)
	}
	toolValue[app.Bug](t, ctx, c, "update_bug", args{"bug": row.Code, "rowVersion": row.RowVersion, "moduleId": ""})
	list := toolValue[app.Page[app.Bug]](t, ctx, c, "list_bugs", args{"moduleId": mod.ID})
	if list.Total != 0 {
		t.Fatalf("list %+v", list)
	}
}
