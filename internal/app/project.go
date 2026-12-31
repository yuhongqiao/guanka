package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
	"guanka/templates"
)

// CreateProject makes the caller the project manager and writes the six default phase configs.
func (s *Service) CreateProject(ctx context.Context, actor Actor, code, name string) (Project, error) {
	return s.OpenProject(ctx, actor, ProjectInput{Code: code, Name: name})
}

// OpenProject creates a project with the optional profile fields.
// The caller becomes a project manager. OwnerID defaults to the caller;
// someone else named as owner is also added as a project manager.
func (s *Service) OpenProject(ctx context.Context, actor Actor, in ProjectInput) (Project, error) {
	in.Code, in.Name, in.Summary = trim(in.Code), trim(in.Name), trim(in.Summary)
	if !projectCodePattern.MatchString(in.Code) {
		return Project{}, invalid("body.code", "use 2 to 32 characters: a lower-case letter, then letters, digits or hyphens")
	}
	if in.Name == "" {
		return Project{}, invalid("body.name", "enter a name")
	}
	if actor.Kind != KindHuman {
		return Project{}, ErrUnauthenticated
	}
	departmentID, err := optionalUUID(in.DepartmentID, "body.departmentId")
	if err != nil {
		return Project{}, err
	}
	starts, err := s.optionalDate(in.StartsOn, "body.startsOn")
	if err != nil {
		return Project{}, err
	}
	ends, err := s.optionalDate(in.EndsOn, "body.endsOn")
	if err != nil {
		return Project{}, err
	}
	if dateBefore(ends, starts) {
		return Project{}, invalid("body.endsOn", "the end date is before the start date")
	}
	templateID := trim(in.Template)
	if templateID == "" {
		templateID = templates.DefaultID
	}
	file, err := templates.Load(templateID)
	if errors.Is(err, templates.ErrUnknown) {
		return Project{}, invalid("body.template", "unknown template")
	}
	if err != nil {
		return Project{}, err
	}
	if err := file.Validate(); err != nil {
		return Project{}, err
	}
	var out Project
	err = s.tx(ctx, map[string]string{"project_code_unique": "body.code"}, func(q *storedb.Queries) error {
		user, err := activeUser(ctx, q, actor.UserID)
		if err != nil {
			return err
		}
		if v := domain.AllowGlobal(domain.GlobalRole(user.GlobalRole), domain.GlobalCreateProject, everyoneMayCreate(ctx, q)); v != nil {
			return v
		}
		if err := departmentExists(ctx, q, departmentID); err != nil {
			return err
		}
		owner, err := projectOwner(ctx, q, user, in.OwnerID, s.now())
		if err != nil {
			return err
		}
		id, err := q.InsertProjectFull(ctx, storedb.InsertProjectFullParams{
			Code: in.Code, Name: in.Name, OwnerID: owner.ID, Summary: in.Summary,
			DepartmentID: departmentID, StartsOn: starts, EndsOn: ends,
			Template: file.ID, Onboarding: in.Onboarding,
		})
		if err != nil {
			return err
		}
		member, err := q.InsertMember(ctx, storedb.InsertMemberParams{
			ProjectID: id, Kind: "human", UserID: &user.ID, Role: string(domain.RoleManager), Status: "active",
		})
		if err != nil {
			return err
		}
		var ownerMemberID uuid.UUID
		if owner.ID != user.ID {
			added, err := q.InsertMember(ctx, storedb.InsertMemberParams{
				ProjectID: id, Kind: "human", UserID: &owner.ID, Role: string(domain.RoleManager), Status: "active",
			})
			if err != nil {
				return err
			}
			ownerMemberID = added.ID
		}
		criteria := domain.ProjectCriteria(readGateMap(ctx, q))
		for _, phase := range domain.AllPhases() {
			spec, ok := file.Phase(string(phase))
			if !ok {
				return errors.New("template is missing " + string(phase))
			}
			cfg, err := q.InsertPhaseConfig(ctx, storedb.InsertPhaseConfigParams{
				ProjectID: id, Phase: string(phase), PassRule: spec.PassRule,
			})
			if err != nil {
				return err
			}
			for i, text := range criteria[string(phase)] {
				if err := q.InsertPhaseCriterion(ctx, storedb.InsertPhaseCriterionParams{
					PhaseConfigID: cfg.ID, Position: int32(i), Text: text,
				}); err != nil {
					return err
				}
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &id, Action: "project.created", ObjectType: "project", ObjectID: &id, Label: in.Code,
			Detail: map[string]any{"template": file.ID, "onboarding": in.Onboarding},
		}); err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &id, Action: "member.added", ObjectType: "member", ObjectID: &member.ID, Label: user.Name,
			Detail: map[string]any{"role": "manager"},
		}); err != nil {
			return err
		}
		if owner.ID != user.ID {
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &id, Action: "member.added", ObjectType: "member", ObjectID: &ownerMemberID, Label: owner.Name,
				Detail: map[string]any{"role": "manager"},
			}); err != nil {
				return err
			}
		}
		items, err := s.decorate(ctx, q, user.ID, domain.GlobalRole(user.GlobalRole), []listedProject{{ID: id, Role: string(domain.RoleManager)}}, nil)
		if err != nil {
			return err
		}
		out = items[0]
		return nil
	})
	return out, err
}

