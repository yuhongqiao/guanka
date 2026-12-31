package domain

import (
	"slices"
	"testing"
)

func codeOf(v *Violation) RuleCode {
	if v == nil {
		return ""
	}
	return v.Code
}

func TestAllowRejectsUnknownRoleAndAction(t *testing.T) {
	if got := codeOf(Allow("nope", false, false, ActionView)); got != CodeForbidden {
		t.Fatalf("unknown role: %s", got)
	}
	if got := codeOf(Allow(RoleManager, true, true, ActionView)); got != "" {
		t.Fatalf("agent with a real role should still be allowed to view, got %s", got)
	}
	if got := codeOf(Allow(RoleManager, true, true, "nope")); got != CodeForbidden {
		t.Fatalf("unknown action: %s", got)
	}
	if got := codeOf(Allow("nope", true, true, ActionApprove)); got != CodeForbidden {
		t.Fatalf("unknown role must fail closed even for an agent, got %s", got)
	}
}

func TestPermissionMatrixEveryHumanCell(t *testing.T) {
	// want is the code when the person is not the phase approver.
	// Only ActionApprove changes when they are.
	cells := []struct {
		role   Role
		action Action
		want   RuleCode
	}{
		{RoleManager, ActionView, ""},
		{RoleDeveloper, ActionView, ""},
		{RoleTester, ActionView, ""},
		{RoleProduct, ActionView, ""},
		{RoleBusiness, ActionView, ""},
		{RoleGuest, ActionView, ""},

		{RoleManager, ActionRequirement, ""},
		{RoleDeveloper, ActionRequirement, ""},
		{RoleTester, ActionRequirement, ""},
		{RoleProduct, ActionRequirement, ""},
		{RoleBusiness, ActionRequirement, CodeForbidden},
		{RoleGuest, ActionRequirement, CodeForbidden},
		{RoleManager, ActionPlan, ""},
		{RoleDeveloper, ActionPlan, ""},
		{RoleTester, ActionPlan, ""},
		{RoleProduct, ActionPlan, CodeForbidden},
		{RoleBusiness, ActionPlan, CodeForbidden},
		{RoleGuest, ActionPlan, CodeForbidden},

		{RoleManager, ActionWorkTask, ""},
		{RoleDeveloper, ActionWorkTask, ""},
		{RoleTester, ActionWorkTask, ""},
		{RoleProduct, ActionWorkTask, CodeForbidden},
		{RoleBusiness, ActionWorkTask, CodeForbidden},
		{RoleGuest, ActionWorkTask, CodeForbidden},

		{RoleManager, ActionSetPhase, ""},
		{RoleDeveloper, ActionSetPhase, ""},
		{RoleTester, ActionSetPhase, ""},
		{RoleProduct, ActionSetPhase, CodeForbidden},
		{RoleBusiness, ActionSetPhase, CodeForbidden},
		{RoleGuest, ActionSetPhase, CodeForbidden},

		{RoleManager, ActionSkipOrForce, ""},
		{RoleDeveloper, ActionSkipOrForce, CodeForbidden},
		{RoleTester, ActionSkipOrForce, CodeForbidden},
		{RoleProduct, ActionSkipOrForce, CodeForbidden},
		{RoleBusiness, ActionSkipOrForce, CodeForbidden},
		{RoleGuest, ActionSkipOrForce, CodeForbidden},

		{RoleManager, ActionRequestReview, ""},
		{RoleDeveloper, ActionRequestReview, ""},
		{RoleTester, ActionRequestReview, ""},
		{RoleProduct, ActionRequestReview, CodeForbidden},
		{RoleBusiness, ActionRequestReview, CodeForbidden},
		{RoleGuest, ActionRequestReview, CodeForbidden},

		{RoleManager, ActionApprove, CodeNotAnApprover},
		{RoleDeveloper, ActionApprove, CodeNotAnApprover},
		{RoleTester, ActionApprove, CodeNotAnApprover},
		{RoleProduct, ActionApprove, CodeNotAnApprover},
		{RoleBusiness, ActionApprove, CodeNotAnApprover},
		{RoleGuest, ActionApprove, CodeForbidden},

		{RoleManager, ActionComment, ""},
		{RoleDeveloper, ActionComment, ""},
		{RoleTester, ActionComment, ""},
		{RoleProduct, ActionComment, ""},
		{RoleBusiness, ActionComment, ""},
		{RoleGuest, ActionComment, CodeForbidden},

		{RoleManager, ActionEditDoc, ""},
		{RoleDeveloper, ActionEditDoc, ""},
		{RoleTester, ActionEditDoc, ""},
		{RoleProduct, ActionEditDoc, ""},
		{RoleBusiness, ActionEditDoc, ""},
		{RoleGuest, ActionEditDoc, CodeForbidden},

		{RoleManager, ActionReportBug, ""},
		{RoleDeveloper, ActionReportBug, ""},
		{RoleTester, ActionReportBug, ""},
		{RoleProduct, ActionReportBug, ""},
		{RoleBusiness, ActionReportBug, ""},
		{RoleGuest, ActionReportBug, CodeForbidden},

		{RoleManager, ActionCloseBug, ""},
		{RoleDeveloper, ActionCloseBug, CodeForbidden},
		{RoleTester, ActionCloseBug, ""},
		{RoleProduct, ActionCloseBug, CodeForbidden},
		{RoleBusiness, ActionCloseBug, CodeForbidden},
		{RoleGuest, ActionCloseBug, CodeForbidden},

		{RoleManager, ActionManage, ""},
		{RoleDeveloper, ActionManage, CodeForbidden},
		{RoleTester, ActionManage, CodeForbidden},
		{RoleProduct, ActionManage, CodeForbidden},
		{RoleBusiness, ActionManage, CodeForbidden},
		{RoleGuest, ActionManage, CodeForbidden},
	}
	if len(cells) != len(AllRoles())*len(AllActions()) {
		t.Fatalf("matrix has %d cells, want %d", len(cells), len(AllRoles())*len(AllActions()))
	}
	seen := map[[2]string]bool{}
	for _, cell := range cells {
		key := [2]string{string(cell.role), string(cell.action)}
		if seen[key] {
			t.Fatalf("duplicate cell %s %s", cell.role, cell.action)
		}
		seen[key] = true
		for _, approver := range []bool{false, true} {
			want := cell.want
			if cell.action == ActionApprove && approver && cell.role != RoleGuest {
				want = ""
			}
			got := codeOf(Allow(cell.role, false, approver, cell.action))
			if got != want {
				t.Errorf("role %s approver %v action %s = %s, want %s", cell.role, approver, cell.action, got, want)
			}
		}
	}
}

