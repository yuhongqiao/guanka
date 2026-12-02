package app

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

func TestTestingGateRemindsAndSnapshotsTheFacts(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.1", Scope: "下一版"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货", Version: "v1.0"}); err != nil {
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
	passPhase(t, svc, admin, voter, "REQ-001", "requirement")
	req, err := svc.GetRequirement(ctx, admin, "shop", "REQ-001")
	if err != nil {
		t.Fatal(err)
	}
	version := 0
	for _, phase := range req.Phases {
		if phase.Phase == "prototype" {
			version = phase.RowVersion
		}
	}
	if _, err := svc.SkipPhase(ctx, admin, "shop", "REQ-001", "prototype", PhaseChange{RowVersion: &version, Reason: "先不做界面"}); err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"design", "development"} {
		passPhase(t, svc, admin, voter, "REQ-001", phase)
	}
	if _, err := svc.StartPhase(ctx, admin, "shop", "REQ-001", "testing", PhaseChange{}); err != nil {
		t.Fatal(err)
	}

	preview, err := svc.ListTestGaps(ctx, admin, "shop", "v1.0", []string{"REQ-001"})
	if err != nil || len(preview.Items) != 1 || preview.Items[0].Message != "REQ-001 没有用例" || preview.Items[0].Kind != domain.CoverageNone {
		t.Fatalf("preview none: %+v %v", preview, err)
	}
	first, err := requestTesting(t, svc, admin)
	if err != nil || len(first.TestGaps) != 1 || first.TestGaps[0].Message != "REQ-001 没有用例" {
		t.Fatalf("request with no cases: %+v %v", first.TestGaps, err)
	}
	if _, err := svc.WithdrawReview(ctx, admin, "shop", first.ID); err != nil {
		t.Fatal(err)
	}

	obsolete, err := svc.CreateCase(ctx, admin, "shop", CaseInput{
		Title: "废弃的", Requirement: "REQ-001", Steps: []CaseStep{{Action: "打开", Expected: "看到"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateCase(ctx, admin, "shop", obsolete.Code, CaseInput{
		Title: obsolete.Title, Requirement: "REQ-001", Status: "obsolete", Steps: obsolete.Steps, RowVersion: obsolete.RowVersion,
	}); err != nil {
		t.Fatal(err)
	}
	second, err := requestTesting(t, svc, admin)
	if err != nil || len(second.TestGaps) != 1 || second.TestGaps[0].Kind != domain.CoverageNone {
		t.Fatalf("obsolete case still counts as none: %+v %v", second.TestGaps, err)
	}
	if _, err := svc.WithdrawReview(ctx, admin, "shop", second.ID); err != nil {
		t.Fatal(err)
	}

	active, err := svc.CreateCase(ctx, admin, "shop", CaseInput{
		Title: "能退货", Requirement: "REQ-001", Steps: []CaseStep{{Action: "点退货", Expected: "出现表单"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	third, err := requestTesting(t, svc, admin)
	if err != nil || len(third.TestGaps) != 1 || third.TestGaps[0].Kind != domain.CoverageNotRun || third.TestGaps[0].Count != 1 ||
		third.TestGaps[0].Message != "REQ-001 有 1 条用例还没执行" {
		t.Fatalf("not run: %+v %v", third.TestGaps, err)
	}
	if _, err := svc.WithdrawReview(ctx, admin, "shop", third.ID); err != nil {
		t.Fatal(err)
	}

	other, err := svc.CreateRun(ctx, admin, "shop", RunInput{Name: "别的版本", Version: "v1.1", OwnerID: admin.UserID.String()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddCases(ctx, admin, "shop", other.Code, AddCasesInput{Cases: []string{active.Code}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RecordResults(ctx, admin, "shop", other.Code, []ResultInput{{Case: active.Code, Result: "pass"}}); err != nil {
		t.Fatal(err)
	}
	fourth, err := requestTesting(t, svc, admin)
	if err != nil || len(fourth.TestGaps) != 1 || fourth.TestGaps[0].Message != "REQ-001 有 1 条用例还没执行" {
		t.Fatalf("another version does not count: %+v %v", fourth.TestGaps, err)
	}
	if _, err := svc.WithdrawReview(ctx, admin, "shop", fourth.ID); err != nil {
		t.Fatal(err)
	}

	run, err := svc.CreateRun(ctx, admin, "shop", RunInput{Name: "第一轮", Version: "v1.0", OwnerID: admin.UserID.String()})
	if err != nil {
		t.Fatal(err)
	}
	added, err := svc.AddCases(ctx, admin, "shop", run.Code, AddCasesInput{Requirements: []string{"REQ-001"}})
	if err != nil || len(added.Cases) != 1 || added.Cases[0].Case != active.Code {
		t.Fatalf("add the requirement's cases: %+v %v", added.Cases, err)
	}
	if _, err := svc.RecordResults(ctx, admin, "shop", run.Code, []ResultInput{{Case: active.Code, Result: "pass"}}); err != nil {
		t.Fatal(err)
	}
	ready, err := requestTesting(t, svc, admin)
	if err != nil || len(ready.TestGaps) != 0 {
		t.Fatalf("executed cases stay quiet: %+v %v", ready.TestGaps, err)
	}
	checks := make([]Check, len(ready.Criteria))
	for i, text := range ready.Criteria {
		checks[i] = Check{Text: text, Result: "pass"}
	}
	if _, err := svc.Vote(ctx, voter, "shop", ready.ID, VoteInput{Conclusion: "pass", Comment: "可以过", Checks: checks}); err != nil {
		t.Fatal(err)
	}
	approved, err := svc.GetReview(ctx, admin, "shop", ready.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(approved.ApprovedTesting) != 1 || approved.ApprovedTesting[0].PassRate != 100 || approved.Testing[0].PassRate != 100 {
		t.Fatalf("snapshot at approval: approved %+v live %+v", approved.ApprovedTesting, approved.Testing)
	}
	if _, err := svc.RecordResults(ctx, admin, "shop", run.Code, []ResultInput{{Case: active.Code, Result: "fail", Actual: "金额不对"}}); err != nil {
		t.Fatal(err)
	}
	later, err := svc.GetReview(ctx, admin, "shop", ready.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(later.ApprovedTesting) != 1 || later.ApprovedTesting[0].PassRate != 100 || later.ApprovedTesting[0].Failed != 0 {
		t.Fatalf("approved facts changed: %+v", later.ApprovedTesting)
	}
	if len(later.Testing) != 1 || later.Testing[0].PassRate != 0 || later.Testing[0].Failed != 1 {
		t.Fatalf("live facts: %+v", later.Testing)
	}
	report, err := svc.ReviewReport(ctx, admin, "shop", ready.ID)
	if err != nil {
		t.Fatal(err)
	}
	html := string(report.Body)
	if !strings.Contains(html, "批准时的测试情况，和现在不同的已标出") ||
		!strings.Contains(html, "通过 1（现在 0 / now 0）") ||
		!strings.Contains(html, "失败 0（现在 1 / now 1）") ||
		!strings.Contains(html, "通过率 100%（现在 0% / now 0%）") ||
		!strings.Contains(html, "阻塞 0，跳过 0，未执行 0，通过率 100%") ||
		strings.Contains(html, "批准时 / When approved") || strings.Contains(html, "现在 / Now") ||
		strings.Contains(html, "通过率 0%") {
		t.Fatalf("report %s", html)
	}

	feed, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	skipped, ok := activityWhere(feed.Items, func(item Activity) bool { return item.Action == "phase.skipped" })
	if !ok || skipped.Label != "REQ-001" || skipped.Note == nil || skipped.Note.Phase != "prototype" || skipped.Note.Reason != "先不做界面" {
		t.Fatalf("skip %+v", skipped)
	}
	requested, ok := activityWhere(feed.Items, func(item Activity) bool {
		return item.Action == "review.requested" && item.Label == "v1.0 测试关验收"
	})
	if !ok || requested.Note == nil || requested.Note.Count == nil || *requested.Note.Count != 1 {
		t.Fatalf("request %+v", requested)
	}
	voted, ok := activityWhere(feed.Items, func(item Activity) bool {
		return item.Action == "review.voted" && item.Note != nil && item.Note.Comment == "可以过"
	})
	if !ok || voted.Note.Conclusion != "pass" || voted.Label != "v1.0 测试关验收" {
		t.Fatalf("vote %+v", voted)
	}
	if _, ok := activityWhere(feed.Items, func(item Activity) bool { return item.Action == "review.withdrawn" }); !ok {
		t.Fatal("missing withdraw")
	}
	concluded, ok := activityWhere(feed.Items, func(item Activity) bool {
		return item.Action == "review.concluded" && item.Label == "v1.0 测试关验收"
	})
	if !ok || concluded.Note == nil || concluded.Note.Status != "passed" {
		t.Fatalf("conclusion %+v", concluded)
	}
	if _, ok := activityWhere(feed.Items, func(item Activity) bool {
		return item.Action == "phase.passed" && item.Label == "REQ-001" && item.Note != nil && item.Note.Phase == ready.Phase
	}); !ok {
		t.Fatal("phase passed activity has no phase")
	}
}

func TestComparedTestingLinesMarkAMissingRequirement(t *testing.T) {
	lines := comparedTestingLines([]TestingFact{{
		Requirement: "REQ-009", Name: "退货", CaseCount: 2, PassRate: 50, OpenBugs: 1,
	}}, nil)
	if len(lines) != 1 {
		t.Fatalf("%v", lines)
	}
	line := lines[0]
	for _, piece := range []string{
		"用例 2（现在 — / now —）",
		"通过率 50%（现在 — / now —）",
		"未关闭缺陷 1（现在 — / now —）",
	} {
		if !strings.Contains(line, piece) {
			t.Fatalf("missing %s in %s", piece, line)
		}
	}
}

func requestTesting(t *testing.T, svc *Service, admin Actor) (Review, error) {
	t.Helper()
	return svc.RequestReview(context.Background(), admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "testing", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: "REQ-001"}},
	})
}

func activityWhere(items []Activity, match func(Activity) bool) (Activity, bool) {
	for _, item := range items {
		if match(item) {
			return item, true
		}
	}
	return Activity{}, false
}
