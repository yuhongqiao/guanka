package app

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// Plan is one version's progress plan (模块设计 §22.6).
type Plan struct {
	Version        string          `json:"version"`
	Today          string          `json:"today"`
	WorkdayRule    string          `json:"workdayRule"`
	Lines          []PlanLineView  `json:"lines"`
	Tasks          []PlanTask      `json:"tasks"`
	Milestones     []MilestoneView `json:"milestones"`
	Progress       PlanProgress    `json:"progress"`
	Unscheduled    int             `json:"unscheduled"`
	People         []PlanPerson    `json:"people"`
	AllowedActions []string        `json:"allowedActions"`
}

// PlanPerson is an active person on the project. An agent uses the id or the name
// when it sets a milestone owner.
type PlanPerson struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// PlanLineView is one line and its rollup.
type PlanLineView struct {
	ID       uuid.UUID    `json:"id"`
	Position int          `json:"position"`
	Name     string       `json:"name"`
	Color    int          `json:"color"`
	Progress PlanProgress `json:"progress"`
}

// PlanProgress is §22.3 for a line or the whole version.
type PlanProgress struct {
	Done     int    `json:"done"`
	Total    int    `json:"total"`
	Percent  int    `json:"percent"`
	DueCount int    `json:"dueCount"`
	Overdue  int    `json:"overdue"`
	Start    string `json:"start,omitempty"`
	End      string `json:"end,omitempty"`
}

// PlanTask is one task that is on a line or has a date.
type PlanTask struct {
	ID           uuid.UUID  `json:"id"`
	Ref          string     `json:"ref"`
	Code         string     `json:"code"`
	WBS          string     `json:"wbs,omitempty"`
	Name         string     `json:"name"`
	Line         string     `json:"line,omitempty"`
	LineID       string     `json:"lineId,omitempty"`
	Phase        string     `json:"phase"`
	Status       string     `json:"status"`
	Assignee     string     `json:"assignee,omitempty"`
	Requirement  string     `json:"requirement,omitempty"`
	DoneWhen     string     `json:"doneWhen,omitempty"`
	Estimate     string     `json:"estimate,omitempty"`
	StartsOn     string     `json:"startsOn,omitempty"`
	DueOn        string     `json:"dueOn,omitempty"`
	Workdays     int        `json:"workdays"`
	Predecessors []PlanLink `json:"predecessors"`
	Successors   []PlanLink `json:"successors"`
	Conflicts    []string   `json:"conflicts"`
	Unfinished   []string   `json:"unfinished"`
	OverdueDays  int        `json:"overdueDays"`
}

// PlanLink is a predecessor or a successor, or a task linked to a milestone.
type PlanLink struct {
	ID     uuid.UUID `json:"id"`
	Ref    string    `json:"ref"`
	WBS    string    `json:"wbs,omitempty"`
	Name   string    `json:"name"`
	Kind   string    `json:"kind,omitempty"`
	Status string    `json:"status"`
}

// MilestoneView is one milestone and its date history.
type MilestoneView struct {
	ID          uuid.UUID    `json:"id"`
	Code        string       `json:"code"`
	Name        string       `json:"name"`
	Date        string       `json:"date"`
	OriginalOn  string       `json:"originalOn"`
	OwnerID     string       `json:"ownerId,omitempty"`
	OwnerName   string       `json:"ownerName,omitempty"`
	Criteria    string       `json:"criteria,omitempty"`
	Status      string       `json:"status"`
	ReachedOn   string       `json:"reachedOn,omitempty"`
	ReachedNote string       `json:"reachedNote,omitempty"`
	RowVersion  int          `json:"rowVersion"`
	Done        int          `json:"done"`
	Linked      int          `json:"linked"`
	Ready       bool         `json:"ready"`
	OverdueDays int          `json:"overdueDays"`
	Tasks       []PlanLink   `json:"tasks"`
	Changes     []PlanChange `json:"changes"`
}

// PlanFile is the CSV export. Body includes a UTF-8 BOM.
type PlanFile struct {
	Filename string
	Body     string
}

// PlanLineInput creates a line at the end of a version.
type PlanLineInput struct {
	Version string
	Name    string
}

// PlanLineUpdate renames a line, moves it, or both.
// Scoped is set by MCP. Then ID may be a line name, and Version picks the version
// (empty means the latest open one). HTTP leaves Scoped false and passes a uuid.
type PlanLineUpdate struct {
	Name    *string
	After   string
	First   bool
	Version string
	Scoped  bool
}

// GetPlan returns the progress plan. An empty version uses the latest open
// version, then the latest closed one.
func (s *Service) GetPlan(ctx context.Context, actor Actor, project, versionCode string) (Plan, error) {
	var out Plan
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		version, err := s.planVersion(ctx, q, m.Project.ID, versionCode)
		if err != nil {
			return err
		}
		out, err = s.assemblePlan(ctx, q, m, version)
		return err
	})
	return out, err
}

