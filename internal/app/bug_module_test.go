package app

import (
	"errors"
	"strings"
	"testing"

	"guanka/internal/domain"
)

func TestBugModuleScope(t *testing.T) {
	ctx, svc := t.Context(), newTestService(t)
	admin := bootAdmin(t, svc)
	for _, project := range []string{"shop", "other"} {
		if _, err := svc.CreateProject(ctx, admin, project, project); err != nil {
			t.Fatal(err)
		}
	}
	qa := Human(mustUser(t, svc, admin, "qa@example.com", "测试", "tester").ID, SourceWeb)
	mod, err := svc.SaveBugModule(ctx, admin, "shop", nil, "支付", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, actor := range []Actor{admin, qa} {
		list, err := svc.ListBugModules(ctx, actor, "shop")
		if err != nil || list.CanManage != (actor.UserID == admin.UserID) || len(list.Items) != 1 || list.Items[0] != mod {
			t.Fatalf("modules: %+v %v", list, err)
		}
	}
	if _, err := svc.ListBugModules(ctx, qa, "other"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("nonmember list: %v", err)
	}
	if _, err := svc.SaveBugModule(ctx, qa, "shop", nil, "外卖", 0); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("create: %v", err)
	}
	if _, err := svc.SaveBugModule(ctx, qa, "shop", &mod.ID, "改名", 1); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("rename: %v", err)
	}
	if err := svc.DeleteBugModule(ctx, qa, "shop", mod.ID, 1); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("delete: %v", err)
	}
	if _, err := svc.SaveBugModule(ctx, admin, "other", nil, mod.Name, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveBugModule(ctx, admin, "other", &mod.ID, "改名", 1); !errors.Is(err, ErrConflict) {
		t.Fatalf("cross-project rename: %v", err)
	}
	if err := svc.DeleteBugModule(ctx, admin, "other", mod.ID, 1); !errors.Is(err, ErrConflict) {
		t.Fatalf("cross-project delete: %v", err)
	}
	id := mod.ID.String()
	if _, err := svc.ReportBug(ctx, admin, "other", BugInput{Title: "越界", ModuleID: &id}); err == nil {
		t.Fatal("cross-project bug")
	}
	for _, in := range []BugInput{{Title: "旧问题"}, {Title: "未更新", ModuleID: &id}, {Title: "错误金额", ModuleID: &id, Severity: 1}, {Title: "多收款", ModuleID: &id, Severity: 1}} {
		if _, err := svc.ReportBug(ctx, qa, "shop", in); err != nil {
			t.Fatal(err)
		}
	}
	filter := BugFilter{ModuleID: id, Severity: "1", Open: true, Limit: 1, Offset: 1}
	page, err := svc.ListBugs(ctx, qa, "shop", filter)
	if err != nil || page.Total != 2 || len(page.Items) != 1 || page.Items[0].Code != "BUG-3" {
		t.Fatalf("page %+v %v", page, err)
	}
	csv, err := svc.ExportBugs(ctx, qa, "shop", filter)
	if err != nil || strings.Count(csv, "支付") != 2 || strings.Contains(csv, "旧问题") || strings.Contains(csv, "未更新") {
		t.Fatalf("csv %s %v", csv, err)
	}
	paused := "paused"
	if _, err := svc.PatchProject(ctx, admin, "shop", ProjectPatch{Status: &paused}); err != nil {
		t.Fatal(err)
	}
	if list, err := svc.ListBugModules(ctx, admin, "shop"); err != nil || list.CanManage {
		t.Fatalf("paused: %+v %v", list, err)
	}
	if _, err := svc.SaveBugModule(ctx, admin, "shop", nil, "暂停", 0); err == nil {
		t.Fatal("paused write")
	}
}
