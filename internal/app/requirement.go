package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/render"
	"guanka/internal/store/storedb"
)

// RequirementInput registers or updates a requirement.
// Pointer fields on an update are applied only when set. Pool registers into the backlog.
// DocPathSet means the caller sent DocPath. An empty path then restores the suggested path.
// ClearOwner removes the owner. A nil OwnerID without ClearOwner leaves the owner unchanged.
type RequirementInput struct {
	Team            TeamInput
	fromBug         *BugChange
	ModuleID        *string
	DueOn           *string
	RowVersion      *int
	Version         string
	Pool            bool
	Name            string
	Priority        string
	DocPath         string
	DocPathSet      bool
	OwnerID         *uuid.UUID
	ClearOwner      bool
	Body            *string
	Acceptance      *string
	StoryPoints     *float64
	ClearPoints     bool
	SortOrder       *int
	Source          *string
	RaisedBy        *string
	ConfirmedBy     *string
	ConfirmVia      *string
	ConfirmedAt     *time.Time
	ClearConfirmed  bool
	Related         *string
	Relation        *string
	AffectedDocs    []string
	AffectedDocsSet bool
	// Join is change or new. It is required once the target version has passed the requirement gate.
	Join   string
	Reason string
}

// RequirementFilter selects requirements. Pool limits the list to the backlog.
type RequirementFilter struct {
	Handoff       string
	ParticipantID *uuid.UUID
	ModuleID      string
	Status        string
	State         string
	Overview      bool
	Version       string
	Pool          bool
	Phase         string
	Priority      string
	Query         string
	OwnerID       *uuid.UUID
	Sort          string
	Order         string
	Limit         int
	Offset        int
}

// PhaseChange starts or skips a phase. RowVersion is the optimistic lock.
// A nil RowVersion on start means the caller did not look at a stale copy (MCP).
// Skip still requires it.
type PhaseChange struct {
	RowVersion *int
	Force      bool
	Reason     string
}

