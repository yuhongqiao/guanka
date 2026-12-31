package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// GetTask returns one task with its assignee and planning fields.
func (s *Service) GetTask(ctx context.Context, actor Actor, project, ref string) (Task, error) {
	var out Task
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, label, err := s.findTask(ctx, q, m.Project.ID, ref)
		if err != nil {
			return err
		}
		out, err = s.presentTask(ctx, q, m, row, label)
		return err
	})
	return out, err
}

// UpdateTask changes priority, the due date, or the estimate.
func (s *Service) UpdateTask(ctx context.Context, actor Actor, project, ref string, in TaskInput) (Task, error) {
	return s.withTask(ctx, actor, project, ref, domain.ActionPlan, func(q *storedb.Queries, m membership, row storedb.Task, label string) (Task, error) {
		if v := domain.CanEditTaskPlan(domain.TaskStatus(row.Status)); v != nil {
			return Task{}, v
		}
		if touchesSchedule(in) {
			if _, err := s.lockOpenVersion(ctx, q, m, row.VersionID); err != nil {
				return Task{}, err
			}
		}
		var before planSnap
		if touchesSchedule(in) {
			var err error
			before, err = s.snapPlan(ctx, q, m.Project.ID, row)
			if err != nil {
				return Task{}, err
			}
		}
		updated, changed, err := s.applyTaskPlan(ctx, q, row, in)
		if err != nil {
			return Task{}, err
		}
		if hasPlacement(in) {
			name := linePtr(in)
			if err := s.editPlans(ctx, q, actor, m, row.VersionID, []planEdit{{
				at: -1, id: row.ID, line: name, clearLine: in.ClearLine, after: in.After, first: in.First, preds: in.Predecessors,
			}}, false); err != nil {
				return Task{}, err
			}
		}
		if touchesSchedule(in) {
			fresh, err := q.GetTaskInProject(ctx, storedb.GetTaskInProjectParams{ID: row.ID, ProjectID: m.Project.ID})
			if err != nil {
				return Task{}, err
			}
			after, err := s.snapPlan(ctx, q, m.Project.ID, fresh)
			if err != nil {
				return Task{}, err
			}
			sentenceLabel := after.wbs
			if sentenceLabel == "" {
				sentenceLabel = label
			}
			if sentence := changeSentence(sentenceLabel, before, after); sentence != "" {
				if err := s.record(ctx, q, actor, ActivityInput{
					ProjectID: &m.Project.ID, Action: "task.updated", ObjectType: "task", ObjectID: &row.ID, Label: planTag(label, row.Name),
					Detail: map[string]any{"reason": sentence},
				}); err != nil {
					return Task{}, err
				}
				return Task{}, nil
			}
		}
		if changed {
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &m.Project.ID, Action: "task.updated", ObjectType: "task", ObjectID: &row.ID, Label: label,
			}); err != nil {
				return Task{}, err
			}
		}
		_ = updated
		return Task{}, nil
	})
}

// AssignTask gives a waiting task to a member, which claims it, or moves a
// task in progress to someone else. Mail is left to the notification task.
func (s *Service) AssignTask(ctx context.Context, actor Actor, project, ref string, userID, agentID *uuid.UUID) (Task, error) {
	return s.withTask(ctx, actor, project, ref, domain.ActionPlan, func(q *storedb.Queries, m membership, row storedb.Task, label string) (Task, error) {
		updated, err := s.assignRow(ctx, q, actor, m, row, label, userID, agentID)
		if err != nil {
			return Task{}, err
		}
		return taskView(m, updated, label, "", "", ""), nil
	})
}

