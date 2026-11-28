package app

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/render"
	"guanka/internal/store/storedb"
)

var mentionedRequirement = regexp.MustCompile(`REQ-[0-9]+`)

// ListDocs returns every online document, ordered by path.
func (s *Service) ListDocs(ctx context.Context, actor Actor, project string) (Page[DocSummary], error) {
	var out Page[DocSummary]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListDocs(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		out.Items = make([]DocSummary, 0, len(rows))
		for _, row := range rows {
			out.Items = append(out.Items, DocSummary{
				ID: row.ID, Path: row.Path, Title: row.Title,
				UpdatedAt: row.UpdatedAt.UTC().Format(time.RFC3339),
			})
		}
		out.Total = len(out.Items)
		return nil
	})
	return out, err
}

// GetDocByPath returns the online document stored at path.
func (s *Service) GetDocByPath(ctx context.Context, actor Actor, project, path string) (Doc, error) {
	path, err := cleanDocPath(path)
	if err != nil {
		return Doc{}, err
	}
	var out Doc
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, err := q.GetDocByPath(ctx, storedb.GetDocByPathParams{ProjectID: m.Project.ID, Path: path})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out, err = presentDoc(ctx, q, row)
		return err
	})
	return out, err
}

// GetDoc returns one online document and the requirements its text mentions.
func (s *Service) GetDoc(ctx context.Context, actor Actor, project string, id uuid.UUID) (Doc, error) {
	var out Doc
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, err := q.GetDoc(ctx, storedb.GetDocParams{ID: id, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out, err = presentDoc(ctx, q, row)
		return err
	})
	return out, err
}

// CreateDoc saves a new online document and its first version.
func (s *Service) CreateDoc(ctx context.Context, actor Actor, project string, in DocInput) (Doc, error) {
	in.RowVersion = 0
	return s.saveDoc(ctx, actor, project, uuid.Nil, in)
}

// UpdateDoc replaces a document when rowVersion still matches. A mismatch is 409.
func (s *Service) UpdateDoc(ctx context.Context, actor Actor, project string, id uuid.UUID, in DocInput) (Doc, error) {
	if in.RowVersion < 1 || in.RowVersion > 1_000_000_000 {
		return Doc{}, invalid("body.rowVersion", "refresh the document and try again")
	}
	return s.saveDoc(ctx, actor, project, id, in)
}

// SaveDoc creates a document when rowVersion is 0, or updates the document at path.
func (s *Service) SaveDoc(ctx context.Context, actor Actor, project string, in DocInput) (Doc, error) {
	if in.RowVersion <= 0 {
		in.RowVersion = 0
		return s.CreateDoc(ctx, actor, project, in)
	}
	path, err := cleanDocPath(in.Path)
	if err != nil {
		return Doc{}, err
	}
	var id uuid.UUID
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionEditDoc, false); err != nil {
			return err
		}
		row, err := q.GetDocByPath(ctx, storedb.GetDocByPathParams{ProjectID: m.Project.ID, Path: path})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		id = row.ID
		return nil
	})
	if err != nil {
		return Doc{}, err
	}
	in.Path = path
	return s.UpdateDoc(ctx, actor, project, id, in)
}

func (s *Service) saveDoc(ctx context.Context, actor Actor, project string, id uuid.UUID, in DocInput) (Doc, error) {
	path, err := cleanDocPath(in.Path)
	if err != nil {
		return Doc{}, err
	}
	title, err := cleanDocTitle(in.Title)
	if err != nil {
		return Doc{}, err
	}
	body, err := cleanDocBody(in.Body)
	if err != nil {
		return Doc{}, err
	}
	var out Doc
	err = s.tx(ctx, map[string]string{"doc_path_unique": "body.path"}, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionEditDoc, false); err != nil {
			return err
		}
		kind, userID, agentID := actorCols(actor)
		if kind == nil {
			return ErrNotFound
		}
		action := "doc.updated"
		var row storedb.Doc
		if id == uuid.Nil {
			row, err = q.InsertDoc(ctx, storedb.InsertDocParams{
				ProjectID: m.Project.ID, Path: path, Title: title, Body: body,
			})
			action = "doc.created"
		} else {
			row, err = q.UpdateDoc(ctx, storedb.UpdateDocParams{
				ID: id, ProjectID: m.Project.ID, Path: path, Title: title, Body: body,
				Version: int32(in.RowVersion),
			})
			if errors.Is(err, pgx.ErrNoRows) {
				_, getErr := q.GetDoc(ctx, storedb.GetDocParams{ID: id, ProjectID: m.Project.ID})
				if errors.Is(getErr, pgx.ErrNoRows) {
					return ErrNotFound
				}
				if getErr != nil {
					return getErr
				}
				return ErrConflict
			}
		}
		if err != nil {
			return err
		}
		if _, err := q.InsertDocVersion(ctx, storedb.InsertDocVersionParams{
			DocID: row.ID, Number: row.Version, Title: row.Title, Body: row.Body,
			EditorKind: *kind, EditorUserID: userID, EditorAgentID: agentID,
		}); err != nil {
			return err
		}
		if err := linkRequirements(ctx, q, m.Project.ID, row.ID, row.Body); err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: action, ObjectType: "doc", ObjectID: &row.ID,
			Label: row.Path, Detail: map[string]any{"title": row.Title},
		}); err != nil {
			return err
		}
		out, err = presentDoc(ctx, q, row)
		return err
	})
	return out, err
}

