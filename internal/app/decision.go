package app

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// DecisionInput appends a decision. Decisions are not edited.
type DecisionInput struct {
	Summary string
	Reason  string
	Impact  string
}

// AddDecision appends a decision. Skipping a phase and forcing one open call insertDecision themselves.
func (s *Service) AddDecision(ctx context.Context, actor Actor, project string, in DecisionInput) (Decision, error) {
	in.Summary, in.Reason, in.Impact = trim(in.Summary), trim(in.Reason), trim(in.Impact)
	if in.Summary == "" {
		return Decision{}, invalid("body.summary", "enter a summary")
	}
	if in.Reason == "" {
		return Decision{}, invalid("body.reason", "enter a reason")
	}
	var out Decision
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.manageOrDelegated(m.AgentGrants.AddDecisions); err != nil {
			return err
		}
		if m.Agent {
			in.Summary = "[AI] " + in.Summary
		}
		row, err := s.insertOwnedDecision(ctx, q, actor, m.Project.ID, in.Summary, in.Reason, in.Impact)
		if err != nil {
			return err
		}
		out = row
		return nil
	})
	return out, err
}

// ListDecisions returns decisions, newest first.
func (s *Service) ListDecisions(ctx context.Context, actor Actor, project, query string, limit, offset int) (Page[Decision], error) {
	query = strings.TrimSpace(query)
	lim, off, err := page(limit, offset)
	if err != nil {
		return Page[Decision]{}, err
	}
	var out Page[Decision]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListDecisions(ctx, storedb.ListDecisionsParams{ProjectID: m.Project.ID, Query: query, Limit: lim, Offset: off})
		if err != nil {
			return err
		}
		total, err := q.CountDecisions(ctx, storedb.CountDecisionsParams{ProjectID: m.Project.ID, Query: query})
		if err != nil {
			return err
		}
		items := make([]Decision, 0, len(rows))
		for _, row := range rows {
			items = append(items, Decision{
				ID: row.ID, Summary: row.Summary, Reason: row.Reason, Impact: row.Impact,
				DecidedBy: row.DecidedByName, DecidedOn: row.DecidedOn.Format("2006-01-02"),
			})
		}
		out = Page[Decision]{Items: items, Total: int(total)}
		return nil
	})
	return out, err
}

func (s *Service) insertDecision(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, summary, reason, impact string) (Decision, error) {
	if actor.Kind != KindHuman {
		return Decision{}, forbid("a decision is recorded by a person")
	}
	return s.insertOwnedDecision(ctx, q, actor, projectID, summary, reason, impact)
}

// insertOwnedDecision records a decision for a person, or for the human who
// owns an agent. Milestone date changes use it so an AI can adjust a date.
// Gate decisions stay on insertDecision, which still refuses an agent.
func (s *Service) insertOwnedDecision(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, summary, reason, impact string) (Decision, error) {
	decidedBy := actor.UserID
	if actor.Kind != KindHuman {
		decidedBy = actor.OwnerID
	}
	if decidedBy == uuid.Nil {
		return Decision{}, forbid("a decision needs the person responsible")
	}
	row, err := q.InsertDecision(ctx, storedb.InsertDecisionParams{
		ProjectID: projectID, Summary: summary, Reason: reason, Impact: impact,
		DecidedBy: decidedBy, DecidedOn: s.Today(),
	})
	if err != nil {
		return Decision{}, err
	}
	user, err := q.GetUser(ctx, decidedBy)
	if err != nil {
		return Decision{}, err
	}
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &projectID, Action: "decision.added", ObjectType: "decision", ObjectID: &row.ID, Label: summary,
	}); err != nil {
		return Decision{}, err
	}
	return Decision{
		ID: row.ID, Summary: row.Summary, Reason: row.Reason, Impact: row.Impact,
		DecidedBy: user.Name, DecidedOn: row.DecidedOn.Format("2006-01-02"),
	}, nil
}
