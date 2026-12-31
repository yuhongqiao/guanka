package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// VersionInput creates or updates a version. Dates maps a phase to YYYY-MM-DD.
// An empty date clears that phase. Status is "open" or "closed" when the caller is changing it.
// Reason is required when a date that already has a baseline changes.
type VersionInput struct {
	Code   string
	Scope  string
	Dates  map[string]string
	Status string
	Reason string
}

// CreateVersion adds a version and one plan row per phase.
// Dates given here are the baseline. They do not need a reason.
func (s *Service) CreateVersion(ctx context.Context, actor Actor, project string, in VersionInput) (Version, error) {
	in.Code = trim(in.Code)
	in.Scope = trim(in.Scope)
	reason, err := cleanPlanReason(in.Reason)
	if err != nil {
		return Version{}, err
	}
	if !versionCodePattern.MatchString(in.Code) {
		return Version{}, invalid("body.code", "version code must start with a letter or digit and stay within 32 characters")
	}
	edits, err := s.planEdits(in.Dates)
	if err != nil {
		return Version{}, err
	}
	current := make([]domain.PlanPhase, 0, len(domain.AllPhases()))
	for _, phase := range domain.AllPhases() {
		current = append(current, domain.PlanPhase{Phase: phase})
	}
	writes, violation := domain.ApplyPlanDates(current, edits, reason)
	if violation != nil {
		return Version{}, violation
	}
	var out Version
	err = s.tx(ctx, map[string]string{"version_code_unique": "body.code"}, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.manageOrDelegated(m.AgentGrants.ManageVersions); err != nil {
			return err
		}
		if !m.Agent {
			if _, err := q.LockProject(ctx, m.Project.ID); err != nil {
				return err
			}
		}
		row, err := q.InsertVersion(ctx, storedb.InsertVersionParams{ProjectID: m.Project.ID, Code: in.Code, Scope: in.Scope})
		if err != nil {
			return err
		}
		if err := s.insertPhasePlans(ctx, q, row.ID, writes); err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "version.created", ObjectType: "version", ObjectID: &row.ID, Label: in.Code,
		}); err != nil {
			return err
		}
		out, err = s.loadVersion(ctx, q, row, versionActions(m, row.Status))
		return err
	})
	return out, err
}

// ListVersions returns every version, newest first.
func (s *Service) ListVersions(ctx context.Context, actor Actor, project string) (Page[Version], error) {
	var out Page[Version]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListVersions(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		items := make([]Version, 0, len(rows))
		for _, row := range rows {
			item, err := s.loadVersion(ctx, q, row, versionActions(m, row.Status))
			if err != nil {
				return err
			}
			items = append(items, item)
		}
		out = Page[Version]{Items: items, Total: len(items)}
		return nil
	})
	return out, err
}

