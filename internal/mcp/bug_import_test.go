package mcp_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"guanka/internal/app"
)

func TestMCPHistoricalBugs(t *testing.T) {
	ctx := t.Context()
	svc, human, agent, c := projectSession(t)
	yes := true
	grant := func(p app.GrantPatch) {
		t.Helper()
		if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, p); err != nil {
			t.Fatal(err)
		}
	}
	reject := func(name string, in args, why string) {
		t.Helper()
		if got := toolErr(t, ctx, c, name, in); !strings.Contains(got, why) {
			t.Fatalf("%s: want %s, got %s", name, why, got)
		}
	}
	helper := func(in args) app.BugImportResult {
		t.Helper()
		return toolValue[app.BugImportResult](t, ctx, c, "import_bugs", in)
	}
	legacy := toolValue[app.Bug](t, ctx, c, "report_bug", args{"title": "历史记录", "steps": "保留原图和说明"})
	resolved := toolValue[app.Bug](t, ctx, c, "resolve_bug", args{"bug": legacy.Code, "rowVersion": legacy.RowVersion, "resolution": "fixed"})
	local := args{"userId": human.UserID}
	row := args{"externalId": "11", "bug": legacy.Code, "rowVersion": resolved.RowVersion, "status": "closed", "resolution": "fixed", "fixedVersion": "v1.0", "moduleName": "收银",
		"createdAt": "2024-02-03T10:00:00+08:00", "resolvedAt": "2024-02-03T03:00:00Z", "closedAt": "2024-02-04T12:00:00Z",
		"reporter": args{"name": "旧测试"}, "assignee": local, "resolver": args{"name": "原开发"}, "closer": args{"name": "复核人"}}
	other := args{"externalId": "12", "title": "旧问题", "status": "resolved", "resolution": "by_design", "moduleName": "收银", "version": "v1.0",
		"createdAt": "2024-02-03T02:00:00Z", "resolvedAt": "2024-02-03T03:00:00Z", "reporter": local, "assignee": args{"name": "旧负责人"}, "resolver": local}
	input := args{"source": "Zentao", "reason": "已核对归档复核单", "items": []args{row, other}}
	reject("import_bugs", input, "FORBIDDEN")
	mod := toolValue[app.BugModule](t, ctx, c, "create_bug_module", args{"name": "原名"})
	mod = toolValue[app.BugModule](t, ctx, c, "rename_bug_module", args{"id": mod.ID, "rowVersion": mod.RowVersion, "name": "已有"})
	grant(app.GrantPatch{ImportBugs: &yes})
	reject("import_bugs", input, "FORBIDDEN")
	reject("delete_bug_module", args{"id": mod.ID, "rowVersion": mod.RowVersion, "confirm": true}, "FORBIDDEN")
	if mod.Name != "已有" {
		t.Fatal(mod)
	}
	reject("create_bug_module", args{"name": " "}, "VALIDATION_FAILED")
	reject("create_bug_module", args{"name": "已有"}, "ALREADY_EXISTS")
	modules := func() app.BugModules { return toolValue[app.BugModules](t, ctx, c, "list_bug_modules", args{}) }
	if before := modules(); before.CanManage || before.CanDelete || !before.CanRename || !before.CanCreate || len(before.Items) != 1 {
		t.Fatal(before)
	}
	grant(app.GrantPatch{CloseBugs: &yes})
	preview := helper(input)
	if preview.Committed || preview.PreviewID == nil || len(preview.Items) != 2 || preview.Items[0].Action != "backfill" || preview.Items[0].PreviousStatus != "resolved" || preview.Items[1].Action != "create" || !preview.Items[0].CreateModule || len(modules().Items) != 1 {
		t.Fatal(preview)
	}
	if preview.Items[0].AssigneeUserID != human.UserID.String() || preview.Items[0].ReporterUserID != "" || preview.Items[0].Reporter != "旧测试" {
		t.Fatal("preview must distinguish a linked account from a historical name")
	}
	get := func(code string) app.Bug { return toolValue[app.Bug](t, ctx, c, "get_bug", args{"bug": code}) }
	if before := get(legacy.Code); before.Status != "resolved" || before.ReporterKind != "agent" {
		t.Fatal(before)
	}
	reject("import_bugs", args{"confirm": true, "previewId": preview.PreviewID, "source": "different"}, "VALIDATION_FAILED")
	confirm := args{"confirm": true, "previewId": preview.PreviewID}
	no := false
	grant(app.GrantPatch{CloseBugs: &no})
	grant(app.GrantPatch{CloseBugs: &yes})
	reject("import_bugs", confirm, "CONFLICT")
	confirm["previewId"] = helper(input).PreviewID
	done := helper(confirm)
	if !done.Committed || len(modules().Items) != 2 || done.Items[0].Code != legacy.Code || done.Items[0].ModuleID != done.Items[1].ModuleID {
		t.Fatal(done)
	}
	reject("import_bugs", confirm, "CONFLICT")
	b := get(legacy.Code)
	if b.ID != legacy.ID || b.Steps != legacy.Steps || b.ImportSource != "zentao" || b.ExternalID != "11" || b.Status != "closed" || b.ReporterName != "旧测试" || b.ReporterID != "" || b.ReporterKind != "external" || b.ResolverName != "原开发" || b.CloserName != "复核人" || b.AssigneeID != human.UserID.String() || b.CreatedAt != "2024-02-03T02:00:00Z" || b.ResolvedAt != row["resolvedAt"] || b.ClosedAt != row["closedAt"] || b.FixedVersion != "v1.0" || b.ModuleName != "收银" {
		t.Fatalf("history: %+v", b)
	}
	r := get(done.Items[1].Code)
	if r.ReporterID != human.UserID.String() || r.AssigneeName != "旧负责人" || r.AssigneeID != "" || r.ResolverName != r.ReporterName || r.Status != "resolved" || r.Version != "v1.0" {
		t.Fatal(r)
	}
	matches := toolValue[app.Page[app.Bug]](t, ctx, c, "list_bugs", args{"moduleId": b.ModuleID, "assignee": human.UserID, "status": "closed"})
	if matches.Total != 1 || matches.Items[0].ExternalID != "11" {
		t.Fatal(matches)
	}
	activity, err := svc.ListActivity(ctx, human, "shop", app.ActivityFilter{ObjectType: "bug", ObjectID: &b.ID})
	if err != nil || len(activity.Items) == 0 || activity.Items[0].Action != "bug.imported" || activity.Items[0].ActorKind != "agent" || activity.Items[0].Note.Reason != input["reason"] {
		t.Fatal(activity, err)
	}
	retry := helper(args{"source": "zentao", "items": []args{other}, "reason": "重复导入"})
	if retry.Items[0].Action != "skip" || retry.Items[0].Code != r.Code {
		t.Fatal(retry)
	}
	helper(args{"previewId": retry.PreviewID, "confirm": true})
	if got := get(r.Code); got.RowVersion != r.RowVersion {
		t.Fatal(got)
	}
	// A bound record can be corrected without losing its module or changing the source.
	other["bug"], other["rowVersion"] = r.Code, r.RowVersion
	delete(other, "version")
	delete(other, "moduleName")
	other["resolution"], other["duplicateOf"] = "duplicate", r.Code
	correction := args{"source": "zentao", "items": []args{other}, "reason": "核对原关联"}
	reject("import_bugs", correction, "items[0].duplicateOf")
	other["duplicateOf"] = b.Code
	other["externalId"] = "different"
	reject("import_bugs", correction, "CONFLICT: SOURCE_MISMATCH items[0]")
	other["externalId"] = r.ExternalID
	preview = helper(correction)
	if preview.Items[0].DuplicateOf != b.Code || preview.Items[0].ModuleName != r.ModuleName {
		t.Fatal(preview)
	}
	helper(args{"previewId": preview.PreviewID, "confirm": true})
	if got := get(r.Code); got.DuplicateOf != b.Code || got.ModuleName != r.ModuleName || got.ReporterID != r.ReporterID {
		t.Fatal(got)
	}
	reopened := toolValue[app.Bug](t, ctx, c, "reactivate_bug", args{"bug": b.Code, "rowVersion": b.RowVersion, "reason": "重新排查"})
	if reopened.AssigneeName != "" || reopened.ResolverName != "" || reopened.CloserName != "" || reopened.ReporterName != "旧测试" {
		t.Fatal(reopened)
	}
	fixed := toolValue[app.Bug](t, ctx, c, "resolve_bug", args{"bug": b.Code, "rowVersion": reopened.RowVersion, "resolution": "fixed"})
	if fixed.AssigneeName != "" || fixed.ResolverKind != "agent" {
		t.Fatal(fixed)
	}
}