// LogEffort records time and updates the task's spent and remaining hours.
func (s *Service) LogEffort(ctx context.Context, actor Actor, project, ref string, in EffortInput) (Task, error) {
	in, day, err := cleanEffort(in, s.Now())
	if err != nil {
		return Task{}, err
	}
	return s.withTask(ctx, actor, project, ref, domain.ActionWorkTask, func(q *storedb.Queries, m membership, row storedb.Task, label string) (Task, error) {
		if v := domain.CanLogEffort(domain.TaskStatus(row.Status)); v != nil {
			return Task{}, v
		}
		kind, userID, agentID := actorCols(actor)
		if kind == nil {
			return Task{}, invalid("body.hours", "effort needs a person or an AI")
		}
		if _, err := q.InsertEffort(ctx, storedb.InsertEffortParams{
			TaskID: row.ID, ActorKind: *kind, UserID: userID, AgentID: agentID,
			SpentOn: day, Hours: in.Hours, RemainingHours: in.Remaining, Note: in.Note,
		}); err != nil {
			return Task{}, err
		}
		remaining := row.RemainingHours
		if in.Remaining != nil {
			remaining = in.Remaining
		}
		hours := in.Hours
		if _, err := q.AddTaskHours(ctx, storedb.AddTaskHoursParams{
			ID: row.ID, Hours: &hours, RemainingHours: remaining,
		}); err != nil {
			return Task{}, err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "effort.logged", ObjectType: "task", ObjectID: &row.ID, Label: label,
			Detail: map[string]any{"hours": in.Hours, "spentOn": formatDate(&day)},
		}); err != nil {
			return Task{}, err
		}
		return Task{}, nil
	})
}

// ListEfforts returns the time entries of one task, oldest first.
func (s *Service) ListEfforts(ctx context.Context, actor Actor, project, ref string) ([]Effort, error) {
	var out []Effort
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, _, err := s.findTask(ctx, q, m.Project.ID, ref)
		if err != nil {
			return err
		}
		entries, err := q.ListEffortsByTask(ctx, row.ID)
		if err != nil {
			return err
		}
		members, err := q.ListProjectMembers(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		users, agents := assigneeMaps(members)
		owners := ownerMap(members)
		out = make([]Effort, 0, len(entries))
		for _, entry := range entries {
			out = append(out, effortView(entry, users, agents, owners))
		}
		return nil
	})
	return out, err
}

// ExportTasks returns a CSV of every task matching the filter.
func (s *Service) ExportTasks(ctx context.Context, actor Actor, project string, filter TaskFilter) (string, error) {
	var file string
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		matched, err := s.matchTasks(ctx, q, actor, m, filter)
		if err != nil {
			return err
		}
		matched, err = orderTasks(matched, filter.Sort, filter.Order)
		if err != nil {
			return err
		}
		file = tasksCSV(matched)
		return nil
	})
	return file, err
}

// allVersions is the task list's "every version" query value.
// It is not a version code, so the filter does not look one up.
const allVersions = "all"

