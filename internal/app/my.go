package app

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// DeskQuery filters original work items without creating a parallel task or inbox record.
type DeskQuery struct {
	Kind, Sprint, Category, Search, Project string
	Limit, Offset                           int
}

// MyDesk is the workbench. kind selects the grouped list. sprint "current" limits tasks
// to an active sprint. Counts respect project and search, but not category or page.
func (s *Service) MyDesk(ctx context.Context, actor Actor, input DeskQuery) (Desk, error) {
	kind := trim(input.Kind)
	input.Search = strings.ToLower(trim(input.Search))
	switch input.Category {
	case "", "task", "bug", "handoff", "review", "case", "blocker":
	default:
		return Desk{}, invalid("query.category", "unknown work item type")
	}
	limit, offset, err := page(input.Limit, input.Offset)
	if err != nil {
		return Desk{}, err
	}
	if kind == "" {
		kind = "tasks"
	}
	switch kind {
	case "todos", "done", "created", "handoffs", "tasks", "bugs", "reviews", "cases", "blockers", "agentTasks", "claimable":
	default:
		return Desk{}, invalid("query.kind", "unknown work list")
	}
	sprint := trim(input.Sprint)
	currentOnly := false
	switch sprint {
	case "":
	case "current":
		currentOnly = true
	default:
		return Desk{}, invalid("query.sprint", "sprint must be current or empty")
	}
	if actor.Kind != KindHuman {
		return Desk{}, ErrUnauthenticated
	}
	var out Desk
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		user, err := activeUser(ctx, q, actor.UserID)
		if err != nil {
			return err
		}
		id := actor.UserID
		work, err := loadWorkLists(ctx, q, id, currentOnly)
		if err != nil {
			return err
		}
		claimable, err := q.ClaimableTasks(ctx, &id)
		if err != nil {
			return err
		}
		today := s.Today()
		var items []WorkItem
		queue := func(name string, size int, build func() []WorkItem) int {
			selected := name == kind || (kind == "todos" && name != "agentTasks" && name != "claimable")
			if !selected && input.Project == "" && input.Search == "" {
				return size
			}
			rows := build()
			if input.Project != "" || input.Search != "" {
				rows = slices.DeleteFunc(rows, func(item WorkItem) bool {
					return input.Project != "" && input.Project != item.Project ||
						input.Search != "" && !strings.Contains(strings.ToLower(item.Code+" "+item.Title), input.Search)
				})
			}
			if selected {
				items = append(items, rows...)
			}
			return len(rows)
		}
		c := &out.Counts
		c.Handoffs = queue("handoffs", len(work.handoffs), func() []WorkItem { return handoffItems(work.handoffs, today) })
		c.Tasks = queue("tasks", len(work.tasks), func() []WorkItem { return taskItems(work.tasks, today) })
		c.Bugs = queue("bugs", len(work.bugs), func() []WorkItem { return bugItems(work.bugs, today) })
		c.Reviews = queue("reviews", len(work.reviews), func() []WorkItem { return reviewItems(work.reviews) })
		c.Cases = queue("cases", len(work.cases), func() []WorkItem { return caseItems(work.cases, today) })
		c.Blockers = queue("blockers", len(work.blockers), func() []WorkItem { return blockerItems(work.blockers) })
		c.Todos = c.Handoffs + c.Tasks + c.Bugs + c.Reviews + c.Cases + c.Blockers
		c.Claimable = queue("claimable", len(claimable), func() []WorkItem { return claimableItems(claimable, today) })
		c.AgentTasks = queue("agentTasks", len(work.agents)+len(work.agentBugs), func() []WorkItem {
			return append(agentItems(work.agents, today), bugItems(work.agentBugs, today)...)
		})
		if kind == "done" || kind == "created" {
			params := storedb.MyWorkHistoryParams{
				Person: id, Initiated: kind == "created", Category: input.Category, ProjectCode: input.Project,
				Search: input.Search, RowLimit: limit, RowOffset: offset,
			}
			rows, err := q.MyWorkHistory(ctx, params)
			if err != nil {
				return err
			}
			if len(rows) == 0 && offset > 0 {
				// A stale page link still needs the total to navigate back to the last page.
				params.RowOffset, params.RowLimit = 0, 1
				first, err := q.MyWorkHistory(ctx, params)
				if err != nil {
					return err
				}
				if len(first) != 0 {
					out.Total = int(first[0].Total)
				}
			}
			for _, r := range rows {
				out.Total = int(r.Total)
				items = append(items, WorkItem{Kind: r.Kind, ID: r.ItemID.String(), Code: r.Code, Title: r.Title,
					Project: r.ProjectCode, ProjectName: r.ProjectName, Status: r.Status, At: stamp(&r.ActedAt),
					Handler: r.Handler, HandlerAgent: r.HandlerAgent, Environment: r.Environment,
					Count: int(r.Times), Outcome: r.Outcome})
			}
		} else {
			items = selectWork(items, input.Category)
			out.Total = len(items)
			if input.Limit != 0 || offset != 0 || kind == "todos" {
				start := min(int(offset), out.Total)
				items = items[start:min(start+int(limit), out.Total)]
			}
		}
		out.Groups = groupWork(items)
		mine, err := q.ListProjectsForUser(ctx, &id)
		if err != nil {
			return err
		}
		rows := make([]listedProject, len(mine))
		for i, row := range mine {
			rows[i] = listedProject{ID: row.ID, Role: row.Role}
		}
		out.Projects, err = s.decorate(ctx, q, id, domain.GlobalRole(user.GlobalRole), rows, work)
		if err != nil {
			return err
		}
		activity, err := q.ListMyActivity(ctx, storedb.ListMyActivityParams{UserID: &id, RowLimit: 20})
		if err != nil {
			return err
		}
		out.Activity = make([]Activity, 0, len(activity))
		for _, row := range activity {
			out.Activity = append(out.Activity, activityFromMine(row))
		}
		return nil
	})
	if out.Groups == nil {
		out.Groups = []WorkGroup{}
	}
	if out.Projects == nil {
		out.Projects = []Project{}
	}
	if out.Activity == nil {
		out.Activity = []Activity{}
	}
	return out, err
}

