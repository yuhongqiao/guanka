package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// TaskPlanUpdate changes one task's plan fields. Nil pointers leave a value.
// An empty predecessors slice clears them. clearLine, clearStart and clearDue
// clear those fields. Predecessors and After are resolved from the WBS codes
// and task refs as they are at the start of the call.
type TaskPlanUpdate struct {
	Task         string
	Line         *string
	ClearLine    bool
	After        string
	First        bool
	StartsOn     *time.Time
	ClearStart   bool
	DueOn        *time.Time
	ClearDue     bool
	Predecessors *[]string
}

type planEdit struct {
	at         int // -1 when this is not one item of a batch
	id         uuid.UUID
	line       *string
	clearLine  bool
	after      string
	first      bool
	start      *time.Time
	clearStart bool
	due        *time.Time
	clearDue   bool
	preds      *[]string
	dates      bool
}

type editLine struct {
	id    uuid.UUID
	name  string
	fresh bool
	dirty bool
	ids   []uuid.UUID
}

type predLink struct {
	id   uuid.UUID
	kind string
}

type editTask struct {
	row      storedb.Task
	ref      string
	line     *uuid.UUID
	origLine *uuid.UUID
	start    *time.Time
	due      *time.Time
	preds    []predLink
	origPred []predLink
	origWBS  string
	touched  bool
}

type editState struct {
	version   uuid.UUID
	code      string
	lines     []*editLine
	tasks     map[uuid.UUID]*editTask
	wbs       map[string]uuid.UUID
	refs      map[string]uuid.UUID
	predEdits []predTouch
}

type predTouch struct {
	at int
	id uuid.UUID
}

// UpdateTaskPlans applies every edit in one transaction. One failure changes nothing.
// version empty uses the latest open version, the same as GetPlan. Task, after, and
// predecessor codes are resolved in that version.
func (s *Service) UpdateTaskPlans(ctx context.Context, actor Actor, project, version string, edits []TaskPlanUpdate) ([]Task, error) {
	if len(edits) == 0 {
		return nil, invalid("body.tasks", "add at least one task")
	}
	var out []Task
	err := s.tx(ctx, planLineConstraints, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionPlan, false); err != nil {
			return err
		}
		ver, err := s.planVersion(ctx, q, m.Project.ID, version)
		if err != nil {
			return err
		}
		graph, err := s.loadVersionPlan(ctx, q, m.Project.ID, ver.ID)
		if err != nil {
			return err
		}
		state := newEditState(graph, ver.Code, ver.ID)
		group := make([]planEdit, 0, len(edits))
		order := make([]uuid.UUID, 0, len(edits))
		for i, edit := range edits {
			id, ok := state.resolve(edit.Task)
			if !ok {
				return planInvalid(i, "task", fmt.Sprintf("no task %s in %s", ClipEcho(edit.Task), ver.Code))
			}
			task := state.tasks[id]
			if v := domain.CanEditTaskPlan(domain.TaskStatus(task.row.Status)); v != nil {
				return v
			}
			group = append(group, planEdit{
				at: i, id: id, line: edit.Line, clearLine: edit.ClearLine, after: edit.After, first: edit.First,
				start: edit.StartsOn, clearStart: edit.ClearStart, due: edit.DueOn, clearDue: edit.ClearDue,
				preds: edit.Predecessors, dates: true,
			})
			order = append(order, id)
		}
		if err := s.editPlans(ctx, q, actor, m, ver.ID, group, true); err != nil {
			return err
		}
		out = make([]Task, 0, len(order))
		for _, id := range order {
			row, err := q.GetTaskInProject(ctx, storedb.GetTaskInProjectParams{ID: id, ProjectID: m.Project.ID})
			if err != nil {
				return err
			}
			label, err := s.taskLabel(ctx, q, m.Project.ID, row)
			if err != nil {
				return err
			}
			view, err := s.presentTask(ctx, q, m, row, label)
			if err != nil {
				return err
			}
			out = append(out, view)
		}
		return nil
	})
	return out, err
}

