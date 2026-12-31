package app

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/render"
	"guanka/internal/store/storedb"
)

// ExportFile is a printable or downloaded document.
type ExportFile struct {
	Body        []byte
	ContentType string
	Disposition string
}

// Delivery returns one version's delivery list.
func (s *Service) Delivery(ctx context.Context, actor Actor, project, code string) (Delivery, error) {
	var out Delivery
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, view, row, err := s.versionForRead(ctx, q, actor, project, code)
		if err != nil {
			return err
		}
		out, err = s.assembleDelivery(ctx, q, m, row, view)
		return err
	})
	return out, err
}

// ExportDelivery renders the delivery list as HTML or CSV.
func (s *Service) ExportDelivery(ctx context.Context, actor Actor, project, code, format string) (ExportFile, error) {
	view, err := s.Delivery(ctx, actor, project, code)
	if err != nil {
		return ExportFile{}, err
	}
	company, err := s.savedCompanyName(ctx)
	if err != nil {
		return ExportFile{}, err
	}
	doc := deliveryDocument(view)
	doc.CompanyName = company
	switch format {
	case "html":
		body, err := render.DeliveryHTML(doc)
		if err != nil {
			return ExportFile{}, err
		}
		return ExportFile{
			Body: body, ContentType: "text/html; charset=utf-8",
			Disposition: "inline; filename=\"" + view.Version + "-delivery.html\"",
		}, nil
	case "csv":
		body, err := render.DeliveryCSV(doc)
		if err != nil {
			return ExportFile{}, err
		}
		return ExportFile{
			Body: body, ContentType: "text/csv; charset=utf-8",
			Disposition: "attachment; filename=\"" + view.Version + "-delivery.csv\"",
		}, nil
	default:
		return ExportFile{}, invalid("query.format", "format must be html or csv")
	}
}

// ListPlanChanges returns plan adjustments, newest first.
func (s *Service) ListPlanChanges(ctx context.Context, actor Actor, project, code string) (Page[PlanChange], error) {
	var out Page[PlanChange]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, _, row, err := s.versionForRead(ctx, q, actor, project, code)
		if err != nil {
			return err
		}
		rows, err := q.ListPlanChanges(ctx, storedb.ListPlanChangesParams{VersionID: row.ID, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0)
		for _, row := range rows {
			if row.Kind == "scope" {
				ids = append(ids, row.ID)
			}
		}
		codes := map[uuid.UUID][]string{}
		if len(ids) > 0 {
			links, err := q.ListPlanChangeRequirements(ctx, ids)
			if err != nil {
				return err
			}
			for _, link := range links {
				codes[link.PlanChangeID] = append(codes[link.PlanChangeID], link.Code)
			}
		}
		items := make([]PlanChange, 0, len(rows))
		for _, row := range rows {
			item := PlanChange{
				ID: row.ID, Phase: row.Phase, OldPlanned: formatDate(row.OldPlanned), NewPlanned: formatDate(row.NewPlanned),
				Reason: row.Reason, ChangedBy: row.ChangedByName, CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339),
				Kind: row.Kind, Action: row.ScopeAction, Requirements: codes[row.ID],
				MilestoneCode: row.MilestoneCode, MilestoneName: row.MilestoneName,
			}
			if row.MilestoneID != nil {
				item.MilestoneID = row.MilestoneID.String()
			}
			if row.Kind == "scope" {
				item.FromVersion = row.FromVersionCode
				item.ToVersion = row.ToVersionCode
				item.FromKind = row.FromKind
				item.ArchiveChange = row.ArchiveChange
				if item.Requirements == nil {
					item.Requirements = []string{}
				}
			}
			items = append(items, item)
		}
		out = Page[PlanChange]{Items: items, Total: len(items)}
		return nil
	})
	return out, err
}

// ReviewReport renders a printable acceptance form for one review.
func (s *Service) ReviewReport(ctx context.Context, actor Actor, project string, reviewID uuid.UUID) (ExportFile, error) {
	var file ExportFile
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, err := q.GetReviewInProject(ctx, storedb.GetReviewInProjectParams{ID: reviewID, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		view, err := s.reviewView(ctx, q, actor, m, row, false)
		if err != nil {
			return err
		}
		var leftovers *DeliveryLeftover
		if view.Phase == string(domain.PhaseRelease) {
			_, left, err := s.versionLeftovers(ctx, q, row.VersionID)
			if err != nil {
				return err
			}
			leftovers = &left
		}
		company, err := readCompanyName(ctx, q)
		if err != nil {
			return err
		}
		doc := reviewDocument(m.Project, view, leftovers)
		doc.CompanyName = company
		body, err := render.ReviewHTML(doc)
		if err != nil {
			return err
		}
		file = ExportFile{
			Body: body, ContentType: "text/html; charset=utf-8",
			Disposition: "inline; filename=\"" + view.Version + "-" + view.Phase + "-acceptance.html\"",
		}
		return nil
	})
	return file, err
}

