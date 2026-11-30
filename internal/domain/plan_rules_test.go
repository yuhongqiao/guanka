package domain

import "testing"

func TestApplyPlanDates(t *testing.T) {
	empty := []PlanPhase{{Phase: PhaseDevelopment}}
	legacy := []PlanPhase{{Phase: PhaseDevelopment, Planned: "2026-12-01"}}
	based := []PlanPhase{{Phase: PhaseDevelopment, Planned: "2026-12-01", Baseline: "2026-12-01"}}
	cleared := []PlanPhase{{Phase: PhaseDevelopment, Baseline: "2026-12-01"}}
	tests := []struct {
		name    string
		current []PlanPhase
		edits   []PlanEdit
		reason  string
		want    []PlanWrite
		code    RuleCode
	}{
		{name: "no edits", current: based},
		{
			name: "first date needs no reason", current: empty,
			edits: []PlanEdit{{Phase: PhaseDevelopment, New: "2026-12-01"}},
			want:  []PlanWrite{{Phase: PhaseDevelopment, Planned: "2026-12-01", Baseline: "2026-12-01", FirstSet: true}},
		},
		{
			name: "several first dates",
			current: []PlanPhase{
				{Phase: PhaseTesting},
				{Phase: PhaseDevelopment},
			},
			edits: []PlanEdit{
				{Phase: PhaseTesting, New: "2026-12-20"},
				{Phase: PhaseDevelopment, New: "2026-12-08"},
			},
			want: []PlanWrite{
				{Phase: PhaseDevelopment, Planned: "2026-12-08", Baseline: "2026-12-08", FirstSet: true},
				{Phase: PhaseTesting, Planned: "2026-12-20", Baseline: "2026-12-20", FirstSet: true},
			},
		},
		{
			name: "change without a reason", current: based,
			edits: []PlanEdit{{Phase: PhaseDevelopment, New: "2026-12-08"}},
			code:  CodeReasonRequired,
		},
		{
			name: "spaces are not a reason", current: based, reason: " \n",
			edits: []PlanEdit{{Phase: PhaseDevelopment, New: "2026-12-08"}},
			code:  CodeReasonRequired,
		},
		{
			name: "change keeps the baseline", current: based, reason: "排期后移",
			edits: []PlanEdit{{Phase: PhaseDevelopment, New: "2026-12-08"}},
			want: []PlanWrite{{
				Phase: PhaseDevelopment, Planned: "2026-12-08", Baseline: "2026-12-01",
				Old: "2026-12-01", Adjustment: true,
			}},
		},
		{
			name: "legacy planned date becomes the stored baseline", current: legacy, reason: "补记",
			edits: []PlanEdit{{Phase: PhaseDevelopment, New: "2026-12-08"}},
			want: []PlanWrite{{
				Phase: PhaseDevelopment, Planned: "2026-12-08", Baseline: "2026-12-01",
				Old: "2026-12-01", Adjustment: true,
			}},
		},
		{
			name: "clear needs a reason", current: based,
			edits: []PlanEdit{{Phase: PhaseDevelopment, New: ""}},
			code:  CodeReasonRequired,
		},
		{
			name: "clear keeps the baseline", current: based, reason: "这关先不定",
			edits: []PlanEdit{{Phase: PhaseDevelopment, New: "  "}},
			want: []PlanWrite{{
				Phase: PhaseDevelopment, Baseline: "2026-12-01", Old: "2026-12-01", Adjustment: true,
			}},
		},
		{name: "clearing an empty date is ignored", current: empty, edits: []PlanEdit{{Phase: PhaseDevelopment}}},
		{
			name: "setting a date after a clear needs a reason", current: cleared,
			edits: []PlanEdit{{Phase: PhaseDevelopment, New: "2026-12-15"}},
			code:  CodeReasonRequired,
		},
		{
			name: "setting a date after a clear keeps the baseline", current: cleared, reason: "重新排",
			edits: []PlanEdit{{Phase: PhaseDevelopment, New: "2026-12-15"}},
			want: []PlanWrite{{
				Phase: PhaseDevelopment, Planned: "2026-12-15", Baseline: "2026-12-01", Adjustment: true,
			}},
		},
		{
			name: "the same date is ignored", current: based, reason: "没改",
			edits: []PlanEdit{{Phase: PhaseDevelopment, New: "2026-12-01"}},
		},
		{
			name:    "a first date cannot hide a change that has no reason",
			current: []PlanPhase{{Phase: PhaseDevelopment, Planned: "2026-12-01", Baseline: "2026-12-01"}, {Phase: PhaseTesting}},
			edits: []PlanEdit{
				{Phase: PhaseTesting, New: "2026-12-20"},
				{Phase: PhaseDevelopment, New: "2026-12-08"},
			},
			code: CodeReasonRequired,
		},
		{
			name:    "a first date and a change share one reason",
			current: []PlanPhase{{Phase: PhaseDevelopment, Planned: "2026-12-01", Baseline: "2026-12-01"}, {Phase: PhaseTesting}},
			reason:  "一起调",
			edits: []PlanEdit{
				{Phase: PhaseTesting, New: "2026-12-20"},
				{Phase: PhaseDevelopment, New: "2026-12-08"},
			},
			want: []PlanWrite{
				{Phase: PhaseDevelopment, Planned: "2026-12-08", Baseline: "2026-12-01", Old: "2026-12-01", Adjustment: true},
				{Phase: PhaseTesting, Planned: "2026-12-20", Baseline: "2026-12-20", FirstSet: true},
			},
		},
		{
			name: "unknown phase", current: empty,
			edits: []PlanEdit{{Phase: "launch", New: "2026-12-01"}},
			code:  CodeStatusNotAllowed,
		},
		{
			name: "duplicate phase", current: empty,
			edits: []PlanEdit{
				{Phase: PhaseDevelopment, New: "2026-12-01"},
				{Phase: PhaseDevelopment, New: "2026-12-02"},
			},
			code: CodeStatusNotAllowed,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ApplyPlanDates(test.current, test.edits, test.reason)
			if test.code != "" {
				if err == nil || err.Code != test.code {
					t.Fatalf("got %v %v, want %s", got, err, test.code)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(test.want) {
				t.Fatalf("got %+v, want %+v", got, test.want)
			}
			for i := range got {
				if got[i] != test.want[i] {
					t.Fatalf("row %d got %+v, want %+v", i, got[i], test.want[i])
				}
			}
		})
	}
}

func TestShownBaselineAndDeliveryClass(t *testing.T) {
	if ShownBaseline("", "2026-12-01") != "2026-12-01" || PlanAdjusted("", "2026-12-01") {
		t.Fatal("a planned date with no stored baseline is the baseline")
	}
	if !PlanAdjusted("2026-12-01", "2026-12-08") || ShownBaseline("2026-12-01", "2026-12-08") != "2026-12-01" {
		t.Fatal("an adjustment keeps the stored baseline")
	}
	if PlanAdjusted("", "") || ShownBaseline("  ", "") != "" {
		t.Fatal("empty plan")
	}
	all := map[Phase]Status{}
	for _, phase := range AllPhases() {
		all[phase] = StatusSkipped
	}
	if DeliveryClass(all) != "skipped" {
		t.Fatal("all skipped")
	}
	all[PhaseRelease] = StatusPassed
	if DeliveryClass(all) != "released" {
		t.Fatal("release passed wins")
	}
	if DeliveryClass(map[Phase]Status{PhaseRequirement: StatusInProgress}) != "in_progress" {
		t.Fatal("the rest are in progress")
	}
	if DeliveryClass(nil) != "in_progress" {
		t.Fatal("missing phases are in progress")
	}
}