func TestMCPImportGuards(t *testing.T) {
	ctx := t.Context()
	svc, human, agent, c := projectSession(t)
	grant := func(on bool) {
		t.Helper()
		if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{ImportBugs: &on}); err != nil {
			t.Fatal(err)
		}
	}
	grant(true)
	actor := app.Agent(agent.Agent.ID, human.UserID, app.SourceMCP)
	module, err := svc.SaveBugModule(ctx, human, "shop", nil, "原模块", 0)
	if err != nil {
		t.Fatal(err)
	}
	module, err = svc.SaveBugModule(ctx, actor, "shop", &module.ID, "改名", module.RowVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteBugModule(ctx, actor, "shop", module.ID, module.RowVersion); err == nil {
		t.Fatal("import grant allowed deleting a module")
	}
	one := args{"externalId": "X1", "title": "记录", "createdAt": "2024-01-01T00:00:00Z", "status": "active", "reporter": args{"name": "外部"}, "assignee": args{}, "moduleName": "新模块"}
	input := func(items ...args) args { return args{"source": "demo", "reason": "迁移核对", "items": items} }
	preview := func(items ...args) args {
		t.Helper()
		p := toolValue[app.BugImportResult](t, ctx, c, "import_bugs", input(items...))
		return args{"confirm": true, "previewId": p.PreviewID}
	}
	reject := func(in args, why string) {
		t.Helper()
		if got := toolErr(t, ctx, c, "import_bugs", in); !strings.Contains(got, why) {
			t.Fatalf("want %s: %s", why, got)
		}
	}
	reject(input(one, one), "VALIDATION_FAILED")
	one["severity"] = 7
	reject(input(one), "items[0].severity")
	delete(one, "severity")
	reject(args{"source": "demo", "items": []args{one}}, "VALIDATION_FAILED")
	if _, err := svc.CreateProject(ctx, human, "another", "另一店"); err != nil {
		t.Fatal(err)
	}
	mod, err := svc.SaveBugModule(ctx, human, "another", nil, "不同项目", 0)
	if err != nil {
		t.Fatal(err)
	}
	delete(one, "moduleName")
	one["moduleId"] = mod.ID
	reject(input(one), "VALIDATION_FAILED")
	one["moduleId"] = module.ID
	original := preview(one)
	if _, err := svc.SaveBugModule(ctx, human, "shop", &module.ID, "已改名", module.RowVersion); err != nil {
		t.Fatal(err)
	}
	reject(original, "CONFLICT: PLAN_CHANGED")
	delete(one, "moduleId")
	one["moduleName"] = "新模块"
	one["assignee"] = args{"userId": uuid.New()}
	reject(input(one), "VALIDATION_FAILED")
	one["assignee"] = args{}
	one["closer"] = args{"name": "复核人"}
	reject(input(one), "VALIDATION_FAILED")
	delete(one, "closer")
	existing, err := svc.ReportBug(ctx, human, "shop", app.BugInput{Title: "原生记录"})
	if err != nil {
		t.Fatal(err)
	}
	patch := args{"externalId": "X2", "bug": existing.Code, "rowVersion": existing.RowVersion, "createdAt": one["createdAt"], "status": "active", "reporter": one["reporter"], "assignee": args{}}
	reject(input(patch), "FORBIDDEN")
	target := toolValue[app.Bug](t, ctx, c, "report_bug", args{"title": "先前迁入"})
	patch["bug"] = target.Code
	patch["rowVersion"] = target.RowVersion
	stale := preview(one, patch)
	if _, err := svc.ConfirmBug(ctx, human, "shop", target.Code, target.RowVersion); err != nil {
		t.Fatal(err)
	}
	reject(stale, "CONFLICT: ROW_VERSION_CHANGED items[1]")
	first := preview(one)
	second := preview(one)
	reject(first, "CONFLICT: PREVIEW_UNAVAILABLE")
	grant(false)
	reject(second, "FORBIDDEN")
	grant(true)
	reject(second, "CONFLICT")
	timed := preview(one)
	now := svc.Now()
	svc.SetNow(func() time.Time { return now.Add(11 * time.Minute) })
	reject(timed, "CONFLICT: PREVIEW_UNAVAILABLE")
	if list, err := svc.ListBugModules(ctx, human, "shop"); err != nil || len(list.Items) != 1 {
		t.Fatal(list, err)
	}
	if list, err := svc.ListBugs(ctx, human, "shop", app.BugFilter{}); err != nil || list.Total != 2 {
		t.Fatal(list, err)
	}
}

