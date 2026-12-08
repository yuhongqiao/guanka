package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"guanka/internal/domain"
)

func TestMoveRequirementLeavesThePlan(t *testing.T) {
	svc := newTestService(t)
	admin := bootAdmin(t, svc)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.1"}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退款", Version: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}
	start, due := planDate(t, "2026-12-02"), planDate(t, "2026-12-08")
	pred := func(text string) *[]string {
		items := []string{text}
		return &items
	}
	created, err := svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "开户", Line: "收银", WBS: "1.1", DueOn: due}},
		{Requirement: req.Code, Input: TaskInput{Phase: "requirement", Name: "登记", Line: "收银", WBS: "1.2", StartsOn: start, DueOn: due}},
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "对账", Line: "收银", WBS: "1.3", DueOn: due, Predecessors: pred("1.2 FS")}},
		{Requirement: req.Code, Input: TaskInput{Phase: "requirement", Name: "核对", StartsOn: start, DueOn: due}},
	})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Task{}
	for _, task := range created {
		byName[task.Name] = task
	}
	if _, err := svc.CreateMilestone(ctx, admin, "shop", MilestoneInput{
		Version: "v1.0", Name: "功能冻结", Date: planDate(t, "2026-12-20"), Tasks: []string{byName["核对"].Ref},
	}); err != nil {
		t.Fatal(err)
	}

	moved, err := svc.MoveRequirements(ctx, admin, "shop", []string{req.Code}, "v1.1", "")
	if err != nil || len(moved.Items) != 1 || moved.Items[0].Version != "v1.1" {
		t.Fatalf("move %+v %v", moved.Items, err)
	}
	oldPlan, err := svc.GetPlan(ctx, admin, "shop", "v1.0")
	if err != nil {
		t.Fatal(err)
	}
	oldWBS := map[string]string{}
	oldPreds := map[string]int{}
	for _, task := range oldPlan.Tasks {
		oldWBS[task.Name] = task.WBS
		oldPreds[task.Name] = len(task.Predecessors)
	}
	if oldWBS["开户"] != "1.1" || oldWBS["对账"] != "1.2" || oldWBS["登记"] != "" || oldPreds["对账"] != 0 {
		t.Fatalf("old plan wbs %+v preds %+v", oldWBS, oldPreds)
	}
	if len(oldPlan.Milestones) != 1 || oldPlan.Milestones[0].Linked != 0 {
		t.Fatalf("milestone %+v", oldPlan.Milestones)
	}
	nextPlan, err := svc.GetPlan(ctx, admin, "shop", "v1.1")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, task := range nextPlan.Tasks {
		if task.Name != "登记" && task.Name != "核对" {
			continue
		}
		seen++
		if task.Line != "" || task.WBS != "" || len(task.Predecessors) != 0 || task.StartsOn != "2026-12-02" || task.DueOn != "2026-12-08" {
			t.Fatalf("left the plan %+v", task)
		}
	}
	if seen != 2 {
		t.Fatalf("new plan %+v", nextPlan.Tasks)
	}
	feed, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	foundMove := false
	for _, item := range feed.Items {
		if item.Action == "requirement.moved" && item.Label == req.Code && item.Note != nil &&
			item.Note.Reason == "REQ-001 的 2 个任务移出了 v1.0 的进度计划" {
			foundMove = true
		}
		if item.Action == "task.updated" || item.Action == "milestone.updated" {
			t.Fatalf("extra activity %+v", item)
		}
	}
	if !foundMove {
		t.Fatalf("activity %+v", feed.Items)
	}

	second, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "对账需求", Version: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}
	third, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "空的", Version: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateRequirementTask(ctx, admin, "shop", second.Code, TaskInput{
		Phase: "requirement", Name: "导出", Line: "收银", StartsOn: start, DueOn: due,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v2.0"}); err != nil {
		t.Fatal(err)
	}
	batch, err := svc.MoveRequirements(ctx, admin, "shop", []string{second.Code, third.Code}, "v2.0", "")
	if err != nil || len(batch.Items) != 2 {
		t.Fatalf("batch %+v %v", batch.Items, err)
	}
	left, err := svc.GetPlan(ctx, admin, "shop", "v2.0")
	if err != nil {
		t.Fatal(err)
	}
	exported := false
	for _, task := range left.Tasks {
		if task.Name == "导出" {
			exported = task.Line == "" && task.StartsOn == "2026-12-02"
		}
	}
	if !exported {
		t.Fatalf("batch plan %+v", left.Tasks)
	}

	plain, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "还没拆", Version: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}
	back, err := svc.MoveRequirements(ctx, admin, "shop", []string{plain.Code}, "", "")
	if err != nil || len(back.Items) != 1 || back.Items[0].Version != "" {
		t.Fatalf("pool %+v %v", back.Items, err)
	}
	if _, err := svc.MoveRequirements(ctx, admin, "shop", []string{second.Code}, "", ""); !isCode(err, domain.CodeStatusNotAllowed) || !strings.Contains(err.Error(), "cannot return to the backlog") {
		t.Fatalf("pool with tasks %v", err)
	}
}

