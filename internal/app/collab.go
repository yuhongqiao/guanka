package app

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// BlockerInput registers a blocker against one or more requirements.
type BlockerInput struct {
	Summary      string
	WaitingOn    string
	Requirements []string
	DependencyID *uuid.UUID
}

// ReportBlocker marks each requirement's current workable phase as blocked.
// If any requirement cannot be blocked, nothing is saved.
func (s *Service) ReportBlocker(ctx context.Context, actor Actor, project string, in BlockerInput) (Blocker, error) {
	in.Summary = trim(in.Summary)
	in.WaitingOn = trim(in.WaitingOn)
	if in.Summary == "" {
		return Blocker{}, invalid("body.summary", "enter a summary")
	}
	if len(in.Requirements) == 0 {
		return Blocker{}, invalid("body.requirements", "name at least one requirement")
	}
	var out Blocker
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionSetPhase, false); err != nil {
			return err
		}
		if _, err := q.LockProject(ctx, m.Project.ID); err != nil {
			return err
		}
		type target struct {
			req storedb.Requirement
			row storedb.RequirementPhase
		}
		targets := make([]target, 0, len(in.Requirements))
		for _, code := range in.Requirements {
			req, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: trim(code)})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			if v := domain.CanLeaveTheBacklog(req.VersionID != nil); v != nil {
				return v
			}
			phases, err := q.ListRequirementPhases(ctx, req.ID)
			if err != nil {
				return err
			}
			current := currentPhaseRow(phases)
			if v := domain.CanBlock(domain.Status(current.Status), "pending"); v != nil {
				v.Message = req.Code + ": " + v.Message
				return v
			}
			locked, err := q.LockRequirementPhase(ctx, storedb.LockRequirementPhaseParams{RequirementID: req.ID, Phase: current.Phase})
			if err != nil {
				return err
			}
			targets = append(targets, target{req: req, row: locked})
		}
		var dependencyID *uuid.UUID
		if in.DependencyID != nil && *in.DependencyID != uuid.Nil {
			if _, err := q.DependencyIDInProject(ctx, storedb.DependencyIDInProjectParams{ID: *in.DependencyID, ProjectID: m.Project.ID}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			dependencyID = in.DependencyID
		}
		row, err := q.InsertBlocker(ctx, storedb.InsertBlockerParams{
			ProjectID: m.Project.ID, Summary: in.Summary, WaitingOn: in.WaitingOn, StartedOn: s.Today(),
			DependencyID: dependencyID,
		})
		if err != nil {
			return err
		}
		codes := make([]string, 0, len(targets))
		for _, target := range targets {
			if err := q.InsertBlockerRequirement(ctx, storedb.InsertBlockerRequirementParams{BlockerID: row.ID, RequirementID: target.req.ID}); err != nil {
				return err
			}
			if _, err := q.SetPhaseBlocked(ctx, storedb.SetPhaseBlockedParams{ID: target.row.ID, BlockerID: &row.ID}); err != nil {
				return err
			}
			codes = append(codes, target.req.Code)
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &m.Project.ID, Action: "phase.blocked", ObjectType: "requirement", ObjectID: &target.req.ID, Label: target.req.Code,
				Detail: map[string]any{"phase": target.row.Phase},
			}); err != nil {
				return err
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "blocker.reported", ObjectType: "blocker", ObjectID: &row.ID, Label: in.Summary,
		}); err != nil {
			return err
		}
		if err := s.deliver(ctx, q, actor, m.Project.ID, "blocker.reported", row.Summary, "blockers?q="+url.QueryEscape(row.Summary), audience{managers: true}); err != nil {
			return err
		}
		out = Blocker{
			ID: row.ID, Summary: row.Summary, WaitingOn: row.WaitingOn, StartedOn: row.StartedOn.Format("2006-01-02"),
			Status: row.Status, Requirements: codes, DependencyID: row.DependencyID,
		}
		return nil
	})
	return out, err
}

