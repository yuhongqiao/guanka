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
	Project   storedb.Project
	Member    storedb.Member
	Role      domain.Role
	Agent     bool
	Global    domain.GlobalRole
	Oversight bool
}

// managePlan is a management action on the plan: deleting a line, undoing a
// reached milestone, or deleting a milestone. A system administrator may do it
// even when they are not a member, the same way as the other manage actions.
// An agent is refused first, so the message stays "only a person can …".
func (m membership) managePlan(what string) error {
	if m.Agent {
		return &domain.Violation{Code: domain.CodeForbidden, Message: "only a person can " + what}
	}
	return m.can(domain.ActionManage, false)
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
		}
	}
	var member storedb.Member
	switch actor.Kind {
	case KindHuman:
		id := actor.UserID
		member, err = q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: project.ID, UserID: &id})
	case KindAgent:
		id := actor.AgentID
		member, err = q.GetActiveAgentMember(ctx, storedb.GetActiveAgentMemberParams{ProjectID: project.ID, AgentID: &id})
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
		Project: project, Member: member, Role: domain.Role(member.Role),
		Agent: actor.Kind == KindAgent, Global: global,
	}, nil
}
