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

// ActivityNote is the part of an activity detail the web uses to pick a phrase.
// Empty fields are left out. Count is set only when the row stored one.
type ActivityNote struct {
	FixedVersion string `json:"fixedVersion,omitempty"`
	Count        *int   `json:"count,omitempty"`
	Conclusion   string `json:"conclusion,omitempty"`
	Comment      string `json:"comment,omitempty"`
	Status       string `json:"status,omitempty"`
	Phase        string `json:"phase,omitempty"`
	Reason       string `json:"reason,omitempty"`
	// OK is set only when a sync failed, so the feed can say so. Success leaves it out.
	OK *bool `json:"ok,omitempty"`
}

func activityLabelNote(raw []byte) (string, *ActivityNote) {
	label := ""
	var detail map[string]any
	if json.Unmarshal(raw, &detail) != nil {
		return "", nil
	}
	if text, ok := detail["label"].(string); ok {
		label = text
	}
	return label, noteFromDetail(detail)
}

func noteFromDetail(detail map[string]any) *ActivityNote {
	if len(detail) == 0 {
		return nil
	}
	note := &ActivityNote{}
	set := false
	if n, ok := noteNumber(detail["count"]); ok {
		note.Count = &n
		set = true
	}
	if text, ok := detailString(detail, "conclusion"); ok {
		note.Conclusion = text
		set = true
	}
	if text, ok := detailString(detail, "comment"); ok {
		note.Comment = text
		set = true
	}
	if text, ok := detailString(detail, "status"); ok {
		note.Status = text
		set = true
	}
	if text, ok := detailString(detail, "phase"); ok {
		note.Phase = text
		set = true
	}
	if text, ok := detailString(detail, "fixedVersion"); ok {
		note.FixedVersion = text
		set = true
	}
	if text, ok := detailString(detail, "reason"); ok {
		note.Reason = text
		set = true
	}
	if flag, ok := detail["ok"].(bool); ok && !flag {
		note.OK = &flag
		set = true
	}
	if !set {
		return nil
	}
	return note
}

func detailString(detail map[string]any, key string) (string, bool) {
	text, ok := detail[key].(string)
	if !ok || text == "" {
		return "", false
	}
	return text, true
}

func noteNumber(value any) (int, bool) {
	switch n := value.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case json.Number:
		parsed, err := n.Int64()
		if err != nil {
			return 0, false
		}
		return int(parsed), true
	default:
		return 0, false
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
