package domain

import "testing"

func TestClosureRules(t *testing.T) {
	tasks := MemberGrants{CancelTasks: true}
	bugs := MemberGrants{CloseBugs: true}
	for _, tc := range []struct {
		role    Role
		grants  MemberGrants
		op      Closure
		allowed bool
	}{
		{RoleManager, MemberGrants{}, CloseBug, false},
		{RoleManager, MemberGrants{}, CancelTask, false},
		{RoleBusiness, bugs, CloseBug, false},
		{RoleGuest, tasks, CancelTask, false},
		{RoleTester, tasks, CloseBug, false},
		{RoleDeveloper, bugs, CancelTask, false},
		{RoleTester, bugs, CloseBug, true},
		{RoleDeveloper, tasks, CancelTask, true},
		{RoleManager, tasks, CancelTask, true},
		{RoleDeveloper, bugs, "approve", false},
	} {
		if (tc.grants.AllowClosure(tc.role, tc.op) == nil) != tc.allowed {
			t.Errorf("%+v", tc)
		}
	}
	for _, tc := range []struct {
		op     Closure
		status string
		ok     bool
	}{
		{CancelTask, "not_started", true}, {CancelTask, "in_progress", true}, {CancelTask, "pending_review", true},
		{CancelTask, "passed", false}, {CancelTask, "cancelled", false},
		{CloseBug, "active", false}, {CloseBug, "resolved", true}, {CloseBug, "closed", false},
	} {
		if (tc.op.CheckStatus(tc.status) == nil) != tc.ok {
			t.Errorf("%+v", tc)
		}
	}
}
