package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// TestRun is one round of testing against a version.
type TestRun struct {
	ID             uuid.UUID `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Version        string    `json:"version"`
	OwnerID        string    `json:"ownerId"`
	OwnerName      string    `json:"ownerName"`
	StartsOn       string    `json:"startsOn,omitempty"`
	EndsOn         string    `json:"endsOn,omitempty"`
	Status         string    `json:"status"`
	Total          int       `json:"total"`
	Executed       int       `json:"executed"`
	Passed         int       `json:"passed"`
	Failed         int       `json:"failed"`
	Blocked        int       `json:"blocked"`
	Skipped        int       `json:"skipped"`
	Pending        int       `json:"pending"`
	PassRate       int       `json:"passRate"`
	AllowedActions []string  `json:"allowedActions"`
	Cases          []RunCase `json:"cases"`
	UpdatedAt      string    `json:"updatedAt"`
}

// RunCase is one case inside a run, with the steps stored at execution.
type RunCase struct {
	Retest         *Retest    `json:"retest,omitempty"`
	Case           string     `json:"case"`
	Title          string     `json:"title"`
	Requirement    string     `json:"requirement"`
	Result         string     `json:"result"`
	Actual         string     `json:"actual,omitempty"`
	Precondition   string     `json:"precondition,omitempty"`
	Steps          []CaseStep `json:"steps"`
	Bug            string     `json:"bug,omitempty"`
	ExecutorKind   string     `json:"executorKind,omitempty"`
	ExecutorName   string     `json:"executorName,omitempty"`
	ExecutorOwner  string     `json:"executorOwner,omitempty"`
	ExecutedAt     string     `json:"executedAt,omitempty"`
	AllowedActions []string   `json:"allowedActions"`
}

// RunInput creates a run. An empty owner is the caller, who must be a person.
type RunInput struct {
	Name     string
	Version  string
	OwnerID  string
	StartsOn string
	EndsOn   string
}

// RunFilter selects runs. Status and version are empty or a known value.
// Sort is empty, number, name, or updated. An empty sort keeps the stored order
// (number, newest first). Order is asc or desc, and defaults to desc when sorting.
type RunFilter struct {
	Search  string
	Version string
	Status  string
	Sort    string
	Order   string
	Limit   int
	Offset  int
}

// AddCasesInput adds cases by code, by one requirement, or by several.
// Requirement is the single code the HTTP form sends. Requirements is the
// list an AI passes. Both are kept, and a case named twice is added once.
type AddCasesInput struct {
	Cases        []string
	Requirement  string
	Requirements []string
}

// ResultInput records one execution. FileBug opens a bug from a failure and
// then Severity is required, from 1 to 4.
type ResultInput struct {
	Case     string
	Result   string
	Actual   string
	FileBug  bool
	Severity int
}

// TestingFact is what a testing-phase review shows for one requirement.
type TestingFact struct {
	Requirement string `json:"requirement"`
	Name        string `json:"name"`
	CaseCount   int    `json:"caseCount"`
	Run         string `json:"run,omitempty"`
	Passed      int    `json:"passed"`
	Failed      int    `json:"failed"`
	Blocked     int    `json:"blocked"`
	Skipped     int    `json:"skipped"`
	Pending     int    `json:"pending"`
	Executed    int    `json:"executed"`
	PassRate    int    `json:"passRate"`
	OpenBugs    int    `json:"openBugs"`
}

type runCounts struct {
	total, executed, passed, failed, blocked, skipped, pending int
}

// CreateRun opens a run on an open version. The owner is a person on the project.
func (s *Service) CreateRun(ctx context.Context, actor Actor, project string, in RunInput) (TestRun, error) {
	return s.openRun(ctx, actor, project, in, AddCasesInput{})
}

// CreateRunWithCases opens a run and adds cases in the same transaction.
// An empty add list only opens the run. If the cases cannot be added, nothing is kept.
func (s *Service) CreateRunWithCases(ctx context.Context, actor Actor, project string, in RunInput, add AddCasesInput) (TestRun, error) {
	return s.openRun(ctx, actor, project, in, add)
}

func (s *Service) openRun(ctx context.Context, actor Actor, project string, in RunInput, add AddCasesInput) (TestRun, error) {
	var out TestRun
	err := s.tx(ctx, map[string]string{
		"test_run_code_unique":   "body.name",
		"test_run_number_unique": "body.name",
		"test_run_case_unique":   "body.cases",
	}, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionWorkTask, false); err != nil {
			return err
		}
		name, err := cleanRunName(in.Name)
		if err != nil {
			return err
		}
		version, err := s.openRunVersion(ctx, q, m.Project.ID, in.Version)
		if err != nil {
			return err
		}
		owner, err := s.runOwner(ctx, q, m, actor, in.OwnerID)
		if err != nil {
			return err
		}
		starts, ends, err := s.optionalSpan(in.StartsOn, in.EndsOn)
		if err != nil {
			return err
		}
		number, err := q.NextRunNumber(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		row, err := q.InsertTestRun(ctx, storedb.InsertTestRunParams{
			ProjectID: m.Project.ID, Number: number, Code: runCode(number), Name: name,
			VersionID: version.ID, OwnerID: owner, StartsOn: starts, EndsOn: ends,
			Status: string(domain.RunNotStarted),
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "test_run.created", ObjectType: "test_run", ObjectID: &row.ID,
			Label: bugLabel(row.Code, row.Name),
		}); err != nil {
			return err
		}
		if len(add.Cases) == 0 && len(requirementCodes(add)) == 0 {
			out, err = s.presentRun(ctx, q, m, row, true)
			return err
		}
		out, err = s.addCasesTo(ctx, q, actor, m, row, add)
		return err
	})
	return out, err
}

// UpdateRun changes the name, the owner, and the dates. A completed run stays as it is.
func (s *Service) UpdateRun(ctx context.Context, actor Actor, project, code string, in RunInput) (TestRun, error) {
	var out TestRun
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.lockWritableRun(ctx, q, actor, project, code)
		if err != nil {
			return err
		}
		name, err := cleanRunName(in.Name)
		if err != nil {
			return err
		}
		owner, err := s.runOwner(ctx, q, m, actor, in.OwnerID)
		if err != nil {
			return err
		}
		starts, ends, err := s.optionalSpan(in.StartsOn, in.EndsOn)
		if err != nil {
			return err
		}
		if name == row.Name && owner == row.OwnerID && formatDate(starts) == formatDate(row.StartsOn) && formatDate(ends) == formatDate(row.EndsOn) {
			out, err = s.presentRun(ctx, q, m, row, true)
			return err
		}
		updated, err := q.UpdateTestRun(ctx, storedb.UpdateTestRunParams{
			Name: name, OwnerID: owner, StartsOn: starts, EndsOn: ends, Status: row.Status,
			ID: row.ID, ProjectID: m.Project.ID,
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "test_run.updated", ObjectType: "test_run", ObjectID: &row.ID,
			Label: bugLabel(row.Code, name),
		}); err != nil {
			return err
		}
		out, err = s.presentRun(ctx, q, m, updated, true)
		return err
	})
	return out, err
}

// GetRun returns one run and its cases.
func (s *Service) GetRun(ctx context.Context, actor Actor, project, code string) (TestRun, error) {
	var out TestRun
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, err := s.findRun(ctx, q, m.Project.ID, code)
		if err != nil {
			return err
		}
		out, err = s.presentRun(ctx, q, m, row, true)
		return err
	})
	return out, err
}

// ListRuns returns one page of runs.
func (s *Service) ListRuns(ctx context.Context, actor Actor, project string, filter RunFilter) (Page[TestRun], error) {
	var out Page[TestRun]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		query, err := cleanRunQuery(filter)
		if err != nil {
			return err
		}
		var versionID *uuid.UUID
		if query.version != "" {
			row, err := q.GetVersionByCode(ctx, storedb.GetVersionByCodeParams{ProjectID: m.Project.ID, Code: query.version})
			if errors.Is(err, pgx.ErrNoRows) {
				return invalid("query.version", "unknown version")
			}
			if err != nil {
				return err
			}
			versionID = &row.ID
		}
		g, err := s.loadTestGraph(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		matched := make([]storedb.TestRun, 0)
		for _, row := range g.runs {
			if versionID != nil && row.VersionID != *versionID {
				continue
			}
			if query.status != "" && row.Status != query.status {
				continue
			}
			if query.search != "" && !strings.Contains(strings.ToLower(row.Code+" "+row.Name), query.search) {
				continue
			}
			matched = append(matched, row)
		}
		sortRuns(matched, query.sort, query.order)
		items := []TestRun{}
		if query.offset < len(matched) {
			end := query.offset + query.limit
			if end > len(matched) {
				end = len(matched)
			}
			for _, row := range matched[query.offset:end] {
				view, err := presentRunView(m, row, g, false)
				if err != nil {
					return err
				}
				items = append(items, view)
			}
		}
		out = Page[TestRun]{Items: items, Total: len(matched)}
		return nil
	})
	return out, err
}

// AddCases puts active cases on a run. A case already on the run is left as it is.
// Naming an obsolete case refuses the whole request. A requirement adds its active cases.
func (s *Service) AddCases(ctx context.Context, actor Actor, project, code string, in AddCasesInput) (TestRun, error) {
	var out TestRun
	err := s.tx(ctx, map[string]string{"test_run_case_unique": "body.cases"}, func(q *storedb.Queries) error {
		m, row, err := s.lockWritableRun(ctx, q, actor, project, code)
		if err != nil {
			return err
		}
		out, err = s.addCasesTo(ctx, q, actor, m, row, in)
		return err
	})
	return out, err
}

func (s *Service) addCasesTo(ctx context.Context, q *storedb.Queries, actor Actor, m membership, row storedb.TestRun, in AddCasesInput) (TestRun, error) {
	if v := domain.CanAddCase(domain.RunStatus(row.Status), domain.CaseActive); v != nil {
		return TestRun{}, v
	}
	picked, err := s.casesToAdd(ctx, q, m.Project.ID, in)
	if err != nil {
		return TestRun{}, err
	}
	links, err := q.ListRunCases(ctx, row.ID)
	if err != nil {
		return TestRun{}, err
	}
	have := map[uuid.UUID]bool{}
	for _, link := range links {
		have[link.CaseID] = true
	}
	added := 0
	seen := map[uuid.UUID]bool{}
	for _, item := range picked {
		if seen[item.ID] || have[item.ID] {
			seen[item.ID] = true
			continue
		}
		seen[item.ID] = true
		if _, err := q.InsertRunCase(ctx, storedb.InsertRunCaseParams{RunID: row.ID, CaseID: item.ID}); err != nil {
			return TestRun{}, err
		}
		added++
	}
	if added > 0 {
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "test_run.cases_added", ObjectType: "test_run", ObjectID: &row.ID,
			Label: row.Code, Detail: map[string]any{"added": added},
		}); err != nil {
			return TestRun{}, err
		}
	}
	return s.presentRun(ctx, q, m, row, true)
}

// RecordResults stores a result and the steps as they were. A failure can open a bug.
func (s *Service) RecordResults(ctx context.Context, actor Actor, project, code string, items []ResultInput) (TestRun, error) {
	if len(items) == 0 {
		return TestRun{}, invalid("body.items", "record at least one result")
	}
	for _, item := range items {
		if !item.FileBug {
			continue
		}
		if _, err := requireSeverity(item.Severity); err != nil {
			return TestRun{}, err
		}
	}
	var out TestRun
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.lockWritableRun(ctx, q, actor, project, code)
		if err != nil {
			return err
		}
		links, err := q.ListRunCases(ctx, row.ID)
		if err != nil {
			return err
		}
		byCase := map[uuid.UUID]storedb.TestRunCase{}
		for _, link := range links {
			byCase[link.CaseID] = link
		}
		seen := map[string]bool{}
		filed := 0
		for _, item := range items {
			key := strings.ToUpper(trim(item.Case))
			if key == "" || seen[key] {
				return invalid("body.items", "name each case once")
			}
			seen[key] = true
			caseRow, err := s.findCase(ctx, q, m.Project.ID, key)
			if errors.Is(err, ErrNotFound) {
				return invalid("body.items", "unknown case")
			}
			if err != nil {
				return err
			}
			link, ok := byCase[caseRow.ID]
			if !ok {
				return invalid("body.items", "that case is not in this run")
			}
			if v := domain.CanRecordResult(domain.RunStatus(row.Status), trim(item.Result), item.Actual); v != nil {
				return v
			}
			if item.FileBug {
				if v := domain.CanFileBug(trim(item.Result), link.BugID != nil); v != nil {
					return v
				}
			}
			steps, err := decodeSteps(caseRow.Steps)
			if err != nil {
				return err
			}
			raw, err := json.Marshal(steps)
			if err != nil {
				return err
			}
			kind, userID, agentID := actorCols(actor)
			now := s.Now()
			saved, err := q.RecordRunCase(ctx, storedb.RecordRunCaseParams{
				ExecutorKind: kind, ExecutorUserID: userID, ExecutorAgentID: agentID,
				Result: trim(item.Result), Actual: trim(item.Actual), ExecutedAt: &now, StepsSnapshot: raw, ID: link.ID,
			})
			if err != nil {
				return err
			}
			if item.FileBug {
				bug, err := s.insertFailureBug(ctx, q, actor, m, row, caseRow, steps, trim(item.Actual), int32(item.Severity))
				if err != nil {
					return err
				}
				if _, err := q.SetRunCaseBug(ctx, storedb.SetRunCaseBugParams{BugID: &bug.ID, ID: saved.ID}); err != nil {
					return err
				}
				if err := s.record(ctx, q, actor, ActivityInput{
					ProjectID: &m.Project.ID, Action: "test_run.bug_filed", ObjectType: "test_run", ObjectID: &row.ID,
					Label: bugLabel(row.Code, caseRow.Code), Detail: map[string]any{"bug": bug.Code, "case": caseRow.Code},
				}); err != nil {
					return err
				}
				filed++
			}
		}
		next := string(domain.NextRunStatus(domain.RunStatus(row.Status)))
		if next != row.Status {
			updated, err := q.UpdateTestRun(ctx, storedb.UpdateTestRunParams{
				Name: row.Name, OwnerID: row.OwnerID, StartsOn: row.StartsOn, EndsOn: row.EndsOn, Status: next,
				ID: row.ID, ProjectID: m.Project.ID,
			})
			if err != nil {
				return err
			}
			row = updated
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "test_run.executed", ObjectType: "test_run", ObjectID: &row.ID,
			Label: row.Code, Detail: map[string]any{"count": len(items), "bugs": filed},
		}); err != nil {
			return err
		}
		out, err = s.presentRun(ctx, q, m, row, true)
		return err
	})
	return out, err
}

// FileRunBug opens a bug from a failure that was saved earlier.
// severity is required and must be 1 to 4. Levels 1 and 2 block the testing gate.
func (s *Service) FileRunBug(ctx context.Context, actor Actor, project, runCode, caseCode string, severity int) (TestRun, error) {
	rank, err := requireSeverity(severity)
	if err != nil {
		return TestRun{}, err
	}
	var out TestRun
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionWorkTask, false); err != nil {
			return err
		}
		if err := m.can(domain.ActionReportBug, false); err != nil {
			return err
		}
		found, err := s.findRun(ctx, q, m.Project.ID, runCode)
		if err != nil {
			return err
		}
		row, err := q.LockTestRun(ctx, storedb.LockTestRunParams{ID: found.ID, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		caseRow, err := s.findCase(ctx, q, m.Project.ID, caseCode)
		if errors.Is(err, ErrNotFound) {
			return invalid("path.case", "unknown case")
		}
		if err != nil {
			return err
		}
		links, err := q.ListRunCases(ctx, row.ID)
		if err != nil {
			return err
		}
		var link storedb.TestRunCase
		foundLink := false
		for _, item := range links {
			if item.CaseID == caseRow.ID {
				link = item
				foundLink = true
			}
		}
		if !foundLink {
			return invalid("path.case", "that case is not in this run")
		}
		if v := domain.CanFileBug(link.Result, link.BugID != nil); v != nil {
			return v
		}
		steps, err := decodeSteps(link.StepsSnapshot)
		if err != nil {
			return err
		}
		if len(steps) == 0 {
			steps, err = decodeSteps(caseRow.Steps)
			if err != nil {
				return err
			}
		}
		bug, err := s.insertFailureBug(ctx, q, actor, m, row, caseRow, steps, link.Actual, rank)
		if err != nil {
			return err
		}
		if _, err := q.SetRunCaseBug(ctx, storedb.SetRunCaseBugParams{BugID: &bug.ID, ID: link.ID}); errors.Is(err, pgx.ErrNoRows) {
			return &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: "this result already filed a bug"}
		} else if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "test_run.bug_filed", ObjectType: "test_run", ObjectID: &row.ID,
			Label: bugLabel(row.Code, caseRow.Code), Detail: map[string]any{"bug": bug.Code, "case": caseRow.Code},
		}); err != nil {
			return err
		}
		out, err = s.presentRun(ctx, q, m, row, true)
		return err
	})
	return out, err
}

// CompleteRun marks the run finished once every case has a result.
func (s *Service) CompleteRun(ctx context.Context, actor Actor, project, code string) (TestRun, error) {
	var out TestRun
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionWorkTask, false); err != nil {
			return err
		}
		found, err := s.findRun(ctx, q, m.Project.ID, code)
		if err != nil {
			return err
		}
		row, err := q.LockTestRun(ctx, storedb.LockTestRunParams{ID: found.ID, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		links, err := q.ListRunCases(ctx, row.ID)
		if err != nil {
			return err
		}
		counts := countLinks(links)
		if v := domain.CanCompleteRun(domain.RunStatus(row.Status), counts.total, counts.pending); v != nil {
			return v
		}
		updated, err := q.UpdateTestRun(ctx, storedb.UpdateTestRunParams{
			Name: row.Name, OwnerID: row.OwnerID, StartsOn: row.StartsOn, EndsOn: row.EndsOn,
			Status: string(domain.RunCompleted), ID: row.ID, ProjectID: m.Project.ID,
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "test_run.completed", ObjectType: "test_run", ObjectID: &row.ID,
			Label: bugLabel(row.Code, row.Name),
		}); err != nil {
			return err
		}
		out, err = s.presentRun(ctx, q, m, updated, true)
		return err
	})
	return out, err
}

func (s *Service) insertFailureBug(ctx context.Context, q *storedb.Queries, actor Actor, m membership, run storedb.TestRun, item storedb.TestCase, steps []CaseStep, actual string, severity int32) (storedb.Bug, error) {
	if err := m.can(domain.ActionReportBug, false); err != nil {
		return storedb.Bug{}, err
	}
	text := domain.FailureText(item.Precondition, domainSteps(steps), actual)
	if utf8.RuneCountInString(text) > 20000 {
		text = string([]rune(text)[:20000])
	}
	number, err := q.NextBugNumber(ctx, m.Project.ID)
	if err != nil {
		return storedb.Bug{}, err
	}
	kind, userID, agentID := actorCols(actor)
	if kind == nil {
		return storedb.Bug{}, invalid("body.items", "a person or an AI has to report the bug")
	}
	priority := item.Priority
	if priority < 1 || priority > 4 {
		priority = 3
	}
	versionID := run.VersionID
	row, err := q.InsertBug(ctx, storedb.InsertBugParams{
		ProjectID: m.Project.ID, Number: number, Code: bugCode(number),
		Title: item.Title, Steps: text, Severity: severity, Priority: priority, Kind: "code",
		FoundVersionID: &versionID, RequirementID: item.RequirementID,
		ReporterKind: *kind, ReporterUserID: userID, ReporterAgentID: agentID,
	})
	if err != nil {
		return storedb.Bug{}, MapDBError(err, map[string]string{"bug_code_unique": "body.items", "bug_number_unique": "body.items"})
	}
	caseID := item.ID
	if err := q.AttachBugSource(ctx, storedb.AttachBugSourceParams{SourceCaseID: &caseID, ID: row.ID, ProjectID: m.Project.ID}); err != nil {
		return storedb.Bug{}, err
	}
	row.SourceCaseID = &caseID
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &m.Project.ID, Action: "bug.reported", ObjectType: "bug", ObjectID: &row.ID,
		Label: bugLabel(row.Code, row.Title),
	}); err != nil {
		return storedb.Bug{}, err
	}
	return row, nil
}

func (s *Service) lockWritableRun(ctx context.Context, q *storedb.Queries, actor Actor, project, code string) (membership, storedb.TestRun, error) {
	m, err := s.enter(ctx, q, actor, project)
	if err != nil {
		return membership{}, storedb.TestRun{}, err
	}
	if err := m.can(domain.ActionWorkTask, false); err != nil {
		return membership{}, storedb.TestRun{}, err
	}
	found, err := s.findRun(ctx, q, m.Project.ID, code)
	if err != nil {
		return membership{}, storedb.TestRun{}, err
	}
	row, err := q.LockTestRun(ctx, storedb.LockTestRunParams{ID: found.ID, ProjectID: m.Project.ID})
	if err != nil {
		return membership{}, storedb.TestRun{}, err
	}
	if row.Status == string(domain.RunCompleted) {
		return membership{}, storedb.TestRun{}, &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: "a completed run is frozen"}
	}
	return m, row, nil
}

func requirementCodes(in AddCasesInput) []string {
	codes := make([]string, 0, 1+len(in.Requirements))
	if code := trim(in.Requirement); code != "" {
		codes = append(codes, code)
	}
	for _, code := range in.Requirements {
		code = trim(code)
		if code == "" {
			continue
		}
		seen := false
		for _, have := range codes {
			if strings.EqualFold(have, code) {
				seen = true
			}
		}
		if !seen {
			codes = append(codes, code)
		}
	}
	return codes
}

func (s *Service) casesToAdd(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, in AddCasesInput) ([]storedb.TestCase, error) {
	codes := requirementCodes(in)
	if len(codes) == 0 && len(in.Cases) == 0 {
		return nil, invalid("body.cases", "name a case or a requirement")
	}
	picked := make([]storedb.TestCase, 0)
	for _, code := range in.Cases {
		if trim(code) == "" {
			return nil, invalid("body.cases", "name a case")
		}
		row, err := s.findCase(ctx, q, projectID, code)
		if errors.Is(err, ErrNotFound) {
			return nil, invalid("body.cases", "unknown case")
		}
		if err != nil {
			return nil, err
		}
		if v := domain.CanAddCase(domain.RunNotStarted, domain.CaseStatus(row.Status)); v != nil {
			return nil, v
		}
		picked = append(picked, row)
	}
	if len(codes) == 0 {
		return picked, nil
	}
	rows, err := q.ListProjectCases(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, code := range codes {
		req, err := s.requireRequirement(ctx, q, projectID, code)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.RequirementID == nil || *row.RequirementID != req.ID || row.Status != string(domain.CaseActive) {
				continue
			}
			picked = append(picked, row)
		}
	}
	return picked, nil
}

func (s *Service) openRunVersion(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, code string) (storedb.Version, error) {
	code = trim(code)
	if code == "" {
		return storedb.Version{}, invalid("body.version", "choose a version")
	}
	row, err := q.GetVersionByCode(ctx, storedb.GetVersionByCodeParams{ProjectID: projectID, Code: code})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Version{}, invalid("body.version", "unknown version")
	}
	if err != nil {
		return storedb.Version{}, err
	}
	if err := s.ensureVersionOpen(ctx, q, projectID, row.ID); err != nil {
		return storedb.Version{}, err
	}
	return row, nil
}

func (s *Service) runOwner(ctx context.Context, q *storedb.Queries, m membership, actor Actor, raw string) (uuid.UUID, error) {
	id := actor.UserID
	if trim(raw) != "" || actor.Kind != KindHuman {
		parsed, err := uuid.Parse(trim(raw))
		if err != nil {
			return uuid.Nil, invalid("body.ownerId", "name a person")
		}
		id = parsed
	}
	members, err := q.ListProjectMembers(ctx, m.Project.ID)
	if err != nil {
		return uuid.Nil, err
	}
	for _, row := range members {
		if row.UserID != nil && *row.UserID == id && row.Kind == string(KindHuman) && memberActive(row) {
			return id, nil
		}
	}
	return uuid.Nil, invalid("body.ownerId", "choose an active person on this project")
}

func (s *Service) optionalSpan(start, end string) (*time.Time, *time.Time, error) {
	var starts, ends *time.Time
	if trim(start) != "" {
		day, err := s.parseDate(start)
		if err != nil {
			return nil, nil, invalid("body.startsOn", "use YYYY-MM-DD")
		}
		starts = &day
	}
	if trim(end) != "" {
		day, err := s.parseDate(end)
		if err != nil {
			return nil, nil, invalid("body.endsOn", "use YYYY-MM-DD")
		}
		ends = &day
	}
	if starts != nil && ends != nil && ends.Before(*starts) {
		return nil, nil, invalid("body.endsOn", "the end is before the start")
	}
	return starts, ends, nil
}

func (s *Service) findRun(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, code string) (storedb.TestRun, error) {
	code = strings.ToUpper(trim(code))
	if code == "" {
		return storedb.TestRun{}, ErrNotFound
	}
	row, err := q.GetTestRunByCode(ctx, storedb.GetTestRunByCodeParams{ProjectID: projectID, Code: code})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.TestRun{}, ErrNotFound
	}
	return row, err
}

func (s *Service) presentRun(ctx context.Context, q *storedb.Queries, m membership, row storedb.TestRun, full bool) (TestRun, error) {
	g, err := s.loadRetestGraph(ctx, q, m.Project.ID)
	if err != nil {
		return TestRun{}, err
	}
	return presentRunView(m, row, g, full)
}

func presentRunView(m membership, row storedb.TestRun, g testGraph, full bool) (TestRun, error) {
	links := g.linksByRun[row.ID]
	counts := countLinks(links)
	version := ""
	if item, ok := g.verByID[row.VersionID]; ok {
		version = item.Code
	}
	view := TestRun{
		ID: row.ID, Code: row.Code, Name: row.Name, Version: version,
		OwnerID: row.OwnerID.String(), OwnerName: g.users[row.OwnerID],
		StartsOn: formatDate(row.StartsOn), EndsOn: formatDate(row.EndsOn), Status: row.Status,
		Total: counts.total, Executed: counts.executed, Passed: counts.passed, Failed: counts.failed,
		Blocked: counts.blocked, Skipped: counts.skipped, Pending: counts.pending,
		PassRate:       domain.PassRate(counts.passed, counts.failed),
		AllowedActions: runActions(m, domain.RunStatus(row.Status), counts.total, counts.pending),
		Cases:          []RunCase{}, UpdatedAt: row.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
	if !full {
		return view, nil
	}
	cases := make([]RunCase, 0, len(links))
	for _, link := range links {
		item, ok := g.caseByID[link.CaseID]
		if !ok {
			continue
		}
		raw := item.Steps
		if link.Result != string(domain.ResultPending) && len(link.StepsSnapshot) > 0 {
			raw = link.StepsSnapshot
		}
		steps, err := decodeSteps(raw)
		if err != nil {
			return TestRun{}, err
		}
		bug := ""
		if link.BugID != nil {
			if filed, ok := g.bugByID[*link.BugID]; ok {
				bug = filed.Code
			}
		}
		kind, name, owner, at := "", "", "", ""
		if link.Result != string(domain.ResultPending) && link.ExecutedAt != nil {
			if link.ExecutorKind != nil {
				kind = *link.ExecutorKind
			}
			if link.ExecutorUserID != nil {
				name = g.users[*link.ExecutorUserID]
			} else if link.ExecutorAgentID != nil {
				name = g.agents[*link.ExecutorAgentID]
				owner = g.owners[*link.ExecutorAgentID]
			}
			at = stamp(link.ExecutedAt)
		}
		cases = append(cases, RunCase{
			Retest: g.caseRetest(item, &row.ID), Case: item.Code, Title: item.Title, Requirement: g.requirementCode(item.RequirementID),
			Result: link.Result, Actual: link.Actual, Precondition: item.Precondition, Steps: steps, Bug: bug,
			ExecutorKind: kind, ExecutorName: name, ExecutorOwner: owner, ExecutedAt: at,
			AllowedActions: runCaseActions(m, domain.RunStatus(row.Status), link.Result, link.BugID != nil),
		})
	}
	slices.SortStableFunc(cases, func(a, b RunCase) int {
		if left, right := caseNumber(a.Case), caseNumber(b.Case); left != right {
			return left - right
		}
		return strings.Compare(a.Case, b.Case)
	})
	view.Cases = cases
	return view, nil
}

func caseNumber(code string) int {
	n := 0
	seen := false
	for _, r := range code {
		if r < '0' || r > '9' {
			continue
		}
		seen = true
		n = n*10 + int(r-'0')
	}
	if !seen {
		return 0
	}
	return n
}

func testingFacts(g testGraph, versionID uuid.UUID, items []ReviewItem) []TestingFact {
	facts := make([]TestingFact, 0, len(items))
	for _, item := range items {
		fact := TestingFact{Requirement: item.Requirement, Name: item.Name}
		var reqID uuid.UUID
		found := false
		for _, req := range g.requirements {
			if strings.EqualFold(req.Code, item.Requirement) {
				reqID = req.ID
				found = true
			}
		}
		if !found {
			facts = append(facts, fact)
			continue
		}
		fact.OpenBugs = openBugCount(g, reqID)
		ids := map[uuid.UUID]bool{}
		for _, row := range g.cases {
			if row.Status != string(domain.CaseActive) || row.RequirementID == nil || *row.RequirementID != reqID {
				continue
			}
			fact.CaseCount++
			ids[row.ID] = true
		}
		run, ok := latestRequirementRun(g, versionID, ids)
		if ok {
			fact.Run = run.Code
			for _, link := range g.linksByRun[run.ID] {
				if !ids[link.CaseID] {
					continue
				}
				switch domain.RunResult(link.Result) {
				case domain.ResultPass:
					fact.Passed++
				case domain.ResultFail:
					fact.Failed++
				case domain.ResultBlocked:
					fact.Blocked++
				case domain.ResultSkipped:
					fact.Skipped++
				default:
					fact.Pending++
				}
			}
			fact.Executed = fact.Passed + fact.Failed + fact.Blocked + fact.Skipped
			fact.PassRate = domain.PassRate(fact.Passed, fact.Failed)
		}
		facts = append(facts, fact)
	}
	return facts
}

func latestRequirementRun(g testGraph, versionID uuid.UUID, ids map[uuid.UUID]bool) (storedb.TestRun, bool) {
	var best storedb.TestRun
	found := false
	for _, run := range g.runs {
		if run.VersionID != versionID {
			continue
		}
		hit := false
		for _, link := range g.linksByRun[run.ID] {
			if ids[link.CaseID] {
				hit = true
			}
		}
		if !hit {
			continue
		}
		if !found || run.Number > best.Number {
			best = run
			found = true
		}
	}
	return best, found
}

func countLinks(links []storedb.TestRunCase) runCounts {
	var counts runCounts
	counts.total = len(links)
	for _, link := range links {
		switch domain.RunResult(link.Result) {
		case domain.ResultPass:
			counts.passed++
		case domain.ResultFail:
			counts.failed++
		case domain.ResultBlocked:
			counts.blocked++
		case domain.ResultSkipped:
			counts.skipped++
		default:
			counts.pending++
		}
	}
	counts.executed = counts.total - counts.pending
	return counts
}

func requireSeverity(n int) (int32, error) {
	if n < 1 || n > 4 {
		return 0, invalid("body.severity", "must be from 1 to 4")
	}
	return int32(n), nil
}

func runActions(m membership, status domain.RunStatus, total, pending int) []string {
	if m.can(domain.ActionWorkTask, false) != nil {
		return []string{}
	}
	if status == domain.RunCompleted {
		return []string{}
	}
	out := []string{"edit", "add", "record"}
	if domain.CanCompleteRun(status, total, pending) == nil {
		out = append(out, "complete")
	}
	return m.shown(out)
}

func runCaseActions(m membership, status domain.RunStatus, result string, filed bool) []string {
	if m.can(domain.ActionWorkTask, false) != nil {
		return []string{}
	}
	out := []string{}
	if status != domain.RunCompleted {
		out = append(out, "record")
	}
	if m.can(domain.ActionReportBug, false) == nil && domain.CanFileBug(result, filed) == nil {
		out = append(out, "file_bug")
	}
	return m.shown(out)
}

func cleanRunQuery(filter RunFilter) (struct {
	search, version, status, sort, order string
	limit, offset                        int
}, error) {
	limit, offset, err := page(filter.Limit, filter.Offset)
	query := struct {
		search, version, status, sort, order string
		limit, offset                        int
	}{
		search: strings.ToLower(trim(filter.Search)), version: trim(filter.Version), status: trim(filter.Status),
		sort: trim(filter.Sort), order: trim(filter.Order), limit: int(limit), offset: int(offset),
	}
	if err != nil {
		return query, err
	}
	switch query.status {
	case "", string(domain.RunNotStarted), string(domain.RunInProgress), string(domain.RunCompleted):
	default:
		return query, invalid("query.status", "status is not_started, in_progress or completed")
	}
	switch query.sort {
	case "", "number", "name", "updated":
	default:
		return query, invalid("query.sort", "sort by number, name or updated")
	}
	if query.sort != "" && query.order == "" {
		query.order = "desc"
	}
	switch query.order {
	case "", "asc", "desc":
	default:
		return query, invalid("query.order", "order is asc or desc")
	}
	return query, nil
}

// sortRuns orders a page of runs. An empty sort key keeps the stored order.
func sortRuns(items []storedb.TestRun, sortKey, order string) {
	if sortKey == "" {
		return
	}
	slices.SortStableFunc(items, func(a, b storedb.TestRun) int {
		var cmp int
		switch sortKey {
		case "name":
			cmp = strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		case "updated":
			cmp = a.UpdatedAt.Compare(b.UpdatedAt)
		default:
			cmp = cmp32(a.Number, b.Number)
		}
		if cmp == 0 {
			cmp = cmp32(a.Number, b.Number)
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

func cleanRunName(value string) (string, error) {
	value = trim(value)
	if value == "" || utf8.RuneCountInString(value) > 200 || strings.ContainsRune(value, 0) {
		return "", invalid("body.name", "enter a name of at most 200 characters")
	}
	return value, nil
}

func runCode(n int32) string { return "TR-" + strconv.FormatInt(int64(n), 10) }
