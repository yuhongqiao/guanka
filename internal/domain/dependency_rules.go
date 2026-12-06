package domain

import (
	"strings"
	"time"
)

// Dependency statuses and kinds match the dependency columns.
// Rules are 模块设计 §20.2.

// DependencyStatus is how far the work with the other party has got.
type DependencyStatus string

const (
	DependencyWaiting     DependencyStatus = "waiting"
	DependencyReceived    DependencyStatus = "received"
	DependencyDeveloping  DependencyStatus = "developing"
	DependencyIntegrating DependencyStatus = "integrating"
	DependencyDone        DependencyStatus = "done"
	DependencyWont        DependencyStatus = "wont"
)

// Valid reports whether s is one of the six statuses.
func (s DependencyStatus) Valid() bool {
	switch s {
	case DependencyWaiting, DependencyReceived, DependencyDeveloping, DependencyIntegrating, DependencyDone, DependencyWont:
		return true
	default:
		return false
	}
}

// Open reports whether the dependency is still unfinished.
func (s DependencyStatus) Open() bool {
	return s.Valid() && s != DependencyDone && s != DependencyWont
}

// Terminal reports whether the status is done or wont.
func (s DependencyStatus) Terminal() bool {
	return s == DependencyDone || s == DependencyWont
}

// DependencyArrived is §20.2 rule 4. The materials have arrived, or the work is done.
// Developing, integrating, waiting, and wont are not arrived.
func DependencyArrived(status DependencyStatus) bool {
	return status == DependencyReceived || status == DependencyDone
}

// DependencyKind is what the other party is providing.
type DependencyKind string

const (
	DependencyPayment  DependencyKind = "payment"
	DependencyInvoice  DependencyKind = "invoice"
	DependencyHardware DependencyKind = "hardware"
	DependencySystem   DependencyKind = "system"
	DependencyData     DependencyKind = "data"
	DependencyOther    DependencyKind = "other"
)

// Valid reports whether k is a known kind.
func (k DependencyKind) Valid() bool {
	switch k {
	case DependencyPayment, DependencyInvoice, DependencyHardware, DependencySystem, DependencyData, DependencyOther:
		return true
	default:
		return false
	}
}

// CanEditDependency is 模块设计 §16. Creating and ordinary updates use the same
// permission as registering a requirement: a manager, a developer, a tester, or an AI in one of those roles.
func CanEditDependency(role Role, agent bool) *Violation {
	return Allow(role, agent, false, ActionPlan)
}

// CanFinishDependency is §20.2 rule 1. Moving to done or wont is only for a human
// manager, developer, or tester. Other moves are not this check.
func CanFinishDependency(role Role, agent bool, next DependencyStatus) *Violation {
	if !next.Terminal() {
		return nil
	}
	if agent {
		return &Violation{Code: CodeForbidden, Message: "only a person can mark a dependency done or skipped"}
	}
	if role != RoleManager && role != RoleDeveloper && role != RoleTester {
		return &Violation{Code: CodeForbidden, Message: "only a manager, a developer or a tester can mark a dependency done or skipped"}
	}
	return nil
}

// CanMoveDependency is §20.2 rule 1. Status may move either way.
// Done needs how it was verified. Wont needs a reason. The caller writes the decision.
func CanMoveDependency(next DependencyStatus, verify, reason string) *Violation {
	if !next.Valid() {
		return &Violation{Code: CodeStatusNotAllowed, Message: "unknown dependency status"}
	}
	if next == DependencyDone && strings.TrimSpace(verify) == "" {
		return &Violation{Code: CodeEvidenceRequired, Message: "marking a dependency done needs how it was verified"}
	}
	if next == DependencyWont && strings.TrimSpace(reason) == "" {
		return &Violation{Code: CodeReasonRequired, Message: "skipping a dependency needs a reason"}
	}
	return nil
}

// dependencyGap is how many calendar days the agreed date is after today.
// A negative gap means the agreed date has passed. ok is false when there is no date.
// agreed is a calendar date. today is the clock; the day is the server's local date.
func dependencyGap(agreed *time.Time, today time.Time) (int, bool) {
	if agreed == nil || agreed.IsZero() {
		return 0, false
	}
	agreedDay := agreed.UTC().Format("2006-01-02")
	todayDay := today.In(time.Local).Format("2006-01-02")
	start, err := time.Parse("2006-01-02", todayDay)
	end, err2 := time.Parse("2006-01-02", agreedDay)
	if err != nil || err2 != nil {
		return 0, false
	}
	return int(end.Sub(start).Hours() / 24), true
}

// DependencyOverdue is §20.2 rule 3. It returns how many calendar days past the
// agreed date an unfinished dependency is. Zero means it is not overdue: there
// is no date, the date is today or later, or the status is done or wont.
// The agreed date itself is not overdue. The next day is 1.
func DependencyOverdue(agreed *time.Time, status DependencyStatus, today time.Time) int {
	if !status.Open() {
		return 0
	}
	gap, ok := dependencyGap(agreed, today)
	if !ok || gap >= 0 {
		return 0
	}
	return -gap
}

// DependencyDueSoon reports whether an unfinished dependency's agreed date is
// today or within the next 3 calendar days. 模块设计 §4. A missing date, a past
// date, and a finished dependency are not due soon. The third day is included.
func DependencyDueSoon(agreed *time.Time, status DependencyStatus, today time.Time) bool {
	if !status.Open() {
		return false
	}
	gap, ok := dependencyGap(agreed, today)
	return ok && gap >= 0 && gap <= 3
}

// PhaseAfterDependency is §20.2 rule 2. An external dependency does not change
// a requirement's phase status. Callers keep the status this returns.
func PhaseAfterDependency(current Status) Status { return current }

// CanLinkBlocker is §20.2 rule 2. A blocker may point at a dependency in the same project.
// The link does not itself change a phase; blocker rules still decide that.
func CanLinkBlocker(inProject bool) *Violation {
	if !inProject {
		return &Violation{Code: CodeStatusNotAllowed, Message: "the dependency is not in this project"}
	}
	return nil
}