func (s *Service) versionForRead(ctx context.Context, q *storedb.Queries, actor Actor, project, code string) (membership, Version, storedb.Version, error) {
	m, err := s.enter(ctx, q, actor, project)
	if err != nil {
		return membership{}, Version{}, storedb.Version{}, err
	}
	if err := m.can(domain.ActionView, false); err != nil {
		return membership{}, Version{}, storedb.Version{}, err
	}
	row, err := q.GetVersionByCode(ctx, storedb.GetVersionByCodeParams{ProjectID: m.Project.ID, Code: code})
	if errors.Is(err, pgx.ErrNoRows) {
		return membership{}, Version{}, storedb.Version{}, ErrNotFound
	}
	if err != nil {
		return membership{}, Version{}, storedb.Version{}, err
	}
	view, err := s.loadVersion(ctx, q, row, versionActions(m, row.Status))
	if err != nil {
		return membership{}, Version{}, storedb.Version{}, err
	}
	return m, view, row, nil
}

type deliveryReq struct {
	id           uuid.UUID
	code         string
	name         string
	number       int32
	statuses     map[domain.Phase]domain.Status
	notes        map[domain.Phase]string
	passedOn     map[domain.Phase]string
	backfilled   map[domain.Phase]bool
	appended     bool
	appendReason string
}

