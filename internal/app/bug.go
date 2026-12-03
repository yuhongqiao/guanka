package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/render"
	"guanka/internal/store/storedb"
)

// Bug is one defect. StepsHTML is set on the detail, not on the list.
type Bug struct {
	ID             uuid.UUID `json:"id"`
	Code           string    `json:"code"`
	Title          string    `json:"title"`
	Steps          string    `json:"steps,omitempty"`
	StepsHTML      string    `json:"stepsHtml,omitempty"`
	Severity       int       `json:"severity"`
	Priority       int       `json:"priority"`
	Kind           string    `json:"kind"`
	Status         string    `json:"status"`
	Resolution     string    `json:"resolution,omitempty"`
	DuplicateOf    string    `json:"duplicateOf,omitempty"`
	Version        string    `json:"version,omitempty"`
	Sprint         string    `json:"sprint,omitempty"`
	Requirement    string    `json:"requirement,omitempty"`
	Task           string    `json:"task,omitempty"`
	SourceCase     string    `json:"sourceCase,omitempty"`
	AssigneeKind   string    `json:"assigneeKind,omitempty"`
	AssigneeName   string    `json:"assigneeName,omitempty"`
	AssigneeOwner  string    `json:"assigneeOwner,omitempty"`
	AssigneeID     string    `json:"assigneeId,omitempty"`
	ReporterKind   string    `json:"reporterKind"`
	ReporterName   string    `json:"reporterName,omitempty"`
	ReporterOwner  string    `json:"reporterOwner,omitempty"`
	ReporterID     string    `json:"reporterId,omitempty"`
	DueOn          string    `json:"dueOn,omitempty"`
	Activations    int       `json:"activations"`
	RowVersion     int       `json:"rowVersion"`
	AllowedActions []string  `json:"allowedActions"`
	ResolverKind   string    `json:"resolverKind,omitempty"`
	ResolverName   string    `json:"resolverName,omitempty"`
	ResolverOwner  string    `json:"resolverOwner,omitempty"`
	ResolvedAt     string    `json:"resolvedAt,omitempty"`
	CloserName     string    `json:"closerName,omitempty"`
	ClosedAt       string    `json:"closedAt,omitempty"`
	CreatedAt      string    `json:"createdAt"`
	UpdatedAt      string    `json:"updatedAt"`
}

// BugInput creates or edits a bug. Empty version, requirement, task, and due
// clear those links on an edit.
type BugInput struct {
	Title       string
	Steps       string
	Severity    int
	Priority    int
	Kind        string
	Version     string
	Requirement string
	Task        string
	UserID      *uuid.UUID
	AgentID     *uuid.UUID
	DueOn       string
	RowVersion  int
}

// BugFilter selects bugs. Assignee and Reporter are "me" or a member id.
// Sort is number, severity, priority, or updated. Order is asc or desc.
type BugFilter struct {
	Search      string
	Status      string
	Severity    string
	Priority    string
	Kind        string
	Assignee    string
	Reporter    string
	Version     string
	Requirement string
	Sort        string
	Order       string
	Open        bool
	Limit       int
	Offset      int
}

// BugChange is one row in a batch, with the version the caller last read.
type BugChange struct {
	Code       string
	RowVersion int
}

type bugDraft struct {
	title    string
	steps    string
	severity int32
	priority int32
	kind     string
	due      *time.Time
	refs     bugRefs
}

type bugRefs struct {
	versionID     *uuid.UUID
	requirementID *uuid.UUID
	taskID        *uuid.UUID
}

type bugNames struct {
	users        map[uuid.UUID]string
	agents       map[uuid.UUID]string
	requirements map[uuid.UUID]string
	versions     map[uuid.UUID]string
	sprints      map[uuid.UUID]string
	cases        map[uuid.UUID]string
	codes        map[uuid.UUID]string
	owners       map[uuid.UUID]string
}

type bugQuery struct {
	search      string
	status      string
	severity    int
	priority    int
	kind        string
	assignee    string
	reporter    string
	version     string
	requirement string
	sort        string
	order       string
	open        bool
}

// ReportBug opens a bug. The number comes from the project row, so two reports
// at once cannot take the same code.
func (s *Service) ReportBug(ctx context.Context, actor Actor, project string, in BugInput) (Bug, error) {
	var out Bug
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionReportBug, false); err != nil {
			return err
		}
		draft, err := s.cleanBug(ctx, q, m.Project.ID, in)
		if err != nil {
			return err
		}
		kind, userID, agentID, err := s.optionalAssignee(ctx, q, m.Project.ID, in.UserID, in.AgentID)
		if err != nil {
			return err
		}
		number, err := q.NextBugNumber(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		reporterKind, reporterUser, reporterAgent := actorCols(actor)
		if reporterKind == nil {
			return invalid("body.title", "a person or an AI has to report the bug")
		}
		row, err := q.InsertBug(ctx, storedb.InsertBugParams{
			ProjectID: m.Project.ID, Number: number, Code: bugCode(number),
			Title: draft.title, Steps: draft.steps, Severity: draft.severity, Priority: draft.priority, Kind: draft.kind,
			FoundVersionID: draft.refs.versionID, RequirementID: draft.refs.requirementID, TaskID: draft.refs.taskID,
			AssigneeKind: kind, AssigneeUserID: userID, AssigneeAgentID: agentID,
			ReporterKind: *reporterKind, ReporterUserID: reporterUser, ReporterAgentID: reporterAgent, DueOn: draft.due,
		})
		if err != nil {
			return MapDBError(err, map[string]string{"bug_code_unique": "body.title", "bug_number_unique": "body.title"})
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "bug.reported", ObjectType: "bug", ObjectID: &row.ID,
			Label: bugLabel(row.Code, row.Title),
		}); err != nil {
			return err
		}
		out, err = s.presentBug(ctx, q, m, row, true)
		return err
	})
	return out, err
}

