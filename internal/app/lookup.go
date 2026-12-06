package app

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

var (
	lookupRequirement = regexp.MustCompile(`(?i)^(REQ-\d+)(?:/(T\d+))?$`)
	lookupBug         = regexp.MustCompile(`(?i)^BUG-\d+$`)
	lookupCase        = regexp.MustCompile(`(?i)^C-\d+$`)
	lookupRun         = regexp.MustCompile(`(?i)^TR-\d+$`)
)

// LookupHit is where a code in the current project points.
type LookupHit struct {
	Kind string `json:"kind"`
	Code string `json:"code"`
	Path string `json:"path"`
}

// Lookup finds REQ-12, REQ-12/T3, BUG-3, C-5 or TR-2 in one project.
func (s *Service) Lookup(ctx context.Context, actor Actor, project, code string) (LookupHit, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return LookupHit{}, invalid("query.code", "enter a code")
	}
	var hit LookupHit
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		found, err := findCode(ctx, q, m.Project.ID, project, code)
		if err != nil {
			return err
		}
		hit = found
		return nil
	})
	return hit, err
}

func findCode(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, project, code string) (LookupHit, error) {
	if parts := lookupRequirement.FindStringSubmatch(code); parts != nil {
		req := strings.ToUpper(parts[1])
		if parts[2] == "" {
			row, err := q.LookupRequirement(ctx, storedb.LookupRequirementParams{ProjectID: projectID, Upper: req})
			if errors.Is(err, pgx.ErrNoRows) {
				return LookupHit{}, ErrNotFound
			}
			if err != nil {
				return LookupHit{}, err
			}
			return LookupHit{Kind: "requirement", Code: row, Path: "/projects/" + project + "/requirements/" + row}, nil
		}
		task := strings.ToUpper(parts[2])
		row, err := q.LookupTask(ctx, storedb.LookupTaskParams{ProjectID: projectID, Upper: req, Upper_2: task})
		if errors.Is(err, pgx.ErrNoRows) {
			return LookupHit{}, ErrNotFound
		}
		if err != nil {
			return LookupHit{}, err
		}
		path := "/projects/" + project + "/requirements/" + row.RequirementCode + "?task=" + url.QueryEscape(row.TaskCode)
		return LookupHit{Kind: "task", Code: row.RequirementCode + "/" + row.TaskCode, Path: path}, nil
	}
	kind, query := "", ""
	switch {
	case lookupBug.MatchString(code):
		kind, query = "bug", "bugs"
	case lookupCase.MatchString(code):
		kind, query = "case", "cases"
	case lookupRun.MatchString(code):
		kind, query = "run", "test-runs"
	default:
		return LookupHit{}, ErrNotFound
	}
	found, err := lookupSimple(ctx, q, kind, projectID, strings.ToUpper(code))
	if err != nil {
		return LookupHit{}, err
	}
	return LookupHit{Kind: kind, Code: found, Path: "/projects/" + project + "/" + query + "/" + found}, nil
}

func lookupSimple(ctx context.Context, q *storedb.Queries, kind string, projectID uuid.UUID, code string) (string, error) {
	var (
		found string
		err   error
	)
	switch kind {
	case "bug":
		found, err = q.LookupBug(ctx, storedb.LookupBugParams{ProjectID: projectID, Upper: code})
	case "case":
		found, err = q.LookupCase(ctx, storedb.LookupCaseParams{ProjectID: projectID, Upper: code})
	default:
		found, err = q.LookupRun(ctx, storedb.LookupRunParams{ProjectID: projectID, Upper: code})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return found, err
}
