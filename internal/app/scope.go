package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// gateSnap is one version's gate summary before a scope change is written.
type gateSnap struct {
	status map[domain.Phase]domain.Status
}

func (g gateSnap) passed(phase domain.Phase) bool {
	return g.status[phase] == domain.StatusPassed
}

func (g gateSnap) exempt() []string {
	out := make([]string, 0)
	for _, phase := range domain.AllPhases() {
		if g.passed(phase) {
			out = append(out, string(phase))
		}
	}
	return out
}

func (s *Service) gateSnap(ctx context.Context, q *storedb.Queries, versionID uuid.UUID) (gateSnap, error) {
	rows, err := q.ListRequirementPhasesForVersion(ctx, &versionID)
	if err != nil {
		return gateSnap{}, err
	}
	byPhase := map[domain.Phase][]domain.GateRow{}
	for _, row := range rows {
		phase := domain.Phase(row.Phase)
		byPhase[phase] = append(byPhase[phase], domain.GateRow{
			Status: domain.Status(row.Status),
			Count:  domain.CountsInGate(row.RequirementAppended, row.RequirementExemptPhases, phase),
		})
	}
	status := map[domain.Phase]domain.Status{}
	for _, phase := range domain.AllPhases() {
		got, _ := domain.SummarizeGate(byPhase[phase])
		status[phase] = got
	}
	return gateSnap{status: status}, nil
}

type scopeNote struct {
	archive   bool
	versionID uuid.UUID
	action    string
	from      *uuid.UUID
	to        *uuid.UUID
	fromKind  string
	reqs      []uuid.UUID
	codes     []string
}

func (s *Service) writeScope(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, reason string, note scopeNote) error {
	row, err := q.InsertScopePlanChange(ctx, storedb.InsertScopePlanChangeParams{
		ProjectID: projectID, VersionID: note.versionID, Reason: reason, ChangedBy: actor.UserID,
		ScopeAction: note.action, FromVersionID: note.from, ToVersionID: note.to, FromKind: note.fromKind, ArchiveChange: note.archive,
	})
	if err != nil {
		return err
	}
	for _, id := range note.reqs {
		if err := q.InsertPlanChangeRequirement(ctx, storedb.InsertPlanChangeRequirementParams{
			PlanChangeID: row.ID, RequirementID: id,
		}); err != nil {
			return err
		}
	}
	fromCode, err := s.versionCodeOf(ctx, q, note.from)
	if err != nil {
		return err
	}
	toCode, err := s.versionCodeOf(ctx, q, note.to)
	if err != nil {
		return err
	}
	if note.archive {
		if note.from == nil {
			fromCode = "归档"
		}
		if note.to == nil {
			toCode = "归档"
		}
	}
	verb := "加入"
	if note.action == "remove" {
		verb = "移出"
	}
	summary := "范围变更：" + verb + " " + strings.Join(note.codes, "、")
	if _, err := s.insertDecision(ctx, q, actor, projectID, summary, reason, fromCode+" → "+toCode); err != nil {
		return err
	}
	return nil
}

