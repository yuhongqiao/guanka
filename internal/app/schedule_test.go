package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"guanka/internal/domain"
	"guanka/internal/store/storetest"
)

func TestPlanProgressNumbers(t *testing.T) {
	pool := storetest.Pool(t)
	svc := New(pool)
	svc.SetNow(func() time.Time { return time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC) })
	admin := bootAdmin(t, svc)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	day := func(text string) *time.Time {
		t.Helper()
		parsed, err := time.Parse("2006-01-02", text)
		if err != nil {
			t.Fatal(err)
		}
		return &parsed
	}
	pred := func(text string) *[]string {
		items := []string{text}
		return &items
	}
	type spec struct {
		name, phase, line, wbs, start, due, pred string
	}
	rows := []spec{
		{"开户", "development", "收银", "1.1", "2026-11-24", "2026-11-28", ""},
		{"商品", "testing", "收银", "1.2", "2026-11-25", "2026-12-02", "1.1 FS"},
		{"小票", "design", "收银", "1.3", "2026-12-01", "2026-12-04", "1.2 FS"},
		{"对接", "development", "支付", "2.1", "2026-11-26", "2026-12-03", ""},
		{"对账", "design", "支付", "2.2", "2026-12-01", "2026-12-09", "2.1 FS"},
		{"退款", "design", "支付", "2.3", "2026-12-08", "2026-12-10", "2.2 SS"},
		{"作废", "design", "支付", "2.4", "2026-11-20", "2026-11-30", ""},
		{"培训", "design", "验收", "3.1", "2026-12-04", "2026-12-05", "2.3 FS"},
	}
	drafts := make([]TaskDraft, 0, len(rows)+1)
	for _, row := range rows {
		in := TaskInput{Phase: row.phase, Name: row.name, Line: row.line, WBS: row.wbs, StartsOn: day(row.start), DueOn: day(row.due)}
		if row.pred != "" {
			in.Predecessors = pred(row.pred)
		}
		drafts = append(drafts, TaskDraft{Version: "v1.0", Input: in})
	}
	drafts = append(drafts, TaskDraft{Version: "v1.0", Input: TaskInput{Phase: "design", Name: "没排"}})
	created, err := svc.CreateTasks(ctx, admin, "shop", drafts)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Task{}
	for _, task := range created {
		byName[task.Name] = task
	}
	for _, row := range rows {
		if byName[row.name].WBS != row.wbs {
			t.Fatalf("%s wbs %s", row.name, byName[row.name].WBS)
		}
	}
	if byName["没排"].WBS != "" {
		t.Fatalf("unscheduled wbs %s", byName["没排"].WBS)
	}
	for _, name := range []string{"开户", "商品", "对接"} {
		if _, err := svc.ClaimTask(ctx, admin, "shop", byName[name].Ref); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CompleteTask(ctx, admin, "shop", byName[name].Ref, "做完了"); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"开户", "对接"} {
		if _, err := pool.Exec(ctx, `UPDATE task SET status = 'passed' WHERE id = $1`, byName[name].ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"小票", "对账", "培训"} {
		if _, err := svc.AssignTask(ctx, admin, "shop", byName[name].Ref, &admin.UserID, nil); err != nil {
			t.Fatal(name, err)
		}
	}
	if _, err := svc.CancelTask(ctx, admin, "shop", byName["作废"].Ref, byName["作废"].RowVersion, "不做了"); err != nil {
		t.Fatal(err)
	}
	m1, err := svc.CreateMilestone(ctx, admin, "shop", MilestoneInput{
		Version: "v1.0", Name: "功能冻结", Date: day("2026-12-04"), Tasks: []string{byName["开户"].Ref, byName["商品"].Ref},
	})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := svc.CreateMilestone(ctx, admin, "shop", MilestoneInput{
		Version: "v1.0", Name: "上线", Date: day("2026-12-11"), Tasks: []string{"3.1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := svc.GetPlan(ctx, admin, "shop", "v1.0")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Today != "2026-12-07" || plan.WorkdayRule != "周一到周五" || plan.Unscheduled != 1 {
		t.Fatalf("header %+v", plan)
	}
	if plan.Progress.Done != 3 || plan.Progress.Total != 7 || plan.Progress.Percent != 42 || plan.Progress.DueCount != 5 || plan.Progress.Overdue != 2 {
		t.Fatalf("version progress %+v", plan.Progress)
	}
	if plan.Progress.Start != "2026-11-24" || plan.Progress.End != "2026-12-10" {
		t.Fatalf("version range %+v", plan.Progress)
	}
	wantLine := map[string]PlanProgress{
		"收银": {Done: 2, Total: 3, Percent: 66, DueCount: 3, Overdue: 1, Start: "2026-11-24", End: "2026-12-04"},
		"支付": {Done: 1, Total: 3, Percent: 33, DueCount: 1, Overdue: 0, Start: "2026-11-26", End: "2026-12-10"},
		"验收": {Done: 0, Total: 1, Percent: 0, DueCount: 1, Overdue: 1, Start: "2026-12-04", End: "2026-12-05"},
	}
	if len(plan.Lines) != 3 {
		t.Fatalf("lines %d", len(plan.Lines))
	}
	for _, line := range plan.Lines {
		if line.Progress != wantLine[line.Name] {
			t.Fatalf("line %s %+v", line.Name, line.Progress)
		}
		if line.Color != line.Position-1 {
			t.Fatalf("color %+v", line)
		}
	}
	taskOf := map[string]PlanTask{}
	for _, task := range plan.Tasks {
		taskOf[task.Name] = task
	}
	if taskOf["作废"].WBS != "2.4" || taskOf["作废"].Status != "cancelled" {
		t.Fatalf("cancelled %+v", taskOf["作废"])
	}
	if _, ok := taskOf["没排"]; ok {
		t.Fatal("unscheduled task is in the plan")
	}
	if taskOf["小票"].OverdueDays != 3 || taskOf["培训"].OverdueDays != 2 || taskOf["退款"].OverdueDays != 0 {
		t.Fatalf("overdue 小票 %d 培训 %d 退款 %d", taskOf["小票"].OverdueDays, taskOf["培训"].OverdueDays, taskOf["退款"].OverdueDays)
	}
	if len(taskOf["商品"].Conflicts) == 0 || len(taskOf["小票"].Conflicts) == 0 || len(taskOf["对账"].Conflicts) == 0 || len(taskOf["培训"].Conflicts) == 0 || len(taskOf["退款"].Conflicts) != 0 {
		t.Fatalf("conflicts 商品 %v 小票 %v 对账 %v 退款 %v", taskOf["商品"].Conflicts, taskOf["小票"].Conflicts, taskOf["对账"].Conflicts, taskOf["退款"].Conflicts)
	}
	if len(taskOf["商品"].Unfinished) != 0 || len(taskOf["培训"].Unfinished) != 1 || len(taskOf["对账"].Unfinished) != 0 {
		t.Fatalf("unfinished 商品 %v 培训 %v 对账 %v", taskOf["商品"].Unfinished, taskOf["培训"].Unfinished, taskOf["对账"].Unfinished)
	}
	if taskOf["退款"].Predecessors[0].Kind != "ss" || taskOf["对账"].Predecessors[0].Kind != "fs" {
		t.Fatalf("kinds %+v %+v", taskOf["退款"].Predecessors, taskOf["对账"].Predecessors)
	}
	open := taskOf["开户"]
	if open.Workdays != domain.Workdays(day("2026-11-24"), day("2026-11-28")) || open.Workdays == 0 {
		t.Fatalf("workdays %d", open.Workdays)
	}
	if len(plan.Milestones) != 2 || plan.Milestones[0].Code != "M1" || plan.Milestones[1].Code != "M2" {
		t.Fatalf("milestones %+v", plan.Milestones)
	}
	if plan.Milestones[0].ID != m1.ID || plan.Milestones[0].Done != 2 || plan.Milestones[0].Linked != 2 || !plan.Milestones[0].Ready || plan.Milestones[0].OverdueDays != 3 || plan.Milestones[0].OriginalOn != "2026-12-04" {
		t.Fatalf("M1 %+v", plan.Milestones[0])
	}
	if plan.Milestones[1].ID != m2.ID || plan.Milestones[1].Done != 0 || plan.Milestones[1].Linked != 1 || plan.Milestones[1].Ready || plan.Milestones[1].OverdueDays != 0 || plan.Milestones[1].Tasks[0].WBS != "3.1" {
		t.Fatalf("M2 %+v", plan.Milestones[1])
	}
	board, err := svc.Board(ctx, admin, "shop", "v1.0", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Milestones.Overdue) != 1 || board.Milestones.Overdue[0].Code != "M1" || board.Milestones.Overdue[0].Days != 3 || board.Milestones.Next == nil || board.Milestones.Next.Code != "M2" || board.Milestones.Next.Days != 4 || board.Milestones.Next.Done != 0 {
		t.Fatalf("board milestones %+v", board.Milestones)
	}
}

func TestPlanEditCycleMoveAndDelete(t *testing.T) {
	svc := newTestService(t)
	admin := bootAdmin(t, svc)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	day := planDate(t, "2026-12-08")
	later := planDate(t, "2026-12-12")
	both := func(items ...string) *[]string { return &items }
	_, err := svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "甲", Line: "后端", WBS: "1.1", DueOn: day, Predecessors: both("1.2 FS")}},
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "乙", Line: "后端", WBS: "1.2", DueOn: later, Predecessors: both("1.1 FS")}},
	})
	if err == nil || !strings.Contains(err.Error(), "1.1") || !strings.Contains(err.Error(), "1.2") {
		t.Fatalf("cycle on create: %v", err)
	}
	left, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{Version: "v1.0", Limit: 20})
	if err != nil || left.Total != 0 {
		t.Fatalf("cycle wrote tasks: %+v %v", left, err)
	}
	made, err := svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "甲", Line: "后端", WBS: "1.1", DueOn: day}},
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "乙", Line: "后端", WBS: "1.2", StartsOn: day, DueOn: later, Predecessors: both("1.1 FS")}},
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "丙", Line: "终端", WBS: "2.1", DueOn: day}},
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "丁", Line: "测试", WBS: "3.1", DueOn: day}},
	})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Task{}
	for _, task := range made {
		byName[task.Name] = task
	}
	_, err = svc.UpdateTaskPlans(ctx, admin, "shop", "", []TaskPlanUpdate{
		{Task: byName["甲"].Ref, DueOn: later},
		{Task: byName["乙"].Ref, Predecessors: both("1.1 FS", "1.1 SS")},
	})
	if err == nil {
		t.Fatal("duplicate predecessor was saved")
	}
	again, err := svc.GetTask(ctx, admin, "shop", byName["甲"].Ref)
	if err != nil || again.DueOn != "2026-12-08" {
		t.Fatalf("first edit stuck: %+v %v", again, err)
	}
	_, err = svc.UpdateTaskPlans(ctx, admin, "shop", "", []TaskPlanUpdate{{Task: byName["甲"].Ref, Predecessors: both("1.2 FS")}})
	if err == nil || !strings.Contains(err.Error(), "1.1") {
		t.Fatalf("cycle on update: %v", err)
	}
	plan, err := svc.GetPlan(ctx, admin, "shop", "v1.0")
	if err != nil {
		t.Fatal(err)
	}
	var warned PlanTask
	for _, task := range plan.Tasks {
		if task.Name == "乙" {
			warned = task
		}
	}
	if len(warned.Conflicts) == 0 {
		t.Fatalf("conflict should be a warning: %+v", warned)
	}
	lines := map[string]uuid.UUID{}
	for _, line := range plan.Lines {
		lines[line.Name] = line.ID
	}
	if _, err := svc.UpdatePlanLine(ctx, admin, "shop", lines["后端"].String(), PlanLineUpdate{After: lines["测试"].String()}); err != nil {
		t.Fatal(err)
	}
	moved, err := svc.GetPlan(ctx, admin, "shop", "v1.0")
	if err != nil {
		t.Fatal(err)
	}
	wbs := map[string]string{}
	for _, task := range moved.Tasks {
		wbs[task.Name] = task.WBS
	}
	if wbs["丙"] != "1.1" || wbs["丁"] != "2.1" || wbs["甲"] != "3.1" || wbs["乙"] != "3.2" {
		t.Fatalf("after move %+v", wbs)
	}
	if err := svc.DeletePlanLine(ctx, admin, "shop", lines["终端"].String()); err != nil {
		t.Fatal(err)
	}
	deleted, err := svc.GetPlan(ctx, admin, "shop", "v1.0")
	if err != nil {
		t.Fatal(err)
	}
	wbs = map[string]string{}
	for _, task := range deleted.Tasks {
		wbs[task.Name] = task.WBS
	}
	if wbs["丙"] != "" || wbs["丁"] != "1.1" || wbs["甲"] != "2.1" {
		t.Fatalf("after delete %+v", wbs)
	}
	next, err := svc.UpdateTask(ctx, admin, "shop", byName["丁"].Ref, TaskInput{DueOn: planDate(t, "2026-12-15")})
	if err != nil {
		t.Fatal(err)
	}
	if next.DueOn != "2026-12-15" || next.WBS != "1.1" {
		t.Fatalf("patched %+v", next)
	}
	feed, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range feed.Items {
		if item.Action == "task.updated" && item.Note != nil && strings.Contains(item.Note.Reason, "把 1.1 的截止日期从 12-08 改到 12-15") {
			found = true
		}
	}
	if !found {
		t.Fatalf("activity %+v", feed.Items)
	}
}

