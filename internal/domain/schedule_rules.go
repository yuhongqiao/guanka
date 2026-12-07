package domain

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Schedule rules are 模块设计 §22.2. Warnings are sentences the page shows;
// they do not refuse a save. Refusals are *Violation, like the other rules.

// CanEditSchedule is §22.2 rule 12. Creating and editing a line, a task's plan
// fields, or a milestone uses the same permission as registering a requirement.
func CanEditSchedule(role Role, agent bool) *Violation {
	return Allow(role, agent, false, ActionPlan)
}

// CanReachMilestone is §22.2 rule 9. Only a person with ActionPlan may mark a
// milestone reached. An agent is refused even when its role could plan.
func CanReachMilestone(role Role, agent bool) *Violation {
	if agent {
		return &Violation{Code: CodeForbidden, Message: "only a person can mark a milestone reached"}
	}
	return Allow(role, false, false, ActionPlan)
}

// CanUnreachMilestone is §22.2 rule 9. Undoing a reached milestone is only for
// a human project manager.
func CanUnreachMilestone(role Role, agent bool) *Violation {
	if agent {
		return &Violation{Code: CodeForbidden, Message: "only a person can undo a reached milestone"}
	}
	return Allow(role, false, false, ActionManage)
}

// CanDeleteMilestone is §22.2 rule 9. Deleting a milestone is only for a human
// project manager.
func CanDeleteMilestone(role Role, agent bool) *Violation {
	if agent {
		return &Violation{Code: CodeForbidden, Message: "only a person can delete a milestone"}
	}
	return Allow(role, false, false, ActionManage)
}

// CanDeleteLine is §22.2 rule 10. Deleting a line is only for a human project
// manager. The tasks stay, without a line.
func CanDeleteLine(role Role, agent bool) *Violation {
	if agent {
		return &Violation{Code: CodeForbidden, Message: "only a person can delete a line"}
	}
	return Allow(role, false, false, ActionManage)
}

// CleanLineName is §22.2 rule 1. The stored name keeps its inner spaces and
// the caller's capitals. Comparison uses SameLineName.
func CleanLineName(name string) (string, *Violation) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", &Violation{Code: CodeStatusNotAllowed, Message: "a line needs a name"}
	}
	return trimmed, nil
}

