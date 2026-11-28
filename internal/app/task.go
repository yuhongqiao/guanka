package app

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// TaskInput creates a task.
type TaskInput struct {
	Phase    string
	Name     string
	DoneWhen string
}

// TaskFilter selects tasks. Requirement "none" means version-level tasks. Assignee "me" means the caller.
type TaskFilter struct {
	Requirement string
	Version     string
	Phase       string
	Assignee    string
	Status      string
	Limit       int
	Offset      int
}

// CreateRequirementTask adds a task on one phase of a requirement.
func (s *Service) CreateRequirementTask(ctx context.Context, actor Actor, project, reqCode string, in TaskInput) (Task, error) {
	in, err := cleanTask(in)
	if err != nil {
		return Task{}, err
	}
	var out Task
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionPlan, false); err != nil {
			return err
		}
		req, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: reqCode})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if v := domain.TaskNeedsVersion(req.VersionID != nil); v != nil {
			return v
		}
		version, err := s.versionByID(ctx, q, m.Project.ID, *req.VersionID)
		if err != nil {
			return err
		}
		if v := domain.ClosedVersion(version.Status == "closed"); v != nil {
			return v
		}
		locked, err := q.LockRequirementPhase(ctx, storedb.LockRequirementPhaseParams{RequirementID: req.ID, Phase: in.Phase})
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("body.phase", "unknown phase")
		}
		if err != nil {
			return err
		}
		phases, err := q.ListRequirementPhases(ctx, req.ID)
		if err != nil {
			return err
		}
		_, gate, err := phaseGate(phases, domain.Phase(in.Phase))
		if err != nil {
			return err
		}
		if v := domain.CanAddTaskToPhase(domain.Status(locked.Status)); v != nil {
			return v
		}
		if v := domain.CanCreateTask(gate, false, m.Role == domain.RoleManager, m.Agent, ""); v != nil {
			return v
		}
		number, err := q.NextRequirementTaskNumber(ctx, req.ID)
		if err != nil {
			return err
		}
		row, err := q.InsertTask(ctx, storedb.InsertTaskParams{
			VersionID: version.ID, Phase: in.Phase, RequirementID: &req.ID, Number: number,
			Code: taskCode(number), Name: in.Name, DoneWhen: in.DoneWhen,
		})
		if err != nil {
			return err
		}
		label := req.Code + "/" + row.Code
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "task.created", ObjectType: "task", ObjectID: &row.ID, Label: label,
		}); err != nil {
			return err
		}
		out = taskView(m, row, label, req.Code, version.Code, "")
		return nil
	})
	return out, err
}

// CreateVersionTask adds a task that is shared by the requirements of one phase.
func (s *Service) CreateVersionTask(ctx context.Context, actor Actor, project, versionCode string, in TaskInput) (Task, error) {
	in, err := cleanTask(in)
	if err != nil {
		return Task{}, err
	}
	var out Task
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionPlan, false); err != nil {
			return err
		}
		version, err := s.resolveVersion(ctx, q, m.Project.ID, versionCode)
		if err != nil {
			return err
		}
		locked, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: version.ID, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		if v := domain.ClosedVersion(locked.Status == "closed"); v != nil {
			return v
		}
		rows, err := q.ListRequirementPhasesForVersion(ctx, &locked.ID)
		if err != nil {
			return err
		}
		var statuses []domain.Status
		for _, row := range rows {
			if row.Phase == in.Phase {
				statuses = append(statuses, domain.Status(row.Status))
			}
		}
		if v := domain.CanAddTaskToPhase(domain.SummarizePhase(statuses)); v != nil {
			return v
		}
		number, err := q.NextVersionTaskNumber(ctx, locked.ID)
		if err != nil {
			return err
		}
		row, err := q.InsertTask(ctx, storedb.InsertTaskParams{
			VersionID: locked.ID, Phase: in.Phase, Number: number, Code: taskCode(number), Name: in.Name, DoneWhen: in.DoneWhen,
		})
		if err != nil {
			return err
		}
		label := locked.Code + "/" + row.Code
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "task.created", ObjectType: "task", ObjectID: &row.ID, Label: label,
		}); err != nil {
			return err
		}
		out = taskView(m, row, label, "", locked.Code, "")
		return nil
	})
	return out, err
}

