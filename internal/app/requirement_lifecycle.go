package app

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// RequirementLifecycleChange applies to the exact revision the caller inspected.
type RequirementLifecycleChange struct {
	Action     string `json:"action" enum:"close,reopen,delete,restore"`
	RowVersion int    `json:"rowVersion" minimum:"1" maximum:"1000000000"`
	Confirm    bool   `json:"confirm,omitempty" doc:"Explicit confirmation required to move to trash."`
	Reason     string `json:"reason,omitempty" maxLength:"500" doc:"Required for changes to approved version scope."`
}

func (m membership) requirementTrashAccess() error {
	if m.Agent {
		if v := domain.AllowDelegation(m.Role, m.AgentGrants.DeleteRequirements); v != nil {
			return v
		}
		return nil
	}
	return m.permit(domain.ActionManage, false)
}

func requirementActions(m membership, item Requirement) []string {
	return domain.RequirementActions(item.ClosedAt != "", item.DeletedAt != "",
		m.manageOrDelegated(m.AgentGrants.CloseRequirements) == nil,
		m.manageOrDelegated(m.AgentGrants.DeleteRequirements) == nil)
}

// ChangeRequirementLifecycle archives or restores a requirement without rewriting its work history.
func (s *Service) ChangeRequirementLifecycle(ctx context.Context, actor Actor, project, code string, in RequirementLifecycleChange) error {
	if err := cleanRowVersion(in.RowVersion); err != nil {
		return err
	}
	if in.Action == "delete" && !in.Confirm {
		return invalid("body.confirm", "confirm the requirement before deleting")
	}
	reason, err := cleanPlanReason(in.Reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		grant := m.AgentGrants.CloseRequirements
		switch in.Action {
		case "delete", "restore":
			grant = m.AgentGrants.DeleteRequirements
		case "close", "reopen":
		default:
			return invalid("body.action", "unknown requirement action")
		}
		if err = m.manageOrDelegated(grant); err != nil {
			return err
		}
		ref, err := q.RequirementForLifecycle(ctx, storedb.RequirementForLifecycleParams{ProjectID: m.Project.ID, Code: trim(code)})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		// Review and version operations also lock the version before its requirements.
		var version storedb.Version
		if ref.VersionID != nil {
			version, err = q.LockVersion(ctx, storedb.LockVersionParams{ID: *ref.VersionID, ProjectID: m.Project.ID})
			if err != nil {
				return err
			}
		}
		row, err := q.LockRequirement(ctx, storedb.LockRequirementParams{ID: ref.ID, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		if int(row.RowVersion) != in.RowVersion || !sameID(row.VersionID, ref.VersionID) ||
			!slices.Contains(requirementActions(m, requirementSummary(row)), in.Action) {
			return ErrConflict
		}

		next := storedb.SetRequirementLifecycleParams{ID: row.ID, ClosedAt: row.ClosedAt, DeletedAt: row.DeletedAt, ArchivedAfterGate: row.ArchivedAfterGate}
		now := s.Now()
		var action string
		switch in.Action {
		case "close":
			next.ClosedAt = &now
			action = "requirement.closed"
		case "reopen":
			next.ClosedAt = nil
			action = "requirement.reopened"
		case "delete":
			next.DeletedAt = &now
			action = "requirement.deleted"
		case "restore":
			next.DeletedAt = nil
			action = "requirement.restored"
		}
		wasOpen := row.ClosedAt == nil && row.DeletedAt == nil
		open := next.ClosedAt == nil && next.DeletedAt == nil
		if wasOpen {
			phases, err := q.ListRequirementPhases(ctx, row.ID)
			if err != nil {
				return err
			}
			unfinished, err := q.HasUnfinishedRequirementTasks(ctx, &row.ID)
			if err != nil {
				return err
			}
			if v := domain.CanArchiveRequirement(orderedStatuses(phases), unfinished); v != nil {
				return v
			}
		}
		if row.VersionID != nil && wasOpen != open {
			if v := domain.ClosedVersion(version.Status == "closed"); v != nil {
				return v
			}
			snap, err := s.gateSnap(ctx, q, *row.VersionID)
			if err != nil {
				return err
			}
			// Archiving the last requirement empties the gate. Its return is still a scope change.
			next.ArchivedAfterGate = !open && snap.passed(domain.PhaseRequirement)
			if row.ArchivedAfterGate || snap.passed(domain.PhaseRequirement) {
				if err := s.changeArchivedScope(ctx, q, actor, m, row, open, reason, snap); err != nil {
					return err
				}
			}
		}
		if err := q.SetRequirementLifecycle(ctx, next); err != nil {
			return err
		}
		s.refreshDesk(q, row.DeveloperID, row.TesterID, row.ProductID)
		if (next.DeletedAt == nil) != (row.DeletedAt == nil) {
			if err := s.refreshTarget(ctx, q, m.Project.ID, "requirements/"+row.Code); err != nil {
				return err
			}
		}
		return s.record(ctx, q, actor, ActivityInput{ProjectID: &m.Project.ID, Action: action, ObjectType: "requirement", ObjectID: &row.ID, Label: row.Code, Detail: map[string]any{"reason": reason}})
	})
}

// Keep the original version link for recovery, but treat changes to active scope like a move.
func (s *Service) changeArchivedScope(ctx context.Context, q *storedb.Queries, actor Actor, m membership, row storedb.Requirement, open bool, reason string, snap gateSnap) error {
	effect, v := domain.DecideMove(domain.MoveScope{FromPassed: !open, ToPassed: open, Manager: m.Role == domain.RoleManager, Agent: m.Agent, Reason: reason})
	if v != nil {
		return v
	}
	note := scopeNote{versionID: *row.VersionID, reqs: []uuid.UUID{row.ID}, codes: []string{row.Code}, archive: true}
	if effect.Append {
		note.action, note.to = "add", row.VersionID
		phases, err := q.ListRequirementPhases(ctx, row.ID)
		if err != nil {
			return err
		}
		exempt := domain.RestoreExemptions(row.ExemptPhases, snap.status, orderedStatuses(phases))
		if len(exempt) > len(row.ExemptPhases) {
			if _, err := s.markAppend(ctx, q, row.ID, reason, exempt, s.Now()); err != nil {
				return err
			}
		}
	} else {
		note.action, note.from = "remove", row.VersionID
	}
	return s.writeScope(ctx, q, actor, m.Project.ID, reason, note)
}