// ListProjects returns the projects the caller can see. status empty means every status.
// A normal user sees projects they belong to. A system administrator or a manager sees all.
func (s *Service) ListProjects(ctx context.Context, actor Actor, status string) (ProjectPage, error) {
	status = trim(status)
	if status != "" && !domain.ValidProjectStatus(status) {
		return ProjectPage{}, invalid("query.status", "status must be active, paused or closed")
	}
	if actor.Kind != KindHuman {
		return ProjectPage{}, ErrUnauthenticated
	}
	var out ProjectPage
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		user, err := activeUser(ctx, q, actor.UserID)
		if err != nil {
			return err
		}
		global := domain.GlobalRole(user.GlobalRole)
		rows, err := visibleProjects(ctx, q, actor.UserID, global)
		if err != nil {
			return err
		}
		items, err := s.decorate(ctx, q, actor.UserID, global, rows, nil)
		if err != nil {
			return err
		}
		if status != "" {
			filtered := make([]Project, 0, len(items))
			for _, item := range items {
				if item.Status == status {
					filtered = append(filtered, item)
				}
			}
			items = filtered
		}
		out = ProjectPage{Items: items, Total: len(items), AllowedActions: listActions(global, everyoneMayCreate(ctx, q))}
		return nil
	})
	if out.Items == nil {
		out.Items = []Project{}
	}
	if out.AllowedActions == nil {
		out.AllowedActions = []string{}
	}
	return out, err
}

// GetProject returns one project and the caller's role.
func (s *Service) GetProject(ctx context.Context, actor Actor, code string) (Project, error) {
	if actor.Kind != KindHuman && actor.Kind != KindAgent {
		return Project{}, ErrUnauthenticated
	}
	var out Project
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, code)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		out, err = s.projectDetails(ctx, q, actor, m)
		return err
	})
	return out, err
}

func (s *Service) projectDetails(ctx context.Context, q *storedb.Queries, actor Actor, m membership) (Project, error) {
	userID := actor.UserID
	if m.Agent {
		userID = uuid.Nil
	}
	items, err := s.decorate(ctx, q, userID, m.Global, []listedProject{{ID: m.Project.ID, Role: string(m.Role)}}, nil)
	if err != nil {
		return Project{}, err
	}
	out := items[0]
	if m.Agent {
		// Portfolio actions are for humans. Agents can only edit the profile, never the status.
		out.AllowedActions = []string{}
		if m.manageOrDelegated(m.AgentGrants.EditProject) == nil {
			out.AllowedActions = []string{"edit"}
		}
	}
	return out, nil
}

// UpdateProject renames a project. The code stays as it was.
func (s *Service) UpdateProject(ctx context.Context, actor Actor, code, name string) (Project, error) {
	name = trim(name)
	return s.PatchProject(ctx, actor, code, ProjectPatch{Name: &name})
}

