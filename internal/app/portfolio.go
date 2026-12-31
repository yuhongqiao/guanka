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

// projectFact is everything the health rule and the overview columns need for one project.
// The health colour itself is computed in domain.
type projectFact struct {
	version      string
	phase        string
	phaseStatus  string
	planned      string
	passed       int
	total        int
	blockers     int
	pending      int
	sev1         int
	sev2         int
	overdue      int
	openBlockers []domain.OpenBlocker
	overdueDeps  int
	dueSoonDeps  int
	last         *time.Time
}

type listedProject struct {
	ID   uuid.UUID
	Role string
}

// projectFacts loads the current version, the current gate, and the counts the overview shows.
// Health is not decided here. An empty id list returns an empty map.
func (s *Service) projectFacts(ctx context.Context, q *storedb.Queries, ids []uuid.UUID) (map[uuid.UUID]projectFact, error) {
	out := map[uuid.UUID]projectFact{}
	if len(ids) == 0 {
		return out, nil
	}
	today := s.Today()
	blockers, err := q.OpenBlockerStarts(ctx, ids)
	if err != nil {
		return nil, err
	}
	dependencies, err := q.DependencyDates(ctx, ids)
	if err != nil {
		return nil, err
	}
	bugs, err := q.UnclosedBugCounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	versions, err := q.OpenVersions(ctx, ids)
	if err != nil {
		return nil, err
	}
	activity, err := q.LastProjectActivity(ctx, ids)
	if err != nil {
		return nil, err
	}
	current := map[uuid.UUID]storedb.OpenVersionsRow{}
	versionIDs := make([]uuid.UUID, 0)
	for _, row := range versions {
		if _, seen := current[row.ProjectID]; seen {
			continue
		}
		current[row.ProjectID] = row
		versionIDs = append(versionIDs, row.ID)
	}
	plans := map[uuid.UUID]map[string]string{}
	progress := map[uuid.UUID]reqProgress{}
	overdue := map[uuid.UUID]int{}
	pending := map[uuid.UUID]int{}
	if len(versionIDs) > 0 {
		planRows, err := q.VersionPhasePlans(ctx, versionIDs)
		if err != nil {
			return nil, err
		}
		for _, row := range planRows {
			if plans[row.VersionID] == nil {
				plans[row.VersionID] = map[string]string{}
			}
			plans[row.VersionID][row.Phase] = formatDate(row.PlannedOn)
		}
		reqRows, err := q.RequirementPhaseFacts(ctx, versionIDs)
		if err != nil {
			return nil, err
		}
		for _, row := range reqRows {
			if row.VersionID == nil {
				continue
			}
			bucket := progress[*row.VersionID]
			bucket.add(row.RequirementID, row.Phase, domain.Status(row.Status), domain.CountsInGate(row.Appended, row.ExemptPhases, domain.Phase(row.Phase)))
			progress[*row.VersionID] = bucket
		}
		overdueRows, err := q.OverdueTaskCounts(ctx, storedb.OverdueTaskCountsParams{VersionIds: versionIDs, Today: today})
		if err != nil {
			return nil, err
		}
		for _, row := range overdueRows {
			overdue[row.ProjectID] = int(row.Total)
		}
		pendingRows, err := q.PendingReviewCounts(ctx, versionIDs)
		if err != nil {
			return nil, err
		}
		for _, row := range pendingRows {
			pending[row.ProjectID] = int(row.Total)
		}
	}
	for _, row := range dependencies {
		fact := out[row.ProjectID]
		status := domain.DependencyStatus(row.Status)
		if domain.DependencyOverdue(row.AgreedOn, status, today) > 0 {
			fact.overdueDeps++
		} else if domain.DependencyDueSoon(row.AgreedOn, status, today) {
			fact.dueSoonDeps++
		}
		out[row.ProjectID] = fact
	}
	for _, row := range blockers {
		fact := out[row.ProjectID]
		fact.blockers++
		linked := row.DependencyID != nil
		linkOverdue := linked && domain.DependencyOverdue(row.AgreedOn, domain.DependencyStatus(row.DependencyStatus), today) > 0
		fact.openBlockers = append(fact.openBlockers, domain.OpenBlocker{
			Days: wholeDays(today, row.StartedOn), Linked: linked, LinkOverdue: linkOverdue,
		})
		out[row.ProjectID] = fact
	}
	for _, row := range bugs {
		fact := out[row.ProjectID]
		switch row.Severity {
		case 1:
			fact.sev1 += int(row.Total)
		case 2:
			fact.sev2 += int(row.Total)
		}
		out[row.ProjectID] = fact
	}
	for projectID, version := range current {
		fact := out[projectID]
		fact.version = version.Code
		bucket := progress[version.ID]
		fact.passed = len(bucket.passed)
		fact.total = len(bucket.seen)
		statuses := make([]domain.Status, 0, len(domain.AllPhases()))
		for _, phase := range domain.AllPhases() {
			got, _ := domain.SummarizeGate(bucket.phases[string(phase)])
			statuses = append(statuses, got)
		}
		if idx, ok := domain.CurrentIndex(statuses); ok {
			phase := string(domain.AllPhases()[idx])
			fact.phase = phase
			fact.phaseStatus = string(statuses[idx])
			fact.planned = plans[version.ID][phase]
		}
		out[projectID] = fact
	}
	for projectID, count := range overdue {
		fact := out[projectID]
		fact.overdue = count
		out[projectID] = fact
	}
	for projectID, count := range pending {
		fact := out[projectID]
		fact.pending = count
		out[projectID] = fact
	}
	for _, row := range activity {
		if row.ProjectID == nil {
			continue
		}
		fact := out[*row.ProjectID]
		at := row.LastAt
		fact.last = &at
		out[*row.ProjectID] = fact
	}
	return out, nil
}

