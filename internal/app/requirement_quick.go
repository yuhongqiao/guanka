package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// QuickPhaseInput names the next step, never an arbitrary status or a review result.
type QuickPhaseInput struct {
	Team          TeamInput `json:"team,omitempty"`
	Note          string    `json:"note,omitempty" maxLength:"500"`
	Environment   string    `json:"environment,omitempty" maxLength:"100"`
	Target        string    `json:"target" enum:"development,testing"`
	Version       string    `json:"version" minLength:"1"`
	RowVersion    int       `json:"rowVersion" minimum:"1" maximum:"1000000000"`
	PhaseVersions []int     `json:"phaseVersions" minItems:"6" maxItems:"6" doc:"Phase row versions in the order returned on the requirement."`
	Reason        string    `json:"reason" minLength:"1" maxLength:"500"`
}

// QuickRequirementPhase plans a backlog item and advances it in a single transaction.
// This narrow human action does not grant general skip or force-open permission.
func (s *Service) QuickRequirementPhase(ctx context.Context, actor Actor, project, code string, in QuickPhaseInput) (Requirement, error) {
	in.Reason, in.Version = trim(in.Reason), trim(in.Version)
	if in.Reason == "" || in.Version == "" || len(in.PhaseVersions) != len(domain.AllPhases()) {
		return Requirement{}, invalid("body", "provide a reason, version and phase revisions")
	}
	var out Requirement
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.lockIntake(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if m.Agent {
			return forbid("quick iteration requires a person")
		}
		if err := m.can(domain.ActionSetPhase, false); err != nil {
			return err
		}
		v, err := s.resolveVersion(ctx, q, m.Project.ID, in.Version)
		if err != nil {
			return err
		}
		v, err = q.LockVersion(ctx, storedb.LockVersionParams{ProjectID: m.Project.ID, ID: v.ID})
		if err != nil {
			return err
		}
		if problem := domain.ClosedVersion(v.Status == "closed"); problem != nil {
			return problem
		}
		row, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: code})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if int(row.RowVersion) != in.RowVersion || row.VersionID != nil && *row.VersionID != v.ID {
			return ErrConflict
		}
		items := []Requirement{requirementSummary(row)}
		if err := fillRequirementPhases(ctx, q, m, items); err != nil {
			return err
		}
		item := items[0]
		for i, p := range item.Phases {
			if p.RowVersion != in.PhaseVersions[i] {
				return ErrConflict
			}
		}
		if item.QuickBlocked != "" || item.QuickTarget == "" || item.QuickTarget != in.Target {
			return &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: "this requirement is not ready for that quick step"}
		}
		if row.VersionID == nil {
			snap, err := s.gateSnap(ctx, q, v.ID)
			if err != nil {
				return err
			}
			effect, problem := domain.DecideMove(domain.MoveScope{ToPassed: snap.passed(domain.PhaseRequirement), Manager: m.Role == domain.RoleManager, Reason: in.Reason})
			if problem != nil {
				return problem
			}
			row, err = s.applyMove(ctx, q, actor, m, row, &v, "", effect, snap)
			if err != nil {
				return err
			}
			if effect.RecordAdd {
				if err := s.writeScope(ctx, q, actor, m.Project.ID, effect.Reason, scopeNote{
					versionID: v.ID, action: "add", to: &v.ID, fromKind: "pool", reqs: []uuid.UUID{row.ID}, codes: []string{row.Code},
				}); err != nil {
					return err
				}
			}
		}
		for _, p := range item.Phases {
			if p.Status == string(domain.StatusPassed) || p.Status == string(domain.StatusSkipped) {
				continue
			}
			locked, err := q.LockRequirementPhase(ctx, storedb.LockRequirementPhaseParams{RequirementID: row.ID, Phase: p.Phase})
			if err != nil {
				return err
			}
			if int(locked.Version) != p.RowVersion {
				return ErrConflict
			}
			if p.Phase == in.Target {
				if p.Status == string(domain.StatusNotStarted) {
					if err := s.startOpenPhase(ctx, q, actor, m.Project.ID, row, domain.Phase(p.Phase), m.Role == domain.RoleManager, m.Agent, map[string]any{"reason": in.Reason}); err != nil {
						return err
					}
				}
				break
			}
			if err := s.applyPhaseSkip(ctx, q, actor, row, locked, in.Reason); err != nil {
				return err
			}
		}
		if in.Target == "testing" && (in.Team != (TeamInput{}) || row.TesterID != nil || in.Note != "" || in.Environment != "") {
			row, err = s.saveHandoff(ctx, q, actor, row, HandoffInput{Action: "submit", Team: in.Team, Note: in.Note, Environment: &in.Environment})
			if err != nil {
				return err
			}
		}
		out, err = s.requirementByRow(ctx, q, m, row)
		return err
	})
	return out, err
}