// RegisterRequirement gives the next number and starts the requirement phase.
func (s *Service) RegisterRequirement(ctx context.Context, actor Actor, project string, in RequirementInput) (Requirement, error) {
	in.Name = trim(in.Name)
	in.Priority = trim(in.Priority)
	in.DocPath = trim(in.DocPath)
	if in.Name == "" {
		return Requirement{}, invalid("body.name", "enter a name")
	}
	if in.Priority == "" {
		in.Priority = "medium"
	}
	if in.Priority != "low" && in.Priority != "medium" && in.Priority != "high" {
		return Requirement{}, invalid("body.priority", "priority must be low, medium or high")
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
		if _, err := q.LockProject(ctx, m.Project.ID); err != nil {
			return err
		}
		var original storedb.Bug
		if in.fromBug != nil {
			original, err = sourceBug(ctx, q, m.Project.ID, *in.fromBug)
			if err != nil {
				return err
			}
			if original.ConvertedRequirementID != nil {
				return ErrConflict
			}
			body := "[" + original.Code + "](/projects/" + m.Project.Code + "/bugs/" + original.Code + ")\n\n" + original.Steps
			in.Body = &body
			source := "testing"
			in.Source = &source
		}
		var version storedb.Version
		var versionID *uuid.UUID
		var place domain.RegisterPlace
		var snap gateSnap
		if in.Pool {
			place = domain.RegisterPlace{ToPool: true}
		} else {
			version, err = s.resolveVersion(ctx, q, m.Project.ID, trim(in.Version))
			if err != nil {
				return err
			}
			if _, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: version.ID, ProjectID: m.Project.ID}); err != nil {
				return err
			}
			if v := domain.ClosedVersion(version.Status == "closed"); v != nil {
				return v
			}
			snap, err = s.gateSnap(ctx, q, version.ID)
			if err != nil {
				return err
			}
			reason, err := cleanPlanReason(in.Reason)
			if err != nil {
				return err
			}
			decided, v := domain.DecideRegister(domain.RegisterScope{
				GatePassed: snap.passed(domain.PhaseRequirement),
				Choice:     in.Join,
				Reason:     reason,
				Manager:    m.Role == domain.RoleManager && !m.Agent,
				Agent:      m.Agent,
				Pool:       false,
			})
			if v != nil {
				return v
			}
			place = decided
			if place.ToPool {
				version = storedb.Version{}
			} else {
				versionID = &version.ID
			}
		}
		if in.OwnerID != nil {
			if _, err := q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: m.Project.ID, UserID: in.OwnerID}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return invalid("body.ownerId", "the owner must be an active human member")
				}
				return err
			}
		}
		if in.Team.ProductID == nil && !m.Agent && (m.Role == domain.RoleProduct || m.Role == domain.RoleManager) {
			id := actor.UserID.String()
			in.Team.ProductID = &id
		}
		team := storedb.Requirement{ProjectID: m.Project.ID}
		if err := applyTeam(ctx, q, &team, in.Team); err != nil {
			return err
		}
		number, err := q.NextRequirementNumber(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		code := requirementCode(number)
		doc := in.DocPath
		if doc == "" {
			doc = suggestedDocPath(code, in.Name)
		}
		if !domain.AcceptDocPath(doc) {
			return invalid("body.docPath", "use an http(s) URL or a relative path")
		}
		content, err := newRequirementContent(in)
		if err != nil {
			return err
		}
		if !m.Agent && in.fromBug == nil && in.RaisedBy == nil && (in.Source == nil || content.source == "internal") {
			content.raisedBy = m.HumanName
			if in.Source == nil {
				content.source = "internal"
			}
		}
		module, due, err := s.requirementPlanFields(in, original.ModuleID, nil)
		if err != nil {
			return err
		}
		sort, err := q.NextRequirementSort(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		row, err := q.InsertRequirement(ctx, storedb.InsertRequirementParams{
			ProductID: team.ProductID, DeveloperID: team.DeveloperID, TesterID: team.TesterID, ProjectID: m.Project.ID, VersionID: versionID, Number: number, Code: code,
			Name: in.Name, Priority: in.Priority, OwnerID: in.OwnerID, DocPath: doc,
			Body: content.body, Acceptance: content.acceptance, SortOrder: sort, ModuleID: module, DueOn: due,
			StoryPoints: content.points, Source: content.source, RaisedBy: content.raisedBy,
			ConfirmedBy: content.confirmedBy, ConfirmVia: content.confirmVia, ConfirmedAt: content.confirmedAt,
			AffectedDocs: []string{},
		})
		if bugModuleReferenceError(err) {
			return invalid("body.moduleId", "unknown module")
		}
		if err != nil {
			return err
		}
		if err := s.notifyHandoff(ctx, q, actor, storedb.Requirement{}, row, "assign"); err != nil {
			return err
		}
		if in.fromBug != nil {
			if err := s.linkBugRequirement(ctx, q, actor, original, row); err != nil {
				return err
			}
		}
		kind, userID, agentID := actorCols(actor)
		for _, phase := range domain.AllPhases() {
			status := string(domain.StatusNotStarted)
			var ek *string
			var eu, ea *uuid.UUID
			if phase == domain.PhaseRequirement {
				status = string(domain.StatusInProgress)
				ek, eu, ea = kind, userID, agentID
			}
			inserted, err := q.InsertRequirementPhase(ctx, storedb.InsertRequirementPhaseParams{
				RequirementID: row.ID, Phase: string(phase), Status: status,
				EditorKind: ek, EditorUserID: eu, EditorAgentID: ea,
			})
			if err != nil {
				return err
			}
			if !domain.PhaseSkippedByDefault(m.Project.SkippedPhases, phase) {
				continue
			}
			if _, err := q.SkipRequirementPhase(ctx, storedb.SkipRequirementPhaseParams{
				ID: inserted.ID, Version: inserted.Version, EditorKind: kind, EditorUserID: userID, EditorAgentID: agentID,
				Note: "默认不做",
			}); err != nil {
				return err
			}
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &m.Project.ID, Action: "phase.skipped", ObjectType: "requirement", ObjectID: &row.ID, Label: code,
				Detail: map[string]any{"phase": string(phase), "default": true, "reason": "默认不做"},
			}); err != nil {
				return err
			}
			if phase == domain.PhaseDesign && versionID != nil {
				if err := s.maybeDesignBaseline(ctx, q, actor, m.Project.ID, *versionID); err != nil {
					return err
				}
			}
		}
		if in.Related != nil || in.Relation != nil || in.AffectedDocsSet {
			next, err := applyRequirementContent(ctx, q, m.Project.ID, row, in)
			if err != nil {
				return err
			}
			params := requirementUpdate(row, row.VersionID)
			params.Body = next.body
			params.Acceptance = next.acceptance
			params.SortOrder = next.sort
			params.StoryPoints = next.points
			params.Source = next.source
			params.RaisedBy = next.raisedBy
			params.ConfirmedBy = next.confirmedBy
			params.ConfirmVia = next.confirmVia
			params.ConfirmedAt = next.confirmedAt
			params.RelatedRequirementID = next.relatedID
			params.Relation = next.relation
			params.AffectedDocs = next.affected
			row, err = q.UpdateRequirement(ctx, params)
			if err != nil {
				return err
			}
		}
		if place.Append {
			row, err = s.markAppend(ctx, q, row.ID, place.Reason, snap.exempt(), s.Now())
			if err != nil {
				return err
			}
			if err := s.writeScope(ctx, q, actor, m.Project.ID, place.Reason, scopeNote{
				versionID: version.ID, action: "add", to: &version.ID, fromKind: "new",
				reqs: []uuid.UUID{row.ID}, codes: []string{row.Code},
			}); err != nil {
				return err
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "requirement.registered", ObjectType: "requirement", ObjectID: &row.ID, Label: code,
		}); err != nil {
			return err
		}
		out, err = s.requirementByRow(ctx, q, m, row)
		if err != nil {
			return err
		}
		out.PlacementNote = place.Note
		return nil
	})
	return out, err
}

