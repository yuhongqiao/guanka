package app

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// membership is the caller's place on one project. A missing or disabled
// member is ErrNotFound, so the project looks like it does not exist.
type membership struct {
	Project storedb.Project
	Member  storedb.Member
	Role    domain.Role
	Agent   bool
}

func (m membership) can(action domain.Action, approver bool) error {
	if v := domain.Allow(m.Role, m.Agent, approver, action); v != nil {
		return v
	}
	return nil
}

func (s *Service) enter(ctx context.Context, q *storedb.Queries, actor Actor, code string) (membership, error) {
	project, err := q.GetProjectByCode(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return membership{}, ErrNotFound
	}
	if err != nil {
		return membership{}, err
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
		return membership{}, ErrNotFound
	}
	if err != nil {
		return membership{}, err
	}
	return membership{Project: project, Member: member, Role: domain.Role(member.Role), Agent: actor.Kind == KindAgent}, nil
}
