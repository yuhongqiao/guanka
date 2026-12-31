package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// CaseStep is one action and the result the tester expects.
type CaseStep struct {
	Action   string `json:"action"`
	Expected string `json:"expected"`
}

// CaseExecution is one case inside one run. Steps are the text stored at execution.
type CaseExecution struct {
	Run           string     `json:"run"`
	Result        string     `json:"result"`
	Actual        string     `json:"actual,omitempty"`
	ExecutorKind  string     `json:"executorKind,omitempty"`
	ExecutorName  string     `json:"executorName,omitempty"`
	ExecutorOwner string     `json:"executorOwner,omitempty"`
	ExecutedAt    string     `json:"executedAt,omitempty"`
	Steps         []CaseStep `json:"steps"`
	Bug           string     `json:"bug,omitempty"`
}

// TestCase is one case. Executions and Bugs are filled on the detail.
type TestCase struct {
	Retest         *Retest         `json:"retest,omitempty"`
	ID             uuid.UUID       `json:"id"`
	Code           string          `json:"code"`
	Title          string          `json:"title"`
	Requirement    string          `json:"requirement"`
	Kind           string          `json:"kind"`
	Priority       int             `json:"priority"`
	Precondition   string          `json:"precondition,omitempty"`
	Steps          []CaseStep      `json:"steps"`
	Status         string          `json:"status"`
	LatestResult   string          `json:"latestResult"`
	RunResult      string          `json:"runResult,omitempty"`
	RowVersion     int             `json:"rowVersion"`
	AllowedActions []string        `json:"allowedActions"`
	UpdatedAt      string          `json:"updatedAt"`
	Executions     []CaseExecution `json:"executions"`
	Bugs           []string        `json:"bugs"`
}

// CaseInput creates or replaces a case. Status is used only on update.
type CaseInput struct {
	Title        string
	Requirement  string
	Kind         string
	Priority     int
	Precondition string
	Steps        []CaseStep
	Status       string
	RowVersion   int
}

// CaseFilter selects cases. Priority, status, kind, sort, and order are empty or a known value.
// Run limits the list to that run and fills RunResult. Pending keeps only pending results.
type CaseFilter struct {
	Search      string
	Requirement string
	Kind        string
	Priority    string
	Status      string
	Sort        string
	Order       string
	Run         string
	Retest      string
	Pending     bool
	Limit       int
	Offset      int
}

// CoverageRow is one requirement and the latest result of its active cases.
type CoverageRow struct {
	Requirement string `json:"requirement"`
	Name        string `json:"name"`
	CaseCount   int    `json:"caseCount"`
	Passed      int    `json:"passed"`
	Failed      int    `json:"failed"`
	Blocked     int    `json:"blocked"`
	Skipped     int    `json:"skipped"`
	NotRun      int    `json:"notRun"`
}

type caseDraft struct {
	title         string
	kind          string
	precondition  string
	status        string
	priority      int32
	requirementID uuid.UUID
	steps         []byte
	parsed        []CaseStep
}

type caseQuery struct {
	search      string
	requirement string
	kind        string
	status      string
	sort        string
	order       string
	run         string
	priority    int
	retest      string
	pending     bool
	limit       int
	offset      int
}

type testGraph struct {
	retests      map[uuid.UUID]*Retest
	cases        []storedb.TestCase
	runs         []storedb.TestRun
	links        []storedb.TestRunCase
	bugs         []storedb.Bug
	requirements []storedb.Requirement
	users        map[uuid.UUID]string
	agents       map[uuid.UUID]string
	owners       map[uuid.UUID]string
	caseByID     map[uuid.UUID]storedb.TestCase
	runByID      map[uuid.UUID]storedb.TestRun
	bugByID      map[uuid.UUID]storedb.Bug
	reqByID      map[uuid.UUID]storedb.Requirement
	verByID      map[uuid.UUID]storedb.Version
	linksByCase  map[uuid.UUID][]storedb.TestRunCase
	linksByRun   map[uuid.UUID][]storedb.TestRunCase
}