// PatchProject changes the profile. A paused or closed project accepts a write only when
// this call sets the status back to active. That call may change the other fields too.
func (s *Service) PatchProject(ctx context.Context, actor Actor, code string, patch ProjectPatch) (Project, error) {
	if patch.Name == nil && patch.Summary == nil && patch.DepartmentID == nil && patch.OwnerID == nil && patch.StartsOn == nil && patch.EndsOn == nil && patch.Status == nil {
		return Project{}, invalid("body", "nothing to change")
	}
	if patch.Name != nil {
		name := trim(*patch.Name)
		if name == "" {
			return Project{}, invalid("body.name", "enter a name")
		}
		patch.Name = &name
	}
	if patch.Summary != nil {
		summary := trim(*patch.Summary)
		patch.Summary = &summary
	}
	var departmentID *uuid.UUID
	if patch.DepartmentID != nil && trim(*patch.DepartmentID) != "" {
		id, err := uuid.Parse(trim(*patch.DepartmentID))
		if err != nil {
			return Project{}, invalid("body.departmentId", "unknown department")
		}
		departmentID = &id
	}
	var starts, ends *time.Time
	if patch.StartsOn != nil && trim(*patch.StartsOn) != "" {
		day, err := s.optionalDate(*patch.StartsOn, "body.startsOn")
		if err != nil {
			return Project{}, err
		}
		starts = day
	}
	if patch.EndsOn != nil && trim(*patch.EndsOn) != "" {
		day, err := s.optionalDate(*patch.EndsOn, "body.endsOn")
		if err != nil {
			return Project{}, err
		}
		ends = day
	}
	if patch.Status != nil {
		status := trim(*patch.Status)
		if !domain.ValidProjectStatus(status) {
			return Project{}, invalid("body.status", "status must be active, paused or closed")
		}
		patch.Status = &status
	}
	var requestedOwner *uuid.UUID
	if patch.OwnerID != nil {
		id, err := uuid.Parse(trim(*patch.OwnerID))
		if err != nil {
			return Project{}, invalid("body.ownerId", "pick an active project manager")
		}
		requestedOwner = &id
	}
	var out Project
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, code)
		if err != nil {
			return err
		}
		if m.Agent {
			if patch.Status != nil || patch.OwnerID != nil || patch.DepartmentID != nil {
				return forbid("only a person can change ownership, department or status")
			}
			if err := m.manageOrDelegated(m.AgentGrants.EditProject); err != nil {
				return err
			}
		} else if err := m.permit(domain.ActionManage, false); err != nil {
			return err
		}
		row, err := q.LockProject(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		nextStatus := row.Status
		if patch.Status != nil {
			nextStatus = *patch.Status
		}
		if nextStatus != row.Status {
			if v := domain.CanSetProjectStatus(row.Status, nextStatus); v != nil {
				return v
			}
		}
		nextName, nextSummary := row.Name, row.Summary
		nextDepartment, nextStarts, nextEnds := row.DepartmentID, row.StartsOn, row.EndsOn
		nextOwner, ownerName := row.OwnerID, ""
		ownerChanged := false
		if requestedOwner != nil && *requestedOwner != row.OwnerID {
			person, err := activeProjectManager(ctx, q, row.ID, *requestedOwner, s.now())
			if err != nil {
				return err
			}
			nextOwner = person.ID
			ownerName = person.Name
			ownerChanged = true
		}
		if patch.Name != nil {
			nextName = *patch.Name
		}
		if patch.Summary != nil {
			nextSummary = *patch.Summary
		}
		if patch.DepartmentID != nil {
			if err := departmentExists(ctx, q, departmentID); err != nil {
				return err
			}
			nextDepartment = departmentID
		}
		if patch.StartsOn != nil {
			nextStarts = starts
		}
		if patch.EndsOn != nil {
			nextEnds = ends
		}
		if dateBefore(nextEnds, nextStarts) {
			return invalid("body.endsOn", "the end date is before the start date")
		}
		changed := nextName != row.Name || nextSummary != row.Summary || !sameID(nextDepartment, row.DepartmentID) || !sameCalendarDay(nextStarts, row.StartsOn) || !sameCalendarDay(nextEnds, row.EndsOn)
		statusChanged := nextStatus != row.Status
		// A paused or closed project rejects content writes. Reopening to active
		// may change other fields in the same request. Closing a paused project may not.
		// Changing the owner is a content write, so a paused project cannot do it on the way to closed.
		reopening := nextStatus == domain.ProjectActive
		closingFromPause := row.Status == domain.ProjectPaused && nextStatus == domain.ProjectClosed && !changed && !ownerChanged
		if v := domain.ProjectAcceptsWrite(row.Status); v != nil && !reopening && !closingFromPause && (changed || ownerChanged || statusChanged) {
			return v
		}
		if changed || ownerChanged || statusChanged {
			if _, err := q.UpdateProjectProfile(ctx, storedb.UpdateProjectProfileParams{
				Name: nextName, Summary: nextSummary, Status: nextStatus,
				DepartmentID: nextDepartment, StartsOn: nextStarts, EndsOn: nextEnds,
				OwnerID: nextOwner, ID: row.ID,
			}); err != nil {
				return err
			}
		}
		if changed {
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &row.ID, Action: "project.updated", ObjectType: "project", ObjectID: &row.ID, Label: row.Code,
				Detail: map[string]any{"name": nextName},
			}); err != nil {
				return err
			}
		}
		if ownerChanged {
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &row.ID, Action: "project.owner_changed", ObjectType: "project", ObjectID: &row.ID, Label: ownerName,
			}); err != nil {
				return err
			}
		}
		if statusChanged {
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &row.ID, Action: "project.status_changed", ObjectType: "project", ObjectID: &row.ID, Label: nextStatus,
				Detail: map[string]any{"from": row.Status, "to": nextStatus},
			}); err != nil {
				return err
			}
		}
		out, err = s.projectDetails(ctx, q, actor, m)
		return err
	})
	return out, err
}

