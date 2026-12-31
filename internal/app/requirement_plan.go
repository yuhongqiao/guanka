package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

func (s *Service) requirementPlanFields(in RequirementInput, module *uuid.UUID, due *time.Time) (*uuid.UUID, *time.Time, error) {
	if in.ModuleID != nil {
		module = nil
		if *in.ModuleID != "" {
			id, err := uuid.Parse(*in.ModuleID)
			if err != nil {
				return nil, nil, invalid("body.moduleId", "unknown module")
			}
			module = &id
		}
	}
	if in.DueOn != nil {
		day, err := s.optionalDate(*in.DueOn, "body.dueOn")
		return module, day, err
	}
	return module, due, nil
}

// ConfirmRequirement records the current user's decision, not external evidence or a phase review.
func (s *Service) ConfirmRequirement(ctx context.Context, actor Actor, project, code string, version int) (Requirement, error) {
	if err := cleanRowVersion(version); err != nil {
		return Requirement{}, err
	}
	var out Requirement
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionRequirement, false); err != nil {
			return err
		}
		if v := domain.CanConfirmRequirement(m.Agent); v != nil {
			return v
		}
		row, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: code})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		now := s.Now()
		updated, err := q.ConfirmRequirementBusiness(ctx, storedb.ConfirmRequirementBusinessParams{ID: row.ID, RowVersion: int32(version), BusinessConfirmedBy: &actor.UserID, BusinessConfirmedAt: &now})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{ProjectID: &m.Project.ID, Action: "requirement.confirmed", ObjectType: "requirement", ObjectID: &row.ID, Label: row.Code, Detail: map[string]any{"rowVersion": version}}); err != nil {
			return err
		}
		out, err = s.requirementByRow(ctx, q, m, updated)
		return err
	})
	return out, err
}

type requirementContent struct {
	body, acceptance, source, raisedBy, confirmedBy, confirmVia, relation string
	points                                                                *float64
	confirmedAt                                                           *time.Time
	relatedID                                                             *uuid.UUID
	sort                                                                  int32
	relatedCode                                                           string
	affected                                                              []string
}

func newRequirementContent(in RequirementInput) (requirementContent, error) {
	var content requirementContent
	if in.Body != nil {
		content.body = *in.Body
	}
	if in.Acceptance != nil {
		content.acceptance = *in.Acceptance
	}
	if err := fillRequirementMeta(&content, in); err != nil {
		return requirementContent{}, err
	}
	if in.Related != nil {
		content.relatedCode = trim(*in.Related)
	}
	return content, nil
}

func applyRequirementContent(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, row storedb.Requirement, in RequirementInput) (requirementContent, error) {
	content := requirementContent{
		body: row.Body, acceptance: row.Acceptance, source: row.Source, raisedBy: row.RaisedBy,
		confirmedBy: row.ConfirmedBy, confirmVia: row.ConfirmVia, relation: row.Relation,
		points: row.StoryPoints, confirmedAt: row.ConfirmedAt, relatedID: row.RelatedRequirementID,
		sort: row.SortOrder,
	}
	if in.Body != nil {
		content.body = *in.Body
	}
	if in.Acceptance != nil {
		content.acceptance = *in.Acceptance
	}
	if err := fillRequirementMeta(&content, in); err != nil {
		return requirementContent{}, err
	}
	if in.ClearPoints {
		content.points = nil
	} else if in.StoryPoints != nil {
		if *in.StoryPoints < 0 {
			return requirementContent{}, invalid("body.storyPoints", "story points cannot be negative")
		}
		content.points = in.StoryPoints
	}
	if in.SortOrder != nil {
		content.sort = int32(*in.SortOrder)
	}
	if in.Related != nil {
		code := trim(*in.Related)
		if code == "" {
			content.relatedID = nil
			content.relation = ""
		} else {
			other, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: projectID, Code: code})
			if errors.Is(err, pgx.ErrNoRows) {
				return requirementContent{}, invalid("body.related", "that requirement is not in this project")
			}
			if err != nil {
				return requirementContent{}, err
			}
			if other.ID == row.ID {
				return requirementContent{}, invalid("body.related", "a requirement cannot supplement itself")
			}
			content.relatedID = &other.ID
		}
	}
	if (content.relatedID == nil) != (content.relation == "") {
		return requirementContent{}, invalid("body.relation", "a supplement or a change needs the original requirement")
	}
	docs := row.AffectedDocs
	if in.AffectedDocsSet {
		docs = in.AffectedDocs
	}
	normalized, v := domain.NormalizeAffectedDocs(domain.RequirementRelation(content.relation), docs)
	if v != nil {
		return requirementContent{}, v
	}
	content.affected = normalized
	return content, nil
}

