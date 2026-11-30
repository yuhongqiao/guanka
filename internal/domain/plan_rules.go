package domain

import "strings"

// PlanPhase is one phase's stored plan. Dates are YYYY-MM-DD or empty.
// An empty Baseline with a Planned date is a row written before baselines existed:
// the planned date is treated as the baseline until the next change stores it.
type PlanPhase struct {
	Phase    Phase
	Planned  string
	Baseline string
}

// PlanEdit is one date the caller wants to write. New empty means clear the date.
type PlanEdit struct {
	Phase Phase
	New   string
}

// PlanWrite is one phase to persist. FirstSet records the baseline and is not an
// adjustment. Adjustment keeps the existing baseline (or stores the previous planned
// date when the baseline column is still empty).
type PlanWrite struct {
	Phase      Phase
	Planned    string
	Baseline   string
	Old        string
	FirstSet   bool
	Adjustment bool
}

// ShownBaseline is the date the version page and the delivery list call the baseline.
// A planned date with no stored baseline is shown as the baseline.
func ShownBaseline(baseline, planned string) string {
	baseline = strings.TrimSpace(baseline)
	if baseline != "" {
		return baseline
	}
	return strings.TrimSpace(planned)
}

// PlanAdjusted reports whether the shown baseline differs from the current plan.
func PlanAdjusted(baseline, planned string) bool {
	planned = strings.TrimSpace(planned)
	return ShownBaseline(baseline, planned) != planned
}

// ApplyPlanDates decides which phase rows change.
// The first date on a phase (no plan and no baseline yet) is the baseline and needs no reason.
// A later change, including clearing a date or setting one again after a clear, needs a reason.
// Sending the date the phase already has is ignored. One blank reason rejects the whole update.
func ApplyPlanDates(current []PlanPhase, edits []PlanEdit, reason string) ([]PlanWrite, *Violation) {
	by := map[Phase]PlanPhase{}
	for _, row := range current {
		if !row.Phase.Valid() {
			return nil, &Violation{Code: CodeStatusNotAllowed, Message: "unknown phase"}
		}
		if _, ok := by[row.Phase]; ok {
			return nil, &Violation{Code: CodeStatusNotAllowed, Message: "duplicate phase"}
		}
		by[row.Phase] = PlanPhase{
			Phase: row.Phase, Planned: strings.TrimSpace(row.Planned), Baseline: strings.TrimSpace(row.Baseline),
		}
	}
	seen := map[Phase]bool{}
	writes := make([]PlanWrite, 0)
	for _, edit := range edits {
		if !edit.Phase.Valid() {
			return nil, &Violation{Code: CodeStatusNotAllowed, Message: "unknown phase"}
		}
		if seen[edit.Phase] {
			return nil, &Violation{Code: CodeStatusNotAllowed, Message: "duplicate phase"}
		}
		seen[edit.Phase] = true
		cur := by[edit.Phase]
		next := strings.TrimSpace(edit.New)
		if cur.Planned == "" && cur.Baseline == "" {
			if next == "" {
				continue
			}
			writes = append(writes, PlanWrite{Phase: edit.Phase, Planned: next, Baseline: next, FirstSet: true})
			continue
		}
		if cur.Planned == next {
			continue
		}
		baseline := cur.Baseline
		if baseline == "" {
			baseline = cur.Planned
		}
		writes = append(writes, PlanWrite{
			Phase: edit.Phase, Planned: next, Baseline: baseline, Old: cur.Planned, Adjustment: true,
		})
	}
	adjusted := false
	for _, write := range writes {
		if write.Adjustment {
			adjusted = true
		}
	}
	if adjusted && strings.TrimSpace(reason) == "" {
		return nil, &Violation{Code: CodeReasonRequired, Message: "changing a planned date needs a reason"}
	}
	for i := 1; i < len(writes); i++ {
		row := writes[i]
		j := i
		for j > 0 && writes[j-1].Phase.Index() > row.Phase.Index() {
			writes[j] = writes[j-1]
			j--
		}
		writes[j] = row
	}
	return writes, nil
}

// DeliveryClass is how a requirement counts on the delivery list.
// Release passed is "released". Every phase skipped is "skipped". The rest are "in_progress".
func DeliveryClass(statuses map[Phase]Status) string {
	if statuses[PhaseRelease] == StatusPassed {
		return "released"
	}
	for _, phase := range AllPhases() {
		if statuses[phase] != StatusSkipped {
			return "in_progress"
		}
	}
	return "skipped"
}
