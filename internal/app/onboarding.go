package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
	"guanka/templates"
)

const (
	maxBackfillItems = 60
	maxEvidenceRunes = 500
)

// TemplateItem is one built-in project template.
type TemplateItem struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Directory string `json:"directory"`
}

// OnboardingPhase is one stage on the onboarding page.
type OnboardingPhase struct {
	Phase      string `json:"phase"`
	Status     string `json:"status"`
	PassedOn   string `json:"passedOn,omitempty"`
	RowVersion int    `json:"rowVersion"`
	Backfilled bool   `json:"backfilled"`
}

// OnboardingRequirement is one requirement the manager can backfill.
type OnboardingRequirement struct {
	Code    string            `json:"code"`
	Name    string            `json:"name"`
	Version string            `json:"version"`
	Source  string            `json:"source"`
	Phases  []OnboardingPhase `json:"phases"`
}

// Onboarding is the onboarding window: progress, the text for the AI, and the phases.
type Onboarding struct {
	Onboarding           bool                    `json:"onboarding"`
	Template             string                  `json:"template"`
	PublicURL            string                  `json:"publicUrl"`
	Instructions         string                  `json:"instructions"`
	RepoBound            bool                    `json:"repoBound"`
	LastSyncAt           string                  `json:"lastSyncAt,omitempty"`
	LastSyncOk           bool                    `json:"lastSyncOk"`
	ImportedRequirements int                     `json:"importedRequirements"`
	BackfilledPhases     int                     `json:"backfilledPhases"`
	Dependencies         int                     `json:"dependencies"`
	AllowedActions       []string                `json:"allowedActions"`
	Requirements         []OnboardingRequirement `json:"requirements"`
}

// BackfillItem is one phase recorded as already passed.
type BackfillItem struct {
	Requirement string
	Phase       string
	PassedOn    string
	Evidence    string
	RowVersion  int
	when        time.Time
}

// ListTemplates returns the installed project templates.
func (s *Service) ListTemplates(ctx context.Context, actor Actor) (Page[TemplateItem], error) {
	if actor.Kind != KindHuman && actor.Kind != KindAgent {
		return Page[TemplateItem]{}, ErrUnauthenticated
	}
	files, err := templates.List()
	if err != nil {
		return Page[TemplateItem]{}, err
	}
	items := make([]TemplateItem, 0, len(files))
	for _, file := range files {
		items = append(items, TemplateItem{ID: file.ID, Name: file.Name, Directory: file.Directory})
	}
	return Page[TemplateItem]{Items: items, Total: len(items)}, nil
}

// RepoTemplate is the zip a repository starts from. Anyone who can view the project can download it.
func (s *Service) RepoTemplate(ctx context.Context, actor Actor, code string) (ExportFile, error) {
	var out ExportFile
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, code)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		body, err := templates.Zip(m.Project.Template, m.Project.Code, s.publicURL)
		if err != nil {
			return err
		}
		out = ExportFile{
			Body:        body,
			ContentType: "application/zip",
			Disposition: "attachment; filename=\"" + m.Project.Code + "-template.zip\"",
		}
		return nil
	})
	return out, err
}

// GetOnboarding returns the window, the counts, and every requirement's phases.
func (s *Service) GetOnboarding(ctx context.Context, actor Actor, code string) (Onboarding, error) {
	var out Onboarding
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, code)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		out, err = s.onboardingView(ctx, q, m)
		return err
	})
	return out, err
}