func TestMCPImportBatch(t *testing.T) {
	ctx := t.Context()
	svc, human, agent, c := projectSession(t)
	yes := true
	if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{ImportBugs: &yes}); err != nil {
		t.Fatal(err)
	}
	items := make([]args, 101)
	for i := range items {
		items[i] = args{"externalId": fmt.Sprint(i), "title": "历史退款", "createdAt": "2024-01-01T00:00:00Z", "status": "active", "reporter": args{"name": "原测试"}, "assignee": args{}, "moduleName": "收银"}
	}
	in := args{"source": "demo", "reason": "历史迁移", "items": items}
	if got := toolErr(t, ctx, c, "import_bugs", in); !strings.Contains(got, "VALIDATION_FAILED") {
		t.Fatal(got)
	}
	in["items"] = items[:100]
	preview := toolValue[app.BugImportResult](t, ctx, c, "import_bugs", in)
	done := toolValue[app.BugImportResult](t, ctx, c, "import_bugs", args{"confirm": true, "previewId": preview.PreviewID})
	if !done.Committed || len(done.Items) != 100 {
		t.Fatal("incomplete batch")
	}
	for i, b := range done.Items {
		if b.RowVersion != 1 || b.Code != fmt.Sprintf("BUG-%d", i+1) || b.ModuleID == "" || b.ModuleID != done.Items[0].ModuleID {
			t.Fatal(b)
		}
	}
	if err := svc.SetBugDeleted(ctx, human, "shop", done.Items[0].Code, 1, true); err != nil {
		t.Fatal(err)
	}
	if got := toolErr(t, ctx, c, "import_bugs", in); !strings.Contains(got, "CONFLICT: IN_TRASH items[0]") {
		t.Fatal("trash must reserve the source ID", got)
	}
}

