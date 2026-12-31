package domain

import (
	"strings"
	"testing"
)

func TestBugRulesAllowAndDeny(t *testing.T) {
	resolutions := []string{"fixed", "wontfix", "duplicate", "by_design", "not_repro", "deferred", "external"}
	cases := []struct {
		name string
		got  *Violation
		code RuleCode
	}{
		{"manager trashes", CanTrashBug(RoleManager, false, false), ""},
		{"reporter trashes", CanTrashBug(RoleBusiness, false, true), ""},
		{"other tester", CanTrashBug(RoleTester, false, false), CodeForbidden},
		{"guest reporter", CanTrashBug(RoleGuest, false, true), CodeForbidden},
		{"agent manager", CanTrashBug(RoleManager, true, true), CodeForbidden},
		{"guest reports", CanReportBug(RoleGuest, false), CodeForbidden},
		{"business reports", CanReportBug(RoleBusiness, false), ""},
		{"developer reports", CanReportBug(RoleDeveloper, false), ""},
		{"tester reports", CanReportBug(RoleTester, false), ""},
		{"manager reports", CanReportBug(RoleManager, false), ""},
		{"guest agent reports", CanReportBug(RoleGuest, true), CodeForbidden},
		{"business agent reports", CanReportBug(RoleBusiness, true), ""},
		{"developer agent reports", CanReportBug(RoleDeveloper, true), ""},

		{"manager confirms", CanConfirmBug(RoleManager, BugActive, false), ""},
		{"developer confirms", CanConfirmBug(RoleDeveloper, BugActive, false), ""},
		{"tester cannot confirm for development", CanConfirmBug(RoleTester, BugActive, false), CodeForbidden},
		{"confirmed already", CanConfirmBug(RoleDeveloper, BugActive, true), CodeStatusNotAllowed},
		{"resolved cannot confirm", CanConfirmBug(RoleDeveloper, BugResolved, false), CodeStatusNotAllowed},
		{"edit active", CanEditBug(BugActive), ""},
		{"edit resolved", CanEditBug(BugResolved), CodeStatusNotAllowed},
		{"edit closed", CanEditBug(BugClosed), CodeStatusNotAllowed},

		{"assign active member", CanAssignBug(BugActive, true), ""},
		{"assign active outsider", CanAssignBug(BugActive, false), CodeForbidden},
		{"assign resolved member", CanAssignBug(BugResolved, true), CodeStatusNotAllowed},
		{"assign closed member", CanAssignBug(BugClosed, true), CodeStatusNotAllowed},

		{"developer resolves", CanResolveBug(RoleDeveloper, false, BugActive, "fixed", false), ""},
		{"tester resolves", CanResolveBug(RoleTester, false, BugActive, "fixed", false), ""},
		{"manager resolves", CanResolveBug(RoleManager, false, BugActive, "fixed", false), ""},
		{"developer agent resolves", CanResolveBug(RoleDeveloper, true, BugActive, "fixed", false), ""},
		{"business resolves", CanResolveBug(RoleBusiness, false, BugActive, "fixed", false), CodeForbidden},
		{"guest resolves", CanResolveBug(RoleGuest, false, BugActive, "fixed", false), CodeForbidden},
		{"business agent resolves", CanResolveBug(RoleBusiness, true, BugActive, "fixed", false), CodeForbidden},
		{"resolve a resolved bug", CanResolveBug(RoleDeveloper, false, BugResolved, "fixed", false), CodeStatusNotAllowed},
		{"resolve a closed bug", CanResolveBug(RoleDeveloper, false, BugClosed, "fixed", false), CodeStatusNotAllowed},
		{"resolution missing", CanResolveBug(RoleDeveloper, false, BugActive, " ", false), CodeReasonRequired},
		{"resolution unknown", CanResolveBug(RoleDeveloper, false, BugActive, "later", false), CodeReasonRequired},
		{"duplicate without the other bug", CanResolveBug(RoleDeveloper, false, BugActive, "duplicate", false), CodeReasonRequired},
		{"duplicate with the other bug", CanResolveBug(RoleDeveloper, false, BugActive, "duplicate", true), ""},
		{"fixed names another bug", CanResolveBug(RoleDeveloper, false, BugActive, "fixed", true), CodeStatusNotAllowed},

		{"agent manager closes", CanCloseBug(RoleManager, true, BugResolved, true), CodeForbidden},
		{"agent tester closes", CanCloseBug(RoleTester, true, BugResolved, false), CodeForbidden},
		{"agent closes an active bug", CanCloseBug(RoleDeveloper, true, BugActive, true), CodeForbidden},
		{"manager closes", CanCloseBug(RoleManager, false, BugResolved, false), ""},
		{"tester closes someone else's", CanCloseBug(RoleTester, false, BugResolved, false), ""},
		{"developer closes their own", CanCloseBug(RoleDeveloper, false, BugResolved, true), ""},
		{"developer closes someone else's", CanCloseBug(RoleDeveloper, false, BugResolved, false), CodeForbidden},
		{"business closes their own", CanCloseBug(RoleBusiness, false, BugResolved, true), ""},
		{"business closes someone else's", CanCloseBug(RoleBusiness, false, BugResolved, false), CodeForbidden},
		{"guest reporter closes", CanCloseBug(RoleGuest, false, BugResolved, true), CodeForbidden},
		{"close an active bug", CanCloseBug(RoleManager, false, BugActive, false), CodeStatusNotAllowed},
		{"close a closed bug", CanCloseBug(RoleManager, false, BugClosed, false), CodeStatusNotAllowed},

		{"reactivate resolved", CanReactivateBug(BugResolved, "还在"), ""},
		{"reactivate closed", CanReactivateBug(BugClosed, "还在"), ""},
		{"reactivate active", CanReactivateBug(BugActive, "还在"), CodeStatusNotAllowed},
		{"reactivate without a reason", CanReactivateBug(BugResolved, "  "), CodeReasonRequired},

		{"testing blocked", SevereBugsBlock(PhaseTesting, []string{"BUG-1"}), CodeOpenSevereBugs},
		{"release blocked", SevereBugsBlock(PhaseRelease, []string{"BUG-2", "BUG-9"}), CodeOpenSevereBugs},
		{"development is not blocked", SevereBugsBlock(PhaseDevelopment, []string{"BUG-1"}), ""},
		{"requirement is not blocked", SevereBugsBlock(PhaseRequirement, []string{"BUG-1"}), ""},
		{"testing with none open", SevereBugsBlock(PhaseTesting, nil), ""},
		{"release with none open", SevereBugsBlock(PhaseRelease, nil), ""},
	}
	for _, resolution := range resolutions {
		code := RuleCode("")
		named := resolution == "duplicate"
		cases = append(cases, struct {
			name string
			got  *Violation
			code RuleCode
		}{resolution, CanResolveBug(RoleDeveloper, false, BugActive, resolution, named), code})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if codeOf(tc.got) != tc.code {
				t.Fatalf("got %s, want %s", codeOf(tc.got), tc.code)
			}
		})
	}
	blocked := SevereBugsBlock(PhaseTesting, []string{"BUG-2", "BUG-9"})
	if blocked == nil || !strings.Contains(blocked.Message, "BUG-2") || !strings.Contains(blocked.Message, "BUG-9") {
		t.Fatalf("message %v", blocked)
	}
}
