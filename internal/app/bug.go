package app

import (
	"context"
	"errors"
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
	ReleaseStatus        string           `json:"releaseStatus,omitempty"`
	ReleaseEnvironments  []BugEnvironment `json:"releaseEnvironments,omitempty"`
	ReleaseHistory       []Deployment     `json:"releaseHistory,omitempty"`
	ImportSource         string           `json:"importSource,omitempty"`
	ExternalID           string           `json:"externalId,omitempty"`
	ID                   uuid.UUID        `json:"id"`
	Code                 string           `json:"code"`
	Title                string           `json:"title"`
	Steps                string           `json:"steps,omitempty"`
	StepsHTML            string           `json:"stepsHtml,omitempty"`
	LatestComment        string           `json:"latestComment,omitempty"`
	AttachmentCount      int64            `json:"attachmentCount,omitempty"`
	ImageIDs             []string         `json:"imageIds,omitempty"`
	Severity             int              `json:"severity"`
	Priority             int              `json:"priority"`
	Kind                 string           `json:"kind"`
	Status               string           `json:"status"`
	FixedVersion         string           `json:"fixedVersion,omitempty"`
	ConfirmedAt          string           `json:"confirmedAt,omitempty"`
	ConfirmerName        string           `json:"confirmerName,omitempty"`
	ConvertedRequirement string           `json:"convertedRequirement,omitempty"`
	Resolution           string           `json:"resolution,omitempty"`
	DuplicateOf          string           `json:"duplicateOf,omitempty"`
	Version              string           `json:"version,omitempty"`
	Sprint               string           `json:"sprint,omitempty"`
	Requirement          string           `json:"requirement,omitempty"`
	Task                 string           `json:"task,omitempty"`
	SourceCase           string           `json:"sourceCase,omitempty"`
	AssigneeKind         string           `json:"assigneeKind,omitempty"`
	AssigneeName         string           `json:"assigneeName,omitempty"`
	AssigneeOwner        string           `json:"assigneeOwner,omitempty"`
	AssigneeID           string           `json:"assigneeId,omitempty"`
	ReporterKind         string           `json:"reporterKind"`
	ReporterName         string           `json:"reporterName,omitempty"`
	ReporterOwner        string           `json:"reporterOwner,omitempty"`
	ReporterID           string           `json:"reporterId,omitempty"`
	DueOn                string           `json:"dueOn,omitempty"`
	Activations          int              `json:"activations"`
	RowVersion           int              `json:"rowVersion"`
	AllowedActions       []string         `json:"allowedActions"`
	ResolverKind         string           `json:"resolverKind,omitempty"`
	ResolverName         string           `json:"resolverName,omitempty"`
	ResolverOwner        string           `json:"resolverOwner,omitempty"`
	ResolvedAt           string           `json:"resolvedAt,omitempty"`
	CloserName           string           `json:"closerName,omitempty"`
	CloserKind           string           `json:"closerKind,omitempty"`
	CloserOwner          string           `json:"closerOwner,omitempty"`
	ClosedAt             string           `json:"closedAt,omitempty"`
	CreatedAt            string           `json:"createdAt"`
	UpdatedAt            string           `json:"updatedAt"`

	ModuleID   *uuid.UUID `json:"moduleId,omitempty"`
	ModuleName string     `json:"moduleName,omitempty"`
}