// ListTasks returns tasks in a project.
func (s *Service) ListTasks(ctx context.Context, actor Actor, project string, filter TaskFilter) (Page[Task], error) {
	limit, offset, err := page(filter.Limit, filter.Offset)
	if err != nil {
		return Page[Task]{}, err
	}
	var out Page[Task]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListTasksInProject(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		versions, err := q.ListVersions(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		reqs, err := q.ListRequirementsByProject(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		versionCode := map[uuid.UUID]string{}
		for _, version := range versions {
			versionCode[version.ID] = version.Code
		}
		reqCode := map[uuid.UUID]string{}
		for _, req := range reqs {
			reqCode[req.ID] = req.Code
		}
		matched := make([]Task, 0)
		for _, row := range rows {
			ref, req := taskRef(row, reqCode[deref(row.RequirementID)], versionCode[row.VersionID])
			if filter.Version != "" && versionCode[row.VersionID] != filter.Version {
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
			if filter.Assignee == "me" && !assigneeIs(actor, row) {
				continue
			}
			matched = append(matched, taskView(m, row, ref, req, versionCode[row.VersionID], ""))
		}
		out.Total = len(matched)
		start := int(offset)
		if start > len(matched) {
			start = len(matched)
		}
		end := start + int(limit)
		if end > len(matched) {
			end = len(matched)
		}
		out.Items = append([]Task{}, matched[start:end]...)
		return nil
	})
	return out, err
}

// ClaimTask claims a task that nobody else has taken.
func (s *Service) ClaimTask(ctx context.Context, actor Actor, project, ref string) (Task, error) {
	return s.withTask(ctx, actor, project, ref, domain.ActionWorkTask, func(q *storedb.Queries, m membership, row storedb.Task, label string) (Task, error) {
		if v := domain.CanClaimTask(domain.TaskStatus(row.Status)); v != nil {
			return Task{}, v
		}
		kind, userID, agentID := actorCols(actor)
		updated, err := q.ClaimTask(ctx, storedb.ClaimTaskParams{
			ID: row.ID, AssigneeKind: kind, AssigneeUserID: userID, AssigneeAgentID: agentID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return Task{}, &domain.Violation{Code: domain.CodeTaskAlreadyClaimed, Message: "this task has already been claimed"}
		}
		if err != nil {
			return Task{}, err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "task.claimed", ObjectType: "task", ObjectID: &row.ID, Label: label,
		}); err != nil {
			return Task{}, err
		}
		return taskView(m, updated, label, "", "", ""), nil
	})
}

// ReleaseTask hands the caller's task back.
func (s *Service) ReleaseTask(ctx context.Context, actor Actor, project, ref string) (Task, error) {
	return s.withTask(ctx, actor, project, ref, domain.ActionWorkTask, func(q *storedb.Queries, m membership, row storedb.Task, label string) (Task, error) {
		if v := domain.CanReleaseTask(domain.TaskStatus(row.Status), assigneeIs(actor, row)); v != nil {
			return Task{}, v
		}
		kind, userID, agentID := actorCols(actor)
		updated, err := q.ReleaseTask(ctx, storedb.ReleaseTaskParams{
			ID: row.ID, AssigneeKind: kind, AssigneeUserID: userID, AssigneeAgentID: agentID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return Task{}, ErrConflict
		}
		if err != nil {
			return Task{}, err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "task.released", ObjectType: "task", ObjectID: &row.ID, Label: label,
		}); err != nil {
			return Task{}, err
		}
		return taskView(m, updated, label, "", "", ""), nil
	})
}

// CompleteTask moves the caller's task to pending review.
func (s *Service) CompleteTask(ctx context.Context, actor Actor, project, ref, evidence string) (Task, error) {
	return s.withTask(ctx, actor, project, ref, domain.ActionWorkTask, func(q *storedb.Queries, m membership, row storedb.Task, label string) (Task, error) {
		if v := domain.CanCompleteTask(domain.TaskStatus(row.Status), assigneeIs(actor, row), evidence); v != nil {
			return Task{}, v
		}
		kind, userID, agentID := actorCols(actor)
		updated, err := q.CompleteTask(ctx, storedb.CompleteTaskParams{
			ID: row.ID, AssigneeKind: kind, AssigneeUserID: userID, AssigneeAgentID: agentID, Evidence: trim(evidence),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return Task{}, ErrConflict
		}
		if err != nil {
			return Task{}, err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "task.completed", ObjectType: "task", ObjectID: &row.ID, Label: label,
		}); err != nil {
			return Task{}, err
		}
		return taskView(m, updated, label, "", "", ""), nil
	})
}

// CancelTask cancels a task that has not passed. rowVersion is required.
func (s *Service) CancelTask(ctx context.Context, actor Actor, project, ref string, rowVersion int, reason string) (Task, error) {
	return s.withTask(ctx, actor, project, ref, domain.ActionSkipOrForce, func(q *storedb.Queries, m membership, row storedb.Task, label string) (Task, error) {
		if int(row.Version) != rowVersion {
			return Task{}, ErrConflict
		}
		if v := domain.CanCancelTask(domain.TaskStatus(row.Status), m.Role == domain.RoleManager, m.Agent, reason); v != nil {
			return Task{}, v
		}
		updated, err := q.CancelTask(ctx, storedb.CancelTaskParams{ID: row.ID, Version: row.Version, CancelReason: trim(reason)})
		if errors.Is(err, pgx.ErrNoRows) {
			return Task{}, ErrConflict
		}
		if err != nil {
			return Task{}, err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "task.cancelled", ObjectType: "task", ObjectID: &row.ID, Label: label,
			Detail: map[string]any{"reason": trim(reason)},
		}); err != nil {
			return Task{}, err
		}
		return taskView(m, updated, label, "", "", ""), nil
	})
}

// markTasksPassed moves completed tasks of a passed review to passed. It runs in the caller's transaction.
func (s *Service) markTasksPassed(ctx context.Context, q *storedb.Queries, versionID uuid.UUID, phase string, requirementIDs []uuid.UUID) (int, error) {
	n := 0
	for _, id := range requirementIDs {
		reqID := id
		statuses, err := q.ListRequirementTaskStatuses(ctx, storedb.ListRequirementTaskStatusesParams{RequirementID: &reqID, Phase: phase})
		if err != nil {
			return 0, err
		}
		for _, status := range statuses {
			if status == string(domain.TaskStatusPendingReview) {
				n++
			}
		}
	}
	statuses, err := q.ListVersionTaskStatuses(ctx, storedb.ListVersionTaskStatusesParams{VersionID: versionID, Phase: phase})
	if err != nil {
		return 0, err
	}
	for _, status := range statuses {
		if status == string(domain.TaskStatusPendingReview) {
			n++
		}
	}
	if requirementIDs == nil {
		requirementIDs = []uuid.UUID{}
	}
	if err := q.PassReviewTasks(ctx, storedb.PassReviewTasksParams{
		Phase: phase, RequirementIds: requirementIDs, VersionID: versionID,
	}); err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Service) withTask(ctx context.Context, actor Actor, project, ref string, action domain.Action, fn func(*storedb.Queries, membership, storedb.Task, string) (Task, error)) (Task, error) {
	var out Task
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(action, false); err != nil {
			return err
		}
		row, label, err := s.findTask(ctx, q, m.Project.ID, ref)
		if err != nil {
			return err
		}
		out, err = fn(q, m, row, label)
		return err
	})
	return out, err
}

