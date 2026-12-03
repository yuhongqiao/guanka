package app

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

func TestRejectionNeighborsAndMissingAcceptance(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	lee, err := svc.CreateUser(ctx, admin, "lee@example.com", "李四", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "lee@example.com", "business"); err != nil {
		t.Fatal(err)
	}
	voter := Human(lee.ID, SourceWeb)
	configs, err := svc.ListPhaseConfigs(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range configs {
		if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", cfg.Phase, cfg.PassRule, cfg.Criteria, []uuid.UUID{lee.ID}); err != nil {
			t.Fatal(err)
		}
	}
	acceptance := "能结账"
	withLines, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "结账", Version: "v1.0", Acceptance: &acceptance})
	if err != nil {
		t.Fatal(err)
	}
	bare, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货", Version: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}

	first, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: withLines.Code}, {Requirement: bare.Code}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.CurrentDocs) != len(domain.DocKinds()) {
		t.Fatalf("current docs %+v", first.CurrentDocs)
	}
	for i, kind := range domain.DocKinds() {
		if first.CurrentDocs[i].Kind != kind || first.CurrentDocs[i].Version != 0 {
			t.Fatalf("current docs %+v", first.CurrentDocs)
		}
	}
	if reviewItem(t, first, withLines.Code).NoAcceptance || !reviewItem(t, first, bare.Code).NoAcceptance {
		t.Fatalf("items %+v", first.Items)
	}
	if first.Previous != nil || first.Next != nil {
		t.Fatalf("neighbors %+v %+v", first.Previous, first.Next)
	}
	before := mustBoard(t, svc, admin)
	if row := boardRow(t, before, withLines.Code); row.NoAcceptance || row.Rejection != nil {
		t.Fatalf("with lines %+v", row)
	}
	if row := boardRow(t, before, bare.Code); !row.NoAcceptance || row.Rejection != nil {
		t.Fatalf("bare %+v", row)
	}

	_, err = svc.Vote(ctx, voter, "shop", first.ID, VoteInput{Conclusion: "reject", Checks: judged(first, "fail")})
	var rejected *domain.Violation
	if !errors.As(err, &rejected) || rejected.Code != domain.CodeReasonRequired || len(rejected.Details) != 1 || rejected.Details[0].Location != "body.comment" {
		t.Fatalf("blank rejection: %v", err)
	}
	_, err = svc.Vote(ctx, voter, "shop", first.ID, VoteInput{Conclusion: "reject", Comment: "  ", Checks: judged(first, "fail")})
	if !isCode(err, domain.CodeReasonRequired) {
		t.Fatalf("spaces: %v", err)
	}
	concluded, err := svc.Vote(ctx, voter, "shop", first.ID, VoteInput{Conclusion: "reject", Comment: "验收标准写不清", Checks: judged(first, "fail")})
	if err != nil {
		t.Fatal(err)
	}
	if concluded.Status != string(domain.OutcomeRejected) || len(concluded.CurrentDocs) != 0 {
		t.Fatalf("concluded %+v docs %d", concluded.Status, len(concluded.CurrentDocs))
	}

	after := mustBoard(t, svc, admin)
	for _, code := range []string{withLines.Code, bare.Code} {
		row := boardRow(t, after, code)
		if row.Rejection == nil || row.Rejection.ReviewID != first.ID || row.Rejection.Phase != "requirement" {
			t.Fatalf("%s rejection %+v", code, row.Rejection)
		}
		if !datePattern.MatchString(row.Rejection.Date) {
			t.Fatalf("%s date %q", code, row.Rejection.Date)
		}
		if len(row.Rejection.Comments) != 1 || row.Rejection.Comments[0] != "李四：验收标准写不清" {
			t.Fatalf("%s comments %+v", code, row.Rejection.Comments)
		}
	}

	again, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "改完再审",
		Items: []ReviewRequestItem{{Requirement: withLines.Code}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if again.Previous == nil || again.Previous.ID != first.ID || again.Previous.Status != string(domain.OutcomeRejected) || again.Next != nil {
		t.Fatalf("again neighbors %+v %+v", again.Previous, again.Next)
	}
	reloaded, err := svc.GetReview(ctx, admin, "shop", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Next == nil || reloaded.Next.ID != again.ID || reloaded.Next.Status != string(domain.OutcomePending) || reloaded.Previous != nil {
		t.Fatalf("first neighbors %+v %+v", reloaded.Previous, reloaded.Next)
	}
	listed, err := svc.ListReviews(ctx, admin, "shop", ReviewFilter{})
	if err != nil {
		t.Fatal(err)
	}
	sawAgain := false
	for _, item := range listed.Items {
		if item.Previous != nil || item.Next != nil || item.CurrentDocs == nil || len(item.CurrentDocs) != 0 {
			t.Fatalf("list computed links id=%s prev=%v next=%v docs=%v", item.ID, item.Previous, item.Next, item.CurrentDocs)
		}
		if item.ID == again.ID {
			sawAgain = true
			if item.Status != string(domain.OutcomePending) || len(item.Items) == 0 {
				t.Fatalf("list dropped the rest %+v", item)
			}
		}
	}
	if !sawAgain {
		t.Fatal("the open review is missing from the list")
	}
	detail, err := svc.GetReview(ctx, admin, "shop", again.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Previous == nil || detail.Previous.ID != first.ID || len(detail.CurrentDocs) != len(domain.DocKinds()) {
		t.Fatalf("detail links prev=%+v docs=%+v", detail.Previous, detail.CurrentDocs)
	}
	hidden := mustBoard(t, svc, admin)
	if row := boardRow(t, hidden, withLines.Code); row.Rejection != nil {
		t.Fatalf("re-requested still shows %+v", row.Rejection)
	}
	if row := boardRow(t, hidden, bare.Code); row.Rejection == nil || row.Rejection.ReviewID != first.ID {
		t.Fatalf("bare lost the rejection %+v", row.Rejection)
	}

	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v2.0", Scope: "下一版"}); err != nil {
		t.Fatal(err)
	}
	other, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "会员", Version: "v2.0"})
	if err != nil {
		t.Fatal(err)
	}
	otherReview, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v2.0", Phase: "requirement", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: other.Code}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if otherReview.Previous != nil || otherReview.Next != nil {
		t.Fatalf("other version %+v %+v", otherReview.Previous, otherReview.Next)
	}
	apart, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "库存", Version: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}
	apartReview, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: apart.Code}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if apartReview.Previous != nil || apartReview.Next != nil {
		t.Fatalf("no overlap %+v %+v", apartReview.Previous, apartReview.Next)
	}
	still, err := svc.GetReview(ctx, admin, "shop", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if still.Next == nil || still.Next.ID != again.ID {
		t.Fatalf("unrelated reviews changed next %+v", still.Next)
	}

	if _, err := svc.WithdrawReview(ctx, admin, "shop", again.ID); err != nil {
		t.Fatal(err)
	}
	withdrawn, err := svc.GetReview(ctx, admin, "shop", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if withdrawn.Next != nil || withdrawn.Previous != nil {
		t.Fatalf("withdrawn neighbor %+v %+v", withdrawn.Previous, withdrawn.Next)
	}
	back := mustBoard(t, svc, admin)
	if row := boardRow(t, back, withLines.Code); row.Rejection == nil || row.Rejection.ReviewID != first.ID {
		t.Fatalf("withdrawn review hid the rejection %+v", row.Rejection)
	}

	phaseWalk(t, svc, admin, voter)
	conditional, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "交班", Version: "v1.0", Acceptance: &acceptance})
	if err != nil {
		t.Fatal(err)
	}
	opened, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: conditional.Code}},
	})
	if err != nil {
		t.Fatal(err)
	}
	passed, err := svc.Vote(ctx, voter, "shop", opened.ID, VoteInput{
		Conclusion: "conditional", Issues: "小票抬头以后再改", Deadline: "2099-01-01", Checks: judged(opened, "pass"),
	})
	if err != nil || passed.Status != string(domain.OutcomeConditional) {
		t.Fatalf("conditional comment is optional: %v %+v", err, passed.Status)
	}
}