// UpdateBug replaces the text and links when rowVersion still matches.
func (s *Service) UpdateBug(ctx context.Context, actor Actor, project, code string, in BugInput) (Bug, error) {
	return s.withBug(ctx, actor, project, code, func(q *storedb.Queries, m membership, row storedb.Bug) (Bug, error) {
		if err := m.can(domain.ActionReportBug, false); err != nil {
			return Bug{}, err
		}
		if v := domain.CanEditBug(domain.BugStatus(row.Status)); v != nil {
			return Bug{}, v
		}
		if err := cleanRowVersion(in.RowVersion); err != nil {
			return Bug{}, err
		}
		if row.Version != int32(in.RowVersion) {
			return Bug{}, ErrConflict
		}
		draft, err := s.cleanBug(ctx, q, m.Project.ID, in)
		if err != nil {
			return Bug{}, err
		}
		if bugSame(row, draft) {
			return s.presentBug(ctx, q, m, row, true)
		}
		updated, err := q.UpdateBug(ctx, storedb.UpdateBugParams{
			ID: row.ID, ProjectID: m.Project.ID, Version: row.Version,
			Title: draft.title, Steps: draft.steps, Severity: draft.severity, Priority: draft.priority, Kind: draft.kind,
			FoundVersionID: draft.refs.versionID, RequirementID: draft.refs.requirementID, TaskID: draft.refs.taskID, DueOn: draft.due,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return Bug{}, s.staleBug(ctx, q, m.Project.ID, row.ID)
		}
		if err != nil {
			return Bug{}, err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "bug.updated", ObjectType: "bug", ObjectID: &row.ID, Label: bugLabel(row.Code, draft.title),
		}); err != nil {
			return Bug{}, err
		}
		return s.presentBug(ctx, q, m, updated, true)
	})
}

// GetBug returns one bug, including the rendered steps.
func (s *Service) GetBug(ctx context.Context, actor Actor, project, code string) (Bug, error) {
	var out Bug
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, err := s.findBug(ctx, q, m.Project.ID, code)
		if err != nil {
			return err
		}
		out, err = s.presentBug(ctx, q, m, row, true)
		return err
	})
	return out, err
}

// ListBugs returns one page of bugs. The total counts every match, not just the page.
func (s *Service) ListBugs(ctx context.Context, actor Actor, project string, filter BugFilter) (Page[Bug], error) {
	limit, offset, err := page(filter.Limit, filter.Offset)
	if err != nil {
		return Page[Bug]{}, err
	}
	rows, err := s.matchingBugs(ctx, actor, project, filter)
	if err != nil {
		return Page[Bug]{}, err
	}
	paged := rows
	if int(offset) < len(rows) {
		end := int(offset) + int(limit)
		if end > len(rows) {
			end = len(rows)
		}
		paged = rows[offset:end]
	} else {
		paged = nil
	}
	if paged == nil {
		paged = []Bug{}
	}
	return Page[Bug]{Items: paged, Total: len(rows)}, nil
}

// ExportBugs writes every matching bug as CSV. The list is not paged.
func (s *Service) ExportBugs(ctx context.Context, actor Actor, project string, filter BugFilter) (string, error) {
	rows, err := s.matchingBugs(ctx, actor, project, filter)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("code,title,severity,priority,kind,status,resolution,assignee,reporter,requirement,version,due,updated\n")
	for _, item := range rows {
		b.WriteString(strings.Join([]string{
			csvCell(item.Code), csvCell(item.Title), strconv.Itoa(item.Severity), strconv.Itoa(item.Priority),
			csvCell(item.Kind), csvCell(item.Status), csvCell(item.Resolution), csvCell(item.AssigneeName),
			csvCell(item.ReporterName), csvCell(item.Requirement), csvCell(item.Version), csvCell(item.DueOn),
			csvCell(item.UpdatedAt),
		}, ","))
		b.WriteByte('\n')
	}
	return b.String(), nil
}

// AssignBug gives an active bug to a project member.
func (s *Service) AssignBug(ctx context.Context, actor Actor, project, code string, userID, agentID *uuid.UUID, rowVersion int) (Bug, error) {
	return s.withBug(ctx, actor, project, code, func(q *storedb.Queries, m membership, row storedb.Bug) (Bug, error) {
		updated, err := s.assignLoaded(ctx, q, actor, m, row, userID, agentID, rowVersion)
		if err != nil {
			return Bug{}, err
		}
		return s.presentBug(ctx, q, m, updated, true)
	})
}

