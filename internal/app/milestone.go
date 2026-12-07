package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// MilestoneInput creates a milestone. Date is required. OwnerID empty means no owner.
type MilestoneInput struct {
	Version  string
	Name     string
	Date     *time.Time
	OwnerID  *uuid.UUID
	Criteria string
	Tasks    []string
}

// MilestonePatch changes a milestone. A nil tasks slice leaves the links.
// Changing the date requires Reason. UseCurrent skips the row version, which
// the MCP tool does because it has no rowVersion argument.
type MilestonePatch struct {
	Name       *string
	Date       *time.Time
	OwnerID    *uuid.UUID
	ClearOwner bool
	Criteria   *string
	Tasks      *[]string
	Reason     string
	RowVersion int
	UseCurrent bool
}

// ReachInput marks a milestone reached. Date empty means today.
type ReachInput struct {
	Date       *time.Time
	Note       string
	RowVersion int
	UseCurrent bool
}

// UnreachInput clears a reached milestone. Reason is required.
type UnreachInput struct {
	Reason     string
	RowVersion int
	UseCurrent bool
}

// CreateMilestone adds M1, M2, … inside the version. Numbers are not reused.
func (s *Service) CreateMilestone(ctx context.Context, actor Actor, project string, in MilestoneInput) (MilestoneView, error) {
	name, err := milestoneName(in.Name)
	if err != nil {
		return MilestoneView{}, err
	}
	if in.Date == nil {
		return MilestoneView{}, invalid("body.date", "enter a date")
	}
	var out MilestoneView
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, version, err := s.planWrite(ctx, q, actor, project, in.Version, false)
		if err != nil {
			return err
		}
		owner, err := s.planOwner(ctx, q, m.Project.ID, in.OwnerID)
		if err != nil {
			return err
		}
		number, err := q.NextVersionMilestoneNumber(ctx, version.ID)
		if err != nil {
			return err
		}
		row, err := q.InsertMilestone(ctx, storedb.InsertMilestoneParams{
			ProjectID: m.Project.ID, VersionID: version.ID, Number: number, Code: fmt.Sprintf("M%d", number),
			Name: name, PlannedOn: *in.Date, OwnerID: owner, Criteria: trim(in.Criteria),
		})
		if err != nil {
			return err
		}
		if err := s.linkMilestone(ctx, q, m, row, in.Tasks); err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "milestone.created", ObjectType: "milestone", ObjectID: &row.ID,
			Label: row.Code + " " + row.Name,
		}); err != nil {
			return err
		}
		out, err = s.oneMilestone(ctx, q, m, row)
		return err
	})
	return out, err
}

// UpdateMilestone changes the name, date, owner, criteria, or linked tasks.
func (s *Service) UpdateMilestone(ctx context.Context, actor Actor, project, milestoneID string, in MilestonePatch) (MilestoneView, error) {
	id, err := uuid.Parse(strings.TrimSpace(milestoneID))
	if err != nil {
		return MilestoneView{}, invalid("path.milestoneId", "invalid id")
	}
	var out MilestoneView
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.milestoneForEdit(ctx, q, actor, project, id, false)
		if err != nil {
			return err
		}
		if !in.UseCurrent && int(row.Version) != in.RowVersion {
			return ErrConflict
		}
		name := row.Name
		if in.Name != nil {
			name, err = milestoneName(*in.Name)
			if err != nil {
				return err
			}
		}
		date := row.PlannedOn
		dateChanged := false
		if in.Date != nil && !sameDay(&date, in.Date) {
			date = *in.Date
			dateChanged = true
		}
		if v := domain.CheckMilestoneDateChange(dateChanged, in.Reason); v != nil {
			return v
		}
		owner := row.OwnerID
		if in.ClearOwner {
			owner = nil
		} else if in.OwnerID != nil {
			owner, err = s.planOwner(ctx, q, m.Project.ID, in.OwnerID)
			if err != nil {
				return err
			}
		}
		criteria := row.Criteria
		if in.Criteria != nil {
			criteria = trim(*in.Criteria)
		}
		updated, err := s.saveMilestone(ctx, q, row, name, date, owner, criteria, in.UseCurrent)
		if err != nil {
			return err
		}
		if in.Tasks != nil {
			if err := q.DeleteMilestoneTasks(ctx, row.ID); err != nil {
				return err
			}
			if err := s.linkMilestone(ctx, q, m, updated, *in.Tasks); err != nil {
				return err
			}
		}
		if dateChanged {
			if err := s.recordMilestoneDate(ctx, q, actor, m, row, updated, trim(in.Reason)); err != nil {
				return err
			}
		}
		changed := name != row.Name || in.Criteria != nil || in.ClearOwner || in.OwnerID != nil || in.Tasks != nil
		if changed {
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &m.Project.ID, Action: "milestone.updated", ObjectType: "milestone", ObjectID: &row.ID,
				Label: updated.Code + " " + updated.Name,
			}); err != nil {
				return err
			}
		}
		out, err = s.oneMilestone(ctx, q, m, updated)
		return err
	})
	return out, err
}

