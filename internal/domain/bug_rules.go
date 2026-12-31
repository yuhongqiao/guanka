package domain

import "strings"

// BugStatus is the state of one bug. The names match bug.status.
type BugStatus string

const (
	// BugActive is a bug that is still open.
	BugActive BugStatus = "active"
	// BugResolved is waiting for a person to verify it.
	BugResolved BugStatus = "resolved"
	// BugClosed has been verified.
	BugClosed BugStatus = "closed"
)

// CanReportBug is rule 1: every project member except a guest may report a bug,
// including an AI whose role is not guest.
func CanReportBug(role Role, agent bool) *Violation {
	return Allow(role, agent, false, ActionReportBug)
}

// CanTrashBug governs both deletion and restoration. Only a human manager
// or the original reporter with current reporting rights can do either.
func CanTrashBug(role Role, agent, reporter bool) *Violation {
	if agent || (!reporter && role != RoleManager) {
		return forbidden("only a manager or the reporter can move a bug to or from trash")
	}
	return CanReportBug(role, agent)
}

// CanConfirmBug records triage without making it a prerequisite for resolution.
func CanConfirmBug(role Role, status BugStatus, confirmed bool) *Violation {
	if role != RoleManager && role != RoleDeveloper {
		return forbidden("only a developer or manager can confirm a bug")
	}
	if status != BugActive || confirmed {
		return &Violation{Code: CodeStatusNotAllowed, Message: "choose an unconfirmed active bug"}
	}
	return nil
}

// CanEditBug allows changes to the text and links of an active bug.
func CanEditBug(status BugStatus) *Violation {
	if status != BugActive {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only an active bug can be edited"}
	}
	return nil
}

// CanAssignBug is rule 2: only an active bug can be assigned, and only to a member.
func CanAssignBug(status BugStatus, member bool) *Violation {
	if status != BugActive {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only an active bug can be assigned"}
	}
	if !member {
		return &Violation{Code: CodeForbidden, Message: "assign the bug to an active project member"}
	}
	return nil
}

// CanReleaseBug also allows production releases after QA has closed a fix.
func CanReleaseBug(role Role, agent bool, status BugStatus, resolution string) *Violation {
	if v := CanRecordDeployment(role, agent); v != nil {
		return v
	}
	if (status != BugResolved && status != BugClosed) || resolution != "fixed" {
		return &Violation{Code: CodeStatusNotAllowed, Message: "select only resolved or closed fixes"}
	}
	return nil
}

func knownResolution(resolution string) bool {
	switch resolution {
	case "fixed", "wontfix", "duplicate", "by_design", "not_repro", "deferred", "external":
		return true
	default:
		return false
	}
}

// CanResolveBug is rule 3. A duplicate must name another bug. Any other resolution
// must not. Business members and guests cannot resolve; an AI with a working role can.
func CanResolveBug(role Role, agent bool, status BugStatus, resolution string, namesDuplicate bool) *Violation {
	if v := Allow(role, agent, false, ActionWorkTask); v != nil {
		return v
	}
	if status != BugActive {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only an active bug can be resolved"}
	}
	resolution = strings.TrimSpace(resolution)
	if !knownResolution(resolution) {
		return &Violation{Code: CodeReasonRequired, Message: "choose a resolution"}
	}
	if resolution == "duplicate" && !namesDuplicate {
		return &Violation{Code: CodeReasonRequired, Message: "a duplicate needs the other bug"}
	}
	if resolution != "duplicate" && namesDuplicate {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a duplicate names another bug"}
	}
	return nil
}

func closable(status BugStatus) *Violation {
	if status != BugResolved {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a resolved bug can be closed"}
	}
	return nil
}

// CanCloseBug checks the human path. An AI needs a separate project grant.
func CanCloseBug(role Role, agent bool, status BugStatus, reporter bool) *Violation {
	if agent {
		return &Violation{Code: CodeForbidden, Message: "an AI cannot close a bug"}
	}
	if v := closable(status); v != nil {
		return v
	}
	if role == RoleManager || role == RoleTester {
		return nil
	}
	if reporter && role.Valid() && role != RoleGuest {
		return nil
	}
	return &Violation{Code: CodeForbidden, Message: "only a manager, a tester, or the reporter can close a bug"}
}

// CanReactivateBug is rule 5. The bug must be resolved or closed, and the reason
// must not be blank. Who may do it is the work-task permission, checked by the caller.
func CanReactivateBug(status BugStatus, reason string) *Violation {
	if status != BugResolved && status != BugClosed {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a resolved or closed bug can be activated again"}
	}
	if strings.TrimSpace(reason) == "" {
		return &Violation{Code: CodeReasonRequired, Message: "say why the bug is active again"}
	}
	return nil
}

// SevereBugsBlock is rule 6. Testing and release reviews list the open severity
// 1 and 2 bugs on the requirements they cover. Other phases are not blocked.
func SevereBugsBlock(phase Phase, codes []string) *Violation {
	if phase != PhaseTesting && phase != PhaseRelease {
		return nil
	}
	if len(codes) == 0 {
		return nil
	}
	return &Violation{Code: CodeOpenSevereBugs, Message: strings.Join(codes, ", ")}
}