// AssignBugs assigns every bug in one transaction. One failure keeps the old assignees.
func (s *Service) AssignBugs(ctx context.Context, actor Actor, project string, items []BugChange, userID, agentID *uuid.UUID) (Page[Bug], error) {
	return s.batchBugs(ctx, actor, project, items, func(q *storedb.Queries, m membership, row storedb.Bug, item BugChange) (storedb.Bug, error) {
		return s.assignLoaded(ctx, q, actor, m, row, userID, agentID, item.RowVersion)
	})
}

// ResolveBug marks an active bug resolved and sends it back to the reporter.
func (s *Service) ResolveBug(ctx context.Context, actor Actor, project, code, resolution, duplicate string, rowVersion int) (Bug, error) {
	return s.withBug(ctx, actor, project, code, func(q *storedb.Queries, m membership, row storedb.Bug) (Bug, error) {
		updated, err := s.resolveLoaded(ctx, q, actor, m, row, resolution, duplicate, rowVersion)
		if err != nil {
			return Bug{}, err
		}
		return s.presentBug(ctx, q, m, updated, true)
	})
}

// ResolveBugs resolves every bug in one transaction.
func (s *Service) ResolveBugs(ctx context.Context, actor Actor, project string, items []BugChange, resolution, duplicate string) (Page[Bug], error) {
	return s.batchBugs(ctx, actor, project, items, func(q *storedb.Queries, m membership, row storedb.Bug, item BugChange) (storedb.Bug, error) {
		return s.resolveLoaded(ctx, q, actor, m, row, resolution, duplicate, item.RowVersion)
	})
}

// CloseBug verifies a resolved bug. An AI cannot close one.
func (s *Service) CloseBug(ctx context.Context, actor Actor, project, code string, rowVersion int) (Bug, error) {
	return s.withBug(ctx, actor, project, code, func(q *storedb.Queries, m membership, row storedb.Bug) (Bug, error) {
		if err := cleanRowVersion(rowVersion); err != nil {
			return Bug{}, err
		}
		if v := domain.CanCloseBug(m.Role, m.Agent, domain.BugStatus(row.Status), humanReporter(m, row)); v != nil {
			return Bug{}, v
		}
		if row.Version != int32(rowVersion) {
			return Bug{}, ErrConflict
		}
		now := s.Now()
		closedBy := actor.UserID
		updated, err := q.CloseBug(ctx, storedb.CloseBugParams{
			ID: row.ID, ProjectID: m.Project.ID, Version: row.Version, ClosedBy: &closedBy, ClosedAt: &now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return Bug{}, s.staleBug(ctx, q, m.Project.ID, row.ID)
		}
		if err != nil {
			return Bug{}, err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "bug.closed", ObjectType: "bug", ObjectID: &row.ID, Label: bugLabel(row.Code, row.Title),
		}); err != nil {
			return Bug{}, err
		}
		return s.presentBug(ctx, q, m, updated, true)
	})
}

// ReactivateBug opens a resolved or closed bug again and counts the activation.
func (s *Service) ReactivateBug(ctx context.Context, actor Actor, project, code, reason string, rowVersion int) (Bug, error) {
	reason = trim(reason)
	if utf8.RuneCountInString(reason) > 500 {
		return Bug{}, invalid("body.reason", "keep the reason under 500 characters")
	}
	return s.withBug(ctx, actor, project, code, func(q *storedb.Queries, m membership, row storedb.Bug) (Bug, error) {
		if err := m.can(domain.ActionWorkTask, false); err != nil {
			return Bug{}, err
		}
		if v := domain.CanReactivateBug(domain.BugStatus(row.Status), reason); v != nil {
			return Bug{}, v
		}
		if err := cleanRowVersion(rowVersion); err != nil {
			return Bug{}, err
		}
		if row.Version != int32(rowVersion) {
			return Bug{}, ErrConflict
		}
		updated, err := q.ReactivateBug(ctx, storedb.ReactivateBugParams{ID: row.ID, ProjectID: m.Project.ID, Version: row.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return Bug{}, s.staleBug(ctx, q, m.Project.ID, row.ID)
		}
		if err != nil {
			return Bug{}, err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "bug.reactivated", ObjectType: "bug", ObjectID: &row.ID,
			Label: bugLabel(row.Code, row.Title), Detail: map[string]any{"reason": reason},
		}); err != nil {
			return Bug{}, err
		}
		return s.presentBug(ctx, q, m, updated, true)
	})
}

func (s *Service) severeBugs(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, phase domain.Phase, ids []uuid.UUID) error {
	if phase != domain.PhaseTesting && phase != domain.PhaseRelease {
		return nil
	}
	rows, err := q.ListOpenSevereBugs(ctx, projectID)
	if err != nil {
		return err
	}
	covered := map[uuid.UUID]struct{}{}
	for _, id := range ids {
		covered[id] = struct{}{}
	}
	codes := make([]string, 0)
	for _, row := range rows {
		if row.RequirementID == nil {
			continue
		}
		if _, ok := covered[*row.RequirementID]; ok {
			codes = append(codes, row.Code)
		}
	}
	if v := domain.SevereBugsBlock(phase, codes); v != nil {
		return v
	}
	return nil
}