// ListRequirements lists requirements for one version, the backlog, or the whole project.
// Limit 0 and offset 0 return every match, so pickers, the backlog, and export stay whole.
func (s *Service) ListRequirements(ctx context.Context, actor Actor, project string, filter RequirementFilter) (Page[Requirement], error) {
	switch filter.Status {
	case "", "not_started", "in_progress", "pending_review", "blocked", "done":
	default:
		return Page[Requirement]{}, invalid("query.status", "unknown current phase status")
	}
	if filter.State != "" && filter.State != "open" && filter.State != "closed" && filter.State != "trash" {
		return Page[Requirement]{}, invalid("query.state", "state must be open, closed or trash")
	}
	if _, err := orderRequirements(nil, filter.Sort, filter.Order); err != nil {
		return Page[Requirement]{}, err
	}
	if filter.Limit != 0 || filter.Offset != 0 {
		if _, _, err := page(filter.Limit, filter.Offset); err != nil {
			return Page[Requirement]{}, err
		}
	}
	var out Page[Requirement]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		if filter.State == "trash" {
			if err := m.requirementTrashAccess(); err != nil {
				return err
			}
		}
		var versionID *uuid.UUID
		if !filter.Pool && filter.Version != "" {
			ver, err := s.resolveVersion(ctx, q, m.Project.ID, filter.Version)
			if err != nil {
				return err
			}
			versionID = &ver.ID
		}
		items, err := listRequirementItems(ctx, q, m.Project.ID, versionID, filter)
		if err != nil {
			return err
		}
		// Phase and current status are derived from the same ordered gates.
		filterGates := filter.Phase != "" || filter.Status != ""
		if filterGates {
			if err := fillRequirementPhases(ctx, q, m, items); err != nil {
				return err
			}
			items = slices.DeleteFunc(items, func(item Requirement) bool {
				if filter.Phase != "" && item.CurrentPhase != filter.Phase {
					return true
				}
				if filter.Status == "" {
					return false
				}
				for _, phase := range item.Phases {
					if phase.Phase == item.CurrentPhase {
						return phase.Status != filter.Status
					}
				}
				return filter.Status != "done"
			})
		}
		ordered, err := orderRequirements(items, filter.Sort, filter.Order)
		if err != nil {
			return err
		}
		paged, err := cut(ordered, filter.Limit, filter.Offset)
		if err != nil {
			return err
		}
		if !filterGates {
			if err := fillRequirementPhases(ctx, q, m, paged); err != nil {
				return err
			}
		}
		if err := fillRequirementMetadata(ctx, q, m.Project.ID, paged, filter.Overview); err != nil {
			return err
		}
		if !filter.Overview {
			for i := range paged {
				paged[i].BodyHTML, err = render.HTML(paged[i].Body)
				if err != nil {
					return err
				}
			}
		}
		out = Page[Requirement]{Items: paged, Total: len(ordered)}
		return nil
	})
	return out, err
}

// GetRequirement returns one requirement and what the caller may do on each phase.
func (s *Service) GetRequirement(ctx context.Context, actor Actor, project, code string) (Requirement, error) {
	var out Requirement
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, err := q.GetVisibleRequirement(ctx, storedb.GetVisibleRequirementParams{ProjectID: m.Project.ID, Code: code})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out, err = s.requirementByRow(ctx, q, m, row)
		return err
	})
	return out, err
}

// UpdateRequirement changes the requirement. Body and acceptance lock after the requirement phase passes.
func (s *Service) UpdateRequirement(ctx context.Context, actor Actor, project, code string, in RequirementInput) (Requirement, error) {
	if in.RowVersion != nil {
		if err := cleanRowVersion(*in.RowVersion); err != nil {
			return Requirement{}, err
		}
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
		row, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: code})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if in.RowVersion != nil && *in.RowVersion != int(row.RowVersion) {
			return ErrConflict
		}
		module, due, err := s.requirementPlanFields(in, row.ModuleID, row.DueOn)
		if err != nil {
			return err
		}
		name := row.Name
		if trim(in.Name) != "" {
			name = trim(in.Name)
		}
		priority := row.Priority
		if trim(in.Priority) != "" {
			priority = trim(in.Priority)
			if priority != "low" && priority != "medium" && priority != "high" {
				return invalid("body.priority", "priority must be low, medium or high")
			}
		}
		doc := row.DocPath
		if in.DocPathSet {
			doc = trim(in.DocPath)
			if doc == "" {
				doc = suggestedDocPath(row.Code, name)
			}
		}
		if !domain.AcceptDocPath(doc) {
			return invalid("body.docPath", "use an http(s) URL or a relative path")
		}
		owner := row.OwnerID
		if in.ClearOwner {
			owner = nil
		} else if in.OwnerID != nil {
			if _, err := q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: m.Project.ID, UserID: in.OwnerID}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return invalid("body.ownerId", "the owner must be an active human member")
				}
				return err
			}
			owner = in.OwnerID
		}
		next, err := applyRequirementContent(ctx, q, m.Project.ID, row, in)
		if err != nil {
			return err
		}
		if next.body != row.Body || next.acceptance != row.Acceptance {
			phases, err := q.ListRequirementPhases(ctx, row.ID)
			if err != nil {
				return err
			}
			for _, phase := range phases {
				if phase.Phase == string(domain.PhaseRequirement) {
					if v := domain.CanEditRequirementBody(domain.Status(phase.Status)); v != nil {
						return v
					}
				}
			}
			kind, userID, agentID := actorCols(actor)
			if err := q.InsertRequirementRevision(ctx, storedb.InsertRequirementRevisionParams{
				RequirementID: row.ID, Body: row.Body, Acceptance: row.Acceptance,
				EditorKind: derefString(kind), EditorUserID: userID, EditorAgentID: agentID,
			}); err != nil {
				return err
			}
		}
		reset := name != row.Name || next.body != row.Body || next.acceptance != row.Acceptance
		retest := false
		if reset && (row.Handoff == "testing" || row.Handoff == "verified" || row.Handoff == "accepted") {
			qa, err := q.LockRequirementPhase(ctx, storedb.LockRequirementPhaseParams{RequirementID: row.ID, Phase: string(domain.PhaseTesting)})
			if err != nil {
				return err
			}
			retest = qa.Status == string(domain.StatusInProgress)
		}
		updated, err := q.UpdateRequirement(ctx, storedb.UpdateRequirementParams{
			ResetConfirmation: reset, ResetHandoff: retest, ModuleID: module, DueOn: due,
			ID: row.ID, Name: name, Priority: priority, OwnerID: owner, DocPath: doc,
			Body: next.body, Acceptance: next.acceptance, SortOrder: next.sort, StoryPoints: next.points,
			Source: next.source, RaisedBy: next.raisedBy, ConfirmedBy: next.confirmedBy, ConfirmVia: next.confirmVia,
			ConfirmedAt: next.confirmedAt, RelatedRequirementID: next.relatedID, Relation: next.relation, VersionID: row.VersionID,
			AffectedDocs: next.affected,
		})
		if bugModuleReferenceError(err) {
			return invalid("body.moduleId", "unknown module")
		}
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "requirement.updated", ObjectType: "requirement", ObjectID: &row.ID, Label: row.Code,
			Detail: map[string]any{
				"before":            map[string]any{"name": row.Name, "priority": row.Priority, "docPath": row.DocPath, "ownerId": row.OwnerID, "moduleId": row.ModuleID, "raisedBy": row.RaisedBy, "source": row.Source, "dueOn": formatDate(row.DueOn)},
				"after":             map[string]any{"name": name, "priority": priority, "docPath": doc, "ownerId": owner, "moduleId": module, "raisedBy": next.raisedBy, "source": next.source, "dueOn": formatDate(due)},
				"confirmationReset": reset && row.BusinessConfirmedAt != nil,
			},
		}); err != nil {
			return err
		}
		out, err = s.requirementByRow(ctx, q, m, updated)
		return err
	})
	return out, err
}

