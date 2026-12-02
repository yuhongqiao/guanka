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

func TestDecideRegister(t *testing.T) {
	cases := []struct {
		name   string
		in     RegisterScope
		pool   bool
		append bool
		note   string
		code   RuleCode
	}{
		{"gate still open", RegisterScope{Pool: false}, false, false, "", ""},
		{"gate open and pool", RegisterScope{Pool: true}, true, false, "", ""},
		{"passed and no choice", RegisterScope{GatePassed: true}, false, false, "", CodeJoinRequired},
		{"change without a reason", RegisterScope{GatePassed: true, Choice: JoinChange, Manager: true}, false, false, "", CodeReasonRequired},
		{"change by a developer", RegisterScope{GatePassed: true, Choice: JoinChange, Reason: "客户加的", Manager: false}, false, false, "", CodeForbidden},
		{"change by an agent manager", RegisterScope{GatePassed: true, Choice: JoinChange, Reason: "客户加的", Manager: true, Agent: true}, true, false, "由项目经理决定是否加入本版本", ""},
		{"manager change", RegisterScope{GatePassed: true, Choice: JoinChange, Reason: " 客户加的 ", Manager: true}, false, true, "", ""},
		{"new into the same version", RegisterScope{GatePassed: true, Choice: JoinNew, Manager: true}, false, false, "", CodeStatusNotAllowed},
		{"new into the backlog", RegisterScope{GatePassed: true, Choice: JoinNew, Pool: true}, true, false, "", ""},
		{"agent is sent to the backlog", RegisterScope{GatePassed: true, Agent: true}, true, false, "由项目经理决定是否加入本版本", ""},
		{"unknown choice", RegisterScope{GatePassed: true, Choice: "later"}, false, false, "", CodeStatusNotAllowed},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DecideRegister(tt.in)
			if codeOf(err) != tt.code {
				t.Fatalf("code %s, want %s (%v)", codeOf(err), tt.code, err)
			}
			if err != nil {
				return
			}
			if got.ToPool != tt.pool || got.Append != tt.append || got.Note != tt.note {
				t.Fatalf("%+v", got)
			}
			if tt.append && got.Reason != "客户加的" {
				t.Fatalf("reason %q", got.Reason)
			}
		})
	}
}

func TestDecideMove(t *testing.T) {
	cases := []struct {
		name        string
		in          MoveScope
		code        RuleCode
		append      bool
		remove, add bool
	}{
		{"neither side has passed", MoveScope{}, "", false, false, false},
		{"into a passed version without a reason", MoveScope{ToPassed: true, Manager: true}, CodeReasonRequired, false, false, false},
		{"out without a reason", MoveScope{FromPassed: true, Manager: true}, CodeReasonRequired, false, false, false},
		{"developer cannot", MoveScope{FromPassed: true, Reason: "先不做", Manager: false}, CodeForbidden, false, false, false},
		{"agent cannot", MoveScope{ToPassed: true, Reason: "先不做", Manager: true, Agent: true}, CodeForbidden, false, false, false},
		{"manager moves in", MoveScope{ToPassed: true, Reason: " 客户加的 ", Manager: true}, "", true, false, true},
		{"manager moves out", MoveScope{FromPassed: true, Reason: "下个版本", Manager: true}, "", false, true, false},
		{"both sides", MoveScope{FromPassed: true, ToPassed: true, Reason: "换版本", Manager: true}, "", true, true, true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DecideMove(tt.in)
			if codeOf(err) != tt.code {
				t.Fatalf("code %s, want %s", codeOf(err), tt.code)
			}
			if err != nil {
				return
			}
			if got.Append != tt.append || got.RecordRemove != tt.remove || got.RecordAdd != tt.add {
				t.Fatalf("%+v", got)
			}
		})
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
