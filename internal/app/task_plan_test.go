package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"guanka/internal/domain"
)

func TestTaskAssignEffortAndOverdue(t *testing.T) {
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
	task, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", TaskInput{Phase: "requirement", Name: "写验收标准", DoneWhen: "标准可检验"})
	if err != nil {
		t.Fatal(err)
	}
	if task.Priority != 3 || task.Overdue || task.EstimateHours != nil {
		t.Fatalf("new task plan: %+v", task)
	}
	past := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	estimate := 8.0
	priority := 1
	task, err = svc.UpdateTask(ctx, admin, "shop", task.Ref, TaskInput{Priority: &priority, DueOn: &past, Estimate: &estimate})
	if err != nil {
		t.Fatal(err)
	}
	if task.Priority != 1 || !task.Overdue || task.EstimateHours == nil || *task.EstimateHours != 8 || task.DueOn != "2000-01-01" {
		t.Fatalf("planned: %+v", task)
	}

	businessUser, err := svc.CreateUser(ctx, admin, "biz@example.com", "业务", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "biz@example.com", "business"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AssignTask(ctx, Human(businessUser.ID, SourceWeb), "shop", task.Ref, &businessUser.ID, nil); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("business assign: %v", err)
	}

	devUser, err := svc.CreateUser(ctx, admin, "dev@example.com", "开发", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "dev@example.com", "developer"); err != nil {
		t.Fatal(err)
	}
	dev := Human(devUser.ID, SourceWeb)
	task, err = svc.AssignTask(ctx, dev, "shop", task.Ref, &devUser.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != string(domain.TaskStatusInProgress) || task.AssigneeID != devUser.ID.String() || !task.Overdue {
		t.Fatalf("assigned: %+v", task)
	}

	remaining := 6.0
	task, err = svc.LogEffort(ctx, dev, "shop", task.Ref, EffortInput{Hours: 2, SpentOn: "2026-11-02", Remaining: &remaining, Note: "写了"})
	if err != nil {
		t.Fatal(err)
	}
	if task.SpentHours == nil || *task.SpentHours != 2 || task.RemainingHours == nil || *task.RemainingHours != 6 {
		t.Fatalf("effort: spent %v remaining %v", task.SpentHours, task.RemainingHours)
	}
	task, err = svc.LogEffort(ctx, dev, "shop", task.Ref, EffortInput{Hours: 1, SpentOn: "2026-11-01"})
	if err != nil {
		t.Fatal(err)
	}
	if task.SpentHours == nil || *task.SpentHours != 3 || task.RemainingHours == nil || *task.RemainingHours != 6 {
		t.Fatalf("second effort: spent %v remaining %v", task.SpentHours, task.RemainingHours)
	}
	efforts, err := svc.ListEfforts(ctx, admin, "shop", task.Ref)
	if err != nil || len(efforts) != 2 || efforts[1].Note != "写了" || efforts[0].SpentOn != "2026-11-01" {
		t.Fatalf("efforts: %+v %v", efforts, err)
	}
	if _, err := svc.LogEffort(ctx, dev, "shop", task.Ref, EffortInput{}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("zero hours: %v", err)
	}

	created, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "助手"}, "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	task, err = svc.AssignTask(ctx, admin, "shop", task.Ref, nil, &created.Agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != string(domain.TaskStatusInProgress) || task.AssigneeKind != string(KindAgent) || task.AssigneeName != "助手" {
		t.Fatalf("reassigned: %+v", task)
	}
	if _, err := svc.CompleteTask(ctx, dev, "shop", task.Ref, "go test"); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("former assignee complete: %v", err)
	}
	agent := Agent(created.Agent.ID, admin.UserID, SourceMCP)
	task, err = svc.CompleteTask(ctx, agent, "shop", task.Ref, "go test")
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != string(domain.TaskStatusPendingReview) || task.Overdue {
		t.Fatalf("completed: %+v", task)
	}
	if _, err := svc.AssignTask(ctx, admin, "shop", task.Ref, &devUser.ID, nil); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("assign completed: %v", err)
	}

	feed, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	assigned, logged := 0, 0
	for _, item := range feed.Items {
		if item.Action == "task.assigned" {
			assigned++
		}
		if item.Action == "effort.logged" {
			logged++
		}
	}
	if assigned < 2 || logged < 2 {
		t.Fatalf("activity assigned %d logged %d", assigned, logged)
	}

	file, err := svc.ExportTasks(ctx, admin, "shop", TaskFilter{Priority: "1"})
	if err != nil || !strings.Contains(file, task.Code) || !strings.HasPrefix(file, "code,name,requirement,version,phase,assignee,status,priority,due,estimate,spent,remaining,overdue\n") {
		t.Fatalf("csv: %v\n%s", err, file)
	}
	if _, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{Priority: "9"}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("priority 9: %v", err)
	}

	extra, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", TaskInput{Phase: "requirement", Name: "写接口", DoneWhen: "能调"})
	if err != nil {
		t.Fatal(err)
	}
	future := time.Now().AddDate(0, 0, 3)
	extra, err = svc.UpdateTask(ctx, admin, "shop", extra.Ref, TaskInput{DueOn: &future})
	if err != nil || extra.Overdue {
		t.Fatalf("future due: %+v %v", extra, err)
	}
	extra, err = svc.UpdateTask(ctx, admin, "shop", extra.Ref, TaskInput{ClearDue: true})
	if err != nil || extra.DueOn != "" {
		t.Fatalf("cleared due: %+v %v", extra, err)
	}
	cancelled, err := svc.CancelTask(ctx, admin, "shop", extra.Ref, extra.RowVersion, "不做")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LogEffort(ctx, dev, "shop", cancelled.Ref, EffortInput{Hours: 1}); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("cancelled effort: %v", err)
	}
}