func optionalUUID(value, location string) (*uuid.UUID, error) {
	value = trim(value)
	if value == "" {
		return nil, nil
	}
	id, err := uuid.Parse(value)
	if err != nil {
		return nil, invalid(location, "unknown department")
	}
	return &id, nil
}

func (s *Service) optionalDate(value, location string) (*time.Time, error) {
	value = trim(value)
	if value == "" {
		return nil, nil
	}
	day, err := s.parseDate(value)
	if err != nil {
		return nil, invalid(location, "use YYYY-MM-DD")
	}
	return &day, nil
}

func projectOwner(ctx context.Context, q *storedb.Queries, caller storedb.User, ownerID string, now time.Time) (storedb.User, error) {
	ownerID = trim(ownerID)
	if ownerID == "" || ownerID == caller.ID.String() {
		return caller, nil
	}
	id, err := uuid.Parse(ownerID)
	if err != nil {
		return storedb.User{}, invalid("body.ownerId", "pick someone who is active")
	}
	picked, err := q.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.User{}, invalid("body.ownerId", "pick someone who is active")
	}
	if err != nil {
		return storedb.User{}, err
	}
	if !onDuty(picked, now) {
		return storedb.User{}, invalid("body.ownerId", "pick someone who is active")
	}
	return picked, nil
}

func activeProjectManager(ctx context.Context, q *storedb.Queries, projectID, userID uuid.UUID, now time.Time) (storedb.User, error) {
	member, err := q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: projectID, UserID: &userID})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && member.Role != string(domain.RoleManager) {
		if err == nil || errors.Is(err, pgx.ErrNoRows) {
			return storedb.User{}, invalid("body.ownerId", "pick an active project manager")
		}
	}
	if err != nil {
		return storedb.User{}, err
	}
	user, err := q.GetUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !onDuty(user, now) {
		if err == nil || errors.Is(err, pgx.ErrNoRows) {
			return storedb.User{}, invalid("body.ownerId", "pick an active project manager")
		}
	}
	if err != nil {
		return storedb.User{}, err
	}
	return user, nil
}

