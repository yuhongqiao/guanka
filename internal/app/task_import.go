package app

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// CreateTasks inserts every draft in one transaction. One failure inserts none.
func (s *Service) CreateTasks(ctx context.Context, actor Actor, project string, drafts []TaskDraft) ([]Task, error) {
	if len(drafts) == 0 {
		return nil, invalid("body.tasks", "add at least one task")
	}
	if len(drafts) > 200 {
		return nil, invalid("body.tasks", "create at most 200 tasks at once")
	}
	var out []Task
	err := s.tx(ctx, planLineConstraints, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionPlan, false); err != nil {
			return err
		}
		pending := make([]pendingPlan, 0, len(drafts))
		for i, draft := range drafts {
			draft.Input.DeferPlan = true
			task, err := s.insertDraft(ctx, q, actor, m, draft)
			if err != nil {
				return withTaskIndex(err, i)
			}
			pending = append(pending, pendingPlan{at: i, id: task.ID, in: draft.Input, ref: task.Ref})
		}
		if err := s.placePending(ctx, q, actor, m, pending); err != nil {
			return err
		}
		out = make([]Task, 0, len(pending))
		for _, item := range pending {
			row, err := q.GetTaskInProject(ctx, storedb.GetTaskInProjectParams{ID: item.id, ProjectID: m.Project.ID})
			if err != nil {
				return err
			}
			view, err := s.presentTask(ctx, q, m, row, item.ref)
			if err != nil {
				return err
			}
			out = append(out, view)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PreviewTaskImport checks every row and writes nothing.
func (s *Service) PreviewTaskImport(ctx context.Context, actor Actor, project, version, text string) (TaskImport, error) {
	return s.importTasks(ctx, actor, project, version, text, false)
}

// CommitTaskImport writes every row, or none when any row cannot be imported.
func (s *Service) CommitTaskImport(ctx context.Context, actor Actor, project, version, text string) (TaskImport, error) {
	return s.importTasks(ctx, actor, project, version, text, true)
}

func (s *Service) importTasks(ctx context.Context, actor Actor, project, version, text string, write bool) (TaskImport, error) {
	rows, cols, err := parseTaskTable(text)
	if err != nil {
		return TaskImport{}, err
	}
	var result TaskImport
	err = s.tx(ctx, planLineConstraints, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionPlan, false); err != nil {
			return err
		}
		members, err := q.ListProjectMembers(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		drafts := make([]TaskDraft, 0, len(rows))
		result.Lines = make([]TaskImportLine, 0, len(rows))
		okAll := true
		for _, raw := range rows {
			draft, reason := parseImportRow(raw.cells, cols, version, members)
			if reason == "" {
				reason = s.vetDraft(ctx, q, m, draft)
			}
			if reason == "" && hasPlanFields(draft.Input) && strings.TrimSpace(draft.Requirement) != "" {
				reason = s.importPlanVersion(ctx, q, m, draft.Requirement, version)
			}
			if reason != "" {
				okAll = false
			}
			result.Lines = append(result.Lines, importLine(raw, cols, reason))
			drafts = append(drafts, draft)
		}
		if err := s.annotateImport(ctx, q, m, version, drafts, &result); err != nil {
			return err
		}
		for _, line := range result.Lines {
			if line.Reason != "" {
				okAll = false
			}
		}
		if !write || !okAll {
			if write && !okAll {
				return importCommitError(result)
			}
			return nil
		}
		pending := make([]pendingPlan, 0, len(drafts))
		for i, draft := range drafts {
			draft.Input.DeferPlan = true
			task, err := s.insertDraft(ctx, q, actor, m, draft)
			if err != nil {
				return err
			}
			pending = append(pending, pendingPlan{at: i, id: task.ID, in: draft.Input, ref: task.Ref})
		}
		if err := s.placePending(ctx, q, actor, m, pending); err != nil {
			return err
		}
		result.Tasks = make([]Task, 0, len(pending))
		for _, item := range pending {
			row, err := q.GetTaskInProject(ctx, storedb.GetTaskInProjectParams{ID: item.id, ProjectID: m.Project.ID})
			if err != nil {
				return err
			}
			view, err := s.presentTask(ctx, q, m, row, item.ref)
			if err != nil {
				return err
			}
			result.Tasks = append(result.Tasks, view)
		}
		return nil
	})
	if result.Lines == nil {
		result.Lines = []TaskImportLine{}
	}
	if result.Tasks == nil {
		result.Tasks = []Task{}
	}
	if result.NewLines == nil {
		result.NewLines = []string{}
	}
	return result, err
}

// withTaskIndex points a phase-closed refusal at the batch row that caused it.
func withTaskIndex(err error, index int) error {
	var closed *PhaseClosedError
	if !errors.As(err, &closed) || closed.Violation == nil {
		return err
	}
	copyV := *closed.Violation
	copyV.Details = append([]domain.Detail(nil), closed.Violation.Details...)
	for i := range copyV.Details {
		if copyV.Details[i].Location == "body.phase" {
			copyV.Details[i].Location = fmt.Sprintf("body.tasks[%d].phase", index)
		}
	}
	return &PhaseClosedError{Violation: &copyV, Version: closed.Version}
}

func (s *Service) insertDraft(ctx context.Context, q *storedb.Queries, actor Actor, m membership, draft TaskDraft) (Task, error) {
	if strings.TrimSpace(draft.Requirement) != "" {
		return s.insertRequirementTask(ctx, q, actor, m, draft.Requirement, draft.Input)
	}
	return s.insertVersionTask(ctx, q, actor, m, draft.Version, draft.Input)
}

func (s *Service) vetDraft(ctx context.Context, q *storedb.Queries, m membership, draft TaskDraft) string {
	var err error
	if strings.TrimSpace(draft.Requirement) != "" {
		_, _, err = s.prepareRequirementTask(ctx, q, m, draft.Requirement, draft.Input.Phase)
		if errors.Is(err, ErrNotFound) {
			return "unknown_requirement"
		}
	} else {
		_, err = s.prepareVersionTask(ctx, q, m, draft.Version, draft.Input.Phase)
		if errors.Is(err, ErrNotFound) {
			return "unknown_version"
		}
	}
	return importReason(err)
}

type rawTaskRow struct {
	line  int
	cells []string
}

type taskCols struct {
	req, phase, name, done, who, estimate, due, wbs, line, start, preds int
}

func positionalCols() taskCols {
	return taskCols{req: 0, phase: 1, name: 2, done: 3, who: 4, estimate: 5, due: 6, wbs: 7, line: 8, start: 9, preds: 10}
}

func parseTaskTable(text string) ([]rawTaskRow, taskCols, error) {
	text = strings.TrimPrefix(text, "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if strings.TrimSpace(text) == "" {
		return nil, taskCols{}, invalid("body.text", "paste a table or choose a CSV file")
	}
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	reader.Comma = tableComma(text)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, taskCols{}, invalid("body.text", "the table could not be read")
	}
	rows := make([]rawTaskRow, 0, len(records))
	for i, cells := range records {
		if blankRow(cells) {
			continue
		}
		rows = append(rows, rawTaskRow{line: i + 1, cells: cells})
	}
	if len(rows) == 0 {
		return nil, taskCols{}, invalid("body.text", "paste a table or choose a CSV file")
	}
	cols := positionalCols()
	if isTaskHeader(rows[0].cells) {
		cols = headerCols(rows[0].cells)
		rows = rows[1:]
	}
	if len(rows) == 0 {
		return nil, taskCols{}, invalid("body.text", "add at least one task")
	}
	if len(rows) > 200 {
		return nil, taskCols{}, invalid("body.text", "import at most 200 tasks at once")
	}
	return rows, cols, nil
}