func fillRequirementMeta(content *requirementContent, in RequirementInput) error {
	if in.Source != nil {
		source := trim(*in.Source)
		if !domain.RequirementSourceOK(source) {
			return invalid("body.source", "unknown requirement source")
		}
		content.source = source
	}
	if in.RaisedBy != nil {
		content.raisedBy = trim(*in.RaisedBy)
	}
	if in.ConfirmedBy != nil {
		content.confirmedBy = trim(*in.ConfirmedBy)
	}
	if in.ConfirmVia != nil {
		content.confirmVia = trim(*in.ConfirmVia)
	}
	if in.ClearConfirmed {
		content.confirmedAt = nil
	} else if in.ConfirmedAt != nil {
		content.confirmedAt = in.ConfirmedAt
	}
	if in.Relation != nil {
		relation, ok := domain.ParseRequirementRelation(trim(*in.Relation))
		if !ok {
			return invalid("body.relation", "relation must be supplement or change")
		}
		content.relation = string(relation)
	}
	if in.StoryPoints != nil && content.points == nil {
		if *in.StoryPoints < 0 {
			return invalid("body.storyPoints", "story points cannot be negative")
		}
		content.points = in.StoryPoints
	}
	return nil
}

func currentPhaseName(phases []PhaseState) string {
	statuses := make([]domain.Status, len(phases))
	for i, phase := range phases {
		statuses[i] = domain.Status(phase.Status)
	}
	idx, ok := domain.CurrentIndex(statuses)
	if !ok || idx >= len(phases) {
		return ""
	}
	return phases[idx].Phase
}

func matchesRequirement(item Requirement, filter RequirementFilter) bool {
	if filter.Priority != "" && item.Priority != filter.Priority {
		return false
	}
	if filter.OwnerID != nil && (item.OwnerID == nil || *item.OwnerID != *filter.OwnerID) {
		return false
	}
	needle := strings.ToLower(trim(filter.Query))
	if needle == "" {
		return true
	}
	return strings.Contains(strings.ToLower(item.Code), needle) || strings.Contains(strings.ToLower(item.Name), needle)
}

