package domain

// Handoff tracks responsibility inside the testing gate. It never votes on a phase.
type Handoff struct {
	Role                       Role
	Agent                      bool
	Testing                    bool
	State                      string
	Developer, Tester, Product bool
}

func TeamRole(slot string, role Role) bool {
	switch slot {
	case "productId":
		return role == RoleProduct || role == RoleManager
	case "developerId", "testerId":
		return role == RoleManager || role == RoleDeveloper || role == RoleTester
	}
	return false
}

func (h Handoff) Actions() []string {
	if Allow(h.Role, h.Agent, false, ActionRequirement) != nil {
		return nil
	}
	actions := []string{"assign"}
	if !h.Testing {
		return actions
	}
	manager := h.Role == RoleManager && !h.Agent
	switch h.State {
	case "", "returned":
		if TeamRole("developerId", h.Role) && (manager || h.Developer) {
			actions = append(actions, "submit")
		}
	case "pending", "retest", "testing":
		if TeamRole("testerId", h.Role) && (manager || h.Tester) {
			if h.State == "testing" {
				actions = append(actions, "pass", "return")
			} else {
				actions = append(actions, "start")
			}
		}
	case "verified":
		if !h.Agent && (manager || (h.Role == RoleProduct && h.Product)) {
			actions = append(actions, "accept", "return")
		}
	}
	return actions
}

func NextHandoff(state, action string) string {
	switch action {
	case "submit":
		if state == "returned" {
			return "retest"
		}
		return "pending"
	case "start":
		return "testing"
	case "pass":
		return "verified"
	case "return":
		return "returned"
	case "accept":
		return "accepted"
	default:
		return state
	}
}
