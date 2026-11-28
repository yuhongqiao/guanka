package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// RequirementInput registers or updates a requirement.
type RequirementInput struct {
	Version  string
	Name     string
	Priority string
	DocPath  string
	OwnerID  *uuid.UUID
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
		if err := m.can(domain.ActionPlan, false); err != nil {
			return err
		}
		if _, err := q.LockProject(ctx, m.Project.ID); err != nil {
			return err
		}
		version, err := s.resolveVersion(ctx, q, m.Project.ID, trim(in.Version))
		if err != nil {
			return err
		}
		if _, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: version.ID, ProjectID: m.Project.ID}); err != nil {
			return err
		}
		if v := domain.ClosedVersion(version.Status == "closed"); v != nil {
			return v
		}
		if in.OwnerID != nil {
			if _, err := q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: m.Project.ID, UserID: in.OwnerID}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return invalid("body.ownerId", "the owner must be an active human member")
				}
				return err
			}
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
		row, err := q.InsertRequirement(ctx, storedb.InsertRequirementParams{
			ProjectID: m.Project.ID, VersionID: &version.ID, Number: number, Code: code,
			Name: in.Name, Priority: in.Priority, OwnerID: in.OwnerID, DocPath: doc,
		})
		if err != nil {
			return err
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
			if _, err := q.InsertRequirementPhase(ctx, storedb.InsertRequirementPhaseParams{
				RequirementID: row.ID, Phase: string(phase), Status: status,
				EditorKind: ek, EditorUserID: eu, EditorAgentID: ea,
			}); err != nil {
				return err
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "requirement.registered", ObjectType: "requirement", ObjectID: &row.ID, Label: code,
		}); err != nil {
			return err
		}
		out, err = s.requirementView(ctx, q, m, row, version.Code, version.Status == "closed")
		return err
	})
	return out, err
}

// ListRequirements lists requirements, optionally for one version.
func (s *Service) ListRequirements(ctx context.Context, actor Actor, project, version string) (Page[Requirement], error) {
	var out Page[Requirement]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		var rows []storedb.Requirement
		if version != "" {
			ver, err := s.resolveVersion(ctx, q, m.Project.ID, version)
			if err != nil {
				return err
			}
			rows, err = q.ListRequirementsByVersion(ctx, storedb.ListRequirementsByVersionParams{ProjectID: m.Project.ID, VersionID: &ver.ID})
			if err != nil {
				return err
			}
		} else {
			rows, err = q.ListRequirementsByProject(ctx, m.Project.ID)
			if err != nil {
				return err
			}
		}
		items := make([]Requirement, 0, len(rows))
		for _, row := range rows {
			item, err := s.requirementByRow(ctx, q, m, row)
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
		row, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: code})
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