// SameLineName reports whether two line names are the same line. Comparison
// ignores surrounding space and case.
func SameLineName(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// LineColor is the 0–7 color index for a line. Position is 1-based. The page
// maps the index onto a fixed palette.
func LineColor(position int) int {
	if position < 1 {
		return 0
	}
	return (position - 1) % 8
}

// DateChange is a task's start and due edit. A nil date means "leave it".
type DateChange struct {
	Due        *time.Time
	ClearDue   bool
	Start      *time.Time
	ClearStart bool
}

// ApplyTaskDates is §22.2 rule 2. Clearing the due date clears the start.
// A start without a due date, or a start after the due date, is refused.
func ApplyTaskDates(start, due *time.Time, change DateChange) (*time.Time, *time.Time, *Violation) {
	nextDue := due
	nextStart := start
	if change.ClearDue {
		nextDue = nil
		nextStart = nil
	}
	if change.Due != nil {
		nextDue = change.Due
	}
	if change.ClearStart {
		nextStart = nil
	}
	if change.Start != nil {
		nextStart = change.Start
	}
	if nextStart != nil && (nextDue == nil || nextDue.IsZero()) {
		return nil, nil, &Violation{Code: CodeStatusNotAllowed, Message: "a start date needs a due date"}
	}
	if nextStart != nil && nextDue != nil && calendarDay(*nextStart).After(calendarDay(*nextDue)) {
		return nil, nil, &Violation{Code: CodeStatusNotAllowed, Message: "the start date cannot be after the due date"}
	}
	return nextStart, nextDue, nil
}

// FormatWBS is §22.1. Line and position are 1-based, so the 10th task of line 2 is 2.10.
func FormatWBS(line, position int) string {
	return strconv.Itoa(line) + "." + strconv.Itoa(position)
}

// ParseWBS reads a WBS code. 2.10 is line 2, position 10. It is not a float, so
// 2.10 and 2.1 are different. Leading zeros are refused.
func ParseWBS(text string) (line, position int, ok bool) {
	text = strings.TrimSpace(text)
	left, right, found := strings.Cut(text, ".")
	if !found || strings.Contains(right, ".") {
		return 0, 0, false
	}
	line, ok1 := plainPositive(left)
	position, ok2 := plainPositive(right)
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	return line, position, true
}

func plainPositive(text string) (int, bool) {
	if text == "" || (len(text) > 1 && text[0] == '0') {
		return 0, false
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

// PredToken is one predecessor reference and its kind, fs or ss.
type PredToken struct {
	Ref  string
	Kind string
}

// ParsePredecessors reads "2.1 FS；2.2 SS". Semicolon, comma, and the Chinese
// enumeration comma all separate items. A bare code is FS. Kind is case-insensitive.
func ParsePredecessors(text string) ([]PredToken, *Violation) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	parts := strings.FieldsFunc(text, func(r rune) bool {
		switch r {
		case ';', '；', ',', '，', '、':
			return true
		default:
			return false
		}
	})
	out := make([]PredToken, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		ref, kind := splitPred(part)
		if ref == "" || (kind != "fs" && kind != "ss") {
			return nil, &Violation{Code: CodeStatusNotAllowed, Message: "a predecessor is a task and FS or SS"}
		}
		out = append(out, PredToken{Ref: ref, Kind: kind})
	}
	return out, nil
}

func splitPred(part string) (string, string) {
	fields := strings.Fields(part)
	if len(fields) == 0 {
		return "", ""
	}
	if len(fields) == 1 {
		return fields[0], "fs"
	}
	kind := strings.ToLower(fields[len(fields)-1])
	if kind != "fs" && kind != "ss" {
		return "", ""
	}
	return strings.TrimSpace(strings.Join(fields[:len(fields)-1], " ")), kind
}

// FormatPredecessors writes tokens as "2.1 FS;2.2 SS". The parser accepts this.
func FormatPredecessors(items []PredToken) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		kind := strings.ToUpper(item.Kind)
		if kind != "FS" && kind != "SS" {
			kind = "FS"
		}
		parts = append(parts, item.Ref+" "+kind)
	}
	return strings.Join(parts, ";")
}

// DepEdge is one predecessor link. Task depends on Pred. IDs are opaque.
type DepEdge struct {
	Task string
	Pred string
}

// FindCycle is §22.2 rule 4. FS and SS are one graph. The message lists the
// WBS codes, for example "2.1 → 2.3 → 2.1". label names a task id. A self
// link and a repeated predecessor are refused before the search.
func FindCycle(edges []DepEdge, label func(id string) string) *Violation {
	next := map[string][]string{}
	seen := map[string]map[string]bool{}
	nodes := map[string]struct{}{}
	for _, edge := range edges {
		if edge.Task == "" || edge.Pred == "" {
			continue
		}
		if edge.Task == edge.Pred {
			return &Violation{Code: CodeStatusNotAllowed, Message: "a task cannot depend on itself"}
		}
		if seen[edge.Task] == nil {
			seen[edge.Task] = map[string]bool{}
		}
		if seen[edge.Task][edge.Pred] {
			return &Violation{Code: CodeStatusNotAllowed, Message: "a predecessor is listed twice"}
		}
		seen[edge.Task][edge.Pred] = true
		next[edge.Task] = append(next[edge.Task], edge.Pred)
		nodes[edge.Task] = struct{}{}
		nodes[edge.Pred] = struct{}{}
	}
	color := map[string]int{}
	stack := make([]string, 0)
	var cycle []string
	var walk func(string) bool
	walk = func(id string) bool {
		color[id] = 1
		stack = append(stack, id)
		for _, pred := range next[id] {
			if color[pred] == 1 {
				cycle = cycleFrom(stack, pred)
				return true
			}
			if color[pred] == 0 && walk(pred) {
				return true
			}
		}
		stack = stack[:len(stack)-1]
		color[id] = 2
		return false
	}
	order := make([]string, 0, len(nodes))
	for id := range nodes {
		order = append(order, id)
	}
	slices.Sort(order)
	for _, id := range order {
		if color[id] == 0 && walk(id) {
			names := make([]string, len(cycle))
			for i, item := range cycle {
				names[i] = label(item)
			}
			return &Violation{Code: CodeStatusNotAllowed, Message: strings.Join(names, " → ")}
		}
	}
	return nil
}

