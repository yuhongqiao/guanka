package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// GrantPatch separates administrator and project manager decisions. Omitted fields are preserved.
type GrantPatch struct {
	CreateUsers        *bool `json:"createUsers,omitempty"`
	AddMembers         *bool `json:"addMembers,omitempty"`
	EditRoles          *bool `json:"editRoles,omitempty"`
	RemoveMembers      *bool `json:"removeMembers,omitempty"`
	CancelTasks        *bool `json:"cancelTasks,omitempty"`
	CloseBugs          *bool `json:"closeBugs,omitempty"`
	ImportBugs         *bool `json:"importBugs,omitempty"`
	EditProject        *bool `json:"editProject,omitempty"`
	ManageVersions     *bool `json:"manageVersions,omitempty"`
	ManageSprints      *bool `json:"manageSprints,omitempty"`
	EditEnvironments   *bool `json:"editEnvironments,omitempty"`
	AddDecisions       *bool `json:"addDecisions,omitempty"`
	CreateBaselines    *bool `json:"createBaselines,omitempty"`
	ManageMilestones   *bool `json:"manageMilestones,omitempty"`
	WithdrawReviews    *bool `json:"withdrawReviews,omitempty"`
	CloseRequirements  *bool `json:"closeRequirements,omitempty"`
	DeleteRequirements *bool `json:"deleteRequirements,omitempty"`
	DeleteBugs         *bool `json:"deleteBugs,omitempty"`
	DeleteBugModules   *bool `json:"deleteBugModules,omitempty"`
	DeleteAttachments  *bool `json:"deleteAttachments,omitempty"`
	DeletePlanLines    *bool `json:"deletePlanLines,omitempty"`
	DeleteMilestones   *bool `json:"deleteMilestones,omitempty"`
	EditDepartments    *bool `json:"editDepartments,omitempty"`
	DeleteDepartments  *bool `json:"deleteDepartments,omitempty"`
	EditUsers          *bool `json:"editUsers,omitempty"`
	DisableUsers       *bool `json:"disableUsers,omitempty"`
}

// lockIntake serializes writes against project status, membership and grant changes.
func (s *Service) lockIntake(ctx context.Context, q *storedb.Queries, actor Actor, project string) (membership, error) {
	p, err := q.GetProjectByCode(ctx, project)
	if err != nil {
		return membership{}, err
	}
	if _, err = q.LockProject(ctx, p.ID); err != nil {
		return membership{}, err
	}
	m, err := s.enter(ctx, q, actor, project)
	if err != nil {
		return m, err
	}
	if err := domain.ProjectAcceptsWrite(m.Project.Status); err != nil {
		return m, err
	}
	return m, nil
}