// ExportPlan writes the plan as CSV. The columns match the import, plus 状态.
func (s *Service) ExportPlan(ctx context.Context, actor Actor, project, versionCode string) (PlanFile, error) {
	plan, err := s.GetPlan(ctx, actor, project, versionCode)
	if err != nil {
		return PlanFile{}, err
	}
	body, err := planCSV(plan)
	if err != nil {
		return PlanFile{}, err
	}
	name := plan.Version
	if name == "" {
		name = "plan"
	}
	return PlanFile{Filename: name + "-plan.csv", Body: body}, nil
}

// CreatePlanLine adds a line at the end of the version.
func (s *Service) CreatePlanLine(ctx context.Context, actor Actor, project string, in PlanLineInput) (PlanLineView, error) {
	name, err := lineName(in.Name)
	if err != nil {
		return PlanLineView{}, err
	}
	var out PlanLineView
	err = s.tx(ctx, planLineConstraints, func(q *storedb.Queries) error {
		m, version, err := s.planWrite(ctx, q, actor, project, in.Version, false)
		if err != nil {
			return err
		}
		lines, err := q.ListPlanLines(ctx, version.ID)
		if err != nil {
			return err
		}
		if err := duplicateLine(lines, name, uuid.Nil); err != nil {
			return err
		}
		row, err := q.InsertPlanLine(ctx, storedb.InsertPlanLineParams{
			ProjectID: m.Project.ID, VersionID: version.ID, Position: int32(len(lines) + 1), Name: name,
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "plan_line.created", ObjectType: "plan_line", ObjectID: &row.ID, Label: row.Name,
		}); err != nil {
			return err
		}
		out = lineView(row, nil, s.Today())
		return nil
	})
	return out, err
}

// UpdatePlanLine renames a line or moves it after another line, or to the front.
func (s *Service) UpdatePlanLine(ctx context.Context, actor Actor, project, lineID string, in PlanLineUpdate) (PlanLineView, error) {
	if !in.Scoped {
		if _, err := uuid.Parse(strings.TrimSpace(lineID)); err != nil {
			return PlanLineView{}, invalid("path.lineId", "invalid id")
		}
	}
	if in.Name == nil && !in.First && strings.TrimSpace(in.After) == "" {
		return PlanLineView{}, invalid("body.name", "change the name or the position")
	}
	var renamed string
	var err error
	if in.Name != nil {
		renamed, err = lineName(*in.Name)
		if err != nil {
			return PlanLineView{}, err
		}
	}
	var out PlanLineView
	err = s.tx(ctx, planLineConstraints, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionPlan, false); err != nil {
			return err
		}
		var row storedb.PlanLine
		if in.Scoped {
			version, err := s.planVersion(ctx, q, m.Project.ID, in.Version)
			if err != nil {
				return err
			}
			row, err = findPlanLine(ctx, q, version, strings.TrimSpace(lineID))
			if err != nil {
				return err
			}
		} else {
			id, _ := uuid.Parse(strings.TrimSpace(lineID))
			row, err = q.GetPlanLine(ctx, storedb.GetPlanLineParams{ID: id, ProjectID: m.Project.ID})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
		}
		if _, err := s.lockOpenVersion(ctx, q, m, row.VersionID); err != nil {
			return err
		}
		lines, err := q.ListPlanLines(ctx, row.VersionID)
		if err != nil {
			return err
		}
		if renamed != "" && !domain.SameLineName(renamed, row.Name) {
			if err := duplicateLine(lines, renamed, row.ID); err != nil {
				return err
			}
			row, err = q.RenamePlanLine(ctx, storedb.RenamePlanLineParams{ID: row.ID, ProjectID: m.Project.ID, Name: renamed})
			if err != nil {
				return err
			}
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &m.Project.ID, Action: "plan_line.renamed", ObjectType: "plan_line", ObjectID: &row.ID, Label: row.Name,
			}); err != nil {
				return err
			}
			for i := range lines {
				if lines[i].ID == row.ID {
					lines[i] = row
				}
			}
		}
		if in.First || strings.TrimSpace(in.After) != "" {
			ids := make([]string, 0, len(lines))
			for _, line := range lines {
				ids = append(ids, line.ID.String())
			}
			after := ""
			if strings.TrimSpace(in.After) != "" {
				found, ok := findLineID(lines, in.After)
				if !ok {
					code, err := q.VersionCode(ctx, row.VersionID)
					if err != nil {
						return err
					}
					return invalid("body.after", fmt.Sprintf("no line %s in %s", ClipEcho(in.After), code))
				}
				after = found.String()
			}
			next, v := domain.PlaceIDs(ids, row.ID.String(), in.First, after)
			if v != nil {
				return invalid("body.after", v.Message)
			}
			if err := q.OffsetPlanLinePositions(ctx, row.VersionID); err != nil {
				return err
			}
			for i, text := range next {
				lineUUID, _ := uuid.Parse(text)
				if err := q.SetPlanLinePosition(ctx, storedb.SetPlanLinePositionParams{ID: lineUUID, Position: int32(i + 1)}); err != nil {
					return err
				}
				if lineUUID == row.ID {
					row.Position = int32(i + 1)
				}
			}
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &m.Project.ID, Action: "plan_line.moved", ObjectType: "plan_line", ObjectID: &row.ID, Label: row.Name,
			}); err != nil {
				return err
			}
		}
		tasks, err := q.ListTasksForVersion(ctx, row.VersionID)
		if err != nil {
			return err
		}
		out = lineView(row, tasks, s.Today())
		return nil
	})
	return out, err
}