func (s *Service) findTask(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, ref string) (storedb.Task, string, error) {
	if id, err := uuid.Parse(ref); err == nil {
		row, err := q.GetTaskInProject(ctx, storedb.GetTaskInProjectParams{ID: id, ProjectID: projectID})
		if errors.Is(err, pgx.ErrNoRows) {
			return storedb.Task{}, "", ErrNotFound
		}
		if err != nil {
			return storedb.Task{}, "", err
		}
		label, err := s.taskLabel(ctx, q, projectID, row)
		return row, label, err
	}
	left, numText, ok := strings.Cut(ref, "/T")
	if !ok {
		return storedb.Task{}, "", ErrNotFound
	}
	number, err := strconv.Atoi(numText)
	if err != nil || number < 1 {
		return storedb.Task{}, "", ErrNotFound
	}
	if strings.HasPrefix(left, "REQ-") {
		row, err := q.GetRequirementTaskByNumber(ctx, storedb.GetRequirementTaskByNumberParams{
			ProjectID: projectID, Code: left, Number: int32(number),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return storedb.Task{}, "", ErrNotFound
		}
		return row, left + "/T" + numText, err
	}
	row, err := q.GetVersionTaskByNumber(ctx, storedb.GetVersionTaskByNumberParams{
		ProjectID: projectID, Code: left, Number: int32(number),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Task{}, "", ErrNotFound
	}
	return row, left + "/T" + numText, err
}

func (s *Service) taskLabel(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, row storedb.Task) (string, error) {
	versions, err := q.ListVersions(ctx, projectID)
	if err != nil {
		return "", err
	}
	version := ""
	for _, item := range versions {
		if item.ID == row.VersionID {
			version = item.Code
		}
	}
	if row.RequirementID == nil {
		return version + "/" + row.Code, nil
	}
	reqs, err := q.ListRequirementsByProject(ctx, projectID)
	if err != nil {
		return "", err
	}
	for _, req := range reqs {
		if req.ID == *row.RequirementID {
			return req.Code + "/" + row.Code, nil
		}
	}
	return row.Code, nil
}

func (s *Service) versionByID(ctx context.Context, q *storedb.Queries, projectID, versionID uuid.UUID) (storedb.Version, error) {
	rows, err := q.ListVersions(ctx, projectID)
	if err != nil {
		return storedb.Version{}, err
	}
	for _, row := range rows {
		if row.ID == versionID {
			return row, nil
		}
	}
	return storedb.Version{}, ErrNotFound
}

func cleanTask(in TaskInput) (TaskInput, error) {
	in.Phase = trim(in.Phase)
	in.Name = trim(in.Name)
	in.DoneWhen = trim(in.DoneWhen)
	if !domain.Phase(in.Phase).Valid() {
		return in, invalid("body.phase", "unknown phase")
	}
	if in.Name == "" {
		return in, invalid("body.name", "enter a name")
	}
	return in, nil
}

func assigneeIs(actor Actor, row storedb.Task) bool {
	if actor.Kind == KindHuman && row.AssigneeUserID != nil {
		return *row.AssigneeUserID == actor.UserID
	}
	if actor.Kind == KindAgent && row.AssigneeAgentID != nil {
		return *row.AssigneeAgentID == actor.AgentID
	}
	return false
}

func taskRef(row storedb.Task, req, version string) (string, string) {
	if row.RequirementID == nil {
		return version + "/" + row.Code, ""
	}
	return req + "/" + row.Code, req
}

func taskView(m membership, row storedb.Task, ref, req, version, assignee string) Task {
	kind := ""
	if row.AssigneeKind != nil {
		kind = *row.AssigneeKind
	}
	actions := []string{}
	mine := false
	if m.Member.UserID != nil && row.AssigneeUserID != nil && *m.Member.UserID == *row.AssigneeUserID {
		mine = true
	}
	if m.Member.AgentID != nil && row.AssigneeAgentID != nil && *m.Member.AgentID == *row.AssigneeAgentID {
		mine = true
	}
	status := domain.TaskStatus(row.Status)
	if m.can(domain.ActionWorkTask, false) == nil && domain.CanClaimTask(status) == nil {
		actions = append(actions, "claim")
	}
	if m.can(domain.ActionWorkTask, false) == nil && domain.CanReleaseTask(status, mine) == nil {
		actions = append(actions, "release")
	}
	if m.can(domain.ActionWorkTask, false) == nil && domain.CanCompleteTask(status, mine, "evidence") == nil {
		actions = append(actions, "complete")
	}
	if domain.CanCancelTask(status, m.Role == domain.RoleManager, m.Agent, "reason") == nil && m.can(domain.ActionSkipOrForce, false) == nil {
		actions = append(actions, "cancel")
	}
	return Task{
		ID: row.ID, Code: row.Code, Ref: ref, Name: row.Name, Phase: row.Phase, Status: row.Status,
		DoneWhen: row.DoneWhen, Evidence: row.Evidence, RowVersion: int(row.Version), Requirement: req,
		Version: version, AssigneeKind: kind, AssigneeName: assignee, AllowedActions: actions,
	}
}

func deref(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}