func onDuty(user storedb.User, now time.Time) bool {
	if user.Status != "active" {
		return false
	}
	return user.LockedUntil == nil || !user.LockedUntil.After(now)
}

func departmentExists(ctx context.Context, q *storedb.Queries, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	if _, err := q.GetDepartment(ctx, *id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("body.departmentId", "unknown department")
		}
		return err
	}
	return nil
}

func sameCalendarDay(a, b *time.Time) bool {
	return formatDate(a) == formatDate(b)
}

func dateBefore(day, other *time.Time) bool {
	left, right := formatDate(day), formatDate(other)
	return left != "" && right != "" && left < right
}

// ListMembers returns people and AI agents on the project.
func (s *Service) ListMembers(ctx context.Context, actor Actor, code string) (Page[Member], error) {
	var out Page[Member]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, code)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListProjectMembers(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		items := make([]Member, 0, len(rows))
		for _, row := range rows {
			items = append(items, memberFromRow(row))
		}
		out = Page[Member]{Items: items, Total: len(items)}
		return nil
	})
	return out, err
}

// AddMember adds a person by username or email. AI members are created with an agent.
func (s *Service) AddMember(ctx context.Context, actor Actor, code, login, role string) (Member, error) {
	login = strings.ToLower(trim(login))
	role = trim(role)
	if !domain.Role(role).Valid() {
		return Member{}, invalid("body.role", "unknown role")
	}
	var out Member
	err := s.tx(ctx, map[string]string{"member_human_key": "body.email"}, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, code)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionManage, false); err != nil {
			return err
		}
		if _, err := q.LockProject(ctx, m.Project.ID); err != nil {
			return err
		}
		user, err := q.GetUserByLogin(ctx, login)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && user.Status != "active" {
			if err == nil || errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
		}
		if err != nil {
			return err
		}
		row, err := q.InsertMember(ctx, storedb.InsertMemberParams{
			ProjectID: m.Project.ID, Kind: "human", UserID: &user.ID, Role: role, Status: "active",
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "member.added", ObjectType: "member", ObjectID: &row.ID, Label: user.Name,
			Detail: map[string]any{"role": role},
		}); err != nil {
			return err
		}
		out = Member{ID: row.ID, Kind: row.Kind, Role: row.Role, Status: row.Status, Name: user.Name, Username: user.Username, Email: user.Email, UserID: row.UserID}
		return nil
	})
	return out, err
}

// UpdateMember changes a member's role or status. The last active human manager stays.
func (s *Service) UpdateMember(ctx context.Context, actor Actor, code string, memberID uuid.UUID, role, status string) (Member, error) {
	role, status = trim(role), trim(status)
	if !domain.Role(role).Valid() {
		return Member{}, invalid("body.role", "unknown role")
	}
	if status != "active" && status != "disabled" {
		return Member{}, invalid("body.status", "status must be active or disabled")
	}
	var out Member
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, code)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionManage, false); err != nil {
			return err
		}
		if _, err := q.LockProject(ctx, m.Project.ID); err != nil {
			return err
		}
		row, err := q.LockMember(ctx, storedb.LockMemberParams{ID: memberID, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return s.applyMemberChange(ctx, q, actor, m.Project.ID, row, role, status, &out)
	})
	return out, err
}