// ReachMilestone marks a milestone reached. Only a person with ActionPlan can do it.
func (s *Service) ReachMilestone(ctx context.Context, actor Actor, project, milestoneID string, in ReachInput) (MilestoneView, error) {
	id, err := uuid.Parse(strings.TrimSpace(milestoneID))
	if err != nil {
		return MilestoneView{}, invalid("path.milestoneId", "invalid id")
	}
	var out MilestoneView
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.milestoneForEdit(ctx, q, actor, project, id, false)
		if err != nil {
			return err
		}
		if v := domain.CanReachMilestone(m.Role, m.Agent); v != nil {
			return v
		}
		if row.ReachedOn != nil {
			return &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: "the milestone is already reached"}
		}
		if !in.UseCurrent && int(row.Version) != in.RowVersion {
			return ErrConflict
		}
		reached := s.Today()
		if in.Date != nil {
			reached = *in.Date
		}
		statuses, err := s.linkedStatuses(ctx, q, row.VersionID, row.ID)
		if err != nil {
			return err
		}
		if v := domain.CheckReached(reached, s.Today(), domain.MilestoneUnfinished(statuses), in.Note); v != nil {
			return v
		}
		userID := actor.UserID
		note := trim(in.Note)
		var updated storedb.Milestone
		if in.UseCurrent {
			updated, err = q.ReachMilestoneCurrent(ctx, storedb.ReachMilestoneCurrentParams{
				ID: row.ID, ProjectID: m.Project.ID, ReachedOn: &reached, ReachedBy: &userID, ReachedNote: note,
			})
		} else {
			updated, err = q.ReachMilestone(ctx, storedb.ReachMilestoneParams{
				ID: row.ID, ProjectID: m.Project.ID, ReachedOn: &reached, ReachedBy: &userID, ReachedNote: note, Version: row.Version,
			})
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "milestone.reached", ObjectType: "milestone", ObjectID: &row.ID,
			Label: updated.Code + " " + updated.Name, Detail: map[string]any{"reason": note},
		}); err != nil {
			return err
		}
		out, err = s.oneMilestone(ctx, q, m, updated)
		return err
	})
	return out, err
}

// UnreachMilestone clears a reached milestone. Only a human project manager can do it.
func (s *Service) UnreachMilestone(ctx context.Context, actor Actor, project, milestoneID string, in UnreachInput) (MilestoneView, error) {
	id, err := uuid.Parse(strings.TrimSpace(milestoneID))
	if err != nil {
		return MilestoneView{}, invalid("path.milestoneId", "invalid id")
	}
	if v := domain.CheckUnreach(in.Reason); v != nil {
		return MilestoneView{}, v
	}
	var out MilestoneView
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.milestoneForEdit(ctx, q, actor, project, id, true)
		if err != nil {
			return err
		}
		if v := domain.CanUnreachMilestone(m.Role, m.Agent); v != nil {
			return v
		}
		if row.ReachedOn == nil {
			return &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: "the milestone is not reached"}
		}
		if !in.UseCurrent && int(row.Version) != in.RowVersion {
			return ErrConflict
		}
		var updated storedb.Milestone
		if in.UseCurrent {
			updated, err = q.UnreachMilestoneCurrent(ctx, storedb.UnreachMilestoneCurrentParams{ID: row.ID, ProjectID: m.Project.ID})
		} else {
			updated, err = q.UnreachMilestone(ctx, storedb.UnreachMilestoneParams{ID: row.ID, ProjectID: m.Project.ID, Version: row.Version})
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "milestone.unreached", ObjectType: "milestone", ObjectID: &row.ID,
			Label: updated.Code + " " + updated.Name, Detail: map[string]any{"reason": trim(in.Reason)},
		}); err != nil {
			return err
		}
		out, err = s.oneMilestone(ctx, q, m, updated)
		return err
	})
	return out, err
}

