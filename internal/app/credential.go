package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/files"
	"guanka/internal/store/storedb"
)

// Credential is a secret hung on an environment or a dependency. The plaintext is never on this struct.
type Credential struct {
	ID             uuid.UUID         `json:"id"`
	Name           string            `json:"name"`
	Kind           string            `json:"kind"`
	Purpose        string            `json:"purpose"`
	AllowAI        bool              `json:"allowAi"`
	Storage        string            `json:"storage"`
	FileName       string            `json:"fileName,omitempty"`
	EnvironmentID  *uuid.UUID        `json:"environmentId,omitempty"`
	DependencyID   *uuid.UUID        `json:"dependencyId,omitempty"`
	UpdatedAt      string            `json:"updatedAt"`
	Grants         []CredentialGrant `json:"grants"`
	AllowedActions []string          `json:"allowedActions"`
	RowVersion     int               `json:"rowVersion"`
}

// CredentialGrant is a person allowed to view one secret.
type CredentialGrant struct {
	UserID uuid.UUID `json:"userId"`
	Name   string    `json:"name"`
}

// RevealedCredential is the plaintext from one reveal. Callers must not log it.
type RevealedCredential struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Storage  string `json:"storage"`
	Secret   string `json:"secret,omitempty"`
	FileName string `json:"fileName,omitempty"`
	File     string `json:"file,omitempty"`
}

// CredentialInput creates a secret. Secret and File are mutually exclusive.
type CredentialInput struct {
	Name          string
	Kind          string
	Purpose       string
	AllowAI       bool
	Secret        string
	FileName      string
	File          []byte
	EnvironmentID *uuid.UUID
	DependencyID  *uuid.UUID
}

// CredentialPatch changes a secret. A nil Secret and HasFile false keep the stored payload.
type CredentialPatch struct {
	Name       *string
	Kind       *string
	Purpose    *string
	AllowAI    *bool
	Secret     *string
	FileName   string
	File       []byte
	HasFile    bool
	RowVersion int
}

// CredentialFilter selects secrets. Both ids empty lists the project.
type CredentialFilter struct {
	EnvironmentID *uuid.UUID
	DependencyID  *uuid.UUID
	Limit         int
	Offset        int
}

// ListCredentials returns secrets without plaintext.
func (s *Service) ListCredentials(ctx context.Context, actor Actor, project string, filter CredentialFilter) (Page[Credential], error) {
	limit, offset, err := page(filter.Limit, filter.Offset)
	if err != nil {
		return Page[Credential]{}, err
	}
	var out Page[Credential]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		items, err := s.projectCredentials(ctx, q, m, filter.EnvironmentID, filter.DependencyID)
		if err != nil {
			return err
		}
		out.Total = len(items)
		start := int(offset)
		if start > len(items) {
			start = len(items)
		}
		end := start + int(limit)
		if end > len(items) {
			end = len(items)
		}
		out.Items = items[start:end]
		if out.Items == nil {
			out.Items = []Credential{}
		}
		return nil
	})
	if out.Items == nil {
		out.Items = []Credential{}
	}
	return out, err
}

// CreateCredential stores a secret encrypted with APP_SECRET.
func (s *Service) CreateCredential(ctx context.Context, actor Actor, project string, in CredentialInput) (Credential, error) {
	draft, payload, err := s.prepareCredential(in.Name, in.Kind, in.Purpose, in.AllowAI, in.Secret, in.FileName, in.File, true)
	if err != nil {
		return Credential{}, err
	}
	envID, depID, err := oneParent(in.EnvironmentID, in.DependencyID)
	if err != nil {
		return Credential{}, err
	}
	var out Credential
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionManage, false); err != nil {
			return err
		}
		if v := domain.CanManageCredential(m.Role, m.Agent); v != nil {
			return v
		}
		if err := s.credentialParentExists(ctx, q, m.Project.ID, envID, depID); err != nil {
			return err
		}
		row, err := q.InsertCredential(ctx, storedb.InsertCredentialParams{
			ProjectID: m.Project.ID, EnvironmentID: envID, DependencyID: depID,
			Name: draft.name, Kind: draft.kind, Purpose: draft.purpose, AllowAi: draft.allow,
			Secret: payload.secret, FileName: payload.fileName, FileHash: payload.fileHash,
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "credential.created", ObjectType: "credential", ObjectID: &row.ID, Label: draft.name,
			Detail: map[string]any{"kind": draft.kind, "purpose": draft.purpose},
		}); err != nil {
			return err
		}
		out, err = s.credentialByID(ctx, q, m, row.ID)
		return err
	})
	return out, err
}