// SetAgentGrants can only be called by the human granting the capability.
func (s *Service) SetAgentGrants(ctx context.Context, actor Actor, project string, id uuid.UUID, in GrantPatch) (domain.MemberGrants, error) {
	var out domain.MemberGrants
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.lockIntake(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err = m.can(domain.ActionManage, false); err != nil {
			return err
		}
		projectGrant := in.AddMembers != nil || in.EditRoles != nil || in.RemoveMembers != nil ||
			in.CancelTasks != nil || in.CloseBugs != nil || in.ImportBugs != nil ||
			in.EditProject != nil || in.ManageVersions != nil || in.ManageSprints != nil ||
			in.EditEnvironments != nil || in.AddDecisions != nil || in.CreateBaselines != nil ||
			in.CloseRequirements != nil || in.DeleteRequirements != nil ||
			in.ManageMilestones != nil || in.WithdrawReviews != nil || in.DeleteBugs != nil ||
			in.DeleteBugModules != nil || in.DeleteAttachments != nil || in.DeletePlanLines != nil ||
			in.DeleteMilestones != nil
		adminGrant := in.CreateUsers != nil || in.EditDepartments != nil || in.DeleteDepartments != nil || in.EditUsers != nil || in.DisableUsers != nil
		if !projectGrant && !adminGrant {
			return invalid("body", "choose a permission")
		}
		if projectGrant && m.Role != domain.RoleManager {
			return forbid("only a project manager can delegate project access")
		}
		if adminGrant && m.Global != domain.GlobalAdmin {
			return forbid("only an administrator can delegate organization access")
		}
		a, err := q.GetAgentInProject(ctx, storedb.GetAgentInProjectParams{ID: id, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		if !a.Enabled {
			return statusNot("this agent is revoked")
		}
		grantor := func(change *bool, current *uuid.UUID) *uuid.UUID {
			if change == nil {
				return current
			}
			if *change {
				return &actor.UserID
			}
			return nil
		}
		params := storedb.SaveAgentGrantsParams{
			ID: id, ProjectID: m.Project.ID,
			AccountGrantorID:            grantor(in.CreateUsers, a.AccountGrantorID),
			AddGrantorID:                grantor(in.AddMembers, a.AddGrantorID),
			RoleGrantorID:               grantor(in.EditRoles, a.RoleGrantorID),
			RemoveGrantorID:             grantor(in.RemoveMembers, a.RemoveGrantorID),
			CancelGrantorID:             grantor(in.CancelTasks, a.CancelGrantorID),
			CloseGrantorID:              grantor(in.CloseBugs, a.CloseGrantorID),
			ImportBugGrantorID:          grantor(in.ImportBugs, a.ImportBugGrantorID),
			EditProjectGrantorID:        grantor(in.EditProject, a.EditProjectGrantorID),
			ManageVersionsGrantorID:     grantor(in.ManageVersions, a.ManageVersionsGrantorID),
			ManageSprintsGrantorID:      grantor(in.ManageSprints, a.ManageSprintsGrantorID),
			EditEnvironmentsGrantorID:   grantor(in.EditEnvironments, a.EditEnvironmentsGrantorID),
			AddDecisionsGrantorID:       grantor(in.AddDecisions, a.AddDecisionsGrantorID),
			CreateBaselinesGrantorID:    grantor(in.CreateBaselines, a.CreateBaselinesGrantorID),
			ManageMilestonesGrantorID:   grantor(in.ManageMilestones, a.ManageMilestonesGrantorID),
			WithdrawReviewsGrantorID:    grantor(in.WithdrawReviews, a.WithdrawReviewsGrantorID),
			CloseRequirementsGrantorID:  grantor(in.CloseRequirements, a.CloseRequirementsGrantorID),
			DeleteRequirementsGrantorID: grantor(in.DeleteRequirements, a.DeleteRequirementsGrantorID),
			DeleteBugsGrantorID:         grantor(in.DeleteBugs, a.DeleteBugsGrantorID),
			DeleteBugModulesGrantorID:   grantor(in.DeleteBugModules, a.DeleteBugModulesGrantorID),
			DeleteAttachmentsGrantorID:  grantor(in.DeleteAttachments, a.DeleteAttachmentsGrantorID),
			DeletePlanLinesGrantorID:    grantor(in.DeletePlanLines, a.DeletePlanLinesGrantorID),
			DeleteMilestonesGrantorID:   grantor(in.DeleteMilestones, a.DeleteMilestonesGrantorID),
			EditDepartmentsGrantorID:    grantor(in.EditDepartments, a.EditDepartmentsGrantorID),
			DeleteDepartmentsGrantorID:  grantor(in.DeleteDepartments, a.DeleteDepartmentsGrantorID),
			EditUsersGrantorID:          grantor(in.EditUsers, a.EditUsersGrantorID),
			DisableUsersGrantorID:       grantor(in.DisableUsers, a.DisableUsersGrantorID),
		}
		if err = q.SaveAgentGrants(ctx, params); err != nil {
			return err
		}
		for op, change := range map[domain.Closure]*bool{domain.CancelTask: in.CancelTasks, domain.CloseBug: in.CloseBugs} {
			if change != nil {
				if err = q.ClearClosurePreview(ctx, storedb.ClearClosurePreviewParams{AgentID: id, Operation: string(op)}); err != nil {
					return err
				}
			}
		}
		if in.ImportBugs != nil || in.CloseBugs != nil {
			if err = q.ClearBugImportPreviews(ctx, id); err != nil {
				return err
			}
		}
		out = domain.MemberGrants{
			CreateUsers: params.AccountGrantorID != nil, AddMembers: params.AddGrantorID != nil,
			EditRoles: params.RoleGrantorID != nil, RemoveMembers: params.RemoveGrantorID != nil,
			CancelTasks: params.CancelGrantorID != nil, CloseBugs: params.CloseGrantorID != nil, ImportBugs: params.ImportBugGrantorID != nil,
			EditProject:        params.EditProjectGrantorID != nil,
			ManageVersions:     params.ManageVersionsGrantorID != nil,
			ManageSprints:      params.ManageSprintsGrantorID != nil,
			EditEnvironments:   params.EditEnvironmentsGrantorID != nil,
			AddDecisions:       params.AddDecisionsGrantorID != nil,
			CreateBaselines:    params.CreateBaselinesGrantorID != nil,
			ManageMilestones:   params.ManageMilestonesGrantorID != nil,
			WithdrawReviews:    params.WithdrawReviewsGrantorID != nil,
			CloseRequirements:  params.CloseRequirementsGrantorID != nil,
			DeleteRequirements: params.DeleteRequirementsGrantorID != nil,
			DeleteBugs:         params.DeleteBugsGrantorID != nil,
			DeleteBugModules:   params.DeleteBugModulesGrantorID != nil,
			DeleteAttachments:  params.DeleteAttachmentsGrantorID != nil,
			DeletePlanLines:    params.DeletePlanLinesGrantorID != nil,
			DeleteMilestones:   params.DeleteMilestonesGrantorID != nil,
			EditDepartments:    params.EditDepartmentsGrantorID != nil,
			DeleteDepartments:  params.DeleteDepartmentsGrantorID != nil,
			EditUsers:          params.EditUsersGrantorID != nil,
			DisableUsers:       params.DisableUsersGrantorID != nil,
		}
		return s.record(ctx, q, actor, ActivityInput{ProjectID: &m.Project.ID, Action: "agent.grants_changed", ObjectType: "agent", ObjectID: &id, Label: a.Name, Detail: map[string]any{"grants": out}})
	})
	return out, err
}

// AgentPermissions reports live delegations, not merely the configured switches.
func (s *Service) AgentPermissions(ctx context.Context, actor Actor, project string) (domain.MemberGrants, error) {
	var out domain.MemberGrants
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		out = m.effectiveGrants()
		return nil
	})
	return out, err
}

