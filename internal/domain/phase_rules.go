package domain

import (
	"strconv"
	"strings"
)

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

// CanSkip is 规则 2. A human project manager can skip a phase that is not started or
// in progress, and must give a reason. openTasks is the number of tasks in that phase
// that are not cancelled; any of them blocks the skip. An agent whose role is project
// manager still cannot skip.
func CanSkip(from Status, openTasks int, manager, agent bool, reason string) *Violation {
	switch from {
	case StatusNotStarted, StatusInProgress:
	default:
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a not-started or in-progress phase can be skipped"}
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
	if openTasks > 0 {
		return &Violation{Code: CodeStatusNotAllowed, Message: "cancel this phase's tasks before skipping it"}
	}
	return nil
}

// GateFromEarlier is 规则 1: every phase before this one must be passed or skipped.
// earlier is those phases in order. The first one that is still open becomes the
// gate's previous status, so skipping a middle phase does not open the ones after it.
func GateFromEarlier(earlier []Status, forcedOpen bool) Gate {
	gate := Gate{ForcedOpen: forcedOpen}
	if len(earlier) == 0 {
		return gate
	}
	gate.HasPrevious = true
	gate.Previous = StatusPassed
	for _, status := range earlier {
		if status != StatusPassed && status != StatusSkipped {
			gate.Previous = status
			return gate
		}
	}
	return gate
}

// CanCloseVersion refuses to close a version that still has a review waiting.
func CanCloseVersion(pendingReviews int) *Violation {
	if pendingReviews > 0 {
		return &Violation{Code: CodeStatusNotAllowed, Message: "close the waiting review before closing this version"}
	}
	return nil
}

// ClosedVersion refuses new requirements, tasks and reviews on a closed version.
func ClosedVersion(closed bool) *Violation {
	if !closed {
		return nil
	}
	return &Violation{Code: CodeVersionClosed, Message: "this version is closed"}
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

// GateRow is one requirement's status in a version gate.
// Count is false when an appended requirement is left out of a gate that was already passed.
type GateRow struct {
	Status Status
	Count  bool
}

// SummarizeGate is 规则 7 with the append exclusion.
// Rows that do not count are omitted. When only those remain, the gate stays passed:
// it was passed when they were appended, and they must not pull it back.
// The second result is how many rows were left out.
func SummarizeGate(rows []GateRow) (Status, int) {
	counted := make([]Status, 0, len(rows))
	excluded := 0
	for _, row := range rows {
		if !row.Count {
			excluded++
			continue
		}
		counted = append(counted, row.Status)
	}
	if len(counted) == 0 && excluded > 0 {
		return StatusPassed, excluded
	}
	return SummarizePhase(counted), excluded
}

// CountsInGate reports whether this requirement counts toward phase.
// An appended requirement does not count toward phases that were already passed
// when it joined. exempt holds those phase names. Later phases still count.
func CountsInGate(appended bool, exempt []string, phase Phase) bool {
	if !appended {
		return true
	}
	for _, item := range exempt {
		if Phase(strings.TrimSpace(item)) == phase {
			return false
		}
	}
	return true
}

// NextPhaseToStart is the requirement's current phase when it is still not started.
// statuses are the six phases in order. A phase that has already started, or a
// requirement that is finished, cannot be started from the list.
func NextPhaseToStart(statuses []Status) (Phase, *Violation) {
	if len(statuses) != len(phases) {
		return "", &Violation{Code: CodeStatusNotAllowed, Message: "unknown phase"}
	}
	idx, ok := CurrentIndex(statuses)
	if !ok {
		return "", &Violation{Code: CodeStatusNotAllowed, Message: "every phase is already passed or skipped"}
	}
	if statuses[idx] != StatusNotStarted {
		return "", &Violation{Code: CodePhaseAlreadyStarted, Message: "the current phase has already started"}
	}
	return phases[idx], nil
}

// ReleaseCanAutoStart reports whether a successful production release may open
// this requirement's release phase. It must still be not started, and every earlier
// phase must be passed or skipped.
func ReleaseCanAutoStart(statuses []Status) bool {
	if len(statuses) != len(phases) {
		return false
	}
	if statuses[PhaseRelease.Index()] != StatusNotStarted {
		return false
	}
	for _, status := range statuses[:PhaseRelease.Index()] {
		if status != StatusPassed && status != StatusSkipped {
			return false
		}
	}
	return true
}

// DeploymentStartsRelease is §20.3: only a successful release to a production
// environment opens the release phase. A failure, a rollback, or any other purpose does not.
func DeploymentStartsRelease(result DeploymentResult, purpose EnvironmentPurpose) bool {
	return result == ResultSuccess && purpose == PurposeProduction
}

// SprintLeftover is one sprint still in progress when a version is closed.
type SprintLeftover struct {
	Code  string
	Tasks int
	Bugs  int
}

// VersionSprintClose is 规则 10. Active sprints whose tasks and bugs are finished
// or cancelled close with the version. Any unfinished work refuses the close.
// The message lists each sprint and its counts, separated by "; ".
func VersionSprintClose(sprints []SprintLeftover) *Violation {
	parts := make([]string, 0)
	for _, sprint := range sprints {
		if sprint.Tasks > 0 || sprint.Bugs > 0 {
			parts = append(parts, strings.TrimSpace(sprint.Code)+": "+strconv.Itoa(sprint.Tasks)+" tasks, "+strconv.Itoa(sprint.Bugs)+" bugs")
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return &Violation{Code: CodeSprintsUnfinished, Message: strings.Join(parts, "; ")}
}

// UnfinishedRequirement is a requirement that has neither passed release nor been
// marked skipped on every remaining phase.
type UnfinishedRequirement struct {
	Code   string
	Name   string
	Phase  Phase
	Status Status
}

// VersionHasUnfinished is 规则 10. A version cannot close while any requirement
// still has a phase that is neither passed nor skipped. Message lists code, phase,
// and status. Details carry name|phase|status under the requirement code.
func VersionHasUnfinished(items []UnfinishedRequirement) *Violation {
	if len(items) == 0 {
		return nil
	}
	parts := make([]string, 0, len(items))
	details := make([]Detail, 0, len(items))
	for _, item := range items {
		parts = append(parts, strings.TrimSpace(item.Code)+" "+string(item.Phase)+" "+string(item.Status))
		details = append(details, Detail{
			Location: strings.TrimSpace(item.Code),
			Message:  strings.TrimSpace(item.Name) + "|" + string(item.Phase) + "|" + string(item.Status),
		})
	}
	return &Violation{Code: CodeVersionHasUnfinished, Message: strings.Join(parts, "; "), Details: details}
}

// QuickIteration offers one forward step, never a review result. Like CanSkip,
// it leaves a gate with any non-cancelled task to the normal review workflow.
func QuickIteration(statuses []Status, tasks []int64) (Phase, string) {
	if len(statuses) != len(phases) || len(tasks) != len(phases) {
		return "", ""
	}
	current, ok := CurrentIndex(statuses)
	if !ok || current > PhaseTesting.Index() {
		return "", ""
	}
	target := PhaseDevelopment
	if current == PhaseTesting.Index() {
		if statuses[current] != StatusNotStarted {
			return "", ""
		}
		target = PhaseTesting
	} else if current == PhaseDevelopment.Index() && statuses[current] == StatusInProgress {
		target = PhaseTesting
	}
	for i, status := range statuses {
		if status == StatusBlocked || status == StatusPendingReview {
			return target, string(status)
		}
		if i == target.Index() && status != StatusNotStarted && status != StatusInProgress {
			return "", ""
		}
		if i < target.Index() && status != StatusPassed && status != StatusSkipped && tasks[i] > 0 {
			return target, "tasks"
		}
	}
	return target, ""
}