// CreateCase stores a case and takes the next C-{n} inside the project.
func (s *Service) CreateCase(ctx context.Context, actor Actor, project string, in CaseInput) (TestCase, error) {
	var out TestCase
	err := s.tx(ctx, map[string]string{
		"test_case_code_unique":   "body.title",
		"test_case_number_unique": "body.title",
	}, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionWorkTask, false); err != nil {
			return err
		}
		draft, err := s.cleanCase(ctx, q, m.Project.ID, in, false)
		if err != nil {
			return err
		}
		number, err := q.NextCaseNumber(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		row, err := q.InsertTestCase(ctx, storedb.InsertTestCaseParams{
			ProjectID: m.Project.ID, Number: number, Code: caseCode(number),
			Title: draft.title, RequirementID: &draft.requirementID, Kind: draft.kind, Priority: draft.priority,
			Precondition: draft.precondition, Steps: draft.steps, Status: string(domain.CaseActive),
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "test_case.created", ObjectType: "test_case", ObjectID: &row.ID,
			Label: bugLabel(row.Code, row.Title),
		}); err != nil {
			return err
		}
		out, err = s.presentCase(ctx, q, m, row, true, nil)
		return err
	})
	return out, err
}

// UpdateCase replaces the editable fields when rowVersion still matches.
func (s *Service) UpdateCase(ctx context.Context, actor Actor, project, code string, in CaseInput) (TestCase, error) {
	var out TestCase
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionWorkTask, false); err != nil {
			return err
		}
		row, err := s.findCase(ctx, q, m.Project.ID, code)
		if err != nil {
			return err
		}
		if err := cleanRowVersion(in.RowVersion); err != nil {
			return err
		}
		if row.Version != int32(in.RowVersion) {
			return ErrConflict
		}
		draft, err := s.cleanCase(ctx, q, m.Project.ID, in, true)
		if err != nil {
			return err
		}
		if caseSame(row, draft) {
			out, err = s.presentCase(ctx, q, m, row, true, nil)
			return err
		}
		updated, err := q.UpdateTestCase(ctx, storedb.UpdateTestCaseParams{
			Title: draft.title, RequirementID: &draft.requirementID, Kind: draft.kind, Priority: draft.priority,
			Precondition: draft.precondition, Steps: draft.steps, Status: draft.status,
			ID: row.ID, ProjectID: m.Project.ID, Version: row.Version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return s.staleCase(ctx, q, m.Project.ID, row.ID)
		}
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "test_case.updated", ObjectType: "test_case", ObjectID: &row.ID,
			Label: bugLabel(row.Code, draft.title),
		}); err != nil {
			return err
		}
		out, err = s.presentCase(ctx, q, m, updated, true, nil)
		return err
	})
	return out, err
}

// GetCase returns one case, including executions and bugs filed from it.
func (s *Service) GetCase(ctx context.Context, actor Actor, project, code string) (TestCase, error) {
	var out TestCase
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, err := s.findCase(ctx, q, m.Project.ID, code)
		if err != nil {
			return err
		}
		out, err = s.presentCase(ctx, q, m, row, true, nil)
		return err
	})
	return out, err
}

// ListCases returns one page. Total counts every match, not just the page.
func (s *Service) ListCases(ctx context.Context, actor Actor, project string, filter CaseFilter) (Page[TestCase], error) {
	query, err := cleanCaseQuery(filter)
	if err != nil {
		return Page[TestCase]{}, err
	}
	var out Page[TestCase]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		var runID *uuid.UUID
		if query.run != "" {
			run, err := s.findRun(ctx, q, m.Project.ID, query.run)
			if errors.Is(err, ErrNotFound) {
				return invalid("query.run", "unknown run")
			}
			if err != nil {
				return err
			}
			runID = &run.ID
		}
		g, err := s.loadRetestGraph(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		matched := make([]storedb.TestCase, 0)
		for _, row := range g.cases {
			if caseVisible(row, g, query, runID) {
				matched = append(matched, row)
			}
		}
		slices.SortFunc(matched, func(a, b storedb.TestCase) int {
			return caseOrder(g, a, b, query.sort, query.order)
		})
		items := []TestCase{}
		if query.offset < len(matched) {
			end := query.offset + query.limit
			if end > len(matched) {
				end = len(matched)
			}
			for _, row := range matched[query.offset:end] {
				view, err := presentCaseView(m, row, g, false, runID)
				if err != nil {
					return err
				}
				items = append(items, view)
			}
		}
		out = Page[TestCase]{Items: items, Total: len(matched)}
		return nil
	})
	return out, err
}

