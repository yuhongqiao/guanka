package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

func TestRequirementPoolMoveAndContent(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v2.0"}); err != nil {
		t.Fatal(err)
	}
	points := 3.0
	body := "顾客可以退货"
	acceptance := "退货成功\n库存回滚"
	source := "meeting"
	raised := "王店长"
	first, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{
		Pool: true, Name: "退货", Body: &body, Acceptance: &acceptance, StoryPoints: &points,
		Source: &source, RaisedBy: &raised,
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.Version != "" || first.CurrentPhase != "requirement" || first.StoryPoints == nil || *first.StoryPoints != 3 {
		t.Fatalf("pool requirement %+v", first)
	}
	for _, phase := range first.Phases {
		if len(phase.AllowedActions) != 0 {
			t.Fatalf("backlog %s actions %v", phase.Phase, phase.AllowedActions)
		}
	}
	secondBody := "换货"
	second, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Pool: true, Name: "换货", Body: &secondBody})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RankRequirement(ctx, admin, "shop", second.Code, 0); err != nil {
		t.Fatal(err)
	}
	pool, err := svc.ListRequirements(ctx, admin, "shop", RequirementFilter{Pool: true})
	if err != nil {
		t.Fatal(err)
	}
	if pool.Total != 2 || pool.Items[0].Code != second.Code {
		t.Fatalf("order %+v", pool.Items)
	}
	found, err := svc.ListRequirements(ctx, admin, "shop", RequirementFilter{Pool: true, Query: "退货", Priority: "medium"})
	if err != nil || found.Total != 1 || found.Items[0].Code != first.Code {
		t.Fatalf("filter %+v %v", found, err)
	}
	csv, err := svc.ExportRequirements(ctx, admin, "shop", RequirementFilter{Pool: true})
	if err != nil || !strings.Contains(csv, first.Code) || !strings.HasPrefix(csv, "code,name,version,phase,priority,sort,points\n") {
		t.Fatalf("csv %q %v", csv, err)
	}

	moved, err := svc.MoveRequirements(ctx, admin, "shop", []string{first.Code}, "v1.0", "")
	if err != nil {
		t.Fatal(err)
	}
	if moved.Items[0].Version != "v1.0" {
		t.Fatalf("moved %+v", moved.Items[0])
	}
	if _, err := svc.CreateRequirementTask(ctx, admin, "shop", first.Code, TaskInput{Phase: "requirement", Name: "写说明", DoneWhen: "写完"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MoveRequirements(ctx, admin, "shop", []string{first.Code}, "", ""); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("return to pool: %v", err)
	}
	again, err := svc.MoveRequirements(ctx, admin, "shop", []string{first.Code}, "v2.0", "")
	if err != nil {
		t.Fatal(err)
	}
	if again.Items[0].Version != "v2.0" {
		t.Fatalf("version %+v", again.Items[0])
	}
	tasks, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{Requirement: first.Code})
	if err != nil || len(tasks.Items) != 1 || tasks.Items[0].Version != "v2.0" {
		t.Fatalf("task followed %+v %v", tasks.Items, err)
	}
	activity, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	movedLog := false
	for _, item := range activity.Items {
		if item.Action == "requirement.moved" && item.Label == first.Code {
			movedLog = true
		}
	}
	if !movedLog {
		t.Fatal("missing requirement.moved")
	}

	next := "改过的正文"
	updated, err := svc.UpdateRequirement(ctx, admin, "shop", first.Code, RequirementInput{Body: &next})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Body != next || len(updated.Revisions) != 1 || updated.Revisions[0].Body != body {
		t.Fatalf("history %+v", updated)
	}
	if _, err := svc.UpdateRequirement(ctx, admin, "shop", first.Code, RequirementInput{Source: strPtr("nope")}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("source: %v", err)
	}
}

