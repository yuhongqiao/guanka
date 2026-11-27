// Package domain holds the phase model and the rules every change must pass.
//
// It is pure: no database, network or HTTP imports. The web API and the MCP tools
// both call these rules, so a rule is written, tested and fixed in one place.
package domain

import "slices"

// Phase is one of the six stages every requirement goes through.
type Phase string

const (
	PhaseRequirement Phase = "requirement"
	PhasePrototype   Phase = "prototype"
	PhaseDesign      Phase = "design"
	PhaseDevelopment Phase = "development"
	PhaseTesting     Phase = "testing"
	PhaseRelease     Phase = "release"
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
	StatusNotStarted    Status = "not_started"
	StatusInProgress    Status = "in_progress"
	StatusPendingReview Status = "pending_review"
	StatusPassed        Status = "passed"
	StatusBlocked       Status = "blocked"
	StatusSkipped       Status = "skipped"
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