// reqProgress counts requirements in one version and remembers each phase's statuses.
// A phase row that does not count is an appended requirement left out of a gate that already passed.
type reqProgress struct {
	seen   map[uuid.UUID]struct{}
	passed map[uuid.UUID]struct{}
	phases map[string][]domain.GateRow
}

func (p *reqProgress) add(id uuid.UUID, phase string, status domain.Status, count bool) {
	if p.seen == nil {
		p.seen = map[uuid.UUID]struct{}{}
		p.passed = map[uuid.UUID]struct{}{}
		p.phases = map[string][]domain.GateRow{}
	}
	p.seen[id] = struct{}{}
	p.phases[phase] = append(p.phases[phase], domain.GateRow{Status: status, Count: count})
	if phase == string(domain.PhaseRelease) && status == domain.StatusPassed && count {
		p.passed[id] = struct{}{}
	}
}

// wholeDays is the calendar-day gap from started to today. A future start is negative.
func wholeDays(today, started time.Time) int {
	return int(calendar(today).Sub(calendar(started)).Hours() / 24)
}

func calendar(day time.Time) time.Time {
	y, m, d := day.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (s *Service) decorate(ctx context.Context, q *storedb.Queries, userID uuid.UUID, global domain.GlobalRole, rows []listedProject, todos *workLists) ([]Project, error) {
	if len(rows) == 0 {
		return []Project{}, nil
	}
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	profiles, err := q.ListProjectsByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	facts, err := s.projectFacts(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	if todos == nil {
		todos, err = loadWorkLists(ctx, q, userID, false)
		if err != nil {
			return nil, err
		}
	}
	counts := todos.byProject()
	byID := map[uuid.UUID]storedb.ListProjectsByIDsRow{}
	for _, profile := range profiles {
		byID[profile.ID] = profile
	}
	today := formatDate(dayPtr(s.Today()))
	out := make([]Project, 0, len(rows))
	for _, row := range rows {
		profile := byID[row.ID]
		fact := facts[row.ID]
		health := scoreHealth(profile.Status, fact, today)
		out = append(out, Project{
			ID: profile.ID, Code: profile.Code, Name: profile.Name, MyRole: row.Role,
			OwnerID: profile.OwnerID, OwnerName: profile.OwnerName, Status: profile.Status,
			DepartmentID: profile.DepartmentID, DepartmentName: profile.DepartmentName,
			Summary: profile.Summary, StartsOn: formatDate(profile.StartsOn), EndsOn: formatDate(profile.EndsOn),
			Template: profile.Template, Onboarding: profile.Onboarding,
			CurrentVersion: fact.version, CurrentPhase: fact.phase,
			Health: health.Level, HealthReasons: health.Reasons,
			MyTodoCount: counts[profile.Code], AllowedActions: manageActions(row.Role, global, profile.Status),
		})
	}
	return out, nil
}

func dayPtr(day time.Time) *time.Time { return &day }

func scoreHealth(status string, fact projectFact, today string) domain.Health {
	return domain.ProjectHealth(domain.HealthFacts{
		Status: status, OpenBlockers: fact.openBlockers, PhasePlanned: fact.planned, Today: today,
		OpenSeverity1: fact.sev1, OpenSeverity2: fact.sev2, OverdueTasks: fact.overdue,
		OverdueDependencies: fact.overdueDeps, DueSoonDependencies: fact.dueSoonDeps,
	})
}

func manageActions(role string, global domain.GlobalRole, status string) []string {
	if global != domain.GlobalAdmin && domain.Allow(domain.Role(role), false, false, domain.ActionManage) != nil {
		return []string{}
	}
	if domain.ProjectAcceptsWrite(status) != nil {
		return []string{"status"}
	}
	return []string{"edit"}
}

func listActions(role domain.GlobalRole, everyone bool) []string {
	out := []string{}
	if domain.AllowGlobal(role, domain.GlobalCreateProject, everyone) == nil {
		out = append(out, "create")
	}
	if domain.AllowGlobal(role, domain.GlobalViewAllProjects, false) == nil {
		out = append(out, "overview")
	}
	return out
}

// Claimable tasks are not personal assignments and never count towards project totals.
type workLists struct {
	tasks     []storedb.MyTasksRow
	bugs      []storedb.MyBugsRow
	reviews   []storedb.MyReviewsRow
	cases     []storedb.MyPendingCasesRow
	blockers  []storedb.MyOpenBlockersRow
	agents    []storedb.MyAgentTasksRow
	agentBugs []storedb.MyBugsRow
	handoffs  []storedb.MyHandoffsRow
}

func loadWorkLists(ctx context.Context, q *storedb.Queries, userID uuid.UUID, sprintOnly bool) (*workLists, error) {
	tasks, err := q.MyTasks(ctx, storedb.MyTasksParams{UserID: &userID, CurrentOnly: sprintOnly})
	if err != nil {
		return nil, err
	}
	rows, err := q.MyBugs(ctx, storedb.MyBugsParams{OwnerID: userID})
	if err != nil {
		return nil, err
	}
	var bugs, agentBugs []storedb.MyBugsRow
	for _, row := range rows {
		if row.AgentName == "" {
			bugs = append(bugs, row)
		} else {
			agentBugs = append(agentBugs, row)
		}
	}
	reviews, err := q.MyReviews(ctx, userID)
	if err != nil {
		return nil, err
	}
	cases, err := q.MyPendingCases(ctx, &userID)
	if err != nil {
		return nil, err
	}
	blockers, err := q.MyOpenBlockers(ctx, &userID)
	if err != nil {
		return nil, err
	}
	agents, err := q.MyAgentTasks(ctx, storedb.MyAgentTasksParams{UserID: &userID})
	if err != nil {
		return nil, err
	}
	handoffs, err := q.MyHandoffs(ctx, storedb.MyHandoffsParams{UserID: &userID})
	if err != nil {
		return nil, err
	}
	return &workLists{tasks: tasks, bugs: bugs, reviews: reviews, cases: cases, blockers: blockers, agents: agents, agentBugs: agentBugs, handoffs: handoffs}, nil
}

func (w *workLists) byProject() map[string]int {
	counts := map[string]int{}
	for _, row := range w.tasks {
		counts[row.ProjectCode]++
	}
	for _, row := range w.bugs {
		counts[row.ProjectCode]++
	}
	for _, row := range w.reviews {
		counts[row.ProjectCode]++
	}
	for _, row := range w.cases {
		counts[row.ProjectCode]++
	}
	for _, row := range w.blockers {
		counts[row.ProjectCode]++
	}
	for _, row := range w.handoffs {
		counts[row.ProjectCode]++
	}
	return counts
}

// Portfolio lists the projects the caller may see, with health and the overview columns.
func (s *Service) Portfolio(ctx context.Context, actor Actor, query PortfolioQuery) (Portfolio, error) {
	query.Status = trim(query.Status)
	query.Health = trim(query.Health)
	query.Q = strings.ToLower(trim(query.Q))
	query.Sort = trim(query.Sort)
	query.Order = trim(query.Order)
	if query.Status != "" && !domain.ValidProjectStatus(query.Status) {
		return Portfolio{}, invalid("query.status", "status must be active, paused or closed")
	}
	switch query.Health {
	case "", domain.HealthRed, domain.HealthYellow, domain.HealthGreen, "none":
	default:
		return Portfolio{}, invalid("query.health", "health must be red, yellow, green or none")
	}
	switch query.Sort {
	case "", "name", "project", "health", "owner", "department", "status", "version", "phase", "progress", "blockers", "pending", "severe", "overdue", "activity":
	default:
		return Portfolio{}, invalid("query.sort", "unknown sort")
	}
	switch query.Order {
	case "", "asc", "desc":
	default:
		return Portfolio{}, invalid("query.order", "order must be asc or desc")
	}
	if query.Limit == 0 {
		query.Limit = 20
	}
	limit, offset, err := page(query.Limit, query.Offset)
	if err != nil {
		return Portfolio{}, err
	}
	if actor.Kind != KindHuman {
		return Portfolio{}, ErrUnauthenticated
	}
	var out Portfolio
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		user, err := activeUser(ctx, q, actor.UserID)
		if err != nil {
			return err
		}
		rows, err := visibleProjects(ctx, q, actor.UserID, domain.GlobalRole(user.GlobalRole))
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			out.Items = []PortfolioRow{}
			return nil
		}
		ids := make([]uuid.UUID, len(rows))
		for i, row := range rows {
			ids[i] = row.ID
		}
		profiles, err := q.ListProjectsByIDs(ctx, ids)
		if err != nil {
			return err
		}
		facts, err := s.projectFacts(ctx, q, ids)
		if err != nil {
			return err
		}
		today := formatDate(dayPtr(s.Today()))
		items := make([]PortfolioRow, 0, len(profiles))
		for _, profile := range profiles {
			fact := facts[profile.ID]
			health := scoreHealth(profile.Status, fact, today)
			row := PortfolioRow{
				Code: profile.Code, Name: profile.Name, OwnerID: profile.OwnerID, OwnerName: profile.OwnerName,
				DepartmentID: profile.DepartmentID, DepartmentName: profile.DepartmentName, Status: profile.Status,
				CurrentVersion: fact.version, CurrentPhase: fact.phase, PhaseStatus: fact.phaseStatus,
				RequirementPassed: fact.passed, RequirementTotal: fact.total,
				Blockers: fact.blockers, PendingReviews: fact.pending, SevereBugs: fact.sev1 + fact.sev2,
				OverdueTasks: fact.overdue, Health: health.Level, HealthReasons: health.Reasons, LastActivity: fact.last,
			}
			if !portfolioMatch(row, query) {
				continue
			}
			items = append(items, row)
		}
		sortPortfolio(items, query.Sort, query.Order)
		out.Total = len(items)
		for _, row := range items {
			if row.Status == domain.ProjectActive {
				out.ActiveProjects++
			}
			if row.Health == domain.HealthRed {
				out.RedProjects++
			}
			out.PendingReviews += row.PendingReviews
			out.SevereBugs += row.SevereBugs
		}
		start := int(offset)
		if start > len(items) {
			start = len(items)
		}
		end := start + int(limit)
		if end > len(items) {
			end = len(items)
		}
		out.Items = append([]PortfolioRow{}, items[start:end]...)
		return nil
	})
	if out.Items == nil {
		out.Items = []PortfolioRow{}
	}
	return out, err
}

