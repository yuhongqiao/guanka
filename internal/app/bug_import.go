package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// BugImportConflict describes a failed import without exposing preview contents.
type BugImportConflict struct {
	Reason string
}

func (e *BugImportConflict) Error() string { return e.Reason }
func (e *BugImportConflict) Unwrap() error { return ErrConflict }

// Never guess an account by display name. Only an explicit project user gets ownership.
type ImportPerson struct {
	UserID *uuid.UUID `json:"userId,omitempty" jsonschema:"Project userId from list_members; omit name"`
	Name   string     `json:"name,omitempty" jsonschema:"Original display name without a local account; omit userId"`
}

type BugImportItem struct {
	domain.BugHistory
	ExternalID  string       `json:"externalId" jsonschema:"Stable issue ID in the source system"`
	Bug         string       `json:"bug,omitempty" jsonschema:"For backfill only: local BUG code. Must also supply rowVersion."`
	RowVersion  int          `json:"rowVersion,omitempty"`
	Reporter    ImportPerson `json:"reporter"`
	Assignee    ImportPerson `json:"assignee" jsonschema:"Original owner, even for closed bugs; use {} for unassigned"`
	Resolver    ImportPerson `json:"resolver,omitempty"`
	Closer      ImportPerson `json:"closer,omitempty"`
	ModuleID    *uuid.UUID   `json:"moduleId,omitempty" jsonschema:"Existing module in this project; omit moduleName"`
	ModuleName  string       `json:"moduleName,omitempty" jsonschema:"Match by name or create on confirmation; omit both module fields to preserve existing"`
	Title       string       `json:"title,omitempty" jsonschema:"Required for new bugs. For backfill omit or match the current title exactly."`
	Steps       string       `json:"steps,omitempty" jsonschema:"Markdown for new bugs only"`
	Severity    int          `json:"severity,omitempty" jsonschema:"New bugs only, 1-4"`
	Priority    int          `json:"priority,omitempty" jsonschema:"New bugs only, 1-4"`
	Kind        string       `json:"kind,omitempty" jsonschema:"New bugs only"`
	Version     string       `json:"version,omitempty" jsonschema:"Found version code, new bugs only"`
	Requirement string       `json:"requirement,omitempty" jsonschema:"Local requirement code, new bugs only"`
	Task        string       `json:"task,omitempty" jsonschema:"Local task reference, new bugs only"`
	DueOn       string       `json:"dueOn,omitempty" jsonschema:"YYYY-MM-DD, new bugs only"`
}

type BugImportInput struct {
	Source    string          `json:"source,omitempty" jsonschema:"Stable source namespace, e.g. zentao. Required for preview."`
	Reason    string          `json:"reason,omitempty" jsonschema:"Required import rationale, including source evidence for closed bugs"`
	Items     []BugImportItem `json:"items,omitempty"`
	PreviewID *uuid.UUID      `json:"previewId,omitempty"`
	Confirm   bool            `json:"confirm,omitempty"`
}

type BugImportRow struct {
	ExternalID     string `json:"externalId"`
	Action         string `json:"action"`
	Code           string `json:"code,omitempty"`
	RowVersion     int    `json:"rowVersion,omitempty"`
	Title          string `json:"title"`
	PreviousStatus string `json:"previousStatus,omitempty"`
	Status         string `json:"status"`
	Resolution     string `json:"resolution,omitempty"`
	DuplicateOf    string `json:"duplicateOf,omitempty"`
	FixedVersion   string `json:"fixedVersion,omitempty"`
	Reporter       string `json:"reporter,omitempty"`
	ReporterUserID string `json:"reporterUserId,omitempty"`
	Assignee       string `json:"assignee,omitempty"`
	AssigneeUserID string `json:"assigneeUserId,omitempty"`
	Resolver       string `json:"resolver,omitempty"`
	ResolverUserID string `json:"resolverUserId,omitempty"`
	Closer         string `json:"closer,omitempty"`
	CloserUserID   string `json:"closerUserId,omitempty"`
	CreatedAt      string `json:"createdAt,omitempty"`
	ResolvedAt     string `json:"resolvedAt,omitempty"`
	ClosedAt       string `json:"closedAt,omitempty"`
	ModuleID       string `json:"moduleId,omitempty"`
	ModuleName     string `json:"moduleName,omitempty"`
	CreateModule   bool   `json:"createModule,omitempty"`
}

type BugImportResult struct {
	Source    string         `json:"source"`
	Reason    string         `json:"reason"`
	Items     []BugImportRow `json:"items"`
	Committed bool           `json:"committed"`
	PreviewID *uuid.UUID     `json:"previewId,omitempty"`
	ExpiresAt *time.Time     `json:"expiresAt,omitempty"`
}