// StartPhase moves a not-started phase to in progress. Force opens it when the previous phase has not passed.
func (s *Service) StartPhase(ctx context.Context, actor Actor, project, code, phase string, in PhaseChange) (Requirement, error) {
	return s.changePhase(ctx, actor, project, code, phase, in, true)
}

// SkipPhase marks a phase skipped and writes a decision.
func (s *Service) SkipPhase(ctx context.Context, actor Actor, project, code, phase string, in PhaseChange) (Requirement, error) {
	return s.changePhase(ctx, actor, project, code, phase, in, false)
}

func (s *Service) changePhase(ctx context.Context, actor Actor, project, code, phase string, in PhaseChange, start bool) (Requirement, error) {
	if !domain.Phase(phase).Valid() {
		return Requirement{}, invalid("path.phase", "unknown phase")
	}
	var out Requirement
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		row, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: code})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if v := domain.CanLeaveTheBacklog(row.VersionID != nil); v != nil {
			return v
		}
		phases, err := q.ListRequirementPhases(ctx, row.ID)
		if err != nil {
			return err
		}
		_, gate, err := phaseGate(phases, domain.Phase(phase))
		if err != nil {
			return err
		}
		locked, err := q.LockRequirementPhase(ctx, storedb.LockRequirementPhaseParams{RequirementID: row.ID, Phase: phase})
		if err != nil {
			return err
		}
		if start {
			if err := m.can(domain.ActionSetPhase, false); err != nil {
				return err
			}
		} else if err := m.can(domain.ActionSkipOrForce, false); err != nil {
			return err
		}
		if !start && in.RowVersion == nil {
			return invalid("body.rowVersion", "rowVersion is required to skip a phase")
		}
		if in.RowVersion != nil && int(locked.Version) != *in.RowVersion {
			return ErrConflict
		}
		manager := m.Role == domain.RoleManager
		kind, userID, agentID := actorCols(actor)
		if start {
			forced := in.Force && gate.AllowsWork() != nil
			if forced {
				if err := m.can(domain.ActionSkipOrForce, false); err != nil {
					return err
				}
			}
			if v := domain.CanStartPhase(domain.Status(locked.Status), gate, forced, manager, m.Agent, in.Reason); v != nil {
				return v
			}
			updated, err := q.StartRequirementPhase(ctx, storedb.StartRequirementPhaseParams{
				ID: locked.ID, Version: locked.Version, ForcedOpen: forced || locked.ForcedOpen,
				EditorKind: kind, EditorUserID: userID, EditorAgentID: agentID, Note: trim(in.Reason),
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			_ = updated
			action := "phase.started"
			if forced {
				action = "phase.forced_open"
				if _, err := s.insertDecision(ctx, q, actor, m.Project.ID, phaseDecision("强制放行", code, phase, in.Reason), trim(in.Reason), ""); err != nil {
					return err
				}
			}
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &m.Project.ID, Action: action, ObjectType: "requirement", ObjectID: &row.ID, Label: code,
				Detail: map[string]any{"phase": phase},
			}); err != nil {
				return err
			}
		} else {
			n, err := q.CountOpenPhaseTasks(ctx, storedb.CountOpenPhaseTasksParams{RequirementID: &row.ID, Phase: phase})
			if err != nil {
				return err
			}
			if v := domain.CanSkip(domain.Status(locked.Status), int(n), manager, m.Agent, in.Reason); v != nil {
				return v
			}
			if err := s.applyPhaseSkip(ctx, q, actor, row, locked, trim(in.Reason)); err != nil {
				return err
			}
		}
		fresh, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: code})
		if err != nil {
			return err
		}
		out, err = s.requirementByRow(ctx, q, m, fresh)
		return err
	})
	return out, err
}

func (s *Service) applyPhaseSkip(ctx context.Context, q *storedb.Queries, actor Actor, row storedb.Requirement, locked storedb.RequirementPhase, reason string) error {
	kind, userID, agentID := actorCols(actor)
	phase := locked.Phase
	if _, err := q.SkipRequirementPhase(ctx, storedb.SkipRequirementPhaseParams{
		ID: locked.ID, Version: locked.Version, EditorKind: kind, EditorUserID: userID, EditorAgentID: agentID, Note: reason,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		return err
	}
	if _, err := s.insertDecision(ctx, q, actor, row.ProjectID, phaseDecision("跳过", row.Code, phase, reason), reason, ""); err != nil {
		return err
	}
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &row.ProjectID, Action: "phase.skipped", ObjectType: "requirement", ObjectID: &row.ID, Label: row.Code,
		Detail: map[string]any{"phase": phase, "reason": reason},
	}); err != nil {
		return err
	}
	if phase == string(domain.PhaseDesign) && row.VersionID != nil {
		return s.maybeDesignBaseline(ctx, q, actor, row.ProjectID, *row.VersionID)
	}
	return nil
}