// ClearBlocker restores each requirement to the status it had before the blocker.
func (s *Service) ClearBlocker(ctx context.Context, actor Actor, project string, blockerID uuid.UUID) (Blocker, error) {
	var out Blocker
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionSetPhase, false); err != nil {
			return err
		}
		row, err := q.LockBlocker(ctx, storedb.LockBlockerParams{ID: blockerID, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if row.Status != "open" {
			return statusNot("this blocker is already cleared")
		}
		links, err := q.ListBlockerRequirements(ctx, []uuid.UUID{row.ID})
		if err != nil {
			return err
		}
		for _, link := range links {
			phases, err := q.ListRequirementPhases(ctx, link.RequirementID)
			if err != nil {
				return err
			}
			for _, phase := range phases {
				if phase.BlockerID != nil && *phase.BlockerID == row.ID {
					restored, v := domain.RestoreStatus(domain.Status(stringValue(phase.BlockedFrom)))
					if v != nil {
						return v
					}
					if _, err := q.ClearPhaseBlock(ctx, storedb.ClearPhaseBlockParams{ID: phase.ID, BlockerID: &row.ID}); err != nil {
						return err
					}
					_ = restored
					if err := s.record(ctx, q, actor, ActivityInput{
						ProjectID: &m.Project.ID, Action: "phase.unblocked", ObjectType: "requirement", ObjectID: &link.RequirementID, Label: link.Code,
						Detail: map[string]any{"phase": phase.Phase},
					}); err != nil {
						return err
					}
				}
			}
		}
		cleared, err := q.ClearBlocker(ctx, row.ID)
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "blocker.cleared", ObjectType: "blocker", ObjectID: &row.ID, Label: row.Summary,
		}); err != nil {
			return err
		}
		codes := make([]string, 0, len(links))
		for _, link := range links {
			codes = append(codes, link.Code)
		}
		out = Blocker{
			ID: cleared.ID, Summary: cleared.Summary, WaitingOn: cleared.WaitingOn,
			StartedOn: cleared.StartedOn.Format("2006-01-02"), Status: cleared.Status, Requirements: codes,
			DependencyID: cleared.DependencyID,
		}
		return nil
	})
	return out, err
}

// ListBlockers returns blockers. status "open" is the default filter when set.
func (s *Service) ListBlockers(ctx context.Context, actor Actor, project, status string) (Page[Blocker], error) {
	var out Page[Blocker]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListOpenBlockers(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(rows))
		for _, row := range rows {
			if status == "" || row.Status == status {
				ids = append(ids, row.ID)
			}
		}
		links, err := q.ListBlockerRequirements(ctx, ids)
		if err != nil && len(ids) > 0 {
			return err
		}
		items := make([]Blocker, 0, len(rows))
		for _, row := range rows {
			if status != "" && row.Status != status {
				continue
			}
			item := Blocker{
				ID: row.ID, Summary: row.Summary, WaitingOn: row.WaitingOn,
				StartedOn: row.StartedOn.Format("2006-01-02"), Status: row.Status, Requirements: []string{},
				DependencyID: row.DependencyID,
			}
			for _, link := range links {
				if link.BlockerID == row.ID {
					item.Requirements = append(item.Requirements, link.Code)
				}
			}
			items = append(items, item)
		}
		if err := attachBlockerDependencies(ctx, q, items); err != nil {
			return err
		}
		out = Page[Blocker]{Items: items, Total: len(items)}
		return nil
	})
	return out, err
}

