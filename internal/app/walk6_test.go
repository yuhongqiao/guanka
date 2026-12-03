package app

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

func TestReviewRejectsAPrototypeLinkAndListsTasks(t *testing.T) {
	svc := newTestService(t)
	svc.SetPrototype("https://preview.example", "preview-secret")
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
	devUser := mustUser(t, svc, admin, "dev@example.com", "开发", "developer")
	dev := Human(devUser.ID, SourceWeb)
	created, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "助手", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	agent := Agent(created.Agent.ID, admin.UserID, SourceMCP)
	first, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", TaskInput{Phase: "requirement", Name: "写标准", DoneWhen: "可检验"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ClaimTask(ctx, dev, "shop", first.Ref); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CompleteTask(ctx, dev, "shop", first.Ref, "标准已写"); err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", TaskInput{
		Phase: "requirement", Name: "补例子", DoneWhen: "有例子", AssigneeAgent: &created.Agent.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CompleteTask(ctx, agent, "shop", second.Ref, "例子已补"); err != nil {
		t.Fatal(err)
	}
	third, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", TaskInput{Phase: "requirement", Name: "不做了", DoneWhen: "取消"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CancelTask(ctx, admin, "shop", third.Ref, third.RowVersion, "不做"); err != nil {
		t.Fatal(err)
	}
	configs, err := svc.ListPhaseConfigs(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range configs {
		if cfg.Phase == "requirement" {
			if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", "requirement", "all", cfg.Criteria, []uuid.UUID{admin.UserID}); err != nil {
				t.Fatal(err)
			}
		}
	}
	_, err = svc.RequestReview(ctx, dev, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: "REQ-001", Links: []string{"", "https://preview.example/p/token/index.html"}}},
	})
	var invalid *ValidationError
	if !errors.As(err, &invalid) || len(invalid.Fields) != 1 || invalid.Fields[0].Location != "body.items[0].links[1]" || invalid.Fields[0].Message != prototypeLinkRefusal {
		t.Fatalf("preview link: %v", err)
	}
	_, err = cleanLinks([]string{"https://files.example/a"}, "", 3)
	if err != nil {
		t.Fatalf("unset prototype address rejected a link: %v", err)
	}
	review, err := svc.RequestReview(ctx, dev, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: "REQ-001", Links: []string{"https://files.example/spec"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Items) != 1 || len(review.Items[0].Tasks) != 3 {
		t.Fatalf("tasks: %+v", review.Items)
	}
	tasks := review.Items[0].Tasks
	if tasks[0].Ref != "REQ-001/T1" || tasks[0].Name != "写标准" || tasks[0].AssigneeKind != "human" || tasks[0].AssigneeName != "开发" || tasks[0].Status != string(domain.TaskStatusPendingReview) || tasks[0].DoneWhen != "可检验" || tasks[0].Evidence != "标准已写" {
		t.Fatalf("first task: %+v", tasks[0])
	}
	if tasks[1].Ref != "REQ-001/T2" || tasks[1].AssigneeKind != "agent" || tasks[1].AssigneeName != "助手" || tasks[1].AssigneeOwner != "ada" || tasks[1].Evidence != "例子已补" {
		t.Fatalf("agent task: %+v", tasks[1])
	}
	if tasks[2].Ref != "REQ-001/T3" || tasks[2].Status != string(domain.TaskStatusCancelled) {
		t.Fatalf("cancelled task: %+v", tasks[2])
	}
}

