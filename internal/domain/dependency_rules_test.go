package domain

import (
	"testing"
	"time"
)

func TestDependencyArrived(t *testing.T) {
	if !DependencyArrived(DependencyReceived) || !DependencyArrived(DependencyDone) {
		t.Fatal("arrived")
	}
	for _, status := range []DependencyStatus{DependencyWaiting, DependencyDeveloping, DependencyIntegrating, DependencyWont} {
		if DependencyArrived(status) {
			t.Fatalf("%s", status)
		}
	}
}

func TestDependencyOverdueDays(t *testing.T) {
	cases := []struct {
		name   string
		agreed string
		status DependencyStatus
		today  string
		want   int
	}{
		{"no date", "", DependencyWaiting, "2026-11-30", 0},
		{"zero date", "0001-01-01", DependencyWaiting, "2026-11-30", 0},
		{"the agreed day", "2026-11-30", DependencyWaiting, "2026-11-30", 0},
		{"tomorrow", "2026-12-01", DependencyIntegrating, "2026-11-30", 0},
		{"one day waiting", "2026-11-29", DependencyWaiting, "2026-11-30", 1},
		{"two days received", "2026-11-28", DependencyReceived, "2026-11-30", 2},
		{"developing", "2026-11-28", DependencyDeveloping, "2026-11-30", 2},
		{"integrating across a month", "2026-11-01", DependencyIntegrating, "2026-11-30", 29},
		{"across a year", "2026-12-31", DependencyWaiting, "2027-01-02", 2},
		{"done is not overdue", "2026-11-01", DependencyDone, "2026-11-30", 0},
		{"wont is not overdue", "2026-11-01", DependencyWont, "2026-11-30", 0},
		{"unknown status", "2026-11-01", DependencyStatus("later"), "2026-11-30", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var agreed *time.Time
			if tc.agreed != "" && tc.agreed != "0001-01-01" {
				parsed, err := time.Parse("2006-01-02", tc.agreed)
				if err != nil {
					t.Fatal(err)
				}
				agreed = &parsed
			}
			if tc.agreed == "0001-01-01" {
				zero := time.Time{}
				agreed = &zero
			}
			parsedToday, err := time.Parse("2006-01-02", tc.today)
			if err != nil {
				t.Fatal(err)
			}
			year, month, day := parsedToday.Date()
			today := time.Date(year, month, day, 15, 0, 0, 0, time.Local)
			if got := DependencyOverdue(agreed, tc.status, today); got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestDependencyDueSoon(t *testing.T) {
	cases := []struct {
		name   string
		agreed string
		status DependencyStatus
		today  string
		want   bool
	}{
		{"no date", "", DependencyWaiting, "2026-11-30", false},
		{"the agreed day", "2026-11-30", DependencyWaiting, "2026-11-30", true},
		{"in 3 days", "2026-12-03", DependencyIntegrating, "2026-11-30", true},
		{"in 4 days", "2026-12-04", DependencyWaiting, "2026-11-30", false},
		{"yesterday is overdue, not soon", "2026-11-29", DependencyWaiting, "2026-11-30", false},
		{"done today", "2026-11-30", DependencyDone, "2026-11-30", false},
		{"wont within 3 days", "2026-12-01", DependencyWont, "2026-11-30", false},
		{"unknown status", "2026-12-01", DependencyStatus("later"), "2026-11-30", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var agreed *time.Time
			if tc.agreed != "" {
				parsed, err := time.Parse("2006-01-02", tc.agreed)
				if err != nil {
					t.Fatal(err)
				}
				agreed = &parsed
			}
			parsedToday, err := time.Parse("2006-01-02", tc.today)
			if err != nil {
				t.Fatal(err)
			}
			year, month, day := parsedToday.Date()
			today := time.Date(year, month, day, 15, 0, 0, 0, time.Local)
			if got := DependencyDueSoon(agreed, tc.status, today); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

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
