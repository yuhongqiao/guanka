package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// Dependency is one external party the project is waiting on.
type Dependency struct {
	ID             uuid.UUID               `json:"id"`
	Name           string                  `json:"name"`
	Party          string                  `json:"party"`
	Contact        string                  `json:"contact"`
	Kind           string                  `json:"kind"`
	Status         string                  `json:"status"`
	OwnerID        *uuid.UUID              `json:"ownerId,omitempty"`
	OwnerName      string                  `json:"ownerName,omitempty"`
	Needed         string                  `json:"needed"`
	Progress       string                  `json:"progress"`
	VerifyNote     string                  `json:"verifyNote,omitempty"`
	SkipReason     string                  `json:"skipReason,omitempty"`
	AgreedOn       string                  `json:"agreedOn,omitempty"`
	Overdue        bool                    `json:"overdue,omitempty"`
	OverdueDays    int                     `json:"overdueDays,omitempty"`
	Requirements   []DependencyRequirement `json:"requirements"`
	Blockers       []DependencyBlocker     `json:"blockers"`
	Credentials    []CredentialName        `json:"credentials"`
	RowVersion     int                     `json:"rowVersion"`
	AllowedActions []string                `json:"allowedActions"`
	CreatedAt      string                  `json:"createdAt"`
	UpdatedAt      string                  `json:"updatedAt"`
}

// DependencyRequirement is a requirement linked to an external dependency.
type DependencyRequirement struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// DependencyBlocker is a blocker linked to this dependency. Status is open or cleared.
// Requirements are the ones this blocker is holding.
type DependencyBlocker struct {
	ID           uuid.UUID               `json:"id"`
	Summary      string                  `json:"summary"`
	Status       string                  `json:"status"`
	Requirements []DependencyRequirement `json:"requirements"`
}

// CredentialName is a secret hung on a dependency. The plaintext stays off this struct.
type CredentialName struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Kind           string    `json:"kind,omitempty"`
	Purpose        string    `json:"purpose,omitempty"`
	AllowAI        bool      `json:"allowAi,omitempty"`
	AllowedActions []string  `json:"allowedActions,omitempty"`
}

