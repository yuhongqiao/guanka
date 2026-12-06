package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

func TestLoginLockFollowsTheClockAndAnAdminCanUnlock(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	start := time.Date(2026, 11, 28, 9, 0, 0, 0, time.Local)
	svc.SetNow(func() time.Time { return start })
	admin := bootAdmin(t, svc)
	for i := 0; i < 4; i++ {
		if _, err := svc.Login(ctx, adminEmail, "wrong-password-1", "10.8.0.1"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if _, err := svc.Login(ctx, adminEmail, "wrong-password-1", "10.8.0.2"); !errors.Is(err, ErrAccountLocked) {
		t.Fatalf("fifth failure: %v", err)
	}
	if _, err := svc.Login(ctx, adminEmail, adminPass, "10.8.0.3"); !errors.Is(err, ErrAccountLocked) {
		t.Fatalf("right password while locked: %v", err)
	}
	svc.SetNow(func() time.Time { return start.Add(15 * time.Minute) })
	if _, err := svc.Login(ctx, adminEmail, adminPass, "10.8.0.4"); err != nil {
		t.Fatalf("after the lock: %v", err)
	}

	svc.SetNow(func() time.Time { return start.Add(time.Hour) })
	for i := 0; i < 5; i++ {
		_, _ = svc.Login(ctx, adminEmail, "wrong-password-1", "10.8.1."+string(rune('1'+i)))
	}
	if _, err := svc.Login(ctx, adminEmail, adminPass, "10.8.1.9"); !errors.Is(err, ErrAccountLocked) {
		t.Fatalf("locked again: %v", err)
	}
	users, err := svc.ListUsers(ctx, admin, UserQuery{})
	if err != nil || len(users.Items) != 1 || !users.Items[0].Locked {
		t.Fatalf("locked flag: %+v %v", users, err)
	}
	if _, err := svc.UpdateUser(ctx, admin, users.Items[0].ID, UserPatch{Unlock: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, adminEmail, adminPass, "10.8.1.10"); err != nil {
		t.Fatalf("unlocked: %v", err)
	}
}

func TestAccountListsTheProjectsAPersonCanOpen(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	person, err := svc.CreateAccount(ctx, admin, AccountInput{
		Email: "dev@example.com", Name: "开发", Password: otherPass, GlobalRole: "user",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", person.Email, "developer"); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetAccount(ctx, admin, person.ID)
	if err != nil || got.Email != person.Email {
		t.Fatalf("account: %+v %v", got, err)
	}
	projects, err := svc.ListAccountProjects(ctx, admin, person.ID)
	if err != nil || len(projects) != 1 || projects[0].ID == uuid.Nil || projects[0].Code != "shop" || projects[0].Role != "developer" || projects[0].Status != "active" {
		t.Fatalf("projects: %+v %v", projects, err)
	}
	if _, err := svc.GetAccount(ctx, Human(person.ID, SourceWeb), person.ID); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("a normal user cannot open the directory: %v", err)
	}
	if _, err := svc.ListAccountProjects(ctx, admin, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown person: %v", err)
	}
}

func TestLastAdminAndOwnAccount(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	me, err := svc.GetMe(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateUser(ctx, admin, me.ID, UserPatch{Status: strPtr("disabled")}); !isCode(err, domain.CodeLastAdmin) {
		t.Fatalf("disable the only admin: %v", err)
	}
	if _, err := svc.UpdateUser(ctx, admin, me.ID, UserPatch{GlobalRole: strPtr("user")}); !isCode(err, domain.CodeLastAdmin) {
		t.Fatalf("demote the only admin: %v", err)
	}
	other, err := svc.CreateAccount(ctx, admin, AccountInput{
		Email: "bo@example.com", Name: "Bo", Password: otherPass, GlobalRole: "admin",
	})
	if err != nil || !other.MustChangePassword || other.GlobalRole != "admin" {
		t.Fatalf("second admin: %+v %v", other, err)
	}
	if _, err := svc.UpdateUser(ctx, admin, me.ID, UserPatch{Status: strPtr("disabled")}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("disable yourself while another admin exists: %v", err)
	}
	if _, err := svc.UpdateUser(ctx, admin, me.ID, UserPatch{GlobalRole: strPtr("manager")}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("demote yourself: %v", err)
	}
	if _, err := svc.UpdateUser(ctx, admin, other.ID, UserPatch{GlobalRole: strPtr("user")}); err != nil {
		t.Fatalf("demote the spare admin: %v", err)
	}
}

func TestGlobalRoleInsideAProject(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersionTask(ctx, admin, "shop", "v1.0", TaskInput{Phase: "development", Name: "结账", DoneWhen: "能结账"}); err != nil {
		t.Fatal(err)
	}
	manager, err := svc.CreateAccount(ctx, admin, AccountInput{Email: "m@example.com", Name: "管", Password: otherPass, GlobalRole: "manager"})
	if err != nil {
		t.Fatal(err)
	}
	managerActor := Human(manager.ID, SourceWeb)
	listed, err := svc.ListProjects(ctx, managerActor, "")
	if err != nil || listed.Total != 1 || listed.Items[0].Code != "shop" {
		t.Fatalf("manager list: %+v %v", listed, err)
	}
	if _, err := svc.GetProject(ctx, managerActor, "shop"); err != nil {
		t.Fatalf("manager view: %v", err)
	}
	if _, err := svc.UpdateProject(ctx, managerActor, "shop", "新名字"); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("manager rename: %v", err)
	}
	person, err := svc.CreateUser(ctx, admin, "p@example.com", "普", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetProject(ctx, Human(person.ID, SourceWeb), "shop"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("user view: %v", err)
	}
	if _, err := svc.CreateProject(ctx, Human(person.ID, SourceWeb), "other", "别的"); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("user create: %v", err)
	}
	if err := svc.PutSettings(ctx, admin, SettingAccess, map[string]any{"allowEveryone": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, Human(person.ID, SourceWeb), "other", "别的"); err != nil {
		t.Fatalf("user create when allowed: %v", err)
	}

	boss, err := svc.CreateAccount(ctx, admin, AccountInput{Email: "boss@example.com", Name: "总", Password: otherPass, GlobalRole: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	bossActor := Human(boss.ID, SourceWeb)
	if _, err := svc.UpdateProject(ctx, bossActor, "shop", "门店收银"); err != nil {
		t.Fatalf("outside admin rename: %v", err)
	}
	if _, err := svc.ClaimTask(ctx, bossActor, "shop", "v1.0/T1"); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("outside admin claim: %v", err)
	}
}

func TestDepartmentsBatchProfileAndCompanyActivity(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	root, err := svc.CreateDepartment(ctx, admin, DepartmentInput{Name: "公司", SortOrder: 1})
	if err != nil {
		t.Fatal(err)
	}
	parent := root.ID
	var leaf uuid.UUID
	for i := 2; i <= 5; i++ {
		next, err := svc.CreateDepartment(ctx, admin, DepartmentInput{Name: "层" + string(rune('0'+i)), ParentID: &parent})
		if err != nil {
			t.Fatalf("level %d: %v", i, err)
		}
		leaf = next.ID
		parent = next.ID
	}
	if _, err := svc.CreateDepartment(ctx, admin, DepartmentInput{Name: "太深", ParentID: &parent}); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("sixth level: %v", err)
	}
	if err := svc.DeleteDepartment(ctx, admin, root.ID); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("delete a parent: %v", err)
	}
	if err := svc.DeleteDepartment(ctx, admin, leaf); err != nil {
		t.Fatalf("delete a leaf: %v", err)
	}
	made, err := svc.CreateAccount(ctx, admin, AccountInput{
		Email: "dev@example.com", Name: "开发", Password: otherPass, DepartmentID: &root.ID, JobTitle: "工程师",
	})
	if err != nil || made.DepartmentName != "公司" {
		t.Fatalf("account: %+v %v", made, err)
	}
	if err := svc.DeleteDepartment(ctx, admin, root.ID); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("delete a department with a person: %v", err)
	}

	lines, err := svc.BatchCreateUsers(ctx, admin, otherPass, "姓名,邮箱,部门\n甲,jia@example.com,公司\n坏,not-an-email,公司\n乙,yi@example.com,没有")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 3 || !lines[0].OK || lines[1].Code != "BAD_LINE" || lines[2].Code != "DEPARTMENT_NOT_FOUND" {
		t.Fatalf("batch: %+v", lines)
	}
	logged, err := svc.Login(ctx, "jia@example.com", otherPass, "10.4.0.1")
	if err != nil || !logged.User.MustChangePassword {
		t.Fatalf("batch login: %+v %v", logged.User, err)
	}

	first := mustLogin(t, svc, adminEmail, adminPass, "10.4.0.2")
	second := mustLogin(t, svc, adminEmail, adminPass, "10.4.0.3")
	if err := svc.ChangePassword(ctx, first.UserActor(), "nope-nope-nope", otherPass, first.Token); err == nil {
		t.Fatal("wrong current password was accepted")
	}
	if err := svc.ChangePassword(ctx, first.UserActor(), adminPass, otherPass, first.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CurrentUser(ctx, second.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("other session: %v", err)
	}
	if _, err := svc.CurrentUser(ctx, first.Token); err != nil {
		t.Fatalf("current session: %v", err)
	}
	if _, err := svc.UpdateProfile(ctx, first.UserActor(), ProfileInput{Name: "Ada", Phone: "1", JobTitle: "负责人", EmailNotify: false}); err != nil {
		t.Fatal(err)
	}

	manager, err := svc.CreateAccount(ctx, admin, AccountInput{Email: "lead@example.com", Name: "领", Password: otherPass, GlobalRole: "manager"})
	if err != nil {
		t.Fatal(err)
	}
	feed, err := svc.ListCompanyActivity(ctx, Human(manager.ID, SourceWeb), CompanyFilter{})
	if err != nil || feed.Total == 0 {
		t.Fatalf("company feed: %+v %v", feed, err)
	}
	if _, err := svc.ListCompanyActivity(ctx, Human(made.ID, SourceWeb), CompanyFilter{}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("user feed: %v", err)
	}
	if _, err := svc.ListDepartments(ctx, Human(made.ID, SourceWeb)); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("user departments: %v", err)
	}
}

func TestBatchLineCodes(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	company, err := svc.CreateDepartment(ctx, admin, DepartmentInput{Name: "公司"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateDepartment(ctx, admin, DepartmentInput{Name: "市场"}); err != nil {
		t.Fatal(err)
	}
	// The same name can sit under another parent. The import cannot tell which one.
	if _, err := svc.CreateDepartment(ctx, admin, DepartmentInput{Name: "市场", ParentID: &company.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateAccount(ctx, admin, AccountInput{Email: "old@example.com", Name: "旧", Password: otherPass}); err != nil {
		t.Fatal(err)
	}
	lines, err := svc.BatchCreateUsers(ctx, admin, otherPass, "只有名字\n乙,yi@example.com,没有\n丙,bing@example.com,市场\n丁,old@example.com,公司")
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		email string
		code  string
	}{
		{"", "BAD_LINE"},
		{"yi@example.com", "DEPARTMENT_NOT_FOUND"},
		{"bing@example.com", "DEPARTMENT_AMBIGUOUS"},
		{"old@example.com", "ALREADY_EXISTS"},
	}
	if len(lines) != len(want) {
		t.Fatalf("lines: %+v", lines)
	}
	for i, item := range want {
		if lines[i].OK || lines[i].Email != item.email || lines[i].Code != item.code {
			t.Fatalf("line %d: %+v", i+1, lines[i])
		}
	}
}

func TestUserListFilters(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	dept, err := svc.CreateDepartment(ctx, admin, DepartmentInput{Name: "研发"})
	if err != nil {
		t.Fatal(err)
	}
	dev, err := svc.CreateAccount(ctx, admin, AccountInput{
		Email: "dev-filter@example.com", Name: "百分号%甲", Password: otherPass,
		DepartmentID: &dept.ID, GlobalRole: "user",
	})
	if err != nil {
		t.Fatal(err)
	}
	lead, err := svc.CreateAccount(ctx, admin, AccountInput{
		Email: "lead-filter@example.com", Name: "乙", Password: otherPass, GlobalRole: "manager",
	})
	if err != nil {
		t.Fatal(err)
	}
	byName, err := svc.ListUsers(ctx, admin, UserQuery{Text: "百分号"})
	if err != nil || len(byName.Items) != 1 || byName.Items[0].ID != dev.ID {
		t.Fatalf("name: %+v %v", byName, err)
	}
	byEmail, err := svc.ListUsers(ctx, admin, UserQuery{Text: "lead-filter@"})
	if err != nil || len(byEmail.Items) != 1 || byEmail.Items[0].ID != lead.ID {
		t.Fatalf("email: %+v %v", byEmail, err)
	}
	byDept, err := svc.ListUsers(ctx, admin, UserQuery{DepartmentID: &dept.ID})
	if err != nil || len(byDept.Items) != 1 || byDept.Items[0].ID != dev.ID {
		t.Fatalf("department: %+v %v", byDept, err)
	}
	byRole, err := svc.ListUsers(ctx, admin, UserQuery{Role: "manager"})
	if err != nil || len(byRole.Items) != 1 || byRole.Items[0].ID != lead.ID {
		t.Fatalf("role: %+v %v", byRole, err)
	}
	wild, err := svc.ListUsers(ctx, admin, UserQuery{Text: "%"})
	if err != nil || len(wild.Items) != 1 || wild.Items[0].ID != dev.ID {
		t.Fatalf("percent: %+v %v", wild, err)
	}
	first, err := svc.ListUsers(ctx, admin, UserQuery{Limit: 1})
	if err != nil || len(first.Items) != 1 || first.Total < 3 {
		t.Fatalf("page: %+v %v", first, err)
	}
	second, err := svc.ListUsers(ctx, admin, UserQuery{Limit: 1, Offset: 1})
	if err != nil || len(second.Items) != 1 || second.Items[0].ID == first.Items[0].ID || second.Total != first.Total {
		t.Fatalf("next page: %+v %v", second, err)
	}
	if _, err := svc.ListUsers(ctx, admin, UserQuery{Role: "guest"}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("bad role: %v", err)
	}
	if _, err := svc.ListUsers(ctx, Human(dev.ID, SourceWeb), UserQuery{}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("user list: %v", err)
	}

	disabled := "disabled"
	if _, err := svc.UpdateUser(ctx, admin, dev.ID, UserPatch{Status: &disabled}); err != nil {
		t.Fatal(err)
	}
	off, err := svc.ListUsers(ctx, admin, UserQuery{Status: "disabled"})
	if err != nil || len(off.Items) != 1 || off.Items[0].ID != dev.ID {
		t.Fatalf("disabled: %+v %v", off, err)
	}
	for i := 0; i < 5; i++ {
		_, err := svc.Login(ctx, "lead-filter@example.com", "wrong-password-1", "10.7.0."+string(rune('1'+i)))
		if err != nil && !errors.Is(err, ErrInvalidCredentials) && !errors.Is(err, ErrAccountLocked) {
			t.Fatalf("lock attempt %d: %v", i, err)
		}
	}
	locked, err := svc.ListUsers(ctx, admin, UserQuery{Status: "locked"})
	if err != nil || len(locked.Items) != 1 || locked.Items[0].ID != lead.ID {
		t.Fatalf("locked: %+v %v", locked, err)
	}
	active, err := svc.ListUsers(ctx, admin, UserQuery{Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range active.Items {
		if item.ID == dev.ID || item.ID == lead.ID {
			t.Fatalf("active included %s", item.Email)
		}
	}

	if _, err := svc.CreateProject(ctx, admin, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	feed, err := svc.ListCompanyActivity(ctx, admin, CompanyFilter{Project: "shop"})
	if err != nil || feed.Total == 0 || feed.Items[0].Project != "shop" {
		t.Fatalf("project feed: %+v %v", feed, err)
	}
	if _, err := svc.ListCompanyActivity(ctx, admin, CompanyFilter{Project: "missing"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing project: %v", err)
	}
	mine, err := svc.ListCompanyActivity(ctx, admin, CompanyFilter{UserID: &admin.UserID})
	if err != nil || mine.Total == 0 {
		t.Fatalf("person feed: %+v %v", mine, err)
	}
	quiet, err := svc.ListCompanyActivity(ctx, admin, CompanyFilter{UserID: &dev.ID})
	if err != nil || quiet.Total != 0 {
		t.Fatalf("quiet person: %+v %v", quiet, err)
	}
}