func selectWork(items []WorkItem, category string) []WorkItem {
	items = slices.DeleteFunc(items, func(item WorkItem) bool {
		kind := item.Kind
		if kind == "agentTask" || kind == "claimable" {
			kind = "task"
		}
		return category != "" && category != kind
	})
	slices.SortStableFunc(items, func(a, b WorkItem) int {
		if a.Blocked != b.Blocked {
			if a.Blocked {
				return 1
			}
			return -1
		}
		if a.Overdue != b.Overdue {
			if a.Overdue {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.At, a.At)
	})
	return items
}

func handoffItems(rows []storedb.MyHandoffsRow, today time.Time) []WorkItem {
	items := make([]WorkItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, WorkItem{Kind: "handoff", ID: row.ID.String(), Code: row.Code, Title: row.Name,
			Environment: row.TestEnvironment, HandoffNote: row.HandoffNote,
			Project: row.ProjectCode, ProjectName: row.ProjectName, Status: row.Status, DueOn: formatDate(row.DueOn),
			Overdue: beforeDay(row.DueOn, today), At: stamp(&row.UpdatedAt), RowVersion: int(row.RowVersion)})
	}
	return items
}

func taskItems(rows []storedb.MyTasksRow, today time.Time) []WorkItem {
	items := make([]WorkItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, WorkItem{
			Kind: "task", ID: row.ID.String(), Code: row.Code, Title: row.Name,
			At: stamp(&row.UpdatedAt), RowVersion: int(row.RowVersion),
			Project: row.ProjectCode, ProjectName: row.ProjectName, Status: row.Status,
			DueOn: formatDate(row.DueOn), Overdue: beforeDay(row.DueOn, today),
		})
	}
	return items
}

func claimableItems(rows []storedb.ClaimableTasksRow, today time.Time) []WorkItem {
	items := make([]WorkItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, WorkItem{
			Kind: "claimable", ID: row.ID.String(), Code: row.Code, Title: row.Name,
			Project: row.ProjectCode, ProjectName: row.ProjectName, Status: row.Status,
			DueOn: formatDate(row.DueOn), Overdue: beforeDay(row.DueOn, today),
			Blocked: row.Blocked, BlockReason: row.BlockReason,
		})
	}
	return items
}

func bugItems(rows []storedb.MyBugsRow, today time.Time) []WorkItem {
	items := make([]WorkItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, WorkItem{
			Kind: "bug", ID: row.ID.String(), Code: row.Code, Title: row.Title,
			At: stamp(&row.UpdatedAt), RowVersion: int(row.RowVersion), Ref: row.AgentName, Environment: row.Environments,
			Project: row.ProjectCode, ProjectName: row.ProjectName, Status: row.Status,
			DueOn: formatDate(row.DueOn), Overdue: beforeDay(row.DueOn, today),
		})
	}
	return items
}