func TestPlanPositionDoesNotRewritePredecessors(t *testing.T) {
	svc := newTestService(t)
	admin := bootAdmin(t, svc)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退款", Version: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}
	due := planDate(t, "2026-12-08")
	pred := []string{"1.2 SS"}
	created, err := svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Requirement: req.Code, Input: TaskInput{Phase: "requirement", Name: "甲", Line: "支付", WBS: "1.1", DueOn: due}},
		{Requirement: req.Code, Input: TaskInput{Phase: "requirement", Name: "乙", Line: "支付", WBS: "1.2", DueOn: due}},
		{Requirement: req.Code, Input: TaskInput{Phase: "requirement", Name: "丙", Line: "支付", WBS: "1.3", DueOn: due, Predecessors: &pred}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var moved Task
	for _, task := range created {
		if task.Name == "丙" {
			moved = task
		}
	}
	if _, err := svc.UpdateTaskPlans(ctx, admin, "shop", "", []TaskPlanUpdate{{Task: moved.Ref, First: true}}); err != nil {
		t.Fatal(err)
	}
	feed, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range feed.Items {
		if item.Action != "task.updated" || item.Note == nil {
			continue
		}
		if strings.Contains(item.Note.Reason, "前置") {
			t.Fatalf("position mentioned predecessors: %s", item.Note.Reason)
		}
		if item.Label == moved.Ref+" 丙" && strings.Contains(item.Note.Reason, "位置") {
			found = true
		}
	}
	if !found {
		t.Fatalf("activity %+v", feed.Items)
	}
}

func TestSameLineNameKeepsThePlace(t *testing.T) {
	svc := newTestService(t)
	admin := bootAdmin(t, svc)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	due := planDate(t, "2026-12-12")
	created, err := svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "结账", Line: "收银", WBS: "1.1", DueOn: due}},
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "找零", Line: "收银", WBS: "1.2", DueOn: due}},
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "小票", Line: "收银", WBS: "1.3", DueOn: due}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var first Task
	for _, task := range created {
		if task.Name == "结账" {
			first = task
		}
	}
	later := planDate(t, "2026-12-19")
	if _, err := svc.UpdateTask(ctx, admin, "shop", first.Ref, TaskInput{Line: "收银", DueOn: later}); err != nil {
		t.Fatal(err)
	}
	plan, err := svc.GetPlan(ctx, admin, "shop", "v1.0")
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(plan.Tasks))
	for _, task := range plan.Tasks {
		got = append(got, task.WBS+" "+task.Name)
	}
	want := "1.1 结账,1.2 找零,1.3 小票"
	if strings.Join(got, ",") != want {
		t.Fatalf("order %v, want %s", got, want)
	}
}

