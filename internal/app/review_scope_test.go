package app

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

func TestRequestReviewNamesWhyItCannotStart(t *testing.T) {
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
	ask := ReviewRequest{
		Version: "v1.0", Phase: "requirement",
		Items: []ReviewRequestItem{{Requirement: "REQ-001"}},
	}
	_, err := svc.RequestReview(ctx, admin, "shop", ask)
	if !isCode(err, domain.CodeNoApprover) {
		t.Fatalf("no approver: %v", err)
	}

	if _, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", TaskInput{Phase: "requirement", Name: "写标准"}); err != nil {
		t.Fatal(err)
	}
	configs, err := svc.ListPhaseConfigs(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	var criteria []string
	for _, cfg := range configs {
		if cfg.Phase == "requirement" {
			criteria = cfg.Criteria
		}
	}
	if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", "requirement", "all", criteria, []uuid.UUID{admin.UserID}); err != nil {
		t.Fatal(err)
	}
	_, err = svc.RequestReview(ctx, admin, "shop", ask)
	var violation *domain.Violation
	if !errors.As(err, &violation) || violation.Code != domain.CodeReviewScopeNotReady {
		t.Fatalf("unfinished task: %v", err)
	}
	found := false
	for _, detail := range violation.Details {
		if detail.Location == "REQ-001/T1" && detail.Message == "task_unfinished" {
			found = true
		}
	}
	if !found {
		t.Fatalf("details = %+v", violation.Details)
	}
}
