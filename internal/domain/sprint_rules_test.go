package domain

import "testing"

func TestSprintRules(t *testing.T) {
	tests := []struct {
		name string
		got  *Violation
		want RuleCode
	}{
		{"create in an open version", CanCreateSprint(false), ""},
		{"create in a closed version", CanCreateSprint(true), CodeVersionClosed},

		{"start a planned sprint", CanStartSprint(SprintPlanning, false), ""},
		{"start an active sprint", CanStartSprint(SprintActive, false), CodeStatusNotAllowed},
		{"start a closed sprint", CanStartSprint(SprintClosed, false), CodeStatusNotAllowed},
		{"start while another is active", CanStartSprint(SprintPlanning, true), CodeStatusNotAllowed},

		{"close an active sprint", CanCloseSprint(SprintActive, 0), ""},
		{"close a planned sprint", CanCloseSprint(SprintPlanning, 0), CodeStatusNotAllowed},
		{"close a closed sprint", CanCloseSprint(SprintClosed, 0), CodeStatusNotAllowed},
		{"close with unfinished work", CanCloseSprint(SprintActive, 2), CodeStatusNotAllowed},

		{"schedule an open task", CanScheduleTask(true, TaskStatusNotStarted), ""},
		{"schedule a task in progress", CanScheduleTask(true, TaskStatusInProgress), ""},
		{"schedule a task waiting for review", CanScheduleTask(true, TaskStatusPendingReview), ""},
		{"schedule a passed task", CanScheduleTask(true, TaskStatusPassed), CodeStatusNotAllowed},
		{"schedule a cancelled task", CanScheduleTask(true, TaskStatusCancelled), CodeStatusNotAllowed},
		{"schedule a task from another version", CanScheduleTask(false, TaskStatusNotStarted), CodeStatusNotAllowed},

		{"schedule an active bug", CanScheduleBug(true, BugActive), ""},
		{"schedule a resolved bug", CanScheduleBug(true, BugResolved), ""},
		{"schedule a closed bug", CanScheduleBug(true, BugClosed), CodeStatusNotAllowed},
		{"schedule a bug from another version", CanScheduleBug(false, BugActive), CodeStatusNotAllowed},

		{"edit a planned sprint", CanEditSprint(SprintPlanning, SprintFieldPlan), ""},
		{"edit an active sprint", CanEditSprint(SprintActive, SprintFieldPlan), ""},
		{"edit the plan of a closed sprint", CanEditSprint(SprintClosed, SprintFieldPlan), CodeStatusNotAllowed},
		{"edit the review of a closed sprint", CanEditSprint(SprintClosed, SprintFieldReview), ""},

		{"a human manager governs", CanGovernSprint(RoleManager, false), ""},
		{"a developer governs", CanGovernSprint(RoleDeveloper, false), CodeForbidden},
		{"an agent manager governs", CanGovernSprint(RoleManager, true), CodeForbidden},

		{"a developer plans", CanPlanSprint(RoleDeveloper, false), ""},
		{"an agent developer plans", CanPlanSprint(RoleDeveloper, true), ""},
		{"a guest plans", CanPlanSprint(RoleGuest, false), CodeForbidden},
		{"a business member plans", CanPlanSprint(RoleBusiness, false), CodeForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if codeOf(test.got) != test.want {
				t.Fatalf("code = %q, want %q (%v)", codeOf(test.got), test.want, test.got)
			}
		})
	}
}

func TestDefaultSkipPhases(t *testing.T) {
	got, err := NormalizeDefaultSkips([]string{" design ", "prototype", "prototype"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != PhaseDesign || got[1] != PhasePrototype {
		t.Fatalf("phases = %v", got)
	}
	if _, err := NormalizeDefaultSkips(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := NormalizeDefaultSkips([]string{"development"}); codeOf(err) != CodeStatusNotAllowed {
		t.Fatalf("development = %v", err)
	}
	if !PhaseSkippedByDefault([]string{"prototype"}, PhasePrototype) {
		t.Fatal("prototype should be skipped")
	}
	if PhaseSkippedByDefault([]string{"prototype"}, PhaseDesign) || PhaseSkippedByDefault([]string{"development"}, PhaseDevelopment) {
		t.Fatal("only a configured prototype or design phase is skipped")
	}
}

func TestWhatAClosingSprintMoves(t *testing.T) {
	if !TaskStillOpen(TaskStatusNotStarted) || !TaskStillOpen(TaskStatusInProgress) {
		t.Fatal("open tasks must move")
	}
	if TaskStillOpen(TaskStatusPendingReview) || TaskStillOpen(TaskStatusPassed) || TaskStillOpen(TaskStatusCancelled) {
		t.Fatal("finished or cancelled tasks stay")
	}
	if !BugStillOpen(BugActive) || BugStillOpen(BugResolved) || BugStillOpen(BugClosed) {
		t.Fatal("only an active bug must move")
	}
	if !TaskCountsAsDone(TaskStatusPendingReview) || !TaskCountsAsDone(TaskStatusPassed) || TaskCountsAsDone(TaskStatusInProgress) {
		t.Fatal("done tasks are those waiting for review or already passed")
	}
	if !BugCountsAsDone(BugResolved) || !BugCountsAsDone(BugClosed) || BugCountsAsDone(BugActive) {
		t.Fatal("done bugs are resolved or closed")
	}
}