func (s *Service) resolveVersion(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, code string) (storedb.Version, error) {
	if code == "" {
		row, err := q.LatestOpenVersion(ctx, projectID)
		if errors.Is(err, pgx.ErrNoRows) {
			return storedb.Version{}, invalid("body.version", "create a version first")
		}
		return row, err
	}
	row, err := q.GetVersionByCode(ctx, storedb.GetVersionByCodeParams{ProjectID: projectID, Code: code})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Version{}, ErrNotFound
	}
	return row, err
}

func docsOrEmpty(docs []string) []string {
	if docs == nil {
		return []string{}
	}
	return docs
}

func listRequirementItems(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, versionID *uuid.UUID, filter RequirementFilter) ([]Requirement, error) {
	items := []Requirement{}
	add := func(item Requirement) {
		if matchesRequirement(item, filter) {
			items = append(items, item)
		}
	}
	params := storedb.FilterRequirementsParams{HandoffState: filter.Handoff, ParticipantID: filter.ParticipantID, Unassigned: filter.ModuleID == "none", ProjectID: projectID, Pool: filter.Pool, VersionID: versionID, Trash: filter.State == "trash", Closed: filter.State == "closed"}
	if filter.ModuleID != "" && !params.Unassigned {
		id, err := uuid.Parse(filter.ModuleID)
		if err != nil {
			return nil, invalid("query.moduleId", "unknown module")
		}
		params.ModuleID = &id
	}
	if filter.Overview {
		rows, err := q.ListRequirementOverview(ctx, storedb.ListRequirementOverviewParams(params))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			item := requirementSummary(storedb.Requirement{
				ID: row.ID, Code: row.Code, Name: row.Name, Priority: row.Priority, OwnerID: row.OwnerID,
				ProductID: row.ProductID, DeveloperID: row.DeveloperID, TesterID: row.TesterID, Handoff: row.Handoff, HandoffNote: row.HandoffNote, TestEnvironment: row.TestEnvironment,
				StoryPoints: row.StoryPoints, Source: row.Source, RaisedBy: row.RaisedBy, ModuleID: row.ModuleID, DueOn: row.DueOn,
				SortOrder: row.SortOrder, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, Relation: row.Relation, Appended: row.Appended,
				RowVersion: row.RowVersion, ClosedAt: row.ClosedAt, DeletedAt: row.DeletedAt, ArchivedAfterGate: row.ArchivedAfterGate,
			})
			item.NoAcceptance = row.NoAcceptance
			add(item)
		}
		return items, nil
	}
	rows, err := q.FilterRequirements(ctx, params)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		add(requirementSummary(row))
	}
	return items, nil
}

func fillRequirementMetadata(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, items []Requirement, includeBugs bool) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(items))
	byID := make(map[uuid.UUID]*Requirement, len(items))
	for i := range items {
		ids[i] = items[i].ID
		byID[ids[i]] = &items[i]
	}
	rows, err := q.ListRequirementMetadata(ctx, storedb.ListRequirementMetadataParams{ProjectID: projectID, Ids: ids, IncludeBugs: includeBugs})
	if err != nil {
		return err
	}
	for _, row := range rows {
		item := byID[row.ID]
		item.RegisteredBy, item.RegisteredKind = row.RegisteredBy, row.RegisteredKind
		item.BusinessConfirmedBy, item.BusinessConfirmedAt = row.BusinessConfirmedBy, stamp(row.BusinessConfirmedAt)
		item.ModuleName = row.ModuleName
		if includeBugs {
			item.Bugs = &RequirementBugs{Total: int(row.Total), Unclosed: int(row.Unclosed)}
		}
	}
	return nil
}

func requirementSummary(row storedb.Requirement) Requirement {
	item := Requirement{
		ProductID: row.ProductID, DeveloperID: row.DeveloperID, TesterID: row.TesterID, Handoff: row.Handoff, HandoffNote: row.HandoffNote, TestEnvironment: row.TestEnvironment,
		RowVersion: int(row.RowVersion), ClosedAt: stamp(row.ClosedAt), DeletedAt: stamp(row.DeletedAt), ArchivedAfterGate: row.ArchivedAfterGate,
		ID: row.ID, Code: row.Code, Name: row.Name, Priority: row.Priority, DocPath: row.DocPath,
		OwnerID: row.OwnerID, ModuleID: row.ModuleID, DueOn: formatDate(row.DueOn), NoAcceptance: trim(row.Acceptance) == "",
		Body: row.Body, Acceptance: row.Acceptance, SortOrder: int(row.SortOrder), StoryPoints: row.StoryPoints,
		Source: row.Source, RaisedBy: row.RaisedBy, ConfirmedBy: row.ConfirmedBy, ConfirmVia: row.ConfirmVia,
		Relation: row.Relation, AffectedDocs: docsOrEmpty(row.AffectedDocs),
		Appended: row.Appended, AppendReason: row.AppendReason,
		CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: row.UpdatedAt.UTC().Format(time.RFC3339),
		Children:  []RequirementLink{}, Revisions: []RequirementRevision{},
	}
	if row.ConfirmedAt != nil {
		item.ConfirmedAt = row.ConfirmedAt.UTC().Format(time.RFC3339)
	}
	if row.AppendedAt != nil {
		item.AppendedAt = row.AppendedAt.UTC().Format(time.RFC3339)
	}
	return item
}

