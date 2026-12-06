package app

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestPrintPagesUseTheCompanyName(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Version: "v1.0", Name: "退货"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", "requirement", "all", []string{"能退"}, []uuid.UUID{admin.UserID}); err != nil {
		t.Fatal(err)
	}
	plain, err := svc.ExportDelivery(ctx, admin, "shop", "v1.0", "html")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain.Body), "南栈") {
		t.Fatalf("company line before it was set: %s", plain.Body)
	}
	review, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "对照了清单",
		Items: []ReviewRequestItem{{Requirement: "REQ-001", Links: []string{"https://example.com/return"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	form, err := svc.ReviewReport(ctx, admin, "shop", review.ID)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(form.Body), "南栈") {
		t.Fatalf("acceptance form named a company before it was set: %s", form.Body)
	}
	if err := svc.SaveGeneral(ctx, admin, GeneralInput{SystemName: "南栈", CompanyName: "南栈市集"}); err != nil {
		t.Fatal(err)
	}
	named, err := svc.ExportDelivery(ctx, admin, "shop", "v1.0", "html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(named.Body)
	if !strings.Contains(html, "<p>南栈市集</p>") || strings.Contains(html, "<p>南栈</p>") {
		t.Fatalf("delivery header %s", html)
	}
	csv, err := svc.ExportDelivery(ctx, admin, "shop", "v1.0", "csv")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(csv.Body), "南栈") {
		t.Fatalf("csv is not a letterhead: %s", csv.Body)
	}
	again, err := svc.ReviewReport(ctx, admin, "shop", review.ID)
	if err != nil {
		t.Fatal(err)
	}
	page := string(again.Body)
	if !strings.Contains(page, "<p>南栈市集</p>") || strings.Contains(page, "<p>南栈</p>") {
		t.Fatalf("acceptance header %s", page)
	}
}