// DeletePlanLine removes a line. Tasks stay, without a line.
func (s *Service) DeletePlanLine(ctx context.Context, actor Actor, project, lineID string) error {
	id, err := uuid.Parse(strings.TrimSpace(lineID))
	if err != nil {
		return invalid("path.lineId", "invalid id")
	}
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.manageOrDelegated(m.AgentGrants.DeletePlanLines); err != nil {
			return err
		}
		row, err := q.GetPlanLine(ctx, storedb.GetPlanLineParams{ID: id, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := s.lockOpenVersion(ctx, q, m, row.VersionID); err != nil {
			return err
		}
		count, err := q.CountTasksOnLine(ctx, &row.ID)
		if err != nil {
			return err
		}
		if err := q.ClearTasksOnLine(ctx, &row.ID); err != nil {
			return err
		}
		if err := q.DeletePlanLine(ctx, storedb.DeletePlanLineParams{ID: row.ID, ProjectID: m.Project.ID}); err != nil {
			return err
		}
		lines, err := q.ListPlanLines(ctx, row.VersionID)
		if err != nil {
			return err
		}
		if err := writeLinePositions(ctx, q, row.VersionID, lines); err != nil {
			return err
		}
		return s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "plan_line.deleted", ObjectType: "plan_line", ObjectID: &row.ID, Label: row.Name,
			Detail: map[string]any{"count": int(count)},
		})
	})
}

func (s *Service) assemblePlan(ctx context.Context, q *storedb.Queries, m membership, version storedb.Version) (Plan, error) {
	graph, err := s.loadVersionPlan(ctx, q, m.Project.ID, version.ID)
	if err != nil {
		return Plan{}, err
	}
	members, err := q.ListProjectMembers(ctx, m.Project.ID)
	if err != nil {
		return Plan{}, err
	}
	users, agents := assigneeMaps(members)
	today := s.Today()
	idx := indexPlan(graph, version.Code)
	items := progressItems(graph, idx)
	lines := make([]PlanLineView, 0, len(graph.lines))
	for _, line := range graph.lines {
		lines = append(lines, lineView(line, graph.tasks, today))
	}
	tasks := make([]PlanTask, 0)
	for _, row := range orderedPlanTasks(graph, idx) {
		if !plannedTask(row) {
			continue
		}
		tasks = append(tasks, planTaskView(row, idx, users, agents, today))
	}
	milestones, err := s.milestoneViews(ctx, q, m.Project.ID, version.ID, idx, members, today)
	if err != nil {
		return Plan{}, err
	}
	unscheduled := 0
	for _, item := range items {
		if domain.UnscheduledTask(item) {
			unscheduled++
		}
	}
	return Plan{
		Version: version.Code, Today: today.Format("2006-01-02"), WorkdayRule: "周一到周五",
		Lines: lines, Tasks: tasks, Milestones: milestones,
		Progress: toProgress(domain.Summarize(items, today)), Unscheduled: unscheduled,
		People: planPeople(members), AllowedActions: planActions(m, version.Status == "closed"),
	}, nil
}

// planActions is what this caller may do on the plan page. edit creates and
// changes lines, task plan fields, and milestones. reach marks a milestone
// reached. manage deletes a line, undoes a reach, or deletes a milestone.
// A paused or closed project, or a closed version, is read-only.
func planActions(m membership, versionClosed bool) []string {
	if versionClosed || domain.ProjectAcceptsWrite(m.Project.Status) != nil {
		return []string{}
	}
	out := make([]string, 0, 3)
	if m.can(domain.ActionPlan, false) == nil {
		out = append(out, "edit")
		if !m.Agent || m.AgentGrants.ManageMilestones {
			out = append(out, "reach")
		}
	}
	if m.Agent && m.can(domain.ActionPlan, false) == nil {
		if m.AgentGrants.DeletePlanLines {
			out = append(out, "deleteLine")
		}
		if m.AgentGrants.DeleteMilestones {
			out = append(out, "deleteMilestone")
		}
		if m.AgentGrants.ManageMilestones {
			out = append(out, "unreach")
		}
	}
	if !m.Agent && m.can(domain.ActionManage, false) == nil {
		out = append(out, "manage")
	}
	return out
}