// CaseCoverage returns one row per requirement. An unknown version is a query error.
// Only active cases count. A requirement with none still appears, with caseCount 0.
func (s *Service) CaseCoverage(ctx context.Context, actor Actor, project, version string) (Page[CoverageRow], error) {
	var out Page[CoverageRow]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		var versionID *uuid.UUID
		if code := trim(version); code != "" {
			row, err := q.GetVersionByCode(ctx, storedb.GetVersionByCodeParams{ProjectID: m.Project.ID, Code: code})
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
		reqs := append([]storedb.Requirement(nil), g.requirements...)
		slices.SortFunc(reqs, func(a, b storedb.Requirement) int {
			return int(a.Number - b.Number)
		})
		rows := make([]CoverageRow, 0)
		for _, req := range reqs {
			if req.DeletedAt != nil || req.ClosedAt != nil {
				continue
			}
			if versionID != nil && (req.VersionID == nil || *req.VersionID != *versionID) {
				continue
			}
			row := CoverageRow{Requirement: req.Code, Name: req.Name}
			for _, item := range g.cases {
				if item.Status != string(domain.CaseActive) || item.RequirementID == nil || *item.RequirementID != req.ID {
					continue
				}
				row.CaseCount++
				switch domain.RunResult(latestResult(g, item.ID)) {
				case domain.ResultPass:
					row.Passed++
				case domain.ResultFail:
					row.Failed++
				case domain.ResultBlocked:
					row.Blocked++
				case domain.ResultSkipped:
					row.Skipped++
				default:
					row.NotRun++
				}
			}
			rows = append(rows, row)
		}
		total := len(rows)
		if len(rows) > 200 {
			rows = rows[:200]
		}
		out = Page[CoverageRow]{Items: rows, Total: total}
		return nil
	})
	return out, err
}

func (s *Service) presentCase(ctx context.Context, q *storedb.Queries, m membership, row storedb.TestCase, full bool, runID *uuid.UUID) (TestCase, error) {
	g, err := s.loadRetestGraph(ctx, q, m.Project.ID)
	if err != nil {
		return TestCase{}, err
	}
	return presentCaseView(m, row, g, full, runID)
}

