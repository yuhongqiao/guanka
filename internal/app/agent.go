package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// AgentInput creates an AI agent and its project member.
type AgentInput struct {
	Name    string
	Kind    string
	Role    string
	OwnerID *uuid.UUID
}

// CreateAgent creates an agent, its member, and a token that is returned once.
func (s *Service) CreateAgent(ctx context.Context, actor Actor, project string, in AgentInput, publicURL string) (CreatedAgent, error) {
	in.Name = trim(in.Name)
	in.Kind = trim(in.Kind)
	in.Role = trim(in.Role)
	if in.Name == "" {
		return CreatedAgent{}, invalid("body.name", "enter a name")
	}
	if in.Kind == "" {
		in.Kind = "claude"
	}
	if in.Kind != "claude" && in.Kind != "codex" && in.Kind != "other" {
		return CreatedAgent{}, invalid("body.kind", "kind must be claude, codex or other")
	}
	if in.Role == "" {
		in.Role = string(domain.RoleDeveloper)
	}
	if !domain.Role(in.Role).Valid() {
		return CreatedAgent{}, invalid("body.role", "unknown role")
	}
	var out CreatedAgent
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionManage, false); err != nil {
			return err
		}
		if _, err := q.LockProject(ctx, m.Project.ID); err != nil {
			return err
		}
		ownerID := actor.UserID
		if in.OwnerID != nil {
			ownerID = *in.OwnerID
		}
		owner, err := q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: m.Project.ID, UserID: &ownerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("body.ownerId", "the owner must be an active human member")
		}
		if err != nil {
			return err
		}
		if owner.Role != string(domain.RoleManager) && owner.Role != string(domain.RoleDeveloper) && owner.Role != string(domain.RoleTester) {
			return invalid("body.ownerId", "the owner must be a manager, developer or tester")
		}
		token, hash, err := newAgentToken()
		if err != nil {
			return err
		}
		agent, err := q.InsertAgentRow(ctx, storedb.InsertAgentRowParams{
			ProjectID: m.Project.ID, Name: in.Name, Kind: in.Kind, OwnerID: ownerID, TokenHash: hash,
		})
		if err != nil {
			return err
		}
		member, err := q.InsertMember(ctx, storedb.InsertMemberParams{
			ProjectID: m.Project.ID, Kind: "agent", AgentID: &agent.ID, Role: in.Role, Status: "active",
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "agent.created", ObjectType: "agent", ObjectID: &agent.ID, Label: in.Name,
			Detail: map[string]any{"role": in.Role, "kind": in.Kind},
		}); err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "member.added", ObjectType: "member", ObjectID: &member.ID, Label: in.Name,
			Detail: map[string]any{"role": in.Role, "kind": "agent"},
		}); err != nil {
			return err
		}
		ownerUser, err := q.GetUser(ctx, ownerID)
		if err != nil {
			return err
		}
		snippet, _ := json.MarshalIndent(map[string]any{
			"mcpServers": map[string]any{
				"guanka": map[string]any{
					"type": "http",
					"url":  publicURL + "/mcp",
					"headers": map[string]string{
						"Authorization": "Bearer ${GUANKA_TOKEN}",
					},
				},
			},
		}, "", "  ")
		out = CreatedAgent{
			Token: token, MCPJSON: string(snippet),
			Agent: AIAgent{
				ID: agent.ID, Name: agent.Name, Kind: agent.Kind, Role: in.Role, Enabled: true,
				OwnerName: ownerUser.Name, MemberID: member.ID,
			},
		}
		return nil
	})
	return out, err
}