// UpdateVersion changes the scope, plan dates, or open/closed status.
func (s *Service) UpdateVersion(ctx context.Context, actor Actor, project, code string, in VersionInput) (Version, error) {
	reason, err := cleanPlanReason(in.Reason)
	if err != nil {
		return Version{}, err
	}
	edits, err := s.planEdits(in.Dates)
	if err != nil {
		return Version{}, err
	}
	var out Version
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.manageOrDelegated(m.AgentGrants.ManageVersions); err != nil {
			return err
		}
		row, err := q.GetVersionByCode(ctx, storedb.GetVersionByCodeParams{ProjectID: m.Project.ID, Code: code})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		locked, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: row.ID, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		before := map[string]any{"status": locked.Status, "scope": locked.Scope}
		action := "version.updated"
		if in.Status != "" {
			status := trim(in.Status)
			if status != "open" && status != "closed" {
				return invalid("body.status", "status must be open or closed")
			}
			if status == "closed" && locked.Status != "closed" {
				n, err := q.CountPendingReviewsForVersion(ctx, locked.ID)
				if err != nil {
					return err
				}
				if v := domain.CanCloseVersion(int(n)); v != nil {
					return v
				}
				if err := s.closeVersionSprints(ctx, q, locked.ID); err != nil {
					return err
				}
				if err := s.refuseUnfinished(ctx, q, locked.ID); err != nil {
					return err
				}
				action = "version.closed"
			}
			if status == "open" && locked.Status == "closed" {
				action = "version.reopened"
			}
			locked, err = q.SetVersionStatus(ctx, storedb.SetVersionStatusParams{ID: locked.ID, Status: status})
			if err != nil {
				return err
			}
		}
		adjustments := 0
		if trim(in.Scope) != "" || in.Dates != nil {
			if trim(in.Scope) != "" {
				locked, err = q.UpdateVersionScope(ctx, storedb.UpdateVersionScopeParams{ID: locked.ID, Scope: trim(in.Scope)})
				if err != nil {
					return err
				}
			}
			if in.Dates != nil {
				n, err := s.applyPlan(ctx, q, actor, m.Project.ID, locked, edits, reason)
				if err != nil {
					return err
				}
				adjustments = n
			}
		}
		detail := map[string]any{
			"before": before,
			"after":  map[string]any{"status": locked.Status, "scope": locked.Scope},
		}
		if adjustments > 0 {
			detail["planChanges"] = adjustments
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: action, ObjectType: "version", ObjectID: &locked.ID, Label: locked.Code,
			Detail: detail,
		}); err != nil {
			return err
		}
		if action == "version.closed" {
			if err := s.maybeCloseBaseline(ctx, q, actor, m.Project.ID, locked); err != nil {
				return err
			}
		}
		out, err = s.loadVersion(ctx, q, locked, versionActions(m, locked.Status))
		return err
	})
	return out, err
}

func (s *Service) planEdits(in map[string]string) ([]domain.PlanEdit, error) {
	if in == nil {
		return nil, nil
	}
	out := make([]domain.PlanEdit, 0, len(in))
	for phase, value := range in {
		if !domain.Phase(phase).Valid() {
			return nil, invalid("body.dates", "unknown phase "+phase)
		}
		value = trim(value)
		if value != "" {
			if _, err := s.parseDate(value); err != nil {
				return nil, invalid("body.dates."+phase, "use YYYY-MM-DD")
			}
		}
		out = append(out, domain.PlanEdit{Phase: domain.Phase(phase), New: value})
	}
	return out, nil
}

func cleanPlanReason(value string) (string, error) {
	value = trim(value)
	if utf8.RuneCountInString(value) > 500 {
		return "", invalid("body.reason", "keep the reason within 500 characters")
	}
	return value, nil
}