func TestPlanPermissionsAndReadOnly(t *testing.T) {
	svc := newTestService(t)
	admin := bootAdmin(t, svc)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v9"}); err != nil {
		t.Fatal(err)
	}
	devUser := mustUser(t, svc, admin, "dev@example.com", "开发", "developer")
	testUser := mustUser(t, svc, admin, "qa@example.com", "测试", "tester")
	bizUser := mustUser(t, svc, admin, "biz@example.com", "业务", "business")
	guestUser := mustUser(t, svc, admin, "guest@example.com", "访客", "guest")
	dev := Human(devUser.ID, SourceWeb)
	tester := Human(testUser.ID, SourceWeb)
	biz := Human(bizUser.ID, SourceWeb)
	guest := Human(guestUser.ID, SourceWeb)
	guestPlan, err := svc.GetPlan(ctx, guest, "shop", "v1.0")
	if err != nil || len(guestPlan.AllowedActions) != 0 {
		t.Fatalf("guest plan %+v %v", guestPlan.AllowedActions, err)
	}
	if _, err := svc.CreatePlanLine(ctx, guest, "shop", PlanLineInput{Version: "v1.0", Name: "访客线"}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("guest create %v", err)
	}
	if _, err := svc.CreatePlanLine(ctx, biz, "shop", PlanLineInput{Version: "v1.0", Name: "业务线"}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("business create %v", err)
	}
	line, err := svc.CreatePlanLine(ctx, dev, "shop", PlanLineInput{Version: "v1.0", Name: "后端"})
	if err != nil {
		t.Fatal(err)
	}
	devPlan, err := svc.GetPlan(ctx, dev, "shop", "v1.0")
	if err != nil || !slices.Equal(devPlan.AllowedActions, []string{"edit", "reach"}) {
		t.Fatalf("developer actions %+v %v", devPlan.AllowedActions, err)
	}
	adminPlan, err := svc.GetPlan(ctx, admin, "shop", "v1.0")
	if err != nil || !slices.Equal(adminPlan.AllowedActions, []string{"edit", "reach", "manage"}) {
		t.Fatalf("manager actions %+v %v", adminPlan.AllowedActions, err)
	}
	if _, err := svc.CreatePlanLine(ctx, tester, "shop", PlanLineInput{Version: "v1.0", Name: "测试"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeletePlanLine(ctx, dev, "shop", line.ID.String()); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("developer delete line %v", err)
	}
	when := planDate(t, "2026-12-20")
	ms, err := svc.CreateMilestone(ctx, tester, "shop", MilestoneInput{Version: "v1.0", Name: "上线", Date: when})
	if err != nil {
		t.Fatal(err)
	}
	reached, err := svc.ReachMilestone(ctx, dev, "shop", ms.ID.String(), ReachInput{RowVersion: ms.RowVersion})
	if err != nil || reached.Status != "reached" {
		t.Fatalf("reach %+v %v", reached, err)
	}
	if _, err := svc.UnreachMilestone(ctx, dev, "shop", ms.ID.String(), UnreachInput{Reason: "看错了", RowVersion: reached.RowVersion}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("developer unreach %v", err)
	}
	if err := svc.DeleteMilestone(ctx, tester, "shop", ms.ID.String()); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("tester delete milestone %v", err)
	}
	agent, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "助手", Kind: "claude", Role: "manager"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	ai := Agent(agent.Agent.ID, admin.UserID, SourceMCP)
	if _, err := svc.ReachMilestone(ctx, ai, "shop", ms.ID.String(), ReachInput{UseCurrent: true}); !isCode(err, domain.CodeForbidden) || !strings.Contains(err.Error(), "only a person can mark a milestone reached") {
		t.Fatalf("ai reach %v", err)
	}
	if _, err := svc.UnreachMilestone(ctx, ai, "shop", ms.ID.String(), UnreachInput{Reason: "撤销", UseCurrent: true}); !isCode(err, domain.CodeForbidden) || !strings.Contains(err.Error(), "only a person can undo a reached milestone") {
		t.Fatalf("ai unreach %v", err)
	}
	if err := svc.DeleteMilestone(ctx, ai, "shop", ms.ID.String()); !isCode(err, domain.CodeForbidden) || !strings.Contains(err.Error(), "only a person can delete a milestone") {
		t.Fatalf("ai delete milestone %v", err)
	}
	if err := svc.DeletePlanLine(ctx, ai, "shop", line.ID.String()); !isCode(err, domain.CodeForbidden) || !strings.Contains(err.Error(), "only a person can delete a line") {
		t.Fatalf("ai delete line %v", err)
	}
	aiPlan, err := svc.GetPlan(ctx, ai, "shop", "v1.0")
	if err != nil || !slices.Equal(aiPlan.AllowedActions, []string{"edit"}) {
		t.Fatalf("agent actions %+v %v", aiPlan.AllowedActions, err)
	}
	boss, err := svc.CreateAccount(ctx, admin, AccountInput{Email: "boss@example.com", Name: "总管", Password: "correct-horse-2", GlobalRole: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	bossPlan, err := svc.GetPlan(ctx, Human(boss.ID, SourceWeb), "shop", "v1.0")
	if err != nil || !slices.Equal(bossPlan.AllowedActions, []string{"manage"}) {
		t.Fatalf("oversight actions %+v %v", bossPlan.AllowedActions, err)
	}
	if _, err := svc.UpdateMilestone(ctx, ai, "shop", ms.ID.String(), MilestonePatch{Date: planDate(t, "2026-12-22"), UseCurrent: true}); !isCode(err, domain.CodeReasonRequired) {
		t.Fatalf("date without reason %v", err)
	}
	changed, err := svc.UpdateMilestone(ctx, ai, "shop", ms.ID.String(), MilestonePatch{Date: planDate(t, "2026-12-22"), Reason: "门店还没准备好", UseCurrent: true})
	if err != nil || changed.Date != "2026-12-22" || changed.OriginalOn != "2026-12-20" || len(changed.Changes) != 1 || changed.Changes[0].Kind != "milestone" {
		t.Fatalf("changed %+v %v", changed, err)
	}
	history, err := svc.ListPlanChanges(ctx, admin, "shop", "v1.0")
	if err != nil {
		t.Fatal(err)
	}
	seen := false
	for _, item := range history.Items {
		if item.Kind == "milestone" && item.MilestoneCode == "M1" && item.MilestoneName == "上线" && item.Reason == "门店还没准备好（AI 代理「助手」改的）" {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("plan changes %+v", history.Items)
	}
	decisions, err := svc.ListDecisions(ctx, admin, "shop", "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(decisions.Items) == 0 || !strings.Contains(decisions.Items[0].Summary, "调整里程碑：v1.0 M1") || decisions.Items[0].DecidedBy == "" {
		t.Fatalf("decision %+v", decisions.Items)
	}
	versions, err := svc.ListVersions(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range versions.Items {
		if version.Code == "v1.0" && version.PlanChanges != 1 {
			t.Fatalf("count %+v", version)
		}
	}
	if _, err := svc.UnreachMilestone(ctx, admin, "shop", ms.ID.String(), UnreachInput{Reason: "还没到", RowVersion: changed.RowVersion}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteMilestone(ctx, admin, "shop", ms.ID.String()); err != nil {
		t.Fatal(err)
	}
	next, err := svc.CreateMilestone(ctx, admin, "shop", MilestoneInput{Version: "v1.0", Name: "再来", Date: when})
	if err != nil || next.Code != "M2" {
		t.Fatalf("number reuse %+v %v", next, err)
	}
	if _, err := svc.UpdateVersion(ctx, admin, "shop", "v9", VersionInput{Status: "closed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreatePlanLine(ctx, admin, "shop", PlanLineInput{Version: "v9", Name: "关掉的"}); !isCode(err, domain.CodeVersionClosed) {
		t.Fatalf("closed version %v", err)
	}
	closedPlan, err := svc.GetPlan(ctx, admin, "shop", "v9")
	if err != nil || len(closedPlan.AllowedActions) != 0 {
		t.Fatalf("closed actions %+v %v", closedPlan.AllowedActions, err)
	}
	paused := "paused"
	if _, err := svc.PatchProject(ctx, admin, "shop", ProjectPatch{Status: &paused}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreatePlanLine(ctx, admin, "shop", PlanLineInput{Version: "v1.0", Name: "暂停后"}); !isCode(err, domain.CodeProjectNotActive) {
		t.Fatalf("paused %v", err)
	}
	pausedPlan, err := svc.GetPlan(ctx, admin, "shop", "v1.0")
	if err != nil || len(pausedPlan.AllowedActions) != 0 {
		t.Fatalf("paused actions %+v %v", pausedPlan.AllowedActions, err)
	}
}

func TestClearingPredecessorsSaysNone(t *testing.T) {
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
	first := []string{"1.1 FS"}
	created, err := svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "开户", Line: "收银", WBS: "1.1", DueOn: due}},
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "商品", Line: "收银", DueOn: due, Predecessors: &first}},
	})
	if err != nil || len(created) != 2 {
		t.Fatal(err)
	}
	empty := []string{}
	if _, err := svc.UpdateTask(ctx, admin, "shop", created[1].Ref, TaskInput{Predecessors: &empty}); err != nil {
		t.Fatal(err)
	}
	feed, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range feed.Items {
		if item.Note == nil || !strings.Contains(item.Note.Reason, "前置") {
			continue
		}
		if strings.Contains(item.Note.Reason, "改到（无）") && !strings.Contains(item.Note.Reason, "未定") && !strings.Contains(item.Note.Reason, "改到 （") {
			found = true
		} else {
			t.Fatalf("sentence %s", item.Note.Reason)
		}
	}
	if !found {
		t.Fatal("missing predecessor sentence")
	}
}