func (s *Service) assembleDelivery(ctx context.Context, q *storedb.Queries, m membership, row storedb.Version, view Version) (Delivery, error) {
	versionID := row.ID
	phases, err := q.ListRequirementPhasesForVersion(ctx, &versionID)
	if err != nil {
		return Delivery{}, err
	}
	byID := map[uuid.UUID]*deliveryReq{}
	order := make([]uuid.UUID, 0)
	for _, phase := range phases {
		item := byID[phase.RequirementID]
		if item == nil {
			item = &deliveryReq{
				id: phase.RequirementID, code: phase.RequirementCode, name: phase.RequirementName, number: phase.RequirementNumber,
				statuses: map[domain.Phase]domain.Status{}, notes: map[domain.Phase]string{}, passedOn: map[domain.Phase]string{},
				backfilled: map[domain.Phase]bool{}, appended: phase.RequirementAppended, appendReason: phase.RequirementAppendReason,
			}
			byID[phase.RequirementID] = item
			order = append(order, phase.RequirementID)
		}
		item.statuses[domain.Phase(phase.Phase)] = domain.Status(phase.Status)
		item.notes[domain.Phase(phase.Phase)] = phase.Note
		item.passedOn[domain.Phase(phase.Phase)] = s.passedDay(phase.Status, phase.PassedAt, phase.UpdatedAt)
		item.backfilled[domain.Phase(phase.Phase)] = phase.Backfilled
	}
	for i := 1; i < len(order); i++ {
		id := order[i]
		j := i
		for j > 0 && (byID[order[j-1]].number > byID[id].number || (byID[order[j-1]].number == byID[id].number && byID[order[j-1]].code > byID[id].code)) {
			order[j] = order[j-1]
			j--
		}
		order[j] = id
	}
	tasks, err := q.ListTaskEvidenceForVersion(ctx, row.ID)
	if err != nil {
		return Delivery{}, err
	}
	evidence := map[uuid.UUID][]string{}
	done := map[uuid.UUID]int{}
	devTasks := map[uuid.UUID]int{}
	links := map[uuid.UUID][]string{}
	for _, task := range tasks {
		if task.RequirementID == nil {
			continue
		}
		id := *task.RequirementID
		if domain.Phase(task.Phase) == domain.PhaseDevelopment {
			devTasks[id]++
		}
		if !domain.TaskCountsAsDone(domain.TaskStatus(task.Status)) {
			continue
		}
		done[id]++
		links[id] = mergeLinks(links[id], findLinks(task.Evidence))
		if text := clipText(task.Evidence, 500); text != "" {
			evidence[id] = append(evidence[id], text)
		}
	}
	artifacts, err := q.ListVersionArtifactLinks(ctx, &versionID)
	if err != nil {
		return Delivery{}, err
	}
	for _, artifact := range artifacts {
		var raw []string
		if len(artifact.ArtifactLinks) > 0 {
			if err := json.Unmarshal(artifact.ArtifactLinks, &raw); err != nil {
				return Delivery{}, err
			}
		}
		links[artifact.RequirementID] = mergeLinks(links[artifact.RequirementID], raw)
	}
	graph, err := s.loadTestGraph(ctx, q, m.Project.ID)
	if err != nil {
		return Delivery{}, err
	}
	blockers, err := q.ListOpenBlockersByRequirement(ctx, &versionID)
	if err != nil {
		return Delivery{}, err
	}
	deps, err := q.ListVersionDependencies(ctx, &versionID)
	if err != nil {
		return Delivery{}, err
	}
	leftovers, err := q.ListVersionConditionalReviews(ctx, &versionID)
	if err != nil {
		return Delivery{}, err
	}
	deploys, err := q.ListVersionLiveDeployments(ctx, &versionID)
	if err != nil {
		return Delivery{}, err
	}
	boundaries := map[uuid.UUID][]DeliveryBoundary{}
	for _, left := range leftovers {
		boundaries[left.RequirementID] = append(boundaries[left.RequirementID], DeliveryBoundary{
			Kind: "leftover", Text: left.Issues, Status: "conditional", Deadline: formatDate(left.Deadline),
		})
	}
	for _, blocker := range blockers {
		waiting := trim(blocker.WaitingOn)
		text := blocker.Summary
		if waiting != "" {
			text += "（等：" + waiting + "）"
		}
		boundaries[blocker.RequirementID] = append(boundaries[blocker.RequirementID], DeliveryBoundary{
			Kind: "blocker", Text: text, Status: "open", Summary: blocker.Summary, WaitingOn: waiting,
		})
	}
	for _, dep := range deps {
		needed := trim(dep.Needed)
		text := dep.Name + "（" + dep.Party + "，" + dependencyStatusName(dep.Status) + "）"
		if needed != "" {
			text += "。需要对方提供：" + needed
		}
		boundaries[dep.RequirementID] = append(boundaries[dep.RequirementID], DeliveryBoundary{
			Kind: "dependency", Text: text, Status: dep.Status, Needed: needed,
			Name: dep.Name, Party: dep.Party,
		})
	}
	deployed := map[uuid.UUID][]DeliveryDeploy{}
	for _, deploy := range deploys {
		deployed[deploy.RequirementID] = append(deployed[deploy.RequirementID], DeliveryDeploy{
			Environment: deploy.EnvironmentName, Purpose: deploy.Purpose,
			At: s.clockText(deploy.DeployedAt),
		})
	}
	items := make([]DeliveryItem, 0, len(order))
	released, doing, skipped := 0, 0, 0
	for _, id := range order {
		req := byID[id]
		class := domain.DeliveryClass(req.statuses)
		switch class {
		case "released":
			released++
		case "skipped":
			skipped++
		default:
			doing++
		}
		phaseRows := make([]DeliveryPhase, 0, len(domain.AllPhases()))
		bounds := append([]DeliveryBoundary{}, boundaries[id]...)
		for _, phase := range domain.AllPhases() {
			status := req.statuses[phase]
			if status == "" {
				status = domain.StatusNotStarted
			}
			phaseRows = append(phaseRows, DeliveryPhase{Phase: string(phase), Status: string(status), PassedOn: req.passedOn[phase]})
			if status == domain.StatusSkipped {
				note := trim(req.notes[phase])
				text := phaseLabel(phase)
				if note != "" {
					text += "：" + note
				}
				bounds = append(bounds, DeliveryBoundary{
					Kind: "skipped", Text: text, Status: string(status),
					Phase: string(phase), Note: note,
				})
			}
		}
		passed, failed, cases := requirementResults(graph, row.ID, id)
		backfill := ""
		if req.backfilled[domain.PhaseDevelopment] && req.statuses[domain.PhaseDevelopment] == domain.StatusPassed && devTasks[id] == 0 {
			backfill = backfillText(req.passedOn[domain.PhaseDevelopment], req.notes[domain.PhaseDevelopment])
		}
		items = append(items, DeliveryItem{
			Code: req.code, Name: req.name, Class: class, Phases: phaseRows,
			DoneTasks: done[id], Backfill: backfill, Evidence: listOf(evidence[id]), Links: listOf(links[id]),
			CaseCount: cases, Passed: passed, Failed: failed, PassRate: domain.PassRate(passed, failed),
			OpenBugs:    openBugCount(graph, id),
			Deployments: listOf(deployed[id]),
			Boundaries:  listOf(bounds),
			Appended:    req.appended, AppendReason: req.appendReason,
		})
	}
	baseline, err := s.deliveryBaseline(ctx, q, row.ID)
	if err != nil {
		return Delivery{}, err
	}
	removed, owed, err := s.versionLeftovers(ctx, q, row.ID)
	if err != nil {
		return Delivery{}, err
	}
	return Delivery{
		Project: m.Project.Code, ProjectName: m.Project.Name, Version: view.Code, Scope: view.Scope, Status: view.Status,
		Phases: gatePlans(view, s.gates(view, phases, nil)), Released: released, InProgress: doing, Skipped: skipped, Items: listOf(items),
		Removed: removed, Leftovers: owed, Baseline: baseline, BaselineLine: baselineLine(baseline),
	}, nil
}

