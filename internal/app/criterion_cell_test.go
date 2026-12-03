package app

import "testing"

func TestCriterionCellStripsTheStoredMarker(t *testing.T) {
	vote := Ballot{Conclusion: "pass", Checks: []Check{{Text: "REQ-001: - xxx", Result: "pass"}}}
	if got := criterionCell(vote, "REQ-001: xxx"); got != "通过" {
		t.Fatalf("stripped match = %q", got)
	}
	if got := criterionCell(vote, "REQ-002: xxx"); got != "—" {
		t.Fatalf("other row = %q", got)
	}
	gate := Ballot{Conclusion: "pass", Checks: []Check{{Text: "能结账", Result: "fail"}}}
	if got := criterionCell(gate, "能结账"); got != "不通过" {
		t.Fatalf("gate criterion = %q", got)
	}
	if got := criterionCell(gate, "能结账 - 备注"); got != "—" {
		t.Fatalf("gate text must stay exact, got %q", got)
	}
}
