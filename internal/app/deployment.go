package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// Deployment is one recorded release.
type Deployment struct {
	Bugs          []string                `json:"bugs,omitempty"`
	ID            uuid.UUID               `json:"id"`
	EnvironmentID uuid.UUID               `json:"environmentId"`
	Environment   string                  `json:"environment"`
	Purpose       string                  `json:"purpose"`
	Version       string                  `json:"version,omitempty"`
	Commit        string                  `json:"commit"`
	Result        string                  `json:"result"`
	Note          string                  `json:"note,omitempty"`
	DeployedAt    string                  `json:"deployedAt"`
	ActorKind     string                  `json:"actorKind"`
	ActorName     string                  `json:"actorName,omitempty"`
	ActorOwner    string                  `json:"actorOwner,omitempty"`
	Requirements  []DeploymentRequirement `json:"requirements"`
}

// DeploymentRequirement is a requirement included in a release.
type DeploymentRequirement struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// RequirementDeployment is where a requirement is currently deployed.
type RequirementDeployment struct {
	Environment string `json:"environment"`
	DeployedAt  string `json:"deployedAt"`
	Commit      string `json:"commit,omitempty"`
}

// DeploymentInput records a release. A nil Requirements list without bugs uses the environment default:
// testing-passed requirements on production, development-passed requirements otherwise.
// An empty list records none. Version may be empty; a closed version is still accepted.
// DeployedAt is when the release happened. Empty means now. It cannot be later than now.
type DeploymentInput struct {
	Bugs          []BugChange
	EnvironmentID uuid.UUID
	Version       string
	Commit        string
	Result        string
	Note          string
	DeployedAt    string
	Requirements  []string
}

// DeploymentFilter selects releases. Version is a version code.
// Search matches the environment name, version, commit, or note.
// Sort is empty, time, or environment. An empty sort keeps the stored order, newest first.
type DeploymentFilter struct {
	EnvironmentID *uuid.UUID
	Version       string
	Purpose       string
	Search        string
	Sort          string
	Order         string
	Limit         int
	Offset        int
}

// ListDeployments returns releases, newest first.
func (s *Service) ListDeployments(ctx context.Context, actor Actor, project string, filter DeploymentFilter) (Page[Deployment], error) {
	limit, offset, err := page(filter.Limit, filter.Offset)
	if err != nil {
		return Page[Deployment]{}, err
	}
	sortKey, order, err := cleanDeploymentSort(filter.Sort, filter.Order)
	if err != nil {
		return Page[Deployment]{}, err
	}
	var purpose *string
	if trim(filter.Purpose) != "" {
		if !domain.EnvironmentPurpose(trim(filter.Purpose)).Valid() {
			return Page[Deployment]{}, invalid("query.purpose", "choose a purpose")
		}
		value := trim(filter.Purpose)
		purpose = &value
	}
	var out Page[Deployment]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		versionID, err := s.versionID(ctx, q, m.Project.ID, filter.Version, "query.version")
		if err != nil {
			return err
		}
		rows, err := q.ListDeployments(ctx, storedb.ListDeploymentsParams{
			ProjectID: m.Project.ID, EnvironmentID: filter.EnvironmentID, VersionID: versionID, Purpose: purpose, IncludeBugOnly: true,
		})
		if err != nil {
			return err
		}
		rows = filterDeployments(rows, filter.Search)
		sortDeployments(rows, sortKey, order)
		out.Total = len(rows)
		start := int(offset)
		if start > len(rows) {
			start = len(rows)
		}
		end := start + int(limit)
		if end > len(rows) {
			end = len(rows)
		}
		items := s.deploymentsFrom(rows[start:end])
		if err := s.attachDeploymentRequirements(ctx, q, items); err != nil {
			return err
		}
		out.Items = items
		return nil
	})
	if out.Items == nil {
		out.Items = []Deployment{}
	}
	return out, err
}