// gatePlans copies the version plan and records each gate's pass date.
// The copy keeps the version list itself free of that date.
func gatePlans(view Version, gates []Gate) []PhasePlan {
	out := append([]PhasePlan(nil), view.Phases...)
	for i := range out {
		for _, gate := range gates {
			if gate.Phase == out[i].Phase && gate.PassedOn != "" {
				out[i].PassedOn = gate.PassedOn
				break
			}
		}
	}
	return out
}

func (s *Service) versionLeftovers(ctx context.Context, q *storedb.Queries, versionID uuid.UUID) ([]DeliveryRemoval, DeliveryLeftover, error) {
	rows, err := q.ListScopeRemovals(ctx, versionID)
	if err != nil {
		return nil, DeliveryLeftover{}, err
	}
	removed := make([]DeliveryRemoval, 0, len(rows))
	for _, row := range rows {
		to := row.ToVersion
		if row.ArchiveChange {
			to = "归档"
		} else if to == "" {
			to = "待排期"
		}
		removed = append(removed, DeliveryRemoval{
			Code: row.Code, Name: row.Name, To: to, Reason: row.Reason,
			At: row.CreatedAt.In(s.Now().Location()).Format("2006-01-02"),
		})
	}
	bugRows, err := q.ListOpenBugsForVersion(ctx, &versionID)
	if err != nil {
		return nil, DeliveryLeftover{}, err
	}
	bugs := make([]DeliveryNamed, 0, len(bugRows))
	for _, row := range bugRows {
		bugs = append(bugs, DeliveryNamed{Code: row.Code, Name: row.Title})
	}
	depRows, err := q.ListOpenDependenciesForVersion(ctx, &versionID)
	if err != nil {
		return nil, DeliveryLeftover{}, err
	}
	deps := make([]DeliveryNamed, 0, len(depRows))
	for _, row := range depRows {
		deps = append(deps, DeliveryNamed{Name: row.Name, Status: row.Status})
	}
	if removed == nil {
		removed = []DeliveryRemoval{}
	}
	phaseRows, err := q.ListRequirementPhasesForVersion(ctx, &versionID)
	if err != nil {
		return nil, DeliveryLeftover{}, err
	}
	open := make([]DeliveryOpenRequirement, 0)
	for _, item := range unfinishedInVersion(phaseRows) {
		open = append(open, DeliveryOpenRequirement{
			Code: item.Code, Name: item.Name, Phase: string(item.Phase), Status: string(item.Status),
		})
	}
	return removed, DeliveryLeftover{Bugs: bugs, Dependencies: deps, Removed: removed, OpenRequirements: open}, nil
}

func baselineLine(baseline *DeliveryBaseline) string {
	labels := map[string]string{
		domain.DocRequirements: "需求说明",
		domain.DocPrototype:    "原型",
		domain.DocDesign:       "开发方案",
		domain.DocTestPlan:     "测试方案",
	}
	byKind := map[string]int{}
	if baseline != nil {
		for _, doc := range baseline.Docs {
			if doc.Version > 0 {
				byKind[doc.Kind] = doc.Version
			}
		}
	}
	parts := make([]string, 0, 4)
	for _, kind := range domain.DocKinds() {
		text := "—"
		if version := byKind[kind]; version > 0 {
			text = "v" + strconv.Itoa(version)
		}
		parts = append(parts, labels[kind]+" "+text)
	}
	return strings.Join(parts, " · ")
}