func TestTaskImportAndBatchCreate(t *testing.T) {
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
	devUser, err := svc.CreateUser(ctx, admin, "dev@example.com", "开发", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "dev@example.com", "developer"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PreviewTaskImport(ctx, admin, "shop", "v1.0", ""); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("empty import: %v", err)
	}
	bad := "需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期\nREQ-001,需求,导入甲,完成,开发,2,2026-12-31\n,开发,导入乙,完成,,,\nREQ-404,需求,导入丙,完成,,,\n"
	preview, err := svc.PreviewTaskImport(ctx, admin, "shop", "v1.0", bad)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Lines) != 3 || !preview.Lines[0].OK || !preview.Lines[1].OK || preview.Lines[2].Reason != "unknown_requirement" {
		t.Fatalf("preview: %+v", preview.Lines)
	}
	before, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CommitTaskImport(ctx, admin, "shop", "v1.0", bad); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("bad commit: %v", err)
	}
	after, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{})
	if err != nil || after.Total != before.Total {
		t.Fatalf("rolled back %d -> %d %v", before.Total, after.Total, err)
	}
	good := "需求编号,阶段,名称,完成标准,负责人,预计工时,截止日期\nREQ-001,需求,导入甲,完成,开发,2,2026-12-31\n,开发,导入乙,完成,,,\n"
	imported, err := svc.CommitTaskImport(ctx, admin, "shop", "v1.0", good)
	if err != nil || len(imported.Tasks) != 2 {
		t.Fatalf("commit: %+v %v", imported.Tasks, err)
	}
	var assigned, plain Task
	for _, task := range imported.Tasks {
		if task.Name == "导入甲" {
			assigned = task
		}
		if task.Name == "导入乙" {
			plain = task
		}
	}
	if assigned.Status != string(domain.TaskStatusInProgress) || assigned.AssigneeID != devUser.ID.String() || assigned.EstimateHours == nil || *assigned.EstimateHours != 2 || assigned.DueOn != "2026-12-31" {
		t.Fatalf("imported assignee: %+v", assigned)
	}
	if plain.Status != string(domain.TaskStatusNotStarted) || plain.Requirement != "" || plain.Version != "v1.0" {
		t.Fatalf("version task: %+v", plain)
	}
	missing, err := svc.PreviewTaskImport(ctx, admin, "shop", "", ",development,无版本,完成,,,")
	if err != nil || len(missing.Lines) != 1 || missing.Lines[0].Reason != "missing_version" {
		t.Fatalf("missing version: %+v %v", missing.Lines, err)
	}

	total, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Requirement: "REQ-001", Input: TaskInput{Phase: "requirement", Name: "丙", DoneWhen: "好"}},
		{Requirement: "REQ-001", Input: TaskInput{Phase: "nope", Name: "丁"}},
	}); err == nil {
		t.Fatal("batch with a bad phase should fail")
	}
	again, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{})
	if err != nil || again.Total != total.Total {
		t.Fatalf("batch rollback %d -> %d %v", total.Total, again.Total, err)
	}
	created, err := svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Requirement: "REQ-001", Input: TaskInput{Phase: "requirement", Name: "丙", DoneWhen: "好"}},
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "丁", DoneWhen: "好"}},
	})
	if err != nil || len(created) != 2 {
		t.Fatalf("batch: %+v %v", created, err)
	}
}