func (s *Service) insertPhasePlans(ctx context.Context, q *storedb.Queries, versionID uuid.UUID, writes []domain.PlanWrite) error {
	by := map[domain.Phase]domain.PlanWrite{}
	for _, write := range writes {
		by[write.Phase] = write
	}
	for _, phase := range domain.AllPhases() {
		if err := q.InsertVersionPhase(ctx, storedb.InsertVersionPhaseParams{VersionID: versionID, Phase: string(phase)}); err != nil {
			return err
		}
		write, ok := by[phase]
		if !ok {
			continue
		}
		planned, err := s.optionalDate(write.Planned, "body.dates")
		if err != nil {
			return err
		}
		baseline, err := s.optionalDate(write.Baseline, "body.dates")
		if err != nil {
			return err
		}
		if err := q.SetVersionPhasePlan(ctx, storedb.SetVersionPhasePlanParams{
			VersionID: versionID, Phase: string(phase), PlannedOn: planned, BaselineOn: baseline,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) applyPlan(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, version storedb.Version, edits []domain.PlanEdit, reason string) (int, error) {
	changedBy := actor.UserID
	if actor.Kind == KindAgent {
		changedBy = actor.OwnerID
		if reason != "" {
			reason = "[AI] " + reason
		}
	}
	rows, err := q.ListVersionPhases(ctx, version.ID)
	if err != nil {
		return 0, err
	}
	current := make([]domain.PlanPhase, 0, len(rows))
	for _, row := range rows {
		current = append(current, domain.PlanPhase{
			Phase: domain.Phase(row.Phase), Planned: formatDate(row.PlannedOn), Baseline: formatDate(row.BaselineOn),
		})
	}
	writes, violation := domain.ApplyPlanDates(current, edits, reason)
	if violation != nil {
		return 0, violation
	}
	adjustments := 0
	impacts := make([]string, 0)
	for _, write := range writes {
		planned, err := s.optionalDate(write.Planned, "body.dates")
		if err != nil {
			return 0, err
		}
		baseline, err := s.optionalDate(write.Baseline, "body.dates")
		if err != nil {
			return 0, err
		}
		if err := q.SetVersionPhasePlan(ctx, storedb.SetVersionPhasePlanParams{
			VersionID: version.ID, Phase: string(write.Phase), PlannedOn: planned, BaselineOn: baseline,
		}); err != nil {
			return 0, err
		}
		if !write.Adjustment {
			continue
		}
		old, err := s.optionalDate(write.Old, "body.dates")
		if err != nil {
			return 0, err
		}
		if _, err := q.InsertPlanChange(ctx, storedb.InsertPlanChangeParams{
			ProjectID: projectID, VersionID: version.ID, Phase: string(write.Phase),
			OldPlanned: old, NewPlanned: planned, Reason: reason, ChangedBy: changedBy,
		}); err != nil {
			return 0, err
		}
		adjustments++
		impacts = append(impacts, phaseLabel(write.Phase)+"："+showPlan(write.Old)+" → "+showPlan(write.Planned))
	}
	if adjustments > 0 {
		if _, err := s.insertOwnedDecision(ctx, q, actor, projectID, "调整计划："+version.Code, reason, strings.Join(impacts, "；")); err != nil {
			return 0, err
		}
	}
	return adjustments, nil
}

func (s *Service) refuseUnfinished(ctx context.Context, q *storedb.Queries, versionID uuid.UUID) error {
	rows, err := q.ListRequirementPhasesForVersion(ctx, &versionID)
	if err != nil {
		return err
	}
	if v := domain.VersionHasUnfinished(unfinishedInVersion(rows)); v != nil {
		return v
	}
	return nil
}

// unfinishedInVersion lists requirements that are neither through release nor fully skipped.
// Rows may arrive in any order. The result follows the requirement number.
func unfinishedInVersion(rows []storedb.ListRequirementPhasesForVersionRow) []domain.UnfinishedRequirement {
	type acc struct {
		code, name string
		number     int32
		statuses   []domain.Status
	}
	order := make([]uuid.UUID, 0)
	byID := map[uuid.UUID]*acc{}
	for _, row := range rows {
		item, ok := byID[row.RequirementID]
		if !ok {
			item = &acc{
				code: row.RequirementCode, name: row.RequirementName, number: row.RequirementNumber,
				statuses: make([]domain.Status, len(domain.AllPhases())),
			}
			for i := range item.statuses {
				item.statuses[i] = domain.StatusNotStarted
			}
			byID[row.RequirementID] = item
			order = append(order, row.RequirementID)
		}
		if i := domain.Phase(row.Phase).Index(); i >= 0 {
			item.statuses[i] = domain.Status(row.Status)
		}
	}
	slices.SortStableFunc(order, func(a, b uuid.UUID) int {
		if byID[a].number != byID[b].number {
			return int(byID[a].number - byID[b].number)
		}
		return strings.Compare(byID[a].code, byID[b].code)
	})
	out := make([]domain.UnfinishedRequirement, 0)
	for _, id := range order {
		item := byID[id]
		if domain.RequirementSettled(item.statuses) {
			continue
		}
		idx, ok := domain.CurrentIndex(item.statuses)
		if !ok || idx >= len(domain.AllPhases()) {
			continue
		}
		out = append(out, domain.UnfinishedRequirement{
			Code: item.code, Name: item.name, Phase: domain.AllPhases()[idx], Status: item.statuses[idx],
		})
	}
	return out
}

func (s *Service) closeVersionSprints(ctx context.Context, q *storedb.Queries, versionID uuid.UUID) error {
	rows, err := q.ActiveSprintsForVersion(ctx, versionID)
	if err != nil {
		return err
	}
	left := make([]domain.SprintLeftover, 0, len(rows))
	for _, row := range rows {
		left = append(left, domain.SprintLeftover{Code: row.Code, Tasks: int(row.OpenTasks), Bugs: int(row.OpenBugs)})
	}
	if v := domain.VersionSprintClose(left); v != nil {
		return v
	}
	for _, row := range rows {
		if err := q.EndSprint(ctx, row.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) loadVersion(ctx context.Context, q *storedb.Queries, row storedb.Version, actions []string) (Version, error) {
	plans, err := q.ListVersionPhases(ctx, row.ID)
	if err != nil {
		return Version{}, err
	}
	plannedOn := map[string]string{}
	baselineOn := map[string]string{}
	for _, plan := range plans {
		plannedOn[plan.Phase] = formatDate(plan.PlannedOn)
		baselineOn[plan.Phase] = formatDate(plan.BaselineOn)
	}
	phases := make([]PhasePlan, 0, len(domain.AllPhases()))
	for _, phase := range domain.AllPhases() {
		planned := plannedOn[string(phase)]
		baseline := baselineOn[string(phase)]
		phases = append(phases, PhasePlan{
			Phase: string(phase), PlannedOn: planned,
			BaselineOn: domain.ShownBaseline(baseline, planned),
			Adjusted:   domain.PlanAdjusted(baseline, planned),
		})
	}
	changes, err := q.CountPlanChangesForVersion(ctx, row.ID)
	if err != nil {
		return Version{}, err
	}
	versionID := row.ID
	requirements, err := q.CountRequirementsForVersion(ctx, &versionID)
	if err != nil {
		return Version{}, err
	}
	released, err := q.CountReleasedForVersion(ctx, &versionID)
	if err != nil {
		return Version{}, err
	}
	if actions == nil {
		actions = []string{}
	}
	snap, err := s.gateSnap(ctx, q, row.ID)
	if err != nil {
		return Version{}, err
	}
	sprints, err := q.ActiveSprintsForVersion(ctx, row.ID)
	if err != nil {
		return Version{}, err
	}
	active := make([]ActiveSprint, 0, len(sprints))
	for _, sprint := range sprints {
		active = append(active, ActiveSprint{
			ID: sprint.ID, Code: sprint.Code, OpenTasks: int(sprint.OpenTasks), OpenBugs: int(sprint.OpenBugs),
		})
	}
	return Version{
		ID: row.ID, Code: row.Code, Scope: row.Scope, Status: row.Status, Phases: phases,
		PlanChanges: int(changes), RequirementCount: int(requirements), ReleasedCount: int(released),
		RequirementPassed: snap.passed(domain.PhaseRequirement), ActiveSprints: active,
		AllowedActions: actions,
	}, nil
}

func versionActions(m membership, status string) []string {
	if m.manageOrDelegated(m.AgentGrants.ManageVersions) != nil {
		return []string{}
	}
	actions := []string{"edit"}
	if status == "closed" {
		actions = append(actions, "reopen")
	} else {
		actions = append(actions, "close")
	}
	return m.shown(actions)
}

func phaseLabel(phase domain.Phase) string {
	switch phase {
	case domain.PhaseRequirement:
		return "需求"
	case domain.PhasePrototype:
		return "原型"
	case domain.PhaseDesign:
		return "方案"
	case domain.PhaseDevelopment:
		return "开发"
	case domain.PhaseTesting:
		return "测试"
	case domain.PhaseRelease:
		return "上线"
	default:
		return string(phase)
	}
}

// phaseDecision is the summary stored when a person skips or force-opens a phase.
// The phase is the Chinese name. The reason follows the colon.
func phaseDecision(verb, code, phase, reason string) string {
	summary := verb + " " + code + " " + phaseLabel(domain.Phase(phase)) + "阶段"
	reason = trim(reason)
	if reason == "" {
		return summary
	}
	return summary + "：" + reason
}

func showPlan(value string) string {
	if strings.TrimSpace(value) == "" {
		return "（未定）"
	}
	return value
}
