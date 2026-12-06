package app

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestLookupCodes(t *testing.T) {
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
	task, err := svc.CreateRequirementTask(ctx, admin, "shop", req.Code, TaskInput{
		Phase: "requirement", Name: "步骤", DoneWhen: "能退",
	})
	if err != nil {
		t.Fatal(err)
	}
	project, err := svc.GetProject(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	if project.MyRole != "manager" {
		t.Fatalf("my role = %q", project.MyRole)
	}
	versions, err := svc.ListVersions(ctx, admin, "shop")
	if err != nil || len(versions.Items) == 0 {
		t.Fatal(err)
	}
	if _, err := svc.pool.Exec(ctx, `
		INSERT INTO bug (project_id, number, code, title, severity, reporter_kind, reporter_user_id)
		VALUES ($1, 3, 'BUG-3', '金额为负', 2, 'human', $2)`, project.ID, admin.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.pool.Exec(ctx, `
		INSERT INTO test_case (project_id, number, code, title) VALUES ($1, 5, 'C-5', '退货')`, project.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.pool.Exec(ctx, `
		INSERT INTO test_run (project_id, number, code, name, version_id, owner_id)
		VALUES ($1, 2, 'TR-2', '第一轮', $2, $3)`, project.ID, versions.Items[0].ID, admin.UserID); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		code, kind, path string
	}{
		{req.Code, "requirement", "/projects/shop/requirements/" + req.Code},
		{req.Code + "/" + task.Code, "task", "/projects/shop/requirements/" + req.Code + "?task=" + task.Code},
		{"bug-3", "bug", "/projects/shop/bugs/BUG-3"},
		{"c-5", "case", "/projects/shop/cases/C-5"},
		{"tr-2", "run", "/projects/shop/test-runs/TR-2"},
	}
	for _, tt := range cases {
		hit, err := svc.Lookup(ctx, admin, "shop", tt.code)
		if err != nil || hit.Kind != tt.kind || hit.Path != tt.path {
			t.Fatalf("lookup %s = %#v %v", tt.code, hit, err)
		}
	}
	if _, err := svc.Lookup(ctx, admin, "shop", ""); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("empty: %v", err)
	}
	if _, err := svc.Lookup(ctx, admin, "shop", "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := svc.Lookup(ctx, admin, "shop", "BUG-9"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing bug: %v", err)
	}
	other := Human(uuid.New(), SourceWeb)
	if _, err := svc.Lookup(ctx, other, "shop", req.Code); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outsider: %v", err)
	}
}