// ListAgents returns the project's agents. Only a manager may call it.
func (s *Service) ListAgents(ctx context.Context, actor Actor, project string) (Page[AIAgent], error) {
	var out Page[AIAgent]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.permit(domain.ActionManage, false); err != nil {
			return err
		}
		rows, err := q.ListAgents(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		active, err := q.ListActiveAgentMembers(ctx, storedb.ListActiveAgentMembersParams{ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		live := make(map[uuid.UUID]domain.MemberGrants, len(active))
		for _, row := range active {
			agent := membership{Project: m.Project, Member: row.Member, Role: domain.Role(row.Member.Role), Agent: true, AgentGrants: liveGrants(row)}
			live[row.Member.ID] = agent.effectiveGrants()
		}
		items := make([]AIAgent, 0, len(rows))
		for _, row := range rows {
			memberID := uuid.Nil
			if row.MemberID != nil {
				memberID = *row.MemberID
			}
			role := ""
			if row.Role != nil {
				role = *row.Role
			}
			effective := live[memberID]
			items = append(items, AIAgent{
				EffectiveGrants: &effective,
				Grants: &domain.MemberGrants{
					CreateUsers: row.CreateUsers, AddMembers: row.CanAddMembers,
					EditRoles: row.CanEditRoles, RemoveMembers: row.CanRemoveMembers,
					CancelTasks: row.CanCancelTasks, CloseBugs: row.CanCloseBugs, ImportBugs: row.CanImportBugs,
					EditProject:        row.CanEditProject,
					ManageVersions:     row.CanManageVersions,
					ManageSprints:      row.CanManageSprints,
					EditEnvironments:   row.CanEditEnvironments,
					AddDecisions:       row.CanAddDecisions,
					CreateBaselines:    row.CanCreateBaselines,
					ManageMilestones:   row.CanManageMilestones,
					WithdrawReviews:    row.CanWithdrawReviews,
					CloseRequirements:  row.CanCloseRequirements,
					DeleteRequirements: row.CanDeleteRequirements,
					DeleteBugs:         row.CanDeleteBugs,
					DeleteBugModules:   row.CanDeleteBugModules,
					DeleteAttachments:  row.CanDeleteAttachments,
					DeletePlanLines:    row.CanDeletePlanLines,
					DeleteMilestones:   row.CanDeleteMilestones,
					EditDepartments:    row.CanEditDepartments,
					DeleteDepartments:  row.CanDeleteDepartments,
					DisableUsers:       row.CanDisableUsers,
					EditUsers:          row.CanEditUsers,
				},
				ID: row.ID, Name: row.Name, Kind: row.Kind, Role: role, Enabled: row.Enabled,
				OwnerName: row.OwnerName, LastUsedAt: row.LastUsedAt, MemberID: memberID,
			})
		}
		out = Page[AIAgent]{Items: items, Total: len(items)}
		return nil
	})
	return out, err
}

// RevokeAgent disables the agent and its member. It cannot be undone.
func (s *Service) RevokeAgent(ctx context.Context, actor Actor, project string, agentID uuid.UUID) error {
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionManage, false); err != nil {
			return err
		}
		if _, err = q.LockProject(ctx, m.Project.ID); err != nil {
			return err
		}
		agent, err := q.GetAgentInProject(ctx, storedb.GetAgentInProjectParams{ID: agentID, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !agent.Enabled {
			return statusNot("this agent is already revoked")
		}
		if err := q.DisableAgent(ctx, storedb.DisableAgentParams{ID: agentID, ProjectID: m.Project.ID}); err != nil {
			return err
		}
		if err := q.DisableAgentMember(ctx, storedb.DisableAgentMemberParams{ProjectID: m.Project.ID, AgentID: &agentID}); err != nil {
			return err
		}
		return s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "agent.revoked", ObjectType: "agent", ObjectID: &agentID, Label: agent.Name,
		})
	})
}

// AuthenticateAgent checks a bearer token and the per-token rate limit.
// A revoked, disabled or owner-disabled token is unauthenticated.
func (s *Service) AuthenticateAgent(ctx context.Context, token string) (Actor, string, error) {
	if !validAgentToken(token) {
		return Actor{}, "", ErrUnauthenticated
	}
	sum := sha256.Sum256([]byte(token))
	if !s.mcpLimit.allow(hex.EncodeToString(sum[:])) {
		return Actor{}, "", ErrRateLimited
	}
	row, err := storedb.New(s.pool).GetAgentByToken(ctx, sum[:])
	if errors.Is(err, pgx.ErrNoRows) {
		return Actor{}, "", ErrUnauthenticated
	}
	if err != nil {
		return Actor{}, "", err
	}
	return Agent(row.ID, row.OwnerID, SourceMCP), row.ProjectCode, nil
}

// NoteAgentUse records that a token was used, at most once a minute.
func (s *Service) NoteAgentUse(ctx context.Context, agentID uuid.UUID) error {
	now := s.Now()
	threshold := now.Add(-time.Minute)
	return storedb.New(s.pool).TouchAgentUsed(ctx, storedb.TouchAgentUsedParams{
		ID: agentID, LastUsedAt: &now, LastUsedAt_2: &threshold,
	})
}

func validAgentToken(token string) bool {
	const prefix = "gk_"
	if !strings.HasPrefix(token, prefix) {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(token[len(prefix):])
	return err == nil && len(raw) == 32
}

func newAgentToken() (string, []byte, error) {
	token, raw, err := newSecret()
	if err != nil {
		return "", nil, err
	}
	_ = raw
	full := "gk_" + token
	sum := sha256.Sum256([]byte(full))
	return full, sum[:], nil
}
