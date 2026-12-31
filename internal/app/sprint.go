package app

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

var digestAtPattern = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Sprint is one iteration inside a version.
type Sprint struct {
	ID            uuid.UUID `json:"id"`
	Code          string    `json:"code"`
	Name          string    `json:"name"`
	Goal          string    `json:"goal"`
	Version       string    `json:"version"`
	StartsOn      string    `json:"startsOn"`
	EndsOn        string    `json:"endsOn"`
	Status        string    `json:"status"`
	ReviewNotes   string    `json:"reviewNotes"`
	WentWell      string    `json:"wentWell"`
	Improve       string    `json:"improve"`
	Actions       string    `json:"actions"`
	RowVersion    int       `json:"rowVersion"`
	Done          int       `json:"done"`
	Total         int       `json:"total"`
	EstimateHours float64   `json:"estimateHours"`
}

// SprintInput creates a sprint. Empty dates use today and the project's default length.
type SprintInput struct {
	Version  string
	Name     string
	Goal     string
	StartsOn string
	EndsOn   string
}

// SprintUpdate changes the fields that are set. A closed sprint only accepts the review and retrospective.
type SprintUpdate struct {
	Name        *string
	Goal        *string
	StartsOn    *string
	EndsOn      *string
	ReviewNotes *string
	WentWell    *string
	Improve     *string
	Actions     *string
	RowVersion  int
}

// SprintItems adds work to a sprint or takes it back out.
type SprintItems struct {
	AddTasks    []uuid.UUID
	AddBugs     []uuid.UUID
	RemoveTasks []uuid.UUID
	RemoveBugs  []uuid.UUID
}

