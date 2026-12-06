package app

import (
	"context"
	"testing"

	"guanka/internal/domain"
)

func TestBacklogRequirementStaysOutOfTheGates(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Version: "v1.0", Name: "退货"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.pool.Exec(ctx, `UPDATE requirement SET version_id = NULL WHERE id = $1`, req.ID); err != nil {
		t.Fatal(err)
	}

	_, err = svc.SkipPhase(ctx, admin, "shop", req.Code, "requirement", PhaseChange{RowVersion: &req.Phases[0].RowVersion, Reason: "先不做"})
	if !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("skip = %v", err)
	}
	_, err = svc.CreateRequirementTask(ctx, admin, "shop", req.Code, TaskInput{Phase: "development", Name: "写退货", DoneWhen: "能退"})
	if !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("task = %v", err)
	}
	_, err = svc.ReportBlocker(ctx, admin, "shop", BlockerInput{Summary: "等接口", Requirements: []string{req.Code}})
	if !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("blocker = %v", err)
	}
}