type bugImportPlan struct {
	Input BugImportInput
	Rows  []BugImportRow
}

// ImportBugs commits only a saved, single-use preview for this project and agent.
// Rebuild its plan under the project lock before writing any rows.
func (s *Service) ImportBugs(ctx context.Context, actor Actor, project string, in BugImportInput) (BugImportResult, error) {
	var out BugImportResult
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.lockIntake(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if !m.Agent {
			return forbid("historical import requires a delegated agent")
		}
		if v := m.AgentGrants.AllowBugImport(m.Role, false); v != nil {
			return v
		}
		if in.Confirm != (in.PreviewID != nil) || (in.Confirm && (in.Items != nil || in.Source != "" || in.Reason != "")) {
			return invalid("previewId", "preview with source, reason and items; confirm with only previewId and confirm=true")
		}
		plan := bugImportPlan{Input: in}
		if in.Confirm {
			raw, err := q.TakeBugImportPreview(ctx, storedb.TakeBugImportPreviewParams{
				ID: *in.PreviewID, ProjectID: m.Project.ID, AgentID: actor.AgentID, AsOf: s.Now(),
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return &BugImportConflict{"PREVIEW_UNAVAILABLE: expired, already used, replaced, revoked or not owned by this agent"}
			}
			if err != nil {
				return err
			}
			plan = bugImportPlan{}
			if err = json.Unmarshal(raw, &plan); err != nil {
				return err
			}
		}
		req := &plan.Input
		req.Source = strings.ToLower(trim(req.Source))
		req.Reason = trim(req.Reason)
		if !importLabel(req.Source, 64) || len(req.Items) < 1 || len(req.Items) > 100 {
			return invalid("items", "supply a source (1-64 characters) and 1-100 bugs")
		}
		if req.Reason == "" || utf8.RuneCountInString(req.Reason) > 1000 || strings.ContainsRune(req.Reason, 0) {
			return invalid("reason", "provide the import rationale and any closure evidence (1-1000 characters)")
		}
		rows, changes, err := s.planBugImport(ctx, q, actor, m, *req)
		if err != nil {
			return err
		}
		out = BugImportResult{Source: req.Source, Reason: req.Reason, Items: rows}
		if !in.Confirm {
			plan.Rows = rows
			raw, err := json.Marshal(plan)
			if err != nil {
				return err
			}
			now := s.Now()
			expires := now.Add(10 * time.Minute)
			ids, codes := make([]string, 0, len(rows)), make([]string, 0, len(rows))
			for _, row := range rows {
				ids = append(ids, row.ExternalID)
				if row.Code != "" {
					codes = append(codes, row.Code)
				}
			}
			if err := q.PruneBugImportPreviews(ctx, storedb.PruneBugImportPreviewsParams{
				ProjectID: m.Project.ID, AgentID: actor.AgentID, AsOf: now,
				Source: req.Source, ExternalIds: ids, BugCodes: codes,
			}); err != nil {
				return err
			}
			id, err := q.SaveBugImportPreview(ctx, storedb.SaveBugImportPreviewParams{
				ProjectID: m.Project.ID, AgentID: actor.AgentID, Plan: raw, ExpiresAt: expires,
				Source: req.Source, ExternalIds: ids, BugCodes: codes, MaxPending: 10,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return invalid("items", "10 pending import batches; confirm reviewed batches or wait for expiry before previewing more")
			}
			out.PreviewID, out.ExpiresAt = &id, &expires
			return err
		}
		if !slices.Equal(rows, plan.Rows) {
			return &BugImportConflict{"PLAN_CHANGED: targets, people or module mappings changed after preview"}
		}
		if err = s.applyBugImport(ctx, q, actor, m.Project.ID, &out, changes); err != nil {
			return err
		}
		out.Committed = true
		return nil
	})
	if err != nil {
		return BugImportResult{}, err
	}
	return out, nil
}

func importLabel(s string, max int) bool {
	return s != "" && utf8.RuneCountInString(s) <= max && strings.IndexFunc(s, unicode.IsControl) < 0
}

func importItemError(i int, err error) error {
	var ve *ValidationError
	if errors.As(err, &ve) {
		for j, f := range ve.Fields {
			ve.Fields[j].Location = fmt.Sprintf("items[%d].%s", i, strings.TrimPrefix(f.Location, "body."))
		}
	}
	return err
}

type bugHistoryChange struct {
	history storedb.SetBugHistoryParams
	draft   bugDraft
}

// Lookup by project and immutable source key, never by title. Trash reserves the key too.
func (s *Service) planBugImport(ctx context.Context, q *storedb.Queries, actor Actor, m membership, in BugImportInput) ([]BugImportRow, []bugHistoryChange, error) {
	p := m.Project.ID
	targets := storedb.GetBugImportTargetsParams{ProjectID: p, ImportSource: in.Source, Codes: []string{}}
	ids, codes := map[string]bool{}, map[string]bool{}
	for i := range in.Items {
		b := &in.Items[i]
		b.ExternalID = trim(b.ExternalID)
		b.Bug = strings.ToUpper(trim(b.Bug))
		b.ModuleName = trim(b.ModuleName)
		b.DuplicateOf = strings.ToUpper(trim(b.DuplicateOf))
		b.FixedVersion = trim(b.FixedVersion)
		if b.DuplicateOf != "" {
			targets.Codes = append(targets.Codes, b.DuplicateOf)
		}
		if !importLabel(b.ExternalID, 128) || ids[b.ExternalID] || codes[b.Bug] {
			return nil, nil, invalid(fmt.Sprintf("items[%d]", i), "use a unique externalId (1-128 characters) and at most one row per local bug")
		}
		ids[b.ExternalID] = true
		targets.ExternalIds = append(targets.ExternalIds, b.ExternalID)
		if b.Bug != "" {
			if err := cleanRowVersion(b.RowVersion); err != nil {
				return nil, nil, importItemError(i, err)
			}
			codes[b.Bug] = true
			targets.Codes = append(targets.Codes, b.Bug)
		} else if b.RowVersion != 0 {
			return nil, nil, invalid(fmt.Sprintf("items[%d].rowVersion", i), "only backfill uses rowVersion")
		}
	}
	existing, err := q.GetBugImportTargets(ctx, targets)
	if err != nil {
		return nil, nil, err
	}
	byCode := map[string]storedb.GetBugImportTargetsRow{}
	byID := map[string]storedb.GetBugImportTargetsRow{}
	for _, b := range existing {
		byCode[b.Code] = b
		if b.ImportSource == in.Source {
			byID[b.ExternalID] = b
		}
	}
	members, err := q.ListProjectMembers(ctx, p)
	if err != nil {
		return nil, nil, err
	}
	people := map[uuid.UUID]storedb.ListProjectMembersRow{}
	for _, member := range members {
		if member.UserID != nil {
			people[*member.UserID] = member
		}
	}
	modules, err := q.ListBugModules(ctx, p)
	if err != nil {
		return nil, nil, err
	}
	byName := map[string]storedb.BugModule{}
	byModule := map[uuid.UUID]storedb.BugModule{}
	for _, mod := range modules {
		byName[strings.ToLower(mod.Name)] = mod
		byModule[mod.ID] = mod
	}
	rows := make([]BugImportRow, len(in.Items))
	changes := make([]bugHistoryChange, len(in.Items))
	for i, b := range in.Items {
		field := fmt.Sprintf("items[%d]", i)
		target, found := byCode[b.Bug]
		linked, bound := byID[b.ExternalID]
		if target.DeletedAt != nil || linked.DeletedAt != nil {
			return nil, nil, &BugImportConflict{"IN_TRASH " + field + ": target or source ID is reserved in the recycle bin"}
		}
		if b.Bug == "" && bound {
			rows[i] = BugImportRow{ExternalID: b.ExternalID, Action: "skip", Code: linked.Code, Title: linked.Title, RowVersion: int(linked.Version), Status: linked.Status}
			continue
		}
		if v := m.AgentGrants.AllowBugImport(m.Role, b.Status == "closed" || target.Status == "closed"); v != nil {
			return nil, nil, v
		}
		if msg := b.BugHistory.Validate(s.Now()); msg != "" {
			return nil, nil, invalid(field, msg)
		}
		row := &rows[i]
		*row = BugImportRow{ExternalID: b.ExternalID, Action: "create", Status: b.Status, Resolution: b.Resolution, CreatedAt: stamp(&b.CreatedAt), ResolvedAt: stamp(b.ResolvedAt), ClosedAt: stamp(b.ClosedAt)}
		h := &changes[i].history
		*h = storedb.SetBugHistoryParams{ProjectID: p, ImportSource: in.Source, ExternalID: b.ExternalID, ImportAgentID: &actor.AgentID, CreatedAt: b.CreatedAt, Status: b.Status, Resolution: b.Resolution, ResolvedAt: b.ResolvedAt, ClosedAt: b.ClosedAt}
		if b.Bug != "" {
			if !found {
				return nil, nil, ErrNotFound
			}
			if int(target.Version) != b.RowVersion {
				return nil, nil, &BugImportConflict{fmt.Sprintf("ROW_VERSION_CHANGED %s: expected %d, current %d", field, b.RowVersion, target.Version)}
			}
			if (bound && linked.ID != target.ID) || (target.ExternalID != "" && !bound) {
				return nil, nil, &BugImportConflict{"SOURCE_MISMATCH " + field + ": source and externalId do not match the bound bug"}
			}
			if !bound && target.ReporterAgentID == nil {
				return nil, nil, forbid("backfill only AI-reported bugs or matching historical records")
			}
			if (b.Title != "" && b.Title != target.Title) || b.Steps != "" || b.Severity != 0 || b.Priority != 0 || b.Kind != "" || b.Version != "" || b.Requirement != "" || b.Task != "" || b.DueOn != "" {
				return nil, nil, invalid(field, "backfill preserves existing title, body, classification, links and due date; omit new-bug fields")
			}
			row.Action, row.Code, row.Title, row.RowVersion, row.PreviousStatus = "backfill", target.Code, target.Title, b.RowVersion, target.Status
			h.ID, h.Version = target.ID, target.Version
			if b.Resolution == "fixed" {
				h.FixedVersionID = target.FixedVersionID
			}
		} else {
			d, err := s.cleanBug(ctx, q, p, BugInput{Title: b.Title, Steps: b.Steps, Severity: b.Severity, Priority: b.Priority, Kind: b.Kind, Version: b.Version, Requirement: b.Requirement, Task: b.Task, DueOn: b.DueOn})
			if err != nil {
				return nil, nil, importItemError(i, err)
			}
			changes[i].draft = d
			row.Title = d.title
		}
		if err := mapImportPeople(field, b, people, row, h); err != nil {
			return nil, nil, err
		}
		if b.ModuleName != "" {
			if b.ModuleID != nil || !validModuleName(b.ModuleName) {
				return nil, nil, invalid(field+".moduleName", "use one module name up to 40 characters or an existing moduleId")
			}
			if mod, ok := byName[strings.ToLower(b.ModuleName)]; ok {
				b.ModuleID = &mod.ID
			} else {
				row.CreateModule = true
				row.ModuleName = b.ModuleName
			}
		} else if b.ModuleID == nil {
			b.ModuleID = target.ModuleID
		}
		if b.ModuleID != nil {
			mod, ok := byModule[*b.ModuleID]
			if !ok {
				return nil, nil, invalid(field+".moduleId", "choose a module in this project")
			}
			h.ModuleID = &mod.ID
			row.ModuleID, row.ModuleName = mod.ID.String(), mod.Name
		}
		if b.FixedVersion != "" {
			v, err := q.GetVersionByCode(ctx, storedb.GetVersionByCodeParams{ProjectID: p, Code: b.FixedVersion})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, nil, invalid(field+".fixedVersion", "unknown version")
			}
			if err != nil {
				return nil, nil, err
			}
			h.FixedVersionID, row.FixedVersion = &v.ID, v.Code
		}
		if b.DuplicateOf != "" {
			other, ok := byCode[b.DuplicateOf]
			if !ok || other.DeletedAt != nil || other.ID == target.ID {
				return nil, nil, invalid(field+".duplicateOf", "choose another existing bug in this project")
			}
			h.DuplicateOf, row.DuplicateOf = &other.ID, other.Code
		}
	}
	return rows, changes, nil
}