func cycleFrom(stack []string, start string) []string {
	from := 0
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i] == start {
			from = i
			break
		}
	}
	out := append([]string{}, stack[from:]...)
	return append(out, start)
}

// WarningTask is the task a warning is about.
type WarningTask struct {
	Status TaskStatus
	Start  *time.Time
	Due    *time.Time
}

// WarningPred is one predecessor of that task.
type WarningPred struct {
	Label  string
	Kind   string
	Status TaskStatus
	Start  *time.Time
	Due    *time.Time
}

// ScheduleWarnings is §22.2 rules 5 and 6. The sentences are for the page.
// A missing date skips that check. A cancelled predecessor is not unfinished.
// Only an in-progress task is warned about an unfinished FS predecessor.
func ScheduleWarnings(task WarningTask, preds []WarningPred) (conflicts, unfinished []string) {
	for _, pred := range preds {
		kind := strings.ToLower(pred.Kind)
		if kind == "fs" && task.Start != nil && pred.Due != nil && !calendarDay(*pred.Due).Before(calendarDay(*task.Start)) {
			conflicts = append(conflicts, fmt.Sprintf("前置 %s 的截止日期是 %s，这里 %s 就开始了", pred.Label, shortDay(*pred.Due), shortDay(*task.Start)))
		}
		if kind == "ss" && task.Start != nil && pred.Start != nil && calendarDay(*pred.Start).After(calendarDay(*task.Start)) {
			conflicts = append(conflicts, fmt.Sprintf("前置 %s 的开始日期是 %s，这里 %s 就开始了", pred.Label, shortDay(*pred.Start), shortDay(*task.Start)))
		}
		if task.Status == TaskStatusInProgress && kind == "fs" && predOpen(pred.Status) {
			unfinished = append(unfinished, fmt.Sprintf("前置 %s 还没完成", pred.Label))
		}
	}
	return conflicts, unfinished
}

func predOpen(status TaskStatus) bool {
	switch status {
	case TaskStatusCancelled, TaskStatusPendingReview, TaskStatusPassed:
		return false
	default:
		return true
	}
}

// Workdays is the Monday-to-Friday count from start through due, both included.
// A missing date is zero. Holidays are not removed.
func Workdays(start, due *time.Time) int {
	if start == nil || due == nil || start.IsZero() || due.IsZero() {
		return 0
	}
	from := calendarDay(*start)
	to := calendarDay(*due)
	if to.Before(from) {
		return 0
	}
	n := 0
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		switch day.Weekday() {
		case time.Saturday, time.Sunday:
		default:
			n++
		}
	}
	return n
}

// TaskOverdueDays is §22.2 rule 7. A due date before today on a task that is
// not pending review, passed, or cancelled. The due date itself is 0. The
// next day is 1. The count is calendar days.
func TaskOverdueDays(due *time.Time, status TaskStatus, today time.Time) int {
	if due == nil || due.IsZero() {
		return 0
	}
	switch status {
	case TaskStatusPendingReview, TaskStatusPassed, TaskStatusCancelled:
		return 0
	}
	return daysBetween(calendarDay(*due), calendarDay(today))
}

// MilestoneOverdueDays is §22.2 rule 7 for a milestone that is not reached.
func MilestoneOverdueDays(date time.Time, reached bool, today time.Time) int {
	if reached || date.IsZero() {
		return 0
	}
	return daysBetween(calendarDay(date), calendarDay(today))
}

// DaysUntil is the calendar days from today to date. Today is 0. A past date is 0.
func DaysUntil(date, today time.Time) int {
	return daysBetween(calendarDay(today), calendarDay(date))
}

func daysBetween(from, to time.Time) int {
	if !from.Before(to) {
		return 0
	}
	n := 0
	for day := from; day.Before(to); day = day.AddDate(0, 0, 1) {
		n++
	}
	return n
}