func headerCols(cells []string) taskCols {
	cols := taskCols{req: -1, phase: -1, name: -1, done: -1, who: -1, estimate: -1, due: -1, wbs: -1, line: -1, start: -1, preds: -1}
	for i, cell := range cells {
		switch strings.ToLower(strings.TrimSpace(cell)) {
		case "requirement", "需求", "需求编号":
			cols.req = i
		case "phase", "阶段":
			cols.phase = i
		case "name", "名称":
			cols.name = i
		case "donewhen", "完成标准":
			cols.done = i
		case "assignee", "负责人":
			cols.who = i
		case "estimate", "预计工时":
			cols.estimate = i
		case "due", "截止日期":
			cols.due = i
		case "wbs":
			cols.wbs = i
		case "line", "主线":
			cols.line = i
		case "start", "开始日期":
			cols.start = i
		case "predecessors", "前置":
			cols.preds = i
		}
	}
	return cols
}

func colCell(cells []string, index int) string {
	if index < 0 || index >= len(cells) {
		return ""
	}
	return strings.TrimSpace(cells[index])
}

func parseImportRow(cells []string, cols taskCols, version string, members []storedb.ListProjectMembersRow) (TaskDraft, string) {
	draft := TaskDraft{Requirement: colCell(cells, cols.req), Version: strings.TrimSpace(version)}
	phase, ok := canonicalPhase(colCell(cells, cols.phase))
	if !ok {
		return draft, "unknown_phase"
	}
	draft.Input.Phase = phase
	draft.Input.Name = colCell(cells, cols.name)
	draft.Input.DoneWhen = colCell(cells, cols.done)
	if draft.Input.Name == "" {
		return draft, "empty_name"
	}
	assignee := colCell(cells, cols.who)
	if assignee != "" {
		row, count := findAssignee(members, assignee)
		switch count {
		case 0:
			return draft, "unknown_assignee"
		case 1:
			if row.Kind == string(KindHuman) {
				draft.Input.AssigneeUser = row.UserID
			} else {
				draft.Input.AssigneeAgent = row.AgentID
			}
		default:
			return draft, "ambiguous_assignee"
		}
	}
	estimate := colCell(cells, cols.estimate)
	if estimate != "" {
		hours, err := strconv.ParseFloat(estimate, 64)
		if err != nil || hours < 0 || math.IsNaN(hours) || math.IsInf(hours, 0) {
			return draft, "bad_estimate"
		}
		draft.Input.Estimate = &hours
	}
	due := colCell(cells, cols.due)
	if due != "" {
		day, err := parseDay(due)
		if err != nil {
			return draft, "bad_due"
		}
		draft.Input.DueOn = &day
	}
	start := colCell(cells, cols.start)
	if start != "" {
		day, err := parseDay(start)
		if err != nil {
			return draft, "bad_start"
		}
		draft.Input.StartsOn = &day
	}
	draft.Input.Line = colCell(cells, cols.line)
	draft.Input.WBS = colCell(cells, cols.wbs)
	preds := colCell(cells, cols.preds)
	if preds != "" {
		if _, v := domain.ParsePredecessors(preds); v != nil {
			return draft, "bad_predecessor"
		}
		draft.Input.Predecessors = &[]string{preds}
	}
	if draft.Requirement == "" && draft.Version == "" {
		return draft, "missing_version"
	}
	return draft, ""
}

