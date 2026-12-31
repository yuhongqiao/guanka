package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

func (s *Service) ConfirmBug(ctx context.Context, actor Actor, project, code string, version int) (Bug, error) {
	return s.withBug(ctx, actor, project, code, func(q *storedb.Queries, m membership, row storedb.Bug) (Bug, error) {
		if err := m.can(domain.ActionWorkTask, false); err != nil {
			return Bug{}, err
		}
		if err := cleanRowVersion(version); err != nil {
			return Bug{}, err
		}
		if row.Version != int32(version) {
			return Bug{}, ErrConflict
		}
		if v := domain.CanConfirmBug(m.Role, domain.BugStatus(row.Status), row.ConfirmedAt != nil); v != nil {
			return Bug{}, v
		}
		user, agent, err := actorIDs(actor)
		if err != nil {
			return Bug{}, err
		}
		updated, err := q.ConfirmBug(ctx, storedb.ConfirmBugParams{ID: row.ID, ProjectID: row.ProjectID, Version: row.Version, ConfirmedBy: user, ConfirmerAgentID: agent})
		if errors.Is(err, pgx.ErrNoRows) {
			return Bug{}, s.staleBug(ctx, q, row.ProjectID, row.ID)
		}
		if err != nil {
			return Bug{}, err
		}
		if err := s.record(ctx, q, actor, ActivityInput{ProjectID: &row.ProjectID, Action: "bug.confirmed", ObjectType: "bug", ObjectID: &row.ID, Label: bugLabel(row.Code, row.Title)}); err != nil {
			return Bug{}, err
		}
		return bugDetail(ctx, q, m, updated)
	})
}

// CloseBugs is the human verification path. MCP needs an authorized preview instead.
func (s *Service) CloseBugs(ctx context.Context, actor Actor, project string, items []BugChange) (Page[Bug], error) {
	return s.batchBugs(ctx, actor, project, items, func(q *storedb.Queries, m membership, row storedb.Bug, item BugChange) (storedb.Bug, error) {
		return s.closeHuman(ctx, q, actor, m, row, item.RowVersion)
	})
}

func (s *Service) ReactivateBugs(ctx context.Context, actor Actor, project string, items []BugChange, reason string) (Page[Bug], error) {
	return s.batchBugs(ctx, actor, project, items, func(q *storedb.Queries, m membership, row storedb.Bug, item BugChange) (storedb.Bug, error) {
		return s.reactivateLoaded(ctx, q, actor, m, row, reason, item.RowVersion)
	})
}

// UpdateBugs leaves omitted fields untouched. An explicit empty module clears it.
func (s *Service) UpdateBugs(ctx context.Context, actor Actor, project string, items []BugChange, module *string, priority *int) (Page[Bug], error) {
	if module == nil && priority == nil {
		return Page[Bug]{}, invalid("body.priority", "choose a module or priority")
	}
	if priority != nil && (*priority < 1 || *priority > 4) {
		return Page[Bug]{}, invalid("body.priority", "must be from 1 to 4")
	}
	var id *uuid.UUID
	if module != nil && *module != "" {
		parsed, err := uuid.Parse(*module)
		if err != nil {
			return Page[Bug]{}, invalid("body.moduleId", "unknown module")
		}
		id = &parsed
	}
	return s.batchBugs(ctx, actor, project, items, func(q *storedb.Queries, m membership, row storedb.Bug, item BugChange) (storedb.Bug, error) {
		if err := m.can(domain.ActionReportBug, false); err != nil {
			return row, err
		}
		if v := domain.CanEditBug(domain.BugStatus(row.Status)); v != nil {
			return row, v
		}
		if row.Version != int32(item.RowVersion) {
			return row, ErrConflict
		}
		draft := bugDraft{title: row.Title, steps: row.Steps, severity: row.Severity, priority: row.Priority, kind: row.Kind, due: row.DueOn,
			refs: bugRefs{moduleID: row.ModuleID, versionID: row.FoundVersionID, requirementID: row.RequirementID, taskID: row.TaskID}}
		if module != nil {
			draft.refs.moduleID = id
		}
		if priority != nil {
			draft.priority = int32(*priority)
		}
		return s.saveBug(ctx, q, actor, m, row, draft)
	})
}

// CopyBug starts a new, unassigned issue without inheriting resolution or discussion.
func (s *Service) CopyBug(ctx context.Context, actor Actor, project string, source BugChange, title string) (Bug, error) {
	return s.ReportBug(ctx, actor, project, BugInput{Title: title, copyOf: &source})
}

// ConvertBug creates one linked backlog item; it never closes or re-parents a defect.
func (s *Service) ConvertBug(ctx context.Context, actor Actor, project string, source BugChange, title string) (Requirement, error) {
	name, err := cleanBugTitle(title)
	if err != nil {
		return Requirement{}, err
	}
	return s.RegisterRequirement(ctx, actor, project, RequirementInput{Pool: true, Name: name, fromBug: &source})
}

func sourceBug(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, source BugChange) (storedb.Bug, error) {
	if err := cleanRowVersion(source.RowVersion); err != nil {
		return storedb.Bug{}, err
	}
	row, err := q.LockBugForTrash(ctx, storedb.LockBugForTrashParams{ProjectID: projectID, Code: trim(source.Code)})
	if errors.Is(err, pgx.ErrNoRows) || row.DeletedAt != nil {
		return row, ErrNotFound
	}
	if err != nil {
		return row, err
	}
	if row.Version != int32(source.RowVersion) {
		return row, ErrConflict
	}
	return row, nil
}

// File blobs are content-addressed. Copy just the live references in the same transaction.
func copyBugFiles(ctx context.Context, q *storedb.Queries, actor Actor, source storedb.Bug, kind string, target uuid.UUID) error {
	id, err := uploaderID(actor)
	if err != nil {
		return err
	}
	return q.CopyBugAttachments(ctx, storedb.CopyBugAttachmentsParams{ProjectID: source.ProjectID, BugID: source.ID, TargetType: kind, TargetID: target, UploaderID: id})
}

func (s *Service) linkBugRequirement(ctx context.Context, q *storedb.Queries, actor Actor, source storedb.Bug, req storedb.Requirement) error {
	n, err := q.LinkConvertedRequirement(ctx, storedb.LinkConvertedRequirementParams{ID: source.ID, ProjectID: source.ProjectID, Version: source.Version, RequirementID: req.ID})
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	if err := copyBugFiles(ctx, q, actor, source, "requirement", req.ID); err != nil {
		return err
	}
	return s.record(ctx, q, actor, ActivityInput{ProjectID: &source.ProjectID, Action: "bug.converted", ObjectType: "bug", ObjectID: &source.ID, Label: bugLabel(source.Code, source.Title), Detail: map[string]any{"requirement": req.Code}})
}