func calendarDay(value time.Time) time.Time {
	year, month, day := value.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func shortDay(value time.Time) string {
	_, month, day := value.Date()
	return fmt.Sprintf("%d-%02d", month, day)
}

// ProgressInput is one task in a rollup. Line empty means the task has no line.
type ProgressInput struct {
	Line   string
	Status TaskStatus
	Start  *time.Time
	Due    *time.Time
}

// Progress is §22.3 for one line or a whole version. DueCount is how many
// counted tasks are due before today, including ones already done.
type Progress struct {
	Done     int
	Total    int
	Percent  int
	DueCount int
	Overdue  int
	Start    string
	End      string
}

// Counted reports whether the task is in the plan and not cancelled.
func Counted(item ProgressInput) bool {
	if item.Status == TaskStatusCancelled {
		return false
	}
	return item.Line != "" || item.Start != nil || item.Due != nil
}

// UnscheduledTask is a task that is not cancelled and has neither a line nor a date.
func UnscheduledTask(item ProgressInput) bool {
	if item.Status == TaskStatusCancelled {
		return false
	}
	return item.Line == "" && item.Start == nil && item.Due == nil
}

// Summarize rolls up every counted task.
func Summarize(items []ProgressInput, today time.Time) Progress {
	return summarize(items, today, func(ProgressInput) bool { return true })
}

// SummarizeLine rolls up one line. line is compared with SameLineName.
func SummarizeLine(items []ProgressInput, line string, today time.Time) Progress {
	return summarize(items, today, func(item ProgressInput) bool {
		return SameLineName(item.Line, line)
	})
}

func summarize(items []ProgressInput, today time.Time, keep func(ProgressInput) bool) Progress {
	var out Progress
	var start, end *time.Time
	todayDay := calendarDay(today)
	for _, item := range items {
		if !keep(item) || !Counted(item) {
			continue
		}
		out.Total++
		if item.Status == TaskStatusPendingReview || item.Status == TaskStatusPassed {
			out.Done++
		}
		if item.Due != nil && calendarDay(*item.Due).Before(todayDay) {
			out.DueCount++
		}
		if TaskOverdueDays(item.Due, item.Status, today) > 0 {
			out.Overdue++
		}
		if item.Start != nil && (start == nil || calendarDay(*item.Start).Before(calendarDay(*start))) {
			value := *item.Start
			start = &value
		}
		if item.Due != nil && (end == nil || calendarDay(*item.Due).After(calendarDay(*end))) {
			value := *item.Due
			end = &value
		}
	}
	if out.Total > 0 {
		out.Percent = out.Done * 100 / out.Total
	}
	if start != nil {
		out.Start = calendarDay(*start).Format("2006-01-02")
	}
	if end != nil {
		out.End = calendarDay(*end).Format("2006-01-02")
	}
	return out
}

// LinkedProgress counts linked tasks, ignoring cancelled ones. Ready means
// every remaining linked task is pending review or passed, and there is at
// least one.
func LinkedProgress(statuses []TaskStatus) (done, linked int, ready bool) {
	for _, status := range statuses {
		if status == TaskStatusCancelled {
			continue
		}
		linked++
		if status == TaskStatusPendingReview || status == TaskStatusPassed {
			done++
		}
	}
	return done, linked, linked > 0 && done == linked
}

// MilestoneUnfinished reports a linked task that is not done and not cancelled.
func MilestoneUnfinished(statuses []TaskStatus) bool {
	for _, status := range statuses {
		if status == TaskStatusCancelled {
			continue
		}
		if status != TaskStatusPendingReview && status != TaskStatusPassed {
			return true
		}
	}
	return false
}

// CheckMilestoneName refuses a blank milestone name.
func CheckMilestoneName(name string) (string, *Violation) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", &Violation{Code: CodeStatusNotAllowed, Message: "a milestone needs a name"}
	}
	return trimmed, nil
}

// CheckMilestoneDateChange is §22.2 rule 8. A date change needs a reason.
func CheckMilestoneDateChange(changed bool, reason string) *Violation {
	if changed && strings.TrimSpace(reason) == "" {
		return &Violation{Code: CodeReasonRequired, Message: "changing a milestone date needs a reason"}
	}
	return nil
}