// MoveRequirements moves requirements into a version, or back to the backlog when version is empty.
// reason is required when the move enters or leaves a version that has passed the requirement gate.
func (s *Service) MoveRequirements(ctx context.Context, actor Actor, project string, codes []string, version, reason string) (Page[Requirement], error) {
	if len(codes) == 0 {
		return Page[Requirement]{}, invalid("body.codes", "choose at least one requirement")
	}
	reason, err := cleanPlanReason(reason)
	if err != nil {
		return Page[Requirement]{}, err
	}
	var out Page[Requirement]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionRequirement, false); err != nil {
			return err
		}
		var target *storedb.Version
		var toID *uuid.UUID
		var targetSnap gateSnap
		toPassed := false
		if trim(version) != "" {
			row, err := s.resolveVersion(ctx, q, m.Project.ID, version)
			if err != nil {
				return err
			}
			locked, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: row.ID, ProjectID: m.Project.ID})
			if err != nil {
				return err
			}
			target = &locked
			toID = &locked.ID
			targetSnap, err = s.gateSnap(ctx, q, locked.ID)
			if err != nil {
				return err
			}
			toPassed = targetSnap.passed(domain.PhaseRequirement)
		}
		snaps := map[uuid.UUID]gateSnap{}
		if target != nil {
			snaps[target.ID] = targetSnap
		}
		snapOf := func(id uuid.UUID) (gateSnap, error) {
			if got, ok := snaps[id]; ok {
				return got, nil
			}
			if _, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: id, ProjectID: m.Project.ID}); err != nil {
				return gateSnap{}, err
			}
			got, err := s.gateSnap(ctx, q, id)
			if err != nil {
				return gateSnap{}, err
			}
			snaps[id] = got
			return got, nil
		}
		type plannedMove struct {
			index    int
			row      storedb.Requirement
			effect   domain.MoveEffect
			fromCode string
		}
		items := make([]Requirement, len(codes))
		jobs := make([]plannedMove, 0, len(codes))
		for i, code := range codes {
			row, fromCode, effect, same, err := s.planMove(ctx, q, m, trim(code), target, toPassed, reason, snapOf)
			if err != nil {
				return err
			}
			if same {
				items[i], err = s.requirementByRow(ctx, q, m, row)
				if err != nil {
					return err
				}
				continue
			}
			jobs = append(jobs, plannedMove{index: i, row: row, effect: effect, fromCode: fromCode})
		}
		notes := make([]scopeNote, 0)
		noteAt := map[string]int{}
		addNote := func(note scopeNote, id uuid.UUID, code string) {
			key := note.action + " " + note.fromKind + " " + note.versionID.String()
			if note.from != nil {
				key += " " + note.from.String()
			}
			if note.to != nil {
				key += " " + note.to.String()
			}
			at, ok := noteAt[key]
			if !ok {
				noteAt[key] = len(notes)
				notes = append(notes, note)
				at = len(notes) - 1
			}
			notes[at].reqs = append(notes[at].reqs, id)
			notes[at].codes = append(notes[at].codes, code)
		}
		scopeReason := ""
		for _, job := range jobs {
			item, err := s.applyMove(ctx, q, actor, m, job.row, target, job.fromCode, job.effect, targetSnap)
			if err != nil {
				return err
			}
			items[job.index], err = s.requirementByRow(ctx, q, m, item)
			if err != nil {
				return err
			}
			if job.effect.Reason != "" {
				scopeReason = job.effect.Reason
			}
			if job.effect.RecordRemove && job.row.VersionID != nil {
				addNote(scopeNote{versionID: *job.row.VersionID, action: "remove", from: job.row.VersionID, to: toID}, job.row.ID, job.row.Code)
			}
			if job.effect.RecordAdd && toID != nil {
				kind := ""
				if job.row.VersionID == nil {
					kind = "pool"
				}
				addNote(scopeNote{versionID: *toID, action: "add", from: job.row.VersionID, to: toID, fromKind: kind}, job.row.ID, job.row.Code)
			}
		}
		if err := s.flushScope(ctx, q, actor, m.Project.ID, scopeReason, notes); err != nil {
			return err
		}
		out = Page[Requirement]{Items: items, Total: len(items)}
		return nil
	})
	return out, err
}

func (s *Service) planMove(ctx context.Context, q *storedb.Queries, m membership, code string, target *storedb.Version, toPassed bool, reason string, snapOf func(uuid.UUID) (gateSnap, error)) (storedb.Requirement, string, domain.MoveEffect, bool, error) {
	ref, err := q.RequirementForLifecycle(ctx, storedb.RequirementForLifecycleParams{ProjectID: m.Project.ID, Code: code})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Requirement{}, "", domain.MoveEffect{}, false, ErrNotFound
	}
	if err != nil {
		return storedb.Requirement{}, "", domain.MoveEffect{}, false, err
	}
	// Lock the source version before the requirement, in the same order as archiving.
	fromPassed := false
	if ref.VersionID != nil {
		snap, err := snapOf(*ref.VersionID)
		if err != nil {
			return storedb.Requirement{}, "", domain.MoveEffect{}, false, err
		}
		fromPassed = snap.passed(domain.PhaseRequirement)
	}
	row, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: code})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Requirement{}, "", domain.MoveEffect{}, false, ErrNotFound
	}
	if err != nil {
		return storedb.Requirement{}, "", domain.MoveEffect{}, false, err
	}
	if !sameID(ref.VersionID, row.VersionID) {
		return storedb.Requirement{}, "", domain.MoveEffect{}, false, ErrConflict
	}
	phases, err := q.ListRequirementPhases(ctx, row.ID)
	if err != nil {
		return storedb.Requirement{}, "", domain.MoveEffect{}, false, err
	}
	statuses := make([]domain.Status, 0, len(phases))
	for _, phase := range phases {
		statuses = append(statuses, domain.Status(phase.Status))
	}
	reqID := row.ID
	tasks, err := q.CountRequirementTasks(ctx, &reqID)
	if err != nil {
		return storedb.Requirement{}, "", domain.MoveEffect{}, false, err
	}
	toPool := target == nil
	closed := target != nil && target.Status == "closed"
	if v := domain.CanMoveRequirement(statuses, closed, toPool, int(tasks)); v != nil {
		return storedb.Requirement{}, "", domain.MoveEffect{}, false, v
	}
	var versionID *uuid.UUID
	if target != nil {
		versionID = &target.ID
	}
	if sameID(row.VersionID, versionID) {
		return row, "", domain.MoveEffect{}, true, nil
	}
	fromCode := ""
	if row.VersionID != nil {
		fromCode, err = q.VersionCode(ctx, *row.VersionID)
		if err != nil {
			return storedb.Requirement{}, "", domain.MoveEffect{}, false, err
		}
	}
	effect, v := domain.DecideMove(domain.MoveScope{
		FromPassed: fromPassed, ToPassed: toPassed, Reason: reason,
		Manager: m.Role == domain.RoleManager && !m.Agent, Agent: m.Agent,
	})
	if v != nil {
		return storedb.Requirement{}, "", domain.MoveEffect{}, false, v
	}
	return row, fromCode, effect, false, nil
}

