package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// Retest records what invalidated a previous result without rewriting test history.
type Retest struct {
	Change     string   `json:"change,omitempty"`
	Regression []string `json:"regression,omitempty"`
	Waiting    []string `json:"waiting,omitempty"`
}

func (r *Retest) matches(filter string) bool {
	if filter == "" {
		return true
	}
	if r == nil {
		return false
	}
	switch filter {
	case "change":
		return r.Change != ""
	case "regression":
		return len(r.Regression) > 0
	case "waiting":
		return len(r.Waiting) > 0
	default:
		return r.Change != "" || len(r.Regression) > 0
	}
}

// Only case lists and the two detail views need reminders.
func (s *Service) loadRetestGraph(ctx context.Context, q *storedb.Queries, projectID uuid.UUID) (testGraph, error) {
	g, err := s.loadTestGraph(ctx, q, projectID)
	if err != nil || len(g.cases) == 0 {
		return g, err
	}
	changes, err := q.ListRequirementChanges(ctx, storedb.ListRequirementChangesParams{ProjectID: projectID})
	if err != nil {
		return g, err
	}
	g.indexRetests(changes)
	return g, nil
}

// A pass on a different version cannot verify the current requirement.
func (g testGraph) caseRetest(c storedb.TestCase, runID *uuid.UUID) *Retest {
	if runID != nil && c.RequirementID != nil {
		version := g.reqByID[*c.RequirementID].VersionID
		if version != nil && g.runByID[*runID].VersionID != *version {
			return nil
		}
	}
	return g.retests[c.ID]
}

func (g *testGraph) indexRetests(changes []storedb.ListRequirementChangesRow) {
	changed := make(map[uuid.UUID]storedb.ListRequirementChangesRow, len(changes))
	for _, c := range changes {
		changed[c.ID] = c
	}
	// Use the requirement as the functional scope. A filed failure also follows its source case.
	byReq := map[uuid.UUID][]*storedb.Bug{}
	byCase := map[uuid.UUID][]*storedb.Bug{}
	for i := range g.bugs {
		b := &g.bugs[i]
		if b.DeletedAt != nil || (b.Status != string(domain.BugActive) && b.Resolution != "fixed") {
			continue
		}
		if b.RequirementID != nil {
			byReq[*b.RequirementID] = append(byReq[*b.RequirementID], b)
		}
		if b.SourceCaseID != nil && (b.RequirementID == nil || !sameID(g.caseByID[*b.SourceCaseID].RequirementID, b.RequirementID)) {
			byCase[*b.SourceCaseID] = append(byCase[*b.SourceCaseID], b)
		}
	}
	g.retests = map[uuid.UUID]*Retest{}
	for _, c := range g.cases {
		if c.Status != string(domain.CaseActive) {
			continue
		}
		var req storedb.Requirement
		if c.RequirementID != nil {
			req = g.reqByID[*c.RequirementID]
		}
		var lastPass time.Time
		for _, l := range g.linksByCase[c.ID] {
			if req.VersionID != nil && g.runByID[l.RunID].VersionID != *req.VersionID {
				continue
			}
			if l.Result == string(domain.ResultPass) && l.ExecutedAt != nil && l.ExecutedAt.After(lastPass) {
				lastPass = *l.ExecutedAt
			}
		}
		var r Retest
		if change, ok := changed[req.ID]; ok && domain.NeedsRetest(c.CreatedAt, change.ChangedAt, lastPass) {
			r.Change = change.Code
		}
		for _, group := range [][]*storedb.Bug{byReq[req.ID], byCase[c.ID]} {
			for _, b := range group {
				if b.Status == string(domain.BugActive) {
					r.Waiting = append(r.Waiting, b.Code)
				} else if b.ResolvedAt != nil && domain.NeedsRetest(c.CreatedAt, *b.ResolvedAt, lastPass) {
					r.Regression = append(r.Regression, b.Code)
				}
			}
		}
		if r.matches("all") || len(r.Waiting) > 0 {
			g.retests[c.ID] = &r
		}
	}
}
