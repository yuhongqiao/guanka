package app

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// VersionInput creates or updates a version. Dates maps a phase to YYYY-MM-DD.
// Status is "open" or "closed" when the caller is changing it.
type VersionInput struct {
	Code   string
	Scope  string
	Dates  map[string]string
	Status string
}

// CreateVersion adds a version and one plan row per phase.
func (s *Service) CreateVersion(ctx context.Context, actor Actor, project string, in VersionInput) (Version, error) {
	in.Code = trim(in.Code)
	in.Scope = trim(in.Scope)
	if !versionCodePattern.MatchString(in.Code) {
		return Version{}, invalid("body.code", "version code must start with a letter or digit and stay within 32 characters")
	}
	dates, err := s.planDates(in.Dates)
	if err != nil {
		return Version{}, err
	}
	var out Version
	err = s.tx(ctx, map[string]string{"version_code_unique": "body.code"}, func(q *storedb.Queries) error {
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
		row, err := q.InsertVersion(ctx, storedb.InsertVersionParams{ProjectID: m.Project.ID, Code: in.Code, Scope: in.Scope})
		if err != nil {
			return err
		}
		for _, phase := range domain.AllPhases() {
			var planned *time.Time
			if day, ok := dates[string(phase)]; ok {
				planned = &day
			}
			if err := q.InsertVersionPhase(ctx, storedb.InsertVersionPhaseParams{
				VersionID: row.ID, Phase: string(phase), PlannedOn: planned,
			}); err != nil {
				return err
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "version.created", ObjectType: "version", ObjectID: &row.ID, Label: in.Code,
		}); err != nil {
			return err
		}
		out, err = s.loadVersion(ctx, q, row)
		return err
	})
	return out, err
}

// ListVersions returns every version, newest first.
func (s *Service) ListVersions(ctx context.Context, actor Actor, project string) (Page[Version], error) {
	var out Page[Version]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListVersions(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		items := make([]Version, 0, len(rows))
		for _, row := range rows {
			item, err := s.loadVersion(ctx, q, row)
			if err != nil {
				return err
			}
			items = append(items, item)
		}
		out = Page[Version]{Items: items, Total: len(items)}
		return nil
	})
	return out, err
}

// UpdateVersion changes the scope, plan dates, or open/closed status.
func (s *Service) UpdateVersion(ctx context.Context, actor Actor, project, code string, in VersionInput) (Version, error) {
	dates, err := s.planDates(in.Dates)
	if err != nil {
		return Version{}, err
	}
	var out Version
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionManage, false); err != nil {
			return err
		}
		row, err := q.GetVersionByCode(ctx, storedb.GetVersionByCodeParams{ProjectID: m.Project.ID, Code: code})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		locked, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: row.ID, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		before := map[string]any{"status": locked.Status, "scope": locked.Scope}
		action := "version.updated"
		if in.Status != "" {
			status := trim(in.Status)
			if status != "open" && status != "closed" {
				return invalid("body.status", "status must be open or closed")
			}
			if status == "closed" && locked.Status != "closed" {
				n, err := q.CountPendingReviewsForVersion(ctx, locked.ID)
				if err != nil {
					return err
				}
				if v := domain.CanCloseVersion(int(n)); v != nil {
					return v
				}
				action = "version.closed"
			}
			if status == "open" && locked.Status == "closed" {
				action = "version.reopened"
			}
			locked, err = q.SetVersionStatus(ctx, storedb.SetVersionStatusParams{ID: locked.ID, Status: status})
			if err != nil {
				return err
			}
		}
		if trim(in.Scope) != "" || in.Dates != nil {
			if trim(in.Scope) != "" {
				locked, err = q.UpdateVersionScope(ctx, storedb.UpdateVersionScopeParams{ID: locked.ID, Scope: trim(in.Scope)})
				if err != nil {
					return err
				}
			}
			for phase, day := range dates {
				d := day
				if err := q.SetVersionPhaseDate(ctx, storedb.SetVersionPhaseDateParams{
					VersionID: locked.ID, Phase: phase, PlannedOn: &d,
				}); err != nil {
					return err
				}
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: action, ObjectType: "version", ObjectID: &locked.ID, Label: locked.Code,
			Detail: map[string]any{
				"before": before,
				"after":  map[string]any{"status": locked.Status, "scope": locked.Scope},
			},
		}); err != nil {
			return err
		}
		out, err = s.loadVersion(ctx, q, locked)
		return err
	})
	return out, err
}

func (s *Service) planDates(in map[string]string) (map[string]time.Time, error) {
	if in == nil {
		return nil, nil
	}
	out := map[string]time.Time{}
	for phase, value := range in {
		if !domain.Phase(phase).Valid() {
			return nil, invalid("body.dates", "unknown phase "+phase)
		}
		if trim(value) == "" {
			continue
		}
		day, err := s.parseDate(trim(value))
		if err != nil {
			return nil, invalid("body.dates."+phase, "use YYYY-MM-DD")
		}
		out[phase] = day
	}
	return out, nil
}

func (s *Service) loadVersion(ctx context.Context, q *storedb.Queries, row storedb.Version) (Version, error) {
	plans, err := q.ListVersionPhases(ctx, row.ID)
	if err != nil {
		return Version{}, err
	}
	byPhase := map[string]string{}
	for _, plan := range plans {
		byPhase[plan.Phase] = formatDate(plan.PlannedOn)
	}
	phases := make([]PhasePlan, 0, len(domain.AllPhases()))
	for _, phase := range domain.AllPhases() {
		phases = append(phases, PhasePlan{Phase: string(phase), PlannedOn: byPhase[string(phase)]})
	}
	return Version{ID: row.ID, Code: row.Code, Scope: row.Scope, Status: row.Status, Phases: phases}, nil
}
