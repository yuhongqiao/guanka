package app

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

func TestBugTrash(t *testing.T) {
	svc := newTestService(t)
	svc.SetFiles(t.TempDir(), 32)
	ctx := t.Context()
	manager := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, manager, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	reporter := Human(mustUser(t, svc, manager, "biz@example.com", "业务", "business").ID, SourceWeb)
	other := Human(mustUser(t, svc, manager, "qa@example.com", "测试", "tester").ID, SourceWeb)
	req, err := svc.RegisterRequirement(ctx, manager, "shop", RequirementInput{Name: "导出", Pool: true})
	if err != nil {
		t.Fatal(err)
	}
	bug, err := svc.ReportBug(ctx, reporter, "shop", BugInput{Title: "重复记录", Requirement: req.Code, Severity: 1})
	if err != nil || !containsAction(bug.AllowedActions, "delete") {
		t.Fatalf("report: %+v %v", bug, err)
	}
	file, err := svc.UploadAttachment(ctx, reporter, "shop", "bug", bug.ID, "note.txt", "text/plain", strings.NewReader("test"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddComment(ctx, reporter, "shop", CommentInput{Target: "bug:" + bug.Code, Body: "已复现"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetBugDeleted(ctx, other, "shop", bug.Code, bug.RowVersion, true); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("non-owner delete: %v", err)
	}
	if err := svc.SetBugDeleted(ctx, reporter, "shop", bug.Code, bug.RowVersion, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetBug(ctx, manager, "shop", bug.Code); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted detail: %v", err)
	}
	if _, _, err := svc.OpenAttachment(ctx, manager, "shop", file.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted attachment: %v", err)
	}
	if _, err := svc.AddComment(ctx, reporter, "shop", CommentInput{Target: "bug:" + bug.Code, Body: "测试"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("comment while in trash: %v", err)
	}
	if data, err := svc.ExportBugs(ctx, manager, "shop", BugFilter{}); err != nil || strings.Contains(data, bug.Code) {
		t.Fatalf("deleted export: %s %v", data, err)
	}
	if page, err := svc.ListRequirements(ctx, manager, "shop", RequirementFilter{Overview: true}); err != nil || page.Items[0].Bugs.Total != 0 {
		t.Fatalf("deleted count: %+v %v", page, err)
	}
	if page, err := svc.ListBugs(ctx, other, "shop", BugFilter{Trash: true}); err != nil || page.Total != 0 {
		t.Fatalf("other trash: %+v %v", page, err)
	}
	for _, actor := range []Actor{manager, reporter} {
		page, err := svc.ListBugs(ctx, actor, "shop", BugFilter{Trash: true})
		if err != nil || page.Total != 1 || len(page.Items[0].AllowedActions) != 1 || page.Items[0].AllowedActions[0] != "restore" {
			t.Fatalf("trash: %+v %v", page, err)
		}
	}
	if err := svc.SetBugDeleted(ctx, other, "shop", bug.Code, bug.RowVersion+1, false); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("non-owner restore: %v", err)
	}
	if err := svc.SetBugDeleted(ctx, manager, "shop", bug.Code, bug.RowVersion+1, false); err != nil {
		t.Fatal(err)
	}
	page, err := svc.ListBugs(ctx, reporter, "shop", BugFilter{Ledger: true})
	if err != nil || page.Total != 1 || page.Items[0].ID != bug.ID || page.Items[0].LatestComment != "已复现" || page.Items[0].AttachmentCount != 1 {
		t.Fatalf("restored: %+v %v", page, err)
	}
	if _, data, err := svc.OpenAttachment(ctx, reporter, "shop", file.ID); err != nil || string(data) != "test" {
		t.Fatalf("restored file: %s %v", data, err)
	}
}

func TestBugWorkflow(t *testing.T) {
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
	body, acceptance := "**退货申请**", "可填写原因"
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货", Body: &body, Acceptance: &acceptance}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", TaskInput{Phase: "requirement", Name: "写验收标准", DoneWhen: "可检验"}); err != nil {
		t.Fatal(err)
	}

	guestUser := mustUser(t, svc, admin, "guest@example.com", "访客", "guest")
	guest := Human(guestUser.ID, SourceWeb)
	businessUser := mustUser(t, svc, admin, "biz@example.com", "业务", "business")
	business := Human(businessUser.ID, SourceWeb)
	devUser := mustUser(t, svc, admin, "dev@example.com", "开发", "developer")
	dev := Human(devUser.ID, SourceWeb)
	testerUser := mustUser(t, svc, admin, "qa@example.com", "测试", "tester")
	tester := Human(testerUser.ID, SourceWeb)

	if _, err := svc.ReportBug(ctx, guest, "shop", BugInput{Title: "访客"}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("guest report: %v", err)
	}
	opened, err := svc.ReportBug(ctx, business, "shop", BugInput{
		Title: "打不开", Steps: "1. 打开\n\n<script>alert(1)</script>\n\n**加粗**",
		Severity: 1, Priority: 2, Kind: "code", Version: "v1.0", Requirement: "REQ-001", Task: "REQ-001/T1",
	})
	if err != nil || opened.Code != "BUG-1" || opened.Status != "active" || opened.Task != "REQ-001/T1" || opened.Requirement != "REQ-001" {
		t.Fatalf("report: %+v %v", opened, err)
	}
	if strings.Contains(strings.ToLower(opened.StepsHTML), "<script") || !strings.Contains(opened.Steps, "<script>") || !strings.Contains(opened.StepsHTML, "<strong>") {
		t.Fatalf("steps html %s", opened.StepsHTML)
	}
	if !containsAction(opened.AllowedActions, "edit") || containsAction(opened.AllowedActions, "resolve") {
		t.Fatalf("business actions %v", opened.AllowedActions)
	}
	if _, err := svc.ResolveBug(ctx, business, "shop", opened.Code, BugResolution{Resolution: "fixed"}, opened.RowVersion); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("business resolve: %v", err)
	}
	if _, err := svc.AssignBug(ctx, business, "shop", opened.Code, &devUser.ID, nil, opened.RowVersion); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("business assign: %v", err)
	}
	if _, err := svc.AssignBug(ctx, dev, "shop", opened.Code, &uuid.Nil, nil, opened.RowVersion); err == nil {
		t.Fatal("nil assignee was accepted")
	}
	outsider := uuid.New()
	if _, err := svc.AssignBug(ctx, dev, "shop", opened.Code, &outsider, nil, opened.RowVersion); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("outsider: %v", err)
	}
	assigned, err := svc.AssignBug(ctx, dev, "shop", opened.Code, &devUser.ID, nil, opened.RowVersion)
	if err != nil || assigned.AssigneeID != devUser.ID.String() || assigned.RowVersion != opened.RowVersion+1 {
		t.Fatalf("assign: %+v %v", assigned, err)
	}
	if _, err := svc.UpdateBug(ctx, business, "shop", opened.Code, BugInput{Title: "旧标题", RowVersion: opened.RowVersion}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale edit: %v", err)
	}
	edited, err := svc.UpdateBug(ctx, business, "shop", opened.Code, BugInput{
		Title: "打不开收银台", Steps: opened.Steps, Severity: 1, Priority: 1, Kind: "code",
		Version: "v1.0", Requirement: "REQ-001", Task: "REQ-001/T1", RowVersion: assigned.RowVersion,
	})
	if err != nil || edited.Title != "打不开收银台" {
		t.Fatalf("edit: %+v %v", edited, err)
	}
	if _, err := svc.ResolveBug(ctx, dev, "shop", opened.Code, BugResolution{Resolution: "duplicate"}, edited.RowVersion); !isCode(err, domain.CodeReasonRequired) {
		t.Fatalf("duplicate without target: %v", err)
	}
	other, err := svc.ReportBug(ctx, dev, "shop", BugInput{Title: "另一条", Severity: 3})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResolveBug(ctx, dev, "shop", opened.Code, BugResolution{Resolution: "fixed", DuplicateOf: other.Code}, edited.RowVersion); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("fixed with a duplicate: %v", err)
	}
	if _, err := svc.ResolveBug(ctx, dev, "shop", opened.Code, BugResolution{Resolution: "duplicate", DuplicateOf: opened.Code}, edited.RowVersion); err == nil {
		t.Fatal("self duplicate was accepted")
	}
	resolved, err := svc.ResolveBug(ctx, dev, "shop", opened.Code, BugResolution{Resolution: "duplicate", DuplicateOf: other.Code}, edited.RowVersion)
	if err != nil || resolved.Status != "resolved" || resolved.DuplicateOf != other.Code || resolved.AssigneeID != businessUser.ID.String() || resolved.ResolverKind != "human" || resolved.ResolverName != "开发" {
		t.Fatalf("resolve: %+v %v", resolved, err)
	}
	checkCounts := func(unclosed int) {
		t.Helper()
		page, err := svc.ListRequirements(ctx, guest, "shop", RequirementFilter{Overview: true, Query: "退货", Limit: 20})
		if err != nil || page.Total != 1 || len(page.Items) != 1 {
			t.Fatalf("overview: %+v %v", page, err)
		}
		item := page.Items[0]
		if item.Bugs == nil || item.Bugs.Total != 1 || item.Bugs.Unclosed != unclosed || item.TaskCount != 1 ||
			item.Body != "" || item.BodyHTML != "" || item.Acceptance != "" || len(item.Phases) != 6 {
			t.Fatalf("expected %d unclosed with no body: %+v", unclosed, item)
		}
	}
	checkCounts(1)
	full, err := svc.ListRequirements(ctx, guest, "shop", RequirementFilter{})
	if err != nil || len(full.Items) != 1 || full.Items[0].Body != body || full.Items[0].BodyHTML == "" ||
		full.Items[0].Acceptance != acceptance || full.Items[0].Bugs != nil {
		t.Fatalf("regular list: %+v %v", full, err)
	}
	if _, err := svc.CloseBug(ctx, dev, "shop", opened.Code, resolved.RowVersion); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("developer closes someone else's: %v", err)
	}
	closed, err := svc.CloseBug(ctx, business, "shop", opened.Code, resolved.RowVersion)
	if err != nil || closed.Status != "closed" || closed.CloserName == "" {
		t.Fatalf("reporter closes: %+v %v", closed, err)
	}
	checkCounts(0)
	if _, err := svc.ReactivateBug(ctx, dev, "shop", opened.Code, " ", closed.RowVersion); !isCode(err, domain.CodeReasonRequired) {
		t.Fatalf("reactivate reason: %v", err)
	}
	again, err := svc.ReactivateBug(ctx, dev, "shop", opened.Code, "还能复现", closed.RowVersion)
	if err != nil || again.Status != "active" || again.Activations != 1 || again.Resolution != "" || again.ResolverKind != "" || again.ResolverName != "" || again.ResolvedAt != "" {
		t.Fatalf("reactivate: %+v %v", again, err)
	}
	checkCounts(1)

	own, err := svc.ReportBug(ctx, tester, "shop", BugInput{Title: "金额为负", Severity: 2})
	if err != nil {
		t.Fatal(err)
	}
	ownResolved, err := svc.ResolveBug(ctx, tester, "shop", own.Code, BugResolution{Resolution: "fixed"}, own.RowVersion)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CloseBug(ctx, dev, "shop", own.Code, ownResolved.RowVersion); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("developer closes a tester's bug: %v", err)
	}
	if _, err := svc.CloseBug(ctx, tester, "shop", own.Code, ownResolved.RowVersion); err != nil {
		t.Fatalf("tester closes: %v", err)
	}

	created, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "助手", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	agent := Agent(created.Agent.ID, admin.UserID, SourceMCP)
	agentBug, err := svc.ReportBug(ctx, agent, "shop", BugInput{Title: "AI 发现的", Severity: 4})
	if err != nil || !containsAction(agentBug.AllowedActions, "resolve") || containsAction(agentBug.AllowedActions, "close") {
		t.Fatalf("agent report: %+v %v", agentBug, err)
	}
	agentResolved, err := svc.ResolveBug(ctx, agent, "shop", agentBug.Code, BugResolution{Resolution: "wontfix"}, agentBug.RowVersion)
	if err != nil || agentResolved.Status != "resolved" || agentResolved.AssigneeID != created.Agent.ID.String() || agentResolved.ResolverKind != "agent" || agentResolved.ResolverName != "助手" || agentResolved.ResolverOwner == "" {
		t.Fatalf("agent resolve: %+v %v", agentResolved, err)
	}
	if _, err := svc.CloseBug(ctx, agent, "shop", agentBug.Code, agentResolved.RowVersion); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("agent close: %v", err)
	}

	comment, err := svc.AddComment(ctx, business, "shop", CommentInput{Target: "bug:" + opened.Code, Body: "还在"})
	if err != nil || comment.Body != "还在" {
		t.Fatalf("comment: %+v %v", comment, err)
	}
	comments, err := svc.ListComments(ctx, guest, "shop", "bug:"+opened.Code, 0, 0)
	if err != nil || comments.Total != 1 {
		t.Fatalf("comments: %+v %v", comments, err)
	}
	feed, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{ObjectType: "bug", ObjectID: &opened.ID})
	for _, action := range []string{"bug.reported", "bug.assigned", "bug.updated", "bug.resolved", "bug.closed", "bug.reactivated"} {
		if err != nil || !hasAction(feed.Items, action) {
			t.Fatalf("activity %s: %+v %v", action, feed.Items, err)
		}
	}
	file, err := svc.UploadAttachment(ctx, business, "shop", "bug", opened.ID, "shot.png", "image/png", bytes.NewReader([]byte("png")))
	if err != nil || file.ObjectType != "bug" {
		t.Fatalf("attachment: %+v %v", file, err)
	}

	ledger, err := svc.ListBugs(ctx, guest, "shop", BugFilter{Search: "加粗", Ledger: true})
	if err != nil || ledger.Total != 1 || len(ledger.Items) != 1 || ledger.Items[0].LatestComment != comment.Body || ledger.Items[0].AttachmentCount != 1 || ledger.Items[0].Steps != opened.Steps || ledger.Items[0].Task != opened.Task {
		t.Fatalf("ledger: %+v %v", ledger, err)
	}
	if len(ledger.Items[0].ImageIDs) != 1 || ledger.Items[0].ImageIDs[0] != file.ID.String() {
		t.Fatal("missing preview")
	}
	if _, err := svc.UploadAttachment(ctx, business, "shop", "bug", opened.ID, "note.txt", "text/plain", strings.NewReader("abc")); err != nil {
		t.Fatal(err)
	}
	images, err := svc.ListBugs(ctx, guest, "shop", BugFilter{HasImage: true, Ledger: true})
	if err != nil || images.Total != 1 || images.Items[0].AttachmentCount != 2 || len(images.Items[0].ImageIDs) != 1 {
		t.Fatalf("image filter: %+v %v", images, err)
	}
	if err := svc.DeleteAttachment(ctx, business, "shop", file.ID); err != nil {
		t.Fatal(err)
	}
	images, err = svc.ListBugs(ctx, guest, "shop", BugFilter{HasImage: true})
	if err != nil || images.Total != 0 {
		t.Fatalf("deleted image: %+v %v", images, err)
	}
	if _, err := svc.ListBugs(ctx, admin, "shop", BugFilter{Assignee: "me", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	mine, err := svc.ListBugs(ctx, business, "shop", BugFilter{Reporter: "me"})
	if err != nil || mine.Total < 1 {
		t.Fatalf("reported by me: %+v %v", mine, err)
	}
	open, err := svc.ListBugs(ctx, admin, "shop", BugFilter{Open: true, Severity: "1"})
	if err != nil || open.Total != 1 || open.Items[0].Code != opened.Code {
		t.Fatalf("open severe: %+v %v", open, err)
	}
	filtered, err := svc.ListBugs(ctx, admin, "shop", BugFilter{Version: "v1.0", Requirement: "REQ-001", Kind: "code", Priority: "1"})
	if err != nil || filtered.Total != 1 || filtered.Items[0].Code != opened.Code {
		t.Fatalf("version requirement kind priority: %+v %v", filtered, err)
	}
	csv, err := svc.ExportBugs(ctx, admin, "shop", BugFilter{Search: "收银台"})
	if err != nil || !strings.Contains(csv, opened.Code) || !strings.HasPrefix(csv, "code,title,") {
		t.Fatalf("csv: %s %v", csv, err)
	}

	left, err := svc.ReportBug(ctx, dev, "shop", BugInput{Title: "批量甲"})
	if err != nil {
		t.Fatal(err)
	}
	right, err := svc.ReportBug(ctx, dev, "shop", BugInput{Title: "批量乙"})
	if err != nil {
		t.Fatal(err)
	}
	pageFilter := BugFilter{Search: "批量", Sort: "number", Order: "asc", Limit: 1, Offset: 1}
	second, err := svc.ListBugs(ctx, dev, "shop", pageFilter)
	if err != nil || second.Total != 2 || len(second.Items) != 1 || second.Items[0].Code != right.Code {
		t.Fatalf("second page: %+v %v", second, err)
	}
	exported, err := svc.ExportBugs(ctx, dev, "shop", pageFilter)
	if err != nil || !strings.Contains(exported, left.Code) || !strings.Contains(exported, right.Code) {
		t.Fatalf("unpaged export: %s %v", exported, err)
	}
	if _, err := svc.AssignBugs(ctx, dev, "shop", []BugChange{{Code: left.Code, RowVersion: left.RowVersion}, {Code: right.Code, RowVersion: 99}}, &devUser.ID, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("batch: %v", err)
	}
	fresh, err := svc.GetBug(ctx, dev, "shop", left.Code)
	if err != nil || fresh.AssigneeID != "" {
		t.Fatalf("batch rolled back: %+v %v", fresh, err)
	}
	if _, err := svc.AssignBugs(ctx, dev, "shop", []BugChange{{Code: left.Code, RowVersion: left.RowVersion}, {Code: right.Code, RowVersion: right.RowVersion}}, &testerUser.ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResolveBugs(ctx, tester, "shop", []BugChange{{Code: left.Code, RowVersion: left.RowVersion + 1}, {Code: right.Code, RowVersion: right.RowVersion + 1}}, BugResolution{Resolution: "external"}); err != nil {
		t.Fatal(err)
	}
}

func TestSevereBugsBlockTestingAndRelease(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货"}); err != nil {
		t.Fatal(err)
	}
	voterUser := mustUser(t, svc, admin, "lee@example.com", "李四", "business")
	voter := Human(voterUser.ID, SourceWeb)
	configs, err := svc.ListPhaseConfigs(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range configs {
		if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", cfg.Phase, cfg.PassRule, cfg.Criteria, []uuid.UUID{voterUser.ID}); err != nil {
			t.Fatal(err)
		}
	}
	severe, err := svc.ReportBug(ctx, admin, "shop", BugInput{Title: "算错钱", Severity: 1, Requirement: "REQ-001"})
	if err != nil {
		t.Fatal(err)
	}
	mild, err := svc.ReportBug(ctx, admin, "shop", BugInput{Title: "文案", Severity: 3, Requirement: "REQ-001"})
	if err != nil {
		t.Fatal(err)
	}
	removed, err := svc.ReportBug(ctx, admin, "shop", BugInput{Title: "误报", Severity: 1, Requirement: "REQ-001"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetBugDeleted(ctx, admin, "shop", removed.Code, removed.RowVersion, true); err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"requirement", "prototype", "design", "development"} {
		passPhase(t, svc, admin, voter, "REQ-001", phase)
	}
	if _, err := svc.StartPhase(ctx, admin, "shop", "REQ-001", "testing", PhaseChange{}); err != nil {
		t.Fatal(err)
	}
	_, err = svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "testing", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: "REQ-001"}},
	})
	if !isCode(err, domain.CodeOpenSevereBugs) || !strings.Contains(err.Error(), severe.Code) || strings.Contains(err.Error(), removed.Code) {
		t.Fatalf("testing gate: %v", err)
	}
	resolved, err := svc.ResolveBug(ctx, admin, "shop", severe.Code, BugResolution{Resolution: "fixed"}, severe.RowVersion)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "testing", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: "REQ-001"}},
	})
	if !isCode(err, domain.CodeOpenSevereBugs) {
		t.Fatalf("resolved severe bug still blocks: %v", err)
	}
	if _, err := svc.CloseBug(ctx, admin, "shop", severe.Code, resolved.RowVersion); err != nil {
		t.Fatal(err)
	}
	review, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "testing", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: "REQ-001"}},
	})
	if err != nil {
		t.Fatalf("severity 3 does not block: %v", err)
	}
	if len(review.Items) != 1 || len(review.Items[0].ResolvedBugs) != 0 {
		t.Fatalf("an active bug is not a reminder: %+v", review.Items)
	}
	if _, err := svc.ResolveBug(ctx, admin, "shop", mild.Code, BugResolution{Resolution: "fixed"}, mild.RowVersion); err != nil {
		t.Fatal(err)
	}
	reminded, err := svc.GetReview(ctx, admin, "shop", review.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(reminded.Items) != 1 || len(reminded.Items[0].ResolvedBugs) != 1 || reminded.Items[0].ResolvedBugs[0] != mild.Code {
		t.Fatalf("resolved bug reminder %+v", reminded.Items)
	}
	listed, err := svc.ListReviews(ctx, admin, "shop", ReviewFilter{})
	if err != nil {
		t.Fatal(err)
	}
	sawRequirement := false
	for _, item := range listed.Items {
		if item.Phase != "requirement" {
			continue
		}
		sawRequirement = true
		if len(item.Items) == 0 || len(item.Items[0].ResolvedBugs) != 0 {
			t.Fatalf("requirement review has no reminder: %+v", item.Items)
		}
	}
	if !sawRequirement {
		t.Fatal("missing requirement review")
	}
	votePass(t, svc, voter, review)
	if _, err := svc.StartPhase(ctx, admin, "shop", "REQ-001", "release", PhaseChange{}); err != nil {
		t.Fatal(err)
	}
	releaseBug, err := svc.ReportBug(ctx, admin, "shop", BugInput{Title: "上线阻断", Severity: 2, Requirement: "REQ-001"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "release", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: "REQ-001"}},
	})
	if !isCode(err, domain.CodeOpenSevereBugs) || !strings.Contains(err.Error(), releaseBug.Code) {
		t.Fatalf("release gate: %v", err)
	}
	releaseResolved, err := svc.ResolveBug(ctx, admin, "shop", releaseBug.Code, BugResolution{Resolution: "fixed"}, releaseBug.RowVersion)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CloseBug(ctx, admin, "shop", releaseBug.Code, releaseResolved.RowVersion); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "对账", Join: "change", Reason: "对账不在这次验收里"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReportBug(ctx, admin, "shop", BugInput{Title: "别的需求", Severity: 1, Requirement: "REQ-002"}); err != nil {
		t.Fatal(err)
	}
	release, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "release", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: "REQ-001"}},
	})
	if err != nil {
		t.Fatalf("uncovered bug blocks release: %v", err)
	}
	if len(release.Items) != 1 || len(release.Items[0].ResolvedBugs) != 1 || release.Items[0].ResolvedBugs[0] != mild.Code {
		t.Fatalf("release reminder %+v", release.Items)
	}
	votePass(t, svc, voter, release)
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "还在池里", Pool: true}); err != nil {
		t.Fatal(err)
	}
	page, err := svc.MasterPage(ctx, admin, "shop", "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range page.Requirements.Delivered {
		if item.Code == "REQ-002" || item.Code == "REQ-003" {
			t.Fatalf("only a passed release belongs in delivered: %+v", page.Requirements.Delivered)
		}
		if item.Code == "REQ-001" {
			found = item.Name == "退货" && item.Version == "v1.0"
		}
	}
	if !found {
		t.Fatalf("delivered %+v", page.Requirements.Delivered)
	}
}