// Load the six gates, task counts and display references for a whole page in one trip.
func fillRequirementPhases(ctx context.Context, q *storedb.Queries, m membership, items []Requirement) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	rows, err := q.ListRequirementPhaseDetails(ctx, storedb.ListRequirementPhaseDetailsParams{ProjectID: m.Project.ID, Ids: ids})
	if err != nil {
		return err
	}
	changes, err := q.ListRequirementChanges(ctx, storedb.ListRequirementChangesParams{ProjectID: m.Project.ID, Ids: ids})
	if err != nil {
		return err
	}
	sources := make(map[uuid.UUID]string, len(changes))
	for _, change := range changes {
		sources[change.ID] = change.Code
	}
	byID := make(map[uuid.UUID]map[string]*storedb.ListRequirementPhaseDetailsRow, len(ids))
	for i := range rows {
		row := &rows[i]
		id := row.RequirementPhase.RequirementID
		if byID[id] == nil {
			byID[id] = make(map[string]*storedb.ListRequirementPhaseDetailsRow)
		}
		byID[id][row.RequirementPhase.Phase] = row
	}
	for i := range items {
		item := &items[i]
		item.ChangeSource = sources[item.ID]
		var earlier []domain.Status
		taskCounts := make([]int64, 0, len(byID[item.ID]))
		for _, phase := range domain.AllPhases() {
			data := byID[item.ID][string(phase)]
			if data == nil {
				return ErrNotFound
			}
			current := data.RequirementPhase
			gate := domain.GateFromEarlier(earlier, current.ForcedOpen)
			earlier = append(earlier, domain.Status(current.Status))
			actions := []string{}
			if data.VersionCode != "" && item.ClosedAt == "" && item.DeletedAt == "" {
				actions = phaseActions(m, current, gate, int(data.OpenTasks), data.VersionStatus == "closed")
			}
			state := PhaseState{Phase: current.Phase, Status: current.Status, RowVersion: int(current.Version), AllowedActions: actions}
			if current.BlockerID != nil {
				state.BlockerID = current.BlockerID.String()
				state.BlockerSummary = data.BlockerSummary
			}
			if current.PendingReviewID != nil {
				state.ReviewID = current.PendingReviewID.String()
			}
			if phase == domain.PhaseRequirement {
				item.Version = data.VersionCode
				item.Related = data.RelatedCode
				item.BodyLocked = current.Status == string(domain.StatusPassed)
			}
			item.Phases = append(item.Phases, state)
			item.TaskCount += int(data.TaskCount)
			taskCounts = append(taskCounts, data.OpenTasks)
		}
		item.CurrentPhase = currentPhaseName(item.Phases)
		if item.Version != "" && item.ClosedAt == "" && item.DeletedAt == "" {
			for k := range item.Phases {
				p := &item.Phases[k]
				if p.Phase != item.CurrentPhase || byID[item.ID][p.Phase].VersionStatus == "closed" {
					continue
				}
				if m.can(domain.ActionSetPhase, false) == nil {
					if p.BlockerID != "" {
						p.AllowedActions = append(p.AllowedActions, "clear_blocker")
					} else if domain.CanBlock(domain.Status(p.Status), "pending") == nil {
						p.AllowedActions = append(p.AllowedActions, "report_blocker")
					}
				}
				if p.Status == string(domain.StatusInProgress) && m.can(domain.ActionRequestReview, false) == nil {
					p.AllowedActions = append(p.AllowedActions, "request_review")
				}
			}
		}
		open := item.ClosedAt == "" && item.DeletedAt == "" && byID[item.ID][string(domain.PhaseRequirement)].VersionStatus != "closed"
		if open && m.can(domain.ActionRequirement, false) == nil {
			item.HandoffActions = handoffActions(m, *item)
		}
		if open && !m.Agent && m.can(domain.ActionSetPhase, false) == nil {
			target, blocked := domain.QuickIteration(earlier, taskCounts)
			item.QuickTarget, item.QuickBlocked = string(target), blocked
		}
		item.AllowedActions = requirementActions(m, *item)
	}
	return nil
}

func (s *Service) requirementByRow(ctx context.Context, q *storedb.Queries, m membership, row storedb.Requirement) (Requirement, error) {
	items := []Requirement{requirementSummary(row)}
	if err := fillRequirementPhases(ctx, q, m, items); err != nil {
		return Requirement{}, err
	}
	if err := fillRequirementMetadata(ctx, q, m.Project.ID, items, true); err != nil {
		return Requirement{}, err
	}
	item := items[0]
	html, err := render.HTML(item.Body)
	if err != nil {
		return Requirement{}, err
	}
	item.BodyHTML = html
	relatedID := row.ID
	children, err := q.ListChildRequirements(ctx, storedb.ListChildRequirementsParams{ProjectID: row.ProjectID, RelatedRequirementID: &relatedID})
	if err != nil {
		return Requirement{}, err
	}
	for _, child := range children {
		item.Children = append(item.Children, RequirementLink{Code: child.Code, Name: child.Name, Relation: child.Relation})
	}
	revisions, err := q.ListRequirementRevisions(ctx, row.ID)
	if err != nil {
		return Requirement{}, err
	}
	for _, revision := range revisions {
		item.Revisions = append(item.Revisions, RequirementRevision{
			Body: revision.Body, Acceptance: revision.Acceptance, At: revision.CreatedAt,
		})
	}
	deps, err := s.RequirementDependencies(ctx, q, row.ID)
	if err != nil {
		return Requirement{}, err
	}
	item.Dependencies = deps
	deployed, err := s.RequirementDeployments(ctx, q, row.ID)
	if err != nil {
		return Requirement{}, err
	}
	item.Deployments = deployed
	return item, nil
}