// DependencyRef is the short form shown on the board and on a requirement.
type DependencyRef struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Party       string `json:"party"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	Needed      string `json:"needed"`
	AgreedOn    string `json:"agreedOn,omitempty"`
	Overdue     bool   `json:"overdue,omitempty"`
	OverdueDays int    `json:"overdueDays,omitempty"`
}

// DependencyInput creates an external dependency.
type DependencyInput struct {
	Name         string
	Party        string
	Contact      string
	Kind         string
	Status       string
	OwnerID      *uuid.UUID
	Needed       string
	Progress     string
	VerifyNote   string
	SkipReason   string
	AgreedOn     string
	Requirements []string
}

// DependencyPatch changes the fields that are set. A nil requirements pointer leaves the links alone.
type DependencyPatch struct {
	Name         *string
	Party        *string
	Contact      *string
	Kind         *string
	Status       *string
	OwnerID      *uuid.UUID
	ClearOwner   bool
	Needed       *string
	Progress     *string
	VerifyNote   *string
	SkipReason   *string
	AgreedOn     *string
	Requirements *[]string
	RowVersion   int
	// UseCurrent is set by MCP. 总体方案 §20: MCP does not send rowVersion.
	// The update uses the row locked in this transaction.
	UseCurrent bool
}

// DependencyFilter selects dependencies. Open keeps only unfinished ones.
type DependencyFilter struct {
	Search  string
	Kind    string
	Status  string
	OwnerID string
	Open    bool
	Sort    string
	Order   string
	Limit   int
	Offset  int
}

// CreateDependency registers an external dependency. It does not change any requirement phase.
func (s *Service) CreateDependency(ctx context.Context, actor Actor, project string, in DependencyInput) (Dependency, error) {
	draft, err := cleanDependency(in.Name, in.Party, in.Contact, in.Kind, in.Status, in.Needed, in.Progress, in.VerifyNote, in.SkipReason, true)
	if err != nil {
		return Dependency{}, err
	}
	agreed, err := cleanAgreed(in.AgreedOn)
	if err != nil {
		return Dependency{}, err
	}
	draft.agreed = agreed
	var out Dependency
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionPlan, false); err != nil {
			return err
		}
		if v := domain.CanEditDependency(m.Role, m.Agent); v != nil {
			return v
		}
		if v := domain.CanFinishDependency(m.Role, m.Agent, domain.DependencyStatus(draft.status)); v != nil {
			return v
		}
		if v := domain.CanMoveDependency(domain.DependencyStatus(draft.status), draft.verify, draft.reason); v != nil {
			return v
		}
		owner := in.OwnerID
		if owner != nil && *owner == uuid.Nil {
			owner = nil
		}
		if err := s.ownerInProject(ctx, q, m.Project.ID, owner); err != nil {
			return err
		}
		row, err := q.InsertDependency(ctx, storedb.InsertDependencyParams{
			ProjectID: m.Project.ID, Name: draft.name, Party: draft.party, Contact: draft.contact,
			Kind: draft.kind, Status: draft.status, OwnerID: owner, Needed: draft.needed,
			Progress: draft.progress, VerifyNote: draft.verify, SkipReason: draft.reason, AgreedOn: draft.agreed,
		})
		if err != nil {
			return err
		}
		if err := s.replaceDependencyLinks(ctx, q, m.Project.ID, row.ID, in.Requirements); err != nil {
			return err
		}
		if draft.status == string(domain.DependencyWont) {
			if _, err := s.insertDecision(ctx, q, actor, m.Project.ID, "外部依赖不做："+draft.name, draft.reason, draft.needed); err != nil {
				return err
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "dependency.created", ObjectType: "dependency", ObjectID: &row.ID, Label: draft.name,
			Detail: map[string]any{"status": draft.status, "kind": draft.kind},
		}); err != nil {
			return err
		}
		out, err = s.loadDependency(ctx, q, m, row.ID, true)
		return err
	})
	return out, err
}

// UpdateDependency changes one dependency. Moving to done or wont follows §20.2.
// The requirement phases linked to it stay as they are.
func (s *Service) UpdateDependency(ctx context.Context, actor Actor, project string, id uuid.UUID, in DependencyPatch) (Dependency, error) {
	if !in.UseCurrent {
		if err := cleanRowVersion(in.RowVersion); err != nil {
			return Dependency{}, err
		}
	}
	var agreed *time.Time
	if in.AgreedOn != nil {
		parsed, err := cleanAgreed(*in.AgreedOn)
		if err != nil {
			return Dependency{}, err
		}
		agreed = parsed
	}
	var out Dependency
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionPlan, false); err != nil {
			return err
		}
		if v := domain.CanEditDependency(m.Role, m.Agent); v != nil {
			return v
		}
		row, err := q.LockDependency(ctx, storedb.LockDependencyParams{ID: id, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !in.UseCurrent && int(row.Version) != in.RowVersion {
			return ErrConflict
		}
		next := dependencyDraft{
			name: row.Name, party: row.Party, contact: row.Contact, kind: row.Kind, status: row.Status,
			needed: row.Needed, progress: row.Progress, verify: row.VerifyNote, reason: row.SkipReason,
			agreed: row.AgreedOn,
		}
		owner := row.OwnerID
		if in.Name != nil {
			next.name = *in.Name
		}
		if in.Party != nil {
			next.party = *in.Party
		}
		if in.Contact != nil {
			next.contact = *in.Contact
		}
		if in.Kind != nil {
			next.kind = *in.Kind
		}
		if in.Status != nil {
			next.status = *in.Status
		}
		if in.Needed != nil {
			next.needed = *in.Needed
		}
		if in.Progress != nil {
			next.progress = *in.Progress
		}
		if in.VerifyNote != nil {
			next.verify = *in.VerifyNote
		}
		if in.SkipReason != nil {
			next.reason = *in.SkipReason
		}
		if in.AgreedOn != nil {
			next.agreed = agreed
		}
		cleaned, err := cleanDependency(next.name, next.party, next.contact, next.kind, next.status, next.needed, next.progress, next.verify, next.reason, false)
		if err != nil {
			return err
		}
		cleaned.agreed = next.agreed
		if in.ClearOwner || (in.OwnerID != nil && *in.OwnerID == uuid.Nil) {
			owner = nil
		} else if in.OwnerID != nil {
			if err := s.ownerInProject(ctx, q, m.Project.ID, in.OwnerID); err != nil {
				return err
			}
			owner = in.OwnerID
		}
		status := domain.DependencyStatus(cleaned.status)
		if status.Terminal() && cleaned.status != row.Status {
			if v := domain.CanFinishDependency(m.Role, m.Agent, status); v != nil {
				return v
			}
		}
		if v := domain.CanMoveDependency(status, cleaned.verify, cleaned.reason); v != nil {
			return v
		}
		oldLinks, err := dependencyCodes(ctx, q, []uuid.UUID{row.ID})
		if err != nil {
			return err
		}
		currentCodes := codesOf(oldLinks[row.ID])
		nextCodes := currentCodes
		if in.Requirements != nil {
			nextCodes = cleanCodes(*in.Requirements)
		}
		unchanged := cleaned.name == row.Name && cleaned.party == row.Party && cleaned.contact == row.Contact &&
			cleaned.kind == row.Kind && cleaned.status == row.Status && cleaned.needed == row.Needed &&
			cleaned.progress == row.Progress && cleaned.verify == row.VerifyNote && cleaned.reason == row.SkipReason &&
			sameDay(cleaned.agreed, row.AgreedOn) &&
			sameUUID(owner, row.OwnerID) && sameStrings(nextCodes, currentCodes)
		if unchanged {
			out, err = s.loadDependency(ctx, q, m, row.ID, true)
			return err
		}
		updated, err := q.UpdateDependency(ctx, storedb.UpdateDependencyParams{
			Name: cleaned.name, Party: cleaned.party, Contact: cleaned.contact, Kind: cleaned.kind, Status: cleaned.status,
			OwnerID: owner, Needed: cleaned.needed, Progress: cleaned.progress, VerifyNote: cleaned.verify, SkipReason: cleaned.reason,
			AgreedOn: cleaned.agreed, ID: row.ID, ProjectID: m.Project.ID, Version: row.Version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if in.Requirements != nil {
			if err := s.replaceDependencyLinks(ctx, q, m.Project.ID, row.ID, *in.Requirements); err != nil {
				return err
			}
		}
		if cleaned.status == string(domain.DependencyWont) && row.Status != cleaned.status {
			if _, err := s.insertDecision(ctx, q, actor, m.Project.ID, "外部依赖不做："+cleaned.name, cleaned.reason, cleaned.needed); err != nil {
				return err
			}
		}
		action := "dependency.updated"
		if cleaned.status != row.Status && cleaned.status == string(domain.DependencyDone) {
			action = "dependency.completed"
		}
		if cleaned.status != row.Status && cleaned.status == string(domain.DependencyWont) {
			action = "dependency.skipped"
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: action, ObjectType: "dependency", ObjectID: &updated.ID, Label: cleaned.name,
			Detail: map[string]any{"before": row.Status, "after": cleaned.status},
		}); err != nil {
			return err
		}
		out, err = s.loadDependency(ctx, q, m, updated.ID, true)
		return err
	})
	return out, err
}

// GetDependency returns one dependency, including linked requirements and credential names.
func (s *Service) GetDependency(ctx context.Context, actor Actor, project string, id uuid.UUID) (Dependency, error) {
	var out Dependency
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		out, err = s.loadDependency(ctx, q, m, id, true)
		return err
	})
	return out, err
}

// ListDependencies returns dependencies for the project. Search, sort, and paging happen after the filters.
func (s *Service) ListDependencies(ctx context.Context, actor Actor, project string, filter DependencyFilter) (Page[Dependency], error) {
	limit, offset, err := page(filter.Limit, filter.Offset)
	if err != nil {
		return Page[Dependency]{}, err
	}
	if filter.Sort == "" {
		filter.Sort = "updated"
	}
	if filter.Sort != "updated" && filter.Sort != "name" {
		return Page[Dependency]{}, invalid("query.sort", "sort by updated or name")
	}
	if filter.Order == "" {
		filter.Order = "desc"
	}
	if filter.Order != "asc" && filter.Order != "desc" {
		return Page[Dependency]{}, invalid("query.order", "order must be asc or desc")
	}
	kind, status, owner, err := dependencyQuery(filter)
	if err != nil {
		return Page[Dependency]{}, err
	}
	var out Page[Dependency]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListDependencies(ctx, storedb.ListDependenciesParams{
			ProjectID: m.Project.ID, Kind: kind, Status: status, OwnerID: owner, OpenOnly: filter.Open,
		})
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		links, err := dependencyCodes(ctx, q, ids)
		if err != nil {
			return err
		}
		items := make([]Dependency, 0, len(rows))
		needle := strings.ToLower(trim(filter.Search))
		today := s.Now()
		for _, row := range rows {
			item := dependencyFromList(row, links[row.ID], m, today)
			if needle != "" && !strings.Contains(strings.ToLower(item.Name), needle) &&
				!strings.Contains(strings.ToLower(item.Party), needle) &&
				!strings.Contains(strings.ToLower(item.Needed), needle) {
				continue
			}
			items = append(items, item)
		}
		sortDependencies(items, filter.Sort, filter.Order)
		out.Total = len(items)
		start := int(offset)
		if start > len(items) {
			start = len(items)
		}
		end := start + int(limit)
		if end > len(items) {
			end = len(items)
		}
		out.Items = items[start:end]
		if out.Items == nil {
			out.Items = []Dependency{}
		}
		return nil
	})
	return out, err
}

// RequirementDependencies returns every dependency linked to one requirement, finished ones included.
func (s *Service) RequirementDependencies(ctx context.Context, q *storedb.Queries, requirementID uuid.UUID) ([]DependencyRef, error) {
	rows, err := q.ListRequirementDependencies(ctx, requirementID)
	if err != nil {
		return nil, err
	}
	today := s.Now()
	out := make([]DependencyRef, 0, len(rows))
	for _, row := range rows {
		out = append(out, refFromRequirement(row, today))
	}
	return out, nil
}

// BoardDependencies returns unfinished dependencies for this version, plus ones not linked to any requirement.
func (s *Service) BoardDependencies(ctx context.Context, q *storedb.Queries, projectID, versionID uuid.UUID) ([]DependencyRef, error) {
	rows, err := q.ListBoardDependencies(ctx, storedb.ListBoardDependenciesParams{ProjectID: projectID, VersionID: &versionID})
	if err != nil {
		return nil, err
	}
	today := s.Now()
	out := make([]DependencyRef, 0, len(rows))
	for _, row := range rows {
		agreedOn, overdue, days := dependencyTiming(row.AgreedOn, row.Status, today)
		out = append(out, DependencyRef{
			ID: row.ID.String(), Name: row.Name, Party: row.Party, Kind: row.Kind, Status: row.Status, Needed: row.Needed,
			AgreedOn: agreedOn, Overdue: overdue, OverdueDays: days,
		})
	}
	sortBoardDependencies(out)
	return out, nil
}

func (s *Service) loadDependency(ctx context.Context, q *storedb.Queries, m membership, id uuid.UUID, withSecrets bool) (Dependency, error) {
	row, err := q.GetDependency(ctx, storedb.GetDependencyParams{ID: id, ProjectID: m.Project.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Dependency{}, ErrNotFound
	}
	if err != nil {
		return Dependency{}, err
	}
	links, err := dependencyCodes(ctx, q, []uuid.UUID{row.ID})
	if err != nil {
		return Dependency{}, err
	}
	item := dependencyFromGet(row, links[row.ID], m, s.Now())
	if err := attachDependencyBlockers(ctx, q, &item); err != nil {
		return Dependency{}, err
	}
	if !withSecrets {
		return item, nil
	}
	names, err := q.ListDependencyCredentials(ctx, storedb.ListDependencyCredentialsParams{
		UserID: m.Member.UserID, ProjectID: m.Project.ID, DependencyID: &row.ID,
	})
	if err != nil {
		return Dependency{}, err
	}
	item.Credentials = make([]CredentialName, 0, len(names))
	for _, name := range names {
		var actions []string
		if domain.CanRevealCredential(m.Role, m.Agent, name.Granted) == nil {
			actions = []string{"reveal"}
		}
		item.Credentials = append(item.Credentials, CredentialName{
			ID: name.ID, Name: name.Name, Kind: name.Kind, Purpose: name.Purpose, AllowAI: name.AllowAi, AllowedActions: actions,
		})
	}
	return item, nil
}

func (s *Service) replaceDependencyLinks(ctx context.Context, q *storedb.Queries, projectID, dependencyID uuid.UUID, codes []string) error {
	codes = cleanCodes(codes)
	if len(codes) > 50 {
		return invalid("body.requirements", "link at most 50 requirements")
	}
	if err := q.DeleteDependencyRequirements(ctx, dependencyID); err != nil {
		return err
	}
	for _, code := range codes {
		req, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: projectID, Code: code})
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("body.requirements", "unknown requirement")
		}
		if err != nil {
			return err
		}
		if err := q.InsertDependencyRequirement(ctx, storedb.InsertDependencyRequirementParams{
			DependencyID: dependencyID, RequirementID: req.ID, ProjectID: projectID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ownerInProject(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, owner *uuid.UUID) error {
	if owner == nil || *owner == uuid.Nil {
		return nil
	}
	_, err := q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: projectID, UserID: owner})
	if errors.Is(err, pgx.ErrNoRows) {
		return invalid("body.ownerId", "the owner must be an active human member")
	}
	return err
}

type dependencyDraft struct {
	name, party, contact, kind, status, needed, progress, verify, reason string
	agreed                                                               *time.Time
}

func cleanDependency(name, party, contact, kind, status, needed, progress, verify, reason string, creating bool) (dependencyDraft, error) {
	draft := dependencyDraft{
		name: trim(name), party: trim(party), contact: trim(contact), kind: trim(kind), status: trim(status),
		needed: trim(needed), progress: trim(progress), verify: trim(verify), reason: trim(reason),
	}
	if creating && draft.status == "" {
		draft.status = string(domain.DependencyWaiting)
	}
	if err := boundText(draft.name, "body.name", 200, true); err != nil {
		return dependencyDraft{}, err
	}
	if err := boundText(draft.party, "body.party", 200, true); err != nil {
		return dependencyDraft{}, err
	}
	if err := boundText(draft.contact, "body.contact", 200, false); err != nil {
		return dependencyDraft{}, err
	}
	if err := boundText(draft.needed, "body.needed", 4000, false); err != nil {
		return dependencyDraft{}, err
	}
	if err := boundText(draft.progress, "body.progress", 4000, false); err != nil {
		return dependencyDraft{}, err
	}
	if err := boundText(draft.verify, "body.verifyNote", 2000, false); err != nil {
		return dependencyDraft{}, err
	}
	if err := boundText(draft.reason, "body.skipReason", 2000, false); err != nil {
		return dependencyDraft{}, err
	}
	if !domain.DependencyKind(draft.kind).Valid() {
		return dependencyDraft{}, invalid("body.kind", "choose a type")
	}
	if !domain.DependencyStatus(draft.status).Valid() {
		return dependencyDraft{}, invalid("body.status", "choose a status")
	}
	return draft, nil
}

func cleanAgreed(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return nil, invalid("body.agreedOn", "use YYYY-MM-DD")
	}
	year, month, day := parsed.Date()
	agreed := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return &agreed, nil
}

func boundText(value, location string, max int, required bool) error {
	if strings.ContainsRune(value, 0) || utf8.RuneCountInString(value) > max {
		return invalid(location, "this text is too long")
	}
	if required && value == "" {
		return invalid(location, "enter a value")
	}
	return nil
}

func dependencyQuery(filter DependencyFilter) (kind, status *string, owner *uuid.UUID, err error) {
	if filter.Kind != "" {
		if !domain.DependencyKind(filter.Kind).Valid() {
			return nil, nil, nil, invalid("query.kind", "choose a type")
		}
		kind = &filter.Kind
	}
	if filter.Status != "" {
		if !domain.DependencyStatus(filter.Status).Valid() {
			return nil, nil, nil, invalid("query.status", "choose a status")
		}
		status = &filter.Status
	}
	if filter.OwnerID != "" {
		id, parseErr := uuid.Parse(filter.OwnerID)
		if parseErr != nil {
			return nil, nil, nil, invalid("query.owner", "unknown owner")
		}
		owner = &id
	}
	return kind, status, owner, nil
}

func dependencyCodes(ctx context.Context, q *storedb.Queries, ids []uuid.UUID) (map[uuid.UUID][]DependencyRequirement, error) {
	out := map[uuid.UUID][]DependencyRequirement{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.ListDependencyRequirements(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.DependencyID] = append(out[row.DependencyID], DependencyRequirement{Code: row.Code, Name: row.Name})
	}
	return out, nil
}

func dependencyFromList(row storedb.ListDependenciesRow, links []DependencyRequirement, m membership, today time.Time) Dependency {
	return fillDependency(row.ID, row.Name, row.Party, row.Contact, row.Kind, row.Status, row.OwnerID, row.OwnerName,
		row.Needed, row.Progress, row.VerifyNote, row.SkipReason, row.AgreedOn, int(row.Version), row.CreatedAt, row.UpdatedAt, links, m, today)
}

func dependencyFromGet(row storedb.GetDependencyRow, links []DependencyRequirement, m membership, today time.Time) Dependency {
	return fillDependency(row.ID, row.Name, row.Party, row.Contact, row.Kind, row.Status, row.OwnerID, row.OwnerName,
		row.Needed, row.Progress, row.VerifyNote, row.SkipReason, row.AgreedOn, int(row.Version), row.CreatedAt, row.UpdatedAt, links, m, today)
}

func fillDependency(id uuid.UUID, name, party, contact, kind, status string, owner *uuid.UUID, ownerName, needed, progress, verify, reason string, agreed *time.Time, version int, created, updated time.Time, links []DependencyRequirement, m membership, today time.Time) Dependency {
	if links == nil {
		links = []DependencyRequirement{}
	}
	agreedOn, overdue, days := dependencyTiming(agreed, status, today)
	item := Dependency{
		ID: id, Name: name, Party: party, Contact: contact, Kind: kind, Status: status,
		OwnerName: ownerName, Needed: needed, Progress: progress, VerifyNote: verify, SkipReason: reason,
		AgreedOn: agreedOn, Overdue: overdue, OverdueDays: days,
		Requirements: links, Blockers: []DependencyBlocker{}, Credentials: []CredentialName{}, RowVersion: version,
		AllowedActions: dependencyActions(m, domain.DependencyStatus(status)),
		CreatedAt:      created.UTC().Format(time.RFC3339),
		UpdatedAt:      updated.UTC().Format(time.RFC3339),
	}
	if owner != nil && *owner != uuid.Nil {
		item.OwnerID = owner
	}
	return item
}

func attachDependencyBlockers(ctx context.Context, q *storedb.Queries, item *Dependency) error {
	rows, err := q.ListDependencyBlockers(ctx, []uuid.UUID{item.ID})
	if err != nil {
		return err
	}
	item.Blockers = []DependencyBlocker{}
	if len(rows) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	links, err := q.ListBlockerRequirements(ctx, ids)
	if err != nil {
		return err
	}
	item.Blockers = make([]DependencyBlocker, 0, len(rows))
	for _, row := range rows {
		blocker := DependencyBlocker{
			ID: row.ID, Summary: row.Summary, Status: row.Status, Requirements: []DependencyRequirement{},
		}
		for _, link := range links {
			if link.BlockerID == row.ID {
				blocker.Requirements = append(blocker.Requirements, DependencyRequirement{Code: link.Code, Name: link.Name})
			}
		}
		item.Blockers = append(item.Blockers, blocker)
	}
	return nil
}

func refFromRequirement(row storedb.ListRequirementDependenciesRow, today time.Time) DependencyRef {
	agreedOn, overdue, days := dependencyTiming(row.AgreedOn, row.Status, today)
	return DependencyRef{
		ID: row.ID.String(), Name: row.Name, Party: row.Party, Kind: row.Kind, Status: row.Status, Needed: row.Needed,
		AgreedOn: agreedOn, Overdue: overdue, OverdueDays: days,
	}
}

func dependencyTiming(agreed *time.Time, status string, today time.Time) (string, bool, int) {
	days := domain.DependencyOverdue(agreed, domain.DependencyStatus(status), today)
	return formatDate(agreed), days > 0, days
}

func dependencyActions(m membership, status domain.DependencyStatus) []string {
	out := []string{}
	if m.can(domain.ActionPlan, false) == nil {
		out = append(out, "edit")
	}
	if status != domain.DependencyDone && domain.CanFinishDependency(m.Role, m.Agent, domain.DependencyDone) == nil {
		out = append(out, "complete")
	}
	if status != domain.DependencyWont && domain.CanFinishDependency(m.Role, m.Agent, domain.DependencyWont) == nil {
		out = append(out, "skip")
	}
	return out
}

func cleanCodes(codes []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(codes))
	for _, code := range codes {
		code = trim(code)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out
}

func codesOf(links []DependencyRequirement) []string {
	out := make([]string, 0, len(links))
	for _, link := range links {
		out = append(out, link.Code)
	}
	return out
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sameUUID(a, b *uuid.UUID) bool {
	if a == nil || *a == uuid.Nil {
		return b == nil || *b == uuid.Nil
	}
	if b == nil || *b == uuid.Nil {
		return false
	}
	return *a == *b
}

func sortDependencies(items []Dependency, sortKey, order string) {
	slices.SortStableFunc(items, func(a, b Dependency) int {
		if a.Overdue != b.Overdue {
			if a.Overdue {
				return -1
			}
			return 1
		}
		cmp := 0
		if sortKey == "name" {
			cmp = strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		} else {
			cmp = strings.Compare(a.UpdatedAt, b.UpdatedAt)
		}
		if cmp == 0 {
			cmp = strings.Compare(a.ID.String(), b.ID.String())
		}
		if order == "desc" {
			return -cmp
		}
		return cmp
	})
}

// sortBoardDependencies keeps the query order inside each group and puts overdue rows first.
func sortBoardDependencies(items []DependencyRef) {
	slices.SortStableFunc(items, func(a, b DependencyRef) int {
		if a.Overdue == b.Overdue {
			return 0
		}
		if a.Overdue {
			return -1
		}
		return 1
	})
}
