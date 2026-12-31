package mcp

import (
	"context"
	"time"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

type requirementListIn struct {
	Handoff       string     `json:"handoff,omitempty" jsonschema:"pending, testing, returned, retest, verified or accepted"`
	ParticipantID *uuid.UUID `json:"participantId,omitempty"`
	ModuleID      string     `json:"moduleId,omitempty" jsonschema:"UUID from list_bug_modules or none for unclassified"`
	Status        string     `json:"status,omitempty" jsonschema:"Current phase status: not_started, in_progress, pending_review, blocked or done"`
	State         string     `json:"state,omitempty" jsonschema:"open (default) or closed or trash (requires deleteRequirements)"`
	sortedPage
	Version  string     `json:"version,omitempty"`
	Pool     bool       `json:"pool,omitempty" jsonschema:"true to search the backlog"`
	Phase    string     `json:"phase,omitempty"`
	Priority string     `json:"priority,omitempty"`
	Search   string     `json:"search,omitempty"`
	OwnerID  *uuid.UUID `json:"ownerId,omitempty"`
	Overview bool       `json:"overview,omitempty" jsonschema:"Skip body and acceptance text"`
}

func (in requirementListIn) filter() app.RequirementFilter {
	return app.RequirementFilter{Handoff: in.Handoff, ParticipantID: in.ParticipantID, ModuleID: in.ModuleID, State: in.State, Status: in.Status, Version: in.Version, Pool: in.Pool, Phase: in.Phase, Priority: in.Priority, Query: in.Search, OwnerID: in.OwnerID, Overview: in.Overview, Sort: in.Sort, Order: in.Order, Limit: in.Limit, Offset: int(in.Offset)}
}

type requirementFields struct {
	ModuleID     *string    `json:"moduleId,omitempty" jsonschema:"UUID from list_bug_modules; empty clears it"`
	DueOn        *string    `json:"dueOn,omitempty" jsonschema:"Expected completion YYYY-MM-DD; empty clears it"`
	Priority     string     `json:"priority,omitempty" jsonschema:"low, medium or high"`
	OwnerID      *string    `json:"ownerId,omitempty" jsonschema:"Human userId, empty clears the owner"`
	DocPath      *string    `json:"docPath,omitempty"`
	Body         *string    `json:"body,omitempty"`
	Acceptance   *string    `json:"acceptance,omitempty" jsonschema:"One acceptance criterion per line"`
	StoryPoints  *float64   `json:"storyPoints,omitempty"`
	Source       *string    `json:"source,omitempty" jsonschema:"internal, customer, testing, wechat, meeting, chat, email, verbal, contract, import or other"`
	RaisedBy     *string    `json:"raisedBy,omitempty" jsonschema:"Actual requester or team if known. Not the agent owner by default."`
	ConfirmedBy  *string    `json:"confirmedBy,omitempty"`
	ConfirmVia   *string    `json:"confirmVia,omitempty"`
	ConfirmedAt  *time.Time `json:"confirmedAt,omitempty" jsonschema:"RFC3339 timestamp of an existing confirmation"`
	Related      *string    `json:"related,omitempty" jsonschema:"Original requirement code, together with relation"`
	Relation     *string    `json:"relation,omitempty" jsonschema:"supplement or change"`
	AffectedDocs []string   `json:"affectedDocs,omitempty" jsonschema:"requirements, prototype, design, test_plan or none"`
}

func (in requirementFields) input(name string) (app.RequirementInput, error) {
	owner, err := parseOwner(deref(in.OwnerID))
	if err != nil {
		return app.RequirementInput{}, err
	}
	return app.RequirementInput{ModuleID: in.ModuleID, DueOn: in.DueOn, Name: name, Priority: in.Priority, OwnerID: owner, ClearOwner: in.OwnerID != nil && owner == nil,
		DocPath: deref(in.DocPath), DocPathSet: in.DocPath != nil, Body: in.Body, Acceptance: in.Acceptance, StoryPoints: in.StoryPoints,
		Source: in.Source, RaisedBy: in.RaisedBy, ConfirmedBy: in.ConfirmedBy, ConfirmVia: in.ConfirmVia, ConfirmedAt: in.ConfirmedAt,
		Related: in.Related, Relation: in.Relation, AffectedDocs: in.AffectedDocs, AffectedDocsSet: in.AffectedDocs != nil}, nil
}

type createRequirementIn struct {
	Team app.TeamInput `json:"team,omitempty"`
	requirementFields
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Pool    bool   `json:"pool,omitempty"`
	Join    string `json:"join,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type updateRequirementIn struct {
	RowVersion *int `json:"rowVersion,omitempty" jsonschema:"Revision from list or get to reject a stale edit"`
	requirementFields
	Requirement    string `json:"requirement"`
	Name           string `json:"name,omitempty"`
	ClearPoints    bool   `json:"clearPoints,omitempty"`
	ClearConfirmed bool   `json:"clearConfirmed,omitempty"`
}

type codesIn struct {
	Codes []string `json:"codes" jsonschema:"Requirement codes"`
}

type moveBatchIn struct {
	codesIn
	Version string `json:"version,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type taskFilterIn struct {
	sortedPage
	Requirement string `json:"requirement,omitempty" jsonschema:"none for version-level tasks"`
	Version     string `json:"version,omitempty"`
	Phase       string `json:"phase,omitempty"`
	Assignee    string `json:"assignee,omitempty" jsonschema:"me for tasks assigned to this agent"`
	Status      string `json:"status,omitempty"`
	Sprint      string `json:"sprint,omitempty" jsonschema:"current, none for unscheduled work or a sprint code such as S1"`
	Priority    string `json:"priority,omitempty"`
	Overdue     bool   `json:"overdue,omitempty"`
	Search      string `json:"search,omitempty"`
}

func (in taskFilterIn) filter() app.TaskFilter {
	limit := in.Limit
	if limit == 0 {
		limit = 200
	}
	return app.TaskFilter{Requirement: in.Requirement, Version: in.Version, Phase: in.Phase, Assignee: in.Assignee, Status: in.Status, Sprint: in.Sprint,
		Priority: in.Priority, Overdue: in.Overdue, Query: in.Search, Sort: in.Sort, Order: in.Order, Limit: limit, Offset: int(in.Offset)}
}

type taskImportIn struct {
	Version string `json:"version"`
	Text    string `json:"text"`
}

type taskDetailsIn struct {
	Priority *int     `json:"priority,omitempty"`
	Estimate *float64 `json:"estimateHours,omitempty"`
}

type taskDefaults struct {
	taskDetailsIn
	AssigneeUser  *uuid.UUID `json:"assigneeUserId,omitempty"`
	AssigneeAgent *uuid.UUID `json:"assigneeAgentId,omitempty"`
}

func (in taskDefaults) apply(task *app.TaskInput) {
	task.Priority, task.Estimate = in.Priority, in.Estimate
	task.AssigneeUser, task.AssigneeAgent = in.AssigneeUser, in.AssigneeAgent
}

type requirementActionIn struct {
	requirementIn
	RowVersion int  `json:"rowVersion" jsonschema:"Current revision from list_requirements"`
	Confirm    bool `json:"confirm,omitempty" jsonschema:"Required for delete only. Confirm the exact target with the user first."`
}

func registerWorkTools(s *sdkmcp.Server) {
	projectTool(s, "list_my_todos", "This agent's current tasks and bugs in this project. Use taskRef for get_task or code for get_bug/get_requirement. Bug status release means record a real deployment first, verify means review a deployed fix. Use existing tools and permissions; this does not claim or complete work.", func(ctx context.Context, w caller, in struct {
		paging
		Handoffs bool `json:"includeOwnerHandoffs,omitempty" jsonschema:"Include the owner's development and testing handoffs in this project; never product acceptance."`
	}) (any, error) {
		return w.svc.AgentTodos(ctx, w.actor, w.project, in.Handoffs, in.Limit, int(in.Offset))
	})
	projectTool(s, "handoff_requirements", "Use handoffActions on each requirement. Assign active human productId, developerId and testerId in team, or submit work already in testing (up to 50 items with code and rowVersion). Omit environment to keep it. The assigned tester can start, return with a note, or pass one test. Only if missing, supply team.developerId on return or team.productId on pass. Product acceptance and skipping gates are human only.", func(ctx context.Context, w caller, in app.HandoffInput) (any, error) {
		err := w.svc.ChangeHandoffs(ctx, w.actor, w.project, in)
		return map[string]bool{"changed": err == nil}, err
	})
	for action, description := range map[string]string{
		"close":   "Requires closeRequirements. Archive a requirement without passing its phases.",
		"reopen":  "Requires closeRequirements. Reopen a closed requirement.",
		"delete":  "Requires deleteRequirements and confirm=true. Move a requirement to trash.",
		"restore": "Requires deleteRequirements. Restore the prior state using list_requirements with state=trash.",
	} {
		projectTool(s, action+"_requirement", description+" Only a human manager can change approved version scope.", func(ctx context.Context, w caller, in requirementActionIn) (any, error) {
			err := w.svc.ChangeRequirementLifecycle(ctx, w.actor, w.project, in.Requirement, app.RequirementLifecycleChange{Action: action, RowVersion: in.RowVersion, Confirm: in.Confirm})
			return map[string]bool{"changed": err == nil}, err
		})
	}
	projectTool(s, "list_requirements", "Search requirements with filters and pagination. pool=true searches the backlog; overview=true omits long text.", func(ctx context.Context, w caller, in requirementListIn) (any, error) {
		if in.Limit == 0 {
			in.Limit = 50
		}
		return w.svc.ListRequirements(ctx, w.actor, w.project, in.filter())
	})
	projectTool(s, "export_requirements", "Export all matching requirements as CSV, ignoring pagination.", func(ctx context.Context, w caller, in requirementListIn) (any, error) {
		filter := in.filter()
		filter.Overview = true
		filter.Limit, filter.Offset = 0, 0
		return csvResult(w.svc.ExportRequirements(ctx, w.actor, w.project, filter))
	})
	projectTool(s, "create_requirement", "Register a requirement. pool=true puts it in the backlog. After the requirement gate the agent's request goes to the backlog with a placementNote. Confirmation fields record existing evidence only.", func(ctx context.Context, w caller, in createRequirementIn) (any, error) {
		input, err := in.input(in.Name)
		if err != nil {
			return nil, err
		}
		input.Team = in.Team
		input.Version, input.Pool, input.Join, input.Reason = in.Version, in.Pool, in.Join, in.Reason
		return w.svc.RegisterRequirement(ctx, w.actor, w.project, input)
	})
	projectTool(s, "update_requirement", "Edit requirement content, priority, owner, source, confirmation evidence, links or points. Omit unchanged fields.", func(ctx context.Context, w caller, in updateRequirementIn) (any, error) {
		input, err := in.input(in.Name)
		if err != nil {
			return nil, err
		}
		input.RowVersion = in.RowVersion
		input.ClearPoints, input.ClearConfirmed = in.ClearPoints, in.ClearConfirmed
		if in.ClearConfirmed {
			input.ConfirmedAt = nil
		}
		return w.svc.UpdateRequirement(ctx, w.actor, w.project, in.Requirement, input)
	})
	projectTool(s, "batch_move_requirements", "Move requirements together to a version or back to the pool if version is empty. Old plan links are removed. Same gate rules as move_requirement.", func(ctx context.Context, w caller, in moveBatchIn) (any, error) {
		return w.svc.MoveRequirements(ctx, w.actor, w.project, in.Codes, in.Version, in.Reason)
	})
	projectTool(s, "rank_requirement", "Reorder a requirement by zero-based position in its list.", func(ctx context.Context, w caller, in struct {
		requirementIn
		Index int `json:"index"`
	}) (any, error) {
		return w.svc.RankRequirement(ctx, w.actor, w.project, in.Requirement, in.Index)
	})
	projectTool(s, "start_next_phases", "Start the next available phase per requirement. Check individual results for blocked items.", func(ctx context.Context, w caller, in codesIn) (any, error) {
		return w.svc.StartNextPhases(ctx, w.actor, w.project, in.Codes)
	})
	projectTool(s, "list_tasks", "Filter tasks. requirement=none lists version tasks. assignee=me lists yours. sprint=current lists the running sprint.", func(ctx context.Context, w caller, in taskFilterIn) (any, error) {
		return w.svc.ListTasks(ctx, w.actor, w.project, in.filter())
	})
	projectTool(s, "export_tasks", "Export all matching tasks as CSV, ignoring pagination.", func(ctx context.Context, w caller, in taskFilterIn) (any, error) {
		filter := in.filter()
		filter.Limit, filter.Offset = 0, 0
		return csvResult(w.svc.ExportTasks(ctx, w.actor, w.project, filter))
	})
	projectTool(s, "get_task", "Read task details by ref or UUID.", func(ctx context.Context, w caller, in taskRefIn) (any, error) {
		return w.svc.GetTask(ctx, w.actor, w.project, in.Task)
	})
	projectTool(s, "update_task", "Change priority or estimated hours. Use update_task_plan for dates, lines and predecessors.", func(ctx context.Context, w caller, in struct {
		taskRefIn
		taskDetailsIn
		ClearEstimate bool `json:"clearEstimate,omitempty"`
	}) (any, error) {
		return w.svc.UpdateTask(ctx, w.actor, w.project, in.Task, app.TaskInput{Priority: in.Priority, Estimate: in.Estimate, ClearEstimate: in.ClearEstimate})
	})
	projectTool(s, "assign_task", "Assign or transfer a task to one active user or agent.", func(ctx context.Context, w caller, in struct {
		taskRefIn
		assigneeIn
	}) (any, error) {
		return w.svc.AssignTask(ctx, w.actor, w.project, in.Task, in.UserID, in.AgentID)
	})
	projectTool(s, "list_efforts", "Read all logged work on a task.", func(ctx context.Context, w caller, in taskRefIn) (any, error) {
		rows, err := w.svc.ListEfforts(ctx, w.actor, w.project, in.Task)
		return map[string]any{"items": rows}, err
	})
	projectTool(s, "preview_task_import", "Validate a WBS table without creating tasks.", func(ctx context.Context, w caller, in taskImportIn) (any, error) {
		return w.svc.PreviewTaskImport(ctx, w.actor, w.project, in.Version, in.Text)
	})
	projectTool(s, "commit_task_import", "Import the WBS table after preview_task_import. Send the same version and text.", func(ctx context.Context, w caller, in taskImportIn) (any, error) {
		return w.svc.CommitTaskImport(ctx, w.actor, w.project, in.Version, in.Text)
	})
}