// UpdateCredential changes a secret. The stored ciphertext stays unless a new payload is sent.
func (s *Service) UpdateCredential(ctx context.Context, actor Actor, project string, id uuid.UUID, in CredentialPatch) (Credential, error) {
	if err := cleanRowVersion(in.RowVersion); err != nil {
		return Credential{}, err
	}
	var out Credential
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionManage, false); err != nil {
			return err
		}
		if v := domain.CanManageCredential(m.Role, m.Agent); v != nil {
			return v
		}
		row, err := q.LockCredential(ctx, storedb.LockCredentialParams{ID: id, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if int(row.Version) != in.RowVersion {
			return ErrConflict
		}
		name, kind, purpose, allow := row.Name, row.Kind, row.Purpose, row.AllowAi
		if in.Name != nil {
			name = *in.Name
		}
		if in.Kind != nil {
			kind = *in.Kind
		}
		if in.Purpose != nil {
			purpose = *in.Purpose
		}
		if in.AllowAI != nil {
			allow = *in.AllowAI
		}
		secretText := ""
		fileName := in.FileName
		file := in.File
		replacing := in.Secret != nil || in.HasFile
		if in.Secret != nil {
			secretText = *in.Secret
		}
		draft, payload, err := s.prepareCredential(name, kind, purpose, allow, secretText, fileName, file, replacing)
		if err != nil {
			return err
		}
		stored := payload
		if !replacing {
			stored = sealedPayload{secret: secretOrEmpty(row.Secret), fileName: row.FileName, fileHash: row.FileHash}
		}
		updated, err := q.UpdateCredential(ctx, storedb.UpdateCredentialParams{
			Name: draft.name, Kind: draft.kind, Purpose: draft.purpose, AllowAi: draft.allow,
			Secret: stored.secret, FileName: stored.fileName, FileHash: stored.fileHash,
			ID: row.ID, ProjectID: m.Project.ID, Version: row.Version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "credential.updated", ObjectType: "credential", ObjectID: &updated.ID, Label: draft.name,
			Detail: map[string]any{"kind": draft.kind, "purpose": draft.purpose},
		}); err != nil {
			return err
		}
		out, err = s.credentialByID(ctx, q, m, updated.ID)
		return err
	})
	return out, err
}

// RevealCredential returns plaintext for a project manager or a granted person, and writes an activity row without the secret.
func (s *Service) RevealCredential(ctx context.Context, actor Actor, project string, id uuid.UUID) (RevealedCredential, error) {
	var out RevealedCredential
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, err := s.lockCredential(ctx, q, m.Project.ID, id)
		if err != nil {
			return err
		}
		granted, err := s.granted(ctx, q, row.ID, actor)
		if err != nil {
			return err
		}
		if v := domain.CanRevealCredential(m.Role, m.Agent, granted); v != nil {
			return v
		}
		opened, err := s.openCredential(row)
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "credential.revealed", ObjectType: "credential", ObjectID: &row.ID, Label: row.Name,
			Detail: map[string]any{"kind": row.Kind, "purpose": row.Purpose},
		}); err != nil {
			return err
		}
		out = opened
		return nil
	})
	return out, err
}