// RecordDeployment writes a release. Bug-only records do not change the live build.
func (s *Service) RecordDeployment(ctx context.Context, actor Actor, project string, in DeploymentInput) (Deployment, error) {
	commit := trim(in.Commit)
	note := trim(in.Note)
	result := trim(in.Result)
	bugOnly := len(in.Bugs) > 0 && len(in.Requirements) == 0
	if bugOnly {
		// Recording a fix must not pull in every eligible requirement or replace the live build.
		in.Requirements = []string{}
	}
	if err := boundText(commit, "body.commit", 200, !bugOnly); err != nil {
		return Deployment{}, err
	}
	if err := boundText(note, "body.note", 2000, false); err != nil {
		return Deployment{}, err
	}
	if !domain.DeploymentResult(result).Valid() {
		return Deployment{}, invalid("body.result", "choose a result")
	}
	if in.EnvironmentID == uuid.Nil {
		return Deployment{}, invalid("body.environmentId", "choose an environment")
	}
	var when time.Time
	var out Deployment
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionWorkTask, false); err != nil {
			return err
		}
		if v := domain.CanRecordDeployment(m.Role, m.Agent); v != nil {
			return v
		}
		when, err = s.deploymentWhen(in.DeployedAt)
		if err != nil {
			return err
		}
		env, err := q.LockEnvironment(ctx, storedb.LockEnvironmentParams{ID: in.EnvironmentID, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("body.environmentId", "unknown environment")
		}
		if err != nil {
			return err
		}
		versionID, err := s.versionID(ctx, q, m.Project.ID, in.Version, "body.version")
		if err != nil {
			return err
		}
		reqs, err := s.deploymentRequirements(ctx, q, m.Project.ID, versionID, env.Purpose, in.Requirements)
		if err != nil {
			return err
		}
		userID, agentID, err := actorIDs(actor)
		if err != nil {
			return err
		}
		row, err := q.InsertDeployment(ctx, storedb.InsertDeploymentParams{
			BugOnly:   bugOnly,
			ProjectID: m.Project.ID, EnvironmentID: env.ID, VersionID: versionID, CommitRef: commit, DeployedAt: when,
			ActorKind: string(actor.Kind), ActorUserID: userID, ActorAgentID: agentID, Result: result, Note: note,
		})
		if err != nil {
			return err
		}
		for _, req := range reqs {
			if err := q.InsertDeploymentRequirement(ctx, storedb.InsertDeploymentRequirementParams{
				DeploymentID: row.ID, RequirementID: req.ID, ProjectID: m.Project.ID,
			}); err != nil {
				return err
			}
		}
		var bugs []string
		if len(in.Bugs) > 0 {
			bugs, err = s.linkDeploymentBugs(ctx, q, actor, m, row, in.Bugs)
			if err != nil {
				return err
			}
		}
		if !bugOnly {
			switch domain.LiveAfterDeployment(env.DeployedCommit, commit, domain.DeploymentResult(result)) {
			case domain.LiveReplace:
				err = q.SetEnvironmentDeployment(ctx, storedb.SetEnvironmentDeploymentParams{
					DeployedVersionID: versionID, DeployedCommit: commit, ID: env.ID, ProjectID: m.Project.ID,
				})
			case domain.LiveClear:
				err = q.SetEnvironmentDeployment(ctx, storedb.SetEnvironmentDeploymentParams{
					DeployedCommit: "", ID: env.ID, ProjectID: m.Project.ID,
				})
			}
			if err != nil {
				return err
			}
		}
		versionCode := ""
		if versionID != nil {
			versionCode = trim(in.Version)
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "deployment.recorded", ObjectType: "deployment", ObjectID: &row.ID, Label: env.Name,
			Detail: map[string]any{"result": result, "version": versionCode},
		}); err != nil {
			return err
		}
		if domain.DeploymentStartsRelease(domain.DeploymentResult(result), domain.EnvironmentPurpose(env.Purpose)) {
			if err := s.startReleaseAfterDeploy(ctx, q, actor, m.Project.ID, reqs); err != nil {
				return err
			}
		}
		name, err := s.deploymentActorName(ctx, q, m.Project.ID, actor)
		if err != nil {
			return err
		}
		out = Deployment{
			Bugs: bugs,
			ID:   row.ID, EnvironmentID: env.ID, Environment: env.Name, Purpose: env.Purpose,
			Version: versionCode, Commit: commit, Result: result, Note: note,
			DeployedAt: s.zonedTime(when), ActorKind: string(actor.Kind), ActorName: name,
			Requirements: requirementBriefs(reqs),
		}
		return nil
	})
	return out, err
}

// startReleaseAfterDeploy opens the release phase of requirements that are ready.
// A requirement that is not ready is skipped. The deployment itself still stands.
func (s *Service) startReleaseAfterDeploy(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, reqs []storedb.Requirement) error {
	for _, req := range reqs {
		phases, err := q.ListRequirementPhases(ctx, req.ID)
		if err != nil {
			return err
		}
		if !domain.ReleaseCanAutoStart(orderedStatuses(phases)) {
			continue
		}
		err = s.startOpenPhase(ctx, q, actor, projectID, req, domain.PhaseRelease, true, false, map[string]any{"deployment": true})
		if err != nil {
			if _, ok := err.(*domain.Violation); ok {
				continue
			}
			return err
		}
	}
	return nil
}