func (s *Service) editPlans(ctx context.Context, q *storedb.Queries, actor Actor, m membership, versionID uuid.UUID, edits []planEdit, record bool) error {
	if _, err := s.lockOpenVersion(ctx, q, m, versionID); err != nil {
		return err
	}
	graph, err := s.loadVersionPlan(ctx, q, m.Project.ID, versionID)
	if err != nil {
		return err
	}
	version, err := s.versionByID(ctx, q, m.Project.ID, versionID)
	if err != nil {
		return err
	}
	state := newEditState(graph, version.Code, versionID)
	for _, edit := range edits {
		if err := state.apply(edit); err != nil {
			return err
		}
	}
	if v := state.cycle(); v != nil {
		return v
	}
	return state.write(ctx, q, s, actor, m, record)
}

func newEditState(graph planGraph, code string, versionID uuid.UUID) *editState {
	state := &editState{
		version: versionID, code: code,
		tasks: map[uuid.UUID]*editTask{}, wbs: map[string]uuid.UUID{}, refs: map[string]uuid.UUID{},
	}
	byLine := map[uuid.UUID][]storedb.Task{}
	for _, row := range graph.tasks {
		req := ""
		if row.RequirementID != nil {
			req = graph.reqCode[*row.RequirementID]
		}
		ref, _ := taskRef(row, req, code)
		task := &editTask{row: row, ref: ref, line: row.LineID, origLine: row.LineID, start: row.StartsOn, due: row.DueOn}
		state.tasks[row.ID] = task
		state.refs[ref] = row.ID
		state.refs[strings.ToLower(ref)] = row.ID
		state.refs[row.ID.String()] = row.ID
		if row.LineID != nil {
			byLine[*row.LineID] = append(byLine[*row.LineID], row)
		}
	}
	for _, line := range graph.lines {
		rows := byLine[line.ID]
		sortTasksByPosition(rows)
		item := &editLine{id: line.ID, name: line.Name, ids: make([]uuid.UUID, 0, len(rows))}
		for i, row := range rows {
			item.ids = append(item.ids, row.ID)
			wbs := domain.FormatWBS(int(line.Position), i+1)
			state.wbs[wbs] = row.ID
			state.tasks[row.ID].origWBS = wbs
		}
		state.lines = append(state.lines, item)
	}
	for _, dep := range graph.deps {
		task, ok := state.tasks[dep.TaskID]
		if !ok {
			continue
		}
		link := predLink{id: dep.PredecessorID, kind: dep.Kind}
		task.preds = append(task.preds, link)
		task.origPred = append(task.origPred, link)
	}
	return state
}

func (st *editState) apply(edit planEdit) error {
	task, ok := st.tasks[edit.id]
	if !ok {
		return invalid("body.task", "that task is not in this version")
	}
	if v := domain.CanEditTaskPlan(domain.TaskStatus(task.row.Status)); v != nil {
		return v
	}
	if edit.dates {
		start, due, v := domain.ApplyTaskDates(task.start, task.due, domain.DateChange{
			Due: edit.due, ClearDue: edit.clearDue, Start: edit.start, ClearStart: edit.clearStart,
		})
		if v != nil {
			return planDateInvalid(edit, task.start, task.due)
		}
		task.start, task.due = start, due
	}
	if edit.clearLine && (edit.line != nil || edit.first || strings.TrimSpace(edit.after) != "") {
		return planInvalid(edit.at, "line", "say either a line or clearing it")
	}
	if edit.clearLine {
		st.detach(task.row.ID)
		task.line = nil
	} else if edit.line != nil {
		if err := st.move(edit.at, task.row.ID, *edit.line, edit.first, edit.after); err != nil {
			return err
		}
	} else if edit.first || strings.TrimSpace(edit.after) != "" {
		if task.line == nil {
			return planInvalid(edit.at, "after", "a task needs a line before it can be ordered")
		}
		line := st.lineByID(*task.line)
		if line == nil {
			return planInvalid(edit.at, "line", fmt.Sprintf("no line in %s", st.code))
		}
		if err := st.placeOn(edit.at, task.row.ID, line, edit.first, edit.after); err != nil {
			return err
		}
	}
	if edit.preds != nil {
		if err := st.replacePreds(edit.at, task, *edit.preds); err != nil {
			return err
		}
		st.predEdits = append(st.predEdits, predTouch{at: edit.at, id: task.row.ID})
	}
	task.touched = true
	return nil
}

