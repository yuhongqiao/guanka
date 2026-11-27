package domain

import "strings"

// Gate is the previous-phase check shared by starting a phase and creating a task
// (设计 §7 规则 1). ForcedOpen means a project manager already force-started this
// phase (规则 8); the reason is on the decision record, so later work does not ask again.
type Gate struct {
	HasPrevious bool
	Previous    Status
	ForcedOpen  bool
}

// AllowsWork reports whether work in this phase is allowed without a new force-open.
// The requirement phase has no previous phase, so registering it may start at once.
func (g Gate) AllowsWork() *Violation {
	if g.ForcedOpen || !g.HasPrevious {
		return nil
	}
	if g.Previous == StatusPassed || g.Previous == StatusSkipped {
		return nil
	}
	return &Violation{
		Code:    CodePreviousPhaseNotPassed,
		Message: "the previous phase must be passed or skipped",
	}
}

// CanStartPhase reports whether a phase may move from not-started to in progress.
// force is 规则 8: a human project manager may open it anyway, and must give a reason.
// Agents cannot force a phase open, even when their role is project manager.
// When the gate already allows the work, force is ignored.
func CanStartPhase(from Status, g Gate, force, manager, agent bool, reason string) *Violation {
	if from != StatusNotStarted {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a not-started phase can be started"}
	}
	return allowOrForce(g, force, manager, agent, reason)
}

// CanCreateTask is 规则 1 for adding a task. The force arguments match CanStartPhase,
// so the first tasks of a force-opened phase are covered by the same override.
func CanCreateTask(g Gate, force, manager, agent bool, reason string) *Violation {
	return allowOrForce(g, force, manager, agent, reason)
}

func allowOrForce(g Gate, force, manager, agent bool, reason string) *Violation {
	if err := g.AllowsWork(); err == nil {
		return nil
	}
	if !force {
		return g.AllowsWork()
	}
	if agent {
		return forbidden("agents cannot force a phase open")
	}
	if !manager {
		return forbidden("only a project manager can force the next phase open")
	}
	if strings.TrimSpace(reason) == "" {
		return &Violation{Code: CodeReasonRequired, Message: "forcing a phase open needs a reason"}
	}
	return nil
}

// CanMarkPassed is 规则 2. Passed is only the 🟡 → ✅ transition, and only when a review produced it.
func CanMarkPassed(from Status, fromReview bool) *Violation {
	if from != StatusPendingReview {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a phase that is pending review can be passed"}
	}
	if !fromReview {
		return &Violation{Code: CodeStatusNotAllowed, Message: "passed comes only from an approved review"}
	}
	return nil
}

// CanSkip is 规则 2. Only a human project manager can skip a phase, only from not-started, and only with a reason.
// An agent whose role is project manager still cannot skip: that limit is in the permission matrix.
func CanSkip(from Status, manager, agent bool, reason string) *Violation {
	if from != StatusNotStarted {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a not-started phase can be skipped"}
	}
	if agent {
		return forbidden("agents cannot skip a phase")
	}
	if !manager {
		return forbidden("only a project manager can skip a phase")
	}
	if strings.TrimSpace(reason) == "" {
		return &Violation{Code: CodeReasonRequired, Message: "skipping a phase needs a reason"}
	}
	return nil
}

// CanBlock is 规则 3. Only a not-started or in-progress phase can be blocked.
// A phase pending review has a review waiting on it: blocking would drop the review,
// and approving it could no longer pass the phase. Passed and skipped phases are
// finished; a phase that is already blocked stays blocked until the blocker is cleared.
func CanBlock(from Status, blockerID string) *Violation {
	switch from {
	case StatusNotStarted, StatusInProgress:
	case StatusPendingReview:
		return &Violation{
			Code:    CodeStatusNotAllowed,
			Message: "a phase pending review cannot be blocked: withdraw the review or wait for it to be rejected",
		}
	default:
		return &Violation{Code: CodeStatusNotAllowed, Message: "this phase cannot be blocked"}
	}
	if strings.TrimSpace(blockerID) == "" {
		return &Violation{Code: CodeBlockerRequired, Message: "blocking a phase needs a blocker"}
	}
	return nil
}

// RestoreStatus is the status a phase returns to when its blocker is cleared (规则 3).
// saved is the status recorded when the phase was blocked: not started or in progress.
func RestoreStatus(saved Status) (Status, *Violation) {
	switch saved {
	case StatusNotStarted, StatusInProgress:
		return saved, nil
	default:
		return "", &Violation{
			Code:    CodeStatusNotAllowed,
			Message: "a blocked phase must return to the status it had before",
		}
	}
}

// SummarizePhase rolls requirement statuses up to one version gate (规则 7).
// Skipped requirements are left out. When none are left, the gate is not started if
// the version has no requirements and skipped if every requirement was skipped.
// Otherwise: all passed is passed; any pending review is pending review; any in
// progress, or some passed but not all, is in progress; the rest (only not started
// and blocked) is not started. A blocked requirement does not make the gate blocked:
// the board lists blockers separately.
func SummarizePhase(statuses []Status) Status {
	if len(statuses) == 0 {
		return StatusNotStarted
	}
	counted := make([]Status, 0, len(statuses))
	for _, status := range statuses {
		if status != StatusSkipped {
			counted = append(counted, status)
		}
	}
	switch {
	case len(counted) == 0:
		return StatusSkipped
	case allStatus(counted, StatusPassed):
		return StatusPassed
	case hasStatus(counted, StatusPendingReview):
		return StatusPendingReview
	case hasStatus(counted, StatusInProgress), hasStatus(counted, StatusPassed):
		return StatusInProgress
	default:
		return StatusNotStarted
	}
}

func allStatus(statuses []Status, want Status) bool {
	for _, status := range statuses {
		if status != want {
			return false
		}
	}
	return true
}

func hasStatus(statuses []Status, want Status) bool {
	for _, status := range statuses {
		if status == want {
			return true
		}
	}
	return false
}
