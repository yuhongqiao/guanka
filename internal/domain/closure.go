package domain

// Closure is a specific delegated action, never a phase or management permission.
type Closure string

const (
	CancelTask Closure = "cancel_task"
	CloseBug   Closure = "close_bug"
)

func (g MemberGrants) AllowClosure(role Role, op Closure) *Violation {
	if v := Allow(role, true, false, ActionWorkTask); v != nil {
		return v
	}
	if (op == CancelTask && g.CancelTasks) || (op == CloseBug && g.CloseBugs) {
		return nil
	}
	return forbidden("ask a project manager to enable this action under Project settings > AI agents > Permissions")
}

func (op Closure) CheckStatus(status string) *Violation {
	switch op {
	case CancelTask:
		return cancellable(TaskStatus(status))
	case CloseBug:
		return closable(BugStatus(status))
	default:
		return forbidden("unknown closure action")
	}
}