func (s *Service) planVersion(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, code string) (storedb.Version, error) {
	if strings.TrimSpace(code) == "" {
		version, err := q.LatestOpenVersion(ctx, projectID)
		if errors.Is(err, pgx.ErrNoRows) {
			version, err = q.LatestClosedVersion(ctx, projectID)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return storedb.Version{}, invalid("query.version", "create a version first")
		}
		return version, err
	}
	return s.resolveVersion(ctx, q, projectID, code)
}

func (s *Service) planWrite(ctx context.Context, q *storedb.Queries, actor Actor, project, versionCode string, manage bool) (membership, storedb.Version, error) {
	m, err := s.enter(ctx, q, actor, project)
	if err != nil {
		return membership{}, storedb.Version{}, err
	}
	if manage {
		if err := m.can(domain.ActionManage, false); err != nil {
			return membership{}, storedb.Version{}, err
		}
	} else if err := m.can(domain.ActionPlan, false); err != nil {
		return membership{}, storedb.Version{}, err
	}
	version, err := s.resolveVersion(ctx, q, m.Project.ID, versionCode)
	if err != nil {
		return membership{}, storedb.Version{}, err
	}
	locked, err := s.lockOpenVersion(ctx, q, m, version.ID)
	return m, locked, err
}

func (s *Service) lockOpenVersion(ctx context.Context, q *storedb.Queries, m membership, versionID uuid.UUID) (storedb.Version, error) {
	locked, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: versionID, ProjectID: m.Project.ID})
	if err != nil {
		return storedb.Version{}, err
	}
	if v := domain.ClosedVersion(locked.Status == "closed"); v != nil {
		return storedb.Version{}, v
	}
	return locked, nil
}

type planGraph struct {
	lines   []storedb.PlanLine
	tasks   []storedb.Task
	deps    []storedb.ListTaskDepsForVersionRow
	reqCode map[uuid.UUID]string
}

func (s *Service) loadVersionPlan(ctx context.Context, q *storedb.Queries, projectID, versionID uuid.UUID) (planGraph, error) {
	lines, err := q.ListPlanLines(ctx, versionID)
	if err != nil {
		return planGraph{}, err
	}
	tasks, err := q.ListTasksForVersion(ctx, versionID)
	if err != nil {
		return planGraph{}, err
	}
	deps, err := q.ListTaskDepsForVersion(ctx, versionID)
	if err != nil {
		return planGraph{}, err
	}
	reqs, err := q.ListRequirementsByProject(ctx, projectID)
	if err != nil {
		return planGraph{}, err
	}
	codes := map[uuid.UUID]string{}
	for _, req := range reqs {
		codes[req.ID] = req.Code
	}
	if lines == nil {
		lines = []storedb.PlanLine{}
	}
	if tasks == nil {
		tasks = []storedb.Task{}
	}
	if deps == nil {
		deps = []storedb.ListTaskDepsForVersionRow{}
	}
	return planGraph{lines: lines, tasks: tasks, deps: deps, reqCode: codes}, nil
}

// planIndex resolves WBS codes and task refs inside one version.
type planIndex struct {
	version string
	byID    map[uuid.UUID]storedb.Task
	line    map[uuid.UUID]storedb.PlanLine
	wbs     map[uuid.UUID]string
	ref     map[uuid.UUID]string
	req     map[uuid.UUID]string
	preds   map[uuid.UUID][]storedb.ListTaskDepsForVersionRow
	succs   map[uuid.UUID][]storedb.ListTaskDepsForVersionRow
}

func indexPlan(graph planGraph, version string) planIndex {
	idx := planIndex{
		version: version,
		byID:    map[uuid.UUID]storedb.Task{},
		line:    map[uuid.UUID]storedb.PlanLine{},
		wbs:     map[uuid.UUID]string{},
		ref:     map[uuid.UUID]string{},
		req:     map[uuid.UUID]string{},
		preds:   map[uuid.UUID][]storedb.ListTaskDepsForVersionRow{},
		succs:   map[uuid.UUID][]storedb.ListTaskDepsForVersionRow{},
	}
	for _, line := range graph.lines {
		idx.line[line.ID] = line
	}
	for _, row := range graph.tasks {
		idx.byID[row.ID] = row
		req := ""
		if row.RequirementID != nil {
			req = graph.reqCode[*row.RequirementID]
		}
		ref, _ := taskRef(row, req, version)
		idx.ref[row.ID] = ref
		idx.req[row.ID] = req
		if row.LineID != nil && row.LinePosition != nil {
			if line, ok := idx.line[*row.LineID]; ok {
				idx.wbs[row.ID] = domain.FormatWBS(int(line.Position), int(*row.LinePosition))
			}
		}
	}
	for _, dep := range graph.deps {
		idx.preds[dep.TaskID] = append(idx.preds[dep.TaskID], dep)
		idx.succs[dep.PredecessorID] = append(idx.succs[dep.PredecessorID], dep)
	}
	return idx
}

