package domain

import (
	"slices"
	"testing"
	"time"
)

func TestTaskStatusValues(t *testing.T) {
	// task.status stores these strings.
	want := []TaskStatus{"not_started", "in_progress", "pending_review", "passed", "cancelled"}
	if got := AllTaskStatuses(); !slices.Equal(got, want) {
		t.Fatalf("AllTaskStatuses() = %v, want %v", got, want)
	}
}

func TestAllTaskStatusesReturnsACopy(t *testing.T) {
	got := AllTaskStatuses()
	got[0] = "changed"
	if AllTaskStatuses()[0] != TaskStatusNotStarted {
		t.Fatal("changing the returned slice must not change the task statuses")
	}
}

func TestTaskIconsMatchPhaseIcons(t *testing.T) {
	want := map[TaskStatus]struct {
		icon  string
		phase Status
	}{
		TaskStatusNotStarted:    {"⬜", StatusNotStarted},
		TaskStatusInProgress:    {"🔵", StatusInProgress},
		TaskStatusPendingReview: {"🟡", StatusPendingReview},
		TaskStatusPassed:        {"✅", StatusPassed},
		TaskStatusCancelled:     {"⚫", StatusSkipped},
	}
	if len(want) != len(AllTaskStatuses()) {
		t.Fatal("icon expectations do not cover every task status")
	}
	for _, status := range AllTaskStatuses() {
		got := status.Icon()
		if got != want[status].icon || got != want[status].phase.Icon() {
			t.Errorf("%s icon = %s, want %s like phase status %s", status, got, want[status].icon, want[status].phase)
		}
	}
	if got := TaskStatus(StatusBlocked).Icon(); got != "?" {
		t.Errorf("a task has no blocked status, but blocked shows %s", got)
	}
}

func TestNoNewTasksForAPhaseUnderReviewPassedOrSkipped(t *testing.T) {
	tests := []struct {
		current Status
		want    RuleCode
	}{
		{StatusNotStarted, ""},
		{StatusInProgress, ""},
		{StatusBlocked, ""},
		{StatusPendingReview, CodeStatusNotAllowed},
		{StatusPassed, CodeStatusNotAllowed},
		{StatusSkipped, CodeStatusNotAllowed},
		{"nope", CodeStatusNotAllowed},
	}
	seen := map[Status]bool{}
	for _, tt := range tests {
		seen[tt.current] = true
		if got := codeOf(CanAddTaskToPhase(tt.current)); got != tt.want {
			t.Errorf("add a task to a %s phase = %s, want %s", tt.current, got, tt.want)
		}
	}
	for _, status := range AllStatuses() {
		if !seen[status] {
			t.Errorf("no case for phase status %s", status)
		}
	}
}

func TestCanWorkTaskByRoleAndPhase(t *testing.T) {
	phases := AllPhases()
	roles := []Role{RoleManager, RoleDeveloper, RoleTester, RoleBusiness, RoleGuest}
	for _, role := range roles {
		for _, phase := range phases {
			for _, agent := range []bool{false, true} {
				got := codeOf(CanWorkTask(role, agent, phase))
				want := RuleCode("")
				switch role {
				case RoleGuest:
					want = CodeForbidden
				case RoleBusiness:
					if phase != PhaseTesting {
						want = CodeForbidden
					}
				}
				if got != want {
					t.Errorf("role %s agent %v phase %s = %s, want %s", role, agent, phase, got, want)
				}
			}
		}
	}
	if codeOf(CanWorkTask(RoleBusiness, false, "nope")) != CodeStatusNotAllowed {
		t.Fatal("unknown phase")
	}
	got := AssigneeCannotWork("甲方业务（虚构）", RoleBusiness, PhaseRequirement)
	if got.Code != CodeAssigneeCannotWork || got.Message != "甲方业务（虚构） has the business role and cannot work on requirement-phase tasks" {
		t.Fatalf("assignee message %+v", got)
	}
	want := []Detail{
		{Location: "name", Message: "甲方业务（虚构）"},
		{Location: "role", Message: "business"},
		{Location: "phase", Message: "requirement"},
	}
	if len(got.Details) != len(want) {
		t.Fatalf("details %+v", got.Details)
	}
	for i := range want {
		if got.Details[i] != want[i] {
			t.Fatalf("detail %d = %+v", i, got.Details[i])
		}
	}
}

