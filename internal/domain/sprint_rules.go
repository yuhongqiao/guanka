package domain

import "strings"

// SprintStatus is the state of one sprint. sprint.status stores these values.
type SprintStatus string

const (
	SprintPlanning SprintStatus = "planning"
	SprintActive   SprintStatus = "active"
	SprintClosed   SprintStatus = "closed"
)

// SprintField is the kind of edit being made to a sprint.
type SprintField string

const (
	SprintFieldPlan   SprintField = "plan"   // name, goal, dates, and which work is in the sprint
	SprintFieldReview SprintField = "review" // review notes, retrospective, and action items
)

// CanCreateSprint is rule 1 for a new sprint. A closed version takes no new sprint.
// A version may have several planned sprints; only one of them can be in progress.
func CanCreateSprint(versionClosed bool) *Violation {
	if versionClosed {
		return ClosedVersion(true)
	}
	return nil
}

// CanStartSprint is rule 1 and rule 3. Only a planned sprint starts, and the version
// cannot already have another sprint in progress.
func CanStartSprint(from SprintStatus, otherActive bool) *Violation {
	if from != SprintPlanning {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a planned sprint can start"}
	}
	if otherActive {
		return &Violation{Code: CodeStatusNotAllowed, Message: "this version already has a sprint in progress"}
	}
	return nil
}

// CanCloseSprint is rule 3. The sprint must be in progress, and unfinished work
// must already have been moved on.
func CanCloseSprint(from SprintStatus, unfinished int) *Violation {
	if from != SprintActive {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a sprint in progress can end"}
	}
	if unfinished > 0 {
		return &Violation{Code: CodeStatusNotAllowed, Message: "move unfinished work to the next sprint or back to the backlog"}
	}
	return nil
}

// CanScheduleTask is rule 2 for a task. It must belong to this sprint's version,
// and a passed or cancelled task is not scheduled again.
func CanScheduleTask(sameVersion bool, status TaskStatus) *Violation {
	if !sameVersion {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only work from this version can join the sprint"}
	}
	switch status {
	case TaskStatusPassed, TaskStatusCancelled:
		return &Violation{Code: CodeStatusNotAllowed, Message: "a passed or cancelled task cannot join a sprint"}
	case TaskStatusNotStarted, TaskStatusInProgress, TaskStatusPendingReview:
		return nil
	default:
		return &Violation{Code: CodeStatusNotAllowed, Message: "a passed or cancelled task cannot join a sprint"}
	}
}

// CanScheduleBug is rule 2 for a bug. It must belong to this sprint's version,
// and a closed bug is not scheduled again.
func CanScheduleBug(sameVersion bool, status BugStatus) *Violation {
	if !sameVersion {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only work from this version can join the sprint"}
	}
	if status == BugClosed {
		return &Violation{Code: CodeStatusNotAllowed, Message: "a closed bug cannot join a sprint"}
	}
	switch status {
	case BugActive, BugResolved:
		return nil
	default:
		return &Violation{Code: CodeStatusNotAllowed, Message: "a closed bug cannot join a sprint"}
	}
}

// CanEditSprint is rule 4. A closed sprint only accepts review notes and the retrospective.
func CanEditSprint(status SprintStatus, field SprintField) *Violation {
	if status != SprintClosed || field == SprintFieldReview {
		return nil
	}
	return &Violation{Code: CodeStatusNotAllowed, Message: "a closed sprint can only change its review and retrospective"}
}

// CanGovernSprint is rule 5 for creating, starting, and ending a sprint, and for
// the way-of-working settings. Only a human project manager may do those.
func CanGovernSprint(role Role, agent bool) *Violation {
	if agent {
		return forbidden("agents cannot start or end a sprint or change the way the project works")
	}
	if role != RoleManager {
		return forbidden("only a project manager can do that")
	}
	return nil
}

// CanPlanSprint is rule 5 for adding and removing work. People and agents who can
// register requirements and split tasks may do it.
func CanPlanSprint(role Role, agent bool) *Violation {
	return Allow(role, agent, false, ActionPlan)
}

// NormalizeDefaultSkips is rule 6. Only prototype and design may be skipped by
// default. An empty list means every new requirement keeps all six phases.
func NormalizeDefaultSkips(phases []string) ([]Phase, *Violation) {
	out := make([]Phase, 0, len(phases))
	seen := map[Phase]bool{}
	for _, raw := range phases {
		phase := Phase(strings.TrimSpace(raw))
		if phase != PhasePrototype && phase != PhaseDesign {
			return nil, &Violation{Code: CodeStatusNotAllowed, Message: "only the prototype and design phases can be skipped by default"}
		}
		if seen[phase] {
			continue
		}
		seen[phase] = true
		out = append(out, phase)
	}
	return out, nil
}

// PhaseSkippedByDefault reports whether a newly registered requirement should
// mark this phase skipped. It does not write a decision of its own.
func PhaseSkippedByDefault(configured []string, phase Phase) bool {
	if phase != PhasePrototype && phase != PhaseDesign {
		return false
	}
	for _, item := range configured {
		if Phase(strings.TrimSpace(item)) == phase {
			return true
		}
	}
	return false
}

// TaskStillOpen is work a closing sprint must move. A task waiting for acceptance
// stays, so the sprint review can still request that acceptance.
func TaskStillOpen(status TaskStatus) bool {
	return status == TaskStatusNotStarted || status == TaskStatusInProgress
}

// BugStillOpen is a bug a closing sprint must move. A resolved bug stays for the review.
func BugStillOpen(status BugStatus) bool {
	return status == BugActive
}

// TaskCountsAsDone reports a task the sprint review lists as finished.
func TaskCountsAsDone(status TaskStatus) bool {
	return status == TaskStatusPendingReview || status == TaskStatusPassed
}

// BugCountsAsDone reports a bug the sprint review lists as finished.
func BugCountsAsDone(status BugStatus) bool {
	return status == BugResolved || status == BugClosed
}
