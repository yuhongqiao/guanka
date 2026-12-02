package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// TestGap is a testing-gate reminder for one requirement. It does not block
// the request. Kind is none or not_run. Message is the Chinese sentence the
// MCP result shows; the web formats its own sentence from kind and count.
type TestGap struct {
	Requirement string `json:"requirement"`
	Kind        string `json:"kind"`
	Count       int    `json:"count,omitempty"`
	Message     string `json:"message"`
}

// TestGapList is the preview the request dialog loads before it submits.
type TestGapList struct {
	Items []TestGap `json:"items"`
}

// ListTestGaps reports coverage holes for the named requirements in a version.
// An empty version uses the default open version. Unknown requirements are
// not found. Every active case executed in this version yields an empty list.
func (s *Service) ListTestGaps(ctx context.Context, actor Actor, project, version string, requirements []string) (TestGapList, error) {
	if len(requirements) == 0 {
		return TestGapList{}, invalid("query.requirement", "name a requirement")
	}
	var out TestGapList
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		locked, err := s.resolveVersion(ctx, q, m.Project.ID, trim(version))
		if err != nil {
			return err
		}
		items := make([]ReviewItem, 0, len(requirements))
		for _, code := range requirements {
			req, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{
				ProjectID: m.Project.ID, Code: trim(code),
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			items = append(items, ReviewItem{Requirement: req.Code, Name: req.Name})
		}
		g, err := s.loadTestGraph(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		out.Items = testGaps(g, locked.ID, items)
		return nil
	})
	if err != nil {
		return TestGapList{}, err
	}
	if out.Items == nil {
		out.Items = []TestGap{}
	}
	return out, nil
}

func testGaps(g testGraph, versionID uuid.UUID, items []ReviewItem) []TestGap {
	gaps := make([]TestGap, 0)
	for _, item := range items {
		reqID, found := requirementID(g, item.Requirement)
		active, notRun := 0, 0
		if found {
			for _, row := range g.cases {
				if row.Status != string(domain.CaseActive) || row.RequirementID == nil || *row.RequirementID != reqID {
					continue
				}
				active++
				if !caseExecutedInVersion(g, versionID, row.ID) {
					notRun++
				}
			}
		}
		kind, count := domain.TestCoverageGap(active, notRun)
		if kind == "" {
			continue
		}
		gaps = append(gaps, TestGap{
			Requirement: item.Requirement, Kind: kind, Count: count,
			Message: gapMessage(item.Requirement, kind, count),
		})
	}
	return gaps
}

func caseExecutedInVersion(g testGraph, versionID, caseID uuid.UUID) bool {
	for _, run := range g.runs {
		if run.VersionID != versionID {
			continue
		}
		for _, link := range g.linksByRun[run.ID] {
			if link.CaseID != caseID {
				continue
			}
			switch domain.RunResult(link.Result) {
			case domain.ResultPass, domain.ResultFail, domain.ResultBlocked, domain.ResultSkipped:
				return true
			}
		}
	}
	return false
}

func gapMessage(code, kind string, count int) string {
	switch kind {
	case domain.CoverageNone:
		return code + " 没有用例"
	case domain.CoverageNotRun:
		return fmt.Sprintf("%s 有 %d 条用例还没执行", code, count)
	default:
		return ""
	}
}

func requirementID(g testGraph, code string) (uuid.UUID, bool) {
	for _, req := range g.requirements {
		if strings.EqualFold(req.Code, code) {
			return req.ID, true
		}
	}
	return uuid.Nil, false
}

// recordTestFacts stores the live testing numbers when a testing or release
// review is approved. Other phases store nothing. The run code is kept so the
// page can still point at the run; "now" is compared on the nine counts only.
func (s *Service) recordTestFacts(ctx context.Context, q *storedb.Queries, projectID, versionID, reviewID uuid.UUID, phase string) error {
	if phase != string(domain.PhaseTesting) && phase != string(domain.PhaseRelease) {
		return nil
	}
	rows, err := q.ListReviewItems(ctx, reviewID)
	if err != nil {
		return err
	}
	items := make([]ReviewItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, ReviewItem{Requirement: row.Code, Name: row.Name})
	}
	g, err := s.loadTestGraph(ctx, q, projectID)
	if err != nil {
		return err
	}
	for _, fact := range testingFacts(g, versionID, items) {
		reqID, found := requirementID(g, fact.Requirement)
		if !found {
			continue
		}
		if err := q.InsertReviewTestFact(ctx, storedb.InsertReviewTestFactParams{
			ReviewID: reviewID, RequirementID: reqID, RunCode: fact.Run,
			CaseCount: int32(fact.CaseCount), Executed: int32(fact.Executed),
			Passed: int32(fact.Passed), Failed: int32(fact.Failed),
			Blocked: int32(fact.Blocked), Skipped: int32(fact.Skipped),
			Pending: int32(fact.Pending), PassRate: int32(fact.PassRate),
			OpenBugs: int32(fact.OpenBugs),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) approvedTesting(ctx context.Context, q *storedb.Queries, reviewID uuid.UUID) ([]TestingFact, error) {
	rows, err := q.ListReviewTestFacts(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	out := make([]TestingFact, 0, len(rows))
	for _, row := range rows {
		out = append(out, TestingFact{
			Requirement: row.RequirementCode, Name: row.RequirementName, Run: row.RunCode,
			CaseCount: int(row.CaseCount), Executed: int(row.Executed),
			Passed: int(row.Passed), Failed: int(row.Failed), Blocked: int(row.Blocked),
			Skipped: int(row.Skipped), Pending: int(row.Pending),
			PassRate: int(row.PassRate), OpenBugs: int(row.OpenBugs),
		})
	}
	return out, nil
}

func sameTesting(a, b TestingFact) bool {
	return a.CaseCount == b.CaseCount && a.Executed == b.Executed && a.Passed == b.Passed &&
		a.Failed == b.Failed && a.Blocked == b.Blocked && a.Skipped == b.Skipped &&
		a.Pending == b.Pending && a.PassRate == b.PassRate && a.OpenBugs == b.OpenBugs
}

func testingChanged(approved, live []TestingFact) bool {
	if len(approved) == 0 {
		return false
	}
	if len(approved) != len(live) {
		return true
	}
	by := map[string]TestingFact{}
	for _, fact := range live {
		by[fact.Requirement] = fact
	}
	for _, fact := range approved {
		now, ok := by[fact.Requirement]
		if !ok || !sameTesting(fact, now) {
			return true
		}
	}
	return false
}