func TestPlanManageBySystemAdmin(t *testing.T) {
	svc := newTestService(t)
	admin := bootAdmin(t, svc)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	when := planDate(t, "2026-12-20")
	reset := func() (PlanLineView, MilestoneView) {
		t.Helper()
		line, err := svc.CreatePlanLine(ctx, admin, "shop", PlanLineInput{Version: "v1.0", Name: "收银"})
		if err != nil {
			t.Fatal(err)
		}
		ms, err := svc.CreateMilestone(ctx, admin, "shop", MilestoneInput{Version: "v1.0", Name: "上线", Date: when})
		if err != nil {
			t.Fatal(err)
		}
		reached, err := svc.ReachMilestone(ctx, admin, "shop", ms.ID.String(), ReachInput{RowVersion: ms.RowVersion})
		if err != nil {
			t.Fatal(err)
		}
		return line, reached
	}
	act := func(who Actor, line PlanLineView, reached MilestoneView) {
		t.Helper()
		if err := svc.DeletePlanLine(ctx, who, "shop", line.ID.String()); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.UnreachMilestone(ctx, who, "shop", reached.ID.String(), UnreachInput{Reason: "还没到", RowVersion: reached.RowVersion}); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteMilestone(ctx, who, "shop", reached.ID.String()); err != nil {
			t.Fatal(err)
		}
	}
	outside, err := svc.CreateAccount(ctx, admin, AccountInput{Email: "boss@example.com", Name: "总管", Password: otherPass, GlobalRole: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	line, reached := reset()
	act(Human(outside.ID, SourceWeb), line, reached)

	member, err := svc.CreateAccount(ctx, admin, AccountInput{Email: "devboss@example.com", Name: "开发管理员", Password: otherPass, GlobalRole: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", member.Email, "developer"); err != nil {
		t.Fatal(err)
	}
	line, reached = reset()
	act(Human(member.ID, SourceWeb), line, reached)

	devUser := mustUser(t, svc, admin, "dev@example.com", "开发", "developer")
	testUser := mustUser(t, svc, admin, "qa@example.com", "测试", "tester")
	agent, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "助手", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	line, reached = reset()
	refused := []error{
		svc.DeletePlanLine(ctx, Human(devUser.ID, SourceWeb), "shop", line.ID.String()),
		unreachErr(svc, Human(testUser.ID, SourceWeb), reached),
		svc.DeleteMilestone(ctx, Human(testUser.ID, SourceWeb), "shop", reached.ID.String()),
		svc.DeletePlanLine(ctx, Agent(agent.Agent.ID, admin.UserID, SourceMCP), "shop", line.ID.String()),
		unreachErr(svc, Agent(agent.Agent.ID, admin.UserID, SourceMCP), reached),
		svc.DeleteMilestone(ctx, Agent(agent.Agent.ID, admin.UserID, SourceMCP), "shop", reached.ID.String()),
	}
	for _, err := range refused {
		if !isCode(err, domain.CodeForbidden) || strings.Contains(err.Error(), "unknown role") {
			t.Fatalf("refused %v", err)
		}
	}
}

func unreachErr(svc *Service, who Actor, reached MilestoneView) error {
	_, err := svc.UnreachMilestone(context.Background(), who, "shop", reached.ID.String(), UnreachInput{Reason: "撤销", RowVersion: reached.RowVersion})
	return err
}

func TestAIMilestoneDateNamesTheAgent(t *testing.T) {
	svc := newTestService(t)
	admin := bootAdmin(t, svc)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	ms, err := svc.CreateMilestone(ctx, admin, "shop", MilestoneInput{Version: "v1.0", Name: "上线", Date: planDate(t, "2026-12-20")})
	if err != nil {
		t.Fatal(err)
	}
	human, err := svc.UpdateMilestone(ctx, admin, "shop", ms.ID.String(), MilestonePatch{
		Date: planDate(t, "2026-12-22"), Reason: "门店还没准备好", RowVersion: ms.RowVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "助手", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateMilestone(ctx, Agent(agent.Agent.ID, admin.UserID, SourceMCP), "shop", ms.ID.String(), MilestonePatch{
		Date: planDate(t, "2026-12-28"), Reason: "再延一周", UseCurrent: true,
	}); err != nil {
		t.Fatal(err)
	}
	decisions, err := svc.ListDecisions(ctx, admin, "shop", "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	humanSeen, agentSeen := false, false
	for _, item := range decisions.Items {
		if strings.Contains(item.Impact, "2026-12-20") && strings.Contains(item.Impact, "2026-12-22") {
			if item.DecidedBy != "ada" || strings.Contains(item.Impact, "AI") {
				t.Fatalf("human impact %s by %s", item.Impact, item.DecidedBy)
			}
			humanSeen = true
		}
		if strings.Contains(item.Impact, "2026-12-28") {
			if item.DecidedBy != "ada" || !strings.Contains(item.Impact, "（AI 代理「助手」改的）") {
				t.Fatalf("agent impact %s by %s", item.Impact, item.DecidedBy)
			}
			agentSeen = true
		}
	}
	if !humanSeen || !agentSeen || human.Date != "2026-12-22" {
		t.Fatalf("decisions %+v human %s", decisions.Items, human.Date)
	}
	history, err := svc.ListPlanChanges(ctx, admin, "shop", "v1.0")
	if err != nil {
		t.Fatal(err)
	}
	humanReason, agentReason := false, false
	for _, item := range history.Items {
		if item.Kind != "milestone" {
			continue
		}
		if item.Reason == "门店还没准备好" {
			humanReason = true
		}
		if strings.HasSuffix(item.Reason, "（AI 代理「助手」改的）") && strings.HasPrefix(item.Reason, "再延一周") {
			agentReason = true
		}
	}
	if !humanReason || !agentReason {
		t.Fatalf("plan reasons %+v", history.Items)
	}
}

func TestPlanExportUsesChineseStatus(t *testing.T) {
	svc := newTestService(t)
	admin := bootAdmin(t, svc)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersionTask(ctx, admin, "shop", "v1.0", TaskInput{
		Phase: "development", Name: "开户", Line: "收银", DueOn: planDate(t, "2026-12-08"),
	}); err != nil {
		t.Fatal(err)
	}
	file, err := svc.ExportPlan(ctx, admin, "shop", "v1.0")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(file.Body, "待认领") || strings.Contains(file.Body, "not_started") {
		t.Fatalf("export %s", file.Body)
	}
	preview, err := svc.PreviewTaskImport(ctx, admin, "shop", "v1.0", file.Body)
	if err != nil || len(preview.Lines) != 1 || !preview.Lines[0].OK {
		t.Fatalf("reimport %+v %v", preview.Lines, err)
	}
	ignored, err := svc.PreviewTaskImport(ctx, admin, "shop", "v1.0", "需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期,WBS,主线,开始日期,前置,状态\n,开发,甲,好,,,2026-12-20,1.1,收银,,,已完成\n")
	if err != nil || len(ignored.Lines) != 1 || !ignored.Lines[0].OK || ignored.Lines[0].Reason != "" {
		t.Fatalf("status column %+v %v", ignored.Lines, err)
	}
}

func TestPlanWriteErrorsNameTheItem(t *testing.T) {
	svc := newTestService(t)
	admin := bootAdmin(t, svc)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	due := planDate(t, "2026-12-08")
	firstPred := []string{"1.1 FS"}
	created, err := svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "开户", Line: "收银", WBS: "1.1", DueOn: due}},
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "商品", Line: "收银", WBS: "1.2", DueOn: due, Predecessors: &firstPred}},
	})
	if err != nil {
		t.Fatal(err)
	}
	missing := []string{"9.9"}
	_, err = svc.UpdateTaskPlans(ctx, admin, "shop", "v1.0", []TaskPlanUpdate{{Task: "v1.0/T99"}})
	loc, msg := validationOf(t, err)
	if loc != "body.tasks[0].task" || !strings.Contains(msg, "v1.0/T99") || !strings.Contains(msg, "v1.0") {
		t.Fatalf("missing task %s %s", loc, msg)
	}
	late := planDate(t, "2026-12-20")
	early := planDate(t, "2026-12-04")
	_, err = svc.UpdateTaskPlans(ctx, admin, "shop", "", []TaskPlanUpdate{{Task: created[0].Ref, StartsOn: late, DueOn: early}})
	loc, msg = validationOf(t, err)
	if loc != "body.tasks[0].startsOn" || !strings.Contains(msg, "2026-12-20") || !strings.Contains(msg, "2026-12-04") {
		t.Fatalf("dates %s %s", loc, msg)
	}
	_, err = svc.UpdateTaskPlans(ctx, admin, "shop", "v1.0", []TaskPlanUpdate{{Task: "1.1", Predecessors: &missing}})
	loc, msg = validationOf(t, err)
	if loc != "body.tasks[0].predecessors[0]" || !strings.Contains(msg, "9.9") {
		t.Fatalf("pred %s %s", loc, msg)
	}
	if _, err = svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "对账", Line: "收银", WBS: "1.3", DueOn: due}},
	}); err != nil {
		t.Fatal(err)
	}
	both := []string{"1.2 FS"}
	other := []string{"1.2 FS"}
	_, err = svc.UpdateTaskPlans(ctx, admin, "shop", "v1.0", []TaskPlanUpdate{
		{Task: "1.2", DueOn: due},
		{Task: "1.1", Predecessors: &both},
		{Task: "1.3", Predecessors: &other},
	})
	var cycle *domain.Violation
	if !errors.As(err, &cycle) || cycle.Code != domain.CodePlanCycle || strings.Contains(cycle.Message, "第") || !strings.Contains(cycle.Message, "→") || strings.Contains(cycle.Message, "1.3") {
		t.Fatalf("cycle %v", err)
	}
	if len(cycle.Details) != 1 || cycle.Details[0].Location != "body.tasks[1].predecessors" || !strings.Contains(cycle.Details[0].Message, "→") {
		t.Fatalf("cycle detail %+v", cycle.Details)
	}
	long := strings.Repeat("甲", 61)
	longPred := []string{long}
	_, err = svc.UpdateTaskPlans(ctx, admin, "shop", "v1.0", []TaskPlanUpdate{{Task: "1.1", Predecessors: &longPred}})
	loc, msg = validationOf(t, err)
	if loc != "body.tasks[0].predecessors[0]" || !strings.Contains(msg, strings.Repeat("甲", 60)) || strings.Contains(msg, long) {
		t.Fatalf("clip %s %s", loc, msg)
	}
	_, err = svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "甲", WBS: "甲", DueOn: due}},
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "乙", WBS: "乙", DueOn: due, Predecessors: &missing}},
	})
	loc, msg = validationOf(t, err)
	if loc != "body.tasks[1].predecessors[0]" || !strings.Contains(msg, "9.9") {
		t.Fatalf("create pred %s %s", loc, msg)
	}
}

func validationOf(t *testing.T, err error) (string, string) {
	t.Helper()
	var invalid *ValidationError
	if !errors.As(err, &invalid) || len(invalid.Fields) == 0 {
		t.Fatalf("want validation, got %v", err)
	}
	return invalid.Fields[0].Location, invalid.Fields[0].Message
}