func (s *Service) applyMove(ctx context.Context, q *storedb.Queries, actor Actor, m membership, row storedb.Requirement, target *storedb.Version, fromCode string, effect domain.MoveEffect, targetSnap gateSnap) (storedb.Requirement, error) {
	var versionID *uuid.UUID
	versionCode := ""
	if target != nil {
		versionID = &target.ID
		versionCode = target.Code
	}
	leftPlan, err := s.detachRequirementPlan(ctx, q, row.ID)
	if err != nil {
		return storedb.Requirement{}, err
	}
	if target != nil {
		if err := q.ClearRequirementTaskSprints(ctx, &row.ID); err != nil {
			return storedb.Requirement{}, err
		}
	}
	updated, err := q.UpdateRequirement(ctx, requirementUpdate(row, versionID))
	if err != nil {
		return storedb.Requirement{}, moveViolation(err)
	}
	if effect.Append {
		updated, err = s.markAppend(ctx, q, updated.ID, effect.Reason, targetSnap.exempt(), s.Now())
		if err != nil {
			return storedb.Requirement{}, err
		}
	} else if row.Appended {
		if err := q.ClearRequirementAppend(ctx, row.ID); err != nil {
			return storedb.Requirement{}, err
		}
		updated.Appended = false
		updated.AppendReason = ""
		updated.AppendedAt = nil
		updated.ExemptPhases = []string{}
	}
	detail := map[string]any{"from": fromCode, "to": versionCode}
	if leftPlan > 0 {
		fromName := fromCode
		if fromName == "" {
			fromName = "待排期"
		}
		detail["reason"] = fmt.Sprintf("%s 的 %d 个任务移出了 %s 的进度计划", row.Code, leftPlan, fromName)
	}
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &m.Project.ID, Action: "requirement.moved", ObjectType: "requirement", ObjectID: &row.ID, Label: row.Code,
		Detail: detail,
	}); err != nil {
		return storedb.Requirement{}, err
	}
	return updated, nil
}

// detachRequirementPlan takes every task of a requirement off the version's plan
// before the requirement's version changes. Dates stay. §22.2 rule 13.
// A task counts as in the plan when it has a line, a date, a predecessor either
// way, or a milestone link.
func (s *Service) detachRequirementPlan(ctx context.Context, q *storedb.Queries, requirementID uuid.UUID) (int, error) {
	tasks, err := q.ListTasksByRequirement(ctx, &requirementID)
	if err != nil || len(tasks) == 0 {
		return 0, err
	}
	ids := make([]uuid.UUID, len(tasks))
	for i, task := range tasks {
		ids[i] = task.ID
	}
	deps, err := q.ListDepsTouchingTasks(ctx, ids)
	if err != nil {
		return 0, err
	}
	links, err := q.ListMilestoneTasksByTask(ctx, ids)
	if err != nil {
		return 0, err
	}
	touched := map[uuid.UUID]bool{}
	for _, dep := range deps {
		touched[dep.TaskID] = true
		touched[dep.PredecessorID] = true
	}
	linked := map[uuid.UUID]bool{}
	for _, id := range links {
		linked[id] = true
	}
	count := 0
	lines := map[uuid.UUID]struct{}{}
	for _, task := range tasks {
		if task.LineID != nil || task.StartsOn != nil || task.DueOn != nil || touched[task.ID] || linked[task.ID] {
			count++
		}
		if task.LineID != nil {
			lines[*task.LineID] = struct{}{}
			if err := q.ClearTaskLine(ctx, task.ID); err != nil {
				return 0, err
			}
		}
	}
	if err := q.DeleteDepsTouchingTasks(ctx, ids); err != nil {
		return 0, err
	}
	if err := q.DeleteMilestoneTasksByTask(ctx, ids); err != nil {
		return 0, err
	}
	for lineID := range lines {
		id := lineID
		left, err := q.ListTasksOnLine(ctx, &id)
		if err != nil {
			return 0, err
		}
		if err := q.OffsetTaskLinePositions(ctx, &id); err != nil {
			return 0, err
		}
		for i, row := range left {
			pos := int32(i + 1)
			if err := q.SetTaskLine(ctx, storedb.SetTaskLineParams{ID: row.ID, LineID: &id, LinePosition: &pos}); err != nil {
				return 0, err
			}
		}
	}
	return count, nil
}