func (st *editState) move(at int, taskID uuid.UUID, name string, first bool, after string) error {
	cleaned, v := domain.CleanLineName(name)
	if v != nil {
		return planInvalid(at, "line", "enter a name")
	}
	return st.placeOn(at, taskID, st.ensureLine(cleaned), first, after)
}

func (st *editState) ensureLine(name string) *editLine {
	for _, line := range st.lines {
		if domain.SameLineName(line.name, name) {
			return line
		}
	}
	line := &editLine{id: uuid.New(), name: name, fresh: true, dirty: true}
	st.lines = append(st.lines, line)
	return line
}

func (st *editState) placeOn(at int, taskID uuid.UUID, line *editLine, first bool, after string) error {
	// Detach happens before PlaceIDs, so an item already on this line would look
	// new and land at the end. Leaving the line name unchanged means "keep the place".
	if !first && strings.TrimSpace(after) == "" {
		if task, ok := st.tasks[taskID]; ok && task.line != nil && *task.line == line.id {
			return nil
		}
	}
	st.detach(taskID)
	afterID := ""
	if strings.TrimSpace(after) != "" {
		id, ok := st.resolve(after)
		if !ok {
			return planInvalid(at, "after", fmt.Sprintf("no task %s in %s", ClipEcho(after), st.code))
		}
		afterID = id.String()
	}
	ids := make([]string, len(line.ids))
	for i, id := range line.ids {
		ids[i] = id.String()
	}
	next, v := domain.PlaceIDs(ids, taskID.String(), first, afterID)
	if v != nil {
		return planInvalid(at, "after", v.Message)
	}
	line.ids = make([]uuid.UUID, len(next))
	for i, text := range next {
		line.ids[i], _ = uuid.Parse(text)
	}
	line.dirty = true
	if task, ok := st.tasks[taskID]; ok {
		id := line.id
		task.line = &id
	}
	return nil
}

func (st *editState) detach(taskID uuid.UUID) {
	for _, line := range st.lines {
		kept := make([]uuid.UUID, 0, len(line.ids))
		removed := false
		for _, id := range line.ids {
			if id == taskID {
				removed = true
				continue
			}
			kept = append(kept, id)
		}
		if removed {
			line.ids = kept
			line.dirty = true
		}
	}
}

func (st *editState) lineByID(id uuid.UUID) *editLine {
	for _, line := range st.lines {
		if line.id == id {
			return line
		}
	}
	return nil
}

func (st *editState) resolve(ref string) (uuid.UUID, bool) {
	ref = strings.TrimSpace(ref)
	if id, ok := st.wbs[ref]; ok {
		return id, true
	}
	if id, ok := st.refs[ref]; ok {
		return id, true
	}
	if id, ok := st.refs[strings.ToLower(ref)]; ok {
		return id, true
	}
	return uuid.Nil, false
}