func presentCaseView(m membership, row storedb.TestCase, g testGraph, full bool, runID *uuid.UUID) (TestCase, error) {
	steps, err := decodeSteps(row.Steps)
	if err != nil {
		return TestCase{}, err
	}
	view := TestCase{
		ID: row.ID, Code: row.Code, Title: row.Title, Requirement: g.requirementCode(row.RequirementID),
		Kind: row.Kind, Priority: int(row.Priority), Precondition: row.Precondition, Steps: steps,
		Retest: g.caseRetest(row, runID), Status: row.Status, LatestResult: latestResult(g, row.ID), RowVersion: int(row.Version),
		AllowedActions: caseActions(m), UpdatedAt: row.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		Executions: []CaseExecution{}, Bugs: []string{},
	}
	if runID != nil {
		for _, link := range g.linksByRun[*runID] {
			if link.CaseID == row.ID {
				view.RunResult = link.Result
			}
		}
	}
	if !full {
		return view, nil
	}
	executions := make([]CaseExecution, 0)
	for _, link := range g.linksByCase[row.ID] {
		run, ok := g.runByID[link.RunID]
		if !ok {
			continue
		}
		raw := row.Steps
		if link.Result != string(domain.ResultPending) {
			raw = link.StepsSnapshot
		}
		shot, err := decodeSteps(raw)
		if err != nil {
			return TestCase{}, err
		}
		name := ""
		kind := ""
		owner := ""
		if link.ExecutorKind != nil {
			kind = *link.ExecutorKind
		}
		if link.ExecutorUserID != nil {
			name = g.users[*link.ExecutorUserID]
		} else if link.ExecutorAgentID != nil {
			name = g.agents[*link.ExecutorAgentID]
			owner = g.owners[*link.ExecutorAgentID]
		}
		bug := ""
		if link.BugID != nil {
			if item, ok := g.bugByID[*link.BugID]; ok {
				bug = item.Code
			}
		}
		executions = append(executions, CaseExecution{
			Run: run.Code, Result: link.Result, Actual: link.Actual, ExecutorKind: kind, ExecutorName: name,
			ExecutorOwner: owner, ExecutedAt: stamp(link.ExecutedAt), Steps: shot, Bug: bug,
		})
	}
	slices.SortFunc(executions, func(a, b CaseExecution) int {
		left, right := g.runNumber(a.Run), g.runNumber(b.Run)
		if left > right {
			return -1
		}
		if left < right {
			return 1
		}
		return 0
	})
	bugs := []string{}
	seen := map[uuid.UUID]bool{}
	for _, bug := range g.bugs {
		if bug.SourceCaseID != nil && *bug.SourceCaseID == row.ID && !seen[bug.ID] {
			seen[bug.ID] = true
			bugs = append(bugs, bug.Code)
		}
	}
	view.Executions = executions
	view.Bugs = bugs
	return view, nil
}

func (s *Service) loadTestGraph(ctx context.Context, q *storedb.Queries, projectID uuid.UUID) (testGraph, error) {
	var g testGraph
	var err error
	if g.cases, err = q.ListProjectCases(ctx, projectID); err != nil {
		return g, err
	}
	if g.runs, err = q.ListProjectRuns(ctx, projectID); err != nil {
		return g, err
	}
	if g.links, err = q.ListRunCasesByProject(ctx, projectID); err != nil {
		return g, err
	}
	if g.bugs, err = q.ListProjectBugs(ctx, projectID); err != nil {
		return g, err
	}
	if g.requirements, err = q.ListRequirementsByProject(ctx, projectID); err != nil {
		return g, err
	}
	versions, err := q.ListVersions(ctx, projectID)
	if err != nil {
		return g, err
	}
	members, err := q.ListProjectMembers(ctx, projectID)
	if err != nil {
		return g, err
	}
	g.users, g.agents = assigneeMaps(members)
	g.owners = map[uuid.UUID]string{}
	for _, member := range members {
		if member.AgentID != nil {
			g.owners[*member.AgentID] = member.OwnerName
		}
	}
	g.caseByID = map[uuid.UUID]storedb.TestCase{}
	g.runByID = map[uuid.UUID]storedb.TestRun{}
	g.bugByID = map[uuid.UUID]storedb.Bug{}
	g.reqByID = map[uuid.UUID]storedb.Requirement{}
	g.verByID = map[uuid.UUID]storedb.Version{}
	g.linksByCase = map[uuid.UUID][]storedb.TestRunCase{}
	g.linksByRun = map[uuid.UUID][]storedb.TestRunCase{}
	for _, row := range g.cases {
		g.caseByID[row.ID] = row
	}
	for _, row := range g.runs {
		g.runByID[row.ID] = row
	}
	for _, row := range g.bugs {
		g.bugByID[row.ID] = row
	}
	for _, row := range g.requirements {
		g.reqByID[row.ID] = row
	}
	for _, row := range versions {
		g.verByID[row.ID] = row
	}
	for _, link := range g.links {
		g.linksByCase[link.CaseID] = append(g.linksByCase[link.CaseID], link)
		g.linksByRun[link.RunID] = append(g.linksByRun[link.RunID], link)
	}
	return g, nil
}