func TestBugNumbersDoNotCollide(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	const n = 8
	var wg sync.WaitGroup
	codes := make(chan string, n)
	errs := make(chan error, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			bug, err := svc.ReportBug(ctx, admin, "shop", BugInput{Title: "并发"})
			if err != nil {
				errs <- err
				return
			}
			codes <- bug.Code
		}()
	}
	wg.Wait()
	close(codes)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for code := range codes {
		if seen[code] {
			t.Fatalf("duplicate %s", code)
		}
		seen[code] = true
	}
	if len(seen) != n {
		t.Fatalf("codes %v", seen)
	}
}

func mustUser(t *testing.T, svc *Service, admin Actor, email, name, role string) User {
	t.Helper()
	user, err := svc.CreateUser(ctxBackground(), admin, email, name, otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctxBackground(), admin, "shop", email, role); err != nil {
		t.Fatal(err)
	}
	return user
}

func ctxBackground() context.Context { return context.Background() }

func passPhase(t *testing.T, svc *Service, asker, voter Actor, code, phase string) {
	t.Helper()
	ctx := context.Background()
	if phase != "requirement" {
		if _, err := svc.StartPhase(ctx, asker, "shop", code, phase, PhaseChange{}); err != nil {
			t.Fatalf("start %s: %v", phase, err)
		}
	}
	review, err := svc.RequestReview(ctx, asker, "shop", ReviewRequest{
		Version: "v1.0", Phase: phase, SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: code}},
	})
	if err != nil {
		t.Fatalf("review %s: %v", phase, err)
	}
	votePass(t, svc, voter, review)
}

