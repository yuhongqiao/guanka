package app

import (
	"context"

	"github.com/google/uuid"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

type BugEnvironment struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Purpose    string    `json:"purpose"`
	DeployedAt string    `json:"deployedAt"`
}

func attachBugReleases(ctx context.Context, q *storedb.Queries, ids []uuid.UUID, bugs []Bug) error {
	rows, err := q.BugReleaseEnvironments(ctx, ids)
	if err != nil {
		return err
	}
	byID := make(map[uuid.UUID][]BugEnvironment)
	for _, r := range rows {
		byID[r.BugID] = append(byID[r.BugID], BugEnvironment{ID: r.ID, Name: r.Name, Purpose: r.Purpose, DeployedAt: stamp(&r.DeployedAt)})
	}
	for i := range bugs {
		b := &bugs[i]
		b.ReleaseEnvironments = byID[b.ID]
		switch {
		case len(b.ReleaseEnvironments) > 0:
			b.ReleaseStatus = "published"
		case b.Resolution != "" && b.Resolution != "fixed":
			b.ReleaseStatus = "unnecessary"
		default:
			b.ReleaseStatus = "unpublished"
		}
	}
	return nil
}

func (s *Service) linkDeploymentBugs(ctx context.Context, q *storedb.Queries, actor Actor, m membership, release storedb.Deployment, changes []BugChange) ([]string, error) {
	items, err := cleanChanges(changes)
	if err != nil {
		return nil, err
	}
	codes := make([]string, len(items))
	versions := make(map[string]int, len(items))
	for i, item := range items {
		codes[i] = item.Code
		versions[item.Code] = item.RowVersion
	}
	rows, err := q.LockBugBatch(ctx, storedb.LockBugBatchParams{ProjectID: m.Project.ID, Codes: codes})
	if err != nil {
		return nil, err
	}
	if len(rows) != len(items) {
		return nil, ErrNotFound
	}
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		if versions[row.Code] != int(row.Version) {
			return nil, ErrConflict
		}
		if v := domain.CanReleaseBug(m.Role, m.Agent, domain.BugStatus(row.Status), row.Resolution); v != nil {
			return nil, v
		}
		ids[i] = row.ID
	}
	live, err := q.BugReleaseEnvironments(ctx, ids)
	if err != nil {
		return nil, err
	}
	if release.Result == string(domain.ResultRolledBack) {
		eligible := 0
		for _, r := range live {
			if r.ID == release.EnvironmentID && !r.DeployedAt.After(release.DeployedAt) {
				eligible++
			}
		}
		if eligible != len(ids) {
			return nil, invalid("body.bugs", "roll back only fixes already released to this environment at the specified time")
		}
	}
	if err := q.LinkDeploymentBugs(ctx, storedb.LinkDeploymentBugsParams{ProjectID: m.Project.ID, DeploymentID: release.ID, Ids: ids}); err != nil {
		return nil, err
	}
	// Compare effective releases, not the submitted result. A second environment,
	// backdated record or partial rollback must not create another handoff.
	after, err := q.BugReleaseEnvironments(ctx, ids)
	if err != nil {
		return nil, err
	}
	beforeReady, nowReady := verifiableFixes(live), verifiableFixes(after)
	for _, row := range rows {
		// Every linked deployment changes the row version, even when QA keeps the fix.
		if row.Status == "resolved" {
			s.refreshDesk(q, row.AssigneeUserID, row.ResolvedBy)
		}
		if row.Status == "resolved" && beforeReady[row.ID] != nowReady[row.ID] {
			event := "bug.verifiable"
			if !nowReady[row.ID] {
				event = "bug.unpublished"
				row.AssigneeUserID, row.AssigneeAgentID = row.ResolvedBy, row.ResolverAgentID
			}
			if err := s.notifyBug(ctx, q, actor, row, event); err != nil {
				return nil, err
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{ProjectID: &m.Project.ID, Action: "bug.deployment", ObjectType: "bug", ObjectID: &row.ID, Label: bugLabel(row.Code, row.Title), Detail: map[string]any{"deploymentId": release.ID, "environmentId": release.EnvironmentID, "result": release.Result}}); err != nil {
			return nil, err
		}
	}
	return codes, nil
}

func verifiableFixes(rows []storedb.BugReleaseEnvironmentsRow) map[uuid.UUID]bool {
	ready := make(map[uuid.UUID]bool)
	for _, r := range rows {
		if r.Purpose != string(domain.PurposeDevelopment) {
			ready[r.BugID] = true
		}
	}
	return ready
}
