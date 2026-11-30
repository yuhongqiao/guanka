package domain

import "testing"

func TestDependencyRulesAllowAndDeny(t *testing.T) {
	statuses := []DependencyStatus{
		DependencyWaiting, DependencyReceived, DependencyDeveloping, DependencyIntegrating, DependencyDone, DependencyWont,
	}
	cases := []struct {
		name string
		got  *Violation
		code RuleCode
	}{
		{"manager edits", CanEditDependency(RoleManager, false), ""},
		{"developer edits", CanEditDependency(RoleDeveloper, false), ""},
		{"tester edits", CanEditDependency(RoleTester, false), ""},
		{"developer agent edits", CanEditDependency(RoleDeveloper, true), ""},
		{"business edits", CanEditDependency(RoleBusiness, false), CodeForbidden},
		{"guest edits", CanEditDependency(RoleGuest, false), CodeForbidden},
		{"business agent edits", CanEditDependency(RoleBusiness, true), CodeForbidden},

		{"human manager finishes", CanFinishDependency(RoleManager, false, DependencyDone), ""},
		{"human developer skips", CanFinishDependency(RoleDeveloper, false, DependencyWont), ""},
		{"human tester finishes", CanFinishDependency(RoleTester, false, DependencyDone), ""},
		{"agent finishes", CanFinishDependency(RoleDeveloper, true, DependencyDone), CodeForbidden},
		{"agent skips", CanFinishDependency(RoleManager, true, DependencyWont), CodeForbidden},
		{"business finishes", CanFinishDependency(RoleBusiness, false, DependencyDone), CodeForbidden},
		{"guest skips", CanFinishDependency(RoleGuest, false, DependencyWont), CodeForbidden},
		{"agent moves to integrating", CanFinishDependency(RoleDeveloper, true, DependencyIntegrating), ""},

		{"waiting to received", CanMoveDependency(DependencyReceived, "", ""), ""},
		{"integrating back to waiting", CanMoveDependency(DependencyWaiting, "", ""), ""},
		{"done with a check", CanMoveDependency(DependencyDone, "联调通过", ""), ""},
		{"done without a check", CanMoveDependency(DependencyDone, " ", ""), CodeEvidenceRequired},
		{"wont with a reason", CanMoveDependency(DependencyWont, "", "对方取消了接口"), ""},
		{"wont without a reason", CanMoveDependency(DependencyWont, "", " "), CodeReasonRequired},
		{"unknown status", CanMoveDependency(DependencyStatus("later"), "", ""), CodeStatusNotAllowed},

		{"same project link", CanLinkBlocker(true), ""},
		{"other project link", CanLinkBlocker(false), CodeStatusNotAllowed},
	}
	for _, from := range statuses {
		for _, to := range statuses {
			verify, reason := "", ""
			if to == DependencyDone {
				verify = "对过"
			}
			if to == DependencyWont {
				reason = "不做了"
			}
			cases = append(cases, struct {
				name string
				got  *Violation
				code RuleCode
			}{name: string(from) + " to " + string(to), got: CanMoveDependency(to, verify, reason), code: ""})
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.code == "" {
				if tc.got != nil {
					t.Fatalf("got %v", tc.got)
				}
				return
			}
			if tc.got == nil || tc.got.Code != tc.code {
				t.Fatalf("got %v, want %s", tc.got, tc.code)
			}
		})
	}
}

func TestDependencyDoesNotChangePhase(t *testing.T) {
	for _, status := range []Status{StatusNotStarted, StatusInProgress, StatusPendingReview, StatusPassed, StatusBlocked, StatusSkipped} {
		if got := PhaseAfterDependency(status); got != status {
			t.Fatalf("phase %s became %s", status, got)
		}
	}
}
