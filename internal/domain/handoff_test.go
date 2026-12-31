package domain

import (
	"slices"
	"testing"
)

func TestHandoffRoles(t *testing.T) {
	for _, tc := range []struct {
		role                     Role
		state, action            string
		agent, assigned, allowed bool
	}{
		{RoleProduct, "verified", "accept", false, true, true},
		{RoleProduct, "verified", "accept", true, true, false},
		{RoleProduct, "verified", "accept", false, false, false},
		{RoleTester, "pending", "start", false, true, true},
		{RoleTester, "pending", "start", false, false, false},
		{RoleTester, "pending", "start", true, true, true},
		{RoleTester, "pending", "start", true, false, false},
		{RoleManager, "testing", "pass", true, false, false},
		{RoleTester, "pending", "pass", false, true, false},
		{RoleTester, "testing", "return", false, true, true},
		{RoleDeveloper, "returned", "submit", false, true, true},
		{RoleBusiness, "pending", "assign", false, true, false},
		{RoleManager, "verified", "accept", true, true, false},
		{RoleManager, "verified", "accept", false, false, true},
	} {
		h := Handoff{Role: tc.role, Agent: tc.agent, State: tc.state, Testing: true, Product: tc.assigned, Developer: tc.assigned, Tester: tc.assigned}
		if slices.Contains(h.Actions(), tc.action) != tc.allowed {
			t.Errorf("%+v", tc)
		}
		h.Testing = false
		if tc.action != "assign" && slices.Contains(h.Actions(), tc.action) {
			t.Errorf("outside testing: %+v", tc)
		}
	}
}