// BugInput creates or edits a bug. Empty version, requirement, task, and due
// clear those links on an edit.
type BugInput struct {
	copyOf      *BugChange
	ModuleID    *string // Omitted on edit keeps the old module. An empty string clears it.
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
// Sort is created, number, severity, priority, status, or updated. Defaults to created desc.
type BugFilter struct {
	Release            string
	ReleaseEnvironment string
	Resolver           string
	Confirmation       string
	FixedVersion       string
	ModuleID           string // A module UUID, "none" for unclassified, or empty for all.
	Search             string
	Status             string
	Severity           string
	Priority           string
	Kind               string
	Assignee           string
	Reporter           string
	Version            string
	Requirement        string
	Sort               string
	Order              string
	Open               bool
	Ledger             bool
	HasImage           bool
	Trash              bool
	Limit              int
	Offset             int
}

// BugChange is one row in a batch, with the version the caller last read.
type BugChange struct {
	Code       string `json:"code"`
	RowVersion int    `json:"rowVersion"`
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
	moduleID      *uuid.UUID
	versionID     *uuid.UUID
	requirementID *uuid.UUID
	taskID        *uuid.UUID
}

type bugNames struct {
	users  map[uuid.UUID]string
	agents map[uuid.UUID]string
	owners map[uuid.UUID]string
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
		var original storedb.Bug
		if in.copyOf != nil {
			// Take project and bug locks in the same order as conversion.
			if _, err := q.LockProject(ctx, m.Project.ID); err != nil {
				return err
			}
			original, err = sourceBug(ctx, q, m.Project.ID, *in.copyOf)
			if err != nil {
				return err
			}
			draft.steps, draft.kind, draft.severity, draft.priority = original.Steps, original.Kind, original.Severity, original.Priority
			draft.refs = bugRefs{moduleID: original.ModuleID, versionID: original.FoundVersionID, requirementID: original.RequirementID, taskID: original.TaskID}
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
			FoundVersionID: draft.refs.versionID, RequirementID: draft.refs.requirementID, ModuleID: draft.refs.moduleID, TaskID: draft.refs.taskID,
			AssigneeKind: kind, AssigneeUserID: userID, AssigneeAgentID: agentID,
			ReporterKind: *reporterKind, ReporterUserID: reporterUser, ReporterAgentID: reporterAgent, DueOn: draft.due,
		})
		if bugModuleReferenceError(err) {
			return invalid("body.moduleId", "unknown module")
		}
		if err != nil {
			return MapDBError(err, map[string]string{"bug_code_unique": "body.title", "bug_number_unique": "body.title"})
		}
		if in.copyOf != nil {
			if err := copyBugFiles(ctx, q, actor, original, "bug", row.ID); err != nil {
				return err
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "bug.reported", ObjectType: "bug", ObjectID: &row.ID,
			Label: bugLabel(row.Code, row.Title),
		}); err != nil {
			return err
		}
		if err := s.notifyBug(ctx, q, actor, row, "bug.assigned"); err != nil {
			return err
		}
		out, err = bugDetail(ctx, q, m, row)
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
		if in.ModuleID == nil {
			draft.refs.moduleID = row.ModuleID
		}
		updated, err := s.saveBug(ctx, q, actor, m, row, draft)
		if err != nil {
			return Bug{}, err
		}
		return bugDetail(ctx, q, m, updated)
	})
}

func (s *Service) saveBug(ctx context.Context, q *storedb.Queries, actor Actor, m membership, row storedb.Bug, draft bugDraft) (storedb.Bug, error) {
	if bugSame(row, draft) {
		return row, nil
	}
	updated, err := q.UpdateBug(ctx, storedb.UpdateBugParams{
		ID: row.ID, ProjectID: m.Project.ID, Version: row.Version,
		Title: draft.title, Steps: draft.steps, Severity: draft.severity, Priority: draft.priority, Kind: draft.kind,
		FoundVersionID: draft.refs.versionID, RequirementID: draft.refs.requirementID, ModuleID: draft.refs.moduleID, TaskID: draft.refs.taskID, DueOn: draft.due,
	})
	if bugModuleReferenceError(err) {
		return storedb.Bug{}, invalid("body.moduleId", "unknown module")
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Bug{}, s.staleBug(ctx, q, m.Project.ID, row.ID)
	}
	if err != nil {
		return storedb.Bug{}, err
	}
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &m.Project.ID, Action: "bug.updated", ObjectType: "bug", ObjectID: &row.ID, Label: bugLabel(row.Code, draft.title),
	}); err != nil {
		return storedb.Bug{}, err
	}
	return updated, nil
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
		out, err = bugDetail(ctx, q, m, row)
		if err != nil {
			return err
		}
		history, err := q.ListDeployments(ctx, storedb.ListDeploymentsParams{ProjectID: m.Project.ID, BugID: &row.ID, IncludeBugOnly: true})
		if err != nil {
			return err
		}
		out.ReleaseHistory = s.deploymentsFrom(history)
		return nil
	})
	return out, err
}

// ListBugs returns one page of bugs. The total counts every match, not just the page.
func (s *Service) ListBugs(ctx context.Context, actor Actor, project string, filter BugFilter) (Page[Bug], error) {
	limit, offset, err := page(filter.Limit, filter.Offset)
	if err != nil {
		return Page[Bug]{}, err
	}
	filter.Limit, filter.Offset = int(limit), int(offset)
	return s.matchingBugs(ctx, actor, project, filter)
}