func (g testGraph) requirementCode(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	if req, ok := g.reqByID[*id]; ok {
		return req.Code
	}
	return ""
}

func (g testGraph) runNumber(code string) int32 {
	for _, run := range g.runs {
		if run.Code == code {
			return run.Number
		}
	}
	return 0
}

func latestLink(g testGraph, caseID uuid.UUID) (storedb.TestRunCase, bool) {
	var best storedb.TestRunCase
	var bestNumber int32
	found := false
	for _, link := range g.linksByCase[caseID] {
		run, ok := g.runByID[link.RunID]
		if !ok {
			continue
		}
		if !found || run.Number > bestNumber {
			best = link
			bestNumber = run.Number
			found = true
		}
	}
	return best, found
}

func latestResult(g testGraph, caseID uuid.UUID) string {
	link, ok := latestLink(g, caseID)
	if !ok || link.Result == "" {
		return string(domain.ResultPending)
	}
	return link.Result
}

func caseActions(m membership) []string {
	if m.can(domain.ActionWorkTask, false) != nil {
		return []string{}
	}
	return m.shown([]string{"edit"})
}

func caseVisible(row storedb.TestCase, g testGraph, query caseQuery, runID *uuid.UUID) bool {
	if !g.caseRetest(row, runID).matches(query.retest) {
		return false
	}
	result := latestResult(g, row.ID)
	if runID != nil {
		found := false
		for _, link := range g.linksByRun[*runID] {
			if link.CaseID == row.ID {
				result = link.Result
				found = true
			}
		}
		if !found {
			return false
		}
	}
	if query.pending && result != string(domain.ResultPending) {
		return false
	}
	if query.status != "" && row.Status != query.status {
		return false
	}
	if query.kind != "" && row.Kind != query.kind {
		return false
	}
	if query.priority != 0 && int(row.Priority) != query.priority {
		return false
	}
	if query.requirement != "" && !strings.EqualFold(g.requirementCode(row.RequirementID), query.requirement) {
		return false
	}
	if query.search != "" && !strings.Contains(strings.ToLower(row.Code+" "+row.Title), query.search) {
		if row.RequirementID == nil {
			return false
		}
		req := g.reqByID[*row.RequirementID]
		return strings.Contains(strings.ToLower(req.Code+" "+req.Name), query.search)
	}
	return true
}

func caseOrder(g testGraph, a, b storedb.TestCase, sortKey, order string) int {
	if sortKey == "updated" {
		cmp := a.UpdatedAt.Compare(b.UpdatedAt)
		if order == "desc" {
			cmp = -cmp
		}
		if cmp != 0 {
			return cmp
		}
		// A shared timestamp keeps requirement number, then case number, ascending.
		return caseTie(g, a, b)
	}
	cmp := cmp32(a.Number, b.Number)
	if order == "desc" {
		return -cmp
	}
	return cmp
}

func caseTie(g testGraph, a, b storedb.TestCase) int {
	if cmp := cmp32(reqNumber(g, a.RequirementID), reqNumber(g, b.RequirementID)); cmp != 0 {
		return cmp
	}
	if cmp := cmp32(a.Number, b.Number); cmp != 0 {
		return cmp
	}
	return strings.Compare(a.ID.String(), b.ID.String())
}

func reqNumber(g testGraph, id *uuid.UUID) int32 {
	if id == nil {
		return 1<<31 - 1
	}
	if req, ok := g.reqByID[*id]; ok {
		return req.Number
	}
	return 1<<31 - 1
}

