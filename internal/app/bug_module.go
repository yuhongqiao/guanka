package app

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

type BugModule struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	RowVersion int       `json:"rowVersion"`
}

type BugModules struct {
	Items     []BugModule `json:"items"`
	CanManage bool        `json:"canManage"`
	CanCreate bool        `json:"canCreate"`
	CanRename bool        `json:"canRename"`
	CanDelete bool        `json:"canDelete"`
}

func (s *Service) ListBugModules(ctx context.Context, actor Actor, project string) (BugModules, error) {
	var out BugModules
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListBugModules(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		out.CanManage = m.can(domain.ActionManage, false) == nil
		out.CanCreate = out.CanManage || (m.Agent && m.can(domain.ActionWorkTask, false) == nil)
		out.CanRename = out.CanCreate
		out.CanDelete = m.manageOrDelegated(m.AgentGrants.DeleteBugModules) == nil
		out.Items = make([]BugModule, len(rows))
		for i, row := range rows {
			out.Items[i] = BugModule{ID: row.ID, Name: row.Name, RowVersion: int(row.Version)}
		}
		return nil
	})
	return out, err
}

func validModuleName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= 40 && strings.IndexFunc(name, unicode.IsControl) < 0
}

func (s *Service) createBugModule(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, name string) (BugModule, error) {
	row, err := q.CreateBugModule(ctx, storedb.CreateBugModuleParams{ProjectID: projectID, Name: name})
	if err != nil {
		return BugModule{}, MapDBError(err, map[string]string{"bug_module_name_unique": "body.name"})
	}
	err = s.record(ctx, q, actor, ActivityInput{ProjectID: &projectID, Action: "bug_module.created", ObjectType: "bug_module", ObjectID: &row.ID, Label: row.Name})
	return BugModule{ID: row.ID, Name: row.Name, RowVersion: int(row.Version)}, err
}

// SaveBugModule creates a module when id is nil, otherwise renames the revision shown to the manager.
func (s *Service) SaveBugModule(ctx context.Context, actor Actor, project string, id *uuid.UUID, name string, rowVersion int) (BugModule, error) {
	var out BugModule
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.lockIntake(ctx, q, actor, project)
		if err != nil {
			return err
		}
		action := domain.ActionManage
		if m.Agent {
			action = domain.ActionWorkTask
		}
		if err := m.can(action, false); err != nil {
			return err
		}
		name = trim(name)
		if !validModuleName(name) {
			return invalid("body.name", "enter a module name of at most 40 characters")
		}
		if id == nil {
			out, err = s.createBugModule(ctx, q, actor, m.Project.ID, name)
			return err
		}
		if err := cleanRowVersion(rowVersion); err != nil {
			return err
		}
		row, err := q.RenameBugModule(ctx, storedb.RenameBugModuleParams{ProjectID: m.Project.ID, ID: *id, Name: name, Version: int32(rowVersion)})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return MapDBError(err, map[string]string{"bug_module_name_unique": "body.name"})
		}
		out = BugModule{ID: row.ID, Name: row.Name, RowVersion: int(row.Version)}
		return s.record(ctx, q, actor, ActivityInput{ProjectID: &m.Project.ID, Action: "bug_module.renamed", ObjectType: "bug_module", ObjectID: &row.ID, Label: row.Name})
	})
	return out, err
}

func (s *Service) DeleteBugModule(ctx context.Context, actor Actor, project string, id uuid.UUID, rowVersion int) error {
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.manageOrDelegated(m.AgentGrants.DeleteBugModules); err != nil {
			return err
		}
		if err := cleanRowVersion(rowVersion); err != nil {
			return err
		}
		row, err := q.DeleteBugModule(ctx, storedb.DeleteBugModuleParams{ProjectID: m.Project.ID, ID: id, Version: int32(rowVersion)})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		if bugModuleReferenceError(err) {
			return &domain.Violation{Code: domain.CodeBugModuleInUse, Message: "a bug or requirement still uses this module"}
		}
		if err != nil {
			return err
		}
		return s.record(ctx, q, actor, ActivityInput{ProjectID: &m.Project.ID, Action: "bug_module.deleted", ObjectType: "bug_module", ObjectID: &id, Label: row.Name})
	})
}

// The same composite FK guards cross-project writes and concurrent deletion, including trashed bugs.
func bugModuleReferenceError(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23503" && (pg.ConstraintName == "bug_module_fk" || pg.ConstraintName == "requirement_module_fk")
}