func progressItems(graph planGraph, idx planIndex) []domain.ProgressInput {
	items := make([]domain.ProgressInput, 0, len(graph.tasks))
	for _, row := range graph.tasks {
		line := ""
		if row.LineID != nil {
			line = idx.line[*row.LineID].Name
		}
		items = append(items, domain.ProgressInput{
			Line: line, Status: domain.TaskStatus(row.Status), Start: row.StartsOn, Due: row.DueOn,
		})
	}
	return items
}

func orderedPlanTasks(graph planGraph, idx planIndex) []storedb.Task {
	groups := map[uuid.UUID][]storedb.Task{}
	var loose []storedb.Task
	for _, row := range graph.tasks {
		if row.LineID != nil {
			groups[*row.LineID] = append(groups[*row.LineID], row)
		} else if row.StartsOn != nil || row.DueOn != nil {
			loose = append(loose, row)
		}
	}
	out := make([]storedb.Task, 0, len(graph.tasks))
	for _, line := range graph.lines {
		rows := groups[line.ID]
		sortTasksByPosition(rows)
		out = append(out, rows...)
	}
	sortTasksByCode(loose)
	return append(out, loose...)
}

func sortTasksByPosition(rows []storedb.Task) {
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0; j-- {
			left, right := 0, 0
			if rows[j-1].LinePosition != nil {
				left = int(*rows[j-1].LinePosition)
			}
			if rows[j].LinePosition != nil {
				right = int(*rows[j].LinePosition)
			}
			if left <= right {
				break
			}
			rows[j-1], rows[j] = rows[j], rows[j-1]
		}
	}
}

func sortTasksByCode(rows []storedb.Task) {
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0 && rows[j].Code < rows[j-1].Code; j-- {
			rows[j-1], rows[j] = rows[j], rows[j-1]
		}
	}
}

func plannedTask(row storedb.Task) bool {
	return row.LineID != nil || row.StartsOn != nil || row.DueOn != nil
}

func planTaskView(row storedb.Task, idx planIndex, users, agents map[uuid.UUID]string, today time.Time) PlanTask {
	name, _ := assigneeOf(users, agents, row)
	view := PlanTask{
		ID: row.ID, Ref: idx.ref[row.ID], Code: row.Code, WBS: idx.wbs[row.ID], Name: row.Name,
		Phase: row.Phase, Status: row.Status, Assignee: name, Requirement: idx.req[row.ID],
		DoneWhen: row.DoneWhen, Estimate: hoursCell(row.EstimateHours),
		StartsOn: formatDate(row.StartsOn), DueOn: formatDate(row.DueOn),
		Workdays:     domain.Workdays(row.StartsOn, row.DueOn),
		Predecessors: planLinks(idx, idx.preds[row.ID], true),
		Successors:   planLinks(idx, idx.succs[row.ID], false),
		OverdueDays:  domain.TaskOverdueDays(row.DueOn, domain.TaskStatus(row.Status), today),
	}
	if row.LineID != nil {
		view.LineID = row.LineID.String()
		view.Line = idx.line[*row.LineID].Name
	}
	if view.Predecessors == nil {
		view.Predecessors = []PlanLink{}
	}
	if view.Successors == nil {
		view.Successors = []PlanLink{}
	}
	conflicts, unfinished := scheduleNotes(row, idx)
	if conflicts == nil {
		conflicts = []string{}
	}
	if unfinished == nil {
		unfinished = []string{}
	}
	view.Conflicts = conflicts
	view.Unfinished = unfinished
	return view
}

func planLinks(idx planIndex, deps []storedb.ListTaskDepsForVersionRow, pred bool) []PlanLink {
	out := make([]PlanLink, 0, len(deps))
	for _, dep := range deps {
		id := dep.PredecessorID
		kind := dep.Kind
		if !pred {
			id = dep.TaskID
			kind = ""
		}
		row, ok := idx.byID[id]
		if !ok {
			continue
		}
		out = append(out, PlanLink{
			ID: id, Ref: idx.ref[id], WBS: idx.wbs[id], Name: row.Name, Kind: kind, Status: row.Status,
		})
	}
	return out
}