func TestAcceptanceLinesAreJudgedAndThenLocked(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	acceptance := "退货成功\n库存回滚"
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货", Acceptance: &acceptance})
	if err != nil {
		t.Fatal(err)
	}
	configs, err := svc.ListPhaseConfigs(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", "requirement", "all", configs[0].Criteria, []uuid.UUID{admin.UserID}); err != nil {
		t.Fatal(err)
	}
	review, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: req.Code, Links: []string{"https://example.com/req"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !containsText(review.Criteria, req.Code+": 退货成功") || !containsText(review.Criteria, req.Code+": 库存回滚") {
		t.Fatalf("criteria %v", review.Criteria)
	}
	if _, err := svc.MoveRequirements(ctx, admin, "shop", []string{req.Code}, "v1.0", ""); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("move during review: %v", err)
	}
	checks := make([]Check, len(review.Criteria))
	for i, text := range review.Criteria {
		checks[i] = Check{Text: text, Result: "pass"}
	}
	voted, err := svc.Vote(ctx, admin, "shop", review.ID, VoteInput{Conclusion: "pass", Checks: checks})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ballot := range voted.Approvers {
		for _, check := range ballot.Checks {
			if check.Text == req.Code+": 退货成功" && check.Result == "pass" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("ballot %+v", voted.Approvers)
	}
	changed := "不能改"
	if _, err := svc.UpdateRequirement(ctx, admin, "shop", req.Code, RequirementInput{Body: &changed}); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("locked: %v", err)
	}
	child, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货补充", Join: "change", Reason: "验收后补充退货"})
	if err != nil {
		t.Fatal(err)
	}
	relation := "supplement"
	linked, err := svc.UpdateRequirement(ctx, admin, "shop", child.Code, RequirementInput{
		Related: &req.Code, Relation: &relation, AffectedDocs: []string{"none"}, AffectedDocsSet: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if linked.Related != req.Code || linked.Relation != "supplement" {
		t.Fatalf("link %+v", linked)
	}
	original, err := svc.GetRequirement(ctx, admin, "shop", req.Code)
	if err != nil {
		t.Fatal(err)
	}
	if !original.BodyLocked || len(original.Children) != 1 || original.Children[0].Code != child.Code {
		t.Fatalf("children %+v", original)
	}
	if original.CurrentPhase != "prototype" {
		t.Fatalf("current phase after the requirement gate passed = %q, want prototype", original.CurrentPhase)
	}
}

func TestCurrentPhaseNameUsesCurrentIndex(t *testing.T) {
	names := []string{"requirement", "prototype", "design", "development", "testing", "release"}
	phases := func(statuses ...string) []PhaseState {
		out := make([]PhaseState, len(statuses))
		for i, status := range statuses {
			out[i] = PhaseState{Phase: names[i], Status: status}
		}
		return out
	}
	if got := currentPhaseName(phases("passed", "not_started", "not_started", "not_started", "not_started", "not_started")); got != "prototype" {
		t.Fatalf("between gates = %q", got)
	}
	if got := currentPhaseName(phases("passed", "passed", "passed", "passed", "passed", "passed")); got != "" {
		t.Fatalf("all passed = %q", got)
	}
	if got := currentPhaseName(phases("passed", "skipped", "in_progress", "not_started", "not_started", "not_started")); got != "design" {
		t.Fatalf("in progress = %q", got)
	}
	if got := currentPhaseName(nil); got != "" {
		t.Fatalf("empty = %q", got)
	}
}

func TestSkipPhaseWithoutRowVersionIsValidation(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SkipPhase(ctx, admin, "shop", req.Code, "prototype", PhaseChange{Reason: "不做"})
	var invalid *ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("skip without rowVersion: %v", err)
	}
	if len(invalid.Fields) != 1 || invalid.Fields[0].Location != "body.rowVersion" {
		t.Fatalf("fields %+v", invalid.Fields)
	}
}

func TestAutoDecisionsNameThePhaseInChinese(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货", Version: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartPhase(ctx, admin, "shop", "REQ-001", "prototype", PhaseChange{Force: true, Reason: "客户催"}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.GetRequirement(ctx, admin, "shop", "REQ-001")
	if err != nil {
		t.Fatal(err)
	}
	version := 0
	for _, phase := range req.Phases {
		if phase.Phase == "design" {
			version = phase.RowVersion
		}
	}
	if _, err := svc.SkipPhase(ctx, admin, "shop", "REQ-001", "design", PhaseChange{RowVersion: &version, Reason: "沿用现有页面"}); err != nil {
		t.Fatal(err)
	}
	decisions, err := svc.ListDecisions(ctx, admin, "shop", "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"强制放行 REQ-001 原型阶段：客户催":  false,
		"跳过 REQ-001 方案阶段：沿用现有页面": false,
	}
	for _, item := range decisions.Items {
		if _, ok := want[item.Summary]; ok {
			want[item.Summary] = true
		}
	}
	for summary, found := range want {
		if !found {
			t.Fatalf("missing %s in %+v", summary, decisions.Items)
		}
	}
}

func TestRequirementListSortAndPage(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	for _, item := range []RequirementInput{
		{Pool: true, Name: "芒果", Priority: "high"},
		{Pool: true, Name: "苹果", Priority: "low"},
		{Pool: true, Name: "香蕉", Priority: "medium"},
	} {
		if _, err := svc.RegisterRequirement(ctx, admin, "shop", item); err != nil {
			t.Fatal(err)
		}
	}
	all, err := svc.ListRequirements(ctx, admin, "shop", RequirementFilter{Pool: true})
	if err != nil || all.Total != 3 || len(all.Items) != 3 {
		t.Fatalf("all %+v %v", all, err)
	}
	page, err := svc.ListRequirements(ctx, admin, "shop", RequirementFilter{Pool: true, Sort: "name", Order: "asc", Limit: 1, Offset: 1})
	if err != nil || page.Total != 3 || len(page.Items) != 1 || page.Items[0].Name != "苹果" {
		t.Fatalf("page %+v %v", page, err)
	}
	byPriority, err := svc.ListRequirements(ctx, admin, "shop", RequirementFilter{Pool: true, Sort: "priority", Order: "asc"})
	if err != nil || len(byPriority.Items) != 3 || byPriority.Items[0].Priority != "low" || byPriority.Items[2].Priority != "high" {
		t.Fatalf("priority %+v %v", byPriority.Items, err)
	}
	if _, err := svc.ListRequirements(ctx, admin, "shop", RequirementFilter{Sort: "nope"}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("bad sort %v", err)
	}
	csv, err := svc.ExportRequirements(ctx, admin, "shop", RequirementFilter{Pool: true})
	if err != nil || !strings.Contains(csv, "芒果") || !strings.Contains(csv, "苹果") || !strings.Contains(csv, "香蕉") {
		t.Fatalf("export %q %v", csv, err)
	}
}

func TestBoardNamesTheOwner(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	owner := admin.UserID
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货", Version: "v1.0", OwnerID: &owner}); err != nil {
		t.Fatal(err)
	}
	board, err := svc.Board(ctx, admin, "shop", "v1.0", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Requirements) != 1 || board.Requirements[0].OwnerID != owner.String() || board.Requirements[0].OwnerName != "ada" {
		t.Fatalf("owner %+v", board.Requirements)
	}
}