func (st *editState) replacePreds(at int, task *editTask, raw []string) error {
	tokens, v := domain.ParsePredecessors(strings.Join(raw, ";"))
	if v != nil {
		return planInvalid(at, "predecessors", fmt.Sprintf("%s: %s", v.Message, ClipEcho(strings.Join(raw, ";"))))
	}
	seen := map[uuid.UUID]bool{}
	preds := make([]predLink, 0, len(tokens))
	for j, token := range tokens {
		field := fmt.Sprintf("predecessors[%d]", j)
		id, ok := st.resolve(token.Ref)
		if !ok {
			return planInvalid(at, field, fmt.Sprintf("unknown predecessor %s in %s", ClipEcho(token.Ref), st.code))
		}
		if id == task.row.ID {
			return planInvalid(at, field, fmt.Sprintf("a task cannot depend on itself: %s", ClipEcho(token.Ref)))
		}
		if seen[id] {
			return planInvalid(at, field, fmt.Sprintf("a predecessor is listed twice: %s", ClipEcho(token.Ref)))
		}
		seen[id] = true
		preds = append(preds, predLink{id: id, kind: token.Kind})
	}
	task.preds = preds
	return nil
}

func (st *editState) cycle() *domain.Violation {
	edges := make([]domain.DepEdge, 0)
	for id, task := range st.tasks {
		for _, pred := range task.preds {
			edges = append(edges, domain.DepEdge{Task: id.String(), Pred: pred.id.String()})
		}
	}
	v := domain.FindCycle(edges, func(id string) string {
		uid, err := uuid.Parse(id)
		if err != nil {
			return id
		}
		if wbs := st.currentWBS(uid); wbs != "" {
			return wbs
		}
		if task, ok := st.tasks[uid]; ok {
			return task.ref
		}
		return id
	})
	if v == nil || v.Code != domain.CodePlanCycle {
		return v
	}
	onCycle := map[uuid.UUID]bool{}
	for _, name := range strings.Split(v.Message, " → ") {
		if id, ok := st.idByLabel(name); ok {
			onCycle[id] = true
		}
	}
	for _, touch := range st.predEdits {
		if touch.at < 0 || !onCycle[touch.id] {
			continue
		}
		v.Details = []domain.Detail{{
			Location: fmt.Sprintf("body.tasks[%d].predecessors", touch.at),
			Message:  v.Message,
		}}
		break
	}
	return v
}

func (st *editState) idByLabel(name string) (uuid.UUID, bool) {
	name = strings.TrimSpace(name)
	for id := range st.tasks {
		if st.currentWBS(id) == name {
			return id, true
		}
		if st.tasks[id].ref == name {
			return id, true
		}
	}
	return st.resolve(name)
}

func (st *editState) currentWBS(id uuid.UUID) string {
	for i, line := range st.lines {
		for pos, taskID := range line.ids {
			if taskID == id {
				return domain.FormatWBS(i+1, pos+1)
			}
		}
	}
	return ""
}