// ExportBugs writes every matching bug as CSV. The list is not paged.
func (s *Service) ExportBugs(ctx context.Context, actor Actor, project string, filter BugFilter) (string, error) {
	filter.Limit, filter.Offset, filter.Ledger = 0, 0, false
	rows, err := s.matchingBugs(ctx, actor, project, filter)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("code,title,severity,priority,kind,status,resolution,assignee,reporter,requirement,version,due,updated,module,fixedVersion,confirmedBy,convertedRequirement\n")
	for _, item := range rows.Items {
		b.WriteString(strings.Join([]string{
			csvCell(item.Code), csvCell(item.Title), strconv.Itoa(item.Severity), strconv.Itoa(item.Priority),
			csvCell(item.Kind), csvCell(item.Status), csvCell(item.Resolution), csvCell(item.AssigneeName),
			csvCell(item.ReporterName), csvCell(item.Requirement), csvCell(item.Version), csvCell(item.DueOn),
			csvCell(item.UpdatedAt), csvCell(item.ModuleName), csvCell(item.FixedVersion), csvCell(item.ConfirmerName), csvCell(item.ConvertedRequirement),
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
		return bugDetail(ctx, q, m, updated)
	})
}

// AssignBugs assigns every bug in one transaction. One failure keeps the old assignees.
func (s *Service) AssignBugs(ctx context.Context, actor Actor, project string, items []BugChange, userID, agentID *uuid.UUID) (Page[Bug], error) {
	return s.batchBugs(ctx, actor, project, items, func(q *storedb.Queries, m membership, row storedb.Bug, item BugChange) (storedb.Bug, error) {
		return s.assignLoaded(ctx, q, actor, m, row, userID, agentID, item.RowVersion)
	})
}

// BugResolution is shared by individual and batch resolutions.
type BugResolution struct {
	Resolution   string     `json:"resolution"`
	DuplicateOf  string     `json:"duplicateOf,omitempty"`
	FixedVersion string     `json:"fixedVersion,omitempty"`
	fixedID      *uuid.UUID // Look up the version once per transaction, even for a batch.
}

// ResolveBug marks an active bug resolved and sends it back to the reporter.
func (s *Service) ResolveBug(ctx context.Context, actor Actor, project, code string, in BugResolution, rowVersion int) (Bug, error) {
	return s.withBug(ctx, actor, project, code, func(q *storedb.Queries, m membership, row storedb.Bug) (Bug, error) {
		updated, err := s.resolveLoaded(ctx, q, actor, m, row, &in, rowVersion)
		if err != nil {
			return Bug{}, err
		}
		return bugDetail(ctx, q, m, updated)
	})
}

// ResolveBugs resolves every bug in one transaction.
func (s *Service) ResolveBugs(ctx context.Context, actor Actor, project string, items []BugChange, in BugResolution) (Page[Bug], error) {
	return s.batchBugs(ctx, actor, project, items, func(q *storedb.Queries, m membership, row storedb.Bug, item BugChange) (storedb.Bug, error) {
		return s.resolveLoaded(ctx, q, actor, m, row, &in, item.RowVersion)
	})
}

// SetBugDeleted keeps the original status, links, comments and attachments intact.
func (s *Service) SetBugDeleted(ctx context.Context, actor Actor, project, code string, rowVersion int, deleted bool) error {
	if err := cleanRowVersion(rowVersion); err != nil {
		return err
	}
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionReportBug, false); err != nil {
			return err
		}
		row, err := q.LockBugForTrash(ctx, storedb.LockBugForTrashParams{ProjectID: m.Project.ID, Code: trim(code)})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if v := m.canTrashBug(humanReporter(m, row)); v != nil {
			return v
		}
		if row.Version != int32(rowVersion) || (row.DeletedAt != nil) == deleted {
			return ErrConflict
		}
		params := storedb.SetBugDeletedAtParams{ProjectID: m.Project.ID, ID: row.ID}
		action := "bug.restored"
		if deleted {
			now := s.Now()
			params.DeletedAt = &now
			action = "bug.deleted"
		}
		if err := q.SetBugDeletedAt(ctx, params); err != nil {
			return err
		}
		if err := s.refreshTarget(ctx, q, m.Project.ID, "bugs/"+row.Code); err != nil {
			return err
		}
		s.refreshDesk(q, row.AssigneeUserID, row.ResolvedBy)
		return s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: action, ObjectType: "bug", ObjectID: &row.ID, Label: bugLabel(row.Code, row.Title),
		})
	})
}