func mapImportPeople(field string, b BugImportItem, people map[uuid.UUID]storedb.ListProjectMembersRow, row *BugImportRow, h *storedb.SetBugHistoryParams) error {
	human := string(KindHuman)
	h.ReporterKind = "external"
	for _, role := range []struct {
		key                       string
		person                    ImportPerson
		allowed                   bool
		display, external, userID *string
	}{
		{"reporter", b.Reporter, true, &row.Reporter, &h.ExternalReporter, &row.ReporterUserID},
		{"assignee", b.Assignee, true, &row.Assignee, &h.ExternalAssignee, &row.AssigneeUserID},
		{"resolver", b.Resolver, b.ResolvedAt != nil, &row.Resolver, &h.ExternalResolver, &row.ResolverUserID},
		{"closer", b.Closer, b.ClosedAt != nil, &row.Closer, &h.ExternalCloser, &row.CloserUserID},
	} {
		name, id := trim(role.person.Name), role.person.UserID
		if name == "" && id == nil && role.key != "reporter" {
			continue
		}
		if !role.allowed {
			return invalid(field+"."+role.key, "person does not match the issue status")
		}
		if id == nil {
			if !importLabel(name, 100) {
				return invalid(field+"."+role.key, "provide a project userId or a historical name up to 100 characters")
			}
			*role.external, *role.display = name, name
			continue
		}
		member, ok := people[*id]
		if !ok || name != "" || (role.key == "assignee" && b.Status == "active" && !memberActive(member)) {
			return invalid(field+"."+role.key, "choose a project userId without a name; active owners must be active members")
		}
		*role.userID, *role.display = id.String(), member.DisplayName
	}
	h.ReporterUserID, h.AssigneeUserID = b.Reporter.UserID, b.Assignee.UserID
	h.ResolvedBy, h.ClosedBy = b.Resolver.UserID, b.Closer.UserID
	if h.ReporterUserID != nil {
		h.ReporterKind = human
	}
	if h.AssigneeUserID != nil {
		h.AssigneeKind = &human
	}
	if h.ResolvedBy != nil {
		h.ResolverKind = &human
	}
	return nil
}