func scheduleNotes(row storedb.Task, idx planIndex) (conflicts, unfinished []string) {
	preds := make([]domain.WarningPred, 0)
	for _, dep := range idx.preds[row.ID] {
		other, ok := idx.byID[dep.PredecessorID]
		if !ok {
			continue
		}
		label := idx.wbs[other.ID]
		if label == "" {
			label = idx.ref[other.ID]
		}
		preds = append(preds, domain.WarningPred{
			Label: label, Kind: dep.Kind, Status: domain.TaskStatus(other.Status), Start: other.StartsOn, Due: other.DueOn,
		})
	}
	return domain.ScheduleWarnings(domain.WarningTask{
		Status: domain.TaskStatus(row.Status), Start: row.StartsOn, Due: row.DueOn,
	}, preds)
}

func lineView(row storedb.PlanLine, tasks []storedb.Task, today time.Time) PlanLineView {
	items := make([]domain.ProgressInput, 0)
	for _, task := range tasks {
		if task.LineID == nil || *task.LineID != row.ID {
			continue
		}
		items = append(items, domain.ProgressInput{
			Line: row.Name, Status: domain.TaskStatus(task.Status), Start: task.StartsOn, Due: task.DueOn,
		})
	}
	return PlanLineView{
		ID: row.ID, Position: int(row.Position), Name: row.Name, Color: domain.LineColor(int(row.Position)),
		Progress: toProgress(domain.SummarizeLine(items, row.Name, today)),
	}
}

func toProgress(in domain.Progress) PlanProgress {
	return PlanProgress{
		Done: in.Done, Total: in.Total, Percent: in.Percent, DueCount: in.DueCount, Overdue: in.Overdue,
		Start: in.Start, End: in.End,
	}
}

func lineName(name string) (string, error) {
	cleaned, v := domain.CleanLineName(name)
	if v != nil {
		return "", invalid("body.name", "enter a name")
	}
	return cleaned, nil
}

func duplicateLine(lines []storedb.PlanLine, name string, except uuid.UUID) error {
	for _, line := range lines {
		if line.ID != except && domain.SameLineName(line.Name, name) {
			return &AlreadyExistsError{Location: "body.name", Constraint: "plan_line_name_key"}
		}
	}
	return nil
}

func findLineID(lines []storedb.PlanLine, ref string) (uuid.UUID, bool) {
	ref = strings.TrimSpace(ref)
	if id, err := uuid.Parse(ref); err == nil {
		for _, line := range lines {
			if line.ID == id {
				return line.ID, true
			}
		}
	}
	for _, line := range lines {
		if domain.SameLineName(line.Name, ref) {
			return line.ID, true
		}
	}
	return uuid.Nil, false
}

func writeLinePositions(ctx context.Context, q *storedb.Queries, versionID uuid.UUID, lines []storedb.PlanLine) error {
	if len(lines) == 0 {
		return nil
	}
	if err := q.OffsetPlanLinePositions(ctx, versionID); err != nil {
		return err
	}
	for i, line := range lines {
		if err := q.SetPlanLinePosition(ctx, storedb.SetPlanLinePositionParams{ID: line.ID, Position: int32(i + 1)}); err != nil {
			return err
		}
	}
	return nil
}

var planLineConstraints = map[string]string{"plan_line_name_key": "body.name"}

func planCSV(plan Plan) (string, error) {
	var buf bytes.Buffer
	buf.WriteString("\uFEFF")
	w := csv.NewWriter(&buf)
	header := []string{"需求编号", "阶段", "名称", "完成标准", "负责人", "预计工时", "截止日期", "WBS", "主线", "开始日期", "前置", "状态"}
	if err := w.Write(header); err != nil {
		return "", err
	}
	for _, task := range plan.Tasks {
		preds := make([]string, 0, len(task.Predecessors))
		for _, pred := range task.Predecessors {
			label := pred.WBS
			if label == "" {
				label = pred.Ref
			}
			kind := pred.Kind
			if kind == "" {
				kind = "fs"
			}
			preds = append(preds, label+" "+strings.ToUpper(kind))
		}
		row := []string{
			formulaCell(task.Requirement),
			formulaCell(phaseLabel(domain.Phase(task.Phase))),
			formulaCell(task.Name),
			formulaCell(task.DoneWhen),
			formulaCell(task.Assignee),
			task.Estimate,
			task.DueOn,
			task.WBS,
			formulaCell(task.Line),
			task.StartsOn,
			formulaCell(strings.Join(preds, ";")),
			taskStatusZh(task.Status),
		}
		if err := w.Write(row); err != nil {
			return "", err
		}
	}
	w.Flush()
	return buf.String(), w.Error()
}

func formulaCell(value string) string {
	if value == "" {
		return ""
	}
	switch value[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "\t" + value
	default:
		return value
	}
}