// Backfill marks phases passed without a review. The whole batch succeeds or nothing is written.
func (s *Service) Backfill(ctx context.Context, actor Actor, code string, items []BackfillItem) (Onboarding, error) {
	cleaned, err := s.cleanBackfill(items)
	if err != nil {
		return Onboarding{}, err
	}
	var out Onboarding
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, code)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionManage, false); err != nil {
			return err
		}
		project, err := q.LockProject(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		m.Project = project
		locked, err := s.lockBackfill(ctx, q, project.ID, cleaned)
		if err != nil {
			return err
		}
		today := s.Today().Format("2006-01-02")
		ordered := append([]BackfillItem(nil), cleaned...)
		sort.SliceStable(ordered, func(i, j int) bool {
			if ordered[i].Requirement != ordered[j].Requirement {
				return ordered[i].Requirement < ordered[j].Requirement
			}
			return domain.Phase(ordered[i].Phase).Index() < domain.Phase(ordered[j].Phase).Index()
		})
		type step struct {
			item  BackfillItem
			phase *backfillPhase
		}
		plan := make([]step, 0, len(ordered))
		for _, item := range ordered {
			req := locked[item.Requirement]
			if req.row.VersionID == nil {
				return &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: "schedule the requirement into a version before recording a passed phase"}
			}
			phase := domain.Phase(item.Phase)
			state := req.phases[phase]
			if state == nil {
				return &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: "that phase is not on the requirement"}
			}
			if int(state.row.Version) != item.RowVersion {
				return ErrConflict
			}
			var earlier []domain.Status
			for _, prev := range domain.AllPhases() {
				if prev == phase {
					break
				}
				if prevState := req.phases[prev]; prevState != nil {
					earlier = append(earlier, prevState.status)
				}
			}
			if v := domain.CanBackfill(domain.BackfillInput{
				Onboarding: project.Onboarding,
				Agent:      m.Agent,
				From:       state.status,
				Earlier:    earlier,
				Evidence:   item.Evidence,
				PassedOn:   item.PassedOn,
				Today:      today,
			}); v != nil {
				return v
			}
			state.status = domain.StatusPassed
			plan = append(plan, step{item: item, phase: state})
		}
		for _, one := range plan {
			updated, err := q.BackfillRequirementPhase(ctx, storedb.BackfillRequirementPhaseParams{
				ID: one.phase.row.ID, Version: one.phase.row.Version, Note: one.item.Evidence,
				PassedAt: &one.item.when, EditorUserID: &actor.UserID,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			summary := fmt.Sprintf("补录 %s 的%s阶段", one.item.Requirement, phaseLabel(domain.Phase(one.item.Phase)))
			if _, err := s.insertDecision(ctx, q, actor, project.ID, summary, one.item.Evidence, "通过日期 "+one.item.PassedOn); err != nil {
				return err
			}
			phaseID := updated.ID
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &project.ID, Action: "phase.backfilled", ObjectType: "requirement_phase", ObjectID: &phaseID,
				Label: one.item.Requirement, Detail: map[string]any{"phase": one.item.Phase, "passedOn": one.item.PassedOn},
			}); err != nil {
				return err
			}
			if one.item.Phase == string(domain.PhaseDesign) {
				req := locked[one.item.Requirement]
				if req.row.VersionID != nil {
					if err := s.maybeDesignBaseline(ctx, q, actor, project.ID, *req.row.VersionID); err != nil {
						return err
					}
				}
			}
		}
		out, err = s.onboardingView(ctx, q, m)
		return err
	})
	return out, err
}

// FinishOnboarding closes the window. Phases recorded before this stay passed.
func (s *Service) FinishOnboarding(ctx context.Context, actor Actor, code string) (Onboarding, error) {
	var out Onboarding
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, code)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionManage, false); err != nil {
			return err
		}
		project, err := q.LockProject(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		if v := domain.CanFinishOnboarding(project.Onboarding, m.Agent); v != nil {
			return v
		}
		if err := q.SetProjectOnboarding(ctx, storedb.SetProjectOnboardingParams{ID: project.ID, Onboarding: false}); err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &project.ID, Action: "onboarding.finished", ObjectType: "project", ObjectID: &project.ID, Label: project.Code,
		}); err != nil {
			return err
		}
		project.Onboarding = false
		m.Project = project
		out, err = s.onboardingView(ctx, q, m)
		return err
	})
	return out, err
}

func (s *Service) cleanBackfill(items []BackfillItem) ([]BackfillItem, error) {
	if len(items) == 0 {
		return nil, invalid("body.items", "choose at least one phase")
	}
	if len(items) > maxBackfillItems {
		return nil, invalid("body.items", "record at most 60 phases at a time")
	}
	seen := map[string]bool{}
	out := make([]BackfillItem, 0, len(items))
	for _, item := range items {
		item.Requirement = trim(item.Requirement)
		item.Phase = trim(item.Phase)
		item.PassedOn = trim(item.PassedOn)
		item.Evidence = trim(item.Evidence)
		if item.Requirement == "" {
			return nil, invalid("body.items", "a requirement code is required")
		}
		if !domain.Phase(item.Phase).Valid() {
			return nil, invalid("body.items", "unknown phase")
		}
		if item.RowVersion < 1 {
			return nil, invalid("body.items", "rowVersion is required")
		}
		when, err := s.parseDate(item.PassedOn)
		if err != nil {
			return nil, invalid("body.items", "use YYYY-MM-DD")
		}
		if utf8.RuneCountInString(item.Evidence) > maxEvidenceRunes {
			return nil, invalid("body.items", "keep the evidence within 500 characters")
		}
		key := item.Requirement + "\n" + item.Phase
		if seen[key] {
			return nil, invalid("body.items", "a phase is listed twice")
		}
		seen[key] = true
		item.when = when
		out = append(out, item)
	}
	return out, nil
}

type backfillPhase struct {
	row    storedb.RequirementPhase
	status domain.Status
}

type backfillReq struct {
	row    storedb.Requirement
	phases map[domain.Phase]*backfillPhase
}