func TestRunCasesStayInNumberOrderAndNameTheExecutor(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货"}); err != nil {
		t.Fatal(err)
	}
	var tenth string
	var second string
	for i := 1; i <= 10; i++ {
		item, err := svc.CreateCase(ctx, admin, "shop", CaseInput{
			Title: "用例", Requirement: "REQ-001", Steps: []CaseStep{{Action: "打开", Expected: "看到"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if i == 2 {
			second = item.Code
		}
		if i == 10 {
			tenth = item.Code
		}
	}
	if second != "C-2" || tenth != "C-10" {
		t.Fatalf("codes %s %s", second, tenth)
	}
	run, err := svc.CreateRunWithCases(ctx, admin, "shop", RunInput{Name: "第一轮", Version: "v1.0"}, AddCasesInput{Cases: []string{tenth, second}})
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Cases) != 2 || run.Cases[0].Case != "C-2" || run.Cases[1].Case != "C-10" || run.Cases[0].ExecutedAt != "" {
		t.Fatalf("order: %+v", run.Cases)
	}
	saved, err := svc.RecordResults(ctx, admin, "shop", run.Code, []ResultInput{{Case: "C-10", Result: "pass"}})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Cases[0].Case != "C-2" || saved.Cases[1].Case != "C-10" || saved.Cases[1].ExecutorKind != "human" || saved.Cases[1].ExecutorName != "ada" || saved.Cases[1].ExecutedAt == "" || saved.Cases[0].ExecutorKind != "" {
		t.Fatalf("after save: %+v", saved.Cases)
	}
	created, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "助手", Kind: "claude", Role: "tester"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	agentRun, err := svc.RecordResults(ctx, Agent(created.Agent.ID, admin.UserID, SourceMCP), "shop", run.Code, []ResultInput{{Case: "C-2", Result: "fail", Actual: "打不开"}})
	if err != nil {
		t.Fatal(err)
	}
	if agentRun.Cases[0].Case != "C-2" || agentRun.Cases[0].ExecutorKind != "agent" || agentRun.Cases[0].ExecutorName != "助手" || agentRun.Cases[0].ExecutorOwner != "ada" {
		t.Fatalf("agent execution: %+v", agentRun.Cases[0])
	}
}

func TestClosedProjectDropsWritesAndBoardUsesTheLatestClosedVersion(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, admin, "empty", "空的"); err != nil {
		t.Fatal(err)
	}
	empty, err := svc.Board(ctx, admin, "empty", "", false)
	if err != nil || empty.Version != nil || len(empty.Environments) != 0 {
		t.Fatalf("empty board: %+v %v", empty.Version, err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v0.9"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateVersion(ctx, admin, "shop", "v0.9", VersionInput{Status: "closed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateVersion(ctx, admin, "shop", "v1.0", VersionInput{Status: "closed"}); err != nil {
		t.Fatal(err)
	}
	board, err := svc.Board(ctx, admin, "shop", "", false)
	if err != nil || board.Version == nil || board.Version.Code != "v1.0" {
		t.Fatalf("closed board: %+v %v", board.Version, err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货", Version: "v1.0"}); err == nil {
		t.Fatal("a closed version accepted a requirement")
	}
	if _, err := svc.UpdateVersion(ctx, admin, "shop", "v1.0", VersionInput{Status: "open"}); err != nil {
		t.Fatal(err)
	}
	opened, err := svc.ReportBug(ctx, admin, "shop", BugInput{Title: "打不开", Severity: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "助手", Kind: "claude", Role: "developer"}, "http://localhost:3000"); err != nil {
		t.Fatal(err)
	}
	paused, err := svc.PatchProject(ctx, admin, "shop", ProjectPatch{Status: strPtr(domain.ProjectPaused)})
	if err != nil || len(paused.AllowedActions) != 1 || paused.AllowedActions[0] != "status" {
		t.Fatalf("paused project: %+v %v", paused.AllowedActions, err)
	}
	bug, err := svc.GetBug(ctx, admin, "shop", opened.Code)
	if err != nil || len(bug.AllowedActions) != 0 {
		t.Fatalf("paused bug actions: %v %v", bug.AllowedActions, err)
	}
	versions, err := svc.ListVersions(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range versions.Items {
		if len(item.AllowedActions) != 0 {
			t.Fatalf("paused version actions: %v", item.AllowedActions)
		}
	}
	agents, err := svc.ListAgents(ctx, admin, "shop")
	if err != nil || agents.Total != 1 {
		t.Fatalf("agents: %+v %v", agents, err)
	}
	closed, err := svc.PatchProject(ctx, admin, "shop", ProjectPatch{Status: strPtr(domain.ProjectClosed)})
	if err != nil || len(closed.AllowedActions) != 1 || closed.AllowedActions[0] != "status" {
		t.Fatalf("closed project: %+v %v", closed.AllowedActions, err)
	}
	if _, err := svc.ReportBug(ctx, admin, "shop", BugInput{Title: "又一个", Severity: 3}); !isCode(err, domain.CodeProjectNotActive) {
		t.Fatalf("write on a closed project: %v", err)
	}
}