func importLine(raw rawTaskRow, cols taskCols, reason string) TaskImportLine {
	return TaskImportLine{
		Line: raw.line, OK: reason == "", Reason: reason,
		Requirement: colCell(raw.cells, cols.req), Phase: colCell(raw.cells, cols.phase),
		Name: colCell(raw.cells, cols.name), DoneWhen: colCell(raw.cells, cols.done),
		Assignee: colCell(raw.cells, cols.who), Estimate: colCell(raw.cells, cols.estimate),
		Due: colCell(raw.cells, cols.due), LineName: colCell(raw.cells, cols.line),
		Start: colCell(raw.cells, cols.start), Predecessors: colCell(raw.cells, cols.preds),
	}
}

func (s *Service) importPlanVersion(ctx context.Context, q *storedb.Queries, m membership, requirement, version string) string {
	req, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: requirement})
	if err != nil || req.VersionID == nil {
		return ""
	}
	got, err := s.versionByID(ctx, q, m.Project.ID, *req.VersionID)
	if err != nil {
		return ""
	}
	if got.Code != strings.TrimSpace(version) {
		return "wrong_version"
	}
	return ""
}

func (s *Service) annotateImport(ctx context.Context, q *storedb.Queries, m membership, version string, drafts []TaskDraft, result *TaskImport) error {
	if strings.TrimSpace(version) == "" {
		if result.NewLines == nil {
			result.NewLines = []string{}
		}
		return nil
	}
	ver, err := s.resolveVersion(ctx, q, m.Project.ID, version)
	if err != nil {
		if result.NewLines == nil {
			result.NewLines = []string{}
		}
		return nil
	}
	graph, err := s.loadVersionPlan(ctx, q, m.Project.ID, ver.ID)
	if err != nil {
		return err
	}
	idx := indexPlan(graph, ver.Code)
	counts := map[uuid.UUID]int{}
	for _, row := range graph.tasks {
		if row.LineID != nil {
			counts[*row.LineID]++
		}
	}
	lines := make([]domain.SheetLine, 0, len(graph.lines))
	for _, line := range graph.lines {
		lines = append(lines, domain.SheetLine{Name: line.Name, Position: int(line.Position), Count: counts[line.ID]})
	}
	tasks := make([]domain.SheetTask, 0, len(graph.tasks))
	for _, row := range graph.tasks {
		tasks = append(tasks, domain.SheetTask{
			ID: row.ID.String(), WBS: idx.wbs[row.ID], Refs: []string{idx.ref[row.ID], row.ID.String()},
			Start: row.StartsOn, Due: row.DueOn,
		})
	}
	deps := make([]domain.SheetDep, 0, len(graph.deps))
	for _, dep := range graph.deps {
		deps = append(deps, domain.SheetDep{TaskID: dep.TaskID.String(), PredID: dep.PredecessorID.String()})
	}
	rows := make([]domain.SheetRow, len(drafts))
	for i, draft := range drafts {
		var tokens []domain.PredToken
		if draft.Input.Predecessors != nil {
			tokens, _ = domain.ParsePredecessors(strings.Join(*draft.Input.Predecessors, ";"))
		}
		rows[i] = domain.SheetRow{
			Label: draft.Input.WBS, Line: draft.Input.Line, Start: draft.Input.StartsOn, Due: draft.Input.DueOn, Preds: tokens,
		}
	}
	places, newLines := domain.AssignSheet(lines, tasks, deps, rows)
	if newLines == nil {
		newLines = []string{}
	}
	result.NewLines = newLines
	for i, place := range places {
		if i >= len(result.Lines) {
			break
		}
		result.Lines[i].WBS = place.WBS
		result.Lines[i].WBSNote = place.Note
		if place.Line != "" {
			result.Lines[i].LineName = place.Line
		}
		if result.Lines[i].Reason == "" && place.Reason != "" {
			result.Lines[i].Reason = explainImportReason(place.Reason, ver.Code, drafts[i])
			result.Lines[i].OK = false
		}
	}
	return nil
}

