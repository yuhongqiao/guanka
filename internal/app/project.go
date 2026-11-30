package app

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// CreateProject makes the caller the project manager and writes the six default phase configs.
func (s *Service) CreateProject(ctx context.Context, actor Actor, code, name string) (Project, error) {
	code, name = trim(code), trim(name)
	if !projectCodePattern.MatchString(code) {
		return Project{}, invalid("body.code", "use 2 to 32 characters: a lower-case letter, then letters, digits or hyphens")
	}
	if name == "" {
		return Project{}, invalid("body.name", "enter a name")
	}
	if actor.Kind != KindHuman {
		return Project{}, ErrUnauthenticated
	}
	var out Project
	err := s.tx(ctx, map[string]string{"project_code_unique": "body.code"}, func(q *storedb.Queries) error {
		user, err := q.GetUser(ctx, actor.UserID)
		if err != nil || user.Status != "active" {
			if errors.Is(err, pgx.ErrNoRows) || err == nil {
				return ErrUnauthenticated
			}
			return err
		}
		if v := domain.AllowGlobal(domain.GlobalRole(user.GlobalRole), domain.GlobalCreateProject, everyoneMayCreate(ctx, q)); v != nil {
			return v
		}
		id, err := q.InsertProject(ctx, storedb.InsertProjectParams{Code: code, Name: name, OwnerID: user.ID})
		if err != nil {
			return err
		}
		member, err := q.InsertMember(ctx, storedb.InsertMemberParams{
			ProjectID: id, Kind: "human", UserID: &user.ID, Role: string(domain.RoleManager), Status: "active",
		})
		if err != nil {
			return err
		}
		for _, phase := range domain.AllPhases() {
			cfg, err := q.InsertPhaseConfig(ctx, storedb.InsertPhaseConfigParams{
				ProjectID: id, Phase: string(phase), PassRule: string(domain.PassAll),
			})
			if err != nil {
				return err
			}
			for i, text := range defaultCriteria[phase] {
				if err := q.InsertPhaseCriterion(ctx, storedb.InsertPhaseCriterionParams{
					PhaseConfigID: cfg.ID, Position: int32(i), Text: text,
				}); err != nil {
					return err
				}
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &id, Action: "project.created", ObjectType: "project", ObjectID: &id, Label: code,
		}); err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &id, Action: "member.added", ObjectType: "member", ObjectID: &member.ID, Label: user.Name,
			Detail: map[string]any{"role": "manager"},
		}); err != nil {
			return err
		}
		out, err = s.presentProject(ctx, q, id, code, name, string(domain.RoleManager), user.ID)
		return err
	})
	return out, err
}

// ListProjects returns the projects the caller belongs to.
func (s *Service) ListProjects(ctx context.Context, actor Actor) (Page[Project], error) {
	if actor.Kind != KindHuman {
		return Page[Project]{}, ErrUnauthenticated
	}
	var out Page[Project]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		user, err := q.GetUser(ctx, actor.UserID)
		if err != nil || user.Status != "active" {
			if errors.Is(err, pgx.ErrNoRows) || err == nil {
				return ErrUnauthenticated
			}
			return err
		}
		items := make([]Project, 0)
		if domain.AllowGlobal(domain.GlobalRole(user.GlobalRole), domain.GlobalViewAllProjects, false) == nil {
			id := actor.UserID
			rows, err := q.ListAllProjects(ctx, &id)
			if err != nil {
				return err
			}
			for _, row := range rows {
				item, err := s.presentProject(ctx, q, row.ID, row.Code, row.Name, row.Role, row.OwnerID)
				if err != nil {
					return err
				}
				items = append(items, item)
			}
		} else {
			rows, err := q.ListProjectsForUser(ctx, &actor.UserID)
			if err != nil {
				return err
			}
			for _, row := range rows {
				item, err := s.presentProject(ctx, q, row.ID, row.Code, row.Name, row.Role, row.OwnerID)
				if err != nil {
					return err
				}
				items = append(items, item)
			}
		}
		out = Page[Project]{Items: items, Total: len(items)}
		return nil
	})
	return out, err
}