// CheckReached is §22.2 rule 9. The reached date cannot be after today. Linked
// tasks that are still open need a note. Cancelled tasks are ignored.
func CheckReached(reachedOn, today time.Time, unfinished bool, note string) *Violation {
	if calendarDay(reachedOn).After(calendarDay(today)) {
		return &Violation{Code: CodeStatusNotAllowed, Message: "the reached date cannot be after today"}
	}
	if unfinished && strings.TrimSpace(note) == "" {
		return &Violation{Code: CodeReasonRequired, Message: "unfinished linked tasks need a note"}
	}
	return nil
}

// CheckUnreach is §22.2 rule 9. Undoing a milestone needs a reason.
func CheckUnreach(reason string) *Violation {
	if strings.TrimSpace(reason) == "" {
		return &Violation{Code: CodeReasonRequired, Message: "undoing a milestone needs a reason"}
	}
	return nil
}

// PlaceIDs puts moving after after, or first, or at the end when it is new
// and neither first nor after is set. An existing id with neither stays put.
// ids is the current order. moving may already be in it.
func PlaceIDs(ids []string, moving string, first bool, after string) ([]string, *Violation) {
	if first && after != "" {
		return nil, &Violation{Code: CodeStatusNotAllowed, Message: "say either the first place or which item it follows"}
	}
	if after != "" && after == moving {
		return nil, &Violation{Code: CodeStatusNotAllowed, Message: "an item cannot follow itself"}
	}
	rest := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == moving {
			continue
		}
		rest = append(rest, id)
	}
	existed := len(rest) != len(ids)
	if first {
		return append([]string{moving}, rest...), nil
	}
	if after != "" {
		at := -1
		for i, id := range rest {
			if id == after {
				at = i
				break
			}
		}
		if at < 0 {
			return nil, &Violation{Code: CodeStatusNotAllowed, Message: "the item it should follow is not in this list"}
		}
		out := make([]string, 0, len(rest)+1)
		out = append(out, rest[:at+1]...)
		out = append(out, moving)
		out = append(out, rest[at+1:]...)
		return out, nil
	}
	if existed {
		return append([]string{}, ids...), nil
	}
	return append(rest, moving), nil
}

// SheetRow is one task a batch or an import wants to place.
type SheetRow struct {
	Label string
	Line  string
	Start *time.Time
	Due   *time.Time
	Preds []PredToken
}

// SheetLine is a line that already exists. Count includes cancelled tasks,
// because they keep their position.
type SheetLine struct {
	Name     string
	Position int
	Count    int
}

// SheetTask is a task already in the version.
type SheetTask struct {
	ID    string
	WBS   string
	Refs  []string
	Start *time.Time
	Due   *time.Time
}

// SheetDep is a predecessor that is already stored.
type SheetDep struct {
	TaskID string
	PredID string
}

// SheetPred is a resolved predecessor. Row >= 0 points at a row of this
// batch. Otherwise ID is an existing task.
type SheetPred struct {
	Row  int
	ID   string
	Kind string
}

// SheetPlace is where one row lands, and why it cannot.
type SheetPlace struct {
	WBS      string
	Line     string
	Position int
	Note     string
	Reason   string
	Preds    []SheetPred
}

