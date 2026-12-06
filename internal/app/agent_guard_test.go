package app

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

// An agent who is refused must leave votes, phases, tasks and members as they were.
func TestAgentRefusalsLeaveTheRowsUnchanged(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	approver, err := svc.CreateUser(ctx, admin, "lee@example.com", "李四", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "lee@example.com", "business"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", "requirement", "all", []string{"可检验"}, []uuid.UUID{approver.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货"}); err != nil {
		t.Fatal(err)
	}
	task, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", TaskInput{Phase: "requirement", Name: "写标准"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ClaimTask(ctx, admin, "shop", task.Ref); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CompleteTask(ctx, admin, "shop", task.Ref, "写完了"); err != nil {
		t.Fatal(err)
	}
	// The second requirement is registered before the review passes. After the
	// requirement gate has passed, a new requirement needs an explicit join.
	second, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "换货"})
	if err != nil {
		t.Fatal(err)
	}
	extra, err := svc.CreateRequirementTask(ctx, admin, "shop", second.Code, TaskInput{Phase: "requirement", Name: "另一个"})
	if err != nil {
		t.Fatal(err)
	}
	review, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: "REQ-001", Links: []string{"https://example.com/req"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Vote(ctx, Human(approver.ID, SourceWeb), "shop", review.ID, VoteInput{
		Conclusion: "pass", Checks: []Check{{Text: "可检验", Result: "pass"}},
	}); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "Claude", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	agent := Agent(created.Agent.ID, admin.UserID, SourceMCP)

	before := projectRows(t, svc, admin, review.ID)
	if len(before.ballots) == 0 || len(before.tasks) == 0 || len(before.members) == 0 || len(before.phases) == 0 {
		t.Fatalf("empty snapshot %+v", before)
	}
	if _, err := svc.Vote(ctx, agent, "shop", review.ID, VoteInput{Conclusion: "reject", Comment: "不行"}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("vote: %v", err)
	}
	if got := projectRows(t, svc, admin, review.ID); got != before {
		t.Fatalf("vote changed rows\n before %+v\n after %+v", before, got)
	}
	if _, err := svc.SkipPhase(ctx, agent, "shop", second.Code, "prototype", PhaseChange{Reason: "不做"}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("skip: %v", err)
	}
	if got := projectRows(t, svc, admin, review.ID); got != before {
		t.Fatalf("skip changed rows\n before %+v\n after %+v", before, got)
	}
	if _, err := svc.CancelTask(ctx, agent, "shop", extra.Ref, extra.RowVersion, "取消"); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("cancel: %v", err)
	}
	if got := projectRows(t, svc, admin, review.ID); got != before {
		t.Fatalf("cancel changed rows\n before %+v\n after %+v", before, got)
	}
	if _, err := svc.AddMember(ctx, agent, "shop", "lee@example.com", "developer"); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("member: %v", err)
	}
	if got := projectRows(t, svc, admin, review.ID); got != before {
		t.Fatalf("member changed rows\n before %+v\n after %+v", before, got)
	}
}

type rowPicture struct {
	phases  string
	tasks   string
	members string
	ballots string
}

func projectRows(t *testing.T, svc *Service, who Actor, reviewID uuid.UUID) rowPicture {
	t.Helper()
	ctx := context.Background()
	var phases []string
	for _, code := range []string{"REQ-001", "REQ-002"} {
		req, err := svc.GetRequirement(ctx, who, "shop", code)
		if err != nil {
			t.Fatal(err)
		}
		for _, phase := range req.Phases {
			phases = append(phases, fmt.Sprintf("%s %s %s %d", code, phase.Phase, phase.Status, phase.RowVersion))
		}
	}
	tasks, err := svc.ListTasks(ctx, who, "shop", TaskFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	taskRows := make([]string, 0, len(tasks.Items))
	for _, task := range tasks.Items {
		taskRows = append(taskRows, fmt.Sprintf("%s %s %d", task.Ref, task.Status, task.RowVersion))
	}
	slices.Sort(taskRows)
	members, err := svc.ListMembers(ctx, who, "shop")
	if err != nil {
		t.Fatal(err)
	}
	memberRows := make([]string, 0, len(members.Items))
	for _, member := range members.Items {
		memberRows = append(memberRows, fmt.Sprintf("%s %s %s %s %s", member.ID, member.Kind, member.Role, member.Status, member.Email))
	}
	review, err := svc.GetReview(ctx, who, "shop", reviewID)
	if err != nil {
		t.Fatal(err)
	}
	ballots := make([]string, 0, len(review.Approvers))
	for _, ballot := range review.Approvers {
		ballots = append(ballots, fmt.Sprintf("%s %s %s", ballot.UserID, ballot.Conclusion, ballot.Comment))
	}
	return rowPicture{
		phases:  fmt.Sprint(phases),
		tasks:   fmt.Sprint(taskRows),
		members: fmt.Sprint(memberRows),
		ballots: fmt.Sprint(ballots),
	}
}