func (s *Service) matchTasks(ctx context.Context, q *storedb.Queries, actor Actor, m membership, filter TaskFilter) ([]Task, error) {
	var wantPriority int
	if filter.Priority != "" {
		n, err := strconv.Atoi(filter.Priority)
		if err != nil || n < 1 || n > 4 {
			return nil, invalid("query.priority", "priority must be from 1 to 4")
		}
		wantPriority = n
	}
	var assigneeID uuid.UUID
	filterAssignee := filter.Assignee != "" && filter.Assignee != "me"
	if filterAssignee {
		id, err := uuid.Parse(filter.Assignee)
		if err != nil {
			return nil, invalid("query.assignee", "assignee must be me or a member id")
		}
		assigneeID = id
	}
	rows, err := q.ListTasksInProject(ctx, m.Project.ID)
	if err != nil {
		return nil, err
	}
	sprints, err := q.ListProjectSprints(ctx, m.Project.ID)
	if err != nil {
		return nil, err
	}
	sprintCode := map[uuid.UUID]string{}
	activeSprint := map[uuid.UUID]bool{}
	sprintByCode := map[string][]uuid.UUID{}
	for _, sprint := range sprints {
		sprintCode[sprint.ID] = sprint.Code
		sprintByCode[sprint.Code] = append(sprintByCode[sprint.Code], sprint.ID)
		if sprint.Status == string(domain.SprintActive) {
			activeSprint[sprint.ID] = true
		}
	}
	var sprintID uuid.UUID
	sprintIDs := map[uuid.UUID]bool{}
	if filter.Sprint == "current" {
		for id := range activeSprint {
			sprintIDs[id] = true
		}
	} else if filter.Sprint != "" && filter.Sprint != "none" {
		if parsed, err := uuid.Parse(filter.Sprint); err == nil {
			if _, ok := sprintCode[parsed]; !ok {
				return nil, invalid("query.sprint", "unknown sprint")
			}
			sprintID = parsed
		} else if ids := sprintByCode[filter.Sprint]; len(ids) == 0 {
			return nil, invalid("query.sprint", "unknown sprint")
		} else {
			for _, id := range ids {
				sprintIDs[id] = true
			}
		}
	}
	versions, err := q.ListVersions(ctx, m.Project.ID)
	if err != nil {
		return nil, err
	}
	reqs, err := q.ListRequirementsByProject(ctx, m.Project.ID)
	if err != nil {
		return nil, err
	}
	members, err := q.ListProjectMembers(ctx, m.Project.ID)
	if err != nil {
		return nil, err
	}
	versionCode := map[uuid.UUID]string{}
	for _, version := range versions {
		versionCode[version.ID] = version.Code
	}
	reqCode := map[uuid.UUID]string{}
	for _, req := range reqs {
		reqCode[req.ID] = req.Code
	}
	users, agents := assigneeMaps(members)
	owners := ownerMap(members)
	matched := make([]Task, 0)
	for _, row := range rows {
		ref, req := taskRef(row, reqCode[deref(row.RequirementID)], versionCode[row.VersionID])
		if filter.Version != "" && filter.Version != allVersions && versionCode[row.VersionID] != filter.Version {
			continue
		}
		if filter.Requirement == "none" && row.RequirementID != nil {
			continue
		}
		if filter.Requirement != "" && filter.Requirement != "none" && req != filter.Requirement {
			continue
		}
		if filter.Phase != "" && row.Phase != filter.Phase {
			continue
		}
		if filter.Status != "" && row.Status != filter.Status {
			continue
		}
		if filter.Priority != "" && int(row.Priority) != wantPriority {
			continue
		}
		if filter.Assignee == "me" && !assigneeIs(actor, row) {
			continue
		}
		if filterAssignee {
			userHit := row.AssigneeUserID != nil && *row.AssigneeUserID == assigneeID
			agentHit := row.AssigneeAgentID != nil && *row.AssigneeAgentID == assigneeID
			if !userHit && !agentHit {
				continue
			}
		}
		name, _ := assigneeOf(users, agents, row)
		view := taskView(m, row, ref, req, versionCode[row.VersionID], name)
		view.AssigneeOwner = agentOwner(owners, row.AssigneeAgentID)
		if filter.Overdue && !view.Overdue {
			continue
		}
		if !taskMatchesQuery(view, filter.Query) {
			continue
		}
		if row.SprintID != nil {
			view.Sprint = sprintCode[*row.SprintID]
		}
		switch {
		case filter.Sprint == "none" && row.SprintID != nil:
			continue
		case filter.Sprint == "current" && (row.SprintID == nil || !sprintIDs[*row.SprintID]):
			continue
		case filter.Sprint != "" && filter.Sprint != "none" && filter.Sprint != "current":
			if sprintID != uuid.Nil {
				if row.SprintID == nil || *row.SprintID != sprintID {
					continue
				}
			} else if row.SprintID == nil || !sprintIDs[*row.SprintID] {
				continue
			}
		}
		matched = append(matched, view)
	}
	return matched, nil
}