// ReadTestCredential is get_test_credential. Only an AI may read a test secret marked for AI.
func (s *Service) ReadTestCredential(ctx context.Context, actor Actor, project string, id uuid.UUID) (RevealedCredential, error) {
	var out RevealedCredential
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, err := s.lockCredential(ctx, q, m.Project.ID, id)
		if err != nil {
			return err
		}
		if v := domain.CanReadTestCredential(domain.CredentialPurpose(row.Purpose), row.AllowAi, m.Agent); v != nil {
			return v
		}
		opened, err := s.openCredential(row)
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "credential.revealed", ObjectType: "credential", ObjectID: &row.ID, Label: row.Name,
			Detail: map[string]any{"kind": row.Kind, "purpose": row.Purpose},
		}); err != nil {
			return err
		}
		out = opened
		return nil
	})
	return out, err
}

// ReplaceCredentialGrants replaces who, besides a project manager, may view a secret.
// An empty list leaves only the project manager. Grants are rebuilt in this transaction.
func (s *Service) ReplaceCredentialGrants(ctx context.Context, actor Actor, project string, id uuid.UUID, userIDs []uuid.UUID) (Credential, error) {
	var out Credential
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionManage, false); err != nil {
			return err
		}
		if v := domain.CanManageCredential(m.Role, m.Agent); v != nil {
			return v
		}
		row, err := s.lockCredential(ctx, q, m.Project.ID, id)
		if err != nil {
			return err
		}
		if err := q.DeleteCredentialGrants(ctx, row.ID); err != nil {
			return err
		}
		seen := map[uuid.UUID]bool{}
		for _, userID := range userIDs {
			if userID == uuid.Nil || seen[userID] {
				continue
			}
			seen[userID] = true
			_, err := q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: m.Project.ID, UserID: &userID})
			active := err == nil
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if v := domain.CanGrantCredential(active); v != nil {
				return v
			}
			if err := q.InsertCredentialGrant(ctx, storedb.InsertCredentialGrantParams{CredentialID: row.ID, UserID: userID}); err != nil {
				return err
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "credential.granted", ObjectType: "credential", ObjectID: &row.ID, Label: row.Name,
			Detail: map[string]any{"count": len(seen)},
		}); err != nil {
			return err
		}
		out, err = s.credentialByID(ctx, q, m, row.ID)
		return err
	})
	return out, err
}