func (s *Service) flushScope(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, reason string, notes []scopeNote) error {
	for _, note := range notes {
		if len(note.reqs) == 0 {
			continue
		}
		if err := s.writeScope(ctx, q, actor, projectID, reason, note); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) versionCodeOf(ctx context.Context, q *storedb.Queries, id *uuid.UUID) (string, error) {
	if id == nil {
		return "待排期", nil
	}
	code, err := q.VersionCode(ctx, *id)
	if err != nil {
		return "", err
	}
	if code == "" {
		return "待排期", nil
	}
	return code, nil
}

func (s *Service) markAppend(ctx context.Context, q *storedb.Queries, id uuid.UUID, reason string, exempt []string, when time.Time) (storedb.Requirement, error) {
	if exempt == nil {
		exempt = []string{}
	}
	return q.SetRequirementAppend(ctx, storedb.SetRequirementAppendParams{
		ID: id, AppendReason: reason, AppendedAt: &when, ExemptPhases: exempt,
	})
}

// orderedStatuses returns the six phase statuses of one requirement.
func orderedStatuses(phases []storedb.RequirementPhase) []domain.Status {
	by := map[string]domain.Status{}
	for _, phase := range phases {
		by[phase.Phase] = domain.Status(phase.Status)
	}
	out := make([]domain.Status, 0, len(domain.AllPhases()))
	for _, phase := range domain.AllPhases() {
		status := by[string(phase)]
		if status == "" {
			status = domain.StatusNotStarted
		}
		out = append(out, status)
	}
	return out
}

// startOpenPhase starts a not-started phase inside the caller's transaction.
func (s *Service) startOpenPhase(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, row storedb.Requirement, phase domain.Phase, manager, agent bool, detail map[string]any) error {
	phases, err := q.ListRequirementPhases(ctx, row.ID)
	if err != nil {
		return err
	}
	_, gate, err := phaseGate(phases, phase)
	if err != nil {
		return err
	}
	locked, err := q.LockRequirementPhase(ctx, storedb.LockRequirementPhaseParams{RequirementID: row.ID, Phase: string(phase)})
	if err != nil {
		return err
	}
	if v := domain.CanStartPhase(domain.Status(locked.Status), gate, false, manager, agent, ""); v != nil {
		return v
	}
	kind, userID, agentID := actorCols(actor)
	if _, err := q.StartRequirementPhase(ctx, storedb.StartRequirementPhaseParams{
		ID: locked.ID, Version: locked.Version, EditorKind: kind, EditorUserID: userID, EditorAgentID: agentID,
	}); err != nil {
		return err
	}
	if detail == nil {
		detail = map[string]any{}
	}
	detail["phase"] = string(phase)
	return s.record(ctx, q, actor, ActivityInput{
		ProjectID: &projectID, Action: "phase.started", ObjectType: "requirement", ObjectID: &row.ID, Label: row.Code,
		Detail: detail,
	})
}

// StartNextPhases starts each requirement's current not-started phase.
// A requirement that cannot start is listed and the others still start.
func (s *Service) StartNextPhases(ctx context.Context, actor Actor, project string, codes []string) (StartNextResult, error) {
	if len(codes) == 0 {
		return StartNextResult{}, invalid("body.codes", "choose at least one requirement")
	}
	var out StartNextResult
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionSetPhase, false); err != nil {
			return err
		}
		started := make([]Requirement, 0)
		failed := make([]StartFailure, 0)
		for _, code := range codes {
			code = trim(code)
			item, fail, err := s.startNextOne(ctx, q, actor, m, code)
			if err != nil {
				return err
			}
			if fail.Error != "" {
				failed = append(failed, fail)
				continue
			}
			started = append(started, item)
		}
		out = StartNextResult{Started: started, Failed: failed}
		return nil
	})
	if out.Started == nil {
		out.Started = []Requirement{}
	}
	if out.Failed == nil {
		out.Failed = []StartFailure{}
	}
	return out, err
}

func (s *Service) startNextOne(ctx context.Context, q *storedb.Queries, actor Actor, m membership, code string) (Requirement, StartFailure, error) {
	got, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: code})
	if errors.Is(err, pgx.ErrNoRows) {
		return Requirement{}, StartFailure{Code: code, Error: "NOT_FOUND"}, nil
	}
	if err != nil {
		return Requirement{}, StartFailure{}, err
	}
	if v := domain.CanLeaveTheBacklog(got.VersionID != nil); v != nil {
		return Requirement{}, startFailure(code, v, ""), nil
	}
	if got.VersionID != nil {
		row, err := s.versionByID(ctx, q, m.Project.ID, *got.VersionID)
		if err != nil {
			return Requirement{}, StartFailure{}, err
		}
		if v := domain.ClosedVersion(row.Status == "closed"); v != nil {
			return Requirement{}, startFailure(code, v, ""), nil
		}
	}
	phases, err := q.ListRequirementPhases(ctx, got.ID)
	if err != nil {
		return Requirement{}, StartFailure{}, err
	}
	statuses := orderedStatuses(phases)
	phase, v := domain.NextPhaseToStart(statuses)
	if v != nil {
		status := ""
		if v.Code == domain.CodePhaseAlreadyStarted {
			if idx, ok := domain.CurrentIndex(statuses); ok {
				status = string(statuses[idx])
			}
		}
		return Requirement{}, startFailure(code, v, status), nil
	}
	if err := s.startOpenPhase(ctx, q, actor, m.Project.ID, got, phase, m.Role == domain.RoleManager, m.Agent, nil); err != nil {
		if rule, ok := err.(*domain.Violation); ok {
			return Requirement{}, startFailure(code, rule, ""), nil
		}
		return Requirement{}, StartFailure{}, err
	}
	fresh, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: code})
	if err != nil {
		return Requirement{}, StartFailure{}, err
	}
	item, err := s.requirementByRow(ctx, q, m, fresh)
	return item, StartFailure{}, err
}

func startFailure(code string, v *domain.Violation, status string) StartFailure {
	return StartFailure{Code: code, Error: string(v.Code), Status: status}
}
