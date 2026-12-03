package app

import (
	"slices"
	"strings"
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
	if sortKey == "" {
		if order != "" {
			return nil, invalid("query.sort", "sort must be code, name, priority, or updated")
		}
		return items, nil
	}
	switch sortKey {
	case "code", "name", "priority", "updated":
	default:
		return nil, invalid("query.sort", "sort must be code, name, priority, or updated")
	}
	dir, err := cleanOrder(order)
	if err != nil {
		return nil, err
	}
	out := append([]Requirement{}, items...)
	slices.SortStableFunc(out, func(a, b Requirement) int {
		cmp := compareRequirement(a, b, sortKey)
		if cmp == 0 {
			return strings.Compare(a.Code, b.Code)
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
	case "updated":
		return strings.Compare(a.UpdatedAt, b.UpdatedAt)
	default:
		return strings.Compare(a.Code, b.Code)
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
	slices.SortStableFunc(out, func(a, b Task) int {
		cmp := compareTask(a, b, sortKey)
		if cmp == 0 {
			return strings.Compare(a.Ref, b.Ref)
		}
		return applyOrder(cmp, dir)
	})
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
		return strings.Compare(a.Status, b.Status)
	default:
		return strings.Compare(a.Ref, b.Ref)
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
