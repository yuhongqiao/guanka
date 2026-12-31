package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// Environment is one place a version can be deployed.
type Environment struct {
	ID              uuid.UUID    `json:"id"`
	Name            string       `json:"name"`
	Purpose         string       `json:"purpose"`
	URL             string       `json:"url"`
	Note            string       `json:"note"`
	DeployedVersion string       `json:"deployedVersion,omitempty"`
	DeployedCommit  string       `json:"deployedCommit,omitempty"`
	OwnerID         *uuid.UUID   `json:"ownerId,omitempty"`
	OwnerName       string       `json:"ownerName,omitempty"`
	LastDeployedAt  string       `json:"lastDeployedAt,omitempty"`
	LastResult      string       `json:"lastResult,omitempty"`
	Credentials     []Credential `json:"credentials"`
	RowVersion      int          `json:"rowVersion"`
	AllowedActions  []string     `json:"allowedActions"`
}

// EnvironmentInput creates an environment.
type EnvironmentInput struct {
	Name    string
	Purpose string
	URL     string
	Note    string
	OwnerID *uuid.UUID
}

// EnvironmentPatch changes an environment. It does not change the current deployment.
type EnvironmentPatch struct {
	Name       *string
	Purpose    *string
	URL        *string
	Note       *string
	OwnerID    *uuid.UUID
	ClearOwner bool
	RowVersion int
}

// ListEnvironments returns the project's environments, each with its secrets' names and the latest release.
func (s *Service) ListEnvironments(ctx context.Context, actor Actor, project string) (Page[Environment], error) {
	var out Page[Environment]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListEnvironments(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		latest, err := q.ListLatestDeployments(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		last := map[uuid.UUID]storedb.ListLatestDeploymentsRow{}
		for _, row := range latest {
			last[row.EnvironmentID] = row
		}
		creds, err := s.projectCredentials(ctx, q, m, nil, nil)
		if err != nil {
			return err
		}
		byEnv := map[uuid.UUID][]Credential{}
		for _, cred := range creds {
			if cred.EnvironmentID != nil {
				byEnv[*cred.EnvironmentID] = append(byEnv[*cred.EnvironmentID], cred)
			}
		}
		items := make([]Environment, 0, len(rows))
		for _, row := range rows {
			item := environmentFrom(row.ID, row.Name, row.Purpose, row.Url, row.Note, row.DeployedVersionCode, row.DeployedCommit, row.OwnerName, row.OwnerID, row.Version, byEnv[row.ID], last[row.ID], m, s.Now().Location())
			items = append(items, item)
		}
		out = Page[Environment]{Items: items, Total: len(items)}
		return nil
	})
	if out.Items == nil {
		out.Items = []Environment{}
	}
	return out, err
}

func (m membership) manageEnvironment() error {
	if err := m.manageOrDelegated(m.AgentGrants.EditEnvironments); err != nil {
		return err
	}
	if !m.Agent {
		if v := domain.CanManageEnvironment(m.Role, m.Agent); v != nil {
			return v
		}
	}
	return nil
}

// CreateEnvironment adds an environment. The name is unique in the project.
func (s *Service) CreateEnvironment(ctx context.Context, actor Actor, project string, in EnvironmentInput) (Environment, error) {
	draft, err := cleanEnvironment(in.Name, in.Purpose, in.URL, in.Note)
	if err != nil {
		return Environment{}, err
	}
	var out Environment
	err = s.tx(ctx, map[string]string{"environment_name_unique": "body.name"}, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.manageEnvironment(); err != nil {
			return err
		}
		owner := nilID(in.OwnerID)
		if err := s.ownerInProject(ctx, q, m.Project.ID, owner); err != nil {
			return err
		}
		row, err := q.InsertEnvironment(ctx, storedb.InsertEnvironmentParams{
			ProjectID: m.Project.ID, Name: draft.name, Purpose: draft.purpose, Url: draft.url, Note: draft.note, OwnerID: owner,
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "environment.created", ObjectType: "environment", ObjectID: &row.ID, Label: draft.name,
			Detail: map[string]any{"purpose": draft.purpose},
		}); err != nil {
			return err
		}
		out, err = s.environmentByID(ctx, q, m, row.ID)
		return err
	})
	return out, err
}

