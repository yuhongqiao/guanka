package domain

// MemberGrants delegates individual project actions. It never grants ActionManage.
type MemberGrants struct {
	CreateUsers        bool `json:"createUsers"`
	AddMembers         bool `json:"addMembers"`
	EditRoles          bool `json:"editRoles"`
	RemoveMembers      bool `json:"removeMembers"`
	CancelTasks        bool `json:"cancelTasks"`
	CloseBugs          bool `json:"closeBugs"`
	ImportBugs         bool `json:"importBugs"`
	EditProject        bool `json:"editProject"`
	ManageVersions     bool `json:"manageVersions"`
	ManageSprints      bool `json:"manageSprints"`
	EditEnvironments   bool `json:"editEnvironments"`
	AddDecisions       bool `json:"addDecisions"`
	CreateBaselines    bool `json:"createBaselines"`
	ManageMilestones   bool `json:"manageMilestones"`
	WithdrawReviews    bool `json:"withdrawReviews"`
	CloseRequirements  bool `json:"closeRequirements"`
	DeleteRequirements bool `json:"deleteRequirements"`
	DeleteBugs         bool `json:"deleteBugs"`
	DeleteBugModules   bool `json:"deleteBugModules"`
	DeleteAttachments  bool `json:"deleteAttachments"`
	DeletePlanLines    bool `json:"deletePlanLines"`
	DeleteMilestones   bool `json:"deleteMilestones"`
	EditDepartments    bool `json:"editDepartments"`
	DeleteDepartments  bool `json:"deleteDepartments"`
	EditUsers          bool `json:"editUsers"`
	DisableUsers       bool `json:"disableUsers"`
}

// AllowImport separates creating ordinary accounts from adding project members.
func (g MemberGrants) AllowImport(mode string) *Violation {
	switch mode {
	case "create":
		if g.CreateUsers {
			return nil
		}
	case "add", "onboard":
		if g.AddMembers {
			return nil
		}
	}
	return forbidden("ask the administrator for account creation or the project manager for member access")
}

// MemberChange requires a human decision for removal and either side of a manager role change.
func (g MemberGrants) MemberChange(current, next Role, disable, protected bool) (bool, *Violation) {
	if protected || (disable && !g.RemoveMembers) || (!disable && !g.EditRoles) {
		return false, forbidden("this member change is not delegated")
	}
	return disable || current == RoleManager || next == RoleManager, nil
}

// AllowDelegation keeps all delegated operations within active working roles.
func AllowDelegation(role Role, granted bool) *Violation {
	if !granted {
		return forbidden("this operation needs a separate agent grant")
	}
	return Allow(role, true, false, ActionWorkTask)
}

// Delegated user operations must not affect privileged accounts or another project.
func CanManageMemberAccount(global GlobalRole, role Role, protected, exclusive bool) *Violation {
	if protected || !exclusive || global != GlobalUser || !role.Valid() || role == RoleManager {
		return forbidden("only ordinary accounts exclusive to this project can be managed")
	}
	return nil
}