func (s *Service) applyMemberChange(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, row storedb.Member, role, status string, out *Member) error {
	tokenEnabled := true
	agentName := ""
	if row.Kind == "agent" {
		agent, err := q.GetAgentInProject(ctx, storedb.GetAgentInProjectParams{ID: *row.AgentID, ProjectID: projectID})
		if err != nil {
			return err
		}
		tokenEnabled = agent.Enabled
		agentName = agent.Name
	}
	if v := domain.CanRestoreAgent(row.Kind, status == "active" && row.Status != "active", tokenEnabled); v != nil {
		return v
	}
	if err := s.keepManager(ctx, q, projectID, row, role, status); err != nil {
		return err
	}
	updated, err := q.UpdateMember(ctx, storedb.UpdateMemberParams{
		ID: row.ID, ProjectID: projectID, Role: role, Status: status,
	})
	if err != nil {
		return err
	}
	if err := s.recomputeProjectReviews(ctx, q, actor, projectID); err != nil {
		return err
	}
	label := role
	if row.Kind == "human" && row.UserID != nil {
		person, err := q.GetUser(ctx, *row.UserID)
		if err != nil {
			return err
		}
		label = person.Name
	}
	if row.Kind == "agent" && agentName != "" {
		label = agentName
	}
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &projectID, Action: "member.updated", ObjectType: "member", ObjectID: &row.ID, Label: label,
		Detail: map[string]any{
			"before": map[string]any{"role": row.Role, "status": row.Status},
			"after":  map[string]any{"role": role, "status": status},
		},
	}); err != nil {
		return err
	}
	*out = Member{ID: updated.ID, Kind: updated.Kind, Role: updated.Role, Status: updated.Status, UserID: updated.UserID, AgentID: updated.AgentID}
	return nil
}

func (s *Service) keepManager(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, row storedb.Member, role, status string) error {
	if row.Kind != "human" || row.UserID == nil {
		return nil
	}
	user, err := q.GetUser(ctx, *row.UserID)
	if err != nil {
		return err
	}
	was := row.Role == string(domain.RoleManager) && row.Status == "active" && user.Status == "active"
	will := role == string(domain.RoleManager) && status == "active" && user.Status == "active"
	n, err := q.CountActiveHumanManagers(ctx, projectID)
	if err != nil {
		return err
	}
	if v := domain.KeepLastManager(int(n), was && !will); v != nil {
		return v
	}
	return nil
}

// ListPhaseConfigs returns the six phase configurations.
func (s *Service) ListPhaseConfigs(ctx context.Context, actor Actor, code string) ([]PhaseConfig, error) {
	var out []PhaseConfig
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, code)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		out, err = s.phaseConfigs(ctx, q, m.Project.ID)
		return err
	})
	return listOf(out), err
}

// UpdatePhaseConfig replaces approvers and criteria and may change the pass rule.
func (s *Service) UpdatePhaseConfig(ctx context.Context, actor Actor, code, phase string, passRule string, criteria []string, approverIDs []uuid.UUID) (PhaseConfig, error) {
	phase = trim(phase)
	passRule = trim(passRule)
	if !domain.Phase(phase).Valid() {
		return PhaseConfig{}, invalid("path.phase", "unknown phase")
	}
	if !domain.PassRule(passRule).Valid() {
		return PhaseConfig{}, invalid("body.passRule", "pass rule must be all or any")
	}
	clean := make([]string, 0, len(criteria))
	for _, item := range criteria {
		item = trim(item)
		if item == "" {
			return PhaseConfig{}, invalid("body.criteria", "a criterion cannot be blank")
		}
		clean = append(clean, item)
	}
	var out PhaseConfig
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, code)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionManage, false); err != nil {
			return err
		}
		cfg, err := q.LockPhaseConfig(ctx, storedb.LockPhaseConfigParams{ProjectID: m.Project.ID, Phase: phase})
		if err != nil {
			return err
		}
		before, err := s.phaseConfigs(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		var previous PhaseConfig
		for _, item := range before {
			if item.Phase == phase {
				previous = item
			}
		}
		for i, userID := range approverIDs {
			member, err := q.GetHumanMemberAnyStatus(ctx, storedb.GetHumanMemberAnyStatusParams{ProjectID: m.Project.ID, UserID: &userID})
			user, uerr := q.GetUser(ctx, userID)
			if errors.Is(err, pgx.ErrNoRows) || uerr != nil && errors.Is(uerr, pgx.ErrNoRows) {
				return invalid("body.approvers", "approver "+userID.String()+" is not a human member")
			}
			if err != nil {
				return err
			}
			if uerr != nil {
				return uerr
			}
			if !domain.ApproverAllowed(domain.Role(member.Role), member.Status == "active" && user.Status == "active") {
				return invalid("body.approvers", accountLabel(user.Username, user.Email)+" cannot be an approver")
			}
			_ = i
		}
		if err := q.DeletePhaseApprovers(ctx, cfg.ID); err != nil {
			return err
		}
		if err := q.DeletePhaseCriteria(ctx, cfg.ID); err != nil {
			return err
		}
		if err := q.SetPassRule(ctx, storedb.SetPassRuleParams{ID: cfg.ID, PassRule: passRule}); err != nil {
			return err
		}
		for i, text := range clean {
			if err := q.InsertPhaseCriterion(ctx, storedb.InsertPhaseCriterionParams{
				PhaseConfigID: cfg.ID, Position: int32(i), Text: text,
			}); err != nil {
				return err
			}
		}
		for _, userID := range approverIDs {
			if err := q.InsertPhaseApprover(ctx, storedb.InsertPhaseApproverParams{PhaseConfigID: cfg.ID, UserID: userID}); err != nil {
				return err
			}
		}
		if err := s.recomputeProjectReviews(ctx, q, actor, m.Project.ID); err != nil {
			return err
		}
		afterIDs := make([]string, 0, len(approverIDs))
		for _, id := range approverIDs {
			afterIDs = append(afterIDs, id.String())
		}
		beforeIDs := make([]string, 0, len(previous.Approvers))
		for _, member := range previous.Approvers {
			if member.UserID != nil {
				beforeIDs = append(beforeIDs, member.UserID.String())
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "phase_config.updated", ObjectType: "phase_config", ObjectID: &cfg.ID, Label: phase,
			Detail: map[string]any{
				"before": map[string]any{"passRule": previous.PassRule, "criteria": previous.Criteria, "approvers": beforeIDs},
				"after":  map[string]any{"passRule": passRule, "criteria": clean, "approvers": afterIDs},
			},
		}); err != nil {
			return err
		}
		configs, err := s.phaseConfigs(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		for _, item := range configs {
			if item.Phase == phase {
				out = item
			}
		}
		return nil
	})
	return out, err
}

