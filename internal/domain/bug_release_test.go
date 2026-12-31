package domain

import "testing"

func TestCanReleaseBug(t *testing.T) {
	for _, c := range []struct {
		role       Role
		status     BugStatus
		resolution string
		want       bool
	}{
		{RoleManager, BugClosed, "fixed", true},
		{RoleDeveloper, BugResolved, "fixed", true},
		{RoleTester, BugResolved, "fixed", true},
		{RoleGuest, BugResolved, "fixed", false},
		{RoleDeveloper, BugActive, "", false},
		{RoleDeveloper, BugClosed, "duplicate", false},
		{RoleManager, BugResolved, "wontfix", false},
	} {
		if ok := CanReleaseBug(c.role, false, c.status, c.resolution) == nil; ok != c.want {
			t.Errorf("%+v: allowed=%v", c, ok)
		}
	}
}
