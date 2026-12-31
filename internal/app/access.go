package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// membership is the caller's place on one project. A missing or disabled
// member is ErrNotFound, so the project looks like it does not exist.
// A system administrator or a manager who is not a member still enters:
// Oversight is set, and can allows only what 模块设计 §3 lists.
type membership struct {
	Project      storedb.Project
	Member       storedb.Member
	HumanName    string
	Role         domain.Role
	Agent        bool
	AgentOwnerID *uuid.UUID
	AgentGrants  domain.MemberGrants
	Global       domain.GlobalRole
	Oversight    bool
}

// enterWrite serializes delegated actions with changes to the agent's grants.
func (s *Service) enterWrite(ctx context.Context, q *storedb.Queries, actor Actor, project string) (membership, error) {
	if actor.Kind == KindAgent {
		return s.lockIntake(ctx, q, actor, project)
	}
	return s.enter(ctx, q, actor, project)
}

// A narrow delegation never confers ActionManage or a different project role.
func (m membership) manageOrDelegated(granted bool) error {
	if !m.Agent {
		return m.can(domain.ActionManage, false)
	}
	if v := domain.AllowDelegation(m.Role, granted); v != nil {
		return v
	}
	return m.can(domain.ActionWorkTask, false)
}

func (m membership) can(action domain.Action, approver bool) error {
	if err := m.permit(action, approver); err != nil {
		return err
	}
	// Reads stay available. Every other action is a write, and a paused or closed
	// project refuses it. Changing status (back to active, or from paused to
	// closed) uses permit instead, then CanSetProjectStatus.
	if action != domain.ActionView {
		if err := domain.ProjectAcceptsWrite(m.Project.Status); err != nil {
			return err
		}
	}
	return nil
}

// shown drops write actions when the project is paused or closed.
// download and reveal stay: they read a file or a secret the caller may already see.
func (m membership) shown(actions []string) []string {
	if domain.ProjectAcceptsWrite(m.Project.Status) == nil {
		return actions
	}
	out := []string{}
	for _, action := range actions {
		if action == "download" || action == "reveal" {
			out = append(out, action)
		}
	}
	return out
}

func (m membership) permit(action domain.Action, approver bool) error {
	if m.Member.ID != uuid.Nil {
		if err := domain.Allow(m.Role, m.Agent, approver, action); err == nil {
			return nil
		} else if m.Global != domain.GlobalAdmin {
			return err
		}
	}
	if m.Global == domain.GlobalAdmin && (action == domain.ActionView || action == domain.ActionManage) {
		return nil
	}
	if m.Global == domain.GlobalManager && action == domain.ActionView {
		return nil
	}
	if m.Member.ID == uuid.Nil {
		return forbid("this account is not a member of the project")
	}
	return domain.Allow(m.Role, m.Agent, approver, action)
}

func (s *Service) enter(ctx context.Context, q *storedb.Queries, actor Actor, code string) (membership, error) {
	project, err := q.GetProjectByCode(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return membership{}, ErrNotFound
	}
	if err != nil {
		return membership{}, err
	}
	var global domain.GlobalRole
	var humanName string
	if actor.Kind == KindHuman {
		user, err := q.GetUser(ctx, actor.UserID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return membership{}, ErrNotFound
			}
			return membership{}, err
		}
		if user.Status == "active" {
			global = domain.GlobalRole(user.GlobalRole)
			humanName = user.Name
		}
	}
	var member storedb.Member
	var grants domain.MemberGrants
	var agentOwnerID *uuid.UUID
	switch actor.Kind {
	case KindHuman:
		id := actor.UserID
		member, err = q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: project.ID, UserID: &id})
	case KindAgent:
		var row storedb.ListActiveAgentMembersRow
		row, err = activeAgentMember(ctx, q, project.ID, actor.AgentID)
		member = row.Member
		if row.OwnerID == actor.OwnerID {
			agentOwnerID = &row.OwnerID
			grants = liveGrants(row)
		}
	default:
		return membership{}, ErrNotFound
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if global == domain.GlobalAdmin || global == domain.GlobalManager {
			return membership{Project: project, Global: global, Oversight: true}, nil
		}
		return membership{}, ErrNotFound
	}
	if err != nil {
		return membership{}, err
	}
	return membership{
		Project: project, Member: member, HumanName: humanName, Role: domain.Role(member.Role),
		Agent: actor.Kind == KindAgent, AgentOwnerID: agentOwnerID, Global: global, AgentGrants: grants,
	}, nil
}

// Use the same grantor, owner and membership checks for MCP and the settings list.
func activeAgentMember(ctx context.Context, q *storedb.Queries, projectID, agentID uuid.UUID) (storedb.ListActiveAgentMembersRow, error) {
	rows, err := q.ListActiveAgentMembers(ctx, storedb.ListActiveAgentMembersParams{ProjectID: projectID, AgentID: &agentID})
	if err != nil {
		return storedb.ListActiveAgentMembersRow{}, err
	}
	if len(rows) == 0 {
		return storedb.ListActiveAgentMembersRow{}, pgx.ErrNoRows
	}
	return rows[0], nil
}

func liveGrants(row storedb.ListActiveAgentMembersRow) domain.MemberGrants {
	return domain.MemberGrants{
		CreateUsers: row.CreateUsers, AddMembers: row.CanAddMembers,
		EditRoles: row.CanEditRoles, RemoveMembers: row.CanRemoveMembers,
		CancelTasks: row.CanCancelTasks, CloseBugs: row.CanCloseBugs, ImportBugs: row.CanImportBugs,
		EditProject:        row.CanEditProject,
		ManageVersions:     row.CanManageVersions,
		ManageSprints:      row.CanManageSprints,
		EditEnvironments:   row.CanEditEnvironments,
		AddDecisions:       row.CanAddDecisions,
		CreateBaselines:    row.CanCreateBaselines,
		ManageMilestones:   row.CanManageMilestones,
		WithdrawReviews:    row.CanWithdrawReviews,
		CloseRequirements:  row.CanCloseRequirements,
		DeleteRequirements: row.CanDeleteRequirements,
		DeleteBugs:         row.CanDeleteBugs,
		DeleteBugModules:   row.CanDeleteBugModules,
		DeleteAttachments:  row.CanDeleteAttachments,
		DeletePlanLines:    row.CanDeletePlanLines,
		DeleteMilestones:   row.CanDeleteMilestones,
		EditDepartments:    row.CanEditDepartments,
		DeleteDepartments:  row.CanDeleteDepartments,
		DisableUsers:       row.CanDisableUsers,
		EditUsers:          row.CanEditUsers,
	}
}