func (s *Service) withBug(ctx context.Context, actor Actor, project, code string, fn func(*storedb.Queries, membership, storedb.Bug) (Bug, error)) (Bug, error) {
	var out Bug
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, err := s.findBug(ctx, q, m.Project.ID, code)
		if err != nil {
			return err
		}
		out, err = fn(q, m, row)
		return err
	})
	return out, err
}

func (s *Service) batchBugs(ctx context.Context, actor Actor, project string, items []BugChange, fn func(*storedb.Queries, membership, storedb.Bug, BugChange) (storedb.Bug, error)) (Page[Bug], error) {
	items, err := cleanChanges(items)
	if err != nil {
		return Page[Bug]{}, err
	}
	var out []Bug
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		out = make([]Bug, 0, len(items))
		for _, item := range items {
			row, err := s.findBug(ctx, q, m.Project.ID, item.Code)
			if err != nil {
				return err
			}
			updated, err := fn(q, m, row, item)
			if err != nil {
				return err
			}
			view, err := s.presentBug(ctx, q, m, updated, false)
			if err != nil {
				return err
			}
			out = append(out, view)
		}
		return nil
	})
	if out == nil {
		out = []Bug{}
	}
	return Page[Bug]{Items: out, Total: len(out)}, err
}

func (s *Service) assignLoaded(ctx context.Context, q *storedb.Queries, actor Actor, m membership, row storedb.Bug, userID, agentID *uuid.UUID, rowVersion int) (storedb.Bug, error) {
	if err := m.can(domain.ActionWorkTask, false); err != nil {
		return storedb.Bug{}, err
	}
	if err := cleanRowVersion(rowVersion); err != nil {
		return storedb.Bug{}, err
	}
	if (userID == nil) == (agentID == nil) {
		return storedb.Bug{}, invalid("body.userId", "choose a person or an AI")
	}
	name, kind, user, agent, _, _, err := s.resolveAssignee(ctx, q, m.Project.ID, userID, agentID)
	member := err == nil
	if err != nil {
		var invalidInput *ValidationError
		if !errors.As(err, &invalidInput) {
			return storedb.Bug{}, err
		}
	}
	if v := domain.CanAssignBug(domain.BugStatus(row.Status), member); v != nil {
		return storedb.Bug{}, v
	}
	if row.Version != int32(rowVersion) {
		return storedb.Bug{}, ErrConflict
	}
	same := row.AssigneeKind != nil && kind != nil && *row.AssigneeKind == *kind && sameID(row.AssigneeUserID, user) && sameID(row.AssigneeAgentID, agent)
	if same {
		return row, nil
	}
	updated, err := q.AssignBug(ctx, storedb.AssignBugParams{
		ID: row.ID, ProjectID: m.Project.ID, Version: row.Version,
		AssigneeKind: kind, AssigneeUserID: user, AssigneeAgentID: agent,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Bug{}, s.staleBug(ctx, q, m.Project.ID, row.ID)
	}
	if err != nil {
		return storedb.Bug{}, err
	}
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &m.Project.ID, Action: "bug.assigned", ObjectType: "bug", ObjectID: &row.ID,
		Label: bugLabel(row.Code, row.Title), Detail: map[string]any{"assignee": name},
	}); err != nil {
		return storedb.Bug{}, err
	}
	return updated, nil
}

func (s *Service) resolveLoaded(ctx context.Context, q *storedb.Queries, actor Actor, m membership, row storedb.Bug, resolution, duplicate string, rowVersion int) (storedb.Bug, error) {
	if err := cleanRowVersion(rowVersion); err != nil {
		return storedb.Bug{}, err
	}
	resolution = trim(resolution)
	duplicate = trim(duplicate)
	if v := domain.CanResolveBug(m.Role, m.Agent, domain.BugStatus(row.Status), resolution, duplicate != ""); v != nil {
		return storedb.Bug{}, v
	}
	if row.Version != int32(rowVersion) {
		return storedb.Bug{}, ErrConflict
	}
	var dup *uuid.UUID
	if duplicate != "" {
		other, err := s.findBug(ctx, q, m.Project.ID, duplicate)
		if errors.Is(err, ErrNotFound) {
			return storedb.Bug{}, invalid("body.duplicateOf", "unknown bug")
		}
		if err != nil {
			return storedb.Bug{}, err
		}
		if other.ID == row.ID {
			return storedb.Bug{}, invalid("body.duplicateOf", "a bug cannot duplicate itself")
		}
		dup = &other.ID
	}
	now := s.Now()
	var resolvedBy *uuid.UUID
	var resolverAgent *uuid.UUID
	kind := string(actor.Kind)
	if actor.Kind == KindHuman {
		id := actor.UserID
		resolvedBy = &id
	} else if actor.Kind == KindAgent {
		id := actor.AgentID
		resolverAgent = &id
	}
	reporterKind := row.ReporterKind
	updated, err := q.ResolveBug(ctx, storedb.ResolveBugParams{
		ID: row.ID, ProjectID: m.Project.ID, Version: row.Version,
		Resolution: resolution, DuplicateOf: dup, ResolvedBy: resolvedBy, ResolvedAt: &now,
		ResolverKind: &kind, ResolverAgentID: resolverAgent,
		AssigneeKind: &reporterKind, AssigneeUserID: row.ReporterUserID, AssigneeAgentID: row.ReporterAgentID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Bug{}, s.staleBug(ctx, q, m.Project.ID, row.ID)
	}
	if err != nil {
		return storedb.Bug{}, err
	}
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &m.Project.ID, Action: "bug.resolved", ObjectType: "bug", ObjectID: &row.ID,
		Label: bugLabel(row.Code, row.Title), Detail: map[string]any{"resolution": resolution},
	}); err != nil {
		return storedb.Bug{}, err
	}
	return updated, nil
}