// RequirementDeployments returns environments whose current successful release includes this requirement.
func (s *Service) RequirementDeployments(ctx context.Context, q *storedb.Queries, requirementID uuid.UUID) ([]RequirementDeployment, error) {
	rows, err := q.ListLiveRequirementDeployments(ctx, requirementID)
	if err != nil {
		return nil, err
	}
	out := make([]RequirementDeployment, 0, len(rows))
	for _, row := range rows {
		out = append(out, RequirementDeployment{
			Environment: row.EnvironmentName, DeployedAt: s.zonedTime(row.DeployedAt), Commit: row.CommitRef,
		})
	}
	return out, nil
}

// BoardDeployments returns the newest releases of one version, at most ten.
func (s *Service) BoardDeployments(ctx context.Context, q *storedb.Queries, projectID, versionID uuid.UUID) ([]Deployment, error) {
	rows, err := q.ListDeployments(ctx, storedb.ListDeploymentsParams{ProjectID: projectID, VersionID: &versionID})
	if err != nil {
		return nil, err
	}
	if len(rows) > 10 {
		rows = rows[:10]
	}
	items := s.deploymentsFrom(rows)
	if err := s.attachDeploymentRequirements(ctx, q, items); err != nil {
		return nil, err
	}
	return items, nil
}

// ProductionDeployments returns production releases of one version, newest first.
func (s *Service) ProductionDeployments(ctx context.Context, q *storedb.Queries, projectID, versionID uuid.UUID) ([]Deployment, error) {
	purpose := string(domain.PurposeProduction)
	rows, err := q.ListDeployments(ctx, storedb.ListDeploymentsParams{ProjectID: projectID, VersionID: &versionID, Purpose: &purpose})
	if err != nil {
		return nil, err
	}
	items := s.deploymentsFrom(rows)
	if err := s.attachDeploymentRequirements(ctx, q, items); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Service) versionID(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, code, location string) (*uuid.UUID, error) {
	code = trim(code)
	if code == "" {
		return nil, nil
	}
	row, err := q.GetVersionByCode(ctx, storedb.GetVersionByCodeParams{ProjectID: projectID, Code: code})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, invalid(location, "unknown version")
	}
	if err != nil {
		return nil, err
	}
	return &row.ID, nil
}

func (s *Service) deploymentRequirements(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, versionID *uuid.UUID, purpose string, explicit []string) ([]storedb.Requirement, error) {
	var codes []string
	if explicit == nil {
		if versionID != nil {
			phase := domain.DeploymentDefaultPhase(domain.EnvironmentPurpose(purpose))
			rows, err := q.ListVersionPhaseStatuses(ctx, storedb.ListVersionPhaseStatusesParams{
				Phase: string(phase), ProjectID: projectID, VersionID: versionID,
			})
			if err != nil {
				return nil, err
			}
			phases := make([]domain.DevelopmentRequirement, 0, len(rows))
			for _, row := range rows {
				phases = append(phases, domain.DevelopmentRequirement{Code: row.Code, Status: domain.Status(row.Status)})
			}
			codes = domain.DefaultDeploymentRequirements(phases, nil)
		}
	} else {
		codes = domain.DefaultDeploymentRequirements(nil, explicit)
	}
	codes = cleanCodes(codes)
	if len(codes) > 100 {
		return nil, invalid("body.requirements", "choose at most 100 requirements")
	}
	allowed := map[string]bool{}
	found := make([]storedb.Requirement, 0, len(codes))
	for _, code := range codes {
		req, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: projectID, Code: code})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if versionID != nil && (req.VersionID == nil || *req.VersionID != *versionID) {
			continue
		}
		allowed[code] = true
		found = append(found, req)
	}
	if v := domain.DeploymentRequirements(codes, allowed, versionID != nil); v != nil {
		return nil, v
	}
	return found, nil
}

func (s *Service) attachDeploymentRequirements(ctx context.Context, q *storedb.Queries, items []Deployment) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	rows, err := q.ListDeploymentRequirements(ctx, ids)
	if err != nil {
		return err
	}
	bugs, err := q.ListDeploymentBugs(ctx, ids)
	if err != nil {
		return err
	}
	linked := map[uuid.UUID][]string{}
	for _, b := range bugs {
		linked[b.DeploymentID] = append(linked[b.DeploymentID], b.Code)
	}
	by := map[uuid.UUID][]DeploymentRequirement{}
	for _, row := range rows {
		by[row.DeploymentID] = append(by[row.DeploymentID], DeploymentRequirement{Code: row.Code, Name: row.Name})
	}
	for i := range items {
		reqs := by[items[i].ID]
		if reqs == nil {
			reqs = []DeploymentRequirement{}
		}
		items[i].Requirements = reqs
		items[i].Bugs = linked[items[i].ID]
	}
	return nil
}