func requirementUpdate(row storedb.Requirement, versionID *uuid.UUID) storedb.UpdateRequirementParams {
	return storedb.UpdateRequirementParams{
		ID: row.ID, Name: row.Name, Priority: row.Priority, OwnerID: row.OwnerID, DocPath: row.DocPath, ModuleID: row.ModuleID, DueOn: row.DueOn,
		Body: row.Body, Acceptance: row.Acceptance, SortOrder: row.SortOrder, StoryPoints: row.StoryPoints,
		Source: row.Source, RaisedBy: row.RaisedBy, ConfirmedBy: row.ConfirmedBy, ConfirmVia: row.ConfirmVia,
		ConfirmedAt: row.ConfirmedAt, RelatedRequirementID: row.RelatedRequirementID, Relation: row.Relation,
		VersionID: versionID, AffectedDocs: docsOrEmpty(row.AffectedDocs),
	}
}

func sameID(left, right *uuid.UUID) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func moveViolation(err error) error {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return err
	}
	if pg.Code == "23502" || pg.ConstraintName == "task_sprint_version_fkey" {
		return &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: "this requirement still has tasks and cannot return to the backlog"}
	}
	return err
}

// RankRequirement moves one requirement to index within its version, or within the backlog.
func (s *Service) RankRequirement(ctx context.Context, actor Actor, project, code string, index int) (Requirement, error) {
	if index < 0 {
		return Requirement{}, invalid("body.index", "index cannot be negative")
	}
	var out Requirement
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionRequirement, false); err != nil {
			return err
		}
		row, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: trim(code)})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var rows []storedb.Requirement
		if row.VersionID == nil {
			rows, err = q.ListBacklog(ctx, m.Project.ID)
		} else {
			rows, err = q.ListRequirementsByVersion(ctx, storedb.ListRequirementsByVersionParams{ProjectID: m.Project.ID, VersionID: row.VersionID})
		}
		if err != nil {
			return err
		}
		ordered := make([]storedb.Requirement, 0, len(rows))
		for _, item := range rows {
			if item.ID != row.ID {
				ordered = append(ordered, item)
			}
		}
		if index > len(ordered) {
			index = len(ordered)
		}
		ordered = append(ordered[:index], append([]storedb.Requirement{row}, ordered[index:]...)...)
		for i, item := range ordered {
			params := requirementUpdate(item, item.VersionID)
			params.SortOrder = int32(i)
			updated, err := q.UpdateRequirement(ctx, params)
			if err != nil {
				return err
			}
			if updated.ID == row.ID {
				out, err = s.requirementByRow(ctx, q, m, updated)
				if err != nil {
					return err
				}
			}
		}
		return s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "requirement.ranked", ObjectType: "requirement", ObjectID: &row.ID, Label: row.Code,
			Detail: map[string]any{"index": index},
		})
	})
	return out, err
}

// ExportRequirements returns a CSV of the filtered list.
func (s *Service) ExportRequirements(ctx context.Context, actor Actor, project string, filter RequirementFilter) (string, error) {
	page, err := s.ListRequirements(ctx, actor, project, filter)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("code,name,version,phase,priority,sort,points\n")
	for _, item := range page.Items {
		points := ""
		if item.StoryPoints != nil {
			points = strconv.FormatFloat(*item.StoryPoints, 'f', -1, 64)
		}
		b.WriteString(csvCell(item.Code) + "," + csvCell(item.Name) + "," + csvCell(item.Version) + "," + csvCell(item.CurrentPhase) + "," + csvCell(item.Priority) + "," + strconv.Itoa(item.SortOrder) + "," + points + "\n")
	}
	return b.String(), nil
}

func csvCell(value string) string {
	if strings.ContainsAny(value, ",\"\n") {
		return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
	}
	return value
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
