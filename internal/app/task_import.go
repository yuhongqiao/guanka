package app

import (
	"context"
	"encoding/csv"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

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
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionPlan, false); err != nil {
			return err
		}
		out = make([]Task, 0, len(drafts))
		for _, draft := range drafts {
			task, err := s.insertDraft(ctx, q, actor, m, draft)
			if err != nil {
				return err
			}
			out = append(out, task)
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
	rows, err := parseTaskTable(text)
	if err != nil {
		return TaskImport{}, err
	}
	var result TaskImport
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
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
			draft, reason := parseImportRow(raw.cells, version, members)
			if reason == "" {
				reason = s.vetDraft(ctx, q, m, draft)
			}
			if reason != "" {
				okAll = false
			}
			result.Lines = append(result.Lines, importLine(raw, reason))
			drafts = append(drafts, draft)
		}
		if !write || !okAll {
			if write && !okAll {
				return invalid("body.text", "one or more rows cannot be imported")
			}
			return nil
		}
		result.Tasks = make([]Task, 0, len(drafts))
		for _, draft := range drafts {
			task, err := s.insertDraft(ctx, q, actor, m, draft)
			if err != nil {
				return err
			}
			result.Tasks = append(result.Tasks, task)
		}
		return nil
	})
	if result.Lines == nil {
		result.Lines = []TaskImportLine{}
	}
	if result.Tasks == nil {
		result.Tasks = []Task{}
	}
	return result, err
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

func parseTaskTable(text string) ([]rawTaskRow, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if strings.TrimSpace(text) == "" {
		return nil, invalid("body.text", "paste a table or choose a CSV file")
	}
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	reader.Comma = tableComma(text)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, invalid("body.text", "the table could not be read")
	}
	rows := make([]rawTaskRow, 0, len(records))
	for i, cells := range records {
		if blankRow(cells) {
			continue
		}
		rows = append(rows, rawTaskRow{line: i + 1, cells: cells})
	}
	if len(rows) == 0 {
		return nil, invalid("body.text", "paste a table or choose a CSV file")
	}
	if isTaskHeader(rows[0].cells) {
		rows = rows[1:]
	}
	if len(rows) == 0 {
		return nil, invalid("body.text", "add at least one task")
	}
	if len(rows) > 200 {
		return nil, invalid("body.text", "import at most 200 tasks at once")
	}
	return rows, nil
}

func parseImportRow(cells []string, version string, members []storedb.ListProjectMembersRow) (TaskDraft, string) {
	cells = padCells(cells, 7)
	draft := TaskDraft{Requirement: strings.TrimSpace(cells[0]), Version: strings.TrimSpace(version)}
	phase, ok := canonicalPhase(cells[1])
	if !ok {
		return draft, "unknown_phase"
	}
	draft.Input.Phase = phase
	draft.Input.Name = strings.TrimSpace(cells[2])
	draft.Input.DoneWhen = strings.TrimSpace(cells[3])
	if draft.Input.Name == "" {
		return draft, "empty_name"
	}
	assignee := strings.TrimSpace(cells[4])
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
	estimate := strings.TrimSpace(cells[5])
	if estimate != "" {
		hours, err := strconv.ParseFloat(estimate, 64)
		if err != nil || hours < 0 || math.IsNaN(hours) || math.IsInf(hours, 0) {
			return draft, "bad_estimate"
		}
		draft.Input.Estimate = &hours
	}
	due := strings.TrimSpace(cells[6])
	if due != "" {
		day, err := parseDay(due)
		if err != nil {
			return draft, "bad_due"
		}
		draft.Input.DueOn = &day
	}
	if draft.Requirement == "" && draft.Version == "" {
		return draft, "missing_version"
	}
	return draft, ""
}

func importLine(raw rawTaskRow, reason string) TaskImportLine {
	cells := padCells(raw.cells, 7)
	return TaskImportLine{
		Line: raw.line, OK: reason == "", Reason: reason,
		Requirement: strings.TrimSpace(cells[0]), Phase: strings.TrimSpace(cells[1]),
		Name: strings.TrimSpace(cells[2]), DoneWhen: strings.TrimSpace(cells[3]),
		Assignee: strings.TrimSpace(cells[4]), Estimate: strings.TrimSpace(cells[5]),
		Due: strings.TrimSpace(cells[6]),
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

func padCells(cells []string, n int) []string {
	if len(cells) >= n {
		return cells
	}
	out := make([]string, n)
	copy(out, cells)
	return out
}

func parseDay(value string) (time.Time, error) {
	return time.Parse("2006-01-02", strings.TrimSpace(value))
}
