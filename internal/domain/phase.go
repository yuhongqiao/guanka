// Package domain holds the phase model and the rules every change must pass.
//
// It is pure: no database, network or HTTP imports. The web API and the MCP tools
// both call these rules, so a rule is written, tested and fixed in one place.
package domain

import "slices"

// Phase is one of the six stages every requirement goes through.
type Phase string

const (
	// PhaseRequirement is the first phase.
	PhaseRequirement Phase = "requirement"
	// PhasePrototype follows requirements.
	PhasePrototype Phase = "prototype"
	// PhaseDesign follows the prototype.
	PhaseDesign Phase = "design"
	// PhaseDevelopment follows the design.
	PhaseDevelopment Phase = "development"
	// PhaseTesting follows development.
	PhaseTesting Phase = "testing"
	// PhaseRelease is the last phase.
	PhaseRelease Phase = "release"
)

var phases = [...]Phase{
	PhaseRequirement,
	PhasePrototype,
	PhaseDesign,
	PhaseDevelopment,
	PhaseTesting,
	PhaseRelease,
}

// AllPhases returns every phase in order.
func AllPhases() []Phase { return slices.Clone(phases[:]) }

// Index returns the position of p in the phase order, or -1 for an unknown phase.
func (p Phase) Index() int { return slices.Index(phases[:], p) }

// Valid reports whether p is a known phase.
func (p Phase) Valid() bool { return p.Index() >= 0 }

// CurrentIndex is the board's current phase: the first status that is neither
// passed nor skipped. statuses must be in phase order. ok is false when every
// phase is passed or skipped, or when statuses is empty.
func CurrentIndex(statuses []Status) (int, bool) {
	for i, status := range statuses {
		if status != StatusPassed && status != StatusSkipped {
			return i, true
		}
	}
	return 0, false
}

// RequirementSettled reports whether every phase is passed or skipped.
// A short or empty list is not settled: a requirement always has six phases.
func RequirementSettled(statuses []Status) bool {
	if len(statuses) != len(phases) {
		return false
	}
	_, open := CurrentIndex(statuses)
	return !open
}

// Previous returns the phase before p. ok is false for the first phase and unknown phases.
func (p Phase) Previous() (prev Phase, ok bool) {
	i := p.Index()
	if i <= 0 {
		return "", false
	}
	return phases[i-1], true
}

// Status is the state of one phase of one requirement.
// Meanings and allowed transitions: docs/3_方案/总体方案.md §7.
type Status string

const (
	// StatusNotStarted means the phase has not been opened.
	StatusNotStarted Status = "not_started"
	// StatusInProgress means someone is working on the phase.
	StatusInProgress Status = "in_progress"
	// StatusPendingReview means the phase is waiting for a person to accept it.
	StatusPendingReview Status = "pending_review"
	// StatusPassed means a person accepted the phase.
	StatusPassed Status = "passed"
	// StatusBlocked means the phase is waiting on something outside the work.
	StatusBlocked Status = "blocked"
	// StatusSkipped means the phase will not be done.
	StatusSkipped Status = "skipped"
)

var statuses = [...]Status{
	StatusNotStarted,
	StatusInProgress,
	StatusPendingReview,
	StatusPassed,
	StatusBlocked,
	StatusSkipped,
}

// AllStatuses returns every status.
func AllStatuses() []Status { return slices.Clone(statuses[:]) }

// Valid reports whether s is a known status.
func (s Status) Valid() bool { return slices.Contains(statuses[:], s) }

// Icon is the symbol shown on boards and in MCP tool output, so people and agents read
// the same thing.
func (s Status) Icon() string {
	switch s {
	case StatusNotStarted:
		return "⬜"
	case StatusInProgress:
		return "🔵"
	case StatusPendingReview:
		return "🟡"
	case StatusPassed:
		return "✅"
	case StatusBlocked:
		return "🔴"
	case StatusSkipped:
		return "⚫"
	default:
		return "?"
	}
}