func (s *Service) projectCredentials(ctx context.Context, q *storedb.Queries, m membership, environmentID, dependencyID *uuid.UUID) ([]Credential, error) {
	rows, err := q.ListCredentials(ctx, storedb.ListCredentialsParams{
		ProjectID: m.Project.ID, EnvironmentID: environmentID, DependencyID: dependencyID,
	})
	if err != nil {
		return nil, err
	}
	// Filter before pagination, including credentials nested in environments
	// and dependencies. Never expose human grants to an agent.
	if m.Agent {
		items := make([]Credential, 0, len(rows))
		for _, row := range rows {
			if domain.CanReadTestCredential(domain.CredentialPurpose(row.Purpose), row.AllowAi, m.Agent) == nil {
				items = append(items, Credential{ID: row.ID, Name: row.Name, Kind: row.Kind, Purpose: row.Purpose, AllowAI: row.AllowAi, EnvironmentID: row.EnvironmentID, DependencyID: row.DependencyID})
			}
		}
		return items, nil
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	grants, err := s.grantMap(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	userID := uuid.Nil
	if m.Member.UserID != nil {
		userID = *m.Member.UserID
	}
	items := make([]Credential, 0, len(rows))
	for _, row := range rows {
		items = append(items, credentialFrom(row, grants[row.ID], m, userID))
	}
	return items, nil
}

func (s *Service) credentialByID(ctx context.Context, q *storedb.Queries, m membership, id uuid.UUID) (Credential, error) {
	rows, err := s.projectCredentials(ctx, q, m, nil, nil)
	if err != nil {
		return Credential{}, err
	}
	for _, row := range rows {
		if row.ID == id {
			return row, nil
		}
	}
	return Credential{}, ErrNotFound
}

func (s *Service) lockCredential(ctx context.Context, q *storedb.Queries, projectID, id uuid.UUID) (storedb.Credential, error) {
	row, err := q.LockCredential(ctx, storedb.LockCredentialParams{ID: id, ProjectID: projectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Credential{}, ErrNotFound
	}
	return row, err
}

func (s *Service) granted(ctx context.Context, q *storedb.Queries, credentialID uuid.UUID, actor Actor) (bool, error) {
	if actor.Kind != KindHuman || actor.UserID == uuid.Nil {
		return false, nil
	}
	ok, err := q.CredentialGranted(ctx, storedb.CredentialGrantedParams{CredentialID: credentialID, UserID: actor.UserID})
	if err != nil {
		return false, err
	}
	return ok, nil
}

func (s *Service) grantMap(ctx context.Context, q *storedb.Queries, ids []uuid.UUID) (map[uuid.UUID][]CredentialGrant, error) {
	out := map[uuid.UUID][]CredentialGrant{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.ListCredentialGrants(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.CredentialID] = append(out[row.CredentialID], CredentialGrant{UserID: row.UserID, Name: row.Name})
	}
	return out, nil
}

func (s *Service) credentialParentExists(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, environmentID, dependencyID *uuid.UUID) error {
	if environmentID != nil {
		_, err := q.GetEnvironment(ctx, storedb.GetEnvironmentParams{ID: *environmentID, ProjectID: projectID})
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("body.environmentId", "unknown environment")
		}
		return err
	}
	_, err := q.DependencyIDInProject(ctx, storedb.DependencyIDInProjectParams{ID: *dependencyID, ProjectID: projectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return invalid("body.dependencyId", "unknown dependency")
	}
	return err
}

type credentialDraft struct {
	name, kind, purpose string
	allow               bool
}

type sealedPayload struct {
	secret   []byte
	fileName string
	fileHash string
}

func (s *Service) prepareCredential(name, kind, purpose string, allow bool, secret, fileName string, file []byte, replacing bool) (credentialDraft, sealedPayload, error) {
	draft := credentialDraft{name: trim(name), kind: trim(kind), purpose: trim(purpose), allow: allow}
	if err := boundText(draft.name, "body.name", 200, true); err != nil {
		return credentialDraft{}, sealedPayload{}, err
	}
	if !domain.CredentialKind(draft.kind).Valid() {
		return credentialDraft{}, sealedPayload{}, invalid("body.kind", "choose a type")
	}
	if !domain.CredentialPurpose(draft.purpose).Valid() {
		return credentialDraft{}, sealedPayload{}, invalid("body.purpose", "choose a purpose")
	}
	if v := domain.CanAllowAI(domain.CredentialPurpose(draft.purpose), draft.allow); v != nil {
		return credentialDraft{}, sealedPayload{}, v
	}
	if !replacing {
		return draft, sealedPayload{}, nil
	}
	text := trim(secret)
	hasText := text != ""
	hasFile := len(file) > 0
	if v := domain.CredentialPayload(hasText, hasFile); v != nil {
		return credentialDraft{}, sealedPayload{}, v
	}
	if !hasText && !hasFile {
		return credentialDraft{}, sealedPayload{}, invalid("body.secret", "enter a value")
	}
	if hasText {
		if utf8.RuneCountInString(text) > 8000 {
			return credentialDraft{}, sealedPayload{}, invalid("body.secret", "this text is too long")
		}
		sealed, err := s.sealBytes([]byte(text))
		if err != nil {
			return credentialDraft{}, sealedPayload{}, err
		}
		return draft, sealedPayload{secret: sealed}, nil
	}
	cleaned, err := cleanFileName(fileName)
	if err != nil {
		return credentialDraft{}, sealedPayload{}, err
	}
	if s.files.MaxBytes > 0 && int64(len(file)) > s.files.MaxBytes {
		return credentialDraft{}, sealedPayload{}, ErrTooLarge
	}
	sealed, err := s.sealBytes(file)
	if err != nil {
		return credentialDraft{}, sealedPayload{}, err
	}
	if s.files.Dir == "" {
		return credentialDraft{}, sealedPayload{}, invalid("body.file", "file storage is not configured")
	}
	hash, _, err := s.files.Save(bytes.NewReader(sealed))
	if err != nil {
		if errors.Is(err, files.ErrTooLarge) {
			return credentialDraft{}, sealedPayload{}, ErrTooLarge
		}
		return credentialDraft{}, sealedPayload{}, err
	}
	return draft, sealedPayload{secret: []byte{}, fileName: cleaned, fileHash: hash}, nil
}

func (s *Service) sealBytes(plain []byte) ([]byte, error) {
	if s.box == nil {
		return nil, invalid("body.secret", "APP_SECRET is not configured")
	}
	sealed, err := s.box.Seal(plain)
	if err != nil {
		return nil, errors.New("cannot encrypt credential")
	}
	return sealed, nil
}

func (s *Service) openCredential(row storedb.Credential) (RevealedCredential, error) {
	if s.box == nil {
		return RevealedCredential{}, errors.New("cannot decrypt credential")
	}
	view := RevealedCredential{Name: row.Name, Kind: row.Kind}
	if row.FileHash != "" {
		view.Storage = "file"
		view.FileName = row.FileName
		file, err := s.files.Open(row.FileHash)
		if err != nil {
			return RevealedCredential{}, errors.New("cannot read credential file")
		}
		defer file.Close()
		limit := s.files.MaxBytes
		if limit < 1 {
			limit = 1
		}
		sealed, err := io.ReadAll(io.LimitReader(file, limit+1))
		if err != nil || int64(len(sealed)) > limit {
			return RevealedCredential{}, errors.New("cannot read credential file")
		}
		plain, err := s.box.Open(sealed)
		if err != nil {
			return RevealedCredential{}, errors.New("cannot decrypt credential")
		}
		view.File = base64.StdEncoding.EncodeToString(plain)
		return view, nil
	}
	plain, err := s.box.Open(row.Secret)
	if err != nil {
		return RevealedCredential{}, errors.New("cannot decrypt credential")
	}
	view.Storage = "text"
	view.Secret = string(plain)
	return view, nil
}

func oneParent(environmentID, dependencyID *uuid.UUID) (*uuid.UUID, *uuid.UUID, error) {
	envID := nilID(environmentID)
	depID := nilID(dependencyID)
	if envID == nil && depID == nil {
		return nil, nil, invalid("body.environmentId", "enter a parent")
	}
	if v := domain.CredentialParent(envID != nil, depID != nil); v != nil {
		return nil, nil, v
	}
	return envID, depID, nil
}

func credentialFrom(row storedb.ListCredentialsRow, grants []CredentialGrant, m membership, userID uuid.UUID) Credential {
	if grants == nil {
		grants = []CredentialGrant{}
	}
	storage := "text"
	if row.FileName != "" {
		storage = "file"
	}
	granted := false
	for _, grant := range grants {
		if grant.UserID == userID {
			granted = true
			break
		}
	}
	return Credential{
		ID: row.ID, Name: row.Name, Kind: row.Kind, Purpose: row.Purpose, AllowAI: row.AllowAi,
		Storage: storage, FileName: row.FileName, EnvironmentID: row.EnvironmentID, DependencyID: row.DependencyID,
		UpdatedAt: row.UpdatedAt.UTC().Format(time.RFC3339), Grants: grants,
		AllowedActions: credentialActions(m, granted), RowVersion: int(row.Version),
	}
}

func credentialActions(m membership, granted bool) []string {
	actions := []string{}
	if m.can(domain.ActionManage, false) == nil && domain.CanManageCredential(m.Role, m.Agent) == nil {
		actions = append(actions, "edit", "grant")
	}
	if domain.CanRevealCredential(m.Role, m.Agent, granted) == nil {
		actions = append(actions, "reveal")
	}
	return m.shown(actions)
}

func cleanFileName(name string) (string, error) {
	name = filepath.Base(trim(name))
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\r\n") {
		return "", invalid("body.fileName", "enter a file name")
	}
	if utf8.RuneCountInString(name) > 200 {
		return "", invalid("body.fileName", "this text is too long")
	}
	return name, nil
}

func secretOrEmpty(raw []byte) []byte {
	if raw == nil {
		return []byte{}
	}
	return raw
}