func TestClaimOnlyATaskWaitingToBeClaimed(t *testing.T) {
	tests := []struct {
		from TaskStatus
		want RuleCode
	}{
		{TaskStatusNotStarted, ""},
		{TaskStatusInProgress, CodeTaskAlreadyClaimed},
		{TaskStatusPendingReview, CodeTaskAlreadyClaimed},
		{TaskStatusPassed, CodeStatusNotAllowed},
		{TaskStatusCancelled, CodeStatusNotAllowed},
		{"nope", CodeStatusNotAllowed},
	}
	seen := map[TaskStatus]bool{}
	for _, tt := range tests {
		seen[tt.from] = true
		if got := codeOf(CanClaimTask(tt.from)); got != tt.want {
			t.Errorf("claim from %s = %s, want %s", tt.from, got, tt.want)
		}
	}
	checkEveryTaskStatus(t, seen)
}

func TestOnlyTheAssigneeReleasesATaskInProgress(t *testing.T) {
	tests := []struct {
		name string
		from TaskStatus
		mine bool
		want RuleCode
	}{
		{name: "assignee releases", from: TaskStatusInProgress, mine: true, want: ""},
		{name: "someone else's task", from: TaskStatusInProgress, mine: false, want: CodeForbidden},
		{name: "nobody has claimed it", from: TaskStatusNotStarted, mine: false, want: CodeStatusNotAllowed},
		{name: "completed", from: TaskStatusPendingReview, mine: true, want: CodeStatusNotAllowed},
		{name: "someone else's completed task", from: TaskStatusPendingReview, mine: false, want: CodeStatusNotAllowed},
		{name: "passed", from: TaskStatusPassed, mine: true, want: CodeStatusNotAllowed},
		{name: "cancelled", from: TaskStatusCancelled, mine: true, want: CodeStatusNotAllowed},
		{name: "unknown status", from: "nope", mine: true, want: CodeStatusNotAllowed},
	}
	seen := map[TaskStatus]bool{}
	for _, tt := range tests {
		seen[tt.from] = true
		t.Run(tt.name, func(t *testing.T) {
			if got := codeOf(CanReleaseTask(tt.from, tt.mine)); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
	checkEveryTaskStatus(t, seen)
}

func TestCompleteNeedsTheAssigneeAndEvidence(t *testing.T) {
	const evidence = "go test ./internal/domain/ 通过；提交 1a2b3c4"
	tests := []struct {
		name     string
		from     TaskStatus
		mine     bool
		evidence string
		want     RuleCode
	}{
		{name: "assignee with evidence", from: TaskStatusInProgress, mine: true, evidence: evidence, want: ""},
		{name: "empty evidence", from: TaskStatusInProgress, mine: true, evidence: "", want: CodeEvidenceRequired},
		// U+3000 is the space a Chinese input method types.
		{name: "blank evidence", from: TaskStatusInProgress, mine: true, evidence: " \t\n\u3000", want: CodeEvidenceRequired},
		{name: "someone else's task", from: TaskStatusInProgress, mine: false, evidence: evidence, want: CodeForbidden},
		{name: "someone else's task without evidence", from: TaskStatusInProgress, mine: false, evidence: "", want: CodeForbidden},
		{name: "not claimed yet", from: TaskStatusNotStarted, mine: false, evidence: evidence, want: CodeStatusNotAllowed},
		{name: "already completed", from: TaskStatusPendingReview, mine: true, evidence: evidence, want: CodeStatusNotAllowed},
		{name: "passed", from: TaskStatusPassed, mine: true, evidence: evidence, want: CodeStatusNotAllowed},
		{name: "cancelled", from: TaskStatusCancelled, mine: true, evidence: evidence, want: CodeStatusNotAllowed},
		{name: "unknown status", from: "nope", mine: true, evidence: evidence, want: CodeStatusNotAllowed},
	}
	seen := map[TaskStatus]bool{}
	for _, tt := range tests {
		seen[tt.from] = true
		t.Run(tt.name, func(t *testing.T) {
			if got := codeOf(CanCompleteTask(tt.from, tt.mine, tt.evidence)); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
	checkEveryTaskStatus(t, seen)
}

func TestCancelNeedsAHumanManagerAndAReason(t *testing.T) {
	const reason = "本版不做，移到下个版本"
	tests := []struct {
		name    string
		from    TaskStatus
		manager bool
		agent   bool
		reason  string
		want    RuleCode
	}{
		{name: "manager cancels a task waiting to be claimed", from: TaskStatusNotStarted, manager: true, reason: reason, want: ""},
		{name: "manager cancels a task in progress", from: TaskStatusInProgress, manager: true, reason: reason, want: ""},
		{name: "manager cancels a completed task", from: TaskStatusPendingReview, manager: true, reason: reason, want: ""},
		{name: "blank reason", from: TaskStatusInProgress, manager: true, reason: " \n", want: CodeReasonRequired},
		{name: "not the manager", from: TaskStatusInProgress, manager: false, reason: reason, want: CodeForbidden},
		{name: "agent cannot cancel even as project manager", from: TaskStatusInProgress, manager: true, agent: true, reason: reason, want: CodeForbidden},
		{name: "agent that is not the manager", from: TaskStatusInProgress, manager: false, agent: true, reason: reason, want: CodeForbidden},
		{name: "agent without a reason is still forbidden", from: TaskStatusInProgress, manager: true, agent: true, reason: "", want: CodeForbidden},
		{name: "passed", from: TaskStatusPassed, manager: true, reason: reason, want: CodeStatusNotAllowed},
		{name: "already cancelled", from: TaskStatusCancelled, manager: true, reason: reason, want: CodeStatusNotAllowed},
		{name: "unknown status", from: "nope", manager: true, reason: reason, want: CodeStatusNotAllowed},
	}
	seen := map[TaskStatus]bool{}
	for _, tt := range tests {
		seen[tt.from] = true
		t.Run(tt.name, func(t *testing.T) {
			if got := codeOf(CanCancelTask(tt.from, tt.manager, tt.agent, tt.reason)); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
	checkEveryTaskStatus(t, seen)
}

func TestTaskPassesOnlyFromPendingReview(t *testing.T) {
	tests := []struct {
		from TaskStatus
		want RuleCode
	}{
		{TaskStatusPendingReview, ""},
		{TaskStatusNotStarted, CodeStatusNotAllowed},
		{TaskStatusInProgress, CodeStatusNotAllowed},
		{TaskStatusPassed, CodeStatusNotAllowed},
		{TaskStatusCancelled, CodeStatusNotAllowed},
		{"nope", CodeStatusNotAllowed},
	}
	seen := map[TaskStatus]bool{}
	for _, tt := range tests {
		seen[tt.from] = true
		if got := codeOf(CanMarkTaskPassed(tt.from)); got != tt.want {
			t.Errorf("pass from %s = %s, want %s", tt.from, got, tt.want)
		}
	}
	checkEveryTaskStatus(t, seen)
}

func TestTasksReadyForReviewLeavesOutCancelledTasks(t *testing.T) {
	tests := []struct {
		name  string
		tasks []ReviewTask
		want  RuleCode
		where []string
	}{
		{name: "no tasks", want: ""},
		{name: "all completed", tasks: []ReviewTask{{Code: "REQ-001/T1", Status: TaskStatusPendingReview}, {Code: "REQ-001/T2", Status: TaskStatusPendingReview}}, want: ""},
		{name: "completed and cancelled", tasks: []ReviewTask{{Code: "REQ-001/T1", Status: TaskStatusCancelled}, {Code: "REQ-001/T2", Status: TaskStatusPendingReview}}, want: ""},
		{name: "all cancelled", tasks: []ReviewTask{{Code: "REQ-001/T1", Status: TaskStatusCancelled}, {Code: "REQ-001/T2", Status: TaskStatusCancelled}}, want: ""},
		{name: "one waiting to be claimed", tasks: []ReviewTask{{Code: "REQ-001/T1", Status: TaskStatusPendingReview}, {Code: "REQ-001/T2", Status: TaskStatusNotStarted}}, want: CodeReviewScopeNotReady, where: []string{"REQ-001/T2"}},
		{name: "one in progress", tasks: []ReviewTask{{Code: "REQ-001/T1", Status: TaskStatusInProgress}, {Code: "REQ-002/T1", Status: TaskStatusPendingReview}}, want: CodeReviewScopeNotReady, where: []string{"REQ-001/T1"}},
		{name: "cancelled tasks do not hide one in progress", tasks: []ReviewTask{{Code: "REQ-001/T1", Status: TaskStatusCancelled}, {Code: "REQ-001/T2", Status: TaskStatusInProgress}}, want: CodeReviewScopeNotReady, where: []string{"REQ-001/T2"}},
		{name: "two still open", tasks: []ReviewTask{{Code: "REQ-001/T2", Status: TaskStatusNotStarted}, {Code: "REQ-002/T1", Status: TaskStatusInProgress}}, want: CodeReviewScopeNotReady, where: []string{"REQ-001/T2", "REQ-002/T1"}},
		{name: "passed is not pending review", tasks: []ReviewTask{{Code: "v1.0/T1", Status: TaskStatusPassed}}, want: CodeReviewScopeNotReady, where: []string{"v1.0/T1"}},
		{name: "unknown status", tasks: []ReviewTask{{Code: "REQ-001/T1", Status: "nope"}}, want: CodeReviewScopeNotReady, where: []string{"REQ-001/T1"}},
	}
	seen := map[TaskStatus]bool{}
	for _, tt := range tests {
		for _, task := range tt.tasks {
			seen[task.Status] = true
		}
		t.Run(tt.name, func(t *testing.T) {
			got := TasksReadyForReview(tt.tasks)
			if codeOf(got) != tt.want {
				t.Fatalf("got %s, want %s", codeOf(got), tt.want)
			}
			if len(tt.where) == 0 {
				return
			}
			if len(got.Details) != len(tt.where) {
				t.Fatalf("details = %+v", got.Details)
			}
			for i, where := range tt.where {
				if got.Details[i].Location != where || got.Details[i].Message != "task_unfinished" {
					t.Fatalf("detail %d = %+v", i, got.Details[i])
				}
			}
		})
	}
	checkEveryTaskStatus(t, seen)
}

func TestTaskNeedsVersion(t *testing.T) {
	if TaskNeedsVersion(true) != nil {
		t.Fatal("a requirement in a version can have a task")
	}
	if got := codeOf(TaskNeedsVersion(false)); got != CodeStatusNotAllowed {
		t.Fatalf("backlog = %s, want %s", got, CodeStatusNotAllowed)
	}
}

func TestAssignEditAndEffortFollowTheTaskStatus(t *testing.T) {
	assign := map[TaskStatus]bool{}
	edit := map[TaskStatus]bool{}
	effort := map[TaskStatus]bool{}
	for _, status := range AllTaskStatuses() {
		if CanAssignTask(status) == nil {
			assign[status] = true
		}
		if CanEditTaskPlan(status) == nil {
			edit[status] = true
		}
		if CanLogEffort(status) == nil {
			effort[status] = true
		}
	}
	if !assign[TaskStatusNotStarted] || !assign[TaskStatusInProgress] || assign[TaskStatusPendingReview] || assign[TaskStatusPassed] || assign[TaskStatusCancelled] {
		t.Fatalf("assign %v", assign)
	}
	if edit[TaskStatusPassed] || edit[TaskStatusCancelled] || !edit[TaskStatusNotStarted] {
		t.Fatalf("edit %v", edit)
	}
	if effort[TaskStatusCancelled] || !effort[TaskStatusPassed] || !effort[TaskStatusNotStarted] {
		t.Fatalf("effort %v", effort)
	}
}

func TestTaskOverdueIsAPastDueDateOnOpenWork(t *testing.T) {
	past := time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)
	today := time.Date(2026, 11, 28, 15, 0, 0, 0, time.Local)
	same := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	if !TaskOverdue(&past, TaskStatusNotStarted, today) {
		t.Fatal("a waiting task due yesterday is overdue")
	}
	if !TaskOverdue(&past, TaskStatusInProgress, today) {
		t.Fatal("a task in progress due yesterday is overdue")
	}
	if TaskOverdue(&same, TaskStatusInProgress, today) {
		t.Fatal("due today is not overdue")
	}
	if TaskOverdue(&past, TaskStatusPendingReview, today) || TaskOverdue(&past, TaskStatusPassed, today) || TaskOverdue(&past, TaskStatusCancelled, today) {
		t.Fatal("a finished task is not overdue")
	}
	if TaskOverdue(nil, TaskStatusNotStarted, today) {
		t.Fatal("no due date is not overdue")
	}
}

// checkEveryTaskStatus fails when a table has no case for some task status, so a new
// status cannot be added without deciding what each task rule does with it.
func checkEveryTaskStatus(t *testing.T, seen map[TaskStatus]bool) {
	t.Helper()
	for _, status := range AllTaskStatuses() {
		if !seen[status] {
			t.Errorf("no case for task status %s", status)
		}
	}
}