// Build every preview before committing any of them, as a migration client does
// when it presents one review covering multiple historical batches.
func TestMCPIndependentBugImportPreviews(t *testing.T) {
	t.Run("full batches", func(t *testing.T) { verifyBugImportBatches(t, 100, 100, 15) })
	t.Run("split singles", func(t *testing.T) { verifyBugImportBatches(t, 99, 99, 1, 1) })
}

func verifyBugImportBatches(t *testing.T, sizes ...int) {
	t.Helper()
	ctx := t.Context()
	svc, human, agent, c := projectSession(t)
	yes := true
	if _, err := svc.SetAgentGrants(ctx, human, "shop", agent.Agent.ID, app.GrantPatch{ImportBugs: &yes, CloseBugs: &yes}); err != nil {
		t.Fatal(err)
	}
	actor := app.Agent(agent.Agent.ID, human.UserID, app.SourceMCP)
	local := args{"userId": human.UserID}
	var batches []args
	total := 0
	for _, size := range sizes {
		total += size
		batch := make([]args, 0, size)
		for range size {
			b, err := svc.ReportBug(ctx, actor, "shop", app.BugInput{Title: "Checkout", Steps: "Keep this body"})
			if err != nil {
				t.Fatal(err)
			}
			b, err = svc.ConfirmBug(ctx, human, "shop", b.Code, b.RowVersion)
			if err != nil {
				t.Fatal(err)
			}
			batch = append(batch, args{
				"bug": b.Code, "rowVersion": b.RowVersion, "externalId": "legacy-" + b.Code,
				"reporter": local, "assignee": local, "resolver": local, "closer": local,
				"status": "closed", "resolution": "fixed", "createdAt": "2024-01-01T00:00:00Z",
				"resolvedAt": "2024-01-02T00:00:00Z", "closedAt": "2024-01-03T00:00:00Z",
			})
		}
		plan := toolValue[app.BugImportResult](t, ctx, c, "import_bugs", args{"source": "demo", "reason": "verified", "items": batch})
		if len(plan.Items) != size || plan.PreviewID == nil || plan.Committed {
			t.Fatal("incomplete preview")
		}
		batches = append(batches, args{"previewId": plan.PreviewID, "confirm": true})
	}
	for i, confirm := range batches {
		t.Run(fmt.Sprintf("batch-%d", i+1), func(t *testing.T) {
			done := toolValue[app.BugImportResult](t, ctx, c, "import_bugs", confirm)
			if !done.Committed || len(done.Items) != sizes[i] {
				t.Fatal("incomplete batch")
			}
			for _, row := range done.Items {
				if row.Action != "backfill" || row.RowVersion != 3 || row.ExternalID != "legacy-"+row.Code || row.Status != "closed" {
					t.Fatal(row)
				}
			}
			b, err := svc.GetBug(ctx, human, "shop", done.Items[0].Code)
			if err != nil || b.Steps != "Keep this body" || b.Status != "closed" || b.ReporterID != human.UserID.String() || b.ModuleID != nil {
				t.Fatal(b, err)
			}
			rejectOperation(t, c, "import_bugs", confirm, "PREVIEW_UNAVAILABLE")
		})
	}
	if list, err := svc.ListBugs(ctx, human, "shop", app.BugFilter{Status: "closed"}); err != nil || list.Total != total {
		t.Fatalf("closed bugs: %d, err: %v", list.Total, err)
	}
}