func containsText(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestRequirementPageKeepsPhaseDetailsAndFilteredTotal(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	body := "**收银**"
	for _, name := range []string{"收银台", "收银小票", "库存"} {
		if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: name, Body: &body}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-002", TaskInput{Phase: "requirement", Name: "整理小票", DoneWhen: "有样例"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReportBlocker(ctx, admin, "shop", BlockerInput{Summary: "等待小票样例", Requirements: []string{"REQ-002"}}); err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"", "requirement"} {
		page, err := svc.ListRequirements(ctx, admin, "shop", RequirementFilter{Query: "收银", Phase: phase, Sort: "code", Limit: 1, Offset: 1})
		if err != nil || page.Total != 2 || len(page.Items) != 1 {
			t.Fatalf("phase %q: %+v %v", phase, page, err)
		}
		item := page.Items[0]
		if item.Code != "REQ-002" || item.Version != "v1.0" || item.TaskCount != 1 || !strings.Contains(item.BodyHTML, "<strong>收银</strong>") || len(item.Phases) != 6 || item.Phases[0].BlockerSummary != "等待小票样例" || item.Phases[0].BlockerID == "" {
			t.Fatalf("incomplete list entry: %+v", item)
		}
	}
}

func TestRequirementLifecyclePreservesLinks(t *testing.T) {
	svc := newTestService(t)
	ctx := t.Context()
	admin := bootAdmin(t, svc)
	svc.SetFiles(t.TempDir(), 1024)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	r, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "订单查询"})
	if err != nil {
		t.Fatal(err)
	}
	file, err := svc.UploadAttachment(ctx, admin, "shop", "requirement", r.ID, "note.txt", "text/plain", strings.NewReader("test"))
	if err != nil {
		t.Fatal(err)
	}
	bug, err := svc.ReportBug(ctx, admin, "shop", BugInput{Title: "筛选不正确", Requirement: r.Code, Severity: 2})
	if err != nil {
		t.Fatal(err)
	}
	change := func(action string, version int) error {
		return svc.ChangeRequirementLifecycle(ctx, admin, "shop", r.Code, RequirementLifecycleChange{Action: action, RowVersion: version, Confirm: true})
	}
	if err = change("close", r.RowVersion); err != nil {
		t.Fatal(err)
	}
	closed, err := svc.GetRequirement(ctx, admin, "shop", r.Code)
	if err != nil || closed.ClosedAt == "" || closed.Phases[0].Status != r.Phases[0].Status || len(closed.Phases[0].AllowedActions) != 0 {
		t.Fatal(closed, err)
	}
	if _, err = svc.MoveRequirements(ctx, admin, "shop", []string{r.Code}, "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("move closed: %v", err)
	}
	if board, err := svc.Board(ctx, admin, "shop", "v1.0", false); err != nil || len(board.Requirements) != 0 || board.Gates[0].Total != 0 {
		t.Fatal(board, err)
	}
	if err = change("delete", closed.RowVersion); err != nil {
		t.Fatal(err)
	}
	if _, _, err = svc.OpenAttachment(ctx, admin, "shop", file.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err = change("restore", closed.RowVersion+1); err != nil {
		t.Fatal(err)
	}
	if err = change("reopen", closed.RowVersion+2); err != nil {
		t.Fatal(err)
	}
	if _, data, err := svc.OpenAttachment(ctx, admin, "shop", file.ID); err != nil || string(data) != "test" {
		t.Fatal(err)
	}
	if got, err := svc.GetBug(ctx, admin, "shop", bug.Code); err != nil || got.Requirement != r.Code {
		t.Fatal(err, got)
	}
	if _, err = svc.CreateRequirementTask(ctx, admin, "shop", r.Code, TaskInput{Phase: "requirement", Name: "核对", DoneWhen: "确认"}); err != nil {
		t.Fatal(err)
	}
	fresh, err := svc.GetRequirement(ctx, admin, "shop", r.Code)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"close", "delete"} {
		if err = change(action, fresh.RowVersion); !isCode(err, domain.CodeRequirementBusy) {
			t.Fatal(action, err)
		}
	}
}