func TestAgentNeedsBothItsRoleAndTheAgentColumn(t *testing.T) {
	// The agent column of §8: an agent never skips, forces, approves or manages.
	agentColumn := []Action{ActionView, ActionRequirement, ActionPlan, ActionWorkTask, ActionSetPhase, ActionRequestReview, ActionComment, ActionEditDoc, ActionReportBug}
	allowed := map[Role][]Action{
		RoleManager:   agentColumn,
		RoleDeveloper: agentColumn,
		RoleTester:    agentColumn,
		RoleProduct:   {ActionView, ActionRequirement, ActionComment, ActionEditDoc, ActionReportBug},
		RoleBusiness:  {ActionView, ActionComment, ActionEditDoc, ActionReportBug},
		RoleGuest:     {ActionView},
	}
	if len(allowed) != len(AllRoles()) {
		t.Fatal("agent expectations do not cover every role")
	}
	for _, role := range AllRoles() {
		for _, action := range AllActions() {
			want := CodeForbidden
			if slices.Contains(allowed[role], action) {
				want = ""
			}
			for _, approver := range []bool{false, true} {
				got := Allow(role, true, approver, action)
				if codeOf(got) != want {
					t.Errorf("agent role %s approver %v action %s = %s, want %s", role, approver, action, codeOf(got), want)
				}
				if got != nil && got.Message == "" {
					t.Errorf("agent refusal for role %s action %s has an empty message", role, action)
				}
			}
		}
	}
}

func TestDeveloperAndTesterShareEveryCell(t *testing.T) {
	for _, action := range AllActions() {
		if action == ActionCloseBug {
			continue
		}
		for _, approver := range []bool{false, true} {
			dev := codeOf(Allow(RoleDeveloper, false, approver, action))
			tester := codeOf(Allow(RoleTester, false, approver, action))
			if dev != tester {
				t.Errorf("action %s approver %v: developer %s, tester %s", action, approver, dev, tester)
			}
		}
	}
	if codeOf(Allow(RoleTester, false, false, ActionCloseBug)) != "" {
		t.Fatal("tester close")
	}
	if codeOf(Allow(RoleDeveloper, false, false, ActionCloseBug)) != CodeForbidden {
		t.Fatal("developer close cell")
	}
}