func (st *editState) write(ctx context.Context, q *storedb.Queries, s *Service, actor Actor, m membership, record bool) error {
	fresh := false
	for _, line := range st.lines {
		if line.fresh {
			fresh = true
		}
	}
	if fresh {
		if err := q.OffsetPlanLinePositions(ctx, st.version); err != nil {
			return err
		}
		for i, line := range st.lines {
			if !line.fresh {
				continue
			}
			row, err := q.InsertPlanLine(ctx, storedb.InsertPlanLineParams{
				ProjectID: m.Project.ID, VersionID: st.version, Position: int32(200000 + i), Name: line.name,
			})
			if err != nil {
				return err
			}
			for _, task := range st.tasks {
				if task.line != nil && *task.line == line.id {
					id := row.ID
					task.line = &id
				}
			}
			line.id = row.ID
			if err := s.record(ctx, q, actor, ActivityInput{
				ProjectID: &m.Project.ID, Action: "plan_line.created", ObjectType: "plan_line", ObjectID: &row.ID, Label: row.Name,
			}); err != nil {
				return err
			}
		}
		for i, line := range st.lines {
			if err := q.SetPlanLinePosition(ctx, storedb.SetPlanLinePositionParams{ID: line.id, Position: int32(i + 1)}); err != nil {
				return err
			}
		}
	}
	for _, task := range st.tasks {
		if task.line == nil && task.origLine != nil {
			if err := q.ClearTaskLine(ctx, task.row.ID); err != nil {
				return err
			}
		}
	}
	for _, line := range st.lines {
		if !line.dirty {
			continue
		}
		if err := q.OffsetTaskLinePositions(ctx, &line.id); err != nil {
			return err
		}
		for i, id := range line.ids {
			pos := int32(i + 1)
			lineID := line.id
			if err := q.SetTaskLine(ctx, storedb.SetTaskLineParams{ID: id, LineID: &lineID, LinePosition: &pos}); err != nil {
				return err
			}
		}
	}
	for _, task := range st.tasks {
		if !task.touched || !datesDiffer(task) {
			continue
		}
		if _, err := q.UpdateTaskPlan(ctx, storedb.UpdateTaskPlanParams{
			ID: task.row.ID, Priority: task.row.Priority, DueOn: task.due, EstimateHours: task.row.EstimateHours, StartsOn: task.start,
		}); err != nil {
			return err
		}
	}
	for _, task := range st.tasks {
		if !task.touched || samePredList(task.origPred, task.preds) {
			continue
		}
		if err := q.DeleteTaskPredecessors(ctx, task.row.ID); err != nil {
			return err
		}
		for _, pred := range task.preds {
			if err := q.InsertTaskDependency(ctx, storedb.InsertTaskDependencyParams{
				TaskID: task.row.ID, PredecessorID: pred.id, Kind: pred.kind,
			}); err != nil {
				return err
			}
		}
	}
	if !record {
		return nil
	}
	for _, task := range st.tasks {
		if !task.touched {
			continue
		}
		sentence := st.sentence(task)
		if sentence == "" {
			continue
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "task.updated", ObjectType: "task", ObjectID: &task.row.ID,
			Label:  planTag(task.ref, task.row.Name),
			Detail: map[string]any{"reason": sentence},
		}); err != nil {
			return err
		}
	}
	return nil
}

func (st *editState) sentence(task *editTask) string {
	label := st.currentWBS(task.row.ID)
	if label == "" {
		label = task.origWBS
	}
	if label == "" {
		label = task.ref
	}
	afterLine := ""
	if task.line != nil {
		if line := st.lineByID(*task.line); line != nil {
			afterLine = line.name
		}
	}
	beforeLine := ""
	if task.origLine != nil {
		if line := st.lineByID(*task.origLine); line != nil {
			beforeLine = line.name
		}
	}
	return changeSentence(label, planSnap{
		wbs: task.origWBS, line: beforeLine, start: shortPlanDay(task.row.StartsOn), due: shortPlanDay(task.row.DueOn),
		preds: st.predLabel(task.origPred, true), predKey: predLinkKey(task.origPred),
	}, planSnap{
		wbs: st.currentWBS(task.row.ID), line: afterLine, start: shortPlanDay(task.start), due: shortPlanDay(task.due),
		preds: st.predLabel(task.preds, false), predKey: predLinkKey(task.preds),
	})
}

func (st *editState) predLabel(preds []predLink, original bool) string {
	parts := make([]string, 0, len(preds))
	for _, pred := range preds {
		label := ""
		if original {
			if other, ok := st.tasks[pred.id]; ok {
				label = other.origWBS
			}
		} else {
			label = st.currentWBS(pred.id)
		}
		if label == "" {
			if other, ok := st.tasks[pred.id]; ok {
				label = other.ref
			}
		}
		parts = append(parts, label+" "+strings.ToUpper(pred.kind))
	}
	return strings.Join(parts, ";")
}

func linePtr(in TaskInput) *string {
	name := strings.TrimSpace(in.Line)
	if name == "" {
		return nil
	}
	return &name
}

func datesDiffer(task *editTask) bool {
	return !sameDay(task.start, task.row.StartsOn) || !sameDay(task.due, task.row.DueOn)
}

func samePredList(left, right []predLink) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i].id != right[i].id || left[i].kind != right[i].kind {
			return false
		}
	}
	return true
}