func cmp32(a, b int32) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func (s *Service) cleanCase(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, in CaseInput, update bool) (caseDraft, error) {
	title, err := cleanCaseTitle(in.Title)
	if err != nil {
		return caseDraft{}, err
	}
	req, err := s.requireRequirement(ctx, q, projectID, in.Requirement)
	if err != nil {
		return caseDraft{}, err
	}
	if err := s.requirementVersionOpen(ctx, q, projectID, req); err != nil {
		return caseDraft{}, err
	}
	kind, err := cleanCaseKind(in.Kind)
	if err != nil {
		return caseDraft{}, err
	}
	priority, err := cleanRank(in.Priority, "body.priority")
	if err != nil {
		return caseDraft{}, err
	}
	precondition, err := cleanPrecondition(in.Precondition)
	if err != nil {
		return caseDraft{}, err
	}
	steps, err := cleanSteps(in.Steps)
	if err != nil {
		return caseDraft{}, err
	}
	raw, err := json.Marshal(steps)
	if err != nil {
		return caseDraft{}, err
	}
	status := string(domain.CaseActive)
	if update {
		status, err = cleanCaseStatus(in.Status)
		if err != nil {
			return caseDraft{}, err
		}
	}
	return caseDraft{
		title: title, kind: kind, precondition: precondition, status: status,
		priority: priority, requirementID: req.ID, steps: raw, parsed: steps,
	}, nil
}

func caseSame(row storedb.TestCase, draft caseDraft) bool {
	req := draft.requirementID
	return row.Title == draft.title && sameID(row.RequirementID, &req) && row.Kind == draft.kind &&
		row.Priority == draft.priority && row.Precondition == draft.precondition && row.Status == draft.status &&
		stepsEqual(row.Steps, draft.parsed)
}

func stepsEqual(raw []byte, steps []CaseStep) bool {
	got, err := decodeSteps(raw)
	if err != nil || len(got) != len(steps) {
		return false
	}
	for i := range got {
		if got[i].Action != steps[i].Action || got[i].Expected != steps[i].Expected {
			return false
		}
	}
	return true
}

func decodeSteps(raw []byte) ([]CaseStep, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return []CaseStep{}, nil
	}
	var steps []CaseStep
	if err := json.Unmarshal(raw, &steps); err != nil {
		return nil, err
	}
	if steps == nil {
		return []CaseStep{}, nil
	}
	return steps, nil
}

func cleanCaseQuery(filter CaseFilter) (caseQuery, error) {
	limit, offset, err := page(filter.Limit, filter.Offset)
	if err != nil {
		return caseQuery{}, err
	}
	query := caseQuery{
		search: strings.ToLower(trim(filter.Search)), requirement: trim(filter.Requirement),
		kind: trim(filter.Kind), status: trim(filter.Status), sort: trim(filter.Sort), order: trim(filter.Order),
		retest: trim(filter.Retest), run: trim(filter.Run), pending: filter.Pending, limit: int(limit), offset: int(offset),
	}
	switch query.retest {
	case "", "all", "change", "regression", "waiting":
	default:
		return caseQuery{}, invalid("query.retest", "choose all, change, regression or waiting")
	}
	if query.sort == "" {
		query.sort = "number"
	}
	if query.sort != "number" && query.sort != "updated" {
		return caseQuery{}, invalid("query.sort", "sort by number or updated")
	}
	if query.order == "" {
		query.order = "desc"
	}
	if query.order != "asc" && query.order != "desc" {
		return caseQuery{}, invalid("query.order", "order is asc or desc")
	}
	if query.status != "" && query.status != string(domain.CaseActive) && query.status != string(domain.CaseObsolete) {
		return caseQuery{}, invalid("query.status", "status is active or obsolete")
	}
	if query.kind != "" {
		if _, err := cleanCaseKind(query.kind); err != nil {
			return caseQuery{}, invalid("query.kind", "unknown kind")
		}
	}
	if priority := trim(filter.Priority); priority != "" {
		n, err := strconv.Atoi(priority)
		if err != nil || n < 1 || n > 4 {
			return caseQuery{}, invalid("query.priority", "must be from 1 to 4")
		}
		query.priority = n
	}
	return query, nil
}

func cleanCaseTitle(value string) (string, error) {
	value = trim(value)
	if value == "" || utf8.RuneCountInString(value) > 200 || strings.ContainsRune(value, 0) {
		return "", invalid("body.title", "enter a title of at most 200 characters")
	}
	return value, nil
}