func importCommitError(result TaskImport) error {
	cycleAt := -1
	cycleMsg := ""
	cycleSet := false
	for i, line := range result.Lines {
		if line.Reason == "" {
			continue
		}
		if strings.Contains(line.Reason, "→") {
			on := labelOnCycle(line.Reason, line.WBS)
			set := strings.TrimSpace(line.Predecessors) != ""
			if cycleMsg == "" || (set && on && !cycleSet) {
				cycleAt = i
				cycleMsg = line.Reason
				cycleSet = set && on
			}
			continue
		}
		if strings.HasPrefix(line.Reason, "unknown predecessor") {
			return invalid(fmt.Sprintf("body.lines[%d].predecessors[0]", i), line.Reason)
		}
		if strings.HasPrefix(line.Reason, "start ") || line.Reason == "bad_start" {
			return invalid(fmt.Sprintf("body.lines[%d].startsOn", i), line.Reason)
		}
	}
	if cycleMsg != "" {
		return &domain.Violation{
			Code: domain.CodePlanCycle, Message: cycleMsg,
			Details: []domain.Detail{{
				Location: fmt.Sprintf("body.lines[%d].predecessors", cycleAt),
				Message:  cycleMsg,
			}},
		}
	}
	return invalid("body.text", "one or more rows cannot be imported")
}