// UpdateRequirement changes the name, priority, owner or document path.
func (s *Service) UpdateRequirement(ctx context.Context, actor Actor, project, code string, in RequirementInput) (Requirement, error) {
	var out Requirement
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionPlan, false); err != nil {
			return err
		}
		row, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: code})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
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
		if trim(in.DocPath) != "" {
			doc = trim(in.DocPath)
		}
		if !domain.AcceptDocPath(doc) {
			return invalid("body.docPath", "use an http(s) URL or a relative path")
		}
		owner := row.OwnerID
		if in.OwnerID != nil {
			if _, err := q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: m.Project.ID, UserID: in.OwnerID}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return invalid("body.ownerId", "the owner must be an active human member")
				}
				return err
			}
			owner = in.OwnerID
		}
		updated, err := q.UpdateRequirement(ctx, storedb.UpdateRequirementParams{
			ID: row.ID, Name: name, Priority: priority, OwnerID: owner, DocPath: doc,
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "requirement.updated", ObjectType: "requirement", ObjectID: &row.ID, Label: row.Code,
			Detail: map[string]any{
				"before": map[string]any{"name": row.Name, "priority": row.Priority, "docPath": row.DocPath},
				"after":  map[string]any{"name": name, "priority": priority, "docPath": doc},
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
			return ErrConflict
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
				if _, err := s.insertDecision(ctx, q, actor, m.Project.ID, "强制放行 "+code+" 的"+phase, trim(in.Reason), ""); err != nil {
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
			if _, err := q.SkipRequirementPhase(ctx, storedb.SkipRequirementPhaseParams{
				ID: locked.ID, Version: locked.Version, EditorKind: kind, EditorUserID: userID, EditorAgentID: agentID, Note: trim(in.Reason),
			}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrConflict
				}
				return err
			}
			if _, err := s.insertDecision(ctx, q, actor, m.Project.ID, "跳过 "+code+" 的"+phase, trim(in.Reason), ""); err != nil {
				return err
			}
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &m.Project.ID, Action: "phase.skipped", ObjectType: "requirement", ObjectID: &row.ID, Label: code,
				Detail: map[string]any{"phase": phase},
			}); err != nil {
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

func (s *Service) requirementByRow(ctx context.Context, q *storedb.Queries, m membership, row storedb.Requirement) (Requirement, error) {
	versions, err := q.ListVersions(ctx, row.ProjectID)
	if err != nil {
		return Requirement{}, err
	}
	code := ""
	closed := false
	for _, item := range versions {
		if item.ID == deref(row.VersionID) {
			code = item.Code
			closed = item.Status == "closed"
		}
	}
	return s.requirementView(ctx, q, m, row, code, closed)
}

func (s *Service) requirementView(ctx context.Context, q *storedb.Queries, m membership, row storedb.Requirement, versionCode string, versionClosed bool) (Requirement, error) {
	phases, err := q.ListRequirementPhases(ctx, row.ID)
	if err != nil {
		return Requirement{}, err
	}
	states := make([]PhaseState, 0, len(domain.AllPhases()))
	for _, phase := range domain.AllPhases() {
		current, gate, err := phaseGate(phases, phase)
		if err != nil {
			return Requirement{}, err
		}
		reqID := row.ID
		n, err := q.CountOpenPhaseTasks(ctx, storedb.CountOpenPhaseTasksParams{RequirementID: &reqID, Phase: string(phase)})
		if err != nil {
			return Requirement{}, err
		}
		state := PhaseState{
			Phase: string(phase), Status: current.Status, RowVersion: int(current.Version),
			AllowedActions: phaseActions(m, current, gate, int(n), versionClosed),
		}
		if current.BlockerID != nil {
			state.BlockerID = current.BlockerID.String()
			if blocker, err := q.GetBlocker(ctx, storedb.GetBlockerParams{ID: *current.BlockerID, ProjectID: row.ProjectID}); err == nil {
				state.BlockerSummary = blocker.Summary
			}
		}
		if current.PendingReviewID != nil {
			state.ReviewID = current.PendingReviewID.String()
		}
		states = append(states, state)
	}
	return Requirement{
		ID: row.ID, Code: row.Code, Name: row.Name, Priority: row.Priority, DocPath: row.DocPath,
		OwnerID: row.OwnerID, Version: versionCode, Phases: states,
	}, nil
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
	return out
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
			item, err := s.loadVersion(ctx, q, row)
			if err != nil {
				return err
			}
			out.Versions = append(out.Versions, item)
		}
		var version storedb.Version
		if versionCode == "" {
			version, err = q.LatestOpenVersion(ctx, m.Project.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				out.Gates = emptyGates()
				out.Requirements = []BoardRow{}
				out.Blockers = []Blocker{}
				out.PendingMine = s.countMine(ctx, q, m)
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
		view, err := s.loadVersion(ctx, q, version)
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
		out.Gates = s.gates(view, phaseRows, configs)
		statuses := make([]domain.Status, len(out.Gates))
		for i, gate := range out.Gates {
			statuses[i] = domain.Status(gate.Status)
		}
		if idx, ok := domain.CurrentIndex(statuses); ok {
			out.CurrentPhase = string(domain.AllPhases()[idx])
		}
		out.Requirements = make([]BoardRow, 0, len(reqs))
		for _, req := range reqs {
			row := BoardRow{Code: req.Code, Name: req.Name, Phases: make([]string, len(domain.AllPhases())), Blocker: "—"}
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
			if stuckOnly && !stuck {
				continue
			}
			out.Requirements = append(out.Requirements, row)
		}
		out.PendingMine = s.countMine(ctx, q, m)
		return nil
	})
	if out.Requirements == nil {
		out.Requirements = []BoardRow{}
	}
	if out.Blockers == nil {
		out.Blockers = []Blocker{}
	}
	if out.Versions == nil {
		out.Versions = []Version{}
	}
	if out.Gates == nil {
		out.Gates = emptyGates()
	}
	return out, err
}

func (s *Service) gates(version Version, rows []storedb.ListRequirementPhasesForVersionRow, configs []PhaseConfig) []Gate {
	gates := make([]Gate, 0, len(domain.AllPhases()))
	for _, phase := range domain.AllPhases() {
		var statuses []domain.Status
		var passedAt time.Time
		var havePassed bool
		for _, row := range rows {
			if row.Phase != string(phase) {
				continue
			}
			statuses = append(statuses, domain.Status(row.Status))
			if row.Status == string(domain.StatusPassed) && (!havePassed || row.UpdatedAt.After(passedAt)) {
				passedAt = row.UpdatedAt
				havePassed = true
			}
		}
		status := domain.SummarizePhase(statuses)
		gate := Gate{Phase: string(phase), Status: string(status), Approvers: []string{}}
		for _, plan := range version.Phases {
			if plan.Phase == string(phase) {
				gate.PlannedOn = plan.PlannedOn
			}
		}
		if status == domain.StatusPassed && havePassed {
			gate.PassedOn = passedAt.In(s.Now().Location()).Format("2006-01-02")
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
