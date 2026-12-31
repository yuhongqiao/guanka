package mcp

import (
	"context"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

type confirmation struct {
	Confirm bool `json:"confirm" jsonschema:"Set true only after checking the exact target and impact with the user"`
}

func (in confirmation) check() error {
	if !in.Confirm {
		return &app.ValidationError{Fields: []app.FieldError{{Location: "confirm", Message: "confirm the exact target first"}}}
	}
	return nil
}

type deleteIn struct {
	idIn
	confirmation
}

func deleted(err error) (any, error) { return map[string]bool{"deleted": err == nil}, err }

func registerPermissionTools(s *sdkmcp.Server) {
	projectRead(s, "get_agent_permissions", "Read this token's effective grants. Ordinary role actions such as creating or renaming a bug module need no grant. A grant never bypasses project or record rules.", (*app.Service).AgentPermissions)
	projectTool(s, "rename_bug_module", "Rename an existing project module using the id and rowVersion from list_bug_modules.", func(ctx context.Context, w caller, in struct {
		idIn
		Name       string `json:"name"`
		RowVersion int    `json:"rowVersion"`
	}) (any, error) {
		return w.svc.SaveBugModule(ctx, w.actor, w.project, &in.ID, in.Name, in.RowVersion)
	})
	projectTool(s, "delete_bug_module", "Requires deleteBugModules. Delete an unused module. Any linked requirement or bug, including in trash, prevents deletion.", func(ctx context.Context, w caller, in struct {
		deleteIn
		RowVersion int `json:"rowVersion"`
	}) (any, error) {
		if err := in.check(); err != nil {
			return nil, err
		}
		return deleted(w.svc.DeleteBugModule(ctx, w.actor, w.project, in.ID, in.RowVersion))
	})
	projectTool(s, "delete_bug", "Requires deleteBugs. Move a bug to trash without erasing its history.", func(ctx context.Context, w caller, in struct {
		bugEditIn
		confirmation
	}) (any, error) {
		if err := in.check(); err != nil {
			return nil, err
		}
		return deleted(w.svc.SetBugDeleted(ctx, w.actor, w.project, in.Bug, in.RowVersion, true))
	})
	projectTool(s, "restore_bug", "Requires deleteBugs. Restore using the current rowVersion from list_bugs with trash=true.", func(ctx context.Context, w caller, in bugEditIn) (any, error) {
		err := w.svc.SetBugDeleted(ctx, w.actor, w.project, in.Bug, in.RowVersion, false)
		return map[string]bool{"restored": err == nil}, err
	})
	projectTool(s, "delete_plan_line", "Requires deletePlanLines. Remove a line by UUID from get_plan; its tasks remain unsorted.", func(ctx context.Context, w caller, in deleteIn) (any, error) {
		if err := in.check(); err != nil {
			return nil, err
		}
		return deleted(w.svc.DeletePlanLine(ctx, w.actor, w.project, in.ID.String()))
	})
	projectTool(s, "delete_milestone", "Requires deleteMilestones. Remove a milestone and its links by UUID from get_plan. Tasks remain.", func(ctx context.Context, w caller, in deleteIn) (any, error) {
		if err := in.check(); err != nil {
			return nil, err
		}
		return deleted(w.svc.DeleteMilestone(ctx, w.actor, w.project, in.ID.String()))
	})
	projectTool(s, "create_department", "Requires administrator grant editDepartments. Create an organization department.", func(ctx context.Context, w caller, in struct {
		Name     string     `json:"name"`
		ParentID *uuid.UUID `json:"parentId,omitempty"`
	}) (any, error) {
		return w.svc.CreateDepartmentInProject(ctx, w.actor, w.project, app.DepartmentInput{Name: in.Name, ParentID: in.ParentID})
	})
	projectTool(s, "rename_department", "Requires administrator grant editDepartments. Rename only; preserve leader and hierarchy.", func(ctx context.Context, w caller, in struct {
		idIn
		Name string `json:"name"`
	}) (any, error) {
		return w.svc.UpdateDepartmentInProject(ctx, w.actor, w.project, in.ID, app.DepartmentInput{Name: in.Name})
	})
	projectTool(s, "delete_department", "Requires administrator grant deleteDepartments. Deletes an empty department with no linked project; verify its id and exact name with list_departments.", func(ctx context.Context, w caller, in struct {
		deleteIn
		Name string `json:"name"`
	}) (any, error) {
		if err := in.check(); err != nil {
			return nil, err
		}
		return deleted(w.svc.DeleteDepartmentInProject(ctx, w.actor, w.project, in.ID, in.Name))
	})
	projectTool(s, "update_user_profile", "Requires administrator grant editUsers. Edit name, job or department only for an ordinary, unprotected account exclusive to this project. Cannot change login, password, roles or status.", func(ctx context.Context, w caller, in struct {
		UserID       uuid.UUID  `json:"userId"`
		Login        string     `json:"login" jsonschema:"Exact username or email"`
		Name         *string    `json:"name,omitempty"`
		JobTitle     *string    `json:"jobTitle,omitempty"`
		DepartmentID *uuid.UUID `json:"departmentId,omitempty"`
	}) (any, error) {
		err := w.svc.EditUserByAgent(ctx, w.actor, w.project, in.UserID, in.Login, app.MemberProfilePatch{Name: in.Name, JobTitle: in.JobTitle, DepartmentID: in.DepartmentID})
		return map[string]bool{"updated": err == nil}, err
	})
	projectTool(s, "disable_user", "Requires administrator grant disableUsers. Disable system sign-in and end sessions. Only ordinary users exclusive to this project, never managers, approvers or owners. For project-only removal use remove_member.", func(ctx context.Context, w caller, in struct {
		confirmation
		UserID uuid.UUID `json:"userId" jsonschema:"User UUID, not membership id, from list_members"`
		Login  string    `json:"login" jsonschema:"Exact username or email"`
		Reason string    `json:"reason"`
	}) (any, error) {
		if err := in.check(); err != nil {
			return nil, err
		}
		err := w.svc.DisableUserByAgent(ctx, w.actor, w.project, in.UserID, in.Login, in.Reason)
		return map[string]bool{"disabled": err == nil}, err
	})
}