// AssignSheet places rows at the end of each line, in row order, and checks
// dates, predecessor references, and cycles. One reason per row. newLines is
// the lines this batch would create, in first-seen order.
func AssignSheet(lines []SheetLine, tasks []SheetTask, deps []SheetDep, rows []SheetRow) ([]SheetPlace, []string) {
	slots := make([]lineSlot, 0, len(lines))
	for _, line := range lines {
		slots = append(slots, lineSlot{name: strings.TrimSpace(line.Name), position: line.Position, count: line.Count})
	}
	places := make([]SheetPlace, len(rows))
	labels := map[string]int{}
	for i, row := range rows {
		label := strings.TrimSpace(row.Label)
		if label != "" {
			if _, ok := labels[label]; ok {
				places[i].Reason = "duplicate_wbs"
			} else {
				labels[label] = i
			}
		}
		if _, _, v := ApplyTaskDates(nil, row.Due, DateChange{Due: row.Due, Start: row.Start}); v != nil && places[i].Reason == "" {
			places[i].Reason = "bad_start"
		}
		lineName := strings.TrimSpace(row.Line)
		if lineName == "" {
			if label != "" && places[i].Note == "" {
				places[i].Note = fmt.Sprintf("表里是 %s，导入后没有 WBS 编号", label)
			}
			continue
		}
		slot := findSlot(slots, lineName)
		if slot < 0 {
			next := 1
			for _, item := range slots {
				if item.position >= next {
					next = item.position + 1
				}
			}
			slots = append(slots, lineSlot{name: lineName, position: next, fresh: true})
			slot = len(slots) - 1
		}
		slots[slot].count++
		places[i].Line = slots[slot].name
		places[i].Position = slots[slot].count
		places[i].WBS = FormatWBS(slots[slot].position, slots[slot].count)
		if label != "" && label != places[i].WBS {
			places[i].Note = fmt.Sprintf("表里是 %s，导入后是 %s", label, places[i].WBS)
		}
	}
	newLines := make([]string, 0)
	for _, slot := range slots {
		if slot.fresh {
			newLines = append(newLines, slot.name)
		}
	}
	byWBS := map[string]string{}
	byRef := map[string]string{}
	for _, task := range tasks {
		if task.WBS != "" {
			if _, ok := byWBS[task.WBS]; !ok {
				byWBS[task.WBS] = task.ID
			}
		}
		for _, ref := range task.Refs {
			if ref != "" {
				byRef[ref] = task.ID
				byRef[strings.ToLower(ref)] = task.ID
			}
		}
	}
	rowID := func(i int) string { return fmt.Sprintf("row:%d", i) }
	for i, row := range rows {
		seen := map[string]bool{}
		for _, pred := range row.Preds {
			targetRow := -1
			targetID := ""
			if at, ok := labels[pred.Ref]; ok && places[at].Reason != "duplicate_wbs" {
				targetRow = at
				targetID = rowID(at)
			} else if id, ok := byWBS[pred.Ref]; ok {
				targetID = id
			} else if id, ok := byRef[pred.Ref]; ok {
				targetID = id
			} else if id, ok := byRef[strings.ToLower(pred.Ref)]; ok {
				targetID = id
			} else if places[i].Reason == "" {
				places[i].Reason = "unknown_predecessor"
				continue
			} else {
				continue
			}
			if targetRow == i || targetID == rowID(i) {
				if places[i].Reason == "" {
					places[i].Reason = "self_predecessor"
				}
				continue
			}
			key := targetID
			if seen[key] {
				if places[i].Reason == "" {
					places[i].Reason = "duplicate_predecessor"
				}
				continue
			}
			seen[key] = true
			places[i].Preds = append(places[i].Preds, SheetPred{Row: targetRow, ID: targetID, Kind: pred.Kind})
		}
	}
	edges := make([]DepEdge, 0, len(deps))
	for _, dep := range deps {
		edges = append(edges, DepEdge{Task: dep.TaskID, Pred: dep.PredID})
	}
	for i, place := range places {
		for _, pred := range place.Preds {
			edges = append(edges, DepEdge{Task: rowID(i), Pred: pred.ID})
		}
	}
	names := map[string]string{}
	for _, task := range tasks {
		name := task.WBS
		if name == "" && len(task.Refs) > 0 {
			name = task.Refs[0]
		}
		if name == "" {
			name = task.ID
		}
		names[task.ID] = name
	}
	for i, place := range places {
		name := place.WBS
		if name == "" {
			name = strings.TrimSpace(rows[i].Label)
		}
		if name == "" {
			name = rowID(i)
		}
		names[rowID(i)] = name
	}
	if v := FindCycle(edges, func(id string) string {
		if name, ok := names[id]; ok {
			return name
		}
		return id
	}); v != nil && strings.Contains(v.Message, "→") {
		parts := strings.Split(v.Message, " → ")
		inCycle := map[string]bool{}
		for _, part := range parts {
			inCycle[part] = true
		}
		for i, place := range places {
			if place.Reason != "" {
				continue
			}
			if inCycle[names[rowID(i)]] {
				places[i].Reason = v.Message
			}
		}
	}
	return places, newLines
}

type lineSlot struct {
	name     string
	position int
	count    int
	fresh    bool
}

func findSlot(slots []lineSlot, name string) int {
	for i, slot := range slots {
		if SameLineName(slot.name, name) {
			return i
		}
	}
	return -1
}
