package domain

import (
	"slices"
	"strings"
)

// JoinChange adds a requirement to a version that has already passed the requirement gate.
// JoinNew keeps it out of that version: the backlog, or a version that has not passed the gate.
const (
	JoinChange = "change"
	JoinNew    = "new"
)

// RegisterScope is the choice made when registering a requirement.
// GatePassed is the target version's requirement gate. Pool asks for the backlog.
type RegisterScope struct {
	GatePassed bool
	Choice     string
	Reason     string
	Manager    bool
	Agent      bool
	Pool       bool
}

// RegisterPlace is where the requirement goes. Append marks it as added after the gate.
// Note is the sentence returned to an agent that was sent to the backlog.
type RegisterPlace struct {
	ToPool bool
	Append bool
	Reason string
	Note   string
}

// DecideRegister is 模块设计 §5. A version that has not passed the requirement gate
// keeps the old behavior. After that gate, a person chooses a requirement change or a
// new requirement, with no default. An agent is placed in the backlog instead.
func DecideRegister(in RegisterScope) (RegisterPlace, *Violation) {
	if !in.GatePassed {
		return RegisterPlace{ToPool: in.Pool}, nil
	}
	if in.Agent {
		return RegisterPlace{ToPool: true, Note: "由项目经理决定是否加入本版本"}, nil
	}
	switch strings.TrimSpace(in.Choice) {
	case "":
		return RegisterPlace{}, &Violation{Code: CodeJoinRequired, Message: "choose a requirement change or a new requirement"}
	case JoinChange:
		if !in.Manager {
			return RegisterPlace{}, forbidden("only a project manager can add a requirement change")
		}
		reason := strings.TrimSpace(in.Reason)
		if reason == "" {
			return RegisterPlace{}, &Violation{Code: CodeReasonRequired, Message: "a requirement change needs a reason"}
		}
		if in.Pool {
			return RegisterPlace{}, &Violation{Code: CodeStatusNotAllowed, Message: "a requirement change joins this version"}
		}
		return RegisterPlace{Append: true, Reason: reason}, nil
	case JoinNew:
		if in.Pool {
			return RegisterPlace{ToPool: true}, nil
		}
		return RegisterPlace{}, &Violation{
			Code:    CodeStatusNotAllowed,
			Message: "a new requirement goes to the backlog or a version that has not passed the requirement gate",
		}
	default:
		return RegisterPlace{}, &Violation{Code: CodeStatusNotAllowed, Message: "join must be change or new"}
	}
}

// MoveScope is one move into or out of a version. FromPassed and ToPassed refer to
// the requirement gate. From the backlog, FromPassed is false.
type MoveScope struct {
	FromPassed bool
	ToPassed   bool
	Reason     string
	Manager    bool
	Agent      bool
}

// MoveEffect is the scope record a move writes. Append marks the requirement on the
// destination. RecordRemove and RecordAdd are plan adjustments on each side.
type MoveEffect struct {
	Append       bool
	RecordRemove bool
	RecordAdd    bool
	Reason       string
}

// DecideMove is 模块设计 §5 for a move. Leaving or joining a version that has passed
// the requirement gate needs a reason and a project manager. Anything else is unchanged.
func DecideMove(in MoveScope) (MoveEffect, *Violation) {
	if !in.FromPassed && !in.ToPassed {
		return MoveEffect{}, nil
	}
	if in.Agent || !in.Manager {
		return MoveEffect{}, forbidden("only a project manager can change the scope of a version that has passed the requirement gate")
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return MoveEffect{}, &Violation{
			Code:    CodeReasonRequired,
			Message: "moving a requirement into or out of a version that has passed the requirement gate needs a reason",
		}
	}
	return MoveEffect{
		Append: in.ToPassed, RecordRemove: in.FromPassed, RecordAdd: in.ToPassed, Reason: reason,
	}, nil
}

// StripListMarker removes one leading Markdown list marker: "- ", "* ", "+ ",
// "1. ", or "1) ". A dash in the middle of the line, or a marker without the
// trailing space, is left as written.
func StripListMarker(line string) string {
	if len(line) >= 2 {
		switch line[:2] {
		case "- ", "* ", "+ ":
			return strings.TrimSpace(line[2:])
		}
	}
	i := 0
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i > 0 && i+2 <= len(line) && (line[i] == '.' || line[i] == ')') && line[i+1] == ' ' {
		return strings.TrimSpace(line[i+2:])
	}
	return line
}

// AcceptanceLines splits a requirement's acceptance text into the lines a reviewer
// judges. Blank lines are not criteria, and one leading list marker is dropped.
func AcceptanceLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		// Trim the left only, so a line that is just "- " still has the marker's space.
		line = strings.TrimSpace(StripListMarker(strings.TrimLeft(line, " \t\r")))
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
	case "", "contract", "meeting", "chat", "email", "verbal", "other", "import", "internal", "customer", "testing", "wechat":
		return true
	default:
		return false
	}
}

// Business confirmation is personal and never advances a phase.
func CanConfirmRequirement(agent bool) *Violation {
	if agent {
		return &Violation{Code: CodeForbidden, Message: "only a person can confirm the business requirement"}
	}
	return nil
}

// RequirementActions keeps trash independent of closure so restore never reopens a closed item.
func RequirementActions(closed, deleted, canClose, canDelete bool) []string {
	actions := []string{}
	if deleted {
		if canDelete {
			actions = append(actions, "restore")
		}
		return actions
	}
	if canClose {
		if closed {
			actions = append(actions, "reopen")
		} else {
			actions = append(actions, "close")
		}
	}
	if canDelete {
		actions = append(actions, "delete")
	}
	return actions
}

// RestoreExemptions preserves prior exclusions without removing completed work from the gate totals.
func RestoreExemptions(previous []string, gates map[Phase]Status, statuses []Status) []string {
	exempt := slices.Clone(previous)
	for i, phase := range phases {
		if gates[phase] == StatusPassed && statuses[i] != StatusPassed && statuses[i] != StatusSkipped && !slices.Contains(exempt, string(phase)) {
			exempt = append(exempt, string(phase))
		}
	}
	return exempt
}

// CanArchiveRequirement protects outstanding work without changing any phase.
func CanArchiveRequirement(phases []Status, unfinished bool) *Violation {
	for _, status := range phases {
		if status == StatusPendingReview || status == StatusBlocked {
			unfinished = true
		}
	}
	if unfinished {
		return &Violation{Code: CodeRequirementBusy, Message: "finish or cancel outstanding tasks, resolve blockers and settle pending reviews first"}
	}
	return nil
}