func (s *Service) deliveryBaseline(ctx context.Context, q *storedb.Queries, versionID uuid.UUID) (*DeliveryBaseline, error) {
	row, err := q.LatestBaselineForVersion(ctx, versionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	docs, err := q.ListBaselineDocs(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	return &DeliveryBaseline{
		ID: row.ID.String(), Name: row.Name, At: row.CreatedAt.UTC().Format(time.RFC3339), Docs: docRefs(docs),
	}, nil
}

func requirementResults(g testGraph, versionID, requirementID uuid.UUID) (passed, failed, cases int) {
	ids := map[uuid.UUID]bool{}
	for _, row := range g.cases {
		if row.Status != string(domain.CaseActive) || row.RequirementID == nil || *row.RequirementID != requirementID {
			continue
		}
		cases++
		ids[row.ID] = true
	}
	run, ok := latestRequirementRun(g, versionID, ids)
	if !ok {
		return 0, 0, cases
	}
	for _, link := range g.linksByRun[run.ID] {
		if !ids[link.CaseID] {
			continue
		}
		switch domain.RunResult(link.Result) {
		case domain.ResultPass:
			passed++
		case domain.ResultFail:
			failed++
		}
	}
	return passed, failed, cases
}

func deliveryDocument(view Delivery) render.DeliveryDoc {
	plan := make([]string, 0, len(view.Phases))
	for _, phase := range view.Phases {
		plan = append(plan, planLine(phase))
	}
	rows := make([]render.DeliveryRow, 0, len(view.Items))
	for _, item := range view.Items {
		phases := make([]string, 0, len(item.Phases))
		for _, phase := range item.Phases {
			label := statusLabel(phase.Status)
			if phase.PassedOn != "" {
				label += " " + phase.PassedOn
			}
			phases = append(phases, label)
		}
		deploys := make([]string, 0, len(item.Deployments))
		for _, deploy := range item.Deployments {
			deploys = append(deploys, deploy.Environment+" "+deploy.At)
		}
		bounds := make([]string, 0, len(item.Boundaries))
		for _, bound := range item.Boundaries {
			text := bound.Text
			if bound.Deadline != "" {
				text += "（期限 " + bound.Deadline + "）"
			}
			bounds = append(bounds, text)
		}
		rate := "—"
		if item.Passed+item.Failed > 0 {
			rate = strconv.Itoa(item.PassRate) + "%"
		}
		mark := ""
		if item.Appended {
			mark = "追加"
		}
		rows = append(rows, render.DeliveryRow{
			Code: item.Code, Name: item.Name, Class: classLabel(item.Class), Phases: phases,
			DoneTasks: item.DoneTasks, Built: item.Backfill, Evidence: strings.Join(item.Evidence, "；"), Links: item.Links,
			CaseCount: item.CaseCount, Rate: rate, OpenBugs: item.OpenBugs,
			Deployments: strings.Join(deploys, "；"), Boundaries: strings.Join(bounds, "；"),
			Appended: mark, AppendReason: item.AppendReason,
		})
	}
	baselineName := "先打基线"
	baselineAt := ""
	baselineDocs := []string{"—", "—", "—", "—"}
	hasBaseline := view.Baseline != nil
	if hasBaseline {
		baselineName = view.Baseline.Name
		if len(view.Baseline.At) >= 10 {
			baselineAt = view.Baseline.At[:10]
		}
		byKind := map[string]string{}
		for _, doc := range view.Baseline.Docs {
			if doc.Version > 0 {
				byKind[doc.Kind] = "v" + strconv.Itoa(doc.Version)
			}
		}
		baselineDocs = make([]string, 0, 4)
		for _, kind := range domain.DocKinds() {
			text := byKind[kind]
			if text == "" {
				text = "—"
			}
			baselineDocs = append(baselineDocs, text)
		}
	}
	removed := make([]render.DeliveryRemovalDoc, 0, len(view.Removed))
	for _, item := range view.Removed {
		removed = append(removed, render.DeliveryRemovalDoc{Code: item.Code, Name: item.Name, To: item.To, Reason: item.Reason, At: item.At})
	}
	leftoverLines := leftoverLines(view.Leftovers)
	return render.DeliveryDoc{
		Project: view.Project, ProjectName: view.ProjectName, Version: view.Version, Scope: view.Scope,
		Plan: plan, Released: view.Released, InProgress: view.InProgress, Skipped: view.Skipped, Rows: rows,
		HasBaseline: hasBaseline, BaselineName: baselineName, BaselineAt: baselineAt, BaselineDocs: baselineDocs,
		BaselineLine: view.BaselineLine, Removed: removed, LeftoverLines: leftoverLines,
	}
}

func reviewFileDocs(files []ReviewFile) []render.ReviewFileDoc {
	if len(files) == 0 {
		return nil
	}
	out := make([]render.ReviewFileDoc, 0, len(files))
	for _, file := range files {
		label := strings.TrimSpace(file.Title)
		if label == "" {
			label = file.Path
		}
		out = append(out, render.ReviewFileDoc{Label: label, Commit: file.Commit, Note: reviewFileNote(file)})
	}
	return out
}

// reviewSyncNote is the comparison line under the covered requirements.
// The clock matches the other times on the acceptance form. A later failed
// sync adds a second line. No listed file means neither line.
func reviewSyncNote(items []ReviewItem) (show bool, at, failed string) {
	for _, item := range items {
		if len(item.Files) == 0 {
			continue
		}
		show = true
		at = "—"
		if item.SyncedAt != nil && !item.SyncedAt.IsZero() {
			at = item.SyncedAt.Format("2006-01-02 15:04")
		}
		if item.SyncFailedAt != nil && !item.SyncFailedAt.IsZero() {
			failed = item.SyncFailedAt.Format("2006-01-02 15:04")
		}
		return show, at, failed
	}
	return false, "", ""
}

func reviewFileNote(file ReviewFile) string {
	switch file.Status {
	case reviewFileChanged:
		note := "申请后又改过 / Changed after the request"
		if file.CurrentCommit != "" {
			note += "（现在 / now " + file.CurrentCommit + "）"
		}
		return note
	case reviewFileDeleted:
		return "已删除 / Deleted"
	case reviewFileAdded:
		return "申请后新增 / Added after the request"
	default:
		return ""
	}
}

func leftoverLines(left DeliveryLeftover) []string {
	lines := make([]string, 0, len(left.Bugs)+len(left.Dependencies)+len(left.Removed)+len(left.OpenRequirements))
	for _, bug := range left.Bugs {
		lines = append(lines, "缺陷 "+bug.Code+" "+bug.Name)
	}
	for _, dep := range left.Dependencies {
		text := "外部依赖 " + dep.Name
		if dep.Status != "" {
			text += "（" + dep.Status + "）"
		}
		lines = append(lines, text)
	}
	for _, item := range left.Removed {
		lines = append(lines, "移出 "+item.Code+" "+item.Name+" → "+item.To+"："+item.Reason)
	}
	for _, item := range left.OpenRequirements {
		lines = append(lines, "还没做完 "+item.Code+" "+item.Name+"（"+phaseLabel(domain.Phase(item.Phase))+" "+statusLabel(item.Status)+"）")
	}
	if len(lines) == 0 {
		return []string{"无"}
	}
	return lines
}

func reviewDocument(project storedb.Project, view Review, leftovers *DeliveryLeftover) render.ReviewDoc {
	items := make([]render.ReviewItemDoc, 0, len(view.Items))
	for _, item := range view.Items {
		items = append(items, render.ReviewItemDoc{
			Code: item.Requirement, Name: item.Name, Links: item.Links, Files: reviewFileDocs(item.Files),
		})
	}
	votes := make([]render.ReviewVoteDoc, 0, len(view.Approvers))
	for _, vote := range view.Approvers {
		checks := make([]render.ReviewCheckDoc, 0, len(vote.Checks))
		for _, check := range vote.Checks {
			checks = append(checks, render.ReviewCheckDoc{Text: check.Text, Result: checkLabel(check.Result)})
		}
		votedAt := ""
		if !vote.VotedAt.IsZero() {
			votedAt = vote.VotedAt.Format("2006-01-02 15:04")
		}
		votes = append(votes, render.ReviewVoteDoc{
			Name: vote.Name, Conclusion: conclusionLabel(vote.Conclusion), Comment: vote.Comment,
			VotedAt: votedAt, Issues: vote.Issues, Deadline: vote.Deadline,
			ShowLeftover: trim(vote.Issues) != "" || trim(vote.Deadline) != "", Checks: checks,
		})
	}
	rows := make([]render.ReviewCriterionRow, 0, len(view.Criteria))
	for _, text := range view.Criteria {
		cells := make([]string, len(view.Approvers))
		for i, vote := range view.Approvers {
			cells[i] = criterionCell(vote, text)
		}
		rows = append(rows, render.ReviewCriterionRow{Text: text, Cells: cells})
	}
	applicant := view.ApplicantName
	if view.ApplicantKind == "agent" {
		applicant = "AI（" + view.ApplicantName
		if view.OwnerName != "" {
			applicant += "·" + view.OwnerName
		}
		applicant += "）"
	}
	requested := ""
	if !view.CreatedAt.IsZero() {
		requested = view.CreatedAt.Format("2006-01-02 15:04")
	}
	showSync, syncAt, syncFailed := reviewSyncNote(view.Items)
	doc := render.ReviewDoc{
		Project: project.Code, ProjectName: project.Name, Version: view.Version, Phase: phaseLabel(domain.Phase(view.Phase)),
		Status: reviewOutcomeLabel(view.Status), Applicant: applicant, RequestedAt: requested,
		SelfCheck: view.SelfCheck, Issues: view.Issues, Deadline: view.Deadline,
		ShowLeftovers: trim(view.Issues) != "" || trim(view.Deadline) != "",
		Items:         items, Criteria: rows, Votes: votes,
		ShowFileSync: showSync, FileSyncAt: syncAt, SyncFailedAt: syncFailed,
	}
	if view.Phase == string(domain.PhaseTesting) || view.Phase == string(domain.PhaseRelease) {
		doc.ShowTesting = true
		if len(view.ApprovedTesting) > 0 {
			doc.ApprovedHeading = "批准时的测试情况，和现在不同的已标出 / Approved test results; differences from now are marked"
			doc.ApprovedLines = comparedTestingLines(view.ApprovedTesting, view.Testing)
		} else {
			doc.CurrentLines = testingLines(view.Testing)
		}
	}
	if leftovers != nil {
		doc.ShowVersionLeftover = true
		doc.VersionLeftovers = leftoverLines(*leftovers)
	}
	return doc
}

func testingLines(facts []TestingFact) []string {
	lines := make([]string, 0, len(facts))
	for _, fact := range facts {
		lines = append(lines, testingLine(fact, nil))
	}
	if len(lines) == 0 {
		return []string{"无 / None"}
	}
	return lines
}

// comparedTestingLines prints the approved figures. A number that differs from
// the live figure is marked beside it. The run code is not one of the nine counts.
func comparedTestingLines(approved, live []TestingFact) []string {
	by := map[string]TestingFact{}
	for _, fact := range live {
		by[fact.Requirement] = fact
	}
	lines := make([]string, 0, len(approved))
	for _, fact := range approved {
		now, ok := by[fact.Requirement]
		if !ok {
			lines = append(lines, testingLineMissing(fact))
			continue
		}
		lines = append(lines, testingLine(fact, &now))
	}
	if len(lines) == 0 {
		return []string{"无 / None"}
	}
	return lines
}

func testingLine(fact TestingFact, now *TestingFact) string {
	parts := []string{
		markedCount("用例", fact.CaseCount, pickCount(now, func(item TestingFact) int { return item.CaseCount }), false),
		markedCount("已执行", fact.Executed, pickCount(now, func(item TestingFact) int { return item.Executed }), false),
		markedCount("通过", fact.Passed, pickCount(now, func(item TestingFact) int { return item.Passed }), false),
		markedCount("失败", fact.Failed, pickCount(now, func(item TestingFact) int { return item.Failed }), false),
		markedCount("阻塞", fact.Blocked, pickCount(now, func(item TestingFact) int { return item.Blocked }), false),
		markedCount("跳过", fact.Skipped, pickCount(now, func(item TestingFact) int { return item.Skipped }), false),
		markedCount("未执行", fact.Pending, pickCount(now, func(item TestingFact) int { return item.Pending }), false),
		markedCount("通过率", fact.PassRate, pickCount(now, func(item TestingFact) int { return item.PassRate }), true),
		markedCount("未关闭缺陷", fact.OpenBugs, pickCount(now, func(item TestingFact) int { return item.OpenBugs }), false),
	}
	return fact.Requirement + " " + fact.Name + "：" + strings.Join(parts, "，")
}

func pickCount(now *TestingFact, value func(TestingFact) int) *int {
	if now == nil {
		return nil
	}
	n := value(*now)
	return &n
}

func testingLineMissing(fact TestingFact) string {
	note := "（现在 — / now —）"
	parts := []string{
		"用例 " + countText(fact.CaseCount, false) + note,
		"已执行 " + countText(fact.Executed, false) + note,
		"通过 " + countText(fact.Passed, false) + note,
		"失败 " + countText(fact.Failed, false) + note,
		"阻塞 " + countText(fact.Blocked, false) + note,
		"跳过 " + countText(fact.Skipped, false) + note,
		"未执行 " + countText(fact.Pending, false) + note,
		"通过率 " + countText(fact.PassRate, true) + note,
		"未关闭缺陷 " + countText(fact.OpenBugs, false) + note,
	}
	return fact.Requirement + " " + fact.Name + "：" + strings.Join(parts, "，")
}

func markedCount(label string, approved int, current *int, percent bool) string {
	text := label + " " + countText(approved, percent)
	if current != nil && *current != approved {
		text += "（现在 " + countText(*current, percent) + " / now " + countText(*current, percent) + "）"
	}
	return text
}

func countText(n int, percent bool) string {
	if percent {
		return strconv.Itoa(n) + "%"
	}
	return strconv.Itoa(n)
}

func backfillText(day, evidence string) string {
	day = trim(day)
	evidence = trim(evidence)
	switch {
	case day != "" && evidence != "":
		return "补录：" + day + "，" + evidence
	case day != "":
		return "补录：" + day
	case evidence != "":
		return "补录：" + evidence
	default:
		return "补录"
	}
}

func planLine(phase PhasePlan) string {
	planned := phase.PlannedOn
	if planned == "" {
		planned = "—"
	}
	actual := phase.PassedOn
	if actual == "" {
		actual = "—"
	}
	line := phaseLabel(domain.Phase(phase.Phase)) + "：计划 " + planned + " · 实际 " + actual
	if phase.Adjusted {
		baseline := phase.BaselineOn
		if baseline == "" {
			baseline = "—"
		}
		line += "（基线 " + baseline + "）"
	}
	return line
}

func classLabel(class string) string {
	switch class {
	case "released":
		return "已上线"
	case "skipped":
		return "不做"
	default:
		return "进行中"
	}
}

func statusLabel(status string) string {
	switch domain.Status(status) {
	case domain.StatusNotStarted:
		return "未开始"
	case domain.StatusInProgress:
		return "进行中"
	case domain.StatusPendingReview:
		return "待验收"
	case domain.StatusPassed:
		return "已通过"
	case domain.StatusBlocked:
		return "阻塞"
	case domain.StatusSkipped:
		return "不做"
	default:
		return status
	}
}

func dependencyStatusName(status string) string {
	switch domain.DependencyStatus(status) {
	case domain.DependencyWaiting:
		return "等资料"
	case domain.DependencyReceived:
		return "资料已到"
	case domain.DependencyDeveloping:
		return "开发中"
	case domain.DependencyIntegrating:
		return "联调中"
	case domain.DependencyDone:
		return "已完成"
	case domain.DependencyWont:
		return "不做"
	default:
		return status
	}
}

func reviewOutcomeLabel(status string) string {
	switch status {
	case string(domain.OutcomePending):
		return "待审"
	case string(domain.OutcomePassed):
		return "通过"
	case string(domain.OutcomeConditional):
		return "有条件通过"
	case string(domain.OutcomeRejected):
		return "不通过"
	case "withdrawn":
		return "已撤回"
	default:
		return status
	}
}

// criterionKey drops one list marker after the first ": ", so an old ballot that
// stored "REQ-001: - xxx" still lines up with the row "REQ-001: xxx". Text with
// no code prefix is compared as stored.
func criterionKey(text string) string {
	head, rest, ok := strings.Cut(text, ": ")
	if !ok {
		return text
	}
	return head + ": " + domain.StripListMarker(strings.TrimSpace(rest))
}

func criterionCell(vote Ballot, text string) string {
	if vote.Conclusion == "" || vote.Conclusion == string(domain.VotePending) {
		return "—"
	}
	want := criterionKey(text)
	for _, check := range vote.Checks {
		if criterionKey(check.Text) == want {
			return checkLabel(check.Result)
		}
	}
	return "—"
}

func conclusionLabel(value string) string {
	switch value {
	case "pass":
		return "通过"
	case "conditional":
		return "有条件通过"
	case "reject":
		return "不通过"
	case "pending":
		return "待投票"
	default:
		return value
	}
}

func checkLabel(value string) string {
	switch value {
	case "pass":
		return "通过"
	case "fail":
		return "不通过"
	case "na":
		return "不适用"
	default:
		return value
	}
}

func clipText(value string, limit int) string {
	value = trim(value)
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return string([]rune(value)[:limit]) + "…"
}

var linkPattern = regexp.MustCompile(`https?://[^\s<>"']+`)

func findLinks(text string) []string {
	found := linkPattern.FindAllString(text, -1)
	out := make([]string, 0, len(found))
	for _, raw := range found {
		out = append(out, strings.TrimRight(raw, ".,);]"))
	}
	return out
}

func mergeLinks(base, extra []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(base)+len(extra))
	for _, link := range append(append([]string{}, base...), extra...) {
		link = trim(link)
		if !domain.AcceptArtifactLink(link) || seen[link] {
			continue
		}
		seen[link] = true
		out = append(out, link)
	}
	return out
}