func (s *Service) insertRequirementTask(ctx context.Context, q *storedb.Queries, actor Actor, m membership, reqCode string, in TaskInput) (Task, error) {
	in, err := cleanTask(in)
	if err != nil {
		return Task{}, err
	}
	req, version, err := s.prepareRequirementTask(ctx, q, m, reqCode, in.Phase)
	if err != nil {
		return Task{}, err
	}
	number, err := q.NextRequirementTaskNumber(ctx, req.ID)
	if err != nil {
		return Task{}, err
	}
	row, err := q.InsertTask(ctx, storedb.InsertTaskParams{
		VersionID: version.ID, Phase: in.Phase, RequirementID: &req.ID, Number: number,
		Code: taskCode(number), Name: in.Name, DoneWhen: in.DoneWhen,
	})
	if err != nil {
		return Task{}, err
	}
	return s.finishNewTask(ctx, q, actor, m, row, req.Code+"/"+row.Code, in)
}

func (s *Service) insertVersionTask(ctx context.Context, q *storedb.Queries, actor Actor, m membership, versionCode string, in TaskInput) (Task, error) {
	in, err := cleanTask(in)
	if err != nil {
		return Task{}, err
	}
	version, err := s.prepareVersionTask(ctx, q, m, versionCode, in.Phase)
	if err != nil {
		return Task{}, err
	}
	number, err := q.NextVersionTaskNumber(ctx, version.ID)
	if err != nil {
		return Task{}, err
	}
	row, err := q.InsertTask(ctx, storedb.InsertTaskParams{
		VersionID: version.ID, Phase: in.Phase, Number: number, Code: taskCode(number), Name: in.Name, DoneWhen: in.DoneWhen,
	})
	if err != nil {
		return Task{}, err
	}
	return s.finishNewTask(ctx, q, actor, m, row, version.Code+"/"+row.Code, in)
}

func (s *Service) prepareRequirementTask(ctx context.Context, q *storedb.Queries, m membership, reqCode, phase string) (storedb.Requirement, storedb.Version, error) {
	req, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: reqCode})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Requirement{}, storedb.Version{}, ErrNotFound
	}
	if err != nil {
		return storedb.Requirement{}, storedb.Version{}, err
	}
	if v := domain.TaskNeedsVersion(req.VersionID != nil); v != nil {
		return storedb.Requirement{}, storedb.Version{}, v
	}
	version, err := s.versionByID(ctx, q, m.Project.ID, *req.VersionID)
	if err != nil {
		return storedb.Requirement{}, storedb.Version{}, err
	}
	if v := domain.ClosedVersion(version.Status == "closed"); v != nil {
		return storedb.Requirement{}, storedb.Version{}, v
	}
	locked, err := q.LockRequirementPhase(ctx, storedb.LockRequirementPhaseParams{RequirementID: req.ID, Phase: phase})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Requirement{}, storedb.Version{}, invalid("body.phase", "unknown phase")
	}
	if err != nil {
		return storedb.Requirement{}, storedb.Version{}, err
	}
	phases, err := q.ListRequirementPhases(ctx, req.ID)
	if err != nil {
		return storedb.Requirement{}, storedb.Version{}, err
	}
	_, gate, err := phaseGate(phases, domain.Phase(phase))
	if err != nil {
		return storedb.Requirement{}, storedb.Version{}, err
	}
	status := domain.Status(locked.Status)
	if domain.CanAddTaskToPhase(status) != nil {
		return storedb.Requirement{}, storedb.Version{}, phaseClosedError(false, version.Code, req.Code, phase, status, phasesOpenForRequirement(phases))
	}
	if v := domain.CanCreateTask(gate, false, m.Role == domain.RoleManager, m.Agent, ""); v != nil {
		return storedb.Requirement{}, storedb.Version{}, annotateBlockingPhase(v, phases, domain.Phase(phase))
	}
	return req, version, nil
}