func (s *Service) matchingBugs(ctx context.Context, actor Actor, project string, filter BugFilter) ([]Bug, error) {
	query, err := cleanBugFilter(filter)
	if err != nil {
		return nil, err
	}
	var out []Bug
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListProjectBugs(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		names, err := s.loadBugNames(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			names.codes[row.ID] = row.Code
		}
		matched := make([]storedb.Bug, 0, len(rows))
		for _, row := range rows {
			if bugVisible(actor, row, names, query) {
				matched = append(matched, row)
			}
		}
		slices.SortStableFunc(matched, func(a, b storedb.Bug) int {
			return bugLess(a, b, query.sort, query.order)
		})
		out = make([]Bug, 0, len(matched))
		for _, row := range matched {
			view, err := presentBug(ctx, q, m, row, names, false)
			if err != nil {
				return err
			}
			out = append(out, view)
		}
		return nil
	})
	return out, err
}

func (s *Service) cleanBug(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, in BugInput) (bugDraft, error) {
	title, err := cleanBugTitle(in.Title)
	if err != nil {
		return bugDraft{}, err
	}
	steps, err := cleanBugSteps(in.Steps)
	if err != nil {
		return bugDraft{}, err
	}
	severity, err := cleanRank(in.Severity, "body.severity")
	if err != nil {
		return bugDraft{}, err
	}
	priority, err := cleanRank(in.Priority, "body.priority")
	if err != nil {
		return bugDraft{}, err
	}
	kind, err := cleanBugKind(in.Kind)
	if err != nil {
		return bugDraft{}, err
	}
	var due *time.Time
	if strings.TrimSpace(in.DueOn) != "" {
		day, err := s.parseDate(strings.TrimSpace(in.DueOn))
		if err != nil {
			return bugDraft{}, invalid("body.dueOn", "use YYYY-MM-DD")
		}
		due = &day
	}
	refs, err := s.bugRefs(ctx, q, projectID, in.Version, in.Requirement, in.Task)
	if err != nil {
		return bugDraft{}, err
	}
	return bugDraft{title: title, steps: steps, severity: severity, priority: priority, kind: kind, due: due, refs: refs}, nil
}

func (s *Service) bugRefs(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, version, requirement, task string) (bugRefs, error) {
	var out bugRefs
	version, requirement, task = trim(version), trim(requirement), trim(task)
	if version != "" {
		row, err := q.GetVersionByCode(ctx, storedb.GetVersionByCodeParams{ProjectID: projectID, Code: version})
		if errors.Is(err, pgx.ErrNoRows) {
			return out, invalid("body.version", "unknown version")
		}
		if err != nil {
			return out, err
		}
		out.versionID = &row.ID
	}
	if requirement != "" {
		row, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: projectID, Code: requirement})
		if errors.Is(err, pgx.ErrNoRows) {
			return out, invalid("body.requirement", "unknown requirement")
		}
		if err != nil {
			return out, err
		}
		out.requirementID = &row.ID
	}
	if task != "" {
		row, _, err := s.findTask(ctx, q, projectID, task)
		if errors.Is(err, ErrNotFound) {
			return out, invalid("body.task", "unknown task")
		}
		if err != nil {
			return out, err
		}
		if row.RequirementID != nil {
			if out.requirementID != nil && *out.requirementID != *row.RequirementID {
				return out, invalid("body.task", "that task belongs to another requirement")
			}
			out.requirementID = row.RequirementID
		}
		out.taskID = &row.ID
	}
	return out, nil
}

func (s *Service) optionalAssignee(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, userID, agentID *uuid.UUID) (*string, *uuid.UUID, *uuid.UUID, error) {
	if userID == nil && agentID == nil {
		return nil, nil, nil, nil
	}
	if (userID == nil) == (agentID == nil) {
		return nil, nil, nil, invalid("body.userId", "choose a person or an AI")
	}
	_, kind, user, agent, _, _, err := s.resolveAssignee(ctx, q, projectID, userID, agentID)
	if err != nil {
		var invalidInput *ValidationError
		if errors.As(err, &invalidInput) {
			return nil, nil, nil, &domain.Violation{Code: domain.CodeForbidden, Message: "assign the bug to an active project member"}
		}
		return nil, nil, nil, err
	}
	return kind, user, agent, nil
}

