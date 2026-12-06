package app

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

const gateText = "可检验"

func TestReviewsWaitingForMe(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	me, err := svc.CreateUser(ctx, admin, "lee@example.com", "李四", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "lee@example.com", "business"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", "requirement", "all", []string{gateText}, []uuid.UUID{me.ID, admin.UserID}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "换货"}); err != nil {
		t.Fatal(err)
	}
	waiting, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement",
		Items: []ReviewRequestItem{{Requirement: "REQ-001", Links: []string{"https://example.com/one"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	voted, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement",
		Items: []ReviewRequestItem{{Requirement: "REQ-002", Links: []string{"https://example.com/two"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Vote(ctx, Human(me.ID, SourceWeb), "shop", voted.ID, VoteInput{
		Conclusion: "pass", Checks: []Check{{Text: gateText, Result: "pass"}},
	}); err != nil {
		t.Fatal(err)
	}
	third, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "对账"})
	if err != nil {
		t.Fatal(err)
	}
	version := phaseVersion(t, third, "requirement")
	skipped, err := svc.SkipPhase(ctx, admin, "shop", third.Code, "requirement", PhaseChange{RowVersion: &version, Reason: "先不做"})
	if err != nil {
		t.Fatal(err)
	}
	proto := phaseVersion(t, skipped, "prototype")
	if _, err := svc.StartPhase(ctx, admin, "shop", third.Code, "prototype", PhaseChange{RowVersion: &proto}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", "prototype", "all", []string{gateText}, []uuid.UUID{admin.UserID}); err != nil {
		t.Fatal(err)
	}
	others, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "prototype",
		Items: []ReviewRequestItem{{Requirement: third.Code, Links: []string{"https://example.com/three"}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	who := Human(me.ID, SourceWeb)
	mine, err := svc.ListReviews(ctx, who, "shop", ReviewFilter{Mine: true})
	if err != nil {
		t.Fatal(err)
	}
	if mine.Total != 1 || len(mine.Items) != 1 || mine.Items[0].ID != waiting.ID {
		t.Fatalf("mine = total %d ids %v, want %s", mine.Total, reviewIDs(mine.Items), waiting.ID)
	}
	all, err := svc.ListReviews(ctx, who, "shop", ReviewFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 3 || len(all.Items) != 3 || !hasReview(all.Items, waiting.ID) || !hasReview(all.Items, voted.ID) || !hasReview(all.Items, others.ID) {
		t.Fatalf("all = total %d ids %v", all.Total, reviewIDs(all.Items))
	}
}

func TestPendingReviewRecomputes(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)

	t.Run("removing the person who has not voted", func(t *testing.T) {
		gate := openGate(t, svc, admin, "shop-drop", "lee-drop@example.com", true, true)
		if _, err := svc.UpdatePhaseConfig(ctx, admin, gate.project, "requirement", "all", []string{gateText}, []uuid.UUID{admin.UserID}); err != nil {
			t.Fatal(err)
		}
		wantGate(t, svc, admin, gate, string(domain.OutcomePassed), string(domain.StatusPassed))
	})
	t.Run("changing the rule to any", func(t *testing.T) {
		gate := openGate(t, svc, admin, "shop-any", "lee-any@example.com", true, true)
		if _, err := svc.UpdatePhaseConfig(ctx, admin, gate.project, "requirement", "any", []string{gateText}, []uuid.UUID{admin.UserID, gate.other}); err != nil {
			t.Fatal(err)
		}
		wantGate(t, svc, admin, gate, string(domain.OutcomePassed), string(domain.StatusPassed))
	})
	t.Run("the person who has not voted becomes a guest", func(t *testing.T) {
		gate := openGate(t, svc, admin, "shop-guest", "lee-guest@example.com", true, true)
		if _, err := svc.UpdateMember(ctx, admin, gate.project, gate.member, "guest", "active"); err != nil {
			t.Fatal(err)
		}
		wantGate(t, svc, admin, gate, string(domain.OutcomePassed), string(domain.StatusPassed))
	})
	t.Run("disabling the account of the person who has not voted", func(t *testing.T) {
		gate := openGate(t, svc, admin, "shop-off", "lee-off@example.com", true, true)
		disabled := "disabled"
		if _, err := svc.UpdateUser(ctx, admin, gate.other, UserPatch{Status: &disabled}); err != nil {
			t.Fatal(err)
		}
		wantGate(t, svc, admin, gate, string(domain.OutcomePassed), string(domain.StatusPassed))
	})
	t.Run("removing the only approver", func(t *testing.T) {
		gate := openGate(t, svc, admin, "shop-none", "", false, false)
		if _, err := svc.UpdatePhaseConfig(ctx, admin, gate.project, "requirement", "all", []string{gateText}, nil); err != nil {
			t.Fatal(err)
		}
		wantGate(t, svc, admin, gate, string(domain.OutcomePending), string(domain.StatusPendingReview))
	})
}

type openedGate struct {
	project string
	code    string
	review  uuid.UUID
	other   uuid.UUID
	member  uuid.UUID
}

func openGate(t *testing.T, svc *Service, admin Actor, project, email string, second, vote bool) openedGate {
	t.Helper()
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, admin, project, "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, project, VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	approvers := []uuid.UUID{admin.UserID}
	var other, member uuid.UUID
	if second {
		person, err := svc.CreateUser(ctx, admin, email, "李四", otherPass, false)
		if err != nil {
			t.Fatal(err)
		}
		added, err := svc.AddMember(ctx, admin, project, email, "business")
		if err != nil {
			t.Fatal(err)
		}
		other, member = person.ID, added.ID
		approvers = append(approvers, person.ID)
	}
	if _, err := svc.UpdatePhaseConfig(ctx, admin, project, "requirement", "all", []string{gateText}, approvers); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, project, RequirementInput{Name: "退货"})
	if err != nil {
		t.Fatal(err)
	}
	review, err := svc.RequestReview(ctx, admin, project, ReviewRequest{
		Version: "v1.0", Phase: "requirement",
		Items: []ReviewRequestItem{{Requirement: req.Code, Links: []string{"https://example.com/req"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if vote {
		if _, err := svc.Vote(ctx, admin, project, review.ID, VoteInput{
			Conclusion: "pass", Checks: []Check{{Text: gateText, Result: "pass"}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.GetReview(ctx, admin, project, review.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != string(domain.OutcomePending) {
		t.Fatalf("review started as %s", got.Status)
	}
	return openedGate{project: project, code: req.Code, review: review.ID, other: other, member: member}
}

func wantGate(t *testing.T, svc *Service, admin Actor, gate openedGate, reviewStatus, phaseStatus string) {
	t.Helper()
	ctx := context.Background()
	review, err := svc.GetReview(ctx, admin, gate.project, gate.review)
	if err != nil {
		t.Fatal(err)
	}
	if review.Status != reviewStatus {
		t.Fatalf("review %s, want %s", review.Status, reviewStatus)
	}
	req, err := svc.GetRequirement(ctx, admin, gate.project, gate.code)
	if err != nil {
		t.Fatal(err)
	}
	if got := phaseStatusOf(req, "requirement"); got != phaseStatus {
		t.Fatalf("phase %s, want %s", got, phaseStatus)
	}
}

func phaseVersion(t *testing.T, req Requirement, phase string) int {
	t.Helper()
	for _, item := range req.Phases {
		if item.Phase == phase {
			return item.RowVersion
		}
	}
	t.Fatalf("missing phase %s", phase)
	return 0
}

func phaseStatusOf(req Requirement, phase string) string {
	for _, item := range req.Phases {
		if item.Phase == phase {
			return item.Status
		}
	}
	return ""
}

func reviewIDs(items []Review) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		out = append(out, item.ID)
	}
	return out
}

func hasReview(items []Review, id uuid.UUID) bool {
	for _, item := range items {
		if item.ID == id {
			return true
		}
	}
	return false
}