func (s *Service) lockBackfill(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, items []BackfillItem) (map[string]*backfillReq, error) {
	codes := make([]string, 0)
	seen := map[string]bool{}
	for _, item := range items {
		if seen[item.Requirement] {
			continue
		}
		seen[item.Requirement] = true
		codes = append(codes, item.Requirement)
	}
	sort.Strings(codes)
	out := map[string]*backfillReq{}
	for _, code := range codes {
		row, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: projectID, Code: code})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		locked, err := q.LockRequirement(ctx, storedb.LockRequirementParams{ID: row.ID, ProjectID: projectID})
		if err != nil {
			return nil, err
		}
		phaseRows, err := q.LockRequirementPhases(ctx, locked.ID)
		if err != nil {
			return nil, err
		}
		phases := map[domain.Phase]*backfillPhase{}
		for i := range phaseRows {
			phase := domain.Phase(phaseRows[i].Phase)
			phases[phase] = &backfillPhase{row: phaseRows[i], status: domain.Status(phaseRows[i].Status)}
		}
		out[code] = &backfillReq{row: locked, phases: phases}
	}
	return out, nil
}

func (s *Service) onboardingView(ctx context.Context, q *storedb.Queries, m membership) (Onboarding, error) {
	imported, err := q.CountImportedRequirements(ctx, m.Project.ID)
	if err != nil {
		return Onboarding{}, err
	}
	backfilled, err := q.CountBackfilledPhases(ctx, m.Project.ID)
	if err != nil {
		return Onboarding{}, err
	}
	dependencies, err := q.CountProjectDependencies(ctx, m.Project.ID)
	if err != nil {
		return Onboarding{}, err
	}
	rows, err := q.ListOnboardingPhases(ctx, m.Project.ID)
	if err != nil {
		return Onboarding{}, err
	}
	order := make([]string, 0)
	byCode := map[string]*OnboardingRequirement{}
	for _, row := range rows {
		item := byCode[row.Code]
		if item == nil {
			item = &OnboardingRequirement{Code: row.Code, Name: row.Name, Version: row.VersionCode, Source: row.Source, Phases: []OnboardingPhase{}}
			byCode[row.Code] = item
			order = append(order, row.Code)
		}
		item.Phases = append(item.Phases, OnboardingPhase{
			Phase: row.Phase, Status: row.Status, RowVersion: int(row.Version), Backfilled: row.Backfilled,
			PassedOn: s.passedDay(row.Status, row.PassedAt, row.UpdatedAt),
		})
	}
	requirements := make([]OnboardingRequirement, 0, len(order))
	for _, code := range order {
		item := byCode[code]
		sort.SliceStable(item.Phases, func(i, j int) bool {
			return domain.Phase(item.Phases[i].Phase).Index() < domain.Phase(item.Phases[j].Phase).Index()
		})
		requirements = append(requirements, *item)
	}
	repoBound := false
	if _, err := q.GetRepoByProject(ctx, m.Project.ID); err == nil {
		repoBound = true
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Onboarding{}, err
	}
	lastAt, lastOK := "", false
	if last, err := s.lastSync(ctx, q, m.Project.ID); err != nil {
		return Onboarding{}, err
	} else if last != nil {
		lastAt = last.SyncedAt.In(s.Now().Location()).Format(time.RFC3339)
		lastOK = last.OK
	}
	actions := []string{"download"}
	if m.Project.Onboarding && m.can(domain.ActionManage, false) == nil {
		actions = append(actions, "backfill", "finish")
	}
	return Onboarding{
		Onboarding: m.Project.Onboarding, Template: m.Project.Template, PublicURL: s.publicURL,
		Instructions: onboardingInstructions(s.publicURL, m.Project.Code),
		RepoBound:    repoBound, LastSyncAt: lastAt, LastSyncOk: lastOK,
		ImportedRequirements: int(imported), BackfilledPhases: int(backfilled), Dependencies: int(dependencies),
		AllowedActions: m.shown(actions), Requirements: requirements,
	}, nil
}

func onboardingInstructions(publicURL, code string) string {
	base := publicURL
	return fmt.Sprintf(`把下面这段交给 AI。令牌放在环境变量 GUANKA_TOKEN 里，不要写进仓库。

系统地址：%s
看板：%s/projects/%s
MCP：%s/mcp

请用本项目的令牌读仓库，然后：
1. 用 create_requirement 把已有需求登记进需求池：pool 为 true，source 为 import，先不要指定版本。
2. 用 create_dependency 登记外部依赖（对方、类型、约定日期、关联的需求编号）。
3. 任务用导入或 create_task。前面的阶段在系统里通过之后，才能给后面的阶段建任务。
4. 停下来，让项目经理确认需求、排进版本，并把已经过了的阶段补录上。不要自己把阶段标成通过。
`, base, base, code, base)
}
