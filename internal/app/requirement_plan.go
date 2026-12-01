package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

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
	if in.ClearConfirmed {
		content.confirmedAt = nil
	} else if in.ConfirmedAt != nil {
		content.confirmedAt = in.ConfirmedAt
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
			return invalid("body.source", "source must be contract, meeting, chat, email, verbal, other or import")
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
	if filter.Phase != "" && item.CurrentPhase != filter.Phase {
		return false
	}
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
func (s *Service) MoveRequirements(ctx context.Context, actor Actor, project string, codes []string, version string) (Page[Requirement], error) {
	if len(codes) == 0 {
		return Page[Requirement]{}, invalid("body.codes", "choose at least one requirement")
	}
	var out Page[Requirement]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionPlan, false); err != nil {
			return err
		}
		var target *storedb.Version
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
		}
		items := make([]Requirement, 0, len(codes))
		for _, code := range codes {
			item, err := s.moveOne(ctx, q, actor, m, trim(code), target)
			if err != nil {
				return err
			}
			items = append(items, item)
		}
		out = Page[Requirement]{Items: items, Total: len(items)}
		return nil
	})
	return out, err
}

func (s *Service) moveOne(ctx context.Context, q *storedb.Queries, actor Actor, m membership, code string, target *storedb.Version) (Requirement, error) {
	got, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: code})
	if errors.Is(err, pgx.ErrNoRows) {
		return Requirement{}, ErrNotFound
	}
	if err != nil {
		return Requirement{}, err
	}
	row, err := q.LockRequirement(ctx, storedb.LockRequirementParams{ID: got.ID, ProjectID: m.Project.ID})
	if err != nil {
		return Requirement{}, err
	}
	phases, err := q.ListRequirementPhases(ctx, row.ID)
	if err != nil {
		return Requirement{}, err
	}
	statuses := make([]domain.Status, 0, len(phases))
	for _, phase := range phases {
		statuses = append(statuses, domain.Status(phase.Status))
	}
	reqID := row.ID
	tasks, err := q.CountRequirementTasks(ctx, &reqID)
	if err != nil {
		return Requirement{}, err
	}
	toPool := target == nil
	closed := target != nil && target.Status == "closed"
	if v := domain.CanMoveRequirement(statuses, closed, toPool, int(tasks)); v != nil {
		return Requirement{}, v
	}
	var versionID *uuid.UUID
	versionCode := ""
	if target != nil {
		versionID = &target.ID
		versionCode = target.Code
	}
	if sameID(row.VersionID, versionID) {
		return s.requirementByRow(ctx, q, m, row, true)
	}
	if !toPool {
		if err := q.ClearRequirementTaskSprints(ctx, &row.ID); err != nil {
			return Requirement{}, err
		}
	}
	updated, err := q.UpdateRequirement(ctx, requirementUpdate(row, versionID))
	if err != nil {
		return Requirement{}, moveViolation(err)
	}
	from := ""
	if row.VersionID != nil {
		from, err = q.VersionCode(ctx, *row.VersionID)
		if err != nil {
			return Requirement{}, err
		}
	}
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &m.Project.ID, Action: "requirement.moved", ObjectType: "requirement", ObjectID: &row.ID, Label: row.Code,
		Detail: map[string]any{"from": from, "to": versionCode},
	}); err != nil {
		return Requirement{}, err
	}
	return s.requirementByRow(ctx, q, m, updated, true)
}

func requirementUpdate(row storedb.Requirement, versionID *uuid.UUID) storedb.UpdateRequirementParams {
	return storedb.UpdateRequirementParams{
		ID: row.ID, Name: row.Name, Priority: row.Priority, OwnerID: row.OwnerID, DocPath: row.DocPath,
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
		if err := m.can(domain.ActionPlan, false); err != nil {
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
				out, err = s.requirementByRow(ctx, q, m, updated, true)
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
