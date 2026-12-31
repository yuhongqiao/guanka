package domain

import (
	"testing"
	"time"
)

func TestGlobalRoleMatrix(t *testing.T) {
	for _, role := range AllGlobalRoles() {
		for _, action := range AllGlobalActions() {
			for _, everyone := range []bool{false, true} {
				got := AllowGlobal(role, action, everyone)
				if want := globalAllowed(role, action, everyone); (got == nil) != want {
					t.Errorf("AllowGlobal(%s, %s, %v) allowed=%v, want %v", role, action, everyone, got == nil, want)
				}
				if got != nil && got.Code != CodeForbidden {
					t.Errorf("AllowGlobal(%s, %s) code = %s", role, action, got.Code)
				}
			}
		}
	}
	if AllowGlobal("intern", GlobalViewOrg, false) == nil {
		t.Fatal("unknown role was allowed")
	}
	if AllowGlobal(GlobalAdmin, "dance", false) == nil {
		t.Fatal("unknown action was allowed")
	}
}

func globalAllowed(role GlobalRole, action GlobalAction, everyone bool) bool {
	switch action {
	case GlobalViewOrg, GlobalViewAllProjects, GlobalViewActivity, GlobalViewReports:
		return role == GlobalAdmin || role == GlobalManager
	case GlobalManageUsers, GlobalManageDept, GlobalManageSettings, GlobalManageProject:
		return role == GlobalAdmin
	case GlobalCreateProject:
		return role == GlobalAdmin || role == GlobalManager || (role == GlobalUser && everyone)
	default:
		return false
	}
}

func TestPasswordChangeGate(t *testing.T) {
	if !AllowsDuringPasswordChange("POST", "/api/me/password") {
		t.Fatal("password change must stay open")
	}
	if !AllowsDuringPasswordChange("POST", "/api/auth/logout") {
		t.Fatal("logout must stay open")
	}
	blocked := [][2]string{
		{"GET", "/api/auth/me"},
		{"GET", "/api/projects"},
		{"POST", "/api/users"},
		{"PATCH", "/api/me"},
		{"GET", "/api/me/password"},
	}
	for _, pair := range blocked {
		if AllowsDuringPasswordChange(pair[0], pair[1]) {
			t.Fatalf("%s %s was allowed", pair[0], pair[1])
		}
	}
}

func TestOwnAccountAndLastAdmin(t *testing.T) {
	if CanDisableSelf(true) == nil || CanDisableSelf(false) != nil {
		t.Fatal("only disabling yourself is refused")
	}
	if CanChangeOwnRole(true, GlobalUser) == nil || CanChangeOwnRole(true, GlobalAdmin) != nil {
		t.Fatal("an administrator cannot take their own role away")
	}
	if CanChangeOwnRole(false, GlobalUser) != nil {
		t.Fatal("changing someone else is not this rule")
	}
	if got := KeepLastAdmin(1, true); got == nil || got.Code != CodeLastAdmin {
		t.Fatalf("last admin = %v", got)
	}
	if KeepLastAdmin(2, true) != nil || KeepLastAdmin(1, false) != nil {
		t.Fatal("a spare administrator, or a change that keeps this one, is allowed")
	}
}

func TestDepartmentShape(t *testing.T) {
	if CanDeleteDepartment(false, false, false) != nil {
		t.Fatal("an empty department can be deleted")
	}
	if got := CanDeleteDepartment(true, false, false); got == nil || got.Code != CodeStatusNotAllowed {
		t.Fatalf("people = %v", got)
	}
	if got := CanDeleteDepartment(false, false, true); got == nil || got.Code != CodeDepartmentInUse {
		t.Fatalf("project link = %v", got)
	}
	if CanDeleteDepartment(false, true, false) == nil {
		t.Fatal("a child department blocks the delete")
	}
	if DepartmentDepthOK(5) != nil || DepartmentDepthOK(6) == nil {
		t.Fatal("depth stops at 5")
	}
}

func TestLoginLockUsesTheClock(t *testing.T) {
	start := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	var lock LoginLock
	for i := 1; i <= 4; i++ {
		lock = lock.Fail(start.Add(time.Duration(i) * time.Minute))
		if lock.Locked(start.Add(time.Duration(i) * time.Minute)) {
			t.Fatalf("locked after %d failures", i)
		}
	}
	lock = lock.Fail(start.Add(5 * time.Minute))
	if !lock.Locked(start.Add(5 * time.Minute)) {
		t.Fatal("the fifth failure should lock")
	}
	again := lock.Fail(start.Add(6 * time.Minute))
	if !again.Until.Equal(lock.Until) {
		t.Fatal("a failure during the lock must not move the deadline")
	}
	if lock.Locked(lock.Until) {
		t.Fatal("the lock ends at the deadline")
	}
	if !lock.Locked(lock.Until.Add(-time.Second)) {
		t.Fatal("still locked one second before the deadline")
	}

	late := LoginLock{}.Fail(start).Fail(start.Add(16 * time.Minute))
	if late.Failures != 1 || late.Locked(start.Add(16*time.Minute)) {
		t.Fatalf("a failure after the window starts over: %+v", late)
	}
	if cleared := lock.Clear(); cleared.Locked(start) || cleared.Failures != 0 {
		t.Fatal("clear forgets the lock")
	}
}