// SprintItem is a task or a bug on the plan or the review.
type SprintItem struct {
	Kind            string    `json:"kind"`
	ID              uuid.UUID `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	Status          string    `json:"status"`
	Phase           string    `json:"phase,omitempty"`
	Requirement     string    `json:"requirement,omitempty"`
	RequirementName string    `json:"requirementName,omitempty"`
	Assignee        string    `json:"assignee,omitempty"`
	EstimateHours   *float64  `json:"estimateHours,omitempty"`
	Blocked         bool      `json:"blocked,omitempty"`
	BlockReason     string    `json:"blockReason,omitempty"`
}

// SprintPlan is the unscheduled work of the version beside the work already in the sprint.
type SprintPlan struct {
	Scheduled     []SprintItem `json:"scheduled"`
	Unscheduled   []SprintItem `json:"unscheduled"`
	EstimateHours float64      `json:"estimateHours"`
	People        []string     `json:"people"`
}

// BurndownPoint is one day's remaining work.
type BurndownPoint struct {
	Day            string  `json:"day"`
	RemainingTasks int     `json:"remainingTasks"`
	RemainingHours float64 `json:"remainingHours"`
}

// SprintPhaseReady is a requirement phase the review can send for acceptance.
type SprintPhaseReady struct {
	Requirement string `json:"requirement"`
	Name        string `json:"name"`
	Phase       string `json:"phase"`
	Status      string `json:"status"`
	Ready       bool   `json:"ready"`
}

// SprintReview lists what this sprint finished and which phases can be submitted.
type SprintReview struct {
	Notes  string             `json:"notes"`
	Tasks  []SprintItem       `json:"tasks"`
	Bugs   []SprintItem       `json:"bugs"`
	Phases []SprintPhaseReady `json:"phases"`
}

// Methodology is how a project mixes the gates and the sprints.
type Methodology struct {
	SkippedPhases    []string `json:"skippedPhases"`
	SprintDays       int      `json:"sprintDays"`
	DigestEnabled    bool     `json:"digestEnabled"`
	DigestAt         string   `json:"digestAt"`
	ReviewRemindDays int      `json:"reviewRemindDays"`
}

// ListSprints returns every sprint of a project, oldest first.
func (s *Service) ListSprints(ctx context.Context, actor Actor, project string) (Page[Sprint], error) {
	var out Page[Sprint]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListProjectSprints(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		work, err := s.loadSprintWork(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		items := make([]Sprint, 0, len(rows))
		for _, row := range rows {
			items = append(items, sprintView(row, work.versionCode[row.VersionID], work.progress(row.ID)))
		}
		out = Page[Sprint]{Items: items, Total: len(items)}
		return nil
	})
	return out, err
}

// CreateSprint opens a planned sprint in a version.
func (s *Service) CreateSprint(ctx context.Context, actor Actor, project string, in SprintInput) (Sprint, error) {
	in.Name, in.Goal = trim(in.Name), trim(in.Goal)
	if in.Name == "" {
		return Sprint{}, invalid("body.name", "enter a name")
	}
	var out Sprint
	err := s.tx(ctx, map[string]string{"sprint_one_active_key": "body.status"}, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.governSprint(); err != nil {
			return err
		}
		version, err := s.resolveVersion(ctx, q, m.Project.ID, trim(in.Version))
		if err != nil {
			return err
		}
		if _, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: version.ID, ProjectID: m.Project.ID}); err != nil {
			return err
		}
		if v := domain.CanCreateSprint(version.Status == "closed"); v != nil {
			return v
		}
		starts, ends, err := s.sprintDates(in.StartsOn, in.EndsOn, int(m.Project.SprintDays))
		if err != nil {
			return err
		}
		number, err := q.NextSprintNumber(ctx, version.ID)
		if err != nil {
			return err
		}
		code := sprintCode(number)
		row, err := q.InsertSprint(ctx, storedb.InsertSprintParams{
			ProjectID: m.Project.ID, VersionID: version.ID, Number: number, Code: code,
			Name: in.Name, Goal: in.Goal, StartsOn: starts, EndsOn: ends,
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "sprint.created", ObjectType: "sprint", ObjectID: &row.ID,
			Label: sprintMention(version.Code, code),
		}); err != nil {
			return err
		}
		out = sprintView(row, version.Code, sprintProgress{})
		return nil
	})
	return out, err
}

// GetSprint returns one sprint.
func (s *Service) GetSprint(ctx context.Context, actor Actor, project, sprintID string) (Sprint, error) {
	id, err := uuid.Parse(sprintID)
	if err != nil {
		return Sprint{}, invalid("path.sprintId", "invalid id")
	}
	var out Sprint
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.lockedSprint(ctx, q, actor, project, id, false)
		if err != nil {
			return err
		}
		code, err := q.VersionCode(ctx, row.VersionID)
		if err != nil {
			return err
		}
		work, err := s.loadSprintWork(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		out = sprintView(row, code, work.progress(row.ID))
		return nil
	})
	return out, err
}

// UpdateSprint changes the plan, or the review and retrospective.
func (s *Service) UpdateSprint(ctx context.Context, actor Actor, project, sprintID string, in SprintUpdate) (Sprint, error) {
	id, err := uuid.Parse(sprintID)
	if err != nil {
		return Sprint{}, invalid("path.sprintId", "invalid id")
	}
	var out Sprint
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.lockedSprint(ctx, q, actor, project, id, true)
		if err != nil {
			return err
		}
		if err := m.planSprint(); err != nil {
			return err
		}
		if int(row.Version) != in.RowVersion {
			return ErrConflict
		}
		plan := in.Name != nil || in.Goal != nil || in.StartsOn != nil || in.EndsOn != nil
		review := in.ReviewNotes != nil || in.WentWell != nil || in.Improve != nil || in.Actions != nil
		if plan {
			if v := domain.CanEditSprint(domain.SprintStatus(row.Status), domain.SprintFieldPlan); v != nil {
				return v
			}
		}
		if review {
			if v := domain.CanEditSprint(domain.SprintStatus(row.Status), domain.SprintFieldReview); v != nil {
				return v
			}
		}
		name, goal := row.Name, row.Goal
		starts, ends := row.StartsOn, row.EndsOn
		notes, well, improve, actions := row.ReviewNotes, row.WentWell, row.Improve, row.Actions
		if in.Name != nil {
			name = trim(*in.Name)
			if name == "" {
				return invalid("body.name", "enter a name")
			}
		}
		if in.Goal != nil {
			goal = trim(*in.Goal)
		}
		if in.StartsOn != nil || in.EndsOn != nil {
			startText, endText := formatDate(&starts), formatDate(&ends)
			if in.StartsOn != nil {
				startText = trim(*in.StartsOn)
			}
			if in.EndsOn != nil {
				endText = trim(*in.EndsOn)
			}
			starts, ends, err = s.sprintDates(startText, endText, int(m.Project.SprintDays))
			if err != nil {
				return err
			}
		}
		if in.ReviewNotes != nil {
			notes = trim(*in.ReviewNotes)
		}
		if in.WentWell != nil {
			well = trim(*in.WentWell)
		}
		if in.Improve != nil {
			improve = trim(*in.Improve)
		}
		if in.Actions != nil {
			actions = trim(*in.Actions)
		}
		updated, err := q.UpdateSprint(ctx, storedb.UpdateSprintParams{
			Name: name, Goal: goal, StartsOn: starts, EndsOn: ends,
			ReviewNotes: notes, WentWell: well, Improve: improve, Actions: actions,
			ID: row.ID, Version: row.Version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		code, err := q.VersionCode(ctx, updated.VersionID)
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "sprint.updated", ObjectType: "sprint", ObjectID: &row.ID,
			Label: sprintMention(code, row.Code),
		}); err != nil {
			return err
		}
		out = sprintView(updated, code, sprintProgress{})
		return nil
	})
	return out, err
}

// StartSprint moves a planned sprint to in progress.
func (s *Service) StartSprint(ctx context.Context, actor Actor, project, sprintID string, rowVersion int) (Sprint, error) {
	id, err := uuid.Parse(sprintID)
	if err != nil {
		return Sprint{}, invalid("path.sprintId", "invalid id")
	}
	var out Sprint
	err = s.tx(ctx, map[string]string{"sprint_one_active_key": "body.status"}, func(q *storedb.Queries) error {
		m, row, err := s.lockedSprint(ctx, q, actor, project, id, true)
		if err != nil {
			return err
		}
		if err := m.governSprint(); err != nil {
			return err
		}
		if int(row.Version) != rowVersion {
			return ErrConflict
		}
		if _, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: row.VersionID, ProjectID: m.Project.ID}); err != nil {
			return err
		}
		_, err = q.ActiveSprintInVersion(ctx, row.VersionID)
		other := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if v := domain.CanStartSprint(domain.SprintStatus(row.Status), other); v != nil {
			return v
		}
		updated, err := q.StartSprint(ctx, storedb.StartSprintParams{ID: row.ID, Version: row.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		code, err := q.VersionCode(ctx, updated.VersionID)
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "sprint.started", ObjectType: "sprint", ObjectID: &row.ID,
			Label: sprintMention(code, row.Code),
		}); err != nil {
			return err
		}
		if err := writeSprintBurndown(ctx, q, updated.ID, s.Today()); err != nil {
			return err
		}
		out = sprintView(updated, code, sprintProgress{})
		return nil
	})
	return out, err
}

// CloseSprint ends a sprint. move is "next" or "unscheduled" when work is still open.
func (s *Service) CloseSprint(ctx context.Context, actor Actor, project, sprintID, move string, rowVersion int) (Sprint, error) {
	id, err := uuid.Parse(sprintID)
	if err != nil {
		return Sprint{}, invalid("path.sprintId", "invalid id")
	}
	move = trim(move)
	if move != "" && move != "next" && move != "unscheduled" {
		return Sprint{}, invalid("body.move", "move unfinished work to the next sprint or back to the backlog")
	}
	var out Sprint
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.lockedSprint(ctx, q, actor, project, id, true)
		if err != nil {
			return err
		}
		if err := m.governSprint(); err != nil {
			return err
		}
		if int(row.Version) != rowVersion {
			return ErrConflict
		}
		if domain.SprintStatus(row.Status) != domain.SprintActive {
			if v := domain.CanCloseSprint(domain.SprintStatus(row.Status), 0); v != nil {
				return v
			}
		}
		work, err := s.loadSprintWork(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		open := work.openCount(row.ID)
		if open > 0 && move == "" {
			return domain.CanCloseSprint(domain.SprintActive, open)
		}
		// Snapshot before the move, so the last point is what was left at the close.
		if err := writeSprintBurndown(ctx, q, row.ID, s.Today()); err != nil {
			return err
		}
		if open > 0 {
			var next *uuid.UUID
			if move == "next" {
				target, err := s.ensureNextSprint(ctx, q, m, row)
				if err != nil {
					return err
				}
				next = &target
			}
			if err := q.MoveOpenSprintTasks(ctx, storedb.MoveOpenSprintTasksParams{NextID: next, SprintID: &row.ID}); err != nil {
				return err
			}
			if err := q.MoveOpenSprintBugs(ctx, storedb.MoveOpenSprintBugsParams{NextID: next, SprintID: &row.ID}); err != nil {
				return err
			}
		}
		if v := domain.CanCloseSprint(domain.SprintStatus(row.Status), 0); v != nil {
			return v
		}
		updated, err := q.CloseSprint(ctx, storedb.CloseSprintParams{ID: row.ID, Version: row.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		code, err := q.VersionCode(ctx, updated.VersionID)
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "sprint.closed", ObjectType: "sprint", ObjectID: &row.ID,
			Label:  sprintMention(code, row.Code),
			Detail: map[string]any{"move": move},
		}); err != nil {
			return err
		}
		out = sprintView(updated, code, sprintProgress{})
		return nil
	})
	return out, err
}

// ChangeSprintItems adds and removes tasks and bugs.
func (s *Service) ChangeSprintItems(ctx context.Context, actor Actor, project, sprintID string, in SprintItems) (SprintPlan, error) {
	id, err := uuid.Parse(sprintID)
	if err != nil {
		return SprintPlan{}, invalid("path.sprintId", "invalid id")
	}
	var out SprintPlan
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.lockedSprint(ctx, q, actor, project, id, true)
		if err != nil {
			return err
		}
		if err := m.planSprint(); err != nil {
			return err
		}
		if v := domain.CanEditSprint(domain.SprintStatus(row.Status), domain.SprintFieldPlan); v != nil {
			return v
		}
		for _, taskID := range in.AddTasks {
			if err := s.putTaskInSprint(ctx, q, row, taskID, &row.ID); err != nil {
				return err
			}
		}
		for _, bugID := range in.AddBugs {
			if err := s.putBugInSprint(ctx, q, m.Project.ID, row, bugID, &row.ID); err != nil {
				return err
			}
		}
		for _, taskID := range in.RemoveTasks {
			if err := s.putTaskInSprint(ctx, q, row, taskID, nil); err != nil {
				return err
			}
		}
		for _, bugID := range in.RemoveBugs {
			if err := s.putBugInSprint(ctx, q, m.Project.ID, row, bugID, nil); err != nil {
				return err
			}
		}
		code, err := q.VersionCode(ctx, row.VersionID)
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "sprint.planned", ObjectType: "sprint", ObjectID: &row.ID,
			Label: sprintMention(code, row.Code),
		}); err != nil {
			return err
		}
		out, err = s.sprintPlan(ctx, q, m.Project.ID, row)
		return err
	})
	return out, err
}

// SprintPlan returns the two columns of the planning tab.
func (s *Service) SprintPlan(ctx context.Context, actor Actor, project, sprintID string) (SprintPlan, error) {
	id, err := uuid.Parse(sprintID)
	if err != nil {
		return SprintPlan{}, invalid("path.sprintId", "invalid id")
	}
	var out SprintPlan
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.lockedSprint(ctx, q, actor, project, id, false)
		if err != nil {
			return err
		}
		out, err = s.sprintPlan(ctx, q, m.Project.ID, row)
		return err
	})
	return out, err
}

// SprintBurndown returns the daily snapshots of one sprint, oldest first.
func (s *Service) SprintBurndown(ctx context.Context, actor Actor, project, sprintID string) ([]BurndownPoint, error) {
	id, err := uuid.Parse(sprintID)
	if err != nil {
		return nil, invalid("path.sprintId", "invalid id")
	}
	var out []BurndownPoint
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, _, err := s.lockedSprint(ctx, q, actor, project, id, false)
		if err != nil {
			return err
		}
		_ = m
		rows, err := q.ListSprintBurndown(ctx, &id)
		if err != nil {
			return err
		}
		out = make([]BurndownPoint, 0, len(rows))
		for _, row := range rows {
			out = append(out, BurndownPoint{
				Day: formatDate(&row.Day), RemainingTasks: int(row.RemainingTasks), RemainingHours: row.RemainingHours,
			})
		}
		return nil
	})
	return out, err
}

// SprintReview returns finished work and the phases that can ask for acceptance.
func (s *Service) SprintReview(ctx context.Context, actor Actor, project, sprintID string) (SprintReview, error) {
	id, err := uuid.Parse(sprintID)
	if err != nil {
		return SprintReview{}, invalid("path.sprintId", "invalid id")
	}
	var out SprintReview
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.lockedSprint(ctx, q, actor, project, id, false)
		if err != nil {
			return err
		}
		work, err := s.loadSprintWork(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		out = SprintReview{Notes: row.ReviewNotes, Tasks: []SprintItem{}, Bugs: []SprintItem{}, Phases: []SprintPhaseReady{}}
		seen := map[string]bool{}
		for _, task := range work.tasks {
			if task.SprintID == nil || *task.SprintID != row.ID || !domain.TaskCountsAsDone(domain.TaskStatus(task.Status)) {
				continue
			}
			out.Tasks = append(out.Tasks, work.taskItem(task))
			if task.RequirementID == nil {
				continue
			}
			key := task.RequirementID.String() + "/" + task.Phase
			if seen[key] {
				continue
			}
			seen[key] = true
			req := work.reqs[*task.RequirementID]
			phases, err := q.ListRequirementPhases(ctx, req.ID)
			if err != nil {
				return err
			}
			status := ""
			for _, phase := range phases {
				if phase.Phase == task.Phase {
					status = phase.Status
				}
			}
			out.Phases = append(out.Phases, SprintPhaseReady{
				Requirement: req.Code, Name: req.Name, Phase: task.Phase, Status: status,
				Ready: phaseReady(work.tasks, req.ID, task.Phase, status),
			})
		}
		for _, bug := range work.bugs {
			if bug.SprintID == nil || *bug.SprintID != row.ID || !domain.BugCountsAsDone(domain.BugStatus(bug.Status)) {
				continue
			}
			out.Bugs = append(out.Bugs, work.bugItem(bug))
		}
		return nil
	})
	return out, err
}

// SprintActionsToTasks turns each retrospective action line into a version-level task.
func (s *Service) SprintActionsToTasks(ctx context.Context, actor Actor, project, sprintID string) ([]Task, error) {
	id, err := uuid.Parse(sprintID)
	if err != nil {
		return nil, invalid("path.sprintId", "invalid id")
	}
	var out []Task
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.lockedSprint(ctx, q, actor, project, id, false)
		if err != nil {
			return err
		}
		if err := m.planSprint(); err != nil {
			return err
		}
		if v := domain.CanEditSprint(domain.SprintStatus(row.Status), domain.SprintFieldReview); v != nil {
			return v
		}
		code, err := q.VersionCode(ctx, row.VersionID)
		if err != nil {
			return err
		}
		lines := actionLines(row.Actions)
		if len(lines) == 0 {
			return invalid("body.actions", "write an action item first")
		}
		out = make([]Task, 0, len(lines))
		for _, line := range lines {
			task, err := s.insertVersionTask(ctx, q, actor, m, code, TaskInput{
				Phase: string(domain.PhaseDevelopment), Name: line, DoneWhen: "回顾里的行动项",
			})
			if err != nil {
				return err
			}
			out = append(out, task)
		}
		return s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "sprint.action", ObjectType: "sprint", ObjectID: &row.ID,
			Label: sprintMention(code, row.Code),
		})
	})
	return out, err
}

// Methodology returns the project's way of working.
func (s *Service) Methodology(ctx context.Context, actor Actor, project string) (Methodology, error) {
	var out Methodology
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		out = methodologyView(m.Project)
		return nil
	})
	return out, err
}

// UpdateMethodology saves the way of working. Changing the skipped phases writes one decision.
func (s *Service) UpdateMethodology(ctx context.Context, actor Actor, project string, in Methodology) (Methodology, error) {
	return s.PatchMethodology(ctx, actor, project, MethodologyPatch{
		skippedPhases: &in.SkippedPhases, SprintDays: &in.SprintDays, DigestEnabled: &in.DigestEnabled,
		DigestAt: &in.DigestAt, ReviewRemindDays: &in.ReviewRemindDays,
	})
}

// MethodologyPatch omits phase controls from the MCP input.
type MethodologyPatch struct {
	skippedPhases    *[]string
	SprintDays       *int    `json:"sprintDays,omitempty"`
	DigestEnabled    *bool   `json:"digestEnabled,omitempty"`
	DigestAt         *string `json:"digestAt,omitempty"`
	ReviewRemindDays *int    `json:"reviewRemindDays,omitempty"`
}

// PatchMethodology merges supplied fields only after acquiring the project lock.
func (s *Service) PatchMethodology(ctx context.Context, actor Actor, project string, patch MethodologyPatch) (Methodology, error) {
	var out Methodology
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.lockIntake(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.governSprint(); err != nil {
			return err
		}
		in := methodologyView(m.Project)
		if patch.skippedPhases != nil {
			in.SkippedPhases = *patch.skippedPhases
		}
		if patch.SprintDays != nil {
			in.SprintDays = *patch.SprintDays
		}
		if patch.DigestEnabled != nil {
			in.DigestEnabled = *patch.DigestEnabled
		}
		if patch.DigestAt != nil {
			in.DigestAt = *patch.DigestAt
		}
		if patch.ReviewRemindDays != nil {
			in.ReviewRemindDays = *patch.ReviewRemindDays
		}
		phases, v := domain.NormalizeDefaultSkips(in.SkippedPhases)
		if v != nil {
			return v
		}
		if in.SprintDays < 1 {
			return invalid("body.sprintDays", "a sprint is at least one day")
		}
		if in.ReviewRemindDays < 0 {
			return invalid("body.reviewRemindDays", "the reminder is zero days or more")
		}
		in.DigestAt = trim(in.DigestAt)
		if in.DigestAt == "" {
			in.DigestAt = "09:00"
		}
		if !digestAtPattern.MatchString(in.DigestAt) {
			return invalid("body.digestAt", "use a time like 09:00")
		}
		stored := make([]string, 0, len(phases))
		for _, phase := range phases {
			stored = append(stored, string(phase))
		}
		if m.Agent && !samePhases(m.Project.SkippedPhases, stored) {
			return forbid("only a person can change skipped phases")
		}
		before := append([]string{}, m.Project.SkippedPhases...)
		row, err := q.UpdateMethodology(ctx, storedb.UpdateMethodologyParams{
			SkippedPhases: stored, SprintDays: int32(in.SprintDays), DigestEnabled: in.DigestEnabled,
			DigestAt: in.DigestAt, ReviewRemindDays: int32(in.ReviewRemindDays), ID: m.Project.ID,
		})
		if err != nil {
			return err
		}
		if !samePhases(before, stored) {
			if _, err := s.insertDecision(ctx, q, actor, m.Project.ID,
				"默认不做的阶段改为："+skipPhaseLabel(stored), "只影响之后登记的需求", ""); err != nil {
				return err
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "sprint.settings", ObjectType: "project", ObjectID: &m.Project.ID, Label: m.Project.Code,
		}); err != nil {
			return err
		}
		out = methodologyView(row)
		return nil
	})
	return out, err
}

// RecordBurndown writes one snapshot for every open version and every active sprint.
// day is the calendar day. A second call on the same day replaces the numbers.
func (s *Service) RecordBurndown(ctx context.Context, day time.Time) error {
	if day.IsZero() {
		day = s.Today()
	}
	y, m, d := day.Date()
	day = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		versions, err := q.ListOpenVersions(ctx)
		if err != nil {
			return err
		}
		for _, version := range versions {
			load, err := q.VersionTaskLoad(ctx, version.ID)
			if err != nil {
				return err
			}
			if err := q.UpsertVersionBurndown(ctx, storedb.UpsertVersionBurndownParams{
				VersionID: &version.ID, Day: day, RemainingTasks: int32(load.RemainingTasks), RemainingHours: load.RemainingHours,
			}); err != nil {
				return err
			}
		}
		sprints, err := q.ListActiveSprints(ctx)
		if err != nil {
			return err
		}
		for _, sprint := range sprints {
			if err := writeSprintBurndown(ctx, q, sprint.ID, day); err != nil {
				return err
			}
		}
		return nil
	})
}

func writeSprintBurndown(ctx context.Context, q *storedb.Queries, sprintID uuid.UUID, day time.Time) error {
	load, err := q.SprintTaskLoad(ctx, &sprintID)
	if err != nil {
		return err
	}
	y, m, d := day.Date()
	day = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return q.UpsertSprintBurndown(ctx, storedb.UpsertSprintBurndownParams{
		SprintID: &sprintID, Day: day, RemainingTasks: int32(load.RemainingTasks), RemainingHours: load.RemainingHours,
	})
}

func (m membership) governSprint() error {
	if m.Agent {
		return m.manageOrDelegated(m.AgentGrants.ManageSprints)
	}
	if err := m.can(domain.ActionManage, false); err != nil {
		return err
	}
	if m.Member.ID == uuid.Nil {
		return nil
	}
	if v := domain.CanGovernSprint(m.Role, m.Agent); v != nil {
		return v
	}
	return nil
}

func (m membership) planSprint() error {
	if err := m.can(domain.ActionPlan, false); err != nil {
		return err
	}
	if m.Member.ID == uuid.Nil {
		return nil
	}
	if v := domain.CanPlanSprint(m.Role, m.Agent); v != nil {
		return v
	}
	return nil
}

func (s *Service) lockedSprint(ctx context.Context, q *storedb.Queries, actor Actor, project string, id uuid.UUID, lock bool) (membership, storedb.Sprint, error) {
	enter := s.enter
	if lock {
		enter = s.enterWrite
	}
	m, err := enter(ctx, q, actor, project)
	if err != nil {
		return membership{}, storedb.Sprint{}, err
	}
	if err := m.can(domain.ActionView, false); err != nil {
		return membership{}, storedb.Sprint{}, err
	}
	var row storedb.Sprint
	if lock {
		row, err = q.LockSprint(ctx, storedb.LockSprintParams{ID: id, ProjectID: m.Project.ID})
	} else {
		row, err = q.GetSprint(ctx, storedb.GetSprintParams{ID: id, ProjectID: m.Project.ID})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return membership{}, storedb.Sprint{}, ErrNotFound
	}
	return m, row, err
}

func (s *Service) ensureNextSprint(ctx context.Context, q *storedb.Queries, m membership, current storedb.Sprint) (uuid.UUID, error) {
	if _, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: current.VersionID, ProjectID: m.Project.ID}); err != nil {
		return uuid.Nil, err
	}
	rows, err := q.ListProjectSprints(ctx, m.Project.ID)
	if err != nil {
		return uuid.Nil, err
	}
	var next *storedb.Sprint
	for i := range rows {
		row := &rows[i]
		if row.VersionID != current.VersionID || row.Status != string(domain.SprintPlanning) || row.Number <= current.Number {
			continue
		}
		if next == nil || row.Number < next.Number {
			next = row
		}
	}
	if next != nil {
		return next.ID, nil
	}
	number, err := q.NextSprintNumber(ctx, current.VersionID)
	if err != nil {
		return uuid.Nil, err
	}
	starts := current.EndsOn.AddDate(0, 0, 1)
	days := int(m.Project.SprintDays)
	if days < 1 {
		days = 14
	}
	code := sprintCode(number)
	created, err := q.InsertSprint(ctx, storedb.InsertSprintParams{
		ProjectID: m.Project.ID, VersionID: current.VersionID, Number: number, Code: code,
		Name: code, Goal: "", StartsOn: starts, EndsOn: starts.AddDate(0, 0, days-1),
	})
	if err != nil {
		return uuid.Nil, err
	}
	return created.ID, nil
}

func (s *Service) putTaskInSprint(ctx context.Context, q *storedb.Queries, sprint storedb.Sprint, taskID uuid.UUID, target *uuid.UUID) error {
	row, err := q.GetTaskInProject(ctx, storedb.GetTaskInProjectParams{ID: taskID, ProjectID: sprint.ProjectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if target != nil {
		if v := domain.CanScheduleTask(row.VersionID == sprint.VersionID, domain.TaskStatus(row.Status)); v != nil {
			return v
		}
	} else if row.SprintID == nil || *row.SprintID != sprint.ID {
		return ErrNotFound
	}
	_, err = q.SetTaskSprint(ctx, storedb.SetTaskSprintParams{SprintID: target, ID: row.ID, VersionID: row.VersionID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *Service) putBugInSprint(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, sprint storedb.Sprint, bugID uuid.UUID, target *uuid.UUID) error {
	row, err := q.GetBugInProject(ctx, storedb.GetBugInProjectParams{ID: bugID, ProjectID: projectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	same := row.FoundVersionID != nil && *row.FoundVersionID == sprint.VersionID
	if target != nil {
		if v := domain.CanScheduleBug(same, domain.BugStatus(row.Status)); v != nil {
			return v
		}
	} else if row.SprintID == nil || *row.SprintID != sprint.ID {
		return ErrNotFound
	}
	_, err = q.SetBugSprint(ctx, storedb.SetBugSprintParams{
		SprintID: target, ID: row.ID, ProjectID: projectID, VersionID: row.FoundVersionID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *Service) sprintPlan(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, sprint storedb.Sprint) (SprintPlan, error) {
	work, err := s.loadSprintWork(ctx, q, projectID)
	if err != nil {
		return SprintPlan{}, err
	}
	plan := SprintPlan{Scheduled: []SprintItem{}, Unscheduled: []SprintItem{}, People: []string{}}
	people := map[string]bool{}
	for _, task := range work.tasks {
		if task.VersionID != sprint.VersionID {
			continue
		}
		if task.SprintID != nil && *task.SprintID == sprint.ID {
			item := work.taskItem(task)
			plan.Scheduled = append(plan.Scheduled, item)
			if item.EstimateHours != nil {
				plan.EstimateHours += *item.EstimateHours
			}
			if item.Assignee != "" {
				people[item.Assignee] = true
			}
			continue
		}
		if task.SprintID == nil && domain.CanScheduleTask(true, domain.TaskStatus(task.Status)) == nil {
			plan.Unscheduled = append(plan.Unscheduled, work.taskItem(task))
		}
	}
	for _, bug := range work.bugs {
		same := bug.FoundVersionID != nil && *bug.FoundVersionID == sprint.VersionID
		if !same {
			continue
		}
		if bug.SprintID != nil && *bug.SprintID == sprint.ID {
			item := work.bugItem(bug)
			plan.Scheduled = append(plan.Scheduled, item)
			if item.Assignee != "" {
				people[item.Assignee] = true
			}
			continue
		}
		if bug.SprintID == nil && domain.CanScheduleBug(true, domain.BugStatus(bug.Status)) == nil {
			plan.Unscheduled = append(plan.Unscheduled, work.bugItem(bug))
		}
	}
	for name := range people {
		plan.People = append(plan.People, name)
	}
	slices.Sort(plan.People)
	unscheduled, err := markBlockedLast(ctx, q, projectID, sprint.VersionID, plan.Unscheduled)
	if err != nil {
		return SprintPlan{}, err
	}
	plan.Unscheduled = unscheduled
	scheduled, err := markBlockedLast(ctx, q, projectID, sprint.VersionID, plan.Scheduled)
	if err != nil {
		return SprintPlan{}, err
	}
	plan.Scheduled = scheduled
	return plan, nil
}

// markBlockedLast marks tasks whose requirement phase is blocked and puts them last.
// Version-level tasks and bugs stay unmarked. The task can still be scheduled.
func markBlockedLast(ctx context.Context, q *storedb.Queries, projectID, versionID uuid.UUID, items []SprintItem) ([]SprintItem, error) {
	if len(items) == 0 {
		return items, nil
	}
	phases, err := q.ListRequirementPhasesForVersion(ctx, &versionID)
	if err != nil {
		return nil, err
	}
	blockers, err := q.ListOpenBlockers(ctx, projectID)
	if err != nil {
		return nil, err
	}
	summary := map[uuid.UUID]string{}
	for _, row := range blockers {
		summary[row.ID] = row.Summary
	}
	reason := map[string]string{}
	for _, phase := range phases {
		if phase.Status != string(domain.StatusBlocked) {
			continue
		}
		text := ""
		if phase.BlockerID != nil {
			text = summary[*phase.BlockerID]
		}
		reason[phase.RequirementCode+"\x00"+phase.Phase] = text
	}
	front := make([]SprintItem, 0, len(items))
	back := make([]SprintItem, 0)
	for _, item := range items {
		if item.Kind == "task" && item.Requirement != "" {
			if text, ok := reason[item.Requirement+"\x00"+item.Phase]; ok {
				item.Blocked = true
				item.BlockReason = text
				back = append(back, item)
				continue
			}
		}
		front = append(front, item)
	}
	return append(front, back...), nil
}

type sprintWork struct {
	tasks       []storedb.Task
	bugs        []storedb.Bug
	reqs        map[uuid.UUID]storedb.Requirement
	versionCode map[uuid.UUID]string
	users       map[uuid.UUID]string
	agents      map[uuid.UUID]string
}

func (s *Service) loadSprintWork(ctx context.Context, q *storedb.Queries, projectID uuid.UUID) (sprintWork, error) {
	tasks, err := q.ListTasksInProject(ctx, projectID)
	if err != nil {
		return sprintWork{}, err
	}
	bugs, err := q.ListProjectBugs(ctx, projectID)
	if err != nil {
		return sprintWork{}, err
	}
	reqs, err := q.ListRequirementsByProject(ctx, projectID)
	if err != nil {
		return sprintWork{}, err
	}
	versions, err := q.ListVersions(ctx, projectID)
	if err != nil {
		return sprintWork{}, err
	}
	members, err := q.ListProjectMembers(ctx, projectID)
	if err != nil {
		return sprintWork{}, err
	}
	work := sprintWork{
		tasks: tasks, bugs: bugs,
		reqs: map[uuid.UUID]storedb.Requirement{}, versionCode: map[uuid.UUID]string{},
	}
	for _, req := range reqs {
		work.reqs[req.ID] = req
	}
	for _, version := range versions {
		work.versionCode[version.ID] = version.Code
	}
	work.users, work.agents = assigneeMaps(members)
	return work, nil
}

type sprintProgress struct {
	done, total int
	hours       float64
}

func (w sprintWork) progress(sprintID uuid.UUID) sprintProgress {
	var out sprintProgress
	for _, task := range w.tasks {
		if task.SprintID == nil || *task.SprintID != sprintID || task.Status == string(domain.TaskStatusCancelled) {
			continue
		}
		out.total++
		if domain.TaskCountsAsDone(domain.TaskStatus(task.Status)) {
			out.done++
		}
		if task.EstimateHours != nil {
			out.hours += *task.EstimateHours
		}
	}
	for _, bug := range w.bugs {
		if bug.SprintID == nil || *bug.SprintID != sprintID {
			continue
		}
		out.total++
		if domain.BugCountsAsDone(domain.BugStatus(bug.Status)) {
			out.done++
		}
	}
	return out
}

func (w sprintWork) openCount(sprintID uuid.UUID) int {
	n := 0
	for _, task := range w.tasks {
		if task.SprintID != nil && *task.SprintID == sprintID && domain.TaskStillOpen(domain.TaskStatus(task.Status)) {
			n++
		}
	}
	for _, bug := range w.bugs {
		if bug.SprintID != nil && *bug.SprintID == sprintID && domain.BugStillOpen(domain.BugStatus(bug.Status)) {
			n++
		}
	}
	return n
}

func (w sprintWork) taskItem(row storedb.Task) SprintItem {
	name, _ := assigneeOf(w.users, w.agents, row)
	req, reqName := "", ""
	if row.RequirementID != nil {
		req = w.reqs[*row.RequirementID].Code
		reqName = w.reqs[*row.RequirementID].Name
	}
	return SprintItem{
		Kind: "task", ID: row.ID, Code: row.Code, Name: row.Name, Status: row.Status, Phase: row.Phase,
		Requirement: req, RequirementName: reqName, Assignee: name, EstimateHours: row.EstimateHours,
	}
}

func (w sprintWork) bugItem(row storedb.Bug) SprintItem {
	name := ""
	if row.AssigneeUserID != nil {
		name = w.users[*row.AssigneeUserID]
	} else if row.AssigneeAgentID != nil {
		name = w.agents[*row.AssigneeAgentID]
	}
	req, reqName := "", ""
	if row.RequirementID != nil {
		req = w.reqs[*row.RequirementID].Code
		reqName = w.reqs[*row.RequirementID].Name
	}
	return SprintItem{
		Kind: "bug", ID: row.ID, Code: row.Code, Name: row.Title, Status: row.Status,
		Requirement: req, RequirementName: reqName, Assignee: name,
	}
}

func sprintView(row storedb.Sprint, version string, progress sprintProgress) Sprint {
	return Sprint{
		ID: row.ID, Code: row.Code, Name: row.Name, Goal: row.Goal, Version: version,
		StartsOn: formatDate(&row.StartsOn), EndsOn: formatDate(&row.EndsOn), Status: row.Status,
		ReviewNotes: row.ReviewNotes, WentWell: row.WentWell, Improve: row.Improve, Actions: row.Actions,
		RowVersion: int(row.Version), Done: progress.done, Total: progress.total, EstimateHours: progress.hours,
	}
}

func methodologyView(row storedb.Project) Methodology {
	phases := append([]string{}, row.SkippedPhases...)
	if phases == nil {
		phases = []string{}
	}
	return Methodology{
		SkippedPhases: phases, SprintDays: int(row.SprintDays), DigestEnabled: row.DigestEnabled,
		DigestAt: row.DigestAt, ReviewRemindDays: int(row.ReviewRemindDays),
	}
}

func phaseReady(tasks []storedb.Task, requirement uuid.UUID, phase, status string) bool {
	if status != string(domain.StatusInProgress) {
		return false
	}
	saw := false
	for _, task := range tasks {
		if task.RequirementID == nil || *task.RequirementID != requirement || task.Phase != phase {
			continue
		}
		if task.Status == string(domain.TaskStatusCancelled) {
			continue
		}
		if !domain.TaskCountsAsDone(domain.TaskStatus(task.Status)) {
			return false
		}
		saw = true
	}
	return saw
}

func (s *Service) sprintDates(start, end string, days int) (time.Time, time.Time, error) {
	var from, to time.Time
	var err error
	if trim(start) == "" {
		from = s.Today()
	} else if from, err = s.parseDate(trim(start)); err != nil {
		return time.Time{}, time.Time{}, invalid("body.startsOn", "use YYYY-MM-DD")
	}
	if trim(end) == "" {
		if days < 1 {
			days = 14
		}
		to = from.AddDate(0, 0, days-1)
	} else if to, err = s.parseDate(trim(end)); err != nil {
		return time.Time{}, time.Time{}, invalid("body.endsOn", "use YYYY-MM-DD")
	}
	if to.Before(from) {
		return time.Time{}, time.Time{}, invalid("body.endsOn", "the end is before the start")
	}
	return from, to, nil
}

func sprintCode(number int32) string { return "S" + strconv.Itoa(int(number)) }

func sprintMention(version, code string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return code
	}
	return version + " " + code
}

func actionLines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = trim(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func samePhases(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	left, right := append([]string{}, a...), append([]string{}, b...)
	slices.Sort(left)
	slices.Sort(right)
	return slices.Equal(left, right)
}

func skipPhaseLabel(phases []string) string {
	if len(phases) == 0 {
		return "无"
	}
	names := make([]string, 0, len(phases))
	for _, phase := range phases {
		names = append(names, phaseLabel(domain.Phase(phase)))
	}
	return strings.Join(names, "、")
}
