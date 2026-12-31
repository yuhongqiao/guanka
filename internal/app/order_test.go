package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

func TestSameMomentTasksFollowNumbers(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 10; i++ {
		if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "需求"}); err != nil {
			t.Fatal(err)
		}
	}
	created, err := svc.CreateTasks(ctx, admin, "shop", []TaskDraft{
		{Requirement: "REQ-010", Input: TaskInput{Phase: "requirement", Name: "后一"}},
		{Requirement: "REQ-002", Input: TaskInput{Phase: "requirement", Name: "先一"}},
		{Version: "v1.0", Input: TaskInput{Phase: "requirement", Name: "版本级"}},
		{Requirement: "REQ-002", Input: TaskInput{Phase: "requirement", Name: "先二"}},
		{Requirement: "REQ-010", Input: TaskInput{Phase: "requirement", Name: "后二"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var early uuid.UUID
	for _, task := range created {
		if task.Ref == "REQ-010/T2" {
			early = task.ID
		}
	}
	if early == uuid.Nil {
		t.Fatalf("missing early task: %+v", created)
	}
	if _, err := svc.pool.Exec(ctx, `UPDATE task SET created_at = $1 WHERE id = $2`, time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC), early); err != nil {
		t.Fatal(err)
	}
	listed, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var refs []string
	for _, task := range listed.Items {
		refs = append(refs, task.Ref)
	}
	want := "REQ-010/T2 REQ-002/T1 REQ-002/T2 REQ-010/T1 v1.0/T1"
	if strings.Join(refs, " ") != want {
		t.Fatalf("tasks %s", strings.Join(refs, " "))
	}
	sprint, err := svc.CreateSprint(ctx, admin, "shop", SprintInput{Version: "v1.0", Name: "第一周"})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := svc.SprintPlan(ctx, admin, "shop", sprint.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	var planRefs []string
	for _, item := range plan.Unscheduled {
		if item.Kind != "task" {
			continue
		}
		if item.Requirement == "" {
			planRefs = append(planRefs, "v1.0/"+item.Code)
			continue
		}
		planRefs = append(planRefs, item.Requirement+"/"+item.Code)
	}
	if strings.Join(planRefs, " ") != want {
		t.Fatalf("sprint %s", strings.Join(planRefs, " "))
	}
}

func TestSameMomentCasesFollowNumbers(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 10; i++ {
		if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "需求"}); err != nil {
			t.Fatal(err)
		}
	}
	step := []CaseStep{{Action: "打开", Expected: "看到"}}
	first, err := svc.CreateCase(ctx, admin, "shop", CaseInput{Title: "后", Requirement: "REQ-010", Steps: step})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateCase(ctx, admin, "shop", CaseInput{Title: "先一", Requirement: "REQ-002", Steps: step})
	if err != nil {
		t.Fatal(err)
	}
	third, err := svc.CreateCase(ctx, admin, "shop", CaseInput{Title: "先二", Requirement: "REQ-002", Steps: step})
	if err != nil {
		t.Fatal(err)
	}
	same := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	later := same.Add(time.Hour)
	// The updated_at trigger would replace the value with clock_timestamp().
	if _, err := svc.pool.Exec(ctx, `ALTER TABLE test_case DISABLE TRIGGER set_updated_at`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.pool.Exec(ctx, `UPDATE test_case SET updated_at = $1 WHERE project_id = (SELECT id FROM project WHERE code = 'shop')`, same); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.pool.Exec(ctx, `UPDATE test_case SET updated_at = $1 WHERE id = $2`, later, third.ID); err != nil {
		t.Fatal(err)
	}
	asc, err := svc.ListCases(ctx, admin, "shop", CaseFilter{Sort: "updated", Order: "asc", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, item := range asc.Items {
		codes = append(codes, item.Requirement+"/"+item.Code)
	}
	if strings.Join(codes, " ") != "REQ-002/"+second.Code+" REQ-010/"+first.Code+" REQ-002/"+third.Code {
		t.Fatalf("asc %s", strings.Join(codes, " "))
	}
	desc, err := svc.ListCases(ctx, admin, "shop", CaseFilter{Sort: "updated", Order: "desc", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	codes = nil
	for _, item := range desc.Items {
		codes = append(codes, item.Requirement+"/"+item.Code)
	}
	if strings.Join(codes, " ") != "REQ-002/"+third.Code+" REQ-002/"+second.Code+" REQ-010/"+first.Code {
		t.Fatalf("desc %s", strings.Join(codes, " "))
	}
	byNumber, err := svc.ListCases(ctx, admin, "shop", CaseFilter{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if byNumber.Items[0].Code != third.Code || byNumber.Items[2].Code != first.Code {
		t.Fatalf("number order %+v", byNumber.Items)
	}
}

func TestPhaseApproverKeepsMemberIdentity(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	members, err := svc.ListMembers(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	var manager Member
	for _, member := range members.Items {
		if member.Role == string(domain.RoleManager) && member.Kind == "human" {
			manager = member
		}
	}
	if manager.ID == uuid.Nil || manager.UserID == nil {
		t.Fatalf("manager %+v", members.Items)
	}
	configs, err := svc.ListPhaseConfigs(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	var criteria []string
	for _, cfg := range configs {
		if cfg.Phase == "design" {
			criteria = cfg.Criteria
		}
	}
	updated, err := svc.UpdatePhaseConfig(ctx, admin, "shop", "design", "all", criteria, []uuid.UUID{*manager.UserID})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Approvers) != 1 || updated.Approvers[0].ID != manager.ID || updated.Approvers[0].Role != "manager" || updated.Approvers[0].UserID == nil || *updated.Approvers[0].UserID != *manager.UserID {
		t.Fatalf("updated %+v", updated.Approvers)
	}
	listed, err := svc.ListPhaseConfigs(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range listed {
		if cfg.Phase != "design" {
			continue
		}
		if len(cfg.Approvers) != 1 || cfg.Approvers[0].ID != manager.ID || cfg.Approvers[0].Role != "manager" {
			t.Fatalf("listed %+v", cfg.Approvers)
		}
		return
	}
	t.Fatal("design phase missing")
}

func TestVersionCloseAndReopenAreActions(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	listed, err := svc.ListVersions(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	if !containsAction(listed.Items[0].AllowedActions, "close") || containsAction(listed.Items[0].AllowedActions, "reopen") {
		t.Fatalf("open actions %v", listed.Items[0].AllowedActions)
	}
	closed, err := svc.UpdateVersion(ctx, admin, "shop", "v1.0", VersionInput{Status: "closed"})
	if err != nil {
		t.Fatal(err)
	}
	if !containsAction(closed.AllowedActions, "reopen") || containsAction(closed.AllowedActions, "close") {
		t.Fatalf("closed actions %v", closed.AllowedActions)
	}
}

func TestCaseSearchByModule(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "商店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"退货 POS", "开单"} {
		r, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: name, Version: "v1.0"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CreateCase(ctx, admin, "shop", CaseInput{Requirement: r.Code, Title: "确认金额", Steps: []CaseStep{{Action: "查看", Expected: "金额一致"}}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, search := range []string{"退货", "pos", "req-001"} {
		got, err := svc.ListCases(ctx, admin, "shop", CaseFilter{Search: search, Limit: 1})
		if err != nil || got.Total != 1 || len(got.Items) != 1 || got.Items[0].Code != "C-1" {
			t.Fatalf("search %q: %+v %v", search, got, err)
		}
	}
}