// CloseBug verifies a resolved bug through the human workflow.
func (s *Service) CloseBug(ctx context.Context, actor Actor, project, code string, rowVersion int) (Bug, error) {
	return s.withBug(ctx, actor, project, code, func(q *storedb.Queries, m membership, row storedb.Bug) (Bug, error) {
		updated, err := s.closeHuman(ctx, q, actor, m, row, rowVersion)
		if err != nil {
			return Bug{}, err
		}
		return bugDetail(ctx, q, m, updated)
	})
}

func (s *Service) closeHuman(ctx context.Context, q *storedb.Queries, actor Actor, m membership, row storedb.Bug, rowVersion int) (storedb.Bug, error) {
	if err := m.can(domain.ActionReportBug, false); err != nil {
		return storedb.Bug{}, err
	}
	if err := cleanRowVersion(rowVersion); err != nil {
		return storedb.Bug{}, err
	}
	if v := domain.CanCloseBug(m.Role, m.Agent, domain.BugStatus(row.Status), humanReporter(m, row)); v != nil {
		return storedb.Bug{}, v
	}
	if row.Version != int32(rowVersion) {
		return storedb.Bug{}, ErrConflict
	}
	return s.closeLoaded(ctx, q, actor, m.Project.ID, row.ID, row.Version, bugLabel(row.Code, row.Title), "")
}

func (s *Service) closeLoaded(ctx context.Context, q *storedb.Queries, actor Actor, projectID, id uuid.UUID, version int32, label, reason string) (storedb.Bug, error) {
	person, agent, err := actorIDs(actor)
	if err != nil {
		return storedb.Bug{}, err
	}
	now := s.Now()
	updated, err := q.CloseBug(ctx, storedb.CloseBugParams{
		ID: id, ProjectID: projectID, Version: version, ClosedBy: person, CloserAgentID: agent, ClosedAt: &now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return updated, s.staleBug(ctx, q, projectID, id)
	}
	if err != nil {
		return updated, err
	}
	activity := ActivityInput{ProjectID: &projectID, Action: "bug.closed", ObjectType: "bug", ObjectID: &id, Label: label}
	if reason != "" {
		activity.Detail = map[string]any{"reason": reason}
	}
	s.refreshDesk(q, updated.AssigneeUserID, updated.ResolvedBy)
	return updated, s.record(ctx, q, actor, activity)
}

// ReactivateBug opens a resolved or closed bug again and counts the activation.
func (s *Service) ReactivateBug(ctx context.Context, actor Actor, project, code, reason string, rowVersion int) (Bug, error) {
	return s.withBug(ctx, actor, project, code, func(q *storedb.Queries, m membership, row storedb.Bug) (Bug, error) {
		updated, err := s.reactivateLoaded(ctx, q, actor, m, row, reason, rowVersion)
		if err != nil {
			return Bug{}, err
		}
		return bugDetail(ctx, q, m, updated)
	})
}

func (s *Service) reactivateLoaded(ctx context.Context, q *storedb.Queries, actor Actor, m membership, row storedb.Bug, reason string, rowVersion int) (storedb.Bug, error) {
	reason = trim(reason)
	if utf8.RuneCountInString(reason) > 500 {
		return storedb.Bug{}, invalid("body.reason", "keep the reason under 500 characters")
	}
	if err := m.can(domain.ActionWorkTask, false); err != nil {
		return storedb.Bug{}, err
	}
	if v := domain.CanReactivateBug(domain.BugStatus(row.Status), reason); v != nil {
		return storedb.Bug{}, v
	}
	if err := cleanRowVersion(rowVersion); err != nil {
		return storedb.Bug{}, err
	}
	if row.Version != int32(rowVersion) {
		return storedb.Bug{}, ErrConflict
	}
	params := storedb.ReactivateBugParams{ID: row.ID, ProjectID: m.Project.ID, Version: row.Version}
	// Re-check the resolver, including the owner of an AI. Never route work to a disabled account.
	var member storedb.Member
	var err error
	if row.ResolverAgentID != nil {
		var active storedb.ListActiveAgentMembersRow
		active, err = activeAgentMember(ctx, q, m.Project.ID, *row.ResolverAgentID)
		member = active.Member
	} else if row.ResolvedBy != nil {
		member, err = q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: m.Project.ID, UserID: row.ResolvedBy})
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return storedb.Bug{}, err
	}
	if member.ID != uuid.Nil && domain.Allow(domain.Role(member.Role), member.AgentID != nil, false, domain.ActionWorkTask) == nil {
		params.AssigneeKind, params.AssigneeUserID, params.AssigneeAgentID = &member.Kind, member.UserID, member.AgentID
	}
	updated, err := q.ReactivateBug(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		return updated, s.staleBug(ctx, q, m.Project.ID, row.ID)
	}
	if err != nil {
		return updated, err
	}
	s.refreshDesk(q, row.AssigneeUserID, row.ResolvedBy)
	if err := s.notifyBug(ctx, q, actor, updated, "bug.reactivated"); err != nil {
		return updated, err
	}
	return updated, s.record(ctx, q, actor, ActivityInput{ProjectID: &m.Project.ID, Action: "bug.reactivated", ObjectType: "bug", ObjectID: &row.ID, Label: bugLabel(row.Code, row.Title), Detail: map[string]any{"reason": reason}})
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
		// Lock once in code order even when two reviewers select the same bugs in reverse.
		codes := make([]string, len(items))
		for i, item := range items {
			codes[i] = item.Code
		}
		locked, err := q.LockBugBatch(ctx, storedb.LockBugBatchParams{ProjectID: m.Project.ID, Codes: codes})
		if err != nil {
			return err
		}
		if len(locked) != len(items) {
			return ErrNotFound
		}
		byCode := make(map[string]int, len(locked))
		for i := range locked {
			byCode[locked[i].Code] = i
		}
		rows := make([]storedb.Bug, 0, len(items))
		for _, item := range items {
			updated, err := fn(q, m, locked[byCode[item.Code]], item)
			if err != nil {
				return err
			}
			rows = append(rows, updated)
		}
		out, err = bugViews(ctx, q, m, rows, false)
		return err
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
	s.refreshDesk(q, row.AssigneeUserID)
	return updated, s.notifyBug(ctx, q, actor, updated, "bug.assigned")
}

