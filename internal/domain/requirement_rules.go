package domain

import "strings"

// AcceptanceLines splits a requirement's acceptance text into the lines a reviewer
// judges. Blank lines are not criteria.
func AcceptanceLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// CanEditRequirementBody rejects edits to the body or the acceptance criteria
// after the requirement phase has passed. A supplement or a change is a new requirement.
func CanEditRequirementBody(requirementPhase Status) *Violation {
	if requirementPhase == StatusPassed {
		return &Violation{
			Code:    CodeStatusNotAllowed,
			Message: "the requirement phase has passed; register a supplement or a change",
		}
	}
	return nil
}

// CanLeaveTheBacklog rejects tasks, reviews and blockers on a requirement that
// is not in a version yet.
func CanLeaveTheBacklog(inVersion bool) *Violation {
	if inVersion {
		return nil
	}
	return &Violation{Code: CodeStatusNotAllowed, Message: "a requirement in the backlog is not in a version yet"}
}

// CanMoveRequirement decides whether a requirement may change version.
// toPool is a move back to the backlog. openTasks counts tasks that are not cancelled.
// A pending review on any phase blocks the move. A closed target is CodeVersionClosed.
func CanMoveRequirement(phases []Status, targetClosed, toPool bool, openTasks int) *Violation {
	for _, phase := range phases {
		if phase == StatusPendingReview {
			return &Violation{Code: CodeStatusNotAllowed, Message: "withdraw the waiting review before moving this requirement"}
		}
	}
	if targetClosed {
		return &Violation{Code: CodeVersionClosed, Message: "this version is closed"}
	}
	if toPool && openTasks > 0 {
		return &Violation{Code: CodeStatusNotAllowed, Message: "this requirement still has tasks and cannot return to the backlog"}
	}
	return nil
}

// RequirementRelation is how a new requirement points at an older one.
type RequirementRelation string

const (
	RelationNone       RequirementRelation = ""
	RelationSupplement RequirementRelation = "supplement"
	RelationChange     RequirementRelation = "change"
)

// ParseRequirementRelation accepts the stored values and nothing else.
func ParseRequirementRelation(value string) (RequirementRelation, bool) {
	switch RequirementRelation(value) {
	case RelationNone, RelationSupplement, RelationChange:
		return RequirementRelation(value), true
	default:
		return "", false
	}
}

// RequirementSource is where a requirement was raised. Empty means not filled in.
func RequirementSourceOK(value string) bool {
	switch value {
	case "", "contract", "meeting", "chat", "email", "verbal", "other", "import":
		return true
	default:
		return false
	}
}
