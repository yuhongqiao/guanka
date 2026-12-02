package app

import (
	"context"
	"encoding/json"
	"time"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// MyDesk is the workbench. kind selects the grouped list. sprint "current" limits tasks
// to an active sprint. Claimable is always that sprint. The other counts stay complete.
func (s *Service) MyDesk(ctx context.Context, actor Actor, kind, sprint string) (Desk, error) {
	kind = trim(kind)
	if kind == "" {
		kind = "tasks"
	}
	switch kind {
	case "tasks", "bugs", "reviews", "cases", "blockers", "agentTasks", "claimable":
	default:
		return Desk{}, invalid("query.kind", "kind must be tasks, bugs, reviews, cases, blockers, agentTasks or claimable")
	}
	sprint = trim(sprint)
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
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		user, err := activeUser(ctx, q, actor.UserID)
		if err != nil {
			return err
		}
		id := actor.UserID
		tasks, err := q.MyTasks(ctx, storedb.MyTasksParams{UserID: &id, CurrentOnly: currentOnly})
		if err != nil {
			return err
		}
		bugs, err := q.MyBugs(ctx, &id)
		if err != nil {
			return err
		}
		reviews, err := q.MyReviews(ctx, id)
		if err != nil {
			return err
		}
		cases, err := q.MyPendingCases(ctx, &id)
		if err != nil {
			return err
		}
		blockers, err := q.MyOpenBlockers(ctx, &id)
		if err != nil {
			return err
		}
		agents, err := q.MyAgentTasks(ctx, &id)
		if err != nil {
			return err
		}
		claimable, err := q.ClaimableTasks(ctx, &id)
		if err != nil {
			return err
		}
		today := s.Today()
		out.Counts = DeskCounts{
			Tasks: len(tasks), Bugs: len(bugs), Reviews: len(reviews),
			Cases: len(cases), Blockers: len(blockers), AgentTasks: len(agents),
			Claimable: len(claimable),
		}
		var items []WorkItem
		switch kind {
		case "tasks":
			items = taskItems(tasks, today)
		case "bugs":
			items = bugItems(bugs, today)
		case "reviews":
			items = reviewItems(reviews)
		case "cases":
			items = caseItems(cases, today)
		case "blockers":
			items = blockerItems(blockers)
		case "claimable":
			items = claimableItems(claimable, today)
		default:
			items = agentItems(agents, today)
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
		out.Projects, err = s.decorate(ctx, q, id, domain.GlobalRole(user.GlobalRole), rows, currentOnly)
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

func taskItems(rows []storedb.MyTasksRow, today time.Time) []WorkItem {
	items := make([]WorkItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, WorkItem{
			Kind: "task", ID: row.ID.String(), Code: row.Code, Title: row.Name,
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
	label := ""
	var detail map[string]any
	if json.Unmarshal(row.Detail, &detail) == nil {
		if text, ok := detail["label"].(string); ok {
			label = text
		}
	}
	objectID := ""
	if row.ObjectID != nil {
		objectID = row.ObjectID.String()
	}
	return Activity{
		ID: row.ID, Action: row.Action, Label: label, ActorKind: row.ActorKind, ActorName: name,
		OwnerName: row.OwnerName, ObjectType: row.ObjectType, ObjectID: objectID,
		Project: row.ProjectCode, CreatedAt: row.CreatedAt,
	}
}
