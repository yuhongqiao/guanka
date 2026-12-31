package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

func TestBugWorkflowBatches(t *testing.T) {
	ctx, svc := t.Context(), newTestService(t)
	manager := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, manager, "shop", "商店"); err != nil {
		t.Fatal(err)
	}
	dev := Human(mustUser(t, svc, manager, "dev@example.com", "开发", "developer").ID, SourceWeb)
	qa := Human(mustUser(t, svc, manager, "qa@example.com", "测试", "tester").ID, SourceWeb)
	for _, code := range []string{"v1", "v2"} {
		if _, err := svc.CreateVersion(ctx, manager, "shop", VersionInput{Code: code}); err != nil {
			t.Fatal(err)
		}
	}
	module, err := svc.SaveBugModule(ctx, manager, "shop", nil, "订单", 0)
	if err != nil {
		t.Fatal(err)
	}
	var changes []BugChange
	for _, title := range []string{"单价", "数量"} {
		b, err := svc.ReportBug(ctx, qa, "shop", BugInput{Title: title, Steps: "复现", Version: "v1"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ConfirmBug(ctx, qa, "shop", b.Code, b.RowVersion); !isCode(err, domain.CodeForbidden) {
			t.Fatalf("tester confirmation: %v", err)
		}
		confirmed, err := svc.ConfirmBug(ctx, dev, "shop", b.Code, b.RowVersion)
		if err != nil || confirmed.ConfirmedAt == "" || confirmed.ConfirmerName != "开发" || confirmed.Status != "active" {
			t.Fatalf("confirmation: %+v %v", confirmed, err)
		}
		if _, err := svc.ConfirmBug(ctx, dev, "shop", b.Code, b.RowVersion); !errors.Is(err, ErrConflict) {
			t.Fatalf("stale confirmation: %v", err)
		}
		changes = append(changes, BugChange{b.Code, confirmed.RowVersion})
	}
	if got, err := svc.ListBugs(ctx, qa, "shop", BugFilter{Confirmation: "confirmed"}); err != nil || got.Total != 2 {
		t.Fatalf("confirmed: %+v %v", got, err)
	}
	if _, err := svc.ListBugs(ctx, qa, "shop", BugFilter{Confirmation: "invalid"}); err == nil {
		t.Fatal("bad filter accepted")
	}
	changes[0], changes[1] = changes[1], changes[0]
	dup := []BugChange{changes[0], {Code: strings.ToLower(changes[0].Code), RowVersion: changes[0].RowVersion}}
	id, priority := module.ID.String(), 1
	if _, err := svc.UpdateBugs(ctx, qa, "shop", dup, &id, nil); err == nil {
		t.Fatal("accepted a duplicate bug in the same batch")
	}
	stale := append([]BugChange(nil), changes...)
	stale[1].RowVersion++
	if _, err := svc.UpdateBugs(ctx, qa, "shop", stale, &id, &priority); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale edit %v", err)
	}
	if _, err := svc.UpdateBugs(ctx, qa, "shop", changes, nil, nil); err == nil {
		t.Fatal("empty edit")
	}
	page, err := svc.UpdateBugs(ctx, qa, "shop", changes, &id, &priority)
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("edit: %+v %v", page, err)
	}
	for i, b := range page.Items {
		if b.Code != changes[i].Code || b.Priority != 1 || b.ModuleName != "订单" || b.Version != "v1" {
			t.Fatalf("edit %+v", b)
		}
		changes[i].RowVersion = b.RowVersion
	}
	for _, in := range []BugResolution{{Resolution: "fixed", FixedVersion: "missing"}, {Resolution: "deferred", FixedVersion: "v2"}} {
		if _, err := svc.ResolveBugs(ctx, dev, "shop", changes, in); err == nil {
			t.Fatal("bad fix version")
		}
	}
	resolved, err := svc.ResolveBugs(ctx, dev, "shop", changes, BugResolution{Resolution: "fixed", FixedVersion: "v2"})
	if err != nil {
		t.Fatal(err)
	}
	for i, b := range resolved.Items {
		if b.FixedVersion != "v2" || b.Version != "v1" || b.AssigneeID != qa.UserID.String() {
			t.Fatalf("resolved: %+v", b)
		}
		changes[i].RowVersion = b.RowVersion
	}
	if got, err := svc.ListBugs(ctx, qa, "shop", BugFilter{Version: "v1", FixedVersion: "v2"}); err != nil || got.Total != 2 {
		t.Fatalf("fix version: %+v %v", got, err)
	}
	csv, err := svc.ExportBugs(ctx, qa, "shop", BugFilter{FixedVersion: "v2"})
	if err != nil || strings.Count(csv, ",v2,开发,") != 2 {
		t.Fatalf("export: %s %v", csv, err)
	}
	if _, err := svc.CloseBugs(ctx, dev, "shop", changes); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("developer close: %v", err)
	}
	stale = append([]BugChange(nil), changes...)
	stale[1].RowVersion++
	if _, err := svc.CloseBugs(ctx, qa, "shop", stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("partial close: %v", err)
	}
	closed, err := svc.CloseBugs(ctx, qa, "shop", changes)
	if err != nil {
		t.Fatal(err)
	}
	for i, b := range closed.Items {
		changes[i].RowVersion = b.RowVersion
	}
	if _, err := svc.ReactivateBugs(ctx, qa, "shop", changes, " "); !isCode(err, domain.CodeReasonRequired) {
		t.Fatalf("blank reason: %v", err)
	}
	stale = append([]BugChange(nil), changes...)
	stale[1].RowVersion++
	if _, err := svc.ReactivateBugs(ctx, qa, "shop", stale, "失败"); !errors.Is(err, ErrConflict) {
		t.Fatalf("partial reopen: %v", err)
	}
	reopened, err := svc.ReactivateBugs(ctx, qa, "shop", changes, "复核失败")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range reopened.Items {
		if b.AssigneeID != dev.UserID.String() || b.FixedVersion != "" || b.ConfirmedAt != "" || b.Status != "active" || b.Activations != 1 {
			t.Fatalf("return: %+v", b)
		}
	}
	row := reopened.Items[0]
	again, err := svc.ResolveBug(ctx, dev, "shop", row.Code, BugResolution{Resolution: "fixed"}, row.RowVersion)
	if err != nil {
		t.Fatal(err)
	}
	members, err := svc.ListMembers(ctx, manager, "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members.Items {
		if m.UserID != nil && *m.UserID == dev.UserID {
			if _, err := svc.UpdateMember(ctx, manager, "shop", m.ID, "developer", "disabled"); err != nil {
				t.Fatal(err)
			}
		}
	}
	unassigned, err := svc.ReactivateBug(ctx, qa, "shop", again.Code, "回归失败", again.RowVersion)
	if err != nil || unassigned.AssigneeID != "" {
		t.Fatalf("departed: %+v %v", unassigned, err)
	}
}