func cleanDeploymentSort(sortKey, order string) (string, string, error) {
	sortKey = trim(sortKey)
	order = trim(order)
	switch sortKey {
	case "", "time", "environment":
	default:
		return "", "", invalid("query.sort", "sort by time or environment")
	}
	if sortKey == "" && order != "" {
		sortKey = "time"
	}
	if sortKey != "" && order == "" {
		order = "desc"
	}
	switch order {
	case "", "asc", "desc":
	default:
		return "", "", invalid("query.order", "order is asc or desc")
	}
	return sortKey, order, nil
}

func filterDeployments(rows []storedb.ListDeploymentsRow, search string) []storedb.ListDeploymentsRow {
	search = strings.ToLower(trim(search))
	if search == "" {
		return rows
	}
	out := make([]storedb.ListDeploymentsRow, 0, len(rows))
	for _, row := range rows {
		hay := strings.ToLower(row.EnvironmentName + " " + row.VersionCode + " " + row.CommitRef + " " + row.Note)
		if strings.Contains(hay, search) {
			out = append(out, row)
		}
	}
	return out
}

func sortDeployments(rows []storedb.ListDeploymentsRow, sortKey, order string) {
	if sortKey == "" {
		return
	}
	slices.SortStableFunc(rows, func(a, b storedb.ListDeploymentsRow) int {
		var cmp int
		if sortKey == "environment" {
			cmp = strings.Compare(strings.ToLower(a.EnvironmentName), strings.ToLower(b.EnvironmentName))
		} else {
			cmp = a.DeployedAt.Compare(b.DeployedAt)
		}
		if cmp == 0 {
			cmp = strings.Compare(a.ID.String(), b.ID.String())
		}
		if order == "asc" {
			return cmp
		}
		return -cmp
	})
}

func (s *Service) deploymentsFrom(rows []storedb.ListDeploymentsRow) []Deployment {
	items := make([]Deployment, 0, len(rows))
	for _, row := range rows {
		items = append(items, Deployment{
			ID: row.ID, EnvironmentID: row.EnvironmentID, Environment: row.EnvironmentName, Purpose: row.EnvironmentPurpose,
			Version: row.VersionCode, Commit: row.CommitRef, Result: row.Result, Note: row.Note,
			DeployedAt: s.zonedTime(row.DeployedAt), ActorKind: row.ActorKind, ActorName: row.ActorName, ActorOwner: row.ActorOwner,
			Requirements: []DeploymentRequirement{},
		})
	}
	return items
}

// deploymentWhen reads when a release happened. Empty means now.
// A zone-less value is read in the service timezone. A later time is refused.
func (s *Service) deploymentWhen(raw string) (time.Time, error) {
	now := s.Now()
	raw = trim(raw)
	if raw == "" {
		return now, nil
	}
	when, err := parseDeploymentTime(raw, now.Location())
	if err != nil {
		return time.Time{}, invalid("body.deployedAt", "use a date or an RFC3339 time")
	}
	if v := domain.DeploymentTime(when, now); v != nil {
		return time.Time{}, v
	}
	return when, nil
}

func parseDeploymentTime(raw string, loc *time.Location) (time.Time, error) {
	if when, err := time.Parse(time.RFC3339, raw); err == nil {
		return when, nil
	}
	if when, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return when, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02"} {
		if when, err := time.ParseInLocation(layout, raw, loc); err == nil {
			return when, nil
		}
	}
	return time.Time{}, errors.New("bad time")
}

// zonedTime is an absolute instant written in the service timezone.
func (s *Service) zonedTime(when time.Time) string {
	return when.In(s.Now().Location()).Format(time.RFC3339)
}

// clockText is a wall clock in the service timezone, without a zone suffix.
func (s *Service) clockText(when time.Time) string {
	return when.In(s.Now().Location()).Format("2006-01-02 15:04")
}

func requirementBriefs(reqs []storedb.Requirement) []DeploymentRequirement {
	out := make([]DeploymentRequirement, 0, len(reqs))
	for _, req := range reqs {
		out = append(out, DeploymentRequirement{Code: req.Code, Name: req.Name})
	}
	return out
}

func (s *Service) deploymentActorName(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, actor Actor) (string, error) {
	switch actor.Kind {
	case KindHuman:
		user, err := q.GetUser(ctx, actor.UserID)
		if err != nil {
			return "", err
		}
		return user.Name, nil
	case KindAgent:
		agent, err := q.GetAgentInProject(ctx, storedb.GetAgentInProjectParams{ID: actor.AgentID, ProjectID: projectID})
		if err != nil {
			return "", err
		}
		return agent.Name, nil
	default:
		return "", nil
	}
}