// annotateBlockingPhase names the earliest earlier phase that is still closed,
// so create_task can tell an agent which gate to pass first.
func annotateBlockingPhase(v *domain.Violation, phases []storedb.RequirementPhase, target domain.Phase) *domain.Violation {
	if v == nil || v.Code != domain.CodePreviousPhaseNotPassed {
		return v
	}
	statusOf := map[string]domain.Status{}
	for _, row := range phases {
		statusOf[row.Phase] = domain.Status(row.Status)
	}
	for _, item := range domain.AllPhases() {
		if item == target {
			break
		}
		status := statusOf[string(item)]
		if status != domain.StatusPassed && status != domain.StatusSkipped {
			v.Details = append(v.Details, domain.Detail{Location: "phase", Message: string(item)})
			break
		}
	}
	return v
}

func (s *Service) prepareVersionTask(ctx context.Context, q *storedb.Queries, m membership, versionCode, phase string) (storedb.Version, error) {
	version, err := s.resolveVersion(ctx, q, m.Project.ID, versionCode)
	if err != nil {
		return storedb.Version{}, err
	}
	locked, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: version.ID, ProjectID: m.Project.ID})
	if err != nil {
		return storedb.Version{}, err
	}
	if v := domain.ClosedVersion(locked.Status == "closed"); v != nil {
		return storedb.Version{}, v
	}
	rows, err := q.ListRequirementPhasesForVersion(ctx, &locked.ID)
	if err != nil {
		return storedb.Version{}, err
	}
	status := versionPhaseStatus(rows, phase)
	if domain.CanAddTaskToPhase(status) != nil {
		return storedb.Version{}, phaseClosedError(true, locked.Code, "", phase, status, phasesOpenForVersion(rows))
	}
	return locked, nil
}

// PhaseClosedError is a phase that takes no new tasks. Version is true for a
// version-level task, so MCP can point at the phases named in the message.
// Unwrap keeps the HTTP status on the violation.
type PhaseClosedError struct {
	Violation *domain.Violation
	Version   bool
}

func (e *PhaseClosedError) Error() string {
	if e == nil || e.Violation == nil {
		return "phase closed"
	}
	return e.Violation.Error()
}

func (e *PhaseClosedError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Violation
}

func phaseClosedError(versionLevel bool, versionCode, requirement, phase string, status domain.Status, open []domain.Phase) *PhaseClosedError {
	list := "none"
	if len(open) > 0 {
		names := make([]string, len(open))
		for i, item := range open {
			names[i] = string(item)
		}
		list = strings.Join(names, ", ")
	}
	message := fmt.Sprintf("phase %s of %s is %s and takes no new tasks; phases that still take new tasks: %s", phase, versionCode, status, list)
	if requirement != "" {
		message = fmt.Sprintf("phase %s of %s in %s is %s and takes no new tasks; phases that still take new tasks: %s", phase, requirement, versionCode, status, list)
	}
	return &PhaseClosedError{
		Version: versionLevel,
		Violation: &domain.Violation{
			Code:    domain.CodeStatusNotAllowed,
			Message: message,
			Details: []domain.Detail{{Location: "body.phase", Message: phase}},
		},
	}
}

func versionPhaseStatus(rows []storedb.ListRequirementPhasesForVersionRow, phase string) domain.Status {
	var statuses []domain.Status
	for _, row := range rows {
		if row.Phase == phase {
			statuses = append(statuses, domain.Status(row.Status))
		}
	}
	return domain.SummarizePhase(statuses)
}

func phasesOpenForVersion(rows []storedb.ListRequirementPhasesForVersionRow) []domain.Phase {
	var open []domain.Phase
	for _, phase := range domain.AllPhases() {
		if domain.CanAddTaskToPhase(versionPhaseStatus(rows, string(phase))) == nil {
			open = append(open, phase)
		}
	}
	return open
}

func phasesOpenForRequirement(phases []storedb.RequirementPhase) []domain.Phase {
	statusOf := map[string]domain.Status{}
	for _, row := range phases {
		statusOf[row.Phase] = domain.Status(row.Status)
	}
	var open []domain.Phase
	for _, phase := range domain.AllPhases() {
		status, ok := statusOf[string(phase)]
		if !ok {
			status = domain.StatusNotStarted
		}
		if domain.CanAddTaskToPhase(status) == nil {
			open = append(open, phase)
		}
	}
	return open
}