// DeleteMilestone removes a milestone and its task links. Only a human project manager can do it.
func (s *Service) DeleteMilestone(ctx context.Context, actor Actor, project, milestoneID string) error {
	id, err := uuid.Parse(strings.TrimSpace(milestoneID))
	if err != nil {
		return invalid("path.milestoneId", "invalid id")
	}
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, row, err := s.milestoneForEdit(ctx, q, actor, project, id, true)
		if err != nil {
			return err
		}
		if v := domain.CanDeleteMilestone(m.Role, m.Agent); v != nil {
			return v
		}
		if err := q.DeleteMilestoneTasks(ctx, row.ID); err != nil {
			return err
		}
		if err := q.DeleteMilestone(ctx, storedb.DeleteMilestoneParams{ID: row.ID, ProjectID: m.Project.ID}); err != nil {
			return err
		}
		return s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "milestone.deleted", ObjectType: "milestone", ObjectID: &row.ID,
			Label: row.Code + " " + row.Name,
		})
	})
}

func (s *Service) milestoneForEdit(ctx context.Context, q *storedb.Queries, actor Actor, project string, id uuid.UUID, manage bool) (membership, storedb.Milestone, error) {
	m, err := s.enter(ctx, q, actor, project)
	if err != nil {
		return membership{}, storedb.Milestone{}, err
	}
	if manage {
		if err := domain.ProjectAcceptsWrite(m.Project.Status); err != nil {
			return membership{}, storedb.Milestone{}, err
		}
	} else if err := m.can(domain.ActionPlan, false); err != nil {
		return membership{}, storedb.Milestone{}, err
	}
	row, err := q.GetMilestoneForUpdate(ctx, storedb.GetMilestoneForUpdateParams{ID: id, ProjectID: m.Project.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return membership{}, storedb.Milestone{}, ErrNotFound
	}
	if err != nil {
		return membership{}, storedb.Milestone{}, err
	}
	if _, err := s.lockOpenVersion(ctx, q, m, row.VersionID); err != nil {
		return membership{}, storedb.Milestone{}, err
	}
	return m, row, nil
}

func (s *Service) saveMilestone(ctx context.Context, q *storedb.Queries, row storedb.Milestone, name string, date time.Time, owner *uuid.UUID, criteria string, current bool) (storedb.Milestone, error) {
	var updated storedb.Milestone
	var err error
	if current {
		updated, err = q.UpdateMilestoneCurrent(ctx, storedb.UpdateMilestoneCurrentParams{
			ID: row.ID, ProjectID: row.ProjectID, Name: name, PlannedOn: date, OwnerID: owner, Criteria: criteria,
		})
	} else {
		updated, err = q.UpdateMilestone(ctx, storedb.UpdateMilestoneParams{
			ID: row.ID, ProjectID: row.ProjectID, Name: name, PlannedOn: date, OwnerID: owner, Criteria: criteria, Version: row.Version,
		})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Milestone{}, ErrConflict
	}
	return updated, err
}

func (s *Service) recordMilestoneDate(ctx context.Context, q *storedb.Queries, actor Actor, m membership, before, after storedb.Milestone, reason string) error {
	decidedBy := actor.UserID
	if actor.Kind != KindHuman {
		decidedBy = actor.OwnerID
	}
	if decidedBy == uuid.Nil {
		return forbid("a decision needs the person responsible")
	}
	id := after.ID
	if _, err := q.InsertMilestonePlanChange(ctx, storedb.InsertMilestonePlanChangeParams{
		ProjectID: m.Project.ID, VersionID: after.VersionID, OldPlanned: &before.PlannedOn, NewPlanned: &after.PlannedOn,
		Reason: reason, ChangedBy: decidedBy, MilestoneID: &id, MilestoneCode: after.Code, MilestoneName: after.Name,
	}); err != nil {
		return err
	}
	version, err := s.versionByID(ctx, q, m.Project.ID, after.VersionID)
	if err != nil {
		return err
	}
	impact := after.Name + "：" + showPlan(formatDate(&before.PlannedOn)) + " → " + showPlan(formatDate(&after.PlannedOn))
	if _, err := s.insertOwnedDecision(ctx, q, actor, m.Project.ID, "调整里程碑："+version.Code+" "+after.Code, reason, impact); err != nil {
		return err
	}
	return s.record(ctx, q, actor, ActivityInput{
		ProjectID: &m.Project.ID, Action: "milestone.date_changed", ObjectType: "milestone", ObjectID: &after.ID,
		Label: after.Code + " " + after.Name, Detail: map[string]any{"reason": reason},
	})
}

func (s *Service) linkMilestone(ctx context.Context, q *storedb.Queries, m membership, row storedb.Milestone, refs []string) error {
	graph, err := s.loadVersionPlan(ctx, q, m.Project.ID, row.VersionID)
	if err != nil {
		return err
	}
	version, err := s.versionByID(ctx, q, m.Project.ID, row.VersionID)
	if err != nil {
		return err
	}
	idx := indexPlan(graph, version.Code)
	byWBS := map[string]storedb.Task{}
	for id, code := range idx.wbs {
		byWBS[code] = idx.byID[id]
	}
	seen := map[uuid.UUID]bool{}
	for _, ref := range refs {
		text := strings.TrimSpace(ref)
		if text == "" {
			return invalid("body.tasks", "enter a task")
		}
		task, _, err := s.findTask(ctx, q, m.Project.ID, text)
		if errors.Is(err, ErrNotFound) {
			found, ok := byWBS[text]
			if !ok {
				return ErrNotFound
			}
			task = found
			err = nil
		}
		if err != nil {
			return err
		}
		if task.VersionID != row.VersionID {
			return &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: "a milestone can only link a task in the same version"}
		}
		if seen[task.ID] {
			return invalid("body.tasks", "that task is listed twice")
		}
		seen[task.ID] = true
		if err := q.InsertMilestoneTask(ctx, storedb.InsertMilestoneTaskParams{
			MilestoneID: row.ID, TaskID: task.ID, VersionID: row.VersionID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) planOwner(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, owner *uuid.UUID) (*uuid.UUID, error) {
	if owner == nil {
		return nil, nil
	}
	members, err := q.ListProjectMembers(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, member := range members {
		if !memberActive(member) || member.Kind != string(KindHuman) || member.UserID == nil {
			continue
		}
		if *member.UserID == *owner {
			return owner, nil
		}
	}
	return nil, invalid("body.ownerId", "that person is not an active member")
}

func (s *Service) linkedStatuses(ctx context.Context, q *storedb.Queries, versionID, milestoneID uuid.UUID) ([]domain.TaskStatus, error) {
	links, err := q.ListMilestoneTasks(ctx, []uuid.UUID{milestoneID})
	if err != nil {
		return nil, err
	}
	tasks, err := q.ListTasksForVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]storedb.Task{}
	for _, task := range tasks {
		byID[task.ID] = task
	}
	out := make([]domain.TaskStatus, 0, len(links))
	for _, link := range links {
		if task, ok := byID[link.TaskID]; ok {
			out = append(out, domain.TaskStatus(task.Status))
		}
	}
	return out, nil
}

func (s *Service) oneMilestone(ctx context.Context, q *storedb.Queries, m membership, row storedb.Milestone) (MilestoneView, error) {
	version, err := s.versionByID(ctx, q, m.Project.ID, row.VersionID)
	if err != nil {
		return MilestoneView{}, err
	}
	graph, err := s.loadVersionPlan(ctx, q, m.Project.ID, row.VersionID)
	if err != nil {
		return MilestoneView{}, err
	}
	members, err := q.ListProjectMembers(ctx, m.Project.ID)
	if err != nil {
		return MilestoneView{}, err
	}
	views, err := s.milestoneViews(ctx, q, m.Project.ID, row.VersionID, indexPlan(graph, version.Code), members, s.Today())
	if err != nil {
		return MilestoneView{}, err
	}
	for _, view := range views {
		if view.ID == row.ID {
			return view, nil
		}
	}
	return MilestoneView{}, ErrNotFound
}

func (s *Service) milestoneViews(ctx context.Context, q *storedb.Queries, projectID, versionID uuid.UUID, idx planIndex, members []storedb.ListProjectMembersRow, today time.Time) ([]MilestoneView, error) {
	rows, err := q.ListMilestonesForVersion(ctx, versionID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	links, err := q.ListMilestoneTasks(ctx, ids)
	if err != nil && len(ids) > 0 {
		return nil, err
	}
	changes, err := q.ListPlanChanges(ctx, storedb.ListPlanChangesParams{VersionID: versionID, ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	names := map[uuid.UUID]string{}
	for _, member := range members {
		if member.Kind == string(KindHuman) && member.UserID != nil {
			names[*member.UserID] = member.DisplayName
		}
	}
	byMilestone := map[uuid.UUID][]uuid.UUID{}
	for _, link := range links {
		byMilestone[link.MilestoneID] = append(byMilestone[link.MilestoneID], link.TaskID)
	}
	out := make([]MilestoneView, 0, len(rows))
	for _, row := range rows {
		statuses := make([]domain.TaskStatus, 0)
		linked := make([]PlanLink, 0)
		for _, taskID := range byMilestone[row.ID] {
			task, ok := idx.byID[taskID]
			if !ok {
				continue
			}
			statuses = append(statuses, domain.TaskStatus(task.Status))
			linked = append(linked, PlanLink{
				ID: task.ID, Ref: idx.ref[task.ID], WBS: idx.wbs[task.ID], Name: task.Name, Status: task.Status,
			})
		}
		done, count, ready := domain.LinkedProgress(statuses)
		view := MilestoneView{
			ID: row.ID, Code: row.Code, Name: row.Name, Date: formatDate(&row.PlannedOn), OriginalOn: formatDate(&row.OriginalOn),
			Criteria: row.Criteria, Status: "open", RowVersion: int(row.Version), Done: done, Linked: count, Ready: ready,
			OverdueDays: domain.MilestoneOverdueDays(row.PlannedOn, row.ReachedOn != nil, today),
			Tasks:       linked, Changes: milestoneChanges(changes, row),
		}
		if view.Tasks == nil {
			view.Tasks = []PlanLink{}
		}
		if view.Changes == nil {
			view.Changes = []PlanChange{}
		}
		if row.OwnerID != nil {
			view.OwnerID = row.OwnerID.String()
			view.OwnerName = names[*row.OwnerID]
		}
		if row.ReachedOn != nil {
			view.Status = "reached"
			view.ReachedOn = formatDate(row.ReachedOn)
			view.ReachedNote = row.ReachedNote
		}
		out = append(out, view)
	}
	if out == nil {
		out = []MilestoneView{}
	}
	return out, nil
}

func milestoneChanges(rows []storedb.ListPlanChangesRow, milestone storedb.Milestone) []PlanChange {
	out := make([]PlanChange, 0)
	for _, row := range rows {
		if row.Kind != "milestone" || row.MilestoneCode != milestone.Code {
			continue
		}
		item := PlanChange{
			ID: row.ID, OldPlanned: formatDate(row.OldPlanned), NewPlanned: formatDate(row.NewPlanned),
			Reason: row.Reason, ChangedBy: row.ChangedByName, CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339),
			Kind: row.Kind, MilestoneCode: row.MilestoneCode, MilestoneName: row.MilestoneName,
		}
		if row.MilestoneID != nil {
			item.MilestoneID = row.MilestoneID.String()
		}
		out = append(out, item)
	}
	return out
}

func (s *Service) attachBoardMilestones(ctx context.Context, q *storedb.Queries, projectID, versionID uuid.UUID, board *Board) error {
	rows, err := q.ListMilestonesForVersion(ctx, versionID)
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	links, err := q.ListMilestoneTasks(ctx, ids)
	if err != nil && len(ids) > 0 {
		return err
	}
	tasks, err := q.ListTasksForVersion(ctx, versionID)
	if err != nil {
		return err
	}
	status := map[uuid.UUID]domain.TaskStatus{}
	for _, task := range tasks {
		status[task.ID] = domain.TaskStatus(task.Status)
	}
	byMilestone := map[uuid.UUID][]domain.TaskStatus{}
	for _, link := range links {
		if value, ok := status[link.TaskID]; ok {
			byMilestone[link.MilestoneID] = append(byMilestone[link.MilestoneID], value)
		}
	}
	today := s.Today()
	board.Milestones.Overdue = []BoardMilestone{}
	var next *storedb.Milestone
	for i := range rows {
		row := rows[i]
		if row.ReachedOn != nil {
			continue
		}
		if domain.MilestoneOverdueDays(row.PlannedOn, false, today) > 0 {
			done, linked, _ := domain.LinkedProgress(byMilestone[row.ID])
			board.Milestones.Overdue = append(board.Milestones.Overdue, BoardMilestone{
				ID: row.ID, Code: row.Code, Name: row.Name, Date: formatDate(&row.PlannedOn),
				Days: domain.MilestoneOverdueDays(row.PlannedOn, false, today), Done: done, Linked: linked,
			})
			continue
		}
		if next == nil || row.PlannedOn.Before(next.PlannedOn) || (sameDay(&row.PlannedOn, &next.PlannedOn) && row.Number < next.Number) {
			copy := row
			next = &copy
		}
	}
	if next != nil {
		done, linked, _ := domain.LinkedProgress(byMilestone[next.ID])
		board.Milestones.Next = &BoardMilestone{
			ID: next.ID, Code: next.Code, Name: next.Name, Date: formatDate(&next.PlannedOn),
			Days: domain.DaysUntil(next.PlannedOn, today), Done: done, Linked: linked,
		}
	}
	return nil
}

func milestoneName(name string) (string, error) {
	cleaned, v := domain.CheckMilestoneName(name)
	if v != nil {
		return "", invalid("body.name", "enter a name")
	}
	return cleaned, nil
}