// GetProject returns one project and the caller's role.
func (s *Service) GetProject(ctx context.Context, actor Actor, code string) (Project, error) {
	var out Project
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, code)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		out, err = s.presentProject(ctx, q, m.Project.ID, m.Project.Code, m.Project.Name, string(m.Role), m.Project.OwnerID)
		return err
	})
	return out, err
}

// UpdateProject renames a project. The code stays as it was.
func (s *Service) UpdateProject(ctx context.Context, actor Actor, code, name string) (Project, error) {
	name = trim(name)
	if name == "" {
		return Project{}, invalid("body.name", "enter a name")
	}
	var out Project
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
		row, err := q.UpdateProjectName(ctx, storedb.UpdateProjectNameParams{ID: m.Project.ID, Name: name})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "project.updated", ObjectType: "project", ObjectID: &m.Project.ID, Label: code,
			Detail: map[string]any{"name": name},
		}); err != nil {
			return err
		}
		out, err = s.presentProject(ctx, q, row.ID, row.Code, row.Name, string(m.Role), row.OwnerID)
		return err
	})
	return out, err
}

func (s *Service) presentProject(ctx context.Context, q *storedb.Queries, id uuid.UUID, code, name, role string, ownerID uuid.UUID) (Project, error) {
	user, err := q.GetUser(ctx, ownerID)
	if err != nil {
		return Project{}, err
	}
	phase, err := s.defaultVersionPhase(ctx, q, id)
	if err != nil {
		return Project{}, err
	}
	return Project{
		ID: id, Code: code, Name: name, MyRole: role,
		OwnerName: user.Name, CurrentPhase: phase,
	}, nil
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

// AddMember adds a person by email. AI members are created with an agent.
func (s *Service) AddMember(ctx context.Context, actor Actor, code, email, role string) (Member, error) {
	email = strings.ToLower(trim(email))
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
		user, err := q.GetUserByEmail(ctx, email)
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
			ProjectID: &m.Project.ID, Action: "member.added", ObjectType: "member", ObjectID: &row.ID, Label: email,
			Detail: map[string]any{"role": role},
		}); err != nil {
			return err
		}
		out = Member{ID: row.ID, Kind: row.Kind, Role: row.Role, Status: row.Status, Name: user.Name, Email: user.Email, UserID: row.UserID}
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
		tokenEnabled := true
		if row.Kind == "agent" {
			agent, err := q.GetAgentInProject(ctx, storedb.GetAgentInProjectParams{ID: *row.AgentID, ProjectID: m.Project.ID})
			if err != nil {
				return err
			}
			tokenEnabled = agent.Enabled
		}
		if v := domain.CanRestoreAgent(row.Kind, status == "active" && row.Status != "active", tokenEnabled); v != nil {
			return v
		}
		if err := s.keepManager(ctx, q, m.Project.ID, row, role, status); err != nil {
			return err
		}
		updated, err := q.UpdateMember(ctx, storedb.UpdateMemberParams{
			ID: row.ID, ProjectID: m.Project.ID, Role: role, Status: status,
		})
		if err != nil {
			return err
		}
		if err := s.recomputeProjectReviews(ctx, q, actor, m.Project.ID); err != nil {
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
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "member.updated", ObjectType: "member", ObjectID: &row.ID, Label: label,
			Detail: map[string]any{
				"before": map[string]any{"role": row.Role, "status": row.Status},
				"after":  map[string]any{"role": role, "status": status},
			},
		}); err != nil {
			return err
		}
		out = Member{ID: updated.ID, Kind: updated.Kind, Role: updated.Role, Status: updated.Status, UserID: updated.UserID, AgentID: updated.AgentID}
		return nil
	})
	return out, err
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
				return invalid("body.approvers", user.Email+" cannot be an approver")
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
		item.Approvers = append(item.Approvers, Member{Kind: "human", Name: row.Name, Email: row.Email, UserID: &id, Status: "active"})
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
		Email: row.Email, OwnerName: row.OwnerName, UserID: row.UserID, AgentID: row.AgentID,
		AgentKind: row.AgentKind, LastUsedAt: row.LastUsedAt,
	}
}