func attachBlockerDependencies(ctx context.Context, q *storedb.Queries, items []Blocker) error {
	ids := make([]uuid.UUID, 0)
	seen := map[uuid.UUID]bool{}
	for _, item := range items {
		if item.DependencyID == nil || seen[*item.DependencyID] {
			continue
		}
		seen[*item.DependencyID] = true
		ids = append(ids, *item.DependencyID)
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.ListBlockerDependencies(ctx, ids)
	if err != nil {
		return err
	}
	byID := map[uuid.UUID]storedb.ListBlockerDependenciesRow{}
	for _, row := range rows {
		byID[row.ID] = row
	}
	for i := range items {
		if items[i].DependencyID == nil {
			continue
		}
		row, ok := byID[*items[i].DependencyID]
		if !ok {
			continue
		}
		items[i].DependencyName = row.Name
		items[i].DependencyStatus = row.Status
		items[i].DependencyAgreedOn = formatDate(row.AgreedOn)
		items[i].DependencyArrived = domain.DependencyArrived(domain.DependencyStatus(row.Status))
	}
	return nil
}

func currentPhaseRow(phases []storedb.RequirementPhase) storedb.RequirementPhase {
	statuses := make([]domain.Status, len(domain.AllPhases()))
	byPhase := map[string]storedb.RequirementPhase{}
	for _, row := range phases {
		byPhase[row.Phase] = row
	}
	for i, phase := range domain.AllPhases() {
		statuses[i] = domain.Status(byPhase[string(phase)].Status)
	}
	idx, ok := domain.CurrentIndex(statuses)
	if !ok {
		return byPhase[string(domain.PhaseRelease)]
	}
	return byPhase[string(domain.AllPhases()[idx])]
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// CommentInput adds a comment on exactly one target.
type CommentInput struct {
	Target string
	Body   string
}

// AddComment writes a comment. Target is requirement:REQ-012, task:<uuid> or review:<uuid>.
func (s *Service) AddComment(ctx context.Context, actor Actor, project string, in CommentInput) (Comment, error) {
	in.Body = trim(in.Body)
	if in.Body == "" {
		return Comment{}, invalid("body.body", "enter a comment")
	}
	var out Comment
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionComment, false); err != nil {
			return err
		}
		_, userID, agentID := actorCols(actor)
		params := storedb.InsertCommentParams{
			ProjectID: m.Project.ID, AuthorKind: string(actor.Kind), AuthorUserID: userID, AuthorAgentID: agentID, Body: in.Body,
		}
		label := in.Target
		var title, link string
		switch {
		case len(in.Target) > 12 && in.Target[:12] == "requirement:":
			req, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: in.Target[12:]})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			params.RequirementID = &req.ID
			label = req.Code
			title, link = req.Code+" "+req.Name, "requirements/"+req.Code
		case len(in.Target) > 5 && in.Target[:5] == "task:":
			task, _, err := s.findTask(ctx, q, m.Project.ID, in.Target[5:])
			if err != nil {
				return err
			}
			params.TaskID = &task.ID
			label = task.Code
			title, link = task.Code+" "+task.Name, "tasks/"+task.ID.String()
		case len(in.Target) > 4 && in.Target[:4] == "bug:":
			bug, err := s.findBug(ctx, q, m.Project.ID, in.Target[4:])
			if err != nil {
				return err
			}
			params.BugID = &bug.ID
			label = bug.Code
			title, link = bug.Code+" "+bug.Title, "bugs/"+bug.Code
		case len(in.Target) > 7 && in.Target[:7] == "review:":
			id, err := uuid.Parse(in.Target[7:])
			if err != nil {
				return ErrNotFound
			}
			review, err := q.GetReviewInProject(ctx, storedb.GetReviewInProjectParams{ID: id, ProjectID: m.Project.ID})
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			params.ReviewID = &id
			title, link = reviewLabel("", review.Phase), "reviews/"+id.String()
		case len(in.Target) > 11 && in.Target[:11] == "dependency:":
			id, err := uuid.Parse(in.Target[11:])
			if err != nil {
				return ErrNotFound
			}
			dep, err := q.GetDependency(ctx, storedb.GetDependencyParams{ID: id, ProjectID: m.Project.ID})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			params.DependencyID = &id
			label = dep.Name
			title, link = dep.Name, "dependencies/"+id.String()
		default:
			return invalid("query.target", "target must be requirement:CODE, task:REF, review:UUID, bug:CODE or dependency:UUID")
		}
		row, err := q.InsertComment(ctx, params)
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "comment.added", ObjectType: "comment", ObjectID: &row.ID, Label: label,
		}); err != nil {
			return err
		}
		if strings.Contains(row.Body, "@") {
			members, err := q.ListProjectMembers(ctx, m.Project.ID)
			if err != nil {
				return err
			}
			names := map[string]uuid.UUID{}
			for _, member := range members {
				if member.UserID == nil || member.Status != "active" || member.UserStatus != "active" {
					continue
				}
				for _, name := range []string{member.DisplayName, member.Username} {
					if id, ok := names[name]; ok && id != *member.UserID {
						names[name] = uuid.Nil
					} else {
						names[name] = *member.UserID
					}
				}
			}
			var to audience
			for _, name := range domain.Mentions(row.Body) {
				if id := names[name]; id != uuid.Nil {
					to.users = append(to.users, id)
				}
			}
			if err := s.deliver(ctx, q, actor, m.Project.ID, "comment.mentioned", title, link, to); err != nil {
				return err
			}
		}
		out = Comment{ID: row.ID, Body: row.Body, AuthorKind: row.AuthorKind, CreatedAt: row.CreatedAt}
		return nil
	})
	return out, err
}