func reviewItems(rows []storedb.MyReviewsRow) []WorkItem {
	items := make([]WorkItem, 0, len(rows))
	for _, row := range rows {
		code := row.RequirementCode
		if code == "" {
			code = row.VersionCode
		}
		items = append(items, WorkItem{
			Kind: "review", ID: row.ID.String(), Code: code, Title: row.Phase,
			Project: row.ProjectCode, ProjectName: row.ProjectName, Status: row.Status,
			Ref: row.VersionCode, Phase: row.Phase, Version: row.VersionCode,
			Count: int(row.RequirementCount), Applicant: row.ApplicantName,
			At: row.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return items
}

func caseItems(rows []storedb.MyPendingCasesRow, today time.Time) []WorkItem {
	items := make([]WorkItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, WorkItem{
			Kind: "case", ID: row.ID.String(), Code: row.Code, Title: row.Title,
			Project: row.ProjectCode, ProjectName: row.ProjectName, Status: "pending",
			DueOn: formatDate(row.EndsOn), Overdue: beforeDay(row.EndsOn, today), Ref: row.RunCode,
		})
	}
	return items
}

func blockerItems(rows []storedb.MyOpenBlockersRow) []WorkItem {
	items := make([]WorkItem, 0, len(rows))
	for _, row := range rows {
		started := row.StartedOn
		items = append(items, WorkItem{
			Kind: "blocker", ID: row.ID.String(), Title: row.Summary,
			Project: row.ProjectCode, ProjectName: row.ProjectName, Status: "open",
			DueOn: formatDate(&started),
		})
	}
	return items
}

func agentItems(rows []storedb.MyAgentTasksRow, today time.Time) []WorkItem {
	items := make([]WorkItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, WorkItem{
			Kind: "agentTask", ID: row.ID.String(), Code: row.Code, Title: row.Name,
			At: stamp(&row.UpdatedAt), RowVersion: int(row.RowVersion), TaskRef: row.TaskRef,
			Project: row.ProjectCode, ProjectName: row.ProjectName, Status: row.Status,
			DueOn: formatDate(row.DueOn), Overdue: beforeDay(row.DueOn, today), Ref: row.AgentName,
		})
	}
	return items
}

func beforeDay(day *time.Time, today time.Time) bool {
	text := formatDate(day)
	return text != "" && text < formatDate(&today)
}

func groupWork(items []WorkItem) []WorkGroup {
	if len(items) == 0 {
		return []WorkGroup{}
	}
	order := make([]string, 0)
	byProject := map[string]*WorkGroup{}
	for _, item := range items {
		group := byProject[item.Project]
		if group == nil {
			order = append(order, item.Project)
			group = &WorkGroup{Project: item.Project, ProjectName: item.ProjectName, Items: []WorkItem{}}
			byProject[item.Project] = group
		}
		group.Items = append(group.Items, item)
	}
	out := make([]WorkGroup, 0, len(order))
	for _, code := range order {
		out = append(out, *byProject[code])
	}
	return out
}

func activityFromMine(row storedb.ListMyActivityRow) Activity {
	name := row.ActorName
	if row.ActorKind == string(KindAgent) {
		name = row.AgentName
	}
	label, note := activityLabelNote(row.Detail)
	objectID := ""
	if row.ObjectID != nil {
		objectID = row.ObjectID.String()
	}
	return Activity{
		ID: row.ID, Action: row.Action, Label: label, Note: note, ActorKind: row.ActorKind, ActorName: name,
		OwnerName: row.OwnerName, ObjectType: row.ObjectType, ObjectID: objectID,
		Project: row.ProjectCode, CreatedAt: row.CreatedAt,
	}
}

// AgentTodos never queries the owner's personal desk. Requirement slots are
// human roles, so delegated handoffs require opt-in and stay in this project.
func (s *Service) AgentTodos(ctx context.Context, actor Actor, project string, handoffs bool, limit, offset int) (Page[WorkItem], error) {
	var out Page[WorkItem]
	lim, off, err := page(limit, offset)
	if err != nil {
		return out, err
	}
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if !m.Agent || m.AgentOwnerID == nil {
			return forbid("requires an active agent")
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		tasks, err := q.MyAgentTasks(ctx, storedb.MyAgentTasksParams{UserID: m.AgentOwnerID, ProjectScope: &m.Project.ID, AgentScope: &actor.AgentID})
		if err != nil {
			return err
		}
		bugs, err := q.MyBugs(ctx, storedb.MyBugsParams{OwnerID: *m.AgentOwnerID, ProjectScope: &m.Project.ID, AgentScope: &actor.AgentID})
		if err != nil {
			return err
		}
		today := s.Today()
		items := append(agentItems(tasks, today), bugItems(bugs, today)...)
		if handoffs {
			if err := m.can(domain.ActionPlan, false); err != nil {
				return err
			}
			rows, err := q.MyHandoffs(ctx, storedb.MyHandoffsParams{UserID: m.AgentOwnerID, ProjectScope: &m.Project.ID})
			if err != nil {
				return err
			}
			for _, item := range handoffItems(rows, today) {
				if item.Status != "verified" {
					items = append(items, item)
				}
			}
		}
		items = selectWork(items, "")
		out.Total = len(items)
		start := min(int(off), out.Total)
		out.Items = listOf(items[start:min(start+int(lim), out.Total)])
		return nil
	})
	return out, err
}