func (s *Service) resolveLoaded(ctx context.Context, q *storedb.Queries, actor Actor, m membership, row storedb.Bug, in *BugResolution, rowVersion int) (storedb.Bug, error) {
	if err := cleanRowVersion(rowVersion); err != nil {
		return storedb.Bug{}, err
	}
	if err := m.can(domain.ActionWorkTask, false); err != nil {
		return storedb.Bug{}, err
	}
	resolution, duplicate := trim(in.Resolution), trim(in.DuplicateOf)
	if v := domain.CanResolveBug(m.Role, m.Agent, domain.BugStatus(row.Status), resolution, duplicate != ""); v != nil {
		return storedb.Bug{}, v
	}
	if row.Version != int32(rowVersion) {
		return storedb.Bug{}, ErrConflict
	}
	if code := trim(in.FixedVersion); code != "" && in.fixedID == nil {
		if resolution != "fixed" {
			return storedb.Bug{}, invalid("body.fixedVersion", "only fixed bugs have a fix version")
		}
		v, err := q.GetVersionByCode(ctx, storedb.GetVersionByCodeParams{ProjectID: m.Project.ID, Code: code})
		if errors.Is(err, pgx.ErrNoRows) {
			return storedb.Bug{}, invalid("body.fixedVersion", "unknown version")
		}
		if err != nil {
			return storedb.Bug{}, err
		}
		in.fixedID = &v.ID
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
	reporterKind := &row.ReporterKind
	if row.ReporterKind == "external" {
		reporterKind = nil
	}
	updated, err := q.ResolveBug(ctx, storedb.ResolveBugParams{
		ID: row.ID, ProjectID: m.Project.ID, Version: row.Version,
		FixedVersionID: in.fixedID, Resolution: resolution, DuplicateOf: dup, ResolvedBy: resolvedBy, ResolvedAt: &now,
		ResolverKind: &kind, ResolverAgentID: resolverAgent,
		AssigneeKind: reporterKind, AssigneeUserID: row.ReporterUserID, AssigneeAgentID: row.ReporterAgentID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Bug{}, s.staleBug(ctx, q, m.Project.ID, row.ID)
	}
	if err != nil {
		return storedb.Bug{}, err
	}
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &m.Project.ID, Action: "bug.resolved", ObjectType: "bug", ObjectID: &row.ID,
		Label: bugLabel(row.Code, row.Title), Detail: map[string]any{"resolution": resolution, "fixedVersion": trim(in.FixedVersion)},
	}); err != nil {
		return storedb.Bug{}, err
	}
	s.refreshDesk(q, row.AssigneeUserID, updated.ResolvedBy, m.AgentOwnerID)
	return updated, s.notifyBug(ctx, q, actor, updated, "bug.resolved")
}

