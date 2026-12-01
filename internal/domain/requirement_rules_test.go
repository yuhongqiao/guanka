package domain

import "testing"

func TestAcceptanceLinesDropsBlankLines(t *testing.T) {
	got := AcceptanceLines(" 退货成功 \n\n 库存加回\n")
	if len(got) != 2 || got[0] != "退货成功" || got[1] != "库存加回" {
		t.Fatalf("lines = %#v", got)
	}
	if AcceptanceLines("  \n") != nil {
		t.Fatal("blank text still produced a line")
	}
}

func TestCanEditRequirementBody(t *testing.T) {
	if CanEditRequirementBody(StatusInProgress) != nil {
		t.Fatal("an open requirement phase can still be edited")
	}
	if got := codeOf(CanEditRequirementBody(StatusPassed)); got != CodeStatusNotAllowed {
		t.Fatalf("passed = %s", got)
	}
}

func TestCanLeaveTheBacklog(t *testing.T) {
	if CanLeaveTheBacklog(true) != nil {
		t.Fatal("a requirement in a version can have tasks and reviews")
	}
	if got := codeOf(CanLeaveTheBacklog(false)); got != CodeStatusNotAllowed {
		t.Fatalf("backlog = %s", got)
	}
}

func TestCanMoveRequirement(t *testing.T) {
	open := []Status{StatusInProgress, StatusNotStarted}
	if CanMoveRequirement(open, false, false, 2) != nil {
		t.Fatal("moving to another open version keeps the tasks")
	}
	if got := codeOf(CanMoveRequirement([]Status{StatusPendingReview}, false, false, 0)); got != CodeStatusNotAllowed {
		t.Fatalf("pending review = %s", got)
	}
	if got := codeOf(CanMoveRequirement(open, true, false, 0)); got != CodeVersionClosed {
		t.Fatalf("closed version = %s", got)
	}
	if got := codeOf(CanMoveRequirement(open, false, true, 1)); got != CodeStatusNotAllowed {
		t.Fatalf("pool with a task = %s", got)
	}
	if CanMoveRequirement(open, false, true, 0) != nil {
		t.Fatal("a requirement with no open tasks can return to the backlog")
	}
}

func TestRequirementRelationAndSource(t *testing.T) {
	if _, ok := ParseRequirementRelation("supplement"); !ok {
		t.Fatal("supplement")
	}
	if _, ok := ParseRequirementRelation(""); !ok {
		t.Fatal("empty relation")
	}
	if _, ok := ParseRequirementRelation("fork"); ok {
		t.Fatal("an unknown relation was accepted")
	}
	if !RequirementSourceOK("chat") || !RequirementSourceOK("import") || !RequirementSourceOK("") {
		t.Fatal("known sources were rejected")
	}
	if RequirementSourceOK("screenshot") {
		t.Fatal("an unknown source was accepted")
	}
}