func TestBatchCreateNamesAClosedPhase(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货", Version: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}
	rowVersion := 0
	for _, phase := range req.Phases {
		if phase.Phase == "prototype" {
			rowVersion = phase.RowVersion
		}
	}
	if rowVersion == 0 {
		t.Fatal("prototype phase missing")
	}
	if _, err := svc.SkipPhase(ctx, admin, "shop", req.Code, "prototype", PhaseChange{RowVersion: &rowVersion, Reason: "这版不做"}); err != nil {
		t.Fatal(err)
	}
	before, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Version: "v1.0", Input: TaskInput{Phase: "development", Name: "甲"}},
		{Version: "v1.0", Input: TaskInput{Phase: "prototype", Name: "乙"}},
	})
	var closed *PhaseClosedError
	if !errors.As(err, &closed) || closed.Violation == nil || len(closed.Violation.Details) != 1 {
		t.Fatalf("closed: %v", err)
	}
	if loc := closed.Violation.Details[0].Location; loc != "body.tasks[1].phase" {
		t.Fatalf("location %s", loc)
	}
	msg := closed.Violation.Message
	for _, part := range []string{"v1.0", "prototype", "skipped", "requirement, design, development, testing, release"} {
		if !strings.Contains(msg, part) {
			t.Fatalf("missing %q in %s", part, msg)
		}
	}
	if strings.Contains(msg[strings.Index(msg, "phases that still take new tasks:"):], "prototype") {
		t.Fatalf("prototype still listed: %s", msg)
	}
	after, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{})
	if err != nil || after.Total != before.Total {
		t.Fatalf("created tasks %d -> %d %v", before.Total, after.Total, err)
	}
	preview, err := svc.PreviewTaskImport(ctx, admin, "shop", "v1.0", "需求编号,阶段,名称\n,原型,画界面\n")
	if err != nil || len(preview.Lines) != 1 {
		t.Fatalf("preview %+v %v", preview.Lines, err)
	}
	reason := preview.Lines[0].Reason
	for _, part := range []string{"phase prototype of v1.0 is skipped", "requirement, design, development, testing, release"} {
		if !strings.Contains(reason, part) {
			t.Fatalf("reason %s", reason)
		}
	}
}

func TestTaskVersionAllIsNotACode(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货", Version: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "换货", Version: "v1.1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", TaskInput{Phase: "requirement", Name: "结账", DoneWhen: "能结账"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-002", TaskInput{Phase: "requirement", Name: "换一件", DoneWhen: "能换"}); err != nil {
		t.Fatal(err)
	}
	all, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{Version: allVersions})
	if err != nil || all.Total != 2 {
		t.Fatalf("all %+v %v", all.Total, err)
	}
	one, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{Version: "v1.0"})
	if err != nil || one.Total != 1 || one.Items[0].Name != "结账" {
		t.Fatalf("one version %+v %v", one, err)
	}
	file, err := svc.ExportTasks(ctx, admin, "shop", TaskFilter{Version: allVersions})
	if err != nil || !strings.Contains(file, "结账") || !strings.Contains(file, "换一件") {
		t.Fatalf("export %q %v", file, err)
	}
}

func TestTaskListQueryAndSort(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货", Version: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", TaskInput{Phase: "requirement", Name: "结账", DoneWhen: "能结账"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", TaskInput{Phase: "requirement", Name: "写说明", DoneWhen: "写完"}); err != nil {
		t.Fatal(err)
	}
	all, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{})
	if err != nil || all.Total != 2 {
		t.Fatalf("all %+v %v", all, err)
	}
	found, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{Query: "结账"})
	if err != nil || found.Total != 1 || found.Items[0].Name != "结账" {
		t.Fatalf("query %+v %v", found, err)
	}
	byName, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{Sort: "name", Order: "asc"})
	if err != nil || len(byName.Items) != 2 || byName.Items[0].Name != "写说明" || byName.Items[1].Name != "结账" {
		t.Fatalf("sort %+v %v", byName.Items, err)
	}
	if _, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{Sort: "nope"}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("bad sort %v", err)
	}
	file, err := svc.ExportTasks(ctx, admin, "shop", TaskFilter{Query: "结账"})
	if err != nil || !strings.Contains(file, "结账") || strings.Contains(file, "写说明") {
		t.Fatalf("export %q %v", file, err)
	}
}
