package domain

// Roles and actions are the columns and rows of the permission matrix in
// docs/3_方案/总体方案.md §8. Allow is the only copy of that matrix.

// Role is a person's role on one project. An AI member has a role too, and Allow
// checks it on top of the agent column.
type Role string

const (
	RoleManager   Role = "manager"
	RoleDeveloper Role = "developer"
	RoleTester    Role = "tester"
	RoleProduct   Role = "product"
	RoleBusiness  Role = "business"
	RoleGuest     Role = "guest"
)

var roles = [...]Role{RoleManager, RoleDeveloper, RoleTester, RoleProduct, RoleBusiness, RoleGuest}

// AllRoles returns every project role.
func AllRoles() []Role {
	out := make([]Role, len(roles))
	copy(out, roles[:])
	return out
}

// Valid reports whether r is a known role.
func (r Role) Valid() bool {
	for _, known := range roles {
		if r == known {
			return true
		}
	}
	return false
}

// Action is one row of the permission matrix.
type Action string

const (
	ActionView          Action = "view" // 查看项目、需求、文档
	ActionRequirement   Action = "plan_requirement"
	ActionPlan          Action = "plan"           // 登记需求、拆任务
	ActionWorkTask      Action = "work_task"      // 认领、更新任务
	ActionSetPhase      Action = "set_phase"      // 把需求阶段改为进行中或阻塞
	ActionSkipOrForce   Action = "skip_or_force"  // 标不做、强制放行（理由由阶段规则另查）
	ActionRequestReview Action = "request_review" // 申请验收
	ActionApprove       Action = "approve"        // 验收通过或不通过
	ActionComment       Action = "comment"        // 评论
	ActionEditDoc       Action = "edit_doc"       // 编辑在线文档
	ActionReportBug     Action = "report_bug"     // 提缺陷
	ActionCloseBug      Action = "close_bug"      // 关闭缺陷
	ActionManage        Action = "manage"         // 管理成员、AI 令牌、仓库、验收人
)

var actions = [...]Action{
	ActionView,
	ActionRequirement,
	ActionPlan,
	ActionWorkTask,
	ActionSetPhase,
	ActionSkipOrForce,
	ActionRequestReview,
	ActionApprove,
	ActionComment,
	ActionEditDoc,
	ActionReportBug,
	ActionCloseBug,
	ActionManage,
}

// AllActions returns every action the matrix knows.
func AllActions() []Action {
	out := make([]Action, len(actions))
	copy(out, actions[:])
	return out
}

// Valid reports whether a is a known action.
func (a Action) Valid() bool {
	for _, known := range actions {
		if a == known {
			return true
		}
	}
	return false
}

// Allow decides one cell of the §8 matrix.
// approver is "是否该阶段验收人"; it only changes ActionApprove.
// An agent needs both the agent column and its role's column to allow the action,
// so a guest agent can only view and a business agent can view, comment, edit documents, and report bugs.
// An agent is never an approver, so its approver flag is ignored.
// A reason for skipping or forcing a phase is not a permission: phase rules check it.
func Allow(role Role, agent, approver bool, action Action) *Violation {
	if !action.Valid() {
		return forbidden("unknown action")
	}
	if !role.Valid() {
		return forbidden("unknown role")
	}
	if agent {
		if v := allowAgent(action); v != nil {
			return v
		}
		return allowHuman(role, false, action)
	}
	return allowHuman(role, approver, action)
}

func allowAgent(action Action) *Violation {
	switch action {
	case ActionView, ActionRequirement, ActionPlan, ActionWorkTask, ActionSetPhase, ActionRequestReview, ActionComment, ActionEditDoc, ActionReportBug:
		return nil
	case ActionApprove:
		return forbidden("agents cannot accept or reject a phase")
	case ActionSkipOrForce:
		return forbidden("agents cannot skip a phase or force it open")
	case ActionCloseBug:
		return forbidden("agents cannot close a bug")
	case ActionManage:
		return forbidden("agents cannot manage the project")
	default:
		return forbidden("unknown action")
	}
}

func allowHuman(role Role, approver bool, action Action) *Violation {
	switch action {
	case ActionView:
		return nil
	case ActionRequirement:
		if role == RoleProduct {
			return nil
		}
		fallthrough
	case ActionPlan, ActionWorkTask, ActionSetPhase, ActionRequestReview:
		if role == RoleManager || role == RoleDeveloper || role == RoleTester {
			return nil
		}
		return forbidden("this role cannot do that")
	case ActionSkipOrForce, ActionManage:
		if role != RoleManager {
			return forbidden("only a project manager can do that")
		}
		return nil
	case ActionComment:
		if role == RoleGuest {
			return forbidden("guests cannot comment")
		}
		return nil
	case ActionEditDoc:
		if role == RoleGuest {
			return forbidden("guests cannot edit a document")
		}
		return nil
	case ActionReportBug:
		if role == RoleGuest {
			return forbidden("guests cannot report a bug")
		}
		return nil
	case ActionCloseBug:
		if role == RoleManager || role == RoleTester {
			return nil
		}
		return forbidden("only a manager or a tester can close a bug")
	case ActionApprove:
		if role == RoleGuest {
			return forbidden("guests cannot review a phase")
		}
		if !approver {
			return &Violation{Code: CodeNotAnApprover, Message: "only an approver for this phase can accept or reject it"}
		}
		return nil
	default:
		return forbidden("unknown action")
	}
}

func forbidden(message string) *Violation {
	return &Violation{Code: CodeForbidden, Message: message}
}

// KeepLastManager refuses a change that would leave the project with no active
// human project manager. removing is true when this member is an active human
// manager now and would not be one after the change.
func KeepLastManager(activeHumanManagers int, removing bool) *Violation {
	if removing && activeHumanManagers <= 1 {
		return &Violation{
			Code:    CodeLastManager,
			Message: "the project needs at least one active human project manager",
		}
	}
	return nil
}

// ApproverAllowed reports whether a human member may be a phase approver.
// The member must be active and must not be a guest.
func ApproverAllowed(role Role, active bool) bool {
	return active && role.Valid() && role != RoleGuest
}