func explainImportReason(reason, version string, draft TaskDraft) string {
	raw := derefStrings(draft.Input.Predecessors)
	switch reason {
	case "unknown_predecessor":
		_, ref := firstPred(raw)
		return fmt.Sprintf("unknown predecessor %s in %s", ClipEcho(ref), version)
	case "bad_start":
		return startProblem(draft.Input.StartsOn, draft.Input.DueOn)
	case "self_predecessor":
		_, ref := firstPred(raw)
		return fmt.Sprintf("a task cannot depend on itself: %s", ClipEcho(ref))
	case "duplicate_predecessor":
		_, ref := firstPred(raw)
		return fmt.Sprintf("a predecessor is listed twice: %s", ClipEcho(ref))
	default:
		return reason
	}
}

func importReason(err error) string {
	if err == nil {
		return ""
	}
	var violation *domain.Violation
	if errors.As(err, &violation) {
		switch {
		case strings.Contains(violation.Message, "backlog"):
			return "backlog"
		case strings.Contains(violation.Message, "takes no new tasks"):
			return violation.Message
		case strings.Contains(violation.Message, "new tasks"):
			return "phase_closed"
		default:
			return string(violation.Code)
		}
	}
	var failed *ValidationError
	if errors.As(err, &failed) {
		for _, field := range failed.Fields {
			switch field.Location {
			case "body.phase":
				return "unknown_phase"
			case "body.name":
				return "empty_name"
			case "body.version":
				return "missing_version"
			case "body.requirement":
				return "unknown_requirement"
			}
		}
	}
	return "not_importable"
}

func findAssignee(rows []storedb.ListProjectMembersRow, name string) (storedb.ListProjectMembersRow, int) {
	var found storedb.ListProjectMembersRow
	count := 0
	for _, row := range rows {
		if !memberActive(row) {
			continue
		}
		if row.DisplayName == name || (row.Email != "" && strings.EqualFold(row.Email, name)) {
			found = row
			count++
		}
	}
	return found, count
}

var phaseAliases = map[string]string{
	"requirement": "requirement",
	"prototype":   "prototype",
	"design":      "design",
	"development": "development",
	"testing":     "testing",
	"release":     "release",
	"需求":          "requirement",
	"原型":          "prototype",
	"方案":          "design",
	"开发":          "development",
	"测试":          "testing",
	"上线":          "release",
}

func canonicalPhase(value string) (string, bool) {
	text := strings.TrimSpace(value)
	if mapped, ok := phaseAliases[text]; ok {
		return mapped, true
	}
	if mapped, ok := phaseAliases[strings.ToLower(text)]; ok {
		return mapped, true
	}
	return "", false
}

func isTaskHeader(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(cells[0])) {
	case "requirement", "需求", "需求编号":
		return true
	default:
		return false
	}
}

func tableComma(text string) rune {
	first := text
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		first = text[:i]
	}
	if strings.Count(first, "\t") > strings.Count(first, ",") {
		return '\t'
	}
	return ','
}

func blankRow(cells []string) bool {
	for _, cell := range cells {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func parseDay(value string) (time.Time, error) {
	return time.Parse("2006-01-02", strings.TrimSpace(value))
}