func (s *Service) notifyBug(ctx context.Context, q *storedb.Queries, actor Actor, row storedb.Bug, event string) error {
	return s.deliver(ctx, q, actor, row.ProjectID, event, row.Code+" "+row.Title, "bugs/"+row.Code, assigned(row.AssigneeUserID, row.AssigneeAgentID))
}

func (s *Service) matchingBugs(ctx context.Context, actor Actor, project string, filter BugFilter) (Page[Bug], error) {
	query, err := cleanBugFilter(actor, filter)
	if err != nil {
		return Page[Bug]{}, err
	}
	var out Page[Bug]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		query.ProjectID = m.Project.ID
		if filter.Trash {
			if v := m.canTrashBug(true); v != nil {
				return v
			}
			query.Trash = true
			if m.canTrashBug(false) != nil {
				query.TrashOwner = &actor.UserID
			}
		}
		rows, err := q.FilterBugs(ctx, query)
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			out.Total = int(rows[0].Total)
		} else if query.PageOffset > 0 {
			// A window count has no carrier on an empty page.
			query.PageOffset, query.PageSize = 0, 1
			first, err := q.FilterBugs(ctx, query)
			if err != nil {
				return err
			}
			if len(first) > 0 {
				out.Total = int(first[0].Total)
			}
		}
		bugs := make([]storedb.Bug, len(rows))
		for i := range rows {
			bugs[i] = rows[i].Bug
		}
		out.Items, err = bugViews(ctx, q, m, bugs, false)
		if err != nil || !query.Ledger {
			return err
		}
		for i, row := range rows {
			out.Items[i].Steps = row.Bug.Steps
			out.Items[i].LatestComment = row.LatestComment
			out.Items[i].AttachmentCount = row.AttachmentCount
			out.Items[i].ImageIDs = row.ImageIds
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
	if in.ModuleID != nil && *in.ModuleID != "" {
		id, err := uuid.Parse(*in.ModuleID)
		if err != nil {
			return bugDraft{}, invalid("body.moduleId", "unknown module")
		}
		refs.moduleID = &id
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

func bugDetail(ctx context.Context, q *storedb.Queries, m membership, row storedb.Bug) (Bug, error) {
	views, err := bugViews(ctx, q, m, []storedb.Bug{row}, true)
	if err != nil {
		return Bug{}, err
	}
	return views[0], nil
}

// Read only references for the current page, once per list or batch.
func bugViews(ctx context.Context, q *storedb.Queries, m membership, rows []storedb.Bug, full bool) ([]Bug, error) {
	views := make([]Bug, len(rows))
	if len(rows) == 0 {
		return views, nil
	}
	members, err := q.ListProjectMembers(ctx, m.Project.ID)
	if err != nil {
		return nil, err
	}
	users, agents := assigneeMaps(members)
	names := bugNames{users: users, agents: agents, owners: make(map[uuid.UUID]string)}
	for _, member := range members {
		if member.AgentID != nil {
			names.owners[*member.AgentID] = member.OwnerName
		}
	}
	ids := make([]uuid.UUID, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	refs, err := q.BugReferences(ctx, storedb.BugReferencesParams{ProjectID: m.Project.ID, Ids: ids})
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]storedb.BugReferencesRow, len(refs))
	for _, r := range refs {
		byID[r.ID] = r
	}
	for i, row := range rows {
		ref := byID[row.ID]
		views[i] = presentBug(m, row, names, ref)
		if full {
			views[i].Steps = row.Steps
			views[i].StepsHTML, err = render.HTML(row.Steps)
			if err != nil {
				return nil, err
			}
		}
	}
	return views, attachBugReleases(ctx, q, ids, views)
}

func presentBug(m membership, row storedb.Bug, names bugNames, ref storedb.BugReferencesRow) Bug {
	assigneeName, assigneeID := partyName(names, row.AssigneeUserID, row.AssigneeAgentID)
	reporterName, reporterID := partyName(names, row.ReporterUserID, row.ReporterAgentID)
	if row.ExternalReporter != "" {
		reporterName = row.ExternalReporter
	}
	assigneeOwner := partyOwner(names, row.AssigneeAgentID)
	reporterOwner := partyOwner(names, row.ReporterAgentID)
	assigneeKind := ""
	if row.AssigneeKind != nil {
		assigneeKind = *row.AssigneeKind
	} else if row.ExternalAssignee != "" {
		assigneeKind, assigneeName = "external", row.ExternalAssignee
	}
	resolverKind, resolver, resolverOwner := "", "", ""
	if row.ResolverKind != nil && *row.ResolverKind == string(KindAgent) && row.ResolverAgentID != nil {
		resolverKind = string(KindAgent)
		resolver = names.agents[*row.ResolverAgentID]
		resolverOwner = names.owners[*row.ResolverAgentID]
	} else if row.ResolvedBy != nil {
		resolverKind = string(KindHuman)
		resolver = names.users[*row.ResolvedBy]
	} else if row.ExternalResolver != "" {
		resolverKind, resolver = "external", row.ExternalResolver
	}
	confirmer, _ := partyName(names, row.ConfirmedBy, row.ConfirmerAgentID)
	closer, _ := partyName(names, row.ClosedBy, row.CloserAgentID)
	closerKind := ""
	if row.CloserAgentID != nil {
		closerKind = string(KindAgent)
	} else if row.ClosedBy != nil {
		closerKind = string(KindHuman)
	} else if row.ExternalCloser != "" {
		closerKind, closer = "external", row.ExternalCloser
	}
	actions := bugActions(m, row)
	return Bug{
		ImportSource: row.ImportSource, ExternalID: row.ExternalID,
		ID: row.ID, Code: row.Code, Title: row.Title, ModuleID: row.ModuleID, ModuleName: ref.ModuleName,
		Severity: int(row.Severity), Priority: int(row.Priority), Kind: row.Kind, Status: row.Status,
		ConfirmedAt: stamp(row.ConfirmedAt), ConfirmerName: confirmer, FixedVersion: ref.FixedVersion, ConvertedRequirement: ref.ConvertedRequirement,
		Resolution: row.Resolution, DuplicateOf: ref.DuplicateCode, Version: ref.VersionCode, Sprint: ref.SprintCode, Requirement: ref.RequirementCode, Task: ref.TaskCode, SourceCase: ref.CaseCode,
		AssigneeKind: assigneeKind, AssigneeName: assigneeName, AssigneeOwner: assigneeOwner, AssigneeID: assigneeID,
		ReporterKind: row.ReporterKind, ReporterName: reporterName, ReporterOwner: reporterOwner, ReporterID: reporterID,
		DueOn: formatDate(row.DueOn), Activations: int(row.Activations), RowVersion: int(row.Version),
		AllowedActions: actions, ResolverKind: resolverKind, ResolverName: resolver, ResolverOwner: resolverOwner,
		ResolvedAt: stamp(row.ResolvedAt),
		CloserName: closer, CloserKind: closerKind, CloserOwner: partyOwner(names, row.CloserAgentID), ClosedAt: stamp(row.ClosedAt),
		CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: row.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func (m membership) canTrashBug(reporter bool) *domain.Violation {
	if m.Agent {
		return domain.AllowDelegation(m.Role, m.AgentGrants.DeleteBugs)
	}
	return domain.CanTrashBug(m.Role, m.Agent, reporter)
}

func bugActions(m membership, row storedb.Bug) []string {
	out := []string{}
	canTrash := m.canTrashBug(humanReporter(m, row)) == nil
	if row.DeletedAt != nil {
		if canTrash {
			out = append(out, "restore")
		}
		return m.shown(out)
	}
	if canTrash {
		out = append(out, "delete")
	}
	status := domain.BugStatus(row.Status)
	if domain.CanReleaseBug(m.Role, m.Agent, status, row.Resolution) == nil {
		out = append(out, "release")
	}
	if domain.CanConfirmBug(m.Role, status, row.ConfirmedAt != nil) == nil {
		out = append(out, "confirm")
	}
	if m.can(domain.ActionReportBug, false) == nil {
		out = append(out, "copy")
	}
	if row.ConvertedRequirementID == nil && m.can(domain.ActionPlan, false) == nil {
		out = append(out, "convert")
	}
	if m.can(domain.ActionReportBug, false) == nil && domain.CanEditBug(status) == nil {
		out = append(out, "edit")
	}
	if m.can(domain.ActionWorkTask, false) == nil && domain.CanAssignBug(status, true) == nil {
		out = append(out, "assign")
	}
	if domain.CanResolveBug(m.Role, m.Agent, status, "fixed", false) == nil {
		out = append(out, "resolve")
	}
	if m.delegatedClosure(domain.CloseBug, row.Status) || domain.CanCloseBug(m.Role, m.Agent, status, humanReporter(m, row)) == nil {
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

func cleanBugFilter(actor Actor, filter BugFilter) (storedb.FilterBugsParams, error) {
	var query storedb.FilterBugsParams
	status := trim(filter.Status)
	switch status {
	case "", "active", "resolved", "closed":
	default:
		return query, invalid("query.status", "unknown status")
	}
	severity, err := parseRankFilter(filter.Severity, "query.severity")
	if err != nil {
		return query, err
	}
	priority, err := parseRankFilter(filter.Priority, "query.priority")
	if err != nil {
		return query, err
	}
	kind := trim(filter.Kind)
	if kind != "" {
		if _, err := cleanBugKind(kind); err != nil {
			return query, invalid("query.kind", "unknown kind")
		}
	}
	sortKey := trim(filter.Sort)
	if sortKey == "" {
		sortKey = "created"
	}
	switch sortKey {
	case "created", "number", "severity", "priority", "status", "updated":
	default:
		return query, invalid("query.sort", "unknown sort")
	}
	order := strings.ToLower(trim(filter.Order))
	if order == "" {
		order = "desc"
	}
	if order != "asc" && order != "desc" {
		return query, invalid("query.order", "order must be asc or desc")
	}
	query.Assignee, query.AssigneeKind, err = bugParty(actor, filter.Assignee, "query.assignee")
	if err != nil {
		return query, err
	}
	query.Reporter, query.ReporterKind, err = bugParty(actor, filter.Reporter, "query.reporter")
	if err != nil {
		return query, err
	}
	switch filter.ModuleID {
	case "":
	case "none":
		query.Unclassified = true
	default:
		id, err := uuid.Parse(filter.ModuleID)
		if err != nil {
			return query, invalid("query.moduleId", "use a module id or none")
		}
		query.ModuleID = &id
	}
	query.FixedVersion, query.Confirmation = trim(filter.FixedVersion), trim(filter.Confirmation)
	query.ReleaseFilter = trim(filter.Release)
	switch query.ReleaseFilter {
	case "", "published", "unpublished", "unnecessary", "waiting", "verifiable", "preproduction":
	default:
		return query, invalid("query.release", "unknown release filter")
	}
	if filter.ReleaseEnvironment != "" {
		id, err := uuid.Parse(filter.ReleaseEnvironment)
		if err != nil {
			return query, invalid("query.releaseEnvironment", "choose an environment")
		}
		query.ReleaseEnvironment = &id
	}
	query.Resolver, _, err = bugParty(actor, filter.Resolver, "query.resolver")
	if err != nil {
		return query, err
	}
	if query.Confirmation != "" && query.Confirmation != "pending" && query.Confirmation != "confirmed" {
		return query, invalid("query.confirmation", "choose pending or confirmed")
	}
	query.Ledger = filter.Ledger && !filter.Trash
	query.HasImage = filter.HasImage
	query.Status, query.Kind, query.OpenOnly = status, kind, filter.Open
	query.Severity, query.Priority = int32(severity), int32(priority)
	query.VersionCode, query.ReqCode, query.Search = trim(filter.Version), trim(filter.Requirement), trim(filter.Search)
	query.SortKey, query.Direction = sortKey, 1
	if order == "desc" {
		query.Direction = -1
	}
	query.PageSize, query.PageOffset = int32(filter.Limit), int32(filter.Offset)
	return query, nil
}

func bugParty(actor Actor, value, location string) (*uuid.UUID, string, error) {
	value = trim(value)
	if value == "" {
		return nil, "", nil
	}
	if value == "me" {
		if actor.Kind == KindAgent {
			return &actor.AgentID, string(actor.Kind), nil
		}
		return &actor.UserID, string(actor.Kind), nil
	}
	id, err := uuid.Parse(value)
	if err != nil {
		return nil, "", invalid(location, "use me or a member id")
	}
	return &id, "", nil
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
	seen := make(map[string]bool, len(items))
	for i, item := range items {
		if err := cleanRowVersion(item.RowVersion); err != nil {
			return nil, err
		}
		item.Code = strings.ToUpper(trim(item.Code))
		if seen[item.Code] {
			return nil, invalid("body.items", "choose each bug only once")
		}
		seen[item.Code] = true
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
		sameID(row.TaskID, draft.refs.taskID) && sameID(row.ModuleID, draft.refs.moduleID)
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