// UpdateEnvironment changes the description of an environment. A release updates the current version on its own.
func (s *Service) UpdateEnvironment(ctx context.Context, actor Actor, project string, id uuid.UUID, in EnvironmentPatch) (Environment, error) {
	if err := cleanRowVersion(in.RowVersion); err != nil {
		return Environment{}, err
	}
	var out Environment
	err := s.tx(ctx, map[string]string{"environment_name_unique": "body.name"}, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.manageEnvironment(); err != nil {
			return err
		}
		row, err := q.LockEnvironment(ctx, storedb.LockEnvironmentParams{ID: id, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if int(row.Version) != in.RowVersion {
			return ErrConflict
		}
		name, purpose, url, note := row.Name, row.Purpose, row.Url, row.Note
		if in.Name != nil {
			name = *in.Name
		}
		if in.Purpose != nil {
			purpose = *in.Purpose
		}
		if in.URL != nil {
			url = *in.URL
		}
		if in.Note != nil {
			note = *in.Note
		}
		draft, err := cleanEnvironment(name, purpose, url, note)
		if err != nil {
			return err
		}
		owner := row.OwnerID
		if in.ClearOwner {
			owner = nil
		} else if in.OwnerID != nil {
			owner = nilID(in.OwnerID)
		}
		if err := s.ownerInProject(ctx, q, m.Project.ID, owner); err != nil {
			return err
		}
		updated, err := q.UpdateEnvironment(ctx, storedb.UpdateEnvironmentParams{
			Name: draft.name, Purpose: draft.purpose, Url: draft.url, Note: draft.note, OwnerID: owner,
			ID: row.ID, ProjectID: m.Project.ID, Version: row.Version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "environment.updated", ObjectType: "environment", ObjectID: &updated.ID, Label: draft.name,
			Detail: map[string]any{"purpose": draft.purpose},
		}); err != nil {
			return err
		}
		out, err = s.environmentByID(ctx, q, m, updated.ID)
		return err
	})
	return out, err
}

func (s *Service) environmentByID(ctx context.Context, q *storedb.Queries, m membership, id uuid.UUID) (Environment, error) {
	row, err := q.GetEnvironment(ctx, storedb.GetEnvironmentParams{ID: id, ProjectID: m.Project.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Environment{}, ErrNotFound
	}
	if err != nil {
		return Environment{}, err
	}
	creds, err := s.projectCredentials(ctx, q, m, &id, nil)
	if err != nil {
		return Environment{}, err
	}
	latest, err := q.ListLatestDeployments(ctx, m.Project.ID)
	if err != nil {
		return Environment{}, err
	}
	var last storedb.ListLatestDeploymentsRow
	for _, item := range latest {
		if item.EnvironmentID == id {
			last = item
			break
		}
	}
	return environmentFrom(row.ID, row.Name, row.Purpose, row.Url, row.Note, row.DeployedVersionCode, row.DeployedCommit, row.OwnerName, row.OwnerID, row.Version, creds, last, m, s.Now().Location()), nil
}

type environmentDraft struct {
	name, purpose, url, note string
}

func cleanEnvironment(name, purpose, url, note string) (environmentDraft, error) {
	draft := environmentDraft{name: trim(name), purpose: trim(purpose), url: trim(url), note: trim(note)}
	if err := boundText(draft.name, "body.name", 200, true); err != nil {
		return environmentDraft{}, err
	}
	if err := boundText(draft.url, "body.url", 2000, false); err != nil {
		return environmentDraft{}, err
	}
	if err := boundText(draft.note, "body.note", 4000, false); err != nil {
		return environmentDraft{}, err
	}
	if !domain.EnvironmentPurpose(draft.purpose).Valid() {
		return environmentDraft{}, invalid("body.purpose", "choose a purpose")
	}
	if v := domain.AcceptEnvironmentURL(draft.url); v != nil {
		return environmentDraft{}, v
	}
	return draft, nil
}

func environmentFrom(id uuid.UUID, name, purpose, url, note, versionCode, commit, ownerName string, ownerID *uuid.UUID, version int32, creds []Credential, last storedb.ListLatestDeploymentsRow, m membership, loc *time.Location) Environment {
	if creds == nil {
		creds = []Credential{}
	}
	item := Environment{
		ID: id, Name: name, Purpose: purpose, URL: url, Note: note,
		DeployedVersion: versionCode, DeployedCommit: commit, OwnerID: ownerID, OwnerName: ownerName,
		Credentials: creds, RowVersion: int(version), AllowedActions: environmentActions(m),
	}
	if last.EnvironmentID == id && !last.DeployedAt.IsZero() {
		item.LastDeployedAt = last.DeployedAt.In(loc).Format(time.RFC3339)
		item.LastResult = last.Result
	}
	return item
}

func environmentActions(m membership) []string {
	actions := []string{}
	if m.manageEnvironment() == nil {
		actions = append(actions, "edit")
		if !m.Agent {
			actions = append(actions, "credential")
		}
	}
	if m.can(domain.ActionWorkTask, false) == nil && domain.CanRecordDeployment(m.Role, m.Agent) == nil {
		actions = append(actions, "deploy")
	}
	return m.shown(actions)
}

func (s *Service) attachBoardEnvironments(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, out *Board) error {
	rows, err := q.ListEnvironments(ctx, projectID)
	if err != nil {
		return err
	}
	creds, err := q.ListCredentials(ctx, storedb.ListCredentialsParams{ProjectID: projectID})
	if err != nil {
		return err
	}
	byEnv := map[uuid.UUID][]BoardCredential{}
	for _, cred := range creds {
		if cred.EnvironmentID == nil || cred.Purpose != string(domain.CredentialTest) || !cred.AllowAi {
			continue
		}
		byEnv[*cred.EnvironmentID] = append(byEnv[*cred.EnvironmentID], BoardCredential{
			ID: cred.ID, Name: cred.Name, Kind: cred.Kind,
		})
	}
	out.Environments = make([]BoardEnvironment, 0, len(rows))
	for _, row := range rows {
		items := byEnv[row.ID]
		if items == nil {
			items = []BoardCredential{}
		}
		out.Environments = append(out.Environments, BoardEnvironment{
			ID: row.ID, Name: row.Name, Purpose: row.Purpose, URL: row.Url, Note: row.Note,
			DeployedVersion: row.DeployedVersionCode, DeployedCommit: row.DeployedCommit,
			Credentials: items,
		})
	}
	return nil
}

func nilID(id *uuid.UUID) *uuid.UUID {
	if id == nil || *id == uuid.Nil {
		return nil
	}
	return id
}
