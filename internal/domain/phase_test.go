package domain

import (
	"slices"
	"testing"
)

func TestPhaseOrder(t *testing.T) {
	want := []Phase{"requirement", "prototype", "design", "development", "testing", "release"}
	if got := AllPhases(); !slices.Equal(got, want) {
		t.Fatalf("AllPhases() = %v, want %v", got, want)
	}
}

func TestAllPhasesReturnsACopy(t *testing.T) {
	got := AllPhases()
	got[0] = "changed"
	if AllPhases()[0] != PhaseRequirement {
		t.Fatal("changing the returned slice must not change the phase order")
	}
}

func TestPrevious(t *testing.T) {
	tests := []struct {
		phase  Phase
		want   Phase
		wantOK bool
	}{
		{PhaseRequirement, "", false},
		{PhasePrototype, PhaseRequirement, true},
		{PhaseDesign, PhasePrototype, true},
		{PhaseDevelopment, PhaseDesign, true},
		{PhaseTesting, PhaseDevelopment, true},
		{PhaseRelease, PhaseTesting, true},
		{"unknown", "", false},
	}
	for _, tt := range tests {
		got, ok := tt.phase.Previous()
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("%q.Previous() = %q, %v; want %q, %v", tt.phase, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestEveryStatusHasAnIcon(t *testing.T) {
	seen := map[string]Status{}
	for _, s := range AllStatuses() {
		icon := s.Icon()
		if icon == "?" {
			t.Errorf("status %q has no icon", s)
		}
		if other, dup := seen[icon]; dup {
			t.Errorf("statuses %q and %q share the icon %s", other, s, icon)
		}
		seen[icon] = s
	}
}

func TestViolationKinds(t *testing.T) {
	permission := []RuleCode{CodeForbidden, CodeNotAnApprover}
	state := []RuleCode{CodePreviousPhaseNotPassed, CodeTaskAlreadyClaimed, CodeEvidenceRequired}
	for _, code := range permission {
		if !(&Violation{Code: code}).IsPermission() {
			t.Errorf("%s should be a permission violation", code)
		}
	}
	for _, code := range state {
		if (&Violation{Code: code}).IsPermission() {
			t.Errorf("%s should be a state violation", code)
		}
	}
}
