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
	ReasonBlockerStale = "blocker_stale"  // an open blocker is older than 3 days
	ReasonPhaseOverdue = "phase_overdue"  // the current gate's plan date has passed
	ReasonSeverity1    = "severity_1"     // an unclosed severity-1 bug
	ReasonBlockerOpen  = "blocker_open"   // an open blocker, none of them older than 3 days
	ReasonPhaseDueSoon = "phase_due_soon" // the current gate is due within 3 days
	ReasonSeverity2    = "severity_2"     // an unclosed severity-2 bug
	ReasonTaskOverdue  = "task_overdue"   // a task is past its due date and still open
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

// CanSetProjectStatus allows pausing or closing an active project, and setting a
// paused or closed project back to active. Any other change is refused.
func CanSetProjectStatus(from, to string) *Violation {
	if !ValidProjectStatus(from) || !ValidProjectStatus(to) {
		return &Violation{Code: CodeStatusNotAllowed, Message: "unknown project status"}
	}
	if from == to {
		return nil
	}
	if from != ProjectActive && to != ProjectActive {
		return &Violation{Code: CodeProjectNotActive, Message: "a paused or closed project can only be set back to active"}
	}
	return nil
}

// HealthFacts is everything the health rule looks at.
// Dates are YYYY-MM-DD. PhasePlanned is empty when there is no current gate or it has no plan date.
// OpenBlockerDays is the age in whole days of each open blocker. 0 means it started today.
type HealthFacts struct {
	Status          string
	OpenBlockerDays []int
	PhasePlanned    string
	Today           string
	OpenSeverity1   int
	OpenSeverity2   int
	OverdueTasks    int
}

// Health is the colour and the reasons that produced it. Reasons is empty for green
// and for a project that is not scored.
type Health struct {
	Level   string
	Reasons []string
}

// ProjectHealth scores one project. 模块设计 §4:
// red when a blocker is older than 3 days, the current gate's plan date has passed,
// or a severity-1 bug is still unclosed. Yellow when none of those hold, but a blocker
// is open, the current gate is due within 3 days, a severity-2 bug is unclosed, or a
// task is overdue. Green otherwise. Paused and closed projects are not scored.
func ProjectHealth(in HealthFacts) Health {
	if in.Status == ProjectPaused || in.Status == ProjectClosed {
		return Health{Reasons: []string{}}
	}
	var red []string
	for _, days := range in.OpenBlockerDays {
		if days > 3 {
			red = append(red, ReasonBlockerStale)
			break
		}
	}
	switch phaseWhen(in.Today, in.PhasePlanned) {
	case phasePast:
		red = append(red, ReasonPhaseOverdue)
	}
	if in.OpenSeverity1 > 0 {
		red = append(red, ReasonSeverity1)
	}
	if len(red) > 0 {
		return Health{Level: HealthRed, Reasons: red}
	}
	var yellow []string
	if len(in.OpenBlockerDays) > 0 {
		yellow = append(yellow, ReasonBlockerOpen)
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