func (s *Service) finishNewTask(ctx context.Context, q *storedb.Queries, actor Actor, m membership, row storedb.Task, label string, in TaskInput) (Task, error) {
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &m.Project.ID, Action: "task.created", ObjectType: "task", ObjectID: &row.ID, Label: label,
	}); err != nil {
		return Task{}, err
	}
	row, _, err := s.applyTaskPlan(ctx, q, row, in)
	if err != nil {
		return Task{}, err
	}
	if !in.DeferPlan && hasPlanFields(in) {
		if err := s.placePending(ctx, q, actor, m, []pendingPlan{{at: -1, id: row.ID, in: in}}); err != nil {
			return Task{}, err
		}
		row, err = q.GetTaskInProject(ctx, storedb.GetTaskInProjectParams{ID: row.ID, ProjectID: m.Project.ID})
		if err != nil {
			return Task{}, err
		}
	}
	if in.AssigneeUser != nil || in.AssigneeAgent != nil {
		row, err = s.assignRow(ctx, q, actor, m, row, label, in.AssigneeUser, in.AssigneeAgent)
		if err != nil {
			return Task{}, err
		}
	}
	return s.presentTask(ctx, q, m, row, label)
}

func (s *Service) applyTaskPlan(ctx context.Context, q *storedb.Queries, row storedb.Task, in TaskInput) (storedb.Task, bool, error) {
	if in.Priority == nil && in.DueOn == nil && !in.ClearDue && in.Estimate == nil && !in.ClearEstimate && in.StartsOn == nil && !in.ClearStart {
		return row, false, nil
	}
	priority := row.Priority
	if in.Priority != nil {
		if *in.Priority < 1 || *in.Priority > 4 {
			return row, false, invalid("body.priority", "priority must be from 1 to 4")
		}
		priority = int32(*in.Priority)
	}
	estimate := row.EstimateHours
	if in.ClearEstimate {
		estimate = nil
	}
	if in.Estimate != nil {
		if *in.Estimate < 0 || math.IsNaN(*in.Estimate) || math.IsInf(*in.Estimate, 0) {
			return row, false, invalid("body.estimateHours", "estimate cannot be negative")
		}
		estimate = in.Estimate
	}
	start, due, v := domain.ApplyTaskDates(row.StartsOn, row.DueOn, domain.DateChange{
		Due: in.DueOn, ClearDue: in.ClearDue, Start: in.StartsOn, ClearStart: in.ClearStart,
	})
	if v != nil {
		return row, false, planDateInvalid(planEdit{
			at: -1, start: in.StartsOn, clearStart: in.ClearStart, due: in.DueOn, clearDue: in.ClearDue,
		}, row.StartsOn, row.DueOn)
	}
	changed := priority != row.Priority || !sameDay(due, row.DueOn) || !sameFloat(estimate, row.EstimateHours) || !sameDay(start, row.StartsOn)
	if !changed {
		return row, false, nil
	}
	updated, err := q.UpdateTaskPlan(ctx, storedb.UpdateTaskPlanParams{
		ID: row.ID, Priority: priority, DueOn: due, EstimateHours: estimate, StartsOn: start,
	})
	return updated, true, err
}

