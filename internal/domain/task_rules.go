package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// TaskStatus is the state of one task; task.status stores these values. Transitions
// follow the task diagram in docs/3_方案/总体方案.md §7. A task has no blocked status:
// a stuck task is blocked through its requirement.
type TaskStatus string

const (
	TaskStatusNotStarted    TaskStatus = "not_started"    // waiting to be claimed
	TaskStatusInProgress    TaskStatus = "in_progress"    // claimed
	TaskStatusPendingReview TaskStatus = "pending_review" // completed with evidence, waiting for the phase review
	TaskStatusPassed        TaskStatus = "passed"         // the phase review passed
	TaskStatusCancelled     TaskStatus = "cancelled"      // cancelled by a project manager; no longer counted
)

var taskStatuses = [...]TaskStatus{
	TaskStatusNotStarted,
	TaskStatusInProgress,
	TaskStatusPendingReview,
	TaskStatusPassed,
	TaskStatusCancelled,
}

// AllTaskStatuses returns every task status.
func AllTaskStatuses() []TaskStatus { return slices.Clone(taskStatuses[:]) }

// Icon is the symbol shown on boards and in MCP tool output. It is the icon of the
// phase status with the same name; a cancelled task shows ⚫ like a skipped phase.
func (s TaskStatus) Icon() string {
	switch s {
	case TaskStatusNotStarted:
		return "⬜"
	case TaskStatusInProgress:
		return "🔵"
	case TaskStatusPendingReview:
		return "🟡"
	case TaskStatusPassed:
		return "✅"
	case TaskStatusCancelled:
		return "⚫"
	default:
		return "?"
	}
}

// CanAddTaskToPhase is the part of 规则 1 about the phase that gets the task. A phase
// that is pending review, passed or skipped takes no new tasks: its review has already
// checked its tasks, or it will have none, so a new task would never pass. Rework after
// a rejected review is added once the phase is back in progress. CanCreateTask checks
// the previous phase; adding a task needs both.
func CanAddTaskToPhase(current Status) *Violation {
	switch current {
	case StatusNotStarted, StatusInProgress, StatusBlocked:
		return nil
	default:
		return &Violation{
			Code:    CodeStatusNotAllowed,
			Message: "only a phase that is not started, in progress or blocked can get new tasks",
		}
	}
}

// CanWorkTask is §8 for claiming, completing, releasing, and logging time on a task.
// A business member, including a business agent, may only work tasks in the testing phase.
// Manager, developer, and tester may work every phase. An agent still needs the agent column.
func CanWorkTask(role Role, agent bool, phase Phase) *Violation {
	if !phase.Valid() {
		return &Violation{Code: CodeStatusNotAllowed, Message: "unknown phase"}
	}
	if agent {
		if v := allowAgent(ActionWorkTask); v != nil {
			return v
		}
	}
	switch role {
	case RoleManager, RoleDeveloper, RoleTester:
		return nil
	case RoleBusiness:
		if phase == PhaseTesting {
			return nil
		}
		return forbidden("this role cannot do that")
	default:
		return forbidden("this role cannot do that")
	}
}

// AssigneeCannotWork is the 409 returned when a task is given to someone whose role
// cannot finish it. Message is one English sentence. Details carry the name, the
// role, and the phase so a client can translate them.
func AssigneeCannotWork(name string, role Role, phase Phase) *Violation {
	name = strings.TrimSpace(name)
	return &Violation{
		Code:    CodeAssigneeCannotWork,
		Message: fmt.Sprintf("%s has the %s role and cannot work on %s-phase tasks", name, role, phase),
		Details: []Detail{
			{Location: "name", Message: name},
			{Location: "role", Message: string(role)},
			{Location: "phase", Message: string(phase)},
		},
	}
}

// CanClaimTask is the status check of 规则 4. It does not make a claim atomic on its
// own: two claims can both pass it, so the store claims with
// UPDATE … WHERE status = 'not_started' and only one of them changes the row.
func CanClaimTask(from TaskStatus) *Violation {
	switch from {
	case TaskStatusNotStarted:
		return nil
	case TaskStatusInProgress, TaskStatusPendingReview:
		return &Violation{Code: CodeTaskAlreadyClaimed, Message: "this task has already been claimed"}
	default:
		return &Violation{Code: CodeStatusNotAllowed, Message: "a passed or cancelled task cannot be claimed"}
	}
}

// CanReleaseTask hands a task in progress back, so it waits to be claimed again.
// mine reports whether the actor is the task's assignee. Nobody else can release it,
// not even a project manager.
func CanReleaseTask(from TaskStatus, mine bool) *Violation {
	if from != TaskStatusInProgress {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a task in progress can be released"}
	}
	if !mine {
		return forbidden("only the assignee can release this task")
	}
	return nil
}