func (m membership) effectiveGrants() domain.MemberGrants {
	if m.Agent && m.can(domain.ActionWorkTask, false) == nil {
		return m.AgentGrants
	}
	return domain.MemberGrants{}
}

func (m membership) intakeGrants() (domain.MemberGrants, error) {
	if !m.Agent {
		return domain.MemberGrants{CreateUsers: m.Global == domain.GlobalAdmin, AddMembers: m.Role == domain.RoleManager}, nil
	}
	if err := m.permit(domain.ActionWorkTask, false); err != nil {
		return domain.MemberGrants{}, err
	}
	return m.AgentGrants, nil
}

// MemberChange is either committed immediately or awaits a person's decision.
type MemberChange struct {
	Status    string     `json:"status"`
	RequestID *uuid.UUID `json:"requestId,omitempty"`
	Settings  string     `json:"settings,omitempty"`
}

func changeTarget(ctx context.Context, q *storedb.Queries, actor Actor, m membership, id uuid.UUID, role string, disable bool) (storedb.Member, bool, error) {
	grants, err := m.intakeGrants()
	if err != nil {
		return storedb.Member{}, false, err
	}
	if !m.Agent || (disable && !grants.RemoveMembers) || (!disable && !grants.EditRoles) {
		return storedb.Member{}, false, forbid("not delegated")
	}
	row, err := q.LockMember(ctx, storedb.LockMemberParams{ProjectID: m.Project.ID, ID: id})
	if err != nil {
		return row, false, err
	}
	protected := row.UserID == nil || *row.UserID == actor.OwnerID || row.Status != "active"
	pending, v := grants.MemberChange(domain.Role(row.Role), domain.Role(role), disable, protected)
	if v != nil {
		return row, false, v
	}
	return row, pending, nil
}

