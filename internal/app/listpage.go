package app

import (
	"slices"
	"strconv"
	"strings"

	"guanka/internal/domain"
)

// cut returns every item when limit and offset are both zero.
// Callers that omit a page (pickers, the backlog, exports) keep the full list.
func cut[T any](items []T, limit, offset int) ([]T, error) {
	if limit == 0 && offset == 0 {
		if items == nil {
			return []T{}, nil
		}
		return items, nil
	}
	lim, off, err := page(limit, offset)
	if err != nil {
		return nil, err
	}
	start := int(off)
	if start > len(items) {
		start = len(items)
	}
	end := start + int(lim)
	if end > len(items) {
		end = len(items)
	}
	return append([]T{}, items[start:end]...), nil
}

func applyOrder(cmp int, order string) int {
	if order == "desc" {
		return -cmp
	}
	return cmp
}

func cleanOrder(order string) (string, error) {
	order = strings.TrimSpace(order)
	if order == "" {
		return "asc", nil
	}
	if order != "asc" && order != "desc" {
		return "", invalid("query.order", "order must be asc or desc")
	}
	return order, nil
}

func orderRequirements(items []Requirement, sortKey, order string) ([]Requirement, error) {
	sortKey = strings.TrimSpace(sortKey)
	order = strings.TrimSpace(order)
	if sortKey == "" && order == "" {
		return items, nil
	}
	switch sortKey {
	case "created":
		if order == "" {
			order = "desc"
		}
	case "code", "name", "priority", "updated":
	default:
		return nil, invalid("query.sort", "sort must be code, name, priority, created, or updated")
	}
	dir, err := cleanOrder(order)
	if err != nil {
		return nil, err
	}
	out := append([]Requirement{}, items...)
	slices.SortStableFunc(out, func(a, b Requirement) int {
		cmp := compareRequirement(a, b, sortKey)
		if cmp == 0 {
			// Registrations in the same second follow the creation direction.
			cmp = compareCodeNumber(a.Code, b.Code, "REQ-")
			if sortKey != "created" {
				return cmp
			}
		}
		return applyOrder(cmp, dir)
	})
	return out, nil
}

func compareRequirement(a, b Requirement, key string) int {
	switch key {
	case "name":
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	case "priority":
		return priorityRank(a.Priority) - priorityRank(b.Priority)
	case "created":
		return strings.Compare(a.CreatedAt, b.CreatedAt)
	case "updated":
		return strings.Compare(a.UpdatedAt, b.UpdatedAt)
	default:
		return compareCodeNumber(a.Code, b.Code, "REQ-")
	}
}

func priorityRank(value string) int {
	switch value {
	case "low":
		return 1
	case "medium":
		return 2
	case "high":
		return 3
	default:
		return 0
	}
}

func orderTasks(items []Task, sortKey, order string) ([]Task, error) {
	sortKey = strings.TrimSpace(sortKey)
	order = strings.TrimSpace(order)
	if sortKey == "" {
		if order != "" {
			return nil, invalid("query.sort", "sort must be ref, name, priority, due, or status")
		}
		return items, nil
	}
	switch sortKey {
	case "ref", "code", "name", "priority", "due", "status":
	default:
		return nil, invalid("query.sort", "sort must be ref, name, priority, due, or status")
	}
	dir, err := cleanOrder(order)
	if err != nil {
		return nil, err
	}
	out := append([]Task{}, items...)
	type placed struct {
		task  Task
		index int
	}
	ranked := make([]placed, len(out))
	for i := range out {
		ranked[i] = placed{out[i], i}
	}
	slices.SortStableFunc(ranked, func(a, b placed) int {
		var cmp int
		if sortKey == "ref" || sortKey == "code" {
			cmp = compareTaskRef(a.task, b.task, a.index, b.index)
		} else {
			cmp = compareTask(a.task, b.task, sortKey)
		}
		if cmp == 0 {
			// Ties stay in numeric ref order. Descending does not flip the tie.
			return compareTaskRef(a.task, b.task, a.index, b.index)
		}
		return applyOrder(cmp, dir)
	})
	for i := range ranked {
		out[i] = ranked[i].task
	}
	return out, nil
}

func compareTask(a, b Task, key string) int {
	switch key {
	case "name":
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	case "priority":
		return a.Priority - b.Priority
	case "due":
		return compareOptionalText(a.DueOn, b.DueOn)
	case "status":
		return taskStatusRank(a.Status) - taskStatusRank(b.Status)
	default:
		return strings.Compare(a.Ref, b.Ref)
	}
}

// compareTaskRef orders requirement tasks by requirement number, then task
// number. A version-level task (no requirement) keeps its place in the unsorted
// list, after every requirement task. Descending flips that whole comparison.
func compareTaskRef(a, b Task, aIndex, bIndex int) int {
	if versionTask(a) != versionTask(b) {
		if versionTask(a) {
			return 1
		}
		return -1
	}
	if versionTask(a) {
		return compareInt(aIndex, bIndex)
	}
	if cmp := compareCodeNumber(a.Requirement, b.Requirement, "REQ-"); cmp != 0 {
		return cmp
	}
	return compareCodeNumber(a.Code, b.Code, "T")
}

func versionTask(task Task) bool { return task.Requirement == "" }

func taskStatusRank(status string) int {
	for i, item := range domain.AllTaskStatuses() {
		if string(item) == status {
			return i
		}
	}
	return len(domain.AllTaskStatuses())
}

func compareCodeNumber(a, b, prefix string) int {
	an, aok := codeNumber(a, prefix)
	bn, bok := codeNumber(b, prefix)
	if aok && bok {
		return compareInt(an, bn)
	}
	return strings.Compare(a, b)
}

func codeNumber(value, prefix string) (int, bool) {
	rest, ok := strings.CutPrefix(value, prefix)
	if !ok || rest == "" {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	if err != nil {
		return 0, false
	}
	return n, true
}

func compareInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func compareOptionalText(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	return strings.Compare(a, b)
}

func taskMatchesQuery(view Task, query string) bool {
	needle := strings.ToLower(trim(query))
	if needle == "" {
		return true
	}
	return strings.Contains(strings.ToLower(view.Ref), needle) ||
		strings.Contains(strings.ToLower(view.Name), needle) ||
		strings.Contains(strings.ToLower(view.Code), needle)
}
