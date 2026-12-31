package domain

import (
	"strings"
	"testing"
)

func TestAcceptanceLinesDropsBlankLines(t *testing.T) {
	got := AcceptanceLines(" 退货成功 \n\n 库存加回\n")
	if len(got) != 2 || got[0] != "退货成功" || got[1] != "库存加回" {
		t.Fatalf("lines = %#v", got)
	}
	if AcceptanceLines("  \n") != nil {
		t.Fatal("blank text still produced a line")
	}
}

func TestAcceptanceLinesStripOneListMarker(t *testing.T) {
	cases := []struct{ in, want string }{
		{"- 积分不够时不能兑换", "积分不够时不能兑换"},
		{"* 星号", "星号"},
		{"+ 加号", "加号"},
		{"1. 第一条", "第一条"},
		{"1) 另一种", "另一种"},
		{"10. 第十条", "第十条"},
		{"12) 第十二", "第十二"},
		{"没有符号", "没有符号"},
		{"行中间的 - 保留", "行中间的 - 保留"},
		{"-1 不是列表", "-1 不是列表"},
		{"- - twice", "- twice"},
		{"(1) 不是", "(1) 不是"},
		{"1.item", "1.item"},
		{"+", "+"},
	}
	for _, tc := range cases {
		got := AcceptanceLines(tc.in)
		if len(got) != 1 || got[0] != tc.want {
			t.Fatalf("%q -> %#v, want %q", tc.in, got, tc.want)
		}
	}
	if got := AcceptanceLines("- \n* \n+ \n1. \n12) \n"); got != nil {
		t.Fatalf("a marker alone is not a criterion: %#v", got)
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
	for _, source := range []string{"", "chat", "import", "internal", "customer", "testing", "wechat", "meeting", "contract", "email", "verbal", "other"} {
		if !RequirementSourceOK(source) {
			t.Fatalf("known source %s rejected", source)
		}
	}
	if RequirementSourceOK("screenshot") {
		t.Fatal("an unknown source was accepted")
	}
}

func TestCanConfirmRequirement(t *testing.T) {
	for _, agent := range []bool{false, true} {
		v := CanConfirmRequirement(agent)
		if (agent && (v == nil || v.Code != CodeForbidden)) || (!agent && v != nil) {
			t.Fatalf("agent %v, got %v", agent, v)
		}
	}
}

func TestArchiveRequirement(t *testing.T) {
	for _, tc := range []struct {
		phase          Status
		tasks, allowed bool
	}{
		{StatusPendingReview, false, false}, {StatusBlocked, false, false}, {StatusInProgress, true, false},
		{StatusInProgress, false, true}, {StatusPassed, false, true}, {StatusSkipped, false, true},
	} {
		if got := CanArchiveRequirement([]Status{tc.phase}, tc.tasks); (got == nil) != tc.allowed {
			t.Errorf("%+v: %v", tc, got)
		}
	}
	for _, tc := range []struct {
		closed, deleted, closeGrant, deleteGrant bool
		want                                     string
	}{
		{false, false, true, false, "close"}, {true, false, true, false, "reopen"},
		{true, false, false, true, "delete"}, {false, true, true, false, ""},
		{true, true, false, true, "restore"}, {false, false, false, false, ""},
	} {
		if got := strings.Join(RequirementActions(tc.closed, tc.deleted, tc.closeGrant, tc.deleteGrant), ","); got != tc.want {
			t.Errorf("%+v: %s", tc, got)
		}
	}
}

func TestRestoreExemptions(t *testing.T) {
	gates := map[Phase]Status{PhaseRequirement: StatusPassed, PhasePrototype: StatusPassed}
	for _, tc := range []struct {
		previous      []string
		first, second Status
		want          string
	}{
		{nil, StatusPassed, StatusSkipped, ""},
		{nil, StatusPassed, StatusInProgress, "prototype"},
		{[]string{"requirement"}, StatusPassed, StatusNotStarted, "requirement,prototype"},
		{[]string{"requirement"}, StatusInProgress, StatusNotStarted, "requirement,prototype"},
	} {
		statuses := make([]Status, len(phases))
		statuses[0], statuses[1] = tc.first, tc.second
		if got := strings.Join(RestoreExemptions(tc.previous, gates, statuses), ","); got != tc.want {
			t.Errorf("%+v: %s", tc, got)
		}
	}
}