func (s *Service) assignRow(ctx context.Context, q *storedb.Queries, actor Actor, m membership, row storedb.Task, label string, userID, agentID *uuid.UUID) (storedb.Task, error) {
	if (userID == nil) == (agentID == nil) {
		return row, invalid("body.userId", "choose a person or an AI")
	}
	if v := domain.CanAssignTask(domain.TaskStatus(row.Status)); v != nil {
		return row, v
	}
	name, kind, user, agent, role, agentMember, err := s.resolveAssignee(ctx, q, m.Project.ID, userID, agentID)
	if err != nil {
		return row, err
	}
	if v := domain.CanWorkTask(role, agentMember, domain.Phase(row.Phase)); v != nil {
		return row, domain.AssigneeCannotWork(name, role, domain.Phase(row.Phase))
	}
	updated, err := q.AssignTask(ctx, storedb.AssignTaskParams{
		ID: row.ID, AssigneeKind: kind, AssigneeUserID: user, AssigneeAgentID: agent,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: "only a task that is waiting or in progress can be assigned"}
	}
	if err != nil {
		return row, err
	}
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &m.Project.ID, Action: "task.assigned", ObjectType: "task", ObjectID: &row.ID, Label: label,
		Detail: map[string]any{"assignee": name},
	}); err != nil {
		return row, err
	}
	if sameID(row.AssigneeUserID, user) && sameID(row.AssigneeAgentID, agent) {
		return updated, nil
	}
	s.refreshDesk(q, row.AssigneeUserID)
	return updated, s.deliver(ctx, q, actor, m.Project.ID, "task.assigned", label+" "+row.Name, "tasks/"+row.ID.String(), assigned(user, agent))
}

func (s *Service) resolveAssignee(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, userID, agentID *uuid.UUID) (string, *string, *uuid.UUID, *uuid.UUID, domain.Role, bool, error) {
	rows, err := q.ListProjectMembers(ctx, projectID)
	if err != nil {
		return "", nil, nil, nil, "", false, err
	}
	for _, row := range rows {
		if !memberActive(row) {
			continue
		}
		if userID != nil && row.Kind == string(KindHuman) && row.UserID != nil && *row.UserID == *userID {
			kind := string(KindHuman)
			return row.DisplayName, &kind, row.UserID, nil, domain.Role(row.Role), false, nil
		}
		if agentID != nil && row.Kind == string(KindAgent) && row.AgentID != nil && *row.AgentID == *agentID {
			kind := string(KindAgent)
			return row.DisplayName, &kind, nil, row.AgentID, domain.Role(row.Role), true, nil
		}
	}
	return "", nil, nil, nil, "", false, invalid("body.userId", "that person is not an active member")
}