func cleanCaseKind(value string) (string, error) {
	value = trim(value)
	if value == "" {
		return "functional", nil
	}
	switch value {
	case "functional", "api", "performance", "security", "other":
		return value, nil
	default:
		return "", invalid("body.kind", "unknown kind")
	}
}

func cleanCaseStatus(value string) (string, error) {
	switch domain.CaseStatus(trim(value)) {
	case domain.CaseActive, domain.CaseObsolete:
		return trim(value), nil
	default:
		return "", invalid("body.status", "choose active or obsolete")
	}
}

func cleanPrecondition(value string) (string, error) {
	value = trim(value)
	if utf8.RuneCountInString(value) > 2000 || strings.ContainsRune(value, 0) {
		return "", invalid("body.precondition", "the precondition is too long")
	}
	return value, nil
}

func cleanSteps(steps []CaseStep) ([]CaseStep, error) {
	if len(steps) == 0 {
		return nil, invalid("body.steps", "add at least one step")
	}
	if len(steps) > 50 {
		return nil, invalid("body.steps", "a case has at most 50 steps")
	}
	out := make([]CaseStep, len(steps))
	for i, step := range steps {
		action := trim(step.Action)
		expected := trim(step.Expected)
		if action == "" || expected == "" || utf8.RuneCountInString(action) > 2000 || utf8.RuneCountInString(expected) > 2000 ||
			strings.ContainsRune(action, 0) || strings.ContainsRune(expected, 0) {
			return nil, invalid("body.steps", "each step needs an action and an expected result, at most 2000 characters")
		}
		out[i] = CaseStep{Action: action, Expected: expected}
	}
	return out, nil
}

func (s *Service) requireRequirement(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, code string) (storedb.Requirement, error) {
	code = trim(code)
	if code == "" {
		return storedb.Requirement{}, invalid("body.requirement", "choose a requirement")
	}
	row, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: projectID, Code: code})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Requirement{}, invalid("body.requirement", "unknown requirement")
	}
	return row, err
}

func (s *Service) requirementVersionOpen(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, req storedb.Requirement) error {
	if req.VersionID == nil {
		return nil
	}
	return s.ensureVersionOpen(ctx, q, projectID, *req.VersionID)
}

func (s *Service) ensureVersionOpen(ctx context.Context, q *storedb.Queries, projectID, versionID uuid.UUID) error {
	versions, err := q.ListVersions(ctx, projectID)
	if err != nil {
		return err
	}
	for _, version := range versions {
		if version.ID == versionID {
			if v := domain.ClosedVersion(version.Status == "closed"); v != nil {
				return v
			}
			return nil
		}
	}
	return ErrNotFound
}

func (s *Service) findCase(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, code string) (storedb.TestCase, error) {
	code = strings.ToUpper(trim(code))
	if code == "" {
		return storedb.TestCase{}, ErrNotFound
	}
	row, err := q.GetTestCaseByCode(ctx, storedb.GetTestCaseByCodeParams{ProjectID: projectID, Code: code})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.TestCase{}, ErrNotFound
	}
	return row, err
}

func (s *Service) staleCase(ctx context.Context, q *storedb.Queries, projectID, id uuid.UUID) error {
	_, err := q.GetTestCaseInProject(ctx, storedb.GetTestCaseInProjectParams{ID: id, ProjectID: projectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return ErrConflict
}

func caseCode(n int32) string { return "C-" + strconv.FormatInt(int64(n), 10) }

func domainSteps(steps []CaseStep) []domain.Step {
	out := make([]domain.Step, len(steps))
	for i, step := range steps {
		out[i] = domain.Step{Action: step.Action, Expected: step.Expected}
	}
	return out
}

func openBugCount(g testGraph, requirementID uuid.UUID) int {
	n := 0
	for _, bug := range g.bugs {
		if bug.Status == "closed" || bug.RequirementID == nil || *bug.RequirementID != requirementID {
			continue
		}
		n++
	}
	return n
}
