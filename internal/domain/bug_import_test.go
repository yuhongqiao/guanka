package domain

import (
	"testing"
	"time"
)

func TestBugHistory(t *testing.T) {
	start := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	fix, closeAt, now := start.Add(time.Hour), start.Add(2*time.Hour), start.Add(3*time.Hour)
	for _, tc := range []struct {
		name string
		h    BugHistory
		ok   bool
	}{
		{"open", BugHistory{Status: "active", CreatedAt: start}, true},
		{"resolved", BugHistory{Status: "resolved", CreatedAt: start, Resolution: "fixed", ResolvedAt: &fix, FixedVersion: "v1"}, true},
		{"closed", BugHistory{Status: "closed", CreatedAt: start, Resolution: "duplicate", DuplicateOf: "BUG-1", ResolvedAt: &fix, ClosedAt: &closeAt}, true},
		{"unknown", BugHistory{Status: "draft", CreatedAt: start}, false},
		{"future", BugHistory{Status: "active", CreatedAt: now.Add(time.Hour)}, false},
		{"missing time", BugHistory{Status: "active"}, false},
		{"open with fix", BugHistory{Status: "active", CreatedAt: start, Resolution: "fixed"}, false},
		{"before reporting", BugHistory{Status: "resolved", CreatedAt: fix, Resolution: "fixed", ResolvedAt: &start}, false},
		{"no target", BugHistory{Status: "resolved", CreatedAt: start, Resolution: "duplicate", ResolvedAt: &fix}, false},
		{"wrong version", BugHistory{Status: "resolved", CreatedAt: start, Resolution: "external", ResolvedAt: &fix, FixedVersion: "v1"}, false},
		{"missing closure", BugHistory{Status: "closed", CreatedAt: start, Resolution: "fixed", ResolvedAt: &fix}, false},
		{"reversed times", BugHistory{Status: "closed", CreatedAt: start, Resolution: "fixed", ResolvedAt: &closeAt, ClosedAt: &fix}, false},
	} {
		if msg := tc.h.Validate(now); (msg == "") != tc.ok {
			t.Errorf("%s: %s", tc.name, msg)
		}
	}
}

func TestAllowBugImport(t *testing.T) {
	for _, tc := range []struct {
		role                          Role
		grant, closeGrant, closed, ok bool
	}{
		{RoleDeveloper, false, true, true, false}, {RoleDeveloper, true, false, true, false},
		{RoleDeveloper, true, false, false, true}, {RoleTester, true, true, true, true},
		{RoleGuest, true, true, false, false}, {RoleBusiness, true, true, true, false},
		{RoleManager, false, false, false, false}, {RoleManager, true, true, true, true},
	} {
		g := MemberGrants{ImportBugs: tc.grant, CloseBugs: tc.closeGrant}
		if (g.AllowBugImport(tc.role, tc.closed) == nil) != tc.ok {
			t.Error(tc)
		}
	}
}