func portfolioMatch(row PortfolioRow, query PortfolioQuery) bool {
	if query.Status != "" && row.Status != query.Status {
		return false
	}
	if query.DepartmentID != nil && (row.DepartmentID == nil || *row.DepartmentID != *query.DepartmentID) {
		return false
	}
	if query.OwnerID != nil && row.OwnerID != *query.OwnerID {
		return false
	}
	switch query.Health {
	case domain.HealthRed, domain.HealthYellow, domain.HealthGreen:
		if row.Health != query.Health {
			return false
		}
	case "none":
		if row.Health != "" {
			return false
		}
	}
	if query.Q != "" {
		if !strings.Contains(strings.ToLower(row.Name), query.Q) && !strings.Contains(strings.ToLower(row.Code), query.Q) {
			return false
		}
	}
	return true
}

func sortPortfolio(items []PortfolioRow, key, order string) {
	if key == "" || key == "project" {
		key = "name"
	}
	if order == "" {
		order = "asc"
	}
	slices.SortStableFunc(items, func(a, b PortfolioRow) int {
		cmp := portfolioCompare(a, b, key)
		if cmp == 0 {
			cmp = strings.Compare(a.Code, b.Code)
		}
		if order == "desc" {
			return -cmp
		}
		return cmp
	})
}

