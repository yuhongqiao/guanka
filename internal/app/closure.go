package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

type ClosureTarget struct {
	Ref        string `json:"ref"`
	RowVersion int    `json:"rowVersion"`
}

type ClosureRow struct {
	ClosureTarget
	ID      uuid.UUID `json:"id"`
	Title   string    `json:"title"`
	Status  string    `json:"status"`
	Problem string    `json:"problem,omitempty"`
}

type ClosureBatch struct {
	Items     []ClosureRow `json:"items"`
	Reason    string       `json:"reason"`
	Count     int          `json:"count"`
	Committed bool         `json:"committed"`
	PreviewID *uuid.UUID   `json:"previewId,omitempty"`
	ExpiresAt *time.Time   `json:"expiresAt,omitempty"`
}

func (m membership) delegatedClosure(op domain.Closure, status string) bool {
	return m.Agent && m.AgentGrants.AllowClosure(m.Role, op) == nil && op.CheckStatus(status) == nil
}

// AgentClosure applies one explicit change. Bulk calls never enter this path.
func (s *Service) AgentClosure(ctx context.Context, actor Actor, project string, op domain.Closure, item ClosureTarget, reason string) (ClosureRow, error) {
	result, err := s.runClosure(ctx, actor, project, op, []ClosureTarget{item}, reason, nil, true)
	if err != nil {
		return ClosureRow{}, err
	}
	return result.Items[0], nil
}

// BatchClosure accepts a list for preview OR a confirmed, server-side preview.
func (s *Service) BatchClosure(ctx context.Context, actor Actor, project string, op domain.Closure, items []ClosureTarget, reason string, previewID *uuid.UUID, confirm bool) (ClosureBatch, error) {
	if confirm != (previewID != nil) || (confirm && (items != nil || reason != "")) {
		return ClosureBatch{}, invalid("previewId", "preview with items and reason, then send only previewId and confirm=true")
	}
	return s.runClosure(ctx, actor, project, op, items, reason, previewID, false)
}

func (s *Service) runClosure(ctx context.Context, actor Actor, project string, op domain.Closure, items []ClosureTarget, reason string, previewID *uuid.UUID, single bool) (ClosureBatch, error) {
	var out ClosureBatch
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.lockIntake(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if !m.Agent {
			return forbid("this action requires a project agent")
		}
		if v := m.AgentGrants.AllowClosure(m.Role, op); v != nil {
			return v
		}
		projectID := m.Project.ID
		if previewID != nil {
			// Consumed in the same transaction as the writes. Never trust a resubmitted plan.
			raw, err := q.TakeClosurePreview(ctx, storedb.TakeClosurePreviewParams{
				ID: *previewID, ProjectID: projectID, AgentID: actor.AgentID, Operation: string(op), AsOf: s.Now(),
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			if err = json.Unmarshal(raw, &out); err != nil {
				return err
			}
			for _, row := range out.Items {
				items = append(items, row.ClosureTarget)
			}
			reason = out.Reason
		}
		reason = trim(reason)
		if reason == "" {
			return &domain.Violation{Code: domain.CodeReasonRequired, Message: "provide a cancellation reason or verification evidence"}
		}
		if utf8.RuneCountInString(reason) > 1000 {
			return invalid("reason", "use at most 1000 characters")
		}
		rows, err := closureRows(ctx, q, projectID, op, items)
		if err != nil {
			return err
		}
		for i, row := range rows {
			if previewID != nil && row != out.Items[i] {
				return ErrConflict
			}
			if single && row.Problem != "" {
				if row.RowVersion != items[i].RowVersion {
					return ErrConflict
				}
				return op.CheckStatus(row.Status)
			}
		}
		out = ClosureBatch{Reason: reason, Items: rows, Count: len(rows)}
		if !single && previewID == nil {
			for _, row := range rows {
				if row.Problem != "" {
					return q.ClearClosurePreview(ctx, storedb.ClearClosurePreviewParams{AgentID: actor.AgentID, Operation: string(op)})
				}
			}
			raw, err := json.Marshal(out)
			if err != nil {
				return err
			}
			expires := s.Now().Add(10 * time.Minute)
			id, err := q.SaveClosurePreview(ctx, storedb.SaveClosurePreviewParams{
				ProjectID: projectID, AgentID: actor.AgentID, Operation: string(op), Plan: raw, ExpiresAt: expires,
			})
			out.PreviewID, out.ExpiresAt = &id, &expires
			return err
		}
		for i := range rows {
			row := &rows[i]
			switch op {
			case domain.CancelTask:
				updated, err := s.cancelLoaded(ctx, q, actor, projectID, row.ID, int32(row.RowVersion), row.Ref, reason)
				if err != nil {
					return err
				}
				row.Status, row.RowVersion = updated.Status, int(updated.Version)
			case domain.CloseBug:
				updated, err := s.closeLoaded(ctx, q, actor, projectID, row.ID, int32(row.RowVersion), bugLabel(row.Ref, row.Title), reason)
				if err != nil {
					return err
				}
				row.Status, row.RowVersion = updated.Status, int(updated.Version)
			}
		}
		out.Committed = true
		return nil
	})
	if err != nil {
		return ClosureBatch{}, err
	}
	return out, nil
}

func closureRows(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, op domain.Closure, items []ClosureTarget) ([]ClosureRow, error) {
	if len(items) < 1 || len(items) > 100 {
		return nil, invalid("items", "choose 1 to 100 items")
	}
	refs := make([]string, len(items))
	for i, item := range items {
		if err := cleanRowVersion(item.RowVersion); err != nil {
			return nil, err
		}
		ref := trim(item.Ref)
		if ref == "" {
			return nil, invalid("items", "each item needs a reference")
		}
		if op == domain.CloseBug {
			ref = strings.ToUpper(ref)
		} else if id, err := uuid.Parse(ref); err == nil {
			ref = id.String()
		}
		refs[i] = ref
	}
	targets, err := q.GetClosureTargets(ctx, storedb.GetClosureTargetsParams{ProjectID: projectID, Operation: string(op), Refs: refs})
	if err != nil {
		return nil, err
	}
	byRef := make(map[string]storedb.GetClosureTargetsRow, len(targets))
	for _, target := range targets {
		if _, ok := byRef[target.Ref]; ok {
			return nil, invalid("items", "ambiguous task reference; use task IDs")
		}
		byRef[target.Ref] = target
		if op == domain.CancelTask {
			byRef[target.ID.String()] = target
		}
	}
	rows := make([]ClosureRow, len(items))
	seen := make(map[uuid.UUID]bool, len(items))
	for i, ref := range refs {
		target, ok := byRef[ref]
		if !ok {
			return nil, ErrNotFound
		}
		if seen[target.ID] {
			return nil, invalid("items", "duplicate target: "+target.Ref)
		}
		seen[target.ID] = true
		row := ClosureRow{ClosureTarget: ClosureTarget{Ref: target.Ref, RowVersion: int(target.Version)}, ID: target.ID, Title: target.Title, Status: target.Status}
		if row.RowVersion != items[i].RowVersion {
			row.Problem = "CONFLICT: refresh the row version"
		} else if v := op.CheckStatus(row.Status); v != nil {
			row.Problem = string(v.Code) + ": " + v.Message
		}
		rows[i] = row
	}
	return rows, nil
}