func phaseGate(phases []storedb.RequirementPhase, phase domain.Phase) (storedb.RequirementPhase, domain.Gate, error) {
	byPhase := map[string]storedb.RequirementPhase{}
	var current storedb.RequirementPhase
	found := false
	for _, row := range phases {
		byPhase[row.Phase] = row
		if row.Phase == string(phase) {
			current = row
			found = true
		}
	}
	if !found {
		return storedb.RequirementPhase{}, domain.Gate{}, ErrNotFound
	}
	var earlier []domain.Status
	for _, item := range domain.AllPhases() {
		if item == phase {
			break
		}
		earlier = append(earlier, domain.Status(byPhase[string(item)].Status))
	}
	return current, domain.GateFromEarlier(earlier, current.ForcedOpen), nil
}

func phaseActions(m membership, row storedb.RequirementPhase, gate domain.Gate, openTasks int, versionClosed bool) []string {
	manager := m.Role == domain.RoleManager
	status := domain.Status(row.Status)
	out := []string{}
	if m.can(domain.ActionSetPhase, false) == nil && domain.CanStartPhase(status, gate, false, manager, m.Agent, "") == nil {
		out = append(out, "start")
	}
	if gate.AllowsWork() != nil && m.can(domain.ActionSkipOrForce, false) == nil &&
		domain.CanStartPhase(status, gate, true, manager, m.Agent, "reason") == nil {
		out = append(out, "force_start")
	}
	if m.can(domain.ActionSkipOrForce, false) == nil && domain.CanSkip(status, openTasks, manager, m.Agent, "reason") == nil {
		out = append(out, "skip")
	}
	if !versionClosed && m.can(domain.ActionPlan, false) == nil && domain.CanCreateTask(gate, false, manager, m.Agent, "") == nil && domain.CanAddTaskToPhase(status) == nil {
		out = append(out, "create_task")
	}
	return m.shown(out)
}

