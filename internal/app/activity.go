package app

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/google/uuid"

	"guanka/internal/store/storedb"
)

// actionPattern is "object.verb" in lower snake case, such as phase.forced_open.
var actionPattern = regexp.MustCompile(`^[a-z]+(_[a-z]+)*\.[a-z]+(_[a-z]+)*$`)

// ActivityInput is one row written to the activity table. Label is the readable
// id shown in the list, such as REQ-012 or v1.0. Detail holds the change; it
// must not contain a body, a password, or a token. A nil Detail is stored as {}.
type ActivityInput struct {
	ProjectID  *uuid.UUID
	Action     string
	ObjectType string
	ObjectID   *uuid.UUID
	Label      string
	Detail     map[string]any
}

// record writes one activity row on the caller's transaction. It does not
// commit. A bad action or actor is returned before any insert.
func (s *Service) record(ctx context.Context, q *storedb.Queries, actor Actor, in ActivityInput) error {
	if !actionPattern.MatchString(in.Action) {
		return fmt.Errorf("activity action %q does not match object.verb", in.Action)
	}
	userID, agentID, err := actorIDs(actor)
	if err != nil {
		return err
	}
	raw, err := activityDetail(in)
	if err != nil {
		return err
	}
	_, err = q.InsertActivity(ctx, storedb.InsertActivityParams{
		ProjectID:    in.ProjectID,
		ActorKind:    string(actor.Kind),
		ActorUserID:  userID,
		ActorAgentID: agentID,
		Source:       string(actor.Source),
		Action:       in.Action,
		ObjectType:   in.ObjectType,
		ObjectID:     in.ObjectID,
		Detail:       raw,
	})
	return err
}

func actorIDs(actor Actor) (userID, agentID *uuid.UUID, err error) {
	switch actor.Kind {
	case KindHuman:
		if actor.UserID == uuid.Nil || actor.AgentID != uuid.Nil {
			return nil, nil, fmt.Errorf("a human actor needs a user id and no agent id")
		}
		id := actor.UserID
		return &id, nil, nil
	case KindAgent:
		if actor.AgentID == uuid.Nil || actor.UserID != uuid.Nil {
			return nil, nil, fmt.Errorf("an agent actor needs an agent id and no user id")
		}
		id := actor.AgentID
		return nil, &id, nil
	case KindSystem:
		if actor.UserID != uuid.Nil || actor.AgentID != uuid.Nil {
			return nil, nil, fmt.Errorf("a system actor has no user id and no agent id")
		}
		return nil, nil, nil
	default:
		return nil, nil, fmt.Errorf("unknown actor kind %q", actor.Kind)
	}
}

func activityDetail(in ActivityInput) ([]byte, error) {
	detail := map[string]any{}
	for k, v := range in.Detail {
		detail[k] = v
	}
	if in.Label != "" {
		detail["label"] = in.Label
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return nil, fmt.Errorf("activity detail: %w", err)
	}
	return raw, nil
}