func TestBugCopyAndConvert(t *testing.T) {
	ctx, svc := t.Context(), newTestService(t)
	svc.SetFiles(t.TempDir(), 1024)
	manager := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, manager, "shop", "商店"); err != nil {
		t.Fatal(err)
	}
	original, err := svc.RegisterRequirement(ctx, manager, "shop", RequirementInput{Name: "原需求", Pool: true})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.ReportBug(ctx, manager, "shop", BugInput{Title: "源问题", Requirement: original.Code, Steps: "**复现**", DueOn: "2027-01-01", UserID: &manager.UserID})
	if err != nil {
		t.Fatal(err)
	}
	file, err := svc.UploadAttachment(ctx, manager, "shop", "bug", b.ID, "screenshot.txt", "text/plain", strings.NewReader("view"))
	if err != nil {
		t.Fatal(err)
	}
	ref := BugChange{b.Code, b.RowVersion}
	guest := Human(mustUser(t, svc, manager, "guest@example.com", "访客", "guest").ID, SourceWeb)
	if _, err := svc.CopyBug(ctx, guest, "shop", ref, "另一个问题"); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("guest copy: %v", err)
	}
	if _, err := svc.ConvertBug(ctx, guest, "shop", ref, "新需求"); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("guest conversion: %v", err)
	}
	copied, err := svc.CopyBug(ctx, manager, "shop", ref, "另一个问题")
	if err != nil || copied.Steps != b.Steps || copied.Requirement != original.Code || copied.DueOn != "" || copied.AssigneeID != "" || copied.ID == b.ID {
		t.Fatalf("copy: %+v %v", copied, err)
	}
	req, err := svc.ConvertBug(ctx, manager, "shop", ref, "新需求")
	if err != nil || req.Version != "" || !strings.Contains(req.Body, b.Steps) || !strings.Contains(req.BodyHTML, "/projects/shop/bugs/BUG-1") {
		t.Fatalf("convert: %+v %v", req, err)
	}
	saved, err := svc.GetBug(ctx, manager, "shop", b.Code)
	if err != nil || saved.Requirement != original.Code || saved.ConvertedRequirement != req.Code || saved.Status != "active" {
		t.Fatalf("source: %+v %v", saved, err)
	}
	if _, err := svc.ConvertBug(ctx, manager, "shop", BugChange{b.Code, saved.RowVersion}, "再来一次"); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate conversion: %v", err)
	}
	if _, err := svc.CopyBug(ctx, manager, "shop", ref, "过期"); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale copy: %v", err)
	}
	if err := svc.SetBugDeleted(ctx, manager, "shop", b.Code, saved.RowVersion, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CopyBug(ctx, manager, "shop", ref, "已删除"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("trashed copy: %v", err)
	}
	for kind, id := range map[string]uuid.UUID{"bug": copied.ID, "requirement": req.ID} {
		files, err := svc.ListAttachments(ctx, manager, "shop", kind, id)
		if err != nil || files.Total != 1 || files.Items[0].ID == file.ID {
			t.Fatalf("%s: %+v %v", kind, files, err)
		}
		if _, data, err := svc.OpenAttachment(ctx, manager, "shop", files.Items[0].ID); err != nil || string(data) != "view" {
			t.Fatalf("%s: %s %v", kind, data, err)
		}
	}
}