// ChangeMemberByAgent does not expose general project management or a way to confirm a request.
func (s *Service) ChangeMemberByAgent(ctx context.Context, actor Actor, project string, id uuid.UUID, role string, disable bool) (MemberChange, error) {
	if !disable && !domain.Role(role).Valid() {
		return MemberChange{}, invalid("role", "unknown project role")
	}
	var out MemberChange
	err := s.tx(ctx, map[string]string{"member_change_pending": "memberId"}, func(q *storedb.Queries) error {
		m, err := s.lockIntake(ctx, q, actor, project)
		if err != nil {
			return err
		}
		row, pending, err := changeTarget(ctx, q, actor, m, id, role, disable)
		if err != nil {
			return err
		}
		if !disable && role == row.Role {
			out.Status = "unchanged"
			return nil
		}
		if !pending {
			out.Status = "updated"
			return s.applyMemberChange(ctx, q, actor, m.Project.ID, row, role, row.Status, &Member{})
		}
		if disable {
			role = row.Role
		}
		rid, err := q.RequestMemberChange(ctx, storedb.RequestMemberChangeParams{ProjectID: m.Project.ID, AgentID: actor.AgentID, MemberID: id, MemberVersion: row.UpdatedAt, Role: role, Disable: disable})
		if err != nil {
			return err
		}
		out = MemberChange{Status: "pending_human_confirmation", RequestID: &rid, Settings: "/projects/" + project + "/settings?tab=members"}
		return s.record(ctx, q, actor, ActivityInput{ProjectID: &m.Project.ID, Action: "member.change_requested", ObjectType: "member", ObjectID: &id, Label: role, Detail: map[string]any{"disable": disable, "requestId": rid}})
	})
	return out, err
}

// DecideMemberChange binds confirmation to the recorded target, role and original agent.
func (s *Service) DecideMemberChange(ctx context.Context, actor Actor, project string, id uuid.UUID, approve bool) (MemberChange, error) {
	var out MemberChange
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.lockIntake(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if m.Agent || m.Role != domain.RoleManager {
			return forbid("a human project manager must decide")
		}
		out.Status = "rejected"
		if approve {
			out.Status = "approved"
		}
		r, err := q.DecideMemberRequest(ctx, storedb.DecideMemberRequestParams{ID: id, ProjectID: m.Project.ID, Status: out.Status})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if approve {
			agent, err := q.GetAgentInProject(ctx, storedb.GetAgentInProjectParams{ID: r.AgentID, ProjectID: m.Project.ID})
			if err != nil {
				return err
			}
			by := Agent(r.AgentID, agent.OwnerID, SourceMCP)
			am, err := s.enter(ctx, q, by, project)
			if err != nil {
				return err
			}
			row, _, err := changeTarget(ctx, q, by, am, r.MemberID, r.Role, r.Disable)
			if err != nil {
				return err
			}
			if !row.UpdatedAt.Equal(r.MemberVersion) {
				return ErrConflict
			}
			status := "active"
			if r.Disable {
				status = "disabled"
			}
			if err = s.applyMemberChange(ctx, q, actor, m.Project.ID, row, r.Role, status, &Member{}); err != nil {
				return err
			}
		}
		return s.record(ctx, q, actor, ActivityInput{ProjectID: &m.Project.ID, Action: "member.change_decided", ObjectType: "member", ObjectID: &r.MemberID, Label: out.Status, Detail: map[string]any{"requestId": id, "agentId": r.AgentID}})
	})
	return out, err
}
