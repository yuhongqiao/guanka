package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

func TestExternalDependency(t *testing.T) {
	svc := newTestService(t)
	svc.SetFiles(t.TempDir(), 32)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Version: "v1.0", Name: "银行卡收款"})
	if err != nil {
		t.Fatal(err)
	}
	guestUser := mustUser(t, svc, admin, "guest@example.com", "访客", "guest")
	guest := Human(guestUser.ID, SourceWeb)
	businessUser := mustUser(t, svc, admin, "biz@example.com", "业务", "business")
	business := Human(businessUser.ID, SourceWeb)

	if _, err := svc.CreateDependency(ctx, guest, "shop", DependencyInput{Name: "收款接口", Party: "北境银行", Kind: "payment"}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("guest create: %v", err)
	}
	if _, err := svc.CreateDependency(ctx, business, "shop", DependencyInput{Name: "收款接口", Party: "北境银行", Kind: "payment"}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("business create: %v", err)
	}
	if _, err := svc.CreateDependency(ctx, admin, "shop", DependencyInput{Party: "北境银行", Kind: "payment"}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("blank name: %v", err)
	}
	if _, err := svc.CreateDependency(ctx, admin, "shop", DependencyInput{Name: "收款接口", Party: "北境银行", Kind: "later"}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("bad kind: %v", err)
	}
	if _, err := svc.CreateDependency(ctx, admin, "shop", DependencyInput{Name: "收款接口", Party: "北境银行", Kind: "payment", Status: "done"}); !isCode(err, domain.CodeEvidenceRequired) {
		t.Fatalf("done without a check: %v", err)
	}
	if _, err := svc.CreateDependency(ctx, admin, "shop", DependencyInput{Name: "收款接口", Party: "北境银行", Kind: "payment", Requirements: []string{"REQ-404"}}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("unknown requirement: %v", err)
	}

	before, err := svc.GetRequirement(ctx, admin, "shop", req.Code)
	if err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateDependency(ctx, admin, "shop", DependencyInput{
		Name: "收款接口", Party: "北境银行", Contact: "钱程", Kind: "payment",
		Needed: "测试商户号和报文样例", Requirements: []string{req.Code, req.Code, " "},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != "waiting" || created.RowVersion != 1 || len(created.Requirements) != 1 || created.Requirements[0].Code != req.Code {
		t.Fatalf("created %+v", created)
	}
	if len(created.Credentials) != 0 || len(created.AllowedActions) == 0 {
		t.Fatalf("credentials or actions %+v", created)
	}
	after, err := svc.GetRequirement(ctx, admin, "shop", req.Code)
	if err != nil {
		t.Fatal(err)
	}
	if !samePhaseRows(before.Phases, after.Phases) {
		t.Fatalf("phase changed %+v -> %+v", before.Phases, after.Phases)
	}
	if len(after.Dependencies) != 1 || after.Dependencies[0].Needed != "测试商户号和报文样例" {
		t.Fatalf("requirement dependencies %+v", after.Dependencies)
	}
	board, err := svc.Board(ctx, admin, "shop", "v1.0", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Dependencies) != 1 || board.Dependencies[0].Name != "收款接口" {
		t.Fatalf("board %+v", board.Dependencies)
	}
	listed, err := svc.ListDependencies(ctx, guest, "shop", DependencyFilter{Search: "报文", Open: true})
	if err != nil || listed.Total != 1 {
		t.Fatalf("guest list %v %+v", err, listed)
	}

	agentCreated, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "助手", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	agent := Agent(agentCreated.Agent.ID, admin.UserID, SourceMCP)
	progress := "报文样例已到"
	moved, err := svc.UpdateDependency(ctx, agent, "shop", created.ID, DependencyPatch{Progress: &progress, RowVersion: created.RowVersion})
	if err != nil || moved.Progress != progress || !containsAction(moved.AllowedActions, "edit") || containsAction(moved.AllowedActions, "complete") {
		t.Fatalf("agent update %v %+v", err, moved.AllowedActions)
	}
	done, note := "done", "用测试商户号收款成功"
	if _, err := svc.UpdateDependency(ctx, agent, "shop", created.ID, DependencyPatch{Status: &done, VerifyNote: &note, RowVersion: moved.RowVersion}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("agent finish: %v", err)
	}
	if _, err := svc.UpdateDependency(ctx, admin, "shop", created.ID, DependencyPatch{Status: &done, RowVersion: moved.RowVersion}); !isCode(err, domain.CodeEvidenceRequired) {
		t.Fatalf("finish without a check: %v", err)
	}
	if _, err := svc.UpdateDependency(ctx, admin, "shop", created.ID, DependencyPatch{Progress: &progress, RowVersion: 1}); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflict: %v", err)
	}

	missing := uuid.New()
	if _, err := svc.ReportBlocker(ctx, admin, "shop", BlockerInput{Summary: "等资料", Requirements: []string{req.Code}, DependencyID: &missing}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing dependency: %v", err)
	}
	blocker, err := svc.ReportBlocker(ctx, admin, "shop", BlockerInput{
		Summary: "等银行测试账号", WaitingOn: "北境银行", Requirements: []string{req.Code}, DependencyID: &created.ID,
	})
	if err != nil || blocker.DependencyID == nil || *blocker.DependencyID != created.ID {
		t.Fatalf("blocker %v %+v", err, blocker)
	}
	blocked, err := svc.GetRequirement(ctx, admin, "shop", req.Code)
	if err != nil || phaseStatus(blocked.Phases, "requirement") != string(domain.StatusBlocked) {
		t.Fatalf("blocked %+v %v", blocked.Phases, err)
	}
	if _, err := svc.ClearBlocker(ctx, admin, "shop", blocker.ID); err != nil {
		t.Fatal(err)
	}
	cleared, err := svc.GetRequirement(ctx, admin, "shop", req.Code)
	if err != nil || phaseStatus(cleared.Phases, "requirement") != string(domain.StatusInProgress) {
		t.Fatalf("cleared %+v %v", cleared.Phases, err)
	}

	finished, err := svc.UpdateDependency(ctx, admin, "shop", created.ID, DependencyPatch{Status: &done, VerifyNote: &note, RowVersion: moved.RowVersion})
	if err != nil || finished.Status != "done" || finished.VerifyNote != note {
		t.Fatalf("finish %v %+v", err, finished)
	}
	if !samePhaseRows(cleared.Phases, mustRequirement(t, svc, admin, req.Code).Phases) {
		t.Fatal("finishing a dependency changed the phase")
	}
	board, err = svc.Board(ctx, admin, "shop", "v1.0", false)
	if err != nil || len(board.Dependencies) != 0 {
		t.Fatalf("board after done %v %+v", err, board.Dependencies)
	}
	detail := mustRequirement(t, svc, admin, req.Code)
	if len(detail.Dependencies) != 1 || detail.Dependencies[0].Status != "done" || detail.Dependencies[0].Needed != "测试商户号和报文样例" {
		t.Fatalf("kept on the requirement %+v", detail.Dependencies)
	}

	second, err := svc.CreateDependency(ctx, admin, "shop", DependencyInput{Name: "旧报文", Party: "北境银行", Kind: "system", Needed: "旧接口"})
	if err != nil {
		t.Fatal(err)
	}
	wont := "wont"
	if _, err := svc.UpdateDependency(ctx, admin, "shop", second.ID, DependencyPatch{Status: &wont, RowVersion: second.RowVersion}); !isCode(err, domain.CodeReasonRequired) {
		t.Fatalf("wont without a reason: %v", err)
	}
	reason := "对方取消了这套接口"
	skipped, err := svc.UpdateDependency(ctx, admin, "shop", second.ID, DependencyPatch{Status: &wont, SkipReason: &reason, RowVersion: second.RowVersion})
	if err != nil || skipped.Status != "wont" {
		t.Fatalf("skip %v %+v", err, skipped)
	}
	decisions, err := svc.ListDecisions(ctx, admin, "shop", "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	foundDecision := false
	for _, item := range decisions.Items {
		if item.Summary == "外部依赖不做：旧报文" && item.Reason == reason && item.Impact == "旧接口" {
			foundDecision = true
		}
	}
	if !foundDecision {
		t.Fatalf("decisions %+v", decisions.Items)
	}

	comment, err := svc.AddComment(ctx, admin, "shop", CommentInput{Target: "dependency:" + created.ID.String(), Body: "联调记录：报文对过了"})
	if err != nil || comment.Body == "" {
		t.Fatalf("comment %v %+v", err, comment)
	}
	comments, err := svc.ListComments(ctx, guest, "shop", "dependency:"+created.ID.String(), 20, 0)
	if err != nil || comments.Total != 1 {
		t.Fatalf("comments %v %+v", err, comments)
	}
	file, err := svc.UploadAttachment(ctx, admin, "shop", "dependency", created.ID, "接口说明.txt", "text/plain", strings.NewReader("虚构的接口说明"))
	if err != nil || file.ObjectType != "dependency" {
		t.Fatalf("attachment %v %+v", err, file)
	}

	feed, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	actions := map[string]bool{}
	for _, item := range feed.Items {
		actions[item.Action] = true
	}
	for _, want := range []string{"dependency.created", "dependency.updated", "dependency.completed", "dependency.skipped"} {
		if !actions[want] {
			t.Fatalf("missing %s in %v", want, actions)
		}
	}
}

func TestDependencyOverdueSortsFirst(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateDependency(ctx, admin, "shop", DependencyInput{Name: "收款接口", Party: "北境银行", Kind: "payment", AgreedOn: "later"}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("bad date: %v", err)
	}
	overdue, err := svc.CreateDependency(ctx, admin, "shop", DependencyInput{
		Name: "收款接口", Party: "北境银行", Kind: "payment", AgreedOn: "2000-01-01", Needed: "测试商户号",
	})
	if err != nil || overdue.AgreedOn != "2000-01-01" || !overdue.Overdue || overdue.OverdueDays < 1 {
		t.Fatalf("overdue %+v %v", overdue, err)
	}
	later, err := svc.CreateDependency(ctx, admin, "shop", DependencyInput{
		Name: "发票接口", Party: "北境税局", Kind: "invoice", AgreedOn: "2999-01-01",
	})
	if err != nil || later.Overdue || later.AgreedOn != "2999-01-01" {
		t.Fatalf("later %+v %v", later, err)
	}
	today := svc.Today().Format("2006-01-02")
	dueToday, err := svc.CreateDependency(ctx, admin, "shop", DependencyInput{
		Name: "硬件读卡器", Party: "北境设备", Kind: "hardware", AgreedOn: today,
	})
	if err != nil || dueToday.Overdue || dueToday.AgreedOn != today {
		t.Fatalf("today %+v %v", dueToday, err)
	}

	listed, err := svc.ListDependencies(ctx, admin, "shop", DependencyFilter{Sort: "updated", Order: "desc"})
	if err != nil || len(listed.Items) != 3 || listed.Items[0].ID != overdue.ID || listed.Items[0].OverdueDays < 1 || listed.Items[1].Overdue || listed.Items[2].Overdue {
		t.Fatalf("updated order %+v %v", listed.Items, err)
	}
	byName, err := svc.ListDependencies(ctx, admin, "shop", DependencyFilter{Sort: "name", Order: "asc"})
	if err != nil || len(byName.Items) != 3 || byName.Items[0].ID != overdue.ID || byName.Items[1].Name != "发票接口" {
		t.Fatalf("name order %+v %v", byName.Items, err)
	}
	board, err := svc.Board(ctx, admin, "shop", "v1.0", false)
	if err != nil || len(board.Dependencies) != 3 || board.Dependencies[0].Name != "收款接口" || !board.Dependencies[0].Overdue || board.Dependencies[1].Overdue {
		t.Fatalf("board %+v %v", board.Dependencies, err)
	}

	blank := ""
	cleared, err := svc.UpdateDependency(ctx, admin, "shop", overdue.ID, DependencyPatch{AgreedOn: &blank, RowVersion: overdue.RowVersion})
	if err != nil || cleared.AgreedOn != "" || cleared.Overdue || cleared.OverdueDays != 0 {
		t.Fatalf("clear %+v %v", cleared, err)
	}
	past := "2000-01-01"
	done, note := "done", "测试商户号收款成功"
	finished, err := svc.UpdateDependency(ctx, admin, "shop", overdue.ID, DependencyPatch{
		Status: &done, VerifyNote: &note, AgreedOn: &past, RowVersion: cleared.RowVersion,
	})
	if err != nil || finished.Status != "done" || finished.AgreedOn != past || finished.Overdue {
		t.Fatalf("done stays on time %+v %v", finished, err)
	}
	board, err = svc.Board(ctx, admin, "shop", "v1.0", false)
	if err != nil || len(board.Dependencies) != 2 || board.Dependencies[0].Overdue || board.Dependencies[1].Overdue {
		t.Fatalf("board after done %+v %v", board.Dependencies, err)
	}
}

func samePhaseRows(left, right []PhaseState) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i].Phase != right[i].Phase || left[i].Status != right[i].Status || left[i].RowVersion != right[i].RowVersion {
			return false
		}
	}
	return true
}

func phaseStatus(phases []PhaseState, name string) string {
	for _, phase := range phases {
		if phase.Phase == name {
			return phase.Status
		}
	}
	return ""
}

func mustRequirement(t *testing.T, svc *Service, actor Actor, code string) Requirement {
	t.Helper()
	item, err := svc.GetRequirement(context.Background(), actor, "shop", code)
	if err != nil {
		t.Fatal(err)
	}
	return item
}