func TestPlanImportAndExport(t *testing.T) {
	svc := newTestService(t)
	admin := bootAdmin(t, svc)
	ctx := context.Background()
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v2.0"}); err != nil {
		t.Fatal(err)
	}
	old := ",开发,旧任务,做完,,,2026-12-20\n"
	preview, err := svc.PreviewTaskImport(ctx, admin, "shop", "v1.0", old)
	if err != nil || len(preview.Lines) != 1 || !preview.Lines[0].OK || len(preview.NewLines) != 0 {
		t.Fatalf("old preview %+v %v", preview, err)
	}
	committed, err := svc.CommitTaskImport(ctx, admin, "shop", "v1.0", old)
	if err != nil || len(committed.Tasks) != 1 || committed.Tasks[0].Name != "旧任务" {
		t.Fatalf("old import %+v %v", committed, err)
	}
	seed, err := svc.CreateTasks(ctx, admin, "shop", []TaskDraft{{
		Version: "v1.0", Input: TaskInput{Phase: "development", Name: "已有", Line: "收银", WBS: "1.1", DueOn: planDate(t, "2026-12-01")},
	}})
	if err != nil || seed[0].WBS != "1.1" {
		t.Fatalf("seed %+v %v", seed, err)
	}
	table := strings.Join([]string{
		"需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期,WBS,主线,开始日期,前置",
		",开发,商品,能卖,,8,2026-12-04,9.9,收银,2026-12-02,1.1 FS",
		",开发,对账,能对,,8,2026-12-10,2.1,支付,2026-12-08,9.9 SS",
	}, "\n")
	preview, err = svc.PreviewTaskImport(ctx, admin, "shop", "v1.0", table)
	if err != nil || len(preview.NewLines) != 1 || preview.NewLines[0] != "支付" {
		t.Fatalf("new lines %+v %v", preview.NewLines, err)
	}
	if preview.Lines[0].WBS != "1.2" || !strings.Contains(preview.Lines[0].WBSNote, "9.9") || preview.Lines[1].WBS != "2.1" {
		t.Fatalf("preview wbs %+v", preview.Lines)
	}
	written, err := svc.CommitTaskImport(ctx, admin, "shop", "v1.0", table)
	if err != nil || written.Tasks[0].WBS != "1.2" || written.Tasks[1].WBS != "2.1" {
		t.Fatalf("imported %+v %v", written.Tasks, err)
	}
	dup := "需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期,WBS,主线,开始日期,前置\n,开发,甲,好,,,2026-12-20,1.1,终端,,\n,开发,乙,好,,,2026-12-21,1.1,终端,,\n"
	bad, err := svc.PreviewTaskImport(ctx, admin, "shop", "v2.0", dup)
	if err != nil || bad.Lines[0].Reason != "" || bad.Lines[1].Reason != "duplicate_wbs" {
		t.Fatalf("duplicate %+v %v", bad, err)
	}
	if _, err := svc.CommitTaskImport(ctx, admin, "shop", "v2.0", dup); err == nil {
		t.Fatal("duplicate import wrote rows")
	}
	cycle := "需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期,WBS,主线,开始日期,前置\n,开发,甲,好,,,2026-12-20,1.1,后端,,1.2 FS\n,开发,乙,好,,,2026-12-21,1.2,后端,,1.1\n"
	bad, err = svc.PreviewTaskImport(ctx, admin, "shop", "v2.0", cycle)
	if err != nil || !strings.Contains(bad.Lines[0].Reason, "1.1") || !strings.Contains(bad.Lines[1].Reason, "1.2") {
		t.Fatalf("cycle preview %+v %v", bad.Lines, err)
	}
	if _, err := svc.CommitTaskImport(ctx, admin, "shop", "v2.0", cycle); err == nil {
		t.Fatal("cycle import wrote rows")
	}
	file, err := svc.ExportPlan(ctx, admin, "shop", "v1.0")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(file.Body, "需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期,WBS,主线,开始日期,前置,状态") || !strings.Contains(file.Body, "商品") {
		t.Fatalf("export %s", file.Body)
	}
	back, err := svc.CommitTaskImport(ctx, admin, "shop", "v2.0", file.Body)
	if err != nil {
		t.Fatal(err)
	}
	again, err := svc.GetPlan(ctx, admin, "shop", "v2.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Lines) != 2 || len(again.Tasks) != len(back.Tasks) || again.Tasks[0].WBS == "" {
		t.Fatalf("round trip lines %d tasks %d", len(again.Lines), len(again.Tasks))
	}
	foundPred := false
	for _, task := range again.Tasks {
		if task.Name == "对账" && len(task.Predecessors) == 1 && task.Predecessors[0].Kind == "ss" {
			foundPred = true
		}
	}
	if !foundPred {
		t.Fatalf("reimported preds %+v", again.Tasks)
	}
}

func planDate(t *testing.T, text string) *time.Time {
	t.Helper()
	parsed, err := time.Parse("2006-01-02", text)
	if err != nil {
		t.Fatal(err)
	}
	return &parsed
}

func TestPlanStaleMilestoneConflicts(t *testing.T) {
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
	if _, err := svc.UpdateMilestone(ctx, admin, "shop", ms.ID.String(), MilestonePatch{Name: strPtr("改名"), RowVersion: ms.RowVersion - 1}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale %v", err)
	}
	if _, err := svc.UpdateMilestone(ctx, admin, "shop", "not-an-id", MilestonePatch{Name: strPtr("改名"), RowVersion: 1}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("bad id %v", err)
	}
	if _, err := svc.CreatePlanLine(ctx, admin, "shop", PlanLineInput{Version: "v1.0", Name: "  "}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("blank line %v", err)
	}
}