func portfolioCompare(a, b PortfolioRow, key string) int {
	switch key {
	case "health":
		return rankHealth(a.Health) - rankHealth(b.Health)
	case "owner":
		return strings.Compare(strings.ToLower(a.OwnerName), strings.ToLower(b.OwnerName))
	case "department":
		return strings.Compare(strings.ToLower(a.DepartmentName), strings.ToLower(b.DepartmentName))
	case "status":
		return strings.Compare(a.Status, b.Status)
	case "version":
		return strings.Compare(a.CurrentVersion, b.CurrentVersion)
	case "phase":
		return strings.Compare(a.CurrentPhase, b.CurrentPhase)
	case "progress":
		return compareProgress(a, b)
	case "blockers":
		return a.Blockers - b.Blockers
	case "pending":
		return a.PendingReviews - b.PendingReviews
	case "severe":
		return a.SevereBugs - b.SevereBugs
	case "overdue":
		return a.OverdueTasks - b.OverdueTasks
	case "activity":
		return compareTime(a.LastActivity, b.LastActivity)
	default:
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	}
}

func rankHealth(level string) int {
	switch level {
	case domain.HealthRed:
		return 0
	case domain.HealthYellow:
		return 1
	case domain.HealthGreen:
		return 2
	default:
		return 3
	}
}

