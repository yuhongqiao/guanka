package domain

import "time"

// Project status values stored on project.status. 模块设计 §4.
const (
	ProjectActive = "active"
	ProjectPaused = "paused"
	ProjectClosed = "closed"
)

// Health levels. An empty level means the project is paused or closed and is not scored.
const (
	HealthRed    = "red"
	HealthYellow = "yellow"
	HealthGreen  = "green"
)

// Health reason codes. The web translates them; the API does not send sentences.
const (
	ReasonBlockerStale      = "blocker_stale"       // an open blocker older than 3 days, with no on-time dependency
	ReasonPhaseOverdue      = "phase_overdue"       // the current gate's plan date has passed
	ReasonSeverity1         = "severity_1"          // an unclosed severity-1 bug
	ReasonDependencyOverdue = "dependency_overdue"  // an external dependency is past its agreed date
	ReasonBlockerOpen       = "blocker_open"        // an open blocker that is not waiting on a dependency
	ReasonWaitingDependency = "waiting_dependency"  // an open blocker links a dependency that is not overdue
	ReasonPhaseDueSoon      = "phase_due_soon"      // the current gate is due within 3 days
	ReasonSeverity2         = "severity_2"          // an unclosed severity-2 bug
	ReasonTaskOverdue       = "task_overdue"        // a task is past its due date and still open
	ReasonDependencyDueSoon = "dependency_due_soon" // an unfinished dependency is due within 3 days
)

// ValidProjectStatus reports whether status is one of the three project states.
func ValidProjectStatus(status string) bool {
	return status == ProjectActive || status == ProjectPaused || status == ProjectClosed
}

// ProjectAcceptsWrite refuses every write on a paused or closed project.
// Changing the project back to active is decided by CanSetProjectStatus, not here.
func ProjectAcceptsWrite(status string) *Violation {
	if status == ProjectPaused || status == ProjectClosed {
		return &Violation{Code: CodeProjectNotActive, Message: "this project is paused or closed"}
	}
	return nil
}

// CanSetProjectStatus allows pausing or closing an active project, closing a
// paused project, and setting a paused or closed project back to active.
// A closed project cannot be paused. 模块设计 §4.
func CanSetProjectStatus(from, to string) *Violation {
	if !ValidProjectStatus(from) || !ValidProjectStatus(to) {
		return &Violation{Code: CodeStatusNotAllowed, Message: "unknown project status"}
	}
	if from == to {
		return nil
	}
	if from == ProjectClosed && to != ProjectActive {
		return &Violation{Code: CodeProjectNotActive, Message: "a closed project can only be set back to active"}
	}
	return nil
}

// OpenBlocker is one unresolved blocker.
// Days is its age in whole days. 0 means it started today. Negative means the start is still in the future.
// Linked is true when it points at an external dependency.
// LinkOverdue is true when that dependency is past its agreed date and not finished.
type OpenBlocker struct {
	Days        int
	Linked      bool
	LinkOverdue bool
}

// HealthFacts is everything the health rule looks at.
// Dates are YYYY-MM-DD. PhasePlanned is empty when there is no current gate or it has no plan date.
// OverdueDependencies and DueSoonDependencies count external dependencies on the project.
// Due soon means the agreed date is today or within the next 3 days, and the dependency is not finished.
type HealthFacts struct {
	Status              string
	OpenBlockers        []OpenBlocker
	PhasePlanned        string
	Today               string
	OpenSeverity1       int
	OpenSeverity2       int
	OverdueTasks        int
	OverdueDependencies int
	DueSoonDependencies int
}

// Health is the colour and the reasons that produced it. Reasons is empty for green
// and for a project that is not scored. A red score keeps only the red reasons.
type Health struct {
	Level   string
	Reasons []string
}

// ProjectHealth scores one project. 模块设计 §4.
// Red: the current gate's plan date has passed, a severity-1 bug is unclosed,
// an external dependency is overdue, or a blocker is older than 3 days and either
// has no linked dependency or that dependency is already overdue.
// Yellow when none of those hold, but a blocker is open (including one older than
// 3 days that links a dependency which is not overdue), the current gate is due
// within 3 days, a severity-2 bug is unclosed, a task is overdue, or an unfinished
// external dependency is due within 3 days.
// Green otherwise. Paused and closed projects are not scored.
func ProjectHealth(in HealthFacts) Health {
	if in.Status == ProjectPaused || in.Status == ProjectClosed {
		return Health{Reasons: []string{}}
	}
	var stale, waiting, open bool
	for _, blocker := range in.OpenBlockers {
		switch {
		case blocker.Days > 3 && (!blocker.Linked || blocker.LinkOverdue):
			stale = true
		case blocker.Linked && !blocker.LinkOverdue:
			waiting = true
		default:
			open = true
		}
	}
	var red []string
	if stale {
		red = append(red, ReasonBlockerStale)
	}
	if phaseWhen(in.Today, in.PhasePlanned) == phasePast {
		red = append(red, ReasonPhaseOverdue)
	}
	if in.OpenSeverity1 > 0 {
		red = append(red, ReasonSeverity1)
	}
	if in.OverdueDependencies > 0 {
		red = append(red, ReasonDependencyOverdue)
	}
	if len(red) > 0 {
		return Health{Level: HealthRed, Reasons: red}
	}
	var yellow []string
	if open {
		yellow = append(yellow, ReasonBlockerOpen)
	}
	if waiting {
		yellow = append(yellow, ReasonWaitingDependency)
	}
	if phaseWhen(in.Today, in.PhasePlanned) == phaseSoon {
		yellow = append(yellow, ReasonPhaseDueSoon)
	}
	if in.OpenSeverity2 > 0 {
		yellow = append(yellow, ReasonSeverity2)
	}
	if in.OverdueTasks > 0 {
		yellow = append(yellow, ReasonTaskOverdue)
	}
	if in.DueSoonDependencies > 0 {
		yellow = append(yellow, ReasonDependencyDueSoon)
	}
	if len(yellow) > 0 {
		return Health{Level: HealthYellow, Reasons: yellow}
	}
	return Health{Level: HealthGreen, Reasons: []string{}}
}

type phaseRelation int

const (
	phaseNone phaseRelation = iota
	phasePast
	phaseSoon
	phaseLater
)

// phaseWhen reports how a plan date sits against today. "Within 3 days" includes today
// and the third day after today. A missing or unreadable date is neither late nor soon.
func phaseWhen(today, planned string) phaseRelation {
	if today == "" || planned == "" {
		return phaseNone
	}
	start, err1 := time.Parse("2006-01-02", today)
	end, err2 := time.Parse("2006-01-02", planned)
	if err1 != nil || err2 != nil {
		return phaseNone
	}
	days := int(end.Sub(start).Hours() / 24)
	switch {
	case days < 0:
		return phasePast
	case days <= 3:
		return phaseSoon
	default:
		return phaseLater
	}
}