// ListDocVersions returns the saved copies, oldest first, without their text.
func (s *Service) ListDocVersions(ctx context.Context, actor Actor, project string, id uuid.UUID) ([]DocVersion, error) {
	var out []DocVersion
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		if _, err := q.GetDoc(ctx, storedb.GetDocParams{ID: id, ProjectID: m.Project.ID}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		rows, err := q.ListDocVersions(ctx, id)
		if err != nil {
			return err
		}
		out = make([]DocVersion, 0, len(rows))
		for _, row := range rows {
			out = append(out, versionView(row.Number, row.Title, "", row.EditorName, row.CreatedAt))
		}
		return nil
	})
	if out == nil {
		out = []DocVersion{}
	}
	return out, err
}

// CompareDocs renders two saved copies.
func (s *Service) CompareDocs(ctx context.Context, actor Actor, project string, id uuid.UUID, from, to int) (DocCompare, error) {
	if from < 1 || to < 1 {
		return DocCompare{}, invalid("query.from", "choose two versions")
	}
	var out DocCompare
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		if _, err := q.GetDoc(ctx, storedb.GetDocParams{ID: id, ProjectID: m.Project.ID}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		left, err := renderedVersion(ctx, q, id, from)
		if err != nil {
			return err
		}
		right, err := renderedVersion(ctx, q, id, to)
		if err != nil {
			return err
		}
		out = DocCompare{Left: left, Right: right}
		return nil
	})
	return out, err
}

// PreviewDoc renders Markdown without saving it.
func (s *Service) PreviewDoc(ctx context.Context, actor Actor, project, text string) (DocPreview, error) {
	if _, err := cleanDocBody(text); err != nil {
		return DocPreview{}, invalid("body.text", "the document is too long")
	}
	var out DocPreview
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionEditDoc, false); err != nil {
			return err
		}
		html, err := render.HTML(text)
		if err != nil {
			return err
		}
		out.HTML = html
		return nil
	})
	return out, err
}

func presentDoc(ctx context.Context, q *storedb.Queries, row storedb.Doc) (Doc, error) {
	html, err := render.HTML(row.Body)
	if err != nil {
		return Doc{}, err
	}
	links, err := q.ListDocRequirements(ctx, row.ID)
	if err != nil {
		return Doc{}, err
	}
	refs := make([]DocRef, 0, len(links))
	for _, link := range links {
		refs = append(refs, DocRef{Code: link.Code, Name: link.Name})
	}
	return Doc{
		ID: row.ID, Path: row.Path, Title: row.Title, Body: row.Body, HTML: html,
		RowVersion: int(row.Version), Requirements: refs,
		UpdatedAt: row.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func renderedVersion(ctx context.Context, q *storedb.Queries, id uuid.UUID, number int) (DocVersion, error) {
	row, err := q.GetDocVersion(ctx, storedb.GetDocVersionParams{DocID: id, Number: int32(number)})
	if errors.Is(err, pgx.ErrNoRows) {
		return DocVersion{}, ErrNotFound
	}
	if err != nil {
		return DocVersion{}, err
	}
	html, err := render.HTML(row.Body)
	if err != nil {
		return DocVersion{}, err
	}
	return versionView(row.Number, row.Title, html, row.EditorName, row.CreatedAt), nil
}

func versionView(number int32, title, html, editor string, at time.Time) DocVersion {
	return DocVersion{
		Number: int(number), Title: title, HTML: html, EditorName: editor,
		CreatedAt: at.UTC().Format(time.RFC3339),
	}
}

func linkRequirements(ctx context.Context, q *storedb.Queries, projectID, docID uuid.UUID, body string) error {
	if err := q.ClearDocRequirements(ctx, docID); err != nil {
		return err
	}
	codes := mentionedRequirements(body)
	if len(codes) == 0 {
		return nil
	}
	rows, err := q.RequirementsByCodes(ctx, storedb.RequirementsByCodesParams{ProjectID: projectID, Codes: codes})
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := q.InsertDocRequirement(ctx, storedb.InsertDocRequirementParams{DocID: docID, RequirementID: row.ID}); err != nil {
			return err
		}
	}
	return nil
}

func mentionedRequirements(body string) []string {
	found := mentionedRequirement.FindAllString(body, -1)
	seen := map[string]bool{}
	out := make([]string, 0, len(found))
	for _, code := range found {
		if seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out
}

func cleanDocPath(value string) (string, error) {
	value = strings.Trim(strings.TrimSpace(value), "/")
	if value == "" {
		return "", invalid("body.path", "enter a path")
	}
	if strings.ContainsAny(value, "\\\x00") || utf8.RuneCountInString(value) > 240 {
		return "", invalid("body.path", "use a short path without a backslash")
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." {
			return "", invalid("body.path", "the path cannot contain . or ..")
		}
	}
	return value, nil
}

func cleanDocTitle(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || utf8.RuneCountInString(value) > 200 {
		return "", invalid("body.title", "enter a title of at most 200 characters")
	}
	return value, nil
}

func cleanDocBody(value string) (string, error) {
	if len(value) > 1<<20 {
		return "", invalid("body.body", "the document is too long")
	}
	return value, nil
}
