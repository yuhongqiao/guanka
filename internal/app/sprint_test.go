package app

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

func TestSprintsMethodologyAndBurndown(t *testing.T) {
	svc := newTestService(t)
	svc.SetNow(func() time.Time { return time.Date(2026, 11, 29, 9, 0, 0, 0, time.Local) })
	ctx := t.Context()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v2.0", Scope: "下一版"}); err != nil {
		t.Fatal(err)
	}
	devUser, err := svc.CreateUser(ctx, admin, "dev@example.com", "开发", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "dev@example.com", "developer"); err != nil {
		t.Fatal(err)
	}
	dev := Human(devUser.ID, SourceWeb)

	before, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Version: "v1.0", Name: "退货"})
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range before.Phases {
		if phase.Phase == "prototype" && phase.Status != string(domain.StatusNotStarted) {
			t.Fatalf("prototype before the setting = %s", phase.Status)
		}
	}
	saved, err := svc.UpdateMethodology(ctx, admin, "shop", Methodology{
		SkippedPhases: []string{"prototype", "design"}, SprintDays: 7, DigestEnabled: true, DigestAt: "09:30", ReviewRemindDays: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.SkippedPhases) != 2 || saved.SprintDays != 7 || !saved.DigestEnabled || saved.DigestAt != "09:30" {
		t.Fatalf("methodology = %+v", saved)
	}
	if _, err := svc.UpdateMethodology(ctx, dev, "shop", saved); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("developer settings: %v", err)
	}
	if _, err := svc.UpdateMethodology(ctx, admin, "shop", Methodology{SkippedPhases: []string{"development"}, SprintDays: 7, DigestAt: "09:00"}); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("bad phase: %v", err)
	}
	decisions, err := svc.ListDecisions(ctx, admin, "shop", 20, 0)
	if err != nil || decisions.Total != 1 || decisions.Items[0].Summary != "默认不做的阶段改为：原型、方案" {
		t.Fatalf("decision: %+v %v", decisions, err)
	}
	after, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Version: "v1.0", Name: "换货"})
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range after.Phases {
		switch phase.Phase {
		case "prototype", "design":
			if phase.Status != string(domain.StatusSkipped) {
				t.Fatalf("%s = %s", phase.Phase, phase.Status)
			}
		case "requirement":
			if phase.Status != string(domain.StatusInProgress) {
				t.Fatalf("requirement phase = %s", phase.Status)
			}
		}
	}

	hours := 5.0
	open, err := svc.CreateRequirementTask(ctx, admin, "shop", before.Code, TaskInput{Phase: "requirement", Name: "还没做", Estimate: &hours})
	if err != nil {
		t.Fatal(err)
	}
	done, err := svc.CreateRequirementTask(ctx, admin, "shop", before.Code, TaskInput{Phase: "requirement", Name: "做完了"})
	if err != nil {
		t.Fatal(err)
	}
	done, err = svc.ClaimTask(ctx, admin, "shop", done.Ref)
	if err != nil {
		t.Fatal(err)
	}
	done, err = svc.CompleteTask(ctx, admin, "shop", done.Ref, "命令通过")
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := svc.CreateRequirementTask(ctx, admin, "shop", before.Code, TaskInput{Phase: "requirement", Name: "取消"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CancelTask(ctx, admin, "shop", cancelled.Ref, cancelled.RowVersion, "不做了"); err != nil {
		t.Fatal(err)
	}
	laterReq, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Version: "v2.0", Name: "下一版"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.CreateRequirementTask(ctx, admin, "shop", laterReq.Code, TaskInput{Phase: "requirement", Name: "下一版任务"})
	if err != nil {
		t.Fatal(err)
	}
	bug, err := svc.ReportBug(ctx, admin, "shop", BugInput{Title: "算错了", Severity: 3, Version: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}

	created, err := svc.CreateSprint(ctx, admin, "shop", SprintInput{Version: "v1.0", Name: "第一周", Goal: "把退货做完"})
	if err != nil {
		t.Fatal(err)
	}
	if created.Code != "S1" || created.Status != "planning" || created.Version != "v1.0" {
		t.Fatalf("sprint = %+v", created)
	}
	if _, err := svc.CreateSprint(ctx, dev, "shop", SprintInput{Version: "v1.0", Name: "开发建的"}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("developer create: %v", err)
	}
	if _, err := svc.StartSprint(ctx, dev, "shop", created.ID.String(), created.RowVersion); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("developer start: %v", err)
	}
	plan, err := svc.ChangeSprintItems(ctx, dev, "shop", created.ID.String(), SprintItems{AddTasks: []uuid.UUID{open.ID, done.ID, cancelled.ID}, AddBugs: []uuid.UUID{bug.ID}})
	if err == nil {
		t.Fatal("cancelled task was accepted")
	}
	if !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("cancelled add: %v", err)
	}
	_ = plan
	if _, err := svc.ChangeSprintItems(ctx, dev, "shop", created.ID.String(), SprintItems{AddTasks: []uuid.UUID{other.ID}}); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("other version: %v", err)
	}
	plan, err = svc.ChangeSprintItems(ctx, dev, "shop", created.ID.String(), SprintItems{AddTasks: []uuid.UUID{open.ID, done.ID}, AddBugs: []uuid.UUID{bug.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if plan.EstimateHours != 5 || len(plan.Scheduled) != 3 {
		t.Fatalf("plan = %+v", plan)
	}
	sawRequirement := false
	for _, item := range plan.Scheduled {
		if item.Kind == "task" && item.Requirement == before.Code && item.RequirementName == "退货" {
			sawRequirement = true
		}
	}
	if !sawRequirement {
		t.Fatalf("plan items = %+v", plan.Scheduled)
	}
	started, err := svc.StartSprint(ctx, admin, "shop", created.ID.String(), created.RowVersion)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateSprint(ctx, admin, "shop", SprintInput{Version: "v1.0", Name: "第二周"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartSprint(ctx, admin, "shop", second.ID.String(), second.RowVersion); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("second active: %v", err)
	}
	startedPoints, err := svc.SprintBurndown(ctx, admin, "shop", started.ID.String())
	if err != nil || len(startedPoints) != 1 || startedPoints[0].Day != "2026-11-29" {
		t.Fatalf("start burndown = %+v %v", startedPoints, err)
	}
	current, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{Sprint: "current"})
	if err != nil || current.Total != 2 {
		t.Fatalf("current tasks = %+v %v", current, err)
	}
	if _, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{Sprint: "missing"}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("missing sprint: %v", err)
	}

	if err := svc.RecordBurndown(ctx, time.Date(2026, 11, 29, 15, 0, 0, 0, time.Local)); err != nil {
		t.Fatal(err)
	}
	points, err := svc.SprintBurndown(ctx, admin, "shop", started.ID.String())
	if err != nil || len(points) != 1 || points[0].Day != "2026-11-29" || points[0].RemainingTasks < 1 {
		t.Fatalf("burndown = %+v %v", points, err)
	}
	if err := svc.RecordBurndown(ctx, time.Date(2026, 11, 29, 1, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	points, err = svc.SprintBurndown(ctx, admin, "shop", started.ID.String())
	if err != nil || len(points) != 1 {
		t.Fatalf("second snapshot = %+v %v", points, err)
	}

	notes := "这周把退货讲清楚了"
	updated, err := svc.UpdateSprint(ctx, admin, "shop", started.ID.String(), SprintUpdate{
		ReviewNotes: &notes, Actions: strPtr("补退货说明\n补一张截图"), RowVersion: started.RowVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	closed, err := svc.CloseSprint(ctx, admin, "shop", started.ID.String(), "unscheduled", updated.RowVersion)
	if err != nil {
		t.Fatal(err)
	}
	if closed.Status != "closed" {
		t.Fatalf("closed = %+v", closed)
	}
	if _, err := svc.UpdateSprint(ctx, admin, "shop", closed.ID.String(), SprintUpdate{Name: strPtr("改名"), RowVersion: closed.RowVersion}); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("rename closed: %v", err)
	}
	again := "会后补了一句"
	if _, err := svc.UpdateSprint(ctx, admin, "shop", closed.ID.String(), SprintUpdate{ReviewNotes: &again, RowVersion: closed.RowVersion}); err != nil {
		t.Fatal(err)
	}
	tasks, err := svc.SprintActionsToTasks(ctx, admin, "shop", closed.ID.String())
	if err != nil || len(tasks) != 2 || tasks[0].Requirement != "" || tasks[0].Version != "v1.0" {
		t.Fatalf("actions = %+v %v", tasks, err)
	}
	left, err := svc.SprintPlan(ctx, admin, "shop", closed.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range left.Scheduled {
		if item.ID == open.ID {
			t.Fatal("the open task stayed in the closed sprint")
		}
		if item.ID == done.ID && item.Status != string(domain.TaskStatusPendingReview) {
			t.Fatalf("finished task = %+v", item)
		}
	}
	review, err := svc.SprintReview(ctx, admin, "shop", closed.ID.String())
	if err != nil || len(review.Tasks) != 1 || review.Tasks[0].ID != done.ID {
		t.Fatalf("review = %+v %v", review, err)
	}

	restarted, err := svc.StartSprint(ctx, admin, "shop", second.ID.String(), second.RowVersion)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChangeSprintItems(ctx, dev, "shop", restarted.ID.String(), SprintItems{AddTasks: []uuid.UUID{open.ID}}); err != nil {
		t.Fatal(err)
	}
	moved, err := svc.CloseSprint(ctx, admin, "shop", restarted.ID.String(), "next", restarted.RowVersion)
	if err != nil {
		t.Fatal(err)
	}
	if moved.Status != "closed" {
		t.Fatalf("moved = %+v", moved)
	}
	listed, err := svc.ListSprints(ctx, admin, "shop")
	if err != nil || listed.Total != 3 {
		t.Fatalf("sprints = %+v %v", listed, err)
	}
	var next Sprint
	for _, item := range listed.Items {
		if item.Code == "S3" {
			next = item
		}
	}
	if next.ID == uuid.Nil || next.Status != "planning" {
		t.Fatalf("next sprint missing: %+v", listed.Items)
	}
	held, err := svc.SprintPlan(ctx, admin, "shop", next.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range held.Scheduled {
		if item.ID == open.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("open task was not moved: %+v", held.Scheduled)
	}

	if _, err := svc.CancelTask(ctx, admin, "shop", other.Ref, other.RowVersion, "这版不做"); err != nil {
		t.Fatal(err)
	}
	later, err := svc.GetRequirement(ctx, admin, "shop", laterReq.Code)
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range domain.AllPhases() {
		row := phaseOf(later, string(phase))
		if row.Status != string(domain.StatusNotStarted) && row.Status != string(domain.StatusInProgress) {
			continue
		}
		later, err = svc.SkipPhase(ctx, admin, "shop", laterReq.Code, string(phase), PhaseChange{RowVersion: &row.RowVersion, Reason: "这版不做"})
		if err != nil {
			t.Fatalf("skip %s from %s: %v", phase, row.Status, err)
		}
	}
	if _, err := svc.UpdateVersion(ctx, admin, "shop", "v2.0", VersionInput{Status: "closed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateSprint(ctx, admin, "shop", SprintInput{Version: "v2.0", Name: "关掉的版本"}); !isCode(err, domain.CodeVersionClosed) {
		t.Fatalf("closed version: %v", err)
	}
}

func TestStartSprintRecordsTodaysBurndown(t *testing.T) {
	svc := newTestService(t)
	svc.SetNow(func() time.Time { return time.Date(2026, 11, 29, 9, 0, 0, 0, time.Local) })
	ctx := t.Context()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateSprint(ctx, admin, "shop", SprintInput{Version: "v1.0", Name: "第一周"})
	if err != nil {
		t.Fatal(err)
	}
	started, err := svc.StartSprint(ctx, admin, "shop", created.ID.String(), created.RowVersion)
	if err != nil {
		t.Fatal(err)
	}
	points, err := svc.SprintBurndown(ctx, admin, "shop", started.ID.String())
	if err != nil || len(points) != 1 || points[0].Day != "2026-11-29" || points[0].RemainingTasks != 0 {
		t.Fatalf("burndown = %+v %v", points, err)
	}
}