func (s *Service) phaseConfigs(ctx context.Context, q *storedb.Queries, projectID uuid.UUID) ([]PhaseConfig, error) {
	configs, err := q.ListPhaseConfigs(ctx, projectID)
	if err != nil {
		return nil, err
	}
	criteria, err := q.ListPhaseCriteria(ctx, projectID)
	if err != nil {
		return nil, err
	}
	approvers, err := q.ListPhaseApproverRows(ctx, projectID)
	if err != nil {
		return nil, err
	}
	byPhase := map[string]PhaseConfig{}
	for _, phase := range domain.AllPhases() {
		byPhase[string(phase)] = PhaseConfig{Phase: string(phase), PassRule: string(domain.PassAll), Criteria: []string{}, Approvers: []Member{}}
	}
	for _, cfg := range configs {
		item := byPhase[cfg.Phase]
		item.PassRule = cfg.PassRule
		byPhase[cfg.Phase] = item
	}
	for _, row := range criteria {
		item := byPhase[row.Phase]
		item.Criteria = append(item.Criteria, row.Text)
		byPhase[row.Phase] = item
	}
	for _, row := range approvers {
		item := byPhase[row.Phase]
		id := row.UserID
		item.Approvers = append(item.Approvers, Member{
			ID: row.MemberID, Kind: "human", Role: row.Role, Name: row.Name, Username: row.Username, Email: row.Email, UserID: &id, Status: "active",
		})
		byPhase[row.Phase] = item
	}
	out := make([]PhaseConfig, 0, len(domain.AllPhases()))
	for _, phase := range domain.AllPhases() {
		out = append(out, byPhase[string(phase)])
	}
	return out, nil
}

func memberFromRow(row storedb.ListProjectMembersRow) Member {
	return Member{
		ID: row.ID, Kind: row.Kind, Role: row.Role, Status: row.Status, Name: row.DisplayName,
		Username: row.Username, Email: row.Email, OwnerName: row.OwnerName, UserID: row.UserID, AgentID: row.AgentID,
		AgentKind: row.AgentKind, LastUsedAt: row.LastUsedAt,
	}
}
