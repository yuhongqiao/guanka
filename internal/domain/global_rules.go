package domain

import "time"

// GlobalRole is a person's role in the whole company, not inside one project.
// The matrix is 模块设计 §3.
type GlobalRole string

const (
	GlobalAdmin   GlobalRole = "admin"
	GlobalManager GlobalRole = "manager"
	GlobalUser    GlobalRole = "user"
)

// GlobalAction is one company-wide operation.
type GlobalAction string

const (
	GlobalViewOrg         GlobalAction = "view_org"
	GlobalManageUsers     GlobalAction = "manage_users"
	GlobalManageDept      GlobalAction = "manage_departments"
	GlobalManageSettings  GlobalAction = "manage_settings"
	GlobalViewAllProjects GlobalAction = "view_all_projects"
	GlobalManageProject   GlobalAction = "manage_project"
	GlobalCreateProject   GlobalAction = "create_project"
	GlobalViewActivity    GlobalAction = "view_company_activity"
	GlobalViewReports     GlobalAction = "view_reports"
)

// AllGlobalRoles returns the three company roles.
func AllGlobalRoles() []GlobalRole {
	return []GlobalRole{GlobalAdmin, GlobalManager, GlobalUser}
}

// AllGlobalActions returns every company-wide operation.
func AllGlobalActions() []GlobalAction {
	return []GlobalAction{
		GlobalViewOrg,
		GlobalManageUsers,
		GlobalManageDept,
		GlobalManageSettings,
		GlobalViewAllProjects,
		GlobalManageProject,
		GlobalCreateProject,
		GlobalViewActivity,
		GlobalViewReports,
	}
}

// Valid reports whether r is a known company role.
func (r GlobalRole) Valid() bool {
	for _, known := range AllGlobalRoles() {
		if r == known {
			return true
		}
	}
	return false
}

// AllowGlobal decides one cell of the §3 table.
// everyoneMayCreate is the "允许所有人建项目" setting. It only changes GlobalCreateProject for a normal user.
func AllowGlobal(role GlobalRole, action GlobalAction, everyoneMayCreate bool) *Violation {
	if !role.Valid() {
		return forbidden("unknown global role")
	}
	switch action {
	case GlobalViewOrg, GlobalViewAllProjects, GlobalViewActivity, GlobalViewReports:
		if role == GlobalAdmin || role == GlobalManager {
			return nil
		}
		return forbidden("only a system administrator or a manager can do that")
	case GlobalManageUsers, GlobalManageDept, GlobalManageSettings, GlobalManageProject:
		if role == GlobalAdmin {
			return nil
		}
		return forbidden("only a system administrator can do that")
	case GlobalCreateProject:
		if role == GlobalAdmin || role == GlobalManager || (role == GlobalUser && everyoneMayCreate) {
			return nil
		}
		return forbidden("you cannot create a project")
	default:
		return forbidden("unknown action")
	}
}

// AllowsDuringPasswordChange reports the two calls that still work
// while the account must change its password: change the password, and log out.
func AllowsDuringPasswordChange(method, path string) bool {
	return method == "POST" && (path == "/api/me/password" || path == "/api/auth/logout")
}

// CanDisableSelf refuses a person disabling their own account.
func CanDisableSelf(self bool) *Violation {
	if self {
		return forbidden("you cannot disable your own account")
	}
	return nil
}

// CanChangeOwnRole refuses a system administrator removing that role from themselves.
func CanChangeOwnRole(self bool, next GlobalRole) *Violation {
	if self && next != GlobalAdmin {
		return forbidden("you cannot remove your own administrator access")
	}
	return nil
}

// KeepLastAdmin refuses a change that would leave no active system administrator.
// removing is true when this person is an active administrator now and would not be one after the change.
func KeepLastAdmin(activeAdmins int, removing bool) *Violation {
	if removing && activeAdmins <= 1 {
		return &Violation{
			Code:    CodeLastAdmin,
			Message: "the company needs at least one active system administrator",
		}
	}
	return nil
}

// CanDeleteDepartment refuses a delete while the department is still referenced.
func CanDeleteDepartment(users, children, projects bool) *Violation {
	if projects {
		return &Violation{Code: CodeDepartmentInUse, Message: "a project still uses this department"}
	}
	if users || children {
		return &Violation{
			Code:    CodeStatusNotAllowed,
			Message: "move the people and child departments first",
		}
	}
	return nil
}

// DepartmentDepthOK refuses a tree deeper than five levels. depth counts the department itself.
func DepartmentDepthOK(depth int) *Violation {
	if depth > 5 {
		return &Violation{Code: CodeStatusNotAllowed, Message: "a department can be at most 5 levels deep"}
	}
	return nil
}

const (
	loginFailures = 5
	loginWindow   = 15 * time.Minute
	loginLockFor  = 15 * time.Minute
)

// LoginLock is one account's recent failures. Window is the first failure in the
// current 15 minutes. Until is when a lock ends. A zero time means "not set".
type LoginLock struct {
	Failures int
	Window   time.Time
	Until    time.Time
}

// Locked reports whether a login at now must be refused.
func (l LoginLock) Locked(now time.Time) bool {
	return !l.Until.IsZero() && now.Before(l.Until)
}

// Fail records one wrong password. Five failures inside 15 minutes lock the account for 15 minutes.
// A failure while the account is already locked does not extend the lock.
func (l LoginLock) Fail(now time.Time) LoginLock {
	if l.Locked(now) {
		return l
	}
	if l.Window.IsZero() || now.Sub(l.Window) >= loginWindow {
		l.Failures = 0
		l.Window = now
		l.Until = time.Time{}
	}
	l.Failures++
	if l.Failures >= loginFailures {
		l.Until = now.Add(loginLockFor)
		l.Failures = 0
		l.Window = time.Time{}
	}
	return l
}

// Clear forgets failures after a successful login or an administrator unlock.
func (l LoginLock) Clear() LoginLock { return LoginLock{} }