// Board returns the version gate, the requirement matrix and open blockers.
func (s *Service) Board(ctx context.Context, actor Actor, project, versionCode string, stuckOnly bool) (Board, error) {
	var out Board
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		versions, err := q.ListVersions(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		out.Versions = make([]Version, 0, len(versions))
		for _, row := range versions {
			item, err := s.loadVersion(ctx, q, row, versionActions(m, row.Status))
			if err != nil {
				return err
			}
			out.Versions = append(out.Versions, item)
		}
		if err := s.attachBoardEnvironments(ctx, q, m.Project.ID, &out); err != nil {
			return err
		}
		var version storedb.Version
		if versionCode == "" {
			version, err = q.LatestOpenVersion(ctx, m.Project.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				version, err = q.LatestClosedVersion(ctx, m.Project.ID)
			}
			if errors.Is(err, pgx.ErrNoRows) {
				out.Gates = emptyGates()
				out.Requirements = []BoardRow{}
				out.Blockers = []Blocker{}
				out.Dependencies = []DependencyRef{}
				out.Deployments = []Deployment{}
				out.Milestones.Overdue = []BoardMilestone{}
				out.PendingMine = s.countMine(ctx, q, m)
				if err := s.attachRepoLint(ctx, q, m.Project.ID, &out); err != nil {
					return err
				}
				return nil
			}
			if err != nil {
				return err
			}
		} else {
			version, err = s.resolveVersion(ctx, q, m.Project.ID, versionCode)
			if err != nil {
				return err
			}
		}
		view, err := s.loadVersion(ctx, q, version, versionActions(m, version.Status))
		if err != nil {
			return err
		}
		out.Version = &view
		reqs, err := q.ListRequirementsByVersion(ctx, storedb.ListRequirementsByVersionParams{ProjectID: m.Project.ID, VersionID: &version.ID})
		if err != nil {
			return err
		}
		tasks, err := q.ListTasksInProject(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		for _, task := range tasks {
			if task.RequirementID != nil || task.VersionID != version.ID || task.Status == string(domain.TaskStatusCancelled) {
				continue
			}
			out.VersionTaskTotal++
			if task.Status == string(domain.TaskStatusPendingReview) || task.Status == string(domain.TaskStatusPassed) {
				out.VersionTaskDone++
			}
		}
		phaseRows, err := q.ListRequirementPhasesForVersion(ctx, &version.ID)
		if err != nil {
			return err
		}
		blockers, err := q.OpenBlockersForVersion(ctx, &version.ID)
		if err != nil {
			return err
		}
		out.Blockers = make([]Blocker, 0, len(blockers))
		ids := make([]uuid.UUID, 0, len(blockers))
		for _, blocker := range blockers {
			ids = append(ids, blocker.ID)
			out.Blockers = append(out.Blockers, Blocker{
				ID: blocker.ID, Summary: blocker.Summary, WaitingOn: blocker.WaitingOn,
				StartedOn: blocker.StartedOn.Format("2006-01-02"), Status: "open", Requirements: []string{},
				DependencyID: blocker.DependencyID,
			})
		}
		links, err := q.ListBlockerRequirements(ctx, ids)
		if err != nil && len(ids) > 0 {
			return err
		}
		summaryByReq := map[uuid.UUID]string{}
		for _, link := range links {
			summaryByReq[link.RequirementID] = summaryOf(out.Blockers, link.BlockerID)
			for i := range out.Blockers {
				if out.Blockers[i].ID == link.BlockerID {
					out.Blockers[i].Requirements = append(out.Blockers[i].Requirements, link.Code)
				}
			}
		}
		configs, err := s.phaseConfigs(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		coverage, comments, lastVote, err := s.loadCoverage(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		out.Gates = s.gates(view, phaseRows, configs)
		out.CurrentPhase = currentGate(out.Gates)
		members, err := q.ListProjectMembers(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		ownerNames := map[uuid.UUID]string{}
		for _, member := range members {
			if member.Kind == string(KindHuman) && member.UserID != nil {
				ownerNames[*member.UserID] = member.DisplayName
			}
		}
		out.Requirements = make([]BoardRow, 0, len(reqs))
		for _, req := range reqs {
			row := BoardRow{
				Code: req.Code, Name: req.Name, Phases: make([]string, len(domain.AllPhases())), Blocker: "—",
				Appended: req.Appended, AppendReason: req.AppendReason,
			}
			if req.OwnerID != nil {
				row.OwnerID = req.OwnerID.String()
				row.OwnerName = ownerNames[*req.OwnerID]
			}
			stuck := false
			for i, phase := range domain.AllPhases() {
				for _, pr := range phaseRows {
					if pr.RequirementID == req.ID && pr.Phase == string(phase) {
						row.Phases[i] = pr.Status
						if pr.Status == string(domain.StatusBlocked) {
							stuck = true
						}
					}
				}
			}
			for _, task := range tasks {
				if task.RequirementID != nil && *task.RequirementID == req.ID && task.Status != string(domain.TaskStatusCancelled) {
					row.TaskTotal++
					if task.Status == string(domain.TaskStatusPendingReview) || task.Status == string(domain.TaskStatusPassed) {
						row.TaskDone++
					}
				}
			}
			if text, ok := summaryByReq[req.ID]; ok {
				row.Blocker = text
			}
			if len(domain.AcceptanceLines(req.Acceptance)) == 0 {
				row.NoAcceptance = true
			}
			if phase := inProgressPhase(row.Phases); phase != "" {
				row.Rejection = s.rejectionFor(coverage, comments, lastVote, req.ID, phase)
			}
			if stuckOnly && !stuck {
				continue
			}
			out.Requirements = append(out.Requirements, row)
		}
		deps, err := s.BoardDependencies(ctx, q, m.Project.ID, version.ID)
		if err != nil {
			return err
		}
		out.Dependencies = deps
		deployed, err := s.BoardDeployments(ctx, q, m.Project.ID, version.ID)
		if err != nil {
			return err
		}
		out.Deployments = deployed
		out.PendingMine = s.countMine(ctx, q, m)
		if err := s.attachBoardMilestones(ctx, q, m.Project.ID, version.ID, &out); err != nil {
			return err
		}
		if err := s.attachRepoLint(ctx, q, m.Project.ID, &out); err != nil {
			return err
		}
		return nil
	})
	if out.Requirements == nil {
		out.Requirements = []BoardRow{}
	}
	if out.Blockers == nil {
		out.Blockers = []Blocker{}
	}
	if out.Dependencies == nil {
		out.Dependencies = []DependencyRef{}
	}
	if out.Deployments == nil {
		out.Deployments = []Deployment{}
	}
	if out.Versions == nil {
		out.Versions = []Version{}
	}
	if out.Gates == nil {
		out.Gates = emptyGates()
	}
	if out.Environments == nil {
		out.Environments = []BoardEnvironment{}
	}
	if out.Milestones.Overdue == nil {
		out.Milestones.Overdue = []BoardMilestone{}
	}
	return out, err
}

func (s *Service) gates(version Version, rows []storedb.ListRequirementPhasesForVersionRow, configs []PhaseConfig) []Gate {
	gates := make([]Gate, 0, len(domain.AllPhases()))
	for _, phase := range domain.AllPhases() {
		var gateRows []domain.GateRow
		var passedAt time.Time
		var havePassed bool
		passed := 0
		total := 0
		for _, row := range rows {
			if row.Phase != string(phase) {
				continue
			}
			counts := domain.CountsInGate(row.RequirementAppended, row.RequirementExemptPhases, phase)
			gateRows = append(gateRows, domain.GateRow{Status: domain.Status(row.Status), Count: counts})
			if !counts {
				continue
			}
			total++
			if row.Status == string(domain.StatusPassed) {
				passed++
			}
			when := row.UpdatedAt
			if row.PassedAt != nil && !row.PassedAt.IsZero() {
				when = *row.PassedAt
			}
			if row.Status == string(domain.StatusPassed) && (!havePassed || when.After(passedAt)) {
				passedAt = when
				havePassed = true
			}
		}
		status, excluded := domain.SummarizeGate(gateRows)
		gate := Gate{Phase: string(phase), Status: string(status), Approvers: []string{}, Appended: excluded, Passed: passed, Total: total}
		for _, plan := range version.Phases {
			if plan.Phase == string(phase) {
				gate.PlannedOn = plan.PlannedOn
			}
		}
		if status == domain.StatusPassed && havePassed {
			gate.PassedOn = s.dayText(&passedAt)
		}
		for _, cfg := range configs {
			if cfg.Phase == string(phase) {
				for _, member := range cfg.Approvers {
					gate.Approvers = append(gate.Approvers, member.Name)
				}
			}
		}
		gates = append(gates, gate)
	}
	return gates
}

// currentGate is the board's "current phase" card: the first gate that is not passed or skipped.
func currentGate(gates []Gate) string {
	statuses := make([]domain.Status, len(gates))
	for i, gate := range gates {
		statuses[i] = domain.Status(gate.Status)
	}
	if idx, ok := domain.CurrentIndex(statuses); ok {
		return string(domain.AllPhases()[idx])
	}
	return ""
}

func emptyGates() []Gate {
	gates := make([]Gate, 0, len(domain.AllPhases()))
	for _, phase := range domain.AllPhases() {
		gates = append(gates, Gate{Phase: string(phase), Status: string(domain.StatusNotStarted), Approvers: []string{}})
	}
	return gates
}

func summaryOf(blockers []Blocker, id uuid.UUID) string {
	for _, blocker := range blockers {
		if blocker.ID == id {
			return blocker.Summary
		}
	}
	return ""
}