// fillTaskPlan copies the plan fields onto a task the rest of the app returns.
func (s *Service) fillTaskPlan(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, row storedb.Task, view *Task) error {
	graph, err := s.loadVersionPlan(ctx, q, projectID, row.VersionID)
	if err != nil {
		return err
	}
	version, err := s.versionByID(ctx, q, projectID, row.VersionID)
	if err != nil {
		return err
	}
	idx := indexPlan(graph, version.Code)
	view.StartsOn = formatDate(row.StartsOn)
	view.Workdays = domain.Workdays(row.StartsOn, row.DueOn)
	if days := domain.TaskOverdueDays(row.DueOn, domain.TaskStatus(row.Status), s.Today()); days > 0 {
		view.OverdueDays = days
	}
	if row.LineID != nil {
		view.LineID = row.LineID.String()
		view.Line = idx.line[*row.LineID].Name
		if row.LinePosition != nil {
			view.LinePosition = int(*row.LinePosition)
		}
		view.WBS = idx.wbs[row.ID]
	}
	if preds := planLinks(idx, idx.preds[row.ID], true); len(preds) > 0 {
		view.Predecessors = preds
	}
	if succs := planLinks(idx, idx.succs[row.ID], false); len(succs) > 0 {
		view.Successors = succs
	}
	conflicts, unfinished := scheduleNotes(row, idx)
	if len(conflicts) > 0 {
		view.Conflicts = conflicts
	}
	if len(unfinished) > 0 {
		view.Unfinished = unfinished
	}
	return nil
}

func shortPlanDay(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	_, month, day := value.UTC().Date()
	return fmt.Sprintf("%d-%02d", month, day)
}

func shownLine(name string) string {
	if strings.TrimSpace(name) == "" {
		return "未分主线"
	}
	return name
}

func changeSentence(label string, before, after planSnap) string {
	if label == "" {
		label = "任务"
	}
	var parts []string
	if before.line != after.line {
		parts = append(parts, "主线从 "+shownLine(before.line)+" 改到 "+shownLine(after.line))
	}
	if before.wbs != after.wbs {
		parts = append(parts, "位置从 "+showPlan(before.wbs)+" 改到 "+showPlan(after.wbs))
	}
	if before.start != after.start {
		parts = append(parts, "开始日期从 "+showPlan(before.start)+" 改到 "+showPlan(after.start))
	}
	if before.due != after.due {
		parts = append(parts, "截止日期从 "+showPlan(before.due)+" 改到 "+showPlan(after.due))
	}
	if planPredsChanged(before, after) {
		parts = append(parts, predPhrase(before.preds, after.preds))
	}
	if len(parts) == 0 {
		return ""
	}
	return "把 " + label + " 的" + strings.Join(parts, "；")
}

type planSnap struct {
	wbs, line, start, due, preds, predKey string
}

func (s *Service) snapPlan(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, row storedb.Task) (planSnap, error) {
	graph, err := s.loadVersionPlan(ctx, q, projectID, row.VersionID)
	if err != nil {
		return planSnap{}, err
	}
	version, err := s.versionByID(ctx, q, projectID, row.VersionID)
	if err != nil {
		return planSnap{}, err
	}
	idx := indexPlan(graph, version.Code)
	line := ""
	if row.LineID != nil {
		line = idx.line[*row.LineID].Name
	}
	return planSnap{
		wbs: idx.wbs[row.ID], line: line, start: shortPlanDay(row.StartsOn), due: shortPlanDay(row.DueOn),
		preds: predText(idx, idx.preds[row.ID]), predKey: depPredKey(idx.preds[row.ID]),
	}, nil
}

func planPredsChanged(before, after planSnap) bool {
	if before.predKey != "" || after.predKey != "" {
		return before.predKey != after.predKey
	}
	return before.preds != after.preds
}

func depPredKey(deps []storedb.ListTaskDepsForVersionRow) string {
	if len(deps) == 0 {
		return ""
	}
	parts := make([]string, len(deps))
	for i, dep := range deps {
		parts[i] = dep.PredecessorID.String() + "/" + dep.Kind
	}
	slices.Sort(parts)
	return strings.Join(parts, ",")
}

func planPeople(members []storedb.ListProjectMembersRow) []PlanPerson {
	people := activePeople(members)
	labels := planChoiceLabels(people)
	out := make([]PlanPerson, len(people))
	for i, person := range people {
		out[i] = PlanPerson{ID: *person.UserID, Name: labels[i]}
	}
	return out
}

