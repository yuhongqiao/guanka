package domain

import "time"

// Import is not a general management permission. Closed snapshots also require the
// independent closure grant, including when backfilling an already closed bug.
func (g MemberGrants) AllowBugImport(role Role, closed bool) *Violation {
	if v := Allow(role, true, false, ActionWorkTask); v != nil {
		return v
	}
	if !g.ImportBugs {
		return forbidden("ask a project manager to enable Import historical bugs for this agent")
	}
	if closed {
		return g.AllowClosure(role, CloseBug)
	}
	return nil
}

// BugHistory is a source snapshot, not a sequence of actions by the importing agent.
type BugHistory struct {
	Status       string     `json:"status" jsonschema:"active, resolved or closed"`
	CreatedAt    time.Time  `json:"createdAt" jsonschema:"Original creation time, RFC3339 with zone"`
	Resolution   string     `json:"resolution,omitempty" jsonschema:"fixed, wontfix, duplicate, by_design, not_repro, deferred or external"`
	ResolvedAt   *time.Time `json:"resolvedAt,omitempty" jsonschema:"Required for resolved and closed; RFC3339"`
	ClosedAt     *time.Time `json:"closedAt,omitempty" jsonschema:"Required only for closed; RFC3339"`
	DuplicateOf  string     `json:"duplicateOf,omitempty" jsonschema:"Existing local bug code, only for duplicate"`
	FixedVersion string     `json:"fixedVersion,omitempty"`
}

func (h BugHistory) Validate(now time.Time) string {
	if h.CreatedAt.IsZero() || h.CreatedAt.Year() < 1 || h.CreatedAt.After(now) {
		return "createdAt must be a past timestamp"
	}
	switch BugStatus(h.Status) {
	case BugActive:
		if h.Resolution != "" || h.ResolvedAt != nil || h.ClosedAt != nil {
			return "an active bug cannot have a resolution or closing time"
		}
	case BugResolved, BugClosed:
		if !knownResolution(h.Resolution) || h.ResolvedAt == nil || h.ResolvedAt.Before(h.CreatedAt) || h.ResolvedAt.After(now) {
			return "provide a resolution and a resolvedAt between creation and now"
		}
		if (h.Status == string(BugClosed)) != (h.ClosedAt != nil) || (h.ClosedAt != nil && (h.ClosedAt.Before(*h.ResolvedAt) || h.ClosedAt.After(now))) {
			return "only closed bugs require closedAt between resolution and now"
		}
	default:
		return "choose active, resolved or closed"
	}
	if (h.Resolution == "duplicate") != (h.DuplicateOf != "") {
		return "specify duplicateOf only and always for duplicates"
	}
	if h.FixedVersion != "" && h.Resolution != "fixed" {
		return "only fixed bugs have a fix version"
	}
	return ""
}