func (s *Service) presentTask(ctx context.Context, q *storedb.Queries, m membership, row storedb.Task, label string) (Task, error) {
	version, err := s.versionByID(ctx, q, m.Project.ID, row.VersionID)
	if err != nil {
		return Task{}, err
	}
	req := ""
	if row.RequirementID != nil {
		reqs, err := q.ListRequirementsByProject(ctx, m.Project.ID)
		if err != nil {
			return Task{}, err
		}
		for _, item := range reqs {
			if item.ID == *row.RequirementID {
				req = item.Code
			}
		}
	}
	if label == "" {
		label, req = taskRef(row, req, version.Code)
	}
	members, err := q.ListProjectMembers(ctx, m.Project.ID)
	if err != nil {
		return Task{}, err
	}
	users, agents := assigneeMaps(members)
	name, _ := assigneeOf(users, agents, row)
	view := taskView(m, row, label, req, version.Code, name)
	view.AssigneeOwner = agentOwner(ownerMap(members), row.AssigneeAgentID)
	if row.SprintID != nil {
		sprintRow, err := q.GetSprint(ctx, storedb.GetSprintParams{ID: *row.SprintID, ProjectID: m.Project.ID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Task{}, err
		}
		if err == nil {
			view.Sprint = sprintRow.Code
		}
	}
	if err := s.fillTaskPlan(ctx, q, m.Project.ID, row, &view); err != nil {
		return Task{}, err
	}
	return view, nil
}

func ownerMap(rows []storedb.ListProjectMembersRow) map[uuid.UUID]string {
	owners := map[uuid.UUID]string{}
	for _, row := range rows {
		if row.AgentID != nil {
			owners[*row.AgentID] = row.OwnerName
		}
	}
	return owners
}

func agentOwner(owners map[uuid.UUID]string, agentID *uuid.UUID) string {
	if agentID == nil {
		return ""
	}
	return owners[*agentID]
}

func assigneeMaps(rows []storedb.ListProjectMembersRow) (map[uuid.UUID]string, map[uuid.UUID]string) {
	users := map[uuid.UUID]string{}
	agents := map[uuid.UUID]string{}
	for _, row := range rows {
		if row.Kind == string(KindHuman) && row.UserID != nil {
			users[*row.UserID] = row.DisplayName
		}
		if row.Kind == string(KindAgent) && row.AgentID != nil {
			agents[*row.AgentID] = row.DisplayName
		}
	}
	return users, agents
}

func assigneeOf(users, agents map[uuid.UUID]string, row storedb.Task) (string, string) {
	if row.AssigneeUserID != nil {
		return users[*row.AssigneeUserID], row.AssigneeUserID.String()
	}
	if row.AssigneeAgentID != nil {
		return agents[*row.AssigneeAgentID], row.AssigneeAgentID.String()
	}
	return "", ""
}

func memberActive(row storedb.ListProjectMembersRow) bool {
	if row.Status != "active" {
		return false
	}
	if row.Kind == string(KindHuman) {
		return row.UserStatus == "active"
	}
	if row.Kind == string(KindAgent) {
		return row.AgentEnabled
	}
	return false
}

func effortView(row storedb.Effort, users, agents, owners map[uuid.UUID]string) Effort {
	name := ""
	owner := ""
	if row.UserID != nil {
		name = users[*row.UserID]
	}
	if row.AgentID != nil {
		name = agents[*row.AgentID]
		owner = owners[*row.AgentID]
	}
	return Effort{
		ID: row.ID, ActorKind: row.ActorKind, ActorName: name, ActorOwner: owner, SpentOn: formatDate(&row.SpentOn),
		Hours: row.Hours, RemainingHours: row.RemainingHours, Note: row.Note,
	}
}

func tasksCSV(items []Task) string {
	var b strings.Builder
	b.WriteString("code,name,requirement,version,phase,assignee,status,priority,due,estimate,spent,remaining,overdue\n")
	for _, item := range items {
		b.WriteString(strings.Join([]string{
			csvCell(item.Code),
			csvCell(item.Name),
			csvCell(item.Requirement),
			csvCell(item.Version),
			csvCell(item.Phase),
			csvCell(item.AssigneeName),
			csvCell(item.Status),
			strconv.Itoa(item.Priority),
			csvCell(item.DueOn),
			hoursCell(item.EstimateHours),
			hoursCell(item.SpentHours),
			hoursCell(item.RemainingHours),
			strconv.FormatBool(item.Overdue),
		}, ",") + "\n")
	}
	return b.String()
}

func hoursCell(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', -1, 64)
}

func cleanEffort(in EffortInput, today time.Time) (EffortInput, time.Time, error) {
	if math.IsNaN(in.Hours) || math.IsInf(in.Hours, 0) || in.Hours <= 0 {
		return in, time.Time{}, invalid("body.hours", "hours must be greater than zero")
	}
	if in.Remaining != nil && (*in.Remaining < 0 || math.IsNaN(*in.Remaining) || math.IsInf(*in.Remaining, 0)) {
		return in, time.Time{}, invalid("body.remainingHours", "remaining hours cannot be negative")
	}
	in.Note = trim(in.Note)
	if strings.TrimSpace(in.SpentOn) == "" {
		year, month, day := today.In(time.Local).Date()
		return in, time.Date(year, month, day, 0, 0, 0, 0, time.UTC), nil
	}
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(in.SpentOn))
	if err != nil {
		return in, time.Time{}, invalid("body.spentOn", "use YYYY-MM-DD")
	}
	return in, parsed, nil
}

func sameDay(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.UTC().Format("2006-01-02") == right.UTC().Format("2006-01-02")
}

func sameFloat(left, right *float64) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}