type pendingPlan struct {
	at  int // -1 when this is not one item of a batch
	id  uuid.UUID
	in  TaskInput
	ref string
}

// placePending puts a batch of new tasks onto lines. The tasks are already inserted.
// WBS labels in this batch win over codes already in the version.
func (s *Service) placePending(ctx context.Context, q *storedb.Queries, actor Actor, m membership, pending []pendingPlan) error {
	if !anyPendingPlan(pending) {
		return nil
	}
	groups := map[uuid.UUID][]pendingPlan{}
	order := make([]uuid.UUID, 0)
	for _, item := range pending {
		row, err := q.GetTaskInProject(ctx, storedb.GetTaskInProjectParams{ID: item.id, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		if _, ok := groups[row.VersionID]; !ok {
			order = append(order, row.VersionID)
		}
		groups[row.VersionID] = append(groups[row.VersionID], item)
	}
	for _, versionID := range order {
		if err := s.placeVersion(ctx, q, actor, m, versionID, groups[versionID]); err != nil {
			return err
		}
	}
	return nil
}

func anyPendingPlan(pending []pendingPlan) bool {
	for _, item := range pending {
		if hasPlanFields(item.in) {
			return true
		}
	}
	return false
}

func (s *Service) placeVersion(ctx context.Context, q *storedb.Queries, actor Actor, m membership, versionID uuid.UUID, pending []pendingPlan) error {
	if _, err := s.lockOpenVersion(ctx, q, m, versionID); err != nil {
		return err
	}
	graph, err := s.loadVersionPlan(ctx, q, m.Project.ID, versionID)
	if err != nil {
		return err
	}
	version, err := s.versionByID(ctx, q, m.Project.ID, versionID)
	if err != nil {
		return err
	}
	skip := map[uuid.UUID]bool{}
	for _, item := range pending {
		skip[item.id] = true
	}
	places, newLines, err := assignPending(graph, version.Code, pending, skip)
	if err != nil {
		return err
	}
	byName := map[string]storedb.PlanLine{}
	next := 1
	for _, line := range graph.lines {
		byName[line.Name] = line
		if int(line.Position) >= next {
			next = int(line.Position) + 1
		}
	}
	for _, name := range newLines {
		row, err := q.InsertPlanLine(ctx, storedb.InsertPlanLineParams{
			ProjectID: m.Project.ID, VersionID: versionID, Position: int32(next), Name: name,
		})
		if err != nil {
			return err
		}
		next++
		byName[row.Name] = row
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "plan_line.created", ObjectType: "plan_line", ObjectID: &row.ID, Label: row.Name,
		}); err != nil {
			return err
		}
	}
	for i, place := range places {
		if place.Line == "" {
			continue
		}
		line, ok := lineByFold(byName, place.Line)
		if !ok {
			return invalid("body.line", "that line is not in this version")
		}
		pos := int32(place.Position)
		if err := q.SetTaskLine(ctx, storedb.SetTaskLineParams{ID: pending[i].id, LineID: &line.ID, LinePosition: &pos}); err != nil {
			return err
		}
	}
	for i, place := range places {
		if pending[i].in.Predecessors == nil {
			continue
		}
		if err := q.DeleteTaskPredecessors(ctx, pending[i].id); err != nil {
			return err
		}
		for _, pred := range place.Preds {
			id := pred.ID
			if pred.Row >= 0 {
				id = pending[pred.Row].id.String()
			}
			predID, err := uuid.Parse(id)
			if err != nil {
				return err
			}
			if err := q.InsertTaskDependency(ctx, storedb.InsertTaskDependencyParams{
				TaskID: pending[i].id, PredecessorID: predID, Kind: pred.Kind,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func lineByFold(lines map[string]storedb.PlanLine, name string) (storedb.PlanLine, bool) {
	for key, line := range lines {
		if domain.SameLineName(key, name) {
			return line, true
		}
	}
	return storedb.PlanLine{}, false
}

func assignPending(graph planGraph, version string, pending []pendingPlan, skip map[uuid.UUID]bool) ([]domain.SheetPlace, []string, error) {
	idx := indexPlan(graph, version)
	counts := map[uuid.UUID]int{}
	for _, row := range graph.tasks {
		if skip[row.ID] || row.LineID == nil {
			continue
		}
		counts[*row.LineID]++
	}
	lines := make([]domain.SheetLine, 0, len(graph.lines))
	for _, line := range graph.lines {
		lines = append(lines, domain.SheetLine{Name: line.Name, Position: int(line.Position), Count: counts[line.ID]})
	}
	tasks := make([]domain.SheetTask, 0)
	for _, row := range graph.tasks {
		if skip[row.ID] {
			continue
		}
		tasks = append(tasks, domain.SheetTask{
			ID: row.ID.String(), WBS: idx.wbs[row.ID], Refs: []string{idx.ref[row.ID], row.ID.String()},
			Start: row.StartsOn, Due: row.DueOn,
		})
	}
	deps := make([]domain.SheetDep, 0, len(graph.deps))
	for _, dep := range graph.deps {
		if skip[dep.TaskID] || skip[dep.PredecessorID] {
			continue
		}
		deps = append(deps, domain.SheetDep{TaskID: dep.TaskID.String(), PredID: dep.PredecessorID.String()})
	}
	rows := make([]domain.SheetRow, len(pending))
	for i, item := range pending {
		row, _ := taskRow(graph, item.id)
		tokens, v := domain.ParsePredecessors(strings.Join(derefStrings(item.in.Predecessors), ";"))
		if v != nil {
			return nil, nil, v
		}
		rows[i] = domain.SheetRow{Label: item.in.WBS, Line: item.in.Line, Start: item.in.StartsOn, Due: row.DueOn, Preds: tokens}
	}
	places, newLines := domain.AssignSheet(lines, tasks, deps, rows)
	known := map[string]bool{}
	for _, task := range tasks {
		if task.WBS != "" {
			known[task.WBS] = true
		}
		for _, ref := range task.Refs {
			if ref != "" {
				known[ref] = true
				known[strings.ToLower(ref)] = true
			}
		}
	}
	for _, item := range pending {
		if label := strings.TrimSpace(item.in.WBS); label != "" {
			known[label] = true
		}
	}
	var blocked error
	cycleAt := -1
	cycleMsg := ""
	cycleSet := false
	for i, place := range places {
		if place.Reason == "" {
			continue
		}
		if strings.Contains(place.Reason, "→") {
			name := strings.TrimSpace(place.WBS)
			if name == "" {
				name = strings.TrimSpace(pending[i].in.WBS)
			}
			on := labelOnCycle(place.Reason, name)
			set := predsSet(pending[i].in.Predecessors)
			if cycleMsg == "" || (set && on && !cycleSet) {
				cycleAt = pending[i].at
				cycleMsg = place.Reason
				cycleSet = set && on
			}
			continue
		}
		if blocked == nil {
			blocked = planPlaceError(pending[i].at, version, place.Reason, pending[i].in, known)
		}
	}
	if blocked != nil {
		return nil, nil, blocked
	}
	if cycleMsg != "" {
		return nil, nil, cycleViolation(cycleAt, cycleMsg)
	}
	return places, newLines, nil
}

func labelOnCycle(reason, name string) bool {
	if name == "" {
		return false
	}
	for _, part := range strings.Split(reason, " → ") {
		if strings.TrimSpace(part) == name {
			return true
		}
	}
	return false
}

func predsSet(values *[]string) bool {
	if values == nil {
		return false
	}
	for _, item := range *values {
		if strings.TrimSpace(item) != "" {
			return true
		}
	}
	return false
}

func cycleViolation(at int, message string) *domain.Violation {
	v := &domain.Violation{Code: domain.CodePlanCycle, Message: message}
	if at >= 0 {
		v.Details = []domain.Detail{{
			Location: fmt.Sprintf("body.tasks[%d].predecessors", at),
			Message:  message,
		}}
	}
	return v
}

func taskRow(graph planGraph, id uuid.UUID) (storedb.Task, bool) {
	for _, row := range graph.tasks {
		if row.ID == id {
			return row, true
		}
	}
	return storedb.Task{}, false
}

func derefStrings(values *[]string) []string {
	if values == nil {
		return nil
	}
	return *values
}

func planInvalid(at int, field, message string) error {
	loc := "body." + field
	if at >= 0 {
		loc = fmt.Sprintf("body.tasks[%d].%s", at, field)
	}
	return invalid(loc, message)
}

func planDateInvalid(edit planEdit, start, due *time.Time) error {
	nextStart, nextDue := start, due
	if edit.clearDue {
		nextDue, nextStart = nil, nil
	}
	if edit.due != nil {
		nextDue = edit.due
	}
	if edit.clearStart {
		nextStart = nil
	}
	if edit.start != nil {
		nextStart = edit.start
	}
	field := "startsOn"
	if edit.start == nil && (edit.due != nil || edit.clearDue) {
		field = "dueOn"
	}
	return planInvalid(edit.at, field, startProblem(nextStart, nextDue))
}

func startProblem(start, due *time.Time) string {
	if start != nil && (due == nil || due.IsZero()) {
		return fmt.Sprintf("start %s needs a due date", formatDate(start))
	}
	if start != nil && due != nil {
		return fmt.Sprintf("start %s is after due %s", formatDate(start), formatDate(due))
	}
	return "a start date needs a due date, and it cannot be after the due date"
}

func planPlaceError(at int, version, reason string, in TaskInput, known map[string]bool) error {
	raw := derefStrings(in.Predecessors)
	switch reason {
	case "bad_start":
		return planInvalid(at, "startsOn", startProblem(in.StartsOn, in.DueOn))
	case "unknown_predecessor":
		j, ref := unknownPred(raw, known)
		return planInvalid(at, fmt.Sprintf("predecessors[%d]", j), fmt.Sprintf("unknown predecessor %s in %s", ClipEcho(ref), version))
	case "self_predecessor":
		_, ref := firstPred(raw)
		return planInvalid(at, "predecessors[0]", fmt.Sprintf("a task cannot depend on itself: %s", ClipEcho(ref)))
	case "duplicate_predecessor":
		_, ref := firstPred(raw)
		return planInvalid(at, "predecessors[0]", fmt.Sprintf("a predecessor is listed twice: %s", ClipEcho(ref)))
	case "duplicate_wbs":
		return planInvalid(at, "wbs", "a WBS label is used twice in this batch: "+ClipEcho(in.WBS))
	default:
		if strings.Contains(reason, "→") {
			return cycleViolation(at, reason)
		}
		return &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: reason}
	}
}

func unknownPred(raw []string, known map[string]bool) (int, string) {
	tokens, err := domain.ParsePredecessors(strings.Join(raw, ";"))
	if err != nil || len(tokens) == 0 {
		if len(raw) > 0 {
			return 0, strings.TrimSpace(raw[0])
		}
		return 0, ""
	}
	for i, token := range tokens {
		if !known[token.Ref] && !known[strings.ToLower(token.Ref)] {
			return i, token.Ref
		}
	}
	return 0, tokens[0].Ref
}

func firstPred(raw []string) (int, string) {
	tokens, err := domain.ParsePredecessors(strings.Join(raw, ";"))
	if err != nil || len(tokens) == 0 {
		if len(raw) > 0 {
			return 0, strings.TrimSpace(raw[0])
		}
		return 0, ""
	}
	return 0, tokens[0].Ref
}

func predLinkKey(preds []predLink) string {
	if len(preds) == 0 {
		return ""
	}
	parts := make([]string, len(preds))
	for i, pred := range preds {
		parts[i] = pred.id.String() + "/" + pred.kind
	}
	slices.Sort(parts)
	return strings.Join(parts, ",")
}