func activePeople(members []storedb.ListProjectMembersRow) []storedb.ListProjectMembersRow {
	out := make([]storedb.ListProjectMembersRow, 0)
	for _, member := range members {
		if !memberActive(member) || member.Kind != string(KindHuman) || member.UserID == nil {
			continue
		}
		out = append(out, member)
	}
	slices.SortFunc(out, func(a, b storedb.ListProjectMembersRow) int {
		if a.DisplayName != b.DisplayName {
			return strings.Compare(a.DisplayName, b.DisplayName)
		}
		return strings.Compare(a.UserID.String(), b.UserID.String())
	})
	return out
}

// planChoiceLabels names each person. A display name used once stays as it is.
// A shared name gains the email, so an agent can tell the two people apart.
func planChoiceLabels(people []storedb.ListProjectMembersRow) []string {
	counts := map[string]int{}
	for _, person := range people {
		counts[person.DisplayName]++
	}
	labels := make([]string, len(people))
	for i, person := range people {
		labels[i] = personChoice(person.DisplayName, person.Email, counts[person.DisplayName] > 1)
	}
	return labels
}

func personChoice(name, email string, duplicated bool) string {
	name = ClipEcho(name)
	if !duplicated {
		return name
	}
	return name + " <" + ClipEcho(email) + ">"
}

// ownerToken accepts the label an agent copied back, "林夏 <lin1@example.com>".
func ownerToken(token string) string {
	token = strings.TrimSpace(token)
	if open := strings.LastIndex(token, "<"); open >= 0 && strings.HasSuffix(token, ">") {
		email := strings.TrimSpace(token[open+1 : len(token)-1])
		if strings.Contains(email, "@") {
			return email
		}
	}
	return token
}

// ClipEcho limits one value echoed from a progress-plan write (开发规范 §10).
func ClipEcho(value string) string {
	return clip(strings.TrimSpace(value), 60)
}

// predPhrase is the activity clause for predecessors. An empty list is 「（无）」,
// and the parenthesis sits against 「改到」.
func predPhrase(before, after string) string {
	to := showPred(after)
	gap := " "
	if strings.HasPrefix(to, "（") {
		gap = ""
	}
	return "前置从 " + showPred(before) + " 改到" + gap + to
}

func showPred(value string) string {
	if strings.TrimSpace(value) == "" {
		return "（无）"
	}
	return value
}

func taskStatusZh(status string) string {
	switch status {
	case "not_started":
		return "待认领"
	case "in_progress":
		return "进行中"
	case "pending_review":
		return "已完成"
	case "passed":
		return "已验收"
	case "cancelled":
		return "已取消"
	default:
		return status
	}
}

func findPlanLine(ctx context.Context, q *storedb.Queries, version storedb.Version, ref string) (storedb.PlanLine, error) {
	lines, err := q.ListPlanLines(ctx, version.ID)
	if err != nil {
		return storedb.PlanLine{}, err
	}
	if id, err := uuid.Parse(ref); err == nil {
		for _, line := range lines {
			if line.ID == id {
				return line, nil
			}
		}
		return storedb.PlanLine{}, invalid("body.id", fmt.Sprintf("no line %s in %s", ClipEcho(ref), version.Code))
	}
	var found *storedb.PlanLine
	for i := range lines {
		if domain.SameLineName(lines[i].Name, ref) {
			if found != nil {
				return storedb.PlanLine{}, invalid("body.id", fmt.Sprintf("%s matches more than one line in %s", ClipEcho(ref), version.Code))
			}
			found = &lines[i]
		}
	}
	if found == nil {
		return storedb.PlanLine{}, invalid("body.id", fmt.Sprintf("no line %s in %s", ClipEcho(ref), version.Code))
	}
	return *found, nil
}

func planTag(ref, name string) string {
	ref = strings.TrimSpace(ref)
	name = strings.TrimSpace(name)
	if ref == "" {
		return name
	}
	if name == "" {
		return ref
	}
	return ref + " " + name
}

func predText(idx planIndex, deps []storedb.ListTaskDepsForVersionRow) string {
	parts := make([]string, 0, len(deps))
	for _, dep := range deps {
		label := idx.wbs[dep.PredecessorID]
		if label == "" {
			label = idx.ref[dep.PredecessorID]
		}
		parts = append(parts, label+" "+strings.ToUpper(dep.Kind))
	}
	return strings.Join(parts, ";")
}

func touchesSchedule(in TaskInput) bool {
	return in.DueOn != nil || in.ClearDue || in.StartsOn != nil || in.ClearStart || hasPlacement(in)
}

func hasPlacement(in TaskInput) bool {
	return strings.TrimSpace(in.Line) != "" || in.ClearLine || strings.TrimSpace(in.After) != "" || in.First || in.Predecessors != nil
}

func hasPlanFields(in TaskInput) bool {
	return strings.TrimSpace(in.Line) != "" || strings.TrimSpace(in.WBS) != "" || in.Predecessors != nil || in.StartsOn != nil
}