// CanCompleteTask is 规则 5 for moving a task to pending review. Only the assignee can
// complete it, and the evidence (test commands and results, commit IDs) cannot be blank.
// mine is as in CanReleaseTask.
func CanCompleteTask(from TaskStatus, mine bool, evidence string) *Violation {
	if from != TaskStatusInProgress {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a task in progress can be completed"}
	}
	if !mine {
		return forbidden("only the assignee can complete this task")
	}
	if strings.TrimSpace(evidence) == "" {
		return &Violation{
			Code:    CodeEvidenceRequired,
			Message: "completing a task needs evidence: test commands and results, commit IDs",
		}
	}
	return nil
}

// CanCancelTask is 规则 5 for cancelling. Only a human project manager can cancel a
// task that has not passed, and must give a reason. Agents cannot cancel, even when
// their role is project manager.
func CanCancelTask(from TaskStatus, manager, agent bool, reason string) *Violation {
	switch from {
	case TaskStatusNotStarted, TaskStatusInProgress, TaskStatusPendingReview:
	default:
		return &Violation{Code: CodeStatusNotAllowed, Message: "a passed or cancelled task cannot be cancelled"}
	}
	if agent {
		return forbidden("agents cannot cancel a task")
	}
	if !manager {
		return forbidden("only a project manager can cancel a task")
	}
	if strings.TrimSpace(reason) == "" {
		return &Violation{Code: CodeReasonRequired, Message: "cancelling a task needs a reason"}
	}
	return nil
}

// CanMarkTaskPassed is the task side of a passed review (规则 6): only a completed task
// becomes passed. Cancelled tasks stay cancelled, so the caller skips them; passing
// one is refused like any other status.
func CanMarkTaskPassed(from TaskStatus) *Violation {
	if from != TaskStatusPendingReview {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a task that is pending review can be passed"}
	}
	return nil
}

// ReviewTask is one task checked before a phase review. Code is what the client
// shows, such as REQ-001/T2 or v1.0/T1.
type ReviewTask struct {
	Code   string
	Status TaskStatus
}

// TasksReadyForReview is the task check of 规则 6, made before a phase review is
// requested. tasks are the tasks of the covered requirements in that phase, and the
// version-level tasks the caller has not already dropped. Every task that is not
// cancelled must be completed (pending review). No tasks at all, or only cancelled
// ones, is ready. Every unfinished task is named in Details.
func TasksReadyForReview(tasks []ReviewTask) *Violation {
	var details []Detail
	for _, task := range tasks {
		if task.Status != TaskStatusPendingReview && task.Status != TaskStatusCancelled {
			details = append(details, Detail{Location: task.Code, Message: "task_unfinished"})
		}
	}
	if len(details) == 0 {
		return nil
	}
	return &Violation{
		Code:    CodeReviewScopeNotReady,
		Message: "every task in this phase must be completed or cancelled before the review",
		Details: details,
	}
}

// CanAssignTask lets a planner give a waiting task to someone, which claims it
// for them, or move a task that is already in progress to another member.
func CanAssignTask(from TaskStatus) *Violation {
	switch from {
	case TaskStatusNotStarted, TaskStatusInProgress:
		return nil
	default:
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a task that is waiting or in progress can be assigned"}
	}
}

// CanEditTaskPlan allows priority, due date and the estimate to change until
// the task has passed or been cancelled.
func CanEditTaskPlan(from TaskStatus) *Violation {
	switch from {
	case TaskStatusPassed, TaskStatusCancelled:
		return &Violation{Code: CodeStatusNotAllowed, Message: "a passed or cancelled task cannot be edited"}
	default:
		return nil
	}
}

// CanLogEffort refuses effort on a cancelled task. Passed and completed tasks
// can still receive a late entry.
func CanLogEffort(from TaskStatus) *Violation {
	if from == TaskStatusCancelled {
		return &Violation{Code: CodeStatusNotAllowed, Message: "a cancelled task does not take effort"}
	}
	return nil
}

// TaskOverdue reports a task whose due date is before today and that is still
// waiting or in progress. Today itself is not overdue. due is a calendar date.
func TaskOverdue(due *time.Time, status TaskStatus, today time.Time) bool {
	if due == nil || due.IsZero() {
		return false
	}
	if status != TaskStatusNotStarted && status != TaskStatusInProgress {
		return false
	}
	return today.In(time.Local).Format("2006-01-02") > due.UTC().Format("2006-01-02")
}

// TaskNeedsVersion rejects a task on a requirement that is still in the backlog.
// A backlog requirement has no version, and a task always belongs to one.
func TaskNeedsVersion(inVersion bool) *Violation {
	if inVersion {
		return nil
	}
	return &Violation{Code: CodeStatusNotAllowed, Message: "a requirement in the backlog has no version"}
}