func TestMCPImportPreviewScope(t *testing.T) {
	ctx := t.Context()
	svc, human, agent, c := projectSession(t)
	yes, no := true, false
	grant := func(id uuid.UUID, patch app.GrantPatch) {
		t.Helper()
		if _, err := svc.SetAgentGrants(ctx, human, "shop", id, patch); err != nil {
			t.Fatal(err)
		}
	}
	grant(agent.Agent.ID, app.GrantPatch{ImportBugs: &yes, CloseBugs: &yes})
	input := func(source string, ids ...string) args {
		var items []args
		for _, id := range ids {
			row := args{"externalId": id, "createdAt": "2024-01-01T00:00:00Z", "status": "active", "reporter": args{"name": "QA"}, "assignee": args{}}
			if strings.HasPrefix(id, "BUG-") {
				row["bug"], row["rowVersion"] = id, 1
			} else {
				row["title"] = id
			}
			items = append(items, row)
		}
		return args{"source": source, "reason": "verified", "items": items}
	}
	preview := func(source string, ids ...string) args {
		t.Helper()
		p := toolValue[app.BugImportResult](t, ctx, c, "import_bugs", input(source, ids...))
		return args{"previewId": p.PreviewID, "confirm": true}
	}
	unavailable := func(p args) {
		t.Helper()
		rejectOperation(t, c, "import_bugs", p, "CONFLICT: PREVIEW_UNAVAILABLE")
	}
	old := preview("Demo", "A", "B")
	otherSource := preview("another", "A")
	replacement := preview("demo", "B", "C")
	unavailable(old)
	target := toolValue[app.Bug](t, ctx, c, "report_bug", args{"title": "Original"})
	superseded := preview("demo", target.Code)
	backfill := preview("another", target.Code)
	unavailable(superseded)
	other, err := svc.CreateAgent(ctx, human, "shop", app.AgentInput{Name: "Second", Role: "tester"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	grant(other.Agent.ID, app.GrantPatch{ImportBugs: &yes})
	actor := app.Agent(other.Agent.ID, human.UserID, app.SourceMCP)
	if _, err := svc.ImportBugs(ctx, actor, "shop", app.BugImportInput{PreviewID: backfill["previewId"].(*uuid.UUID), Confirm: true}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("wrong caller: %v", err)
	}
	for _, p := range []args{backfill, replacement, otherSource} {
		if !toolValue[app.BugImportResult](t, ctx, c, "import_bugs", p).Committed {
			t.Fatal("independent preview was not committed")
		}
	}
	if list, err := svc.ListBugs(ctx, human, "shop", app.BugFilter{}); err != nil || list.Total != 4 {
		t.Fatal(list, err)
	}
	first, second := preview("demo", "D"), preview("demo", "E")
	grant(agent.Agent.ID, app.GrantPatch{CloseBugs: &no})
	grant(agent.Agent.ID, app.GrantPatch{CloseBugs: &yes})
	unavailable(first)
	unavailable(second)

	// Never evict a reviewed batch silently when capacity is reached.
	now := svc.Now()
	svc.SetNow(func() time.Time { return now })
	first = preview("demo", "first")
	now = now.Add(time.Minute)
	for i := range 9 {
		preview("demo", fmt.Sprint(i))
	}
	rejectOperation(t, c, "import_bugs", input("demo", "extra"), "10 pending import batches")
	latest := preview("demo", "8")
	now = now.Add(9 * time.Minute)
	preview("demo", "extra")
	unavailable(first)
	if !toolValue[app.BugImportResult](t, ctx, c, "import_bugs", latest).Committed {
		t.Fatal("newer preview lost after pruning")
	}
}