func compareProgress(a, b PortfolioRow) int {
	left, right := 0.0, 0.0
	if a.RequirementTotal > 0 {
		left = float64(a.RequirementPassed) / float64(a.RequirementTotal)
	}
	if b.RequirementTotal > 0 {
		right = float64(b.RequirementPassed) / float64(b.RequirementTotal)
	}
	switch {
	case left < right:
		return -1
	case left > right:
		return 1
	default:
		return a.RequirementTotal - b.RequirementTotal
	}
}

func compareTime(a, b *time.Time) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}
	return a.Compare(*b)
}

func activeUser(ctx context.Context, q *storedb.Queries, id uuid.UUID) (storedb.User, error) {
	user, err := q.GetUser(ctx, id)
	if err != nil || user.Status != "active" {
		if errors.Is(err, pgx.ErrNoRows) || err == nil {
			return storedb.User{}, ErrUnauthenticated
		}
		return storedb.User{}, err
	}
	return user, nil
}

func visibleProjects(ctx context.Context, q *storedb.Queries, userID uuid.UUID, global domain.GlobalRole) ([]listedProject, error) {
	id := userID
	if domain.AllowGlobal(global, domain.GlobalViewAllProjects, false) == nil {
		rows, err := q.ListAllProjects(ctx, &id)
		if err != nil {
			return nil, err
		}
		out := make([]listedProject, len(rows))
		for i, row := range rows {
			out[i] = listedProject{ID: row.ID, Role: row.Role}
		}
		return out, nil
	}
	rows, err := q.ListProjectsForUser(ctx, &id)
	if err != nil {
		return nil, err
	}
	out := make([]listedProject, len(rows))
	for i, row := range rows {
		out[i] = listedProject{ID: row.ID, Role: row.Role}
	}
	return out, nil
}