func (s *Service) applyBugImport(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, out *BugImportResult, changes []bugHistoryChange) error {
	var count, number int32
	for _, row := range out.Items {
		if row.Action == "create" {
			count++
		}
	}
	if count > 0 {
		last, err := q.ReserveBugNumbers(ctx, storedb.ReserveBugNumbersParams{ProjectID: projectID, Amount: count})
		if err != nil {
			return err
		}
		number = last - count
	}
	created := map[string]BugModule{}
	for i, change := range changes {
		row := &out.Items[i]
		if row.Action == "skip" {
			continue
		}
		h := change.history
		if row.CreateModule {
			key := strings.ToLower(row.ModuleName)
			mod, ok := created[key]
			if !ok {
				var err error
				mod, err = s.createBugModule(ctx, q, actor, h.ProjectID, row.ModuleName)
				if err != nil {
					return err
				}
				created[key] = mod
			}
			h.ModuleID = &mod.ID
			row.ModuleID, row.ModuleName = mod.ID.String(), mod.Name
		}
		var err error
		if row.Action == "create" {
			number++
			d := change.draft
			var saved storedb.InsertHistoricalBugRow
			saved, err = q.InsertHistoricalBug(ctx, storedb.InsertHistoricalBugParams{
				ProjectID: projectID, Number: number, Code: bugCode(number), Title: d.title, Steps: d.steps, Severity: d.severity, Priority: d.priority, Kind: d.kind,
				FoundVersionID: d.refs.versionID, RequirementID: d.refs.requirementID, TaskID: d.refs.taskID, DueOn: d.due, ModuleID: h.ModuleID,
				ImportSource: h.ImportSource, ExternalID: h.ExternalID, ImportAgentID: h.ImportAgentID, CreatedAt: h.CreatedAt,
				ReporterKind: h.ReporterKind, ReporterUserID: h.ReporterUserID, ExternalReporter: h.ExternalReporter,
				AssigneeKind: h.AssigneeKind, AssigneeUserID: h.AssigneeUserID, ExternalAssignee: h.ExternalAssignee,
				Status: h.Status, Resolution: h.Resolution, DuplicateOf: h.DuplicateOf, FixedVersionID: h.FixedVersionID,
				ResolvedAt: h.ResolvedAt, ResolverKind: h.ResolverKind, ResolvedBy: h.ResolvedBy, ExternalResolver: h.ExternalResolver,
				ClosedAt: h.ClosedAt, ClosedBy: h.ClosedBy, ExternalCloser: h.ExternalCloser,
			})
			h.ID, row.Code, row.RowVersion = saved.ID, saved.Code, int(saved.Version)
		} else {
			var saved storedb.SetBugHistoryRow
			saved, err = q.SetBugHistory(ctx, h)
			row.Code, row.RowVersion = saved.Code, int(saved.Version)
		}
		if errors.Is(err, pgx.ErrNoRows) || bugModuleReferenceError(err) {
			return &BugImportConflict{fmt.Sprintf("TARGET_CHANGED items[%d]: bug or module changed during confirmation", i)}
		}
		if err != nil {
			return err
		}
		if err = s.record(ctx, q, actor, ActivityInput{ProjectID: &h.ProjectID, Action: "bug.imported", ObjectType: "bug", ObjectID: &h.ID, Label: bugLabel(row.Code, row.Title), Detail: map[string]any{
			"source": out.Source, "externalId": row.ExternalID, "operation": row.Action, "previousStatus": row.PreviousStatus, "status": row.Status, "reason": out.Reason,
		}}); err != nil {
			return err
		}
	}
	return nil
}