func TestLastManagerAndApprover(t *testing.T) {
	if codeOf(KeepLastManager(1, true)) != CodeLastManager {
		t.Fatal("the last manager stays")
	}
	if KeepLastManager(2, true) != nil || KeepLastManager(1, false) != nil {
		t.Fatal("other changes are allowed")
	}
	if !ApproverAllowed(RoleDeveloper, true) || ApproverAllowed(RoleGuest, true) || ApproverAllowed(RoleManager, false) {
		t.Fatal("approver eligibility")
	}
}

func TestSchedulePermissions(t *testing.T) {
	type check func(Role, bool) *Violation
	checks := []struct {
		name    string
		fn      check
		humans  map[Role]RuleCode
		agents  map[Role]RuleCode
		message string
	}{
		{
			name: "edit",
			fn:   CanEditSchedule,
			humans: map[Role]RuleCode{
				RoleManager: "", RoleDeveloper: "", RoleTester: "", RoleProduct: CodeForbidden, RoleBusiness: CodeForbidden, RoleGuest: CodeForbidden,
			},
			agents: map[Role]RuleCode{
				RoleManager: "", RoleDeveloper: "", RoleTester: "", RoleProduct: CodeForbidden, RoleBusiness: CodeForbidden, RoleGuest: CodeForbidden,
			},
		},
		{
			name: "reach",
			fn:   CanReachMilestone,
			humans: map[Role]RuleCode{
				RoleManager: "", RoleDeveloper: "", RoleTester: "", RoleProduct: CodeForbidden, RoleBusiness: CodeForbidden, RoleGuest: CodeForbidden,
			},
			agents: map[Role]RuleCode{
				RoleManager: CodeForbidden, RoleDeveloper: CodeForbidden, RoleTester: CodeForbidden, RoleProduct: CodeForbidden, RoleBusiness: CodeForbidden, RoleGuest: CodeForbidden,
			},
			message: "only a person can mark a milestone reached",
		},
		{
			name: "unreach",
			fn:   CanUnreachMilestone,
			humans: map[Role]RuleCode{
				RoleManager: "", RoleDeveloper: CodeForbidden, RoleTester: CodeForbidden, RoleProduct: CodeForbidden, RoleBusiness: CodeForbidden, RoleGuest: CodeForbidden,
			},
			agents: map[Role]RuleCode{
				RoleManager: CodeForbidden, RoleDeveloper: CodeForbidden, RoleTester: CodeForbidden, RoleProduct: CodeForbidden, RoleBusiness: CodeForbidden, RoleGuest: CodeForbidden,
			},
			message: "only a person can undo a reached milestone",
		},
		{
			name: "delete milestone",
			fn:   CanDeleteMilestone,
			humans: map[Role]RuleCode{
				RoleManager: "", RoleDeveloper: CodeForbidden, RoleTester: CodeForbidden, RoleProduct: CodeForbidden, RoleBusiness: CodeForbidden, RoleGuest: CodeForbidden,
			},
			agents: map[Role]RuleCode{
				RoleManager: CodeForbidden, RoleDeveloper: CodeForbidden, RoleTester: CodeForbidden, RoleProduct: CodeForbidden, RoleBusiness: CodeForbidden, RoleGuest: CodeForbidden,
			},
			message: "only a person can delete a milestone",
		},
		{
			name: "delete line",
			fn:   CanDeleteLine,
			humans: map[Role]RuleCode{
				RoleManager: "", RoleDeveloper: CodeForbidden, RoleTester: CodeForbidden, RoleProduct: CodeForbidden, RoleBusiness: CodeForbidden, RoleGuest: CodeForbidden,
			},
			agents: map[Role]RuleCode{
				RoleManager: CodeForbidden, RoleDeveloper: CodeForbidden, RoleTester: CodeForbidden, RoleProduct: CodeForbidden, RoleBusiness: CodeForbidden, RoleGuest: CodeForbidden,
			},
			message: "only a person can delete a line",
		},
	}
	for _, check := range checks {
		for _, role := range AllRoles() {
			if got := codeOf(check.fn(role, false)); got != check.humans[role] {
				t.Errorf("%s human %s = %s, want %s", check.name, role, got, check.humans[role])
			}
			got := check.fn(role, true)
			if codeOf(got) != check.agents[role] {
				t.Errorf("%s agent %s = %s, want %s", check.name, role, codeOf(got), check.agents[role])
			}
			if check.agents[role] == CodeForbidden && check.message != "" && (got == nil || got.Message != check.message) {
				t.Errorf("%s agent %s message %v", check.name, role, got)
			}
		}
	}
}