// ListComments lists comments for one target. Target uses the same form as AddComment.
func (s *Service) ListComments(ctx context.Context, actor Actor, project, target string, limit, offset int) (Page[Comment], error) {
	lim, off, err := page(limit, offset)
	if err != nil {
		return Page[Comment]{}, err
	}
	var out Page[Comment]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		params := storedb.ListCommentsParams{ProjectID: m.Project.ID, RowLimit: lim, RowOffset: off}
		count := storedb.CountCommentsParams{ProjectID: m.Project.ID}
		switch {
		case len(target) > 12 && target[:12] == "requirement:":
			req, err := q.GetVisibleRequirement(ctx, storedb.GetVisibleRequirementParams{ProjectID: m.Project.ID, Code: target[12:]})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			params.RequirementID = &req.ID
			count.RequirementID = &req.ID
		case len(target) > 5 && target[:5] == "task:":
			task, _, err := s.findTask(ctx, q, m.Project.ID, target[5:])
			if err != nil {
				return err
			}
			params.TaskID = &task.ID
			count.TaskID = &task.ID
		case len(target) > 4 && target[:4] == "bug:":
			bug, err := s.findBug(ctx, q, m.Project.ID, target[4:])
			if err != nil {
				return err
			}
			params.BugID = &bug.ID
			count.BugID = &bug.ID
		case len(target) > 7 && target[:7] == "review:":
			id, err := uuid.Parse(target[7:])
			if err != nil {
				return ErrNotFound
			}
			params.ReviewID = &id
			count.ReviewID = &id
		case len(target) > 11 && target[:11] == "dependency:":
			id, err := uuid.Parse(target[11:])
			if err != nil {
				return ErrNotFound
			}
			if _, err := q.DependencyIDInProject(ctx, storedb.DependencyIDInProjectParams{ID: id, ProjectID: m.Project.ID}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			params.DependencyID = &id
			count.DependencyID = &id
		default:
			return invalid("query.target", "target must be requirement:CODE, task:REF, review:UUID, bug:CODE or dependency:UUID")
		}
		rows, err := q.ListComments(ctx, params)
		if err != nil {
			return err
		}
		total, err := q.CountComments(ctx, count)
		if err != nil {
			return err
		}
		items := make([]Comment, 0, len(rows))
		for _, row := range rows {
			items = append(items, Comment{
				ID: row.ID, Body: row.Body, AuthorKind: row.AuthorKind, AuthorName: row.AuthorName,
				OwnerName: row.OwnerName, CreatedAt: row.CreatedAt,
			})
		}
		out = Page[Comment]{Items: items, Total: int(total)}
		return nil
	})
	return out, err
}

// ActivityFilter selects activity. UserID includes that person's agents.
// From and To are YYYY-MM-DD, inclusive, in the service time zone. Either may be empty.
type ActivityFilter struct {
	UserID     *uuid.UUID
	AgentID    *uuid.UUID
	ObjectType string
	ObjectID   *uuid.UUID
	From       string
	To         string
	Limit      int
	Offset     int
}

// ListActivity returns the project feed.
func (s *Service) ListActivity(ctx context.Context, actor Actor, project string, filter ActivityFilter) (Page[Activity], error) {
	lim, off, err := page(filter.Limit, filter.Offset)
	if err != nil {
		return Page[Activity]{}, err
	}
	var out Page[Activity]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		start, end, empty, err := s.activitySpan(filter.From, filter.To)
		if err != nil {
			return err
		}
		if empty {
			out = Page[Activity]{Items: []Activity{}, Total: 0}
			return nil
		}
		var objectType *string
		if filter.ObjectType != "" {
			objectType = &filter.ObjectType
		}
		rows, err := q.ListActivityFiltered(ctx, storedb.ListActivityFilteredParams{
			ProjectID: &m.Project.ID, HideCredentials: m.Agent, ActorUserID: filter.UserID, ActorAgentID: filter.AgentID,
			ObjectType: objectType, ObjectID: filter.ObjectID, CreatedFrom: start, CreatedTo: end,
			RowLimit: lim, RowOffset: off,
		})
		if err != nil {
			return err
		}
		total, err := q.CountActivityFiltered(ctx, storedb.CountActivityFilteredParams{
			ProjectID: &m.Project.ID, HideCredentials: m.Agent, ActorUserID: filter.UserID, ActorAgentID: filter.AgentID,
			ObjectType: objectType, ObjectID: filter.ObjectID, CreatedFrom: start, CreatedTo: end,
		})
		if err != nil {
			return err
		}
		items := make([]Activity, 0, len(rows))
		for _, row := range rows {
			name := row.ActorName
			if row.ActorKind == string(KindAgent) {
				name = row.AgentName
			}
			label, note := activityLabelNote(row.Detail)
			objectID := ""
			if row.ObjectID != nil {
				objectID = row.ObjectID.String()
			}
			items = append(items, Activity{
				ID: row.ID, Action: row.Action, Label: label, Note: note, ActorKind: row.ActorKind, ActorName: name,
				OwnerName: row.OwnerName, ObjectType: row.ObjectType, ObjectID: objectID, CreatedAt: row.CreatedAt,
			})
		}
		out = Page[Activity]{Items: items, Total: int(total)}
		return nil
	})
	return out, err
}