func votePass(t *testing.T, svc *Service, voter Actor, review Review) {
	t.Helper()
	checks := make([]Check, len(review.Criteria))
	for i, text := range review.Criteria {
		checks[i] = Check{Text: text, Result: "pass"}
	}
	if _, err := svc.Vote(context.Background(), voter, "shop", review.ID, VoteInput{Conclusion: "pass", Checks: checks}); err != nil {
		t.Fatalf("vote: %v", err)
	}
}

func hasAction(items []Activity, action string) bool {
	for _, item := range items {
		if item.Action == action {
			return true
		}
	}
	return false
}

func TestBugCreatedAndStatusOrder(t *testing.T) {
	svc := newTestService(t)
	ctx := t.Context()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"最新", "已解决", "激活甲", "已关闭", "激活乙"} {
		if _, err := svc.ReportBug(ctx, admin, "shop", BugInput{Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	for _, code := range []string{"BUG-2", "BUG-4"} {
		if _, err := svc.ResolveBug(ctx, admin, "shop", code, BugResolution{Resolution: "fixed"}, 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.CloseBug(ctx, admin, "shop", "BUG-4", 2); err != nil {
		t.Fatal(err)
	}
	// Historical imports may have higher numbers but identical, earlier timestamps.
	if _, err := svc.pool.Exec(ctx, `UPDATE bug SET created_at = '2024-01-01T10:00:00Z' WHERE number > 1`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		filter BugFilter
		want   string
	}{
		{BugFilter{}, "BUG-1 BUG-5 BUG-4 BUG-3 BUG-2"},
		{BugFilter{Sort: "created", Order: "asc"}, "BUG-2 BUG-3 BUG-4 BUG-5 BUG-1"},
		{BugFilter{Sort: "status", Order: "asc"}, "BUG-1 BUG-5 BUG-3 BUG-2 BUG-4"},
		{BugFilter{Sort: "status", Order: "desc"}, "BUG-4 BUG-2 BUG-1 BUG-5 BUG-3"},
		{BugFilter{Sort: "status", Order: "asc", Open: true, Offset: 2, Limit: 2}, "BUG-3 BUG-2"},
	} {
		page, err := svc.ListBugs(ctx, admin, "shop", tc.filter)
		if err != nil {
			t.Fatal(err)
		}
		var codes []string
		for _, bug := range page.Items {
			codes = append(codes, bug.Code)
		}
		if got := strings.Join(codes, " "); got != tc.want {
			t.Errorf("%+v: got %q, want %q", tc.filter, got, tc.want)
		}
	}
}

func TestBugPageOrderingAndScope(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	for _, project := range []string{"shop", "other"} {
		if _, err := svc.CreateProject(ctx, admin, project, project); err != nil {
			t.Fatal(err)
		}
		for _, title := range []string{"a%_", "B%_", "abc"} {
			if _, err := svc.ReportBug(ctx, admin, project, BugInput{Title: title, Priority: 2, Severity: 3, UserID: &admin.UserID}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, test := range []struct {
		filter BugFilter
		total  int
		code   string
	}{
		{BugFilter{Search: "%_", Sort: "priority", Order: "asc", Limit: 1, Offset: 1}, 2, "BUG-2"},
		{BugFilter{Search: "b%_", Reporter: "me", Assignee: "me"}, 1, "BUG-2"},
		{BugFilter{Search: "%_", Sort: "severity", Limit: 1}, 2, "BUG-2"},
		{BugFilter{Sort: "updated", Limit: 1, Offset: 8}, 3, ""},
		{BugFilter{Reporter: admin.UserID.String(), Assignee: admin.UserID.String(), Status: "active", Limit: 1}, 3, "BUG-3"},
		{BugFilter{Status: "closed", Open: true}, 0, ""},
	} {
		got, err := svc.ListBugs(ctx, admin, "shop", test.filter)
		if err != nil || got.Total != test.total || (test.code == "" && len(got.Items) != 0) || (test.code != "" && (len(got.Items) != 1 || got.Items[0].Code != test.code)) {
			t.Fatalf("%+v: %+v %v", test.filter, got, err)
		}
	}
}