func (s *Service) findBug(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, code string) (storedb.Bug, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return storedb.Bug{}, ErrNotFound
	}
	row, err := q.GetBugByCode(ctx, storedb.GetBugByCodeParams{ProjectID: projectID, Code: code})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Bug{}, ErrNotFound
	}
	return row, err
}

func (s *Service) staleBug(ctx context.Context, q *storedb.Queries, projectID, id uuid.UUID) error {
	_, err := q.GetBugInProject(ctx, storedb.GetBugInProjectParams{ID: id, ProjectID: projectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return ErrConflict
}

func (s *Service) loadBugNames(ctx context.Context, q *storedb.Queries, projectID uuid.UUID) (bugNames, error) {
	members, err := q.ListProjectMembers(ctx, projectID)
	if err != nil {
		return bugNames{}, err
	}
	users, agents := assigneeMaps(members)
	owners := map[uuid.UUID]string{}
	for _, member := range members {
		if member.AgentID != nil {
			owners[*member.AgentID] = member.OwnerName
		}
	}
	reqs, err := q.ListRequirementsByProject(ctx, projectID)
	if err != nil {
		return bugNames{}, err
	}
	requirements := map[uuid.UUID]string{}
	for _, row := range reqs {
		requirements[row.ID] = row.Code
	}
	versions, err := q.ListVersions(ctx, projectID)
	if err != nil {
		return bugNames{}, err
	}
	versionCodes := map[uuid.UUID]string{}
	for _, row := range versions {
		versionCodes[row.ID] = row.Code
	}
	caseRows, err := q.ListProjectCases(ctx, projectID)
	if err != nil {
		return bugNames{}, err
	}
	caseCodes := map[uuid.UUID]string{}
	for _, row := range caseRows {
		caseCodes[row.ID] = row.Code
	}
	sprintRows, err := q.ListProjectSprints(ctx, projectID)
	if err != nil {
		return bugNames{}, err
	}
	sprintCodes := map[uuid.UUID]string{}
	for _, row := range sprintRows {
		sprintCodes[row.ID] = row.Code
	}
	return bugNames{
		users: users, agents: agents, owners: owners, requirements: requirements, versions: versionCodes,
		sprints: sprintCodes, cases: caseCodes, codes: map[uuid.UUID]string{},
	}, nil
}

func (s *Service) presentBug(ctx context.Context, q *storedb.Queries, m membership, row storedb.Bug, full bool) (Bug, error) {
	names, err := s.loadBugNames(ctx, q, m.Project.ID)
	if err != nil {
		return Bug{}, err
	}
	if row.DuplicateOf != nil {
		names.codes[row.ID] = row.Code
	}
	return presentBug(ctx, q, m, row, names, full)
}

func presentBug(ctx context.Context, q *storedb.Queries, m membership, row storedb.Bug, names bugNames, full bool) (Bug, error) {
	task := ""
	steps, html := "", ""
	if full {
		steps = row.Steps
		rendered, err := render.HTML(row.Steps)
		if err != nil {
			return Bug{}, err
		}
		html = rendered
		if row.TaskID != nil {
			item, err := q.GetTaskInProject(ctx, storedb.GetTaskInProjectParams{ID: *row.TaskID, ProjectID: m.Project.ID})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return Bug{}, err
			}
			if err == nil {
				task = item.Code
				if item.RequirementID != nil {
					if code := names.requirements[*item.RequirementID]; code != "" {
						task = code + "/" + item.Code
					}
				}
			}
		}
	}
	dup := ""
	if row.DuplicateOf != nil {
		dup = names.codes[*row.DuplicateOf]
		if dup == "" {
			other, err := q.GetBugInProject(ctx, storedb.GetBugInProjectParams{ID: *row.DuplicateOf, ProjectID: row.ProjectID})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return Bug{}, err
			}
			if err == nil {
				dup = other.Code
			}
		}
	}
	requirement, version, source := "", "", ""
	if row.RequirementID != nil {
		requirement = names.requirements[*row.RequirementID]
	}
	if row.SourceCaseID != nil {
		source = names.cases[*row.SourceCaseID]
	}
	if row.FoundVersionID != nil {
		version = names.versions[*row.FoundVersionID]
	}
	sprint := ""
	if row.SprintID != nil {
		sprint = names.sprints[*row.SprintID]
	}
	assigneeName, assigneeID := partyName(names, row.AssigneeUserID, row.AssigneeAgentID)
	reporterName, reporterID := partyName(names, row.ReporterUserID, row.ReporterAgentID)
	assigneeOwner := partyOwner(names, row.AssigneeAgentID)
	reporterOwner := partyOwner(names, row.ReporterAgentID)
	assigneeKind := ""
	if row.AssigneeKind != nil {
		assigneeKind = *row.AssigneeKind
	}
	resolverKind, resolver, resolverOwner, closer := "", "", "", ""
	if row.ResolverKind != nil && *row.ResolverKind == string(KindAgent) && row.ResolverAgentID != nil {
		resolverKind = string(KindAgent)
		resolver = names.agents[*row.ResolverAgentID]
		resolverOwner = names.owners[*row.ResolverAgentID]
	} else if row.ResolvedBy != nil {
		resolverKind = string(KindHuman)
		resolver = names.users[*row.ResolvedBy]
	}
	if row.ClosedBy != nil {
		closer = names.users[*row.ClosedBy]
	}
	actions := bugActions(m, row)
	return Bug{
		ID: row.ID, Code: row.Code, Title: row.Title, Steps: steps, StepsHTML: html,
		Severity: int(row.Severity), Priority: int(row.Priority), Kind: row.Kind, Status: row.Status,
		Resolution: row.Resolution, DuplicateOf: dup, Version: version, Sprint: sprint, Requirement: requirement, Task: task, SourceCase: source,
		AssigneeKind: assigneeKind, AssigneeName: assigneeName, AssigneeOwner: assigneeOwner, AssigneeID: assigneeID,
		ReporterKind: row.ReporterKind, ReporterName: reporterName, ReporterOwner: reporterOwner, ReporterID: reporterID,
		DueOn: formatDate(row.DueOn), Activations: int(row.Activations), RowVersion: int(row.Version),
		AllowedActions: actions, ResolverKind: resolverKind, ResolverName: resolver, ResolverOwner: resolverOwner,
		ResolvedAt: stamp(row.ResolvedAt),
		CloserName: closer, ClosedAt: stamp(row.ClosedAt),
		CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: row.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func bugActions(m membership, row storedb.Bug) []string {
	out := []string{}
	status := domain.BugStatus(row.Status)
	if m.can(domain.ActionReportBug, false) == nil && domain.CanEditBug(status) == nil {
		out = append(out, "edit")
	}
	if m.can(domain.ActionWorkTask, false) == nil && domain.CanAssignBug(status, true) == nil {
		out = append(out, "assign")
	}
	if domain.CanResolveBug(m.Role, m.Agent, status, "fixed", false) == nil {
		out = append(out, "resolve")
	}
	if domain.CanCloseBug(m.Role, m.Agent, status, humanReporter(m, row)) == nil {
		out = append(out, "close")
	}
	if m.can(domain.ActionWorkTask, false) == nil && domain.CanReactivateBug(status, "reason") == nil {
		out = append(out, "reactivate")
	}
	return m.shown(out)
}

func humanReporter(m membership, row storedb.Bug) bool {
	return !m.Agent && m.Member.UserID != nil && row.ReporterUserID != nil && *m.Member.UserID == *row.ReporterUserID
}

func bugVisible(actor Actor, row storedb.Bug, names bugNames, filter bugQuery) bool {
	if filter.status != "" && row.Status != filter.status {
		return false
	}
	if filter.open && row.Status == "closed" {
		return false
	}
	if filter.severity != 0 && int(row.Severity) != filter.severity {
		return false
	}
	if filter.priority != 0 && int(row.Priority) != filter.priority {
		return false
	}
	if filter.kind != "" && row.Kind != filter.kind {
		return false
	}
	if filter.version != "" {
		code := ""
		if row.FoundVersionID != nil {
			code = names.versions[*row.FoundVersionID]
		}
		if code != filter.version {
			return false
		}
	}
	if filter.requirement != "" {
		code := ""
		if row.RequirementID != nil {
			code = names.requirements[*row.RequirementID]
		}
		if !strings.EqualFold(code, filter.requirement) {
			return false
		}
	}
	if filter.assignee != "" && !partyMatch(actor, filter.assignee, row.AssigneeUserID, row.AssigneeAgentID) {
		return false
	}
	if filter.reporter != "" && !partyMatch(actor, filter.reporter, row.ReporterUserID, row.ReporterAgentID) {
		return false
	}
	if filter.search != "" && !strings.Contains(strings.ToLower(row.Code+" "+row.Title), filter.search) {
		return false
	}
	return true
}

func partyMatch(actor Actor, want string, userID, agentID *uuid.UUID) bool {
	if want == "me" {
		if actor.Kind == KindHuman && userID != nil {
			return *userID == actor.UserID
		}
		if actor.Kind == KindAgent && agentID != nil {
			return *agentID == actor.AgentID
		}
		return false
	}
	id, err := uuid.Parse(want)
	if err != nil {
		return false
	}
	return (userID != nil && *userID == id) || (agentID != nil && *agentID == id)
}

func bugLess(a, b storedb.Bug, sortKey, order string) int {
	cmp := 0
	switch sortKey {
	case "severity":
		cmp = int(a.Severity - b.Severity)
	case "priority":
		cmp = int(a.Priority - b.Priority)
	case "updated":
		cmp = a.UpdatedAt.Compare(b.UpdatedAt)
	default:
		cmp = int(a.Number - b.Number)
	}
	if cmp == 0 {
		cmp = int(a.Number - b.Number)
	}
	if order == "desc" {
		return -cmp
	}
	return cmp
}

func cleanBugFilter(filter BugFilter) (bugQuery, error) {
	status := trim(filter.Status)
	switch status {
	case "", "active", "resolved", "closed":
	default:
		return bugQuery{}, invalid("query.status", "unknown status")
	}
	severity, err := parseRankFilter(filter.Severity, "query.severity")
	if err != nil {
		return bugQuery{}, err
	}
	priority, err := parseRankFilter(filter.Priority, "query.priority")
	if err != nil {
		return bugQuery{}, err
	}
	kind := trim(filter.Kind)
	if kind != "" {
		if _, err := cleanBugKind(kind); err != nil {
			return bugQuery{}, invalid("query.kind", "unknown kind")
		}
	}
	sortKey := trim(filter.Sort)
	if sortKey == "" {
		sortKey = "number"
	}
	switch sortKey {
	case "number", "severity", "priority", "updated":
	default:
		return bugQuery{}, invalid("query.sort", "unknown sort")
	}
	order := strings.ToLower(trim(filter.Order))
	if order == "" {
		order = "desc"
	}
	if order != "asc" && order != "desc" {
		return bugQuery{}, invalid("query.order", "order must be asc or desc")
	}
	assignee, err := cleanPartyFilter(filter.Assignee, "query.assignee")
	if err != nil {
		return bugQuery{}, err
	}
	reporter, err := cleanPartyFilter(filter.Reporter, "query.reporter")
	if err != nil {
		return bugQuery{}, err
	}
	return bugQuery{
		search: strings.ToLower(trim(filter.Search)), status: status, severity: severity, priority: priority,
		kind: kind, assignee: assignee, reporter: reporter, version: trim(filter.Version),
		requirement: trim(filter.Requirement), sort: sortKey, order: order, open: filter.Open,
	}, nil
}

func cleanPartyFilter(value, location string) (string, error) {
	value = trim(value)
	if value == "" || value == "me" {
		return value, nil
	}
	if _, err := uuid.Parse(value); err != nil {
		return "", invalid(location, "use me or a member id")
	}
	return value, nil
}

func parseRankFilter(value, location string) (int, error) {
	value = trim(value)
	if value == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > 4 {
		return 0, invalid(location, "must be from 1 to 4")
	}
	return n, nil
}

func cleanBugTitle(value string) (string, error) {
	value = trim(value)
	if value == "" || utf8.RuneCountInString(value) > 200 || strings.ContainsRune(value, 0) {
		return "", invalid("body.title", "enter a title of at most 200 characters")
	}
	return value, nil
}

func cleanBugSteps(value string) (string, error) {
	if strings.ContainsRune(value, 0) || utf8.RuneCountInString(value) > 20000 {
		return "", invalid("body.steps", "the steps are too long")
	}
	return value, nil
}

func cleanBugKind(value string) (string, error) {
	value = trim(value)
	if value == "" {
		return "code", nil
	}
	switch value {
	case "code", "design", "config", "performance", "security", "other":
		return value, nil
	default:
		return "", invalid("body.kind", "unknown kind")
	}
}

func cleanRank(n int, location string) (int32, error) {
	if n == 0 {
		return 3, nil
	}
	if n < 1 || n > 4 {
		return 0, invalid(location, "must be from 1 to 4")
	}
	return int32(n), nil
}

func cleanRowVersion(n int) error {
	if n < 1 || n > 1_000_000_000 {
		return invalid("body.rowVersion", "refresh and try again")
	}
	return nil
}

func cleanChanges(items []BugChange) ([]BugChange, error) {
	if len(items) == 0 {
		return nil, invalid("body.items", "choose at least one bug")
	}
	if len(items) > 100 {
		return nil, invalid("body.items", "choose at most 100 bugs")
	}
	out := make([]BugChange, len(items))
	for i, item := range items {
		if err := cleanRowVersion(item.RowVersion); err != nil {
			return nil, err
		}
		item.Code = trim(item.Code)
		if item.Code == "" {
			return nil, invalid("body.items", "each bug needs a code")
		}
		out[i] = item
	}
	return out, nil
}

func bugSame(row storedb.Bug, draft bugDraft) bool {
	return row.Title == draft.title && row.Steps == draft.steps && row.Severity == draft.severity &&
		row.Priority == draft.priority && row.Kind == draft.kind && sameDay(row.DueOn, draft.due) &&
		sameID(row.FoundVersionID, draft.refs.versionID) && sameID(row.RequirementID, draft.refs.requirementID) &&
		sameID(row.TaskID, draft.refs.taskID)
}

func partyName(names bugNames, userID, agentID *uuid.UUID) (string, string) {
	if userID != nil {
		return names.users[*userID], userID.String()
	}
	if agentID != nil {
		return names.agents[*agentID], agentID.String()
	}
	return "", ""
}

func partyOwner(names bugNames, agentID *uuid.UUID) string {
	if agentID == nil {
		return ""
	}
	return names.owners[*agentID]
}

func bugCode(n int32) string { return "BUG-" + strconv.FormatInt(int64(n), 10) }

func bugLabel(code, title string) string {
	label := code + " " + trim(title)
	if utf8.RuneCountInString(label) <= 80 {
		return label
	}
	return string([]rune(label)[:80])
}

func stamp(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
