package mcp

import (
	"context"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

type bugListIn struct {
	Release            string `json:"release,omitempty" jsonschema:"published, unpublished, unnecessary, waiting, verifiable or preproduction"`
	ReleaseEnvironment string `json:"releaseEnvironment,omitempty" jsonschema:"environment UUID; scopes published and unpublished checks"`
	Resolver           string `json:"resolver,omitempty" jsonschema:"member UUID or me"`
	Trash              bool   `json:"trash,omitempty" jsonschema:"Requires deleteBugs; list only trashed bugs for recovery"`
	FixedVersion       string `json:"fixedVersion,omitempty"`
	Confirmation       string `json:"confirmation,omitempty" jsonschema:"pending or confirmed for active bugs"`
	ModuleID           string `json:"moduleId,omitempty" jsonschema:"ID from list_bug_modules or none for unclassified"`
	sortedPage
	Search      string `json:"search,omitempty"`
	Status      string `json:"status,omitempty" jsonschema:"active, resolved or closed"`
	Severity    string `json:"severity,omitempty"`
	Priority    string `json:"priority,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Assignee    string `json:"assignee,omitempty" jsonschema:"me or a member id"`
	Reporter    string `json:"reporter,omitempty"`
	Version     string `json:"version,omitempty"`
	Requirement string `json:"requirement,omitempty"`
	Open        bool   `json:"open,omitempty"`
	Ledger      bool   `json:"ledger,omitempty" jsonschema:"Include image IDs and ledger details"`
	HasImage    bool   `json:"hasImage,omitempty"`
}

func (in bugListIn) filter() app.BugFilter {
	return app.BugFilter{
		Confirmation: in.Confirmation, FixedVersion: in.FixedVersion, ModuleID: in.ModuleID, Search: in.Search, Status: in.Status, Severity: in.Severity, Priority: in.Priority, Kind: in.Kind,
		Release: in.Release, ReleaseEnvironment: in.ReleaseEnvironment, Resolver: in.Resolver,
		Assignee: in.Assignee, Reporter: in.Reporter, Version: in.Version, Requirement: in.Requirement, Open: in.Open,
		Trash: in.Trash, Ledger: in.Ledger, HasImage: in.HasImage, Sort: in.Sort, Order: in.Order, Limit: in.Limit, Offset: int(in.Offset),
	}
}

type assigneeIn struct {
	UserID  *uuid.UUID `json:"userId,omitempty" jsonschema:"Human userId from list_members; omit agentId"`
	AgentID *uuid.UUID `json:"agentId,omitempty" jsonschema:"AI agentId from list_members; omit userId"`
}

type reportBugIn struct {
	ModuleID *string `json:"moduleId,omitempty" jsonschema:"ID from list_bug_modules or empty to clear"`
	assigneeIn
	Title       string `json:"title"`
	Steps       string `json:"steps,omitempty"`
	Severity    int    `json:"severity,omitempty"`
	Priority    int    `json:"priority,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Version     string `json:"version,omitempty"`
	Requirement string `json:"requirement,omitempty"`
	Task        string `json:"task,omitempty"`
	DueOn       string `json:"dueOn,omitempty" jsonschema:"YYYY-MM-DD"`
}

type bugRefIn struct {
	Bug string `json:"bug" jsonschema:"Bug code, such as BUG-12"`
}

type bugEditIn struct {
	bugRefIn
	RowVersion int `json:"rowVersion"`
}

type updateBugIn struct {
	ModuleID *string `json:"moduleId,omitempty" jsonschema:"ID from list_bug_modules or empty to clear"`
	bugEditIn
	Title       *string `json:"title,omitempty"`
	Steps       *string `json:"steps,omitempty"`
	Severity    *int    `json:"severity,omitempty"`
	Priority    *int    `json:"priority,omitempty"`
	Kind        *string `json:"kind,omitempty"`
	Version     *string `json:"version,omitempty"`
	Requirement *string `json:"requirement,omitempty"`
	Task        *string `json:"task,omitempty"`
	DueOn       *string `json:"dueOn,omitempty"`
}

type resolutionIn struct {
	FixedVersion string `json:"fixedVersion,omitempty" jsonschema:"Optional fix version code, only for fixed"`
	Resolution   string `json:"resolution" jsonschema:"fixed, wontfix, duplicate, by_design, not_repro, deferred or external"`
	DuplicateOf  string `json:"duplicateOf,omitempty"`
}

type deriveBugIn struct {
	bugEditIn
	Title string `json:"title"`
}

type bugBatchIn struct {
	Items []struct {
		Code       string `json:"code"`
		RowVersion int    `json:"rowVersion"`
	} `json:"items"`
}

func (in bugBatchIn) changes() []app.BugChange {
	changes := make([]app.BugChange, len(in.Items))
	for i, item := range in.Items {
		changes[i] = app.BugChange{Code: item.Code, RowVersion: item.RowVersion}
	}
	return changes
}

func registerBugTools(s *sdkmcp.Server) {
	projectTool(s, "create_bug_module", "Create a project bug module. Check list_bug_modules.canCreate. Does not grant or require historical import.", func(ctx context.Context, w caller, in struct {
		Name string `json:"name"`
	}) (any, error) {
		return w.svc.SaveBugModule(ctx, w.actor, w.project, nil, in.Name, 0)
	})
	projectTool(s, "import_bugs", "Preview 1-100 historical bugs. Requires Import historical bugs, plus Close bugs for closed records. Explicit bug + rowVersion backfills an AI-reported bug without replacing its text. Omit bug to create or skip an existing source/externalId. Up to 10 disjoint batches may await review. Reusing a source/externalId or local bug replaces the entire overlapping preview. Show each preview to the user, wait for confirmation, then call once per batch with only its previewId and confirm=true within 10 minutes. Atomic per batch.", func(ctx context.Context, w caller, in app.BugImportInput) (any, error) {
		return w.svc.ImportBugs(ctx, w.actor, w.project, in)
	})
	projectTool(s, "list_bug_modules", "List shared project modules for bugs and requirements.", func(ctx context.Context, w caller, _ struct{}) (any, error) {
		return w.svc.ListBugModules(ctx, w.actor, w.project)
	})
	projectTool(s, "list_bugs", "Filter bugs. Defaults to newest created first. sort=status with order=asc groups active, resolved, closed. assignee=me lists yours. open excludes closed bugs. Use ledger for images and latest comment.", func(ctx context.Context, w caller, in bugListIn) (any, error) {
		return w.svc.ListBugs(ctx, w.actor, w.project, in.filter())
	})
	projectTool(s, "export_bugs", "Export all matching bugs as CSV, ignoring pagination.", func(ctx context.Context, w caller, in bugListIn) (any, error) {
		return csvResult(w.svc.ExportBugs(ctx, w.actor, w.project, in.filter()))
	})
	projectTool(s, "get_bug", "Read bug details, allowed actions and rowVersion.", func(ctx context.Context, w caller, in bugRefIn) (any, error) {
		return w.svc.GetBug(ctx, w.actor, w.project, in.Bug)
	})
	projectTool(s, "report_bug", "Report an active bug, optionally assign it. Severity and priority are 1 to 4.", func(ctx context.Context, w caller, in reportBugIn) (any, error) {
		return w.svc.ReportBug(ctx, w.actor, w.project, app.BugInput{ModuleID: in.ModuleID, Title: in.Title, Steps: in.Steps, Severity: in.Severity, Priority: in.Priority, Kind: in.Kind, Version: in.Version, Requirement: in.Requirement, Task: in.Task, DueOn: in.DueOn, UserID: in.UserID, AgentID: in.AgentID})
	})
	projectTool(s, "update_bug", "Edit an active bug using rowVersion from get_bug. Omitted fields are preserved.", func(ctx context.Context, w caller, in updateBugIn) (any, error) {
		row, err := w.svc.GetBug(ctx, w.actor, w.project, in.Bug)
		if err != nil {
			return nil, err
		}
		return w.svc.UpdateBug(ctx, w.actor, w.project, in.Bug, app.BugInput{
			ModuleID: in.ModuleID, Title: orCurrent(in.Title, row.Title), Steps: orCurrent(in.Steps, row.Steps), Severity: orCurrent(in.Severity, row.Severity),
			Priority: orCurrent(in.Priority, row.Priority), Kind: orCurrent(in.Kind, row.Kind), Version: orCurrent(in.Version, row.Version),
			Requirement: orCurrent(in.Requirement, row.Requirement), Task: orCurrent(in.Task, row.Task), DueOn: orCurrent(in.DueOn, row.DueOn), RowVersion: in.RowVersion,
		})
	})
	projectTool(s, "assign_bug", "Assign an active bug to a user or agent.", func(ctx context.Context, w caller, in struct {
		bugEditIn
		assigneeIn
	}) (any, error) {
		return w.svc.AssignBug(ctx, w.actor, w.project, in.Bug, in.UserID, in.AgentID, in.RowVersion)
	})
	projectTool(s, "assign_bugs", "Assign active bugs together. Supply code and rowVersion for each; one failure rolls back all.", func(ctx context.Context, w caller, in struct {
		bugBatchIn
		assigneeIn
	}) (any, error) {
		return w.svc.AssignBugs(ctx, w.actor, w.project, in.changes(), in.UserID, in.AgentID)
	})
	projectTool(s, "resolve_bug", "Resolve an active bug. duplicate needs duplicateOf. Closure requires separate verification and permission.", func(ctx context.Context, w caller, in struct {
		bugEditIn
		resolutionIn
	}) (any, error) {
		return w.svc.ResolveBug(ctx, w.actor, w.project, in.Bug, app.BugResolution{Resolution: in.Resolution, DuplicateOf: in.DuplicateOf, FixedVersion: in.FixedVersion}, in.RowVersion)
	})
	projectTool(s, "resolve_bugs", "Resolve active bugs together; one failure rolls back all. duplicate needs duplicateOf.", func(ctx context.Context, w caller, in struct {
		bugBatchIn
		resolutionIn
	}) (any, error) {
		return w.svc.ResolveBugs(ctx, w.actor, w.project, in.changes(), app.BugResolution{Resolution: in.Resolution, DuplicateOf: in.DuplicateOf, FixedVersion: in.FixedVersion})
	})
	projectTool(s, "confirm_bug", "A developer or manager acknowledges one active bug. Does not resolve it.", func(ctx context.Context, w caller, in bugEditIn) (any, error) {
		return w.svc.ConfirmBug(ctx, w.actor, w.project, in.Bug, in.RowVersion)
	})
	projectTool(s, "copy_bug", "Create an unassigned bug with a new title, copying the description, links and attachments, not history.", func(ctx context.Context, w caller, in deriveBugIn) (any, error) {
		return w.svc.CopyBug(ctx, w.actor, w.project, app.BugChange{Code: in.Bug, RowVersion: in.RowVersion}, in.Title)
	})
	projectTool(s, "convert_bug_to_requirement", "Create a linked backlog requirement with attachments once. Does not close the bug or replace its original requirement.", func(ctx context.Context, w caller, in deriveBugIn) (any, error) {
		return w.svc.ConvertBug(ctx, w.actor, w.project, app.BugChange{Code: in.Bug, RowVersion: in.RowVersion}, in.Title)
	})
	projectTool(s, "update_bugs", "Edit module and/or priority of 1-100 active bugs atomically. Omit to keep; empty moduleId clears the module.", func(ctx context.Context, w caller, in struct {
		bugBatchIn
		ModuleID *string `json:"moduleId,omitempty"`
		Priority *int    `json:"priority,omitempty"`
	}) (any, error) {
		return w.svc.UpdateBugs(ctx, w.actor, w.project, in.changes(), in.ModuleID, in.Priority)
	})
	projectTool(s, "reactivate_bugs", "Reopen 1-100 resolved or closed bugs with a reason. Return to each active resolver or unassign. Atomic.", func(ctx context.Context, w caller, in struct {
		bugBatchIn
		Reason string `json:"reason"`
	}) (any, error) {
		return w.svc.ReactivateBugs(ctx, w.actor, w.project, in.changes(), in.Reason)
	})
	projectTool(s, "reactivate_bug", "Reopen a resolved or closed bug with a reason.", func(ctx context.Context, w caller, in struct {
		bugEditIn
		Reason string `json:"reason"`
	}) (any, error) {
		return w.svc.ReactivateBug(ctx, w.actor, w.project, in.Bug, in.Reason, in.RowVersion)
	})
}
