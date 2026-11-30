package domain

import "testing"

func TestProjectHealth(t *testing.T) {
	today := "2026-11-30"
	green := HealthFacts{Status: ProjectActive, Today: today}
	tests := []struct {
		name    string
		in      HealthFacts
		level   string
		reasons []string
	}{
		{name: "green when nothing is wrong", in: green, level: HealthGreen},
		{name: "red when a blocker is older than 3 days", in: with(green, func(f *HealthFacts) { f.OpenBlockers = []OpenBlocker{{Days: 4}} }), level: HealthRed, reasons: []string{ReasonBlockerStale}},
		{name: "a blocker of exactly 3 days is yellow", in: with(green, func(f *HealthFacts) { f.OpenBlockers = []OpenBlocker{{Days: 3}} }), level: HealthYellow, reasons: []string{ReasonBlockerOpen}},
		{name: "a blocker that started today is yellow", in: with(green, func(f *HealthFacts) { f.OpenBlockers = []OpenBlocker{{Days: 0}} }), level: HealthYellow, reasons: []string{ReasonBlockerOpen}},
		{name: "red when a blocker older than 3 days links an overdue dependency", in: with(green, func(f *HealthFacts) {
			f.OpenBlockers = []OpenBlocker{{Days: 5, Linked: true, LinkOverdue: true}}
		}), level: HealthRed, reasons: []string{ReasonBlockerStale}},
		{name: "a blocker older than 3 days that waits on a dependency that is not overdue is yellow", in: with(green, func(f *HealthFacts) {
			f.OpenBlockers = []OpenBlocker{{Days: 5, Linked: true}}
		}), level: HealthYellow, reasons: []string{ReasonWaitingDependency}},
		{name: "a fresh blocker that waits on a dependency that is not overdue is yellow", in: with(green, func(f *HealthFacts) {
			f.OpenBlockers = []OpenBlocker{{Days: 0, Linked: true}}
		}), level: HealthYellow, reasons: []string{ReasonWaitingDependency}},
		{name: "an ordinary blocker and one waiting on a dependency are both yellow reasons", in: with(green, func(f *HealthFacts) {
			f.OpenBlockers = []OpenBlocker{{Days: 1}, {Days: 5, Linked: true}}
		}), level: HealthYellow, reasons: []string{ReasonBlockerOpen, ReasonWaitingDependency}},
		{name: "red when the current gate's plan date has passed", in: with(green, func(f *HealthFacts) { f.PhasePlanned = "2026-11-29" }), level: HealthRed, reasons: []string{ReasonPhaseOverdue}},
		{name: "yellow when the current gate is due today", in: with(green, func(f *HealthFacts) { f.PhasePlanned = today }), level: HealthYellow, reasons: []string{ReasonPhaseDueSoon}},
		{name: "yellow when the current gate is due in 3 days", in: with(green, func(f *HealthFacts) { f.PhasePlanned = "2026-12-03" }), level: HealthYellow, reasons: []string{ReasonPhaseDueSoon}},
		{name: "green when the current gate is due in 4 days", in: with(green, func(f *HealthFacts) { f.PhasePlanned = "2026-12-04" }), level: HealthGreen},
		{name: "green when the current gate has no plan date", in: green, level: HealthGreen},
		{name: "red when a severity-1 bug is unclosed", in: with(green, func(f *HealthFacts) { f.OpenSeverity1 = 1 }), level: HealthRed, reasons: []string{ReasonSeverity1}},
		{name: "yellow when a severity-2 bug is unclosed", in: with(green, func(f *HealthFacts) { f.OpenSeverity2 = 2 }), level: HealthYellow, reasons: []string{ReasonSeverity2}},
		{name: "yellow when a task is overdue", in: with(green, func(f *HealthFacts) { f.OverdueTasks = 1 }), level: HealthYellow, reasons: []string{ReasonTaskOverdue}},
		{name: "red when an external dependency is overdue", in: with(green, func(f *HealthFacts) { f.OverdueDependencies = 1 }), level: HealthRed, reasons: []string{ReasonDependencyOverdue}},
		{name: "yellow when an external dependency is due within 3 days", in: with(green, func(f *HealthFacts) { f.DueSoonDependencies = 1 }), level: HealthYellow, reasons: []string{ReasonDependencyDueSoon}},
		{
			name: "red wins and keeps every red reason",
			in: with(green, func(f *HealthFacts) {
				f.OpenBlockers = []OpenBlocker{{Days: 1}, {Days: 5}, {Days: 8, Linked: true}}
				f.PhasePlanned = "2026-11-01"
				f.OpenSeverity1 = 1
				f.OpenSeverity2 = 1
				f.OverdueTasks = 4
				f.OverdueDependencies = 2
				f.DueSoonDependencies = 1
			}),
			level:   HealthRed,
			reasons: []string{ReasonBlockerStale, ReasonPhaseOverdue, ReasonSeverity1, ReasonDependencyOverdue},
		},
		{name: "paused projects are not scored", in: with(green, func(f *HealthFacts) {
			f.Status = ProjectPaused
			f.OpenSeverity1 = 1
			f.OverdueDependencies = 3
		}), level: ""},
		{name: "closed projects are not scored", in: with(green, func(f *HealthFacts) { f.Status = ProjectClosed; f.OverdueTasks = 3 }), level: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ProjectHealth(tt.in)
			if got.Level != tt.level {
				t.Fatalf("level %q, want %q (%v)", got.Level, tt.level, got.Reasons)
			}
			if len(got.Reasons) != len(tt.reasons) {
				t.Fatalf("reasons %v, want %v", got.Reasons, tt.reasons)
			}
			for i := range tt.reasons {
				if got.Reasons[i] != tt.reasons[i] {
					t.Fatalf("reasons %v, want %v", got.Reasons, tt.reasons)
				}
			}
		})
	}
}

func TestProjectStatusChanges(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
		want RuleCode
	}{
		{name: "active stays active", from: ProjectActive, to: ProjectActive},
		{name: "active can pause", from: ProjectActive, to: ProjectPaused},
		{name: "active can close", from: ProjectActive, to: ProjectClosed},
		{name: "paused can return to active", from: ProjectPaused, to: ProjectActive},
		{name: "paused can close", from: ProjectPaused, to: ProjectClosed},
		{name: "closed can return to active", from: ProjectClosed, to: ProjectActive},
		{name: "closed cannot pause", from: ProjectClosed, to: ProjectPaused, want: CodeProjectNotActive},
		{name: "unknown source", from: "later", to: ProjectActive, want: CodeStatusNotAllowed},
		{name: "unknown target", from: ProjectActive, to: "later", want: CodeStatusNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := codeOf(CanSetProjectStatus(tt.from, tt.to)); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
	if codeOf(ProjectAcceptsWrite(ProjectActive)) != "" || codeOf(ProjectAcceptsWrite("")) != "" {
		t.Fatal("an active project accepts writes")
	}
	if codeOf(ProjectAcceptsWrite(ProjectPaused)) != CodeProjectNotActive || codeOf(ProjectAcceptsWrite(ProjectClosed)) != CodeProjectNotActive {
		t.Fatal("paused and closed projects refuse writes")
	}
}

func with(base HealthFacts, edit func(*HealthFacts)) HealthFacts {
	edit(&base)
	return base
}