func TestGuestAgentCannotRegisterARequirement(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "访客助手", Kind: "claude", Role: "guest"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.RegisterRequirement(ctx, Agent(created.Agent.ID, admin.UserID, SourceMCP), "shop", RequirementInput{Name: "不该登记"})
	if !isCode(err, domain.CodeForbidden) {
		t.Fatalf("guest agent register: %v", err)
	}
}

func phaseWalk(t *testing.T, svc *Service, admin, voter Actor) {
	t.Helper()
	ctx := context.Background()
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "对账", Version: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}
	var design Review
	for _, phase := range []string{"requirement", "prototype", "design", "development", "testing"} {
		if phase != "requirement" {
			if _, err := svc.StartPhase(ctx, admin, "shop", req.Code, phase, PhaseChange{}); err != nil {
				t.Fatal(err)
			}
		}
		opened, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
			Version: "v1.0", Phase: phase, SelfCheck: "已自查",
			Items: []ReviewRequestItem{{Requirement: req.Code}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if opened.Previous != nil || opened.Next != nil {
			t.Fatalf("%s neighbors %+v %+v", phase, opened.Previous, opened.Next)
		}
		wantMissing := phase == "requirement" || phase == "testing"
		if reviewItem(t, opened, req.Code).NoAcceptance != wantMissing {
			t.Fatalf("%s noAcceptance %v", phase, reviewItem(t, opened, req.Code).NoAcceptance)
		}
		if phase == "design" {
			design = opened
		}
		if phase == "testing" {
			if len(opened.CurrentDocs) != len(domain.DocKinds()) {
				t.Fatalf("testing current docs %+v", opened.CurrentDocs)
			}
			return
		}
		if _, err := svc.Vote(ctx, voter, "shop", opened.ID, VoteInput{Conclusion: "pass", Checks: judged(opened, "pass")}); err != nil {
			t.Fatal(err)
		}
	}
	if design.ID == uuid.Nil {
		t.Fatal("design review missing")
	}
}

func judged(review Review, result string) []Check {
	checks := make([]Check, len(review.Criteria))
	for i, text := range review.Criteria {
		checks[i] = Check{Text: text, Result: result}
	}
	return checks
}

func mustBoard(t *testing.T, svc *Service, actor Actor) Board {
	t.Helper()
	board, err := svc.Board(context.Background(), actor, "shop", "v1.0", false)
	if err != nil {
		t.Fatal(err)
	}
	return board
}

func boardRow(t *testing.T, board Board, code string) BoardRow {
	t.Helper()
	for _, row := range board.Requirements {
		if row.Code == code {
			return row
		}
	}
	t.Fatalf("board missing %s", code)
	return BoardRow{}
}

func reviewItem(t *testing.T, review Review, code string) ReviewItem {
	t.Helper()
	for _, item := range review.Items {
		if item.Requirement == code {
			return item
		}
	}
	t.Fatalf("review missing %s", code)
	return ReviewItem{}
}

var datePattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
