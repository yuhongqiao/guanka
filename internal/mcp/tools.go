package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

func registerTools(server *sdkmcp.Server) {
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "get_board", Description: "Project board: version, gates, requirements, blockers, unfinished external dependencies, recent deployments, environments (id, name, purpose, url, login note, current version and commit, plus the id, name, and kind of test credentials an AI may read, without the secret), milestones (overdue ones, and the next unreached one with its date, days remaining, and linked-task progress), and versionTaskDone plus versionTaskTotal for version-level tasks (not on a requirement; cancelled left out; pending review and passed count as done, same as a requirement row)."}, getBoard)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "get_requirement", Description: "Requirement detail, its tasks, related external dependencies, environments it is deployed to, and the latest comments."}, getRequirement)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "list_tasks", Description: "List tasks. requirement=none lists version-level tasks. assignee=me lists yours. sprint=current lists the sprint in progress."}, listTasks)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "get_rules", Description: "Where files go, this project's gate criteria, and the progress-plan rules: what an AI may change and what it may not."}, getRules)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "create_requirement", Description: "Register a requirement. pool=true puts it in the backlog. If the named version has already passed the requirement gate, the requirement is placed in the backlog instead and placementNote says a project manager decides whether to add it to the version. related and relation link a supplement or a change in the same call; affectedDocs names the master documents it touches. Returns its code and the default document path."}, createRequirement)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "update_requirement", Description: "Change a requirement's name, body, acceptance criteria, or document path."}, updateRequirement)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "move_requirement", Description: "Move a requirement to a version, or to the backlog when version is empty. Its tasks leave the old version's plan in the same step: they come off the line, lose predecessors both ways, and lose links to that version's milestones. Start and due dates stay. After the requirement gate, only a project manager can move a requirement into or out of that version, and a reason is required. An agent is refused. A requirement that still has tasks cannot return to the backlog."}, moveRequirement)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "start_phase", Description: "Start a requirement phase that is not started."}, startPhase)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "create_task", Description: "Create a task on a requirement phase. Omit requirement to create a version-level task. Pass tasks to create several in one transaction; that call returns {tasks: [...]}. When tasks is set, omit phase and name. line is a line name and is created when missing. startsOn and dueOn are YYYY-MM-DD; a start requires a due date. wbs is a label for predecessors in this same call, not the stored number. predecessors are WBS labels or task refs, optionally followed by FS or SS; a bare code is FS. The result includes each task's computed WBS code. One failure creates nothing. A bad date or predecessor names that task in the batch and the value that was sent."}, createTask)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "claim_task", Description: "Claim a task by uuid or REQ-012/T3 or v1.0/T1."}, claimTask)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "log_effort", Description: "Log hours on a task. Updates spent hours and, when set, remaining hours."}, logEffort)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "get_doc", Description: "Read an online document or a repository document by its path. Returns Markdown or text, not HTML."}, getDoc)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "sync_repo", Description: "Fetch the bound repository and refresh the spec check. At most once a minute."}, syncRepo)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "save_doc", Description: "Create or update an online document. rowVersion 0 creates it. A stale rowVersion is a conflict."}, saveDoc)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "upload_attachment", Description: "Attach a base64 file to a requirement, task, bug, or dependency. One file cannot exceed the upload limit. This tool does not use the HTTP upload header. Callers of POST /api/projects/{project}/attachments must send X-Guanka-Upload: 1 and form fields objectType, objectId, and file."}, uploadAttachment)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "complete_task", Description: "Complete a task you claimed. Evidence is required: 测试命令和结果、提交号."}, completeTask)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "release_task", Description: "Release a task you claimed."}, releaseTask)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "request_review", Description: "Ask for phase acceptance. Covered requirements must be in progress and their tasks done. Artifact links must not be prototype preview URLs."}, requestReview)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "add_comment", Description: "Comment on requirement:REQ-012, task:<uuid>, review:<uuid>, bug:BUG-12, or dependency:<uuid>."}, addComment)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "report_blocker", Description: "Report a blocker and mark the current workable phase of each requirement. dependencyId optionally links an external dependency."}, reportBlocker)
	registerDependencyTools(server)
	registerBugTools(server)
	registerCaseTools(server)
	registerEnvTools(server)
	registerMasterTools(server)
	registerPlanTools(server)
}

type versionIn struct {
	Version string `json:"version,omitempty" jsonschema:"version code; empty uses the latest open version"`
}

func getBoard(ctx context.Context, req *sdkmcp.CallToolRequest, in versionIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Board{}, err
	}
	board, err := who.svc.Board(ctx, who.actor, who.project, in.Version, false)
	return nil, board, done(ctx, req, who, err)
}

type requirementIn struct {
	Requirement string `json:"requirement" jsonschema:"requirement code, such as REQ-012"`
}

type requirementOut struct {
	Requirement app.Requirement `json:"requirement"`
	Tasks       []app.Task      `json:"tasks"`
	Comments    []app.Comment   `json:"comments"`
}

func getRequirement(ctx context.Context, req *sdkmcp.CallToolRequest, in requirementIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, requirementOut{}, err
	}
	row, err := who.svc.GetRequirement(ctx, who.actor, who.project, in.Requirement)
	if err != nil {
		return nil, requirementOut{}, done(ctx, req, who, err)
	}
	tasks, err := who.svc.ListTasks(ctx, who.actor, who.project, app.TaskFilter{Requirement: in.Requirement, Limit: 200})
	if err != nil {
		return nil, requirementOut{}, done(ctx, req, who, err)
	}
	comments, err := who.svc.ListComments(ctx, who.actor, who.project, "requirement:"+in.Requirement, 20, 0)
	if err != nil {
		return nil, requirementOut{}, done(ctx, req, who, err)
	}
	return nil, requirementOut{Requirement: row, Tasks: tasks.Items, Comments: comments.Items}, done(ctx, req, who, nil)
}

type taskFilterIn struct {
	Requirement string `json:"requirement,omitempty" jsonschema:"requirement code, none for version-level tasks, or empty for all"`
	Version     string `json:"version,omitempty"`
	Phase       string `json:"phase,omitempty"`
	Assignee    string `json:"assignee,omitempty" jsonschema:"me for tasks assigned to this agent"`
	Status      string `json:"status,omitempty"`
	Sprint      string `json:"sprint,omitempty" jsonschema:"current for the sprint in progress, none for unscheduled work, or a sprint code such as S1"`
}

func listTasks(ctx context.Context, req *sdkmcp.CallToolRequest, in taskFilterIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Page[app.Task]{}, err
	}
	page, err := who.svc.ListTasks(ctx, who.actor, who.project, app.TaskFilter{
		Requirement: in.Requirement, Version: in.Version, Phase: in.Phase, Assignee: in.Assignee, Status: in.Status, Sprint: in.Sprint, Limit: 200,
	})
	return nil, page, done(ctx, req, who, err)
}

type rulesOut struct {
	FileRules []string          `json:"fileRules"`
	Phases    []app.PhaseConfig `json:"phases"`
	PlanRules []string          `json:"planRules"`
}

func getRules(ctx context.Context, req *sdkmcp.CallToolRequest, _ struct{}) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, rulesOut{}, err
	}
	phases, err := who.svc.ListPhaseConfigs(ctx, who.actor, who.project)
	if err != nil {
		return nil, rulesOut{}, done(ctx, req, who, err)
	}
	return nil, rulesOut{FileRules: []string{
		"需求放在 docs/1_需求，文件名以 REQ-编号 开头",
		"原型放在 docs/2_原型",
		"方案放在 docs/3_方案",
		"开发记录放在 docs/4_开发",
		"测试放在 docs/5_测试",
		"上线放在 docs/6_上线",
	}, Phases: phases, PlanRules: planRules()}, done(ctx, req, who, nil)
}

type createRequirementIn struct {
	Name         string   `json:"name"`
	Priority     string   `json:"priority,omitempty" jsonschema:"low, medium or high"`
	Version      string   `json:"version,omitempty"`
	DocPath      string   `json:"docPath,omitempty"`
	Pool         bool     `json:"pool,omitempty" jsonschema:"true registers the requirement into the backlog"`
	Body         string   `json:"body,omitempty"`
	Acceptance   string   `json:"acceptance,omitempty" jsonschema:"one acceptance line per line"`
	Related      string   `json:"related,omitempty" jsonschema:"original requirement code, together with relation"`
	Relation     string   `json:"relation,omitempty" jsonschema:"supplement or change"`
	AffectedDocs []string `json:"affectedDocs,omitempty" jsonschema:"requirements, prototype, design, test_plan, or none"`
	Join         string   `json:"join,omitempty" jsonschema:"ignored for an agent once the requirement gate has passed; the requirement goes to the backlog"`
	Reason       string   `json:"reason,omitempty"`
}

func createRequirement(ctx context.Context, req *sdkmcp.CallToolRequest, in createRequirementIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Requirement{}, err
	}
	input := app.RequirementInput{
		Name: in.Name, Priority: in.Priority, Version: in.Version, DocPath: in.DocPath, Pool: in.Pool,
		Join: in.Join, Reason: in.Reason,
	}
	if in.Body != "" {
		input.Body = &in.Body
	}
	if in.Acceptance != "" {
		input.Acceptance = &in.Acceptance
	}
	if in.Related != "" {
		related := in.Related
		input.Related = &related
	}
	if in.Relation != "" {
		relation := in.Relation
		input.Relation = &relation
	}
	if in.AffectedDocs != nil {
		input.AffectedDocs = in.AffectedDocs
		input.AffectedDocsSet = true
	}
	row, err := who.svc.RegisterRequirement(ctx, who.actor, who.project, input)
	return nil, row, done(ctx, req, who, err)
}

type moveRequirementIn struct {
	Requirement string `json:"requirement"`
	Version     string `json:"version,omitempty" jsonschema:"empty moves the requirement to the backlog"`
	Reason      string `json:"reason,omitempty" jsonschema:"required after the requirement gate; an agent cannot make that move"`
}

func moveRequirement(ctx context.Context, req *sdkmcp.CallToolRequest, in moveRequirementIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Requirement{}, err
	}
	page, err := who.svc.MoveRequirements(ctx, who.actor, who.project, []string{in.Requirement}, in.Version, in.Reason)
	if err != nil {
		return nil, app.Requirement{}, done(ctx, req, who, err)
	}
	if len(page.Items) == 0 {
		return nil, app.Requirement{}, done(ctx, req, who, app.ErrNotFound)
	}
	return nil, page.Items[0], done(ctx, req, who, nil)
}

type updateRequirementIn struct {
	Requirement string  `json:"requirement"`
	Name        string  `json:"name,omitempty"`
	DocPath     string  `json:"docPath,omitempty"`
	Body        *string `json:"body,omitempty"`
	Acceptance  *string `json:"acceptance,omitempty"`
}

func updateRequirement(ctx context.Context, req *sdkmcp.CallToolRequest, in updateRequirementIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Requirement{}, err
	}
	input := app.RequirementInput{Name: in.Name, Body: in.Body, Acceptance: in.Acceptance}
	if path := strings.TrimSpace(in.DocPath); path != "" {
		input.DocPath = path
		input.DocPathSet = true
	}
	row, err := who.svc.UpdateRequirement(ctx, who.actor, who.project, in.Requirement, input)
	return nil, row, done(ctx, req, who, err)
}

type startPhaseIn struct {
	Requirement string `json:"requirement"`
	Phase       string `json:"phase"`
}

func startPhase(ctx context.Context, req *sdkmcp.CallToolRequest, in startPhaseIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Requirement{}, err
	}
	row, err := who.svc.StartPhase(ctx, who.actor, who.project, in.Requirement, in.Phase, app.PhaseChange{})
	return nil, row, done(ctx, req, who, err)
}

type createTaskItem struct {
	Requirement  string   `json:"requirement,omitempty" jsonschema:"omit to create a version-level task"`
	Version      string   `json:"version,omitempty" jsonschema:"required for a version-level task"`
	Phase        string   `json:"phase"`
	Name         string   `json:"name"`
	DoneWhen     string   `json:"doneWhen,omitempty" jsonschema:"how to tell the task is done; omit if it is not known yet"`
	Line         string   `json:"line,omitempty" jsonschema:"line name; created when missing"`
	StartsOn     string   `json:"startsOn,omitempty" jsonschema:"YYYY-MM-DD; requires dueOn"`
	DueOn        string   `json:"dueOn,omitempty" jsonschema:"YYYY-MM-DD"`
	WBS          string   `json:"wbs,omitempty" jsonschema:"label for predecessors in this call; the stored number is computed"`
	Predecessors []string `json:"predecessors,omitempty" jsonschema:"WBS labels or task refs, optionally followed by FS or SS"`
}

type createTaskIn struct {
	Requirement  string           `json:"requirement,omitempty" jsonschema:"omit to create a version-level task"`
	Version      string           `json:"version,omitempty" jsonschema:"required for a version-level task"`
	Phase        string           `json:"phase,omitempty" jsonschema:"建一条时必填；用 tasks 时不填"`
	Name         string           `json:"name,omitempty" jsonschema:"建一条时必填；用 tasks 时不填"`
	DoneWhen     string           `json:"doneWhen,omitempty" jsonschema:"how to tell the task is done; omit if it is not known yet"`
	Line         string           `json:"line,omitempty" jsonschema:"line name; created when missing"`
	StartsOn     string           `json:"startsOn,omitempty" jsonschema:"YYYY-MM-DD; requires dueOn"`
	DueOn        string           `json:"dueOn,omitempty" jsonschema:"YYYY-MM-DD"`
	WBS          string           `json:"wbs,omitempty" jsonschema:"label for predecessors in this call; the stored number is computed"`
	Predecessors []string         `json:"predecessors,omitempty" jsonschema:"WBS labels or task refs, optionally followed by FS or SS"`
	Tasks        []createTaskItem `json:"tasks,omitempty" jsonschema:"create all of these in one transaction; a failure creates none"`
}

func createTask(ctx context.Context, req *sdkmcp.CallToolRequest, in createTaskIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Task{}, err
	}
	outer := strings.TrimSpace(in.Phase) != "" || strings.TrimSpace(in.Name) != ""
	if len(in.Tasks) > 0 {
		if outer {
			return nil, struct {
				Tasks []app.Task `json:"tasks"`
			}{}, done(ctx, req, who, taskShapeError(true))
		}
		drafts := make([]app.TaskDraft, 0, len(in.Tasks))
		for i, item := range in.Tasks {
			input, err := planTaskInput(item.Phase, item.Name, item.DoneWhen, item.Line, item.StartsOn, item.DueOn, item.WBS, fmt.Sprintf("tasks[%d].", i), item.Predecessors)
			if err != nil {
				return nil, struct {
					Tasks []app.Task `json:"tasks"`
				}{}, done(ctx, req, who, err)
			}
			drafts = append(drafts, app.TaskDraft{Requirement: item.Requirement, Version: item.Version, Input: input})
		}
		tasks, err := who.svc.CreateTasks(ctx, who.actor, who.project, drafts)
		// A bare list cannot be structuredContent. The TypeScript SDK only accepts an object.
		if tasks == nil {
			tasks = []app.Task{}
		}
		return nil, struct {
			Tasks []app.Task `json:"tasks"`
		}{Tasks: tasks}, done(ctx, req, who, err)
	}
	if strings.TrimSpace(in.Phase) == "" || strings.TrimSpace(in.Name) == "" {
		return nil, app.Task{}, done(ctx, req, who, taskShapeError(false))
	}
	input, err := planTaskInput(in.Phase, in.Name, in.DoneWhen, in.Line, in.StartsOn, in.DueOn, in.WBS, "", in.Predecessors)
	if err != nil {
		return nil, app.Task{}, done(ctx, req, who, err)
	}
	var task app.Task
	if in.Requirement == "" {
		task, err = who.svc.CreateVersionTask(ctx, who.actor, who.project, in.Version, input)
	} else {
		task, err = who.svc.CreateRequirementTask(ctx, who.actor, who.project, in.Requirement, input)
	}
	return nil, task, done(ctx, req, who, err)
}

// taskShapeError tells the caller which fields create one task and which create several.
// mixed is tasks together with the outer phase or name. That pair would look like an extra task.
func taskShapeError(mixed bool) *app.ValidationError {
	if mixed {
		return &app.ValidationError{Fields: []app.FieldError{{
			Location: "tasks",
			Message:  "用 tasks 时不要再给最外层的 phase 或 name，免得调用方以为会多建一条",
		}}}
	}
	return &app.ValidationError{Fields: []app.FieldError{{
		Location: "tasks",
		Message:  "建一条时给 phase 和 name；一次建多条时只给 tasks",
	}}}
}

type logEffortIn struct {
	Task           string   `json:"task" jsonschema:"uuid, REQ-012/T3, or v1.0/T1"`
	Hours          float64  `json:"hours"`
	SpentOn        string   `json:"spentOn,omitempty" jsonschema:"YYYY-MM-DD; empty means today"`
	RemainingHours *float64 `json:"remainingHours,omitempty" jsonschema:"remaining hours after this entry"`
	Note           string   `json:"note,omitempty"`
}

func logEffort(ctx context.Context, req *sdkmcp.CallToolRequest, in logEffortIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Task{}, err
	}
	task, err := who.svc.LogEffort(ctx, who.actor, who.project, in.Task, app.EffortInput{
		Hours: in.Hours, SpentOn: in.SpentOn, Remaining: in.RemainingHours, Note: in.Note,
	})
	return nil, task, done(ctx, req, who, err)
}

type taskRefIn struct {
	Task string `json:"task" jsonschema:"uuid, REQ-012/T3, or v1.0/T1"`
}

func claimTask(ctx context.Context, req *sdkmcp.CallToolRequest, in taskRefIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Task{}, err
	}
	task, err := who.svc.ClaimTask(ctx, who.actor, who.project, in.Task)
	return nil, task, done(ctx, req, who, err)
}

type completeIn struct {
	Task     string `json:"task"`
	Evidence string `json:"evidence" jsonschema:"测试命令和结果、提交号"`
}

func completeTask(ctx context.Context, req *sdkmcp.CallToolRequest, in completeIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Task{}, err
	}
	task, err := who.svc.CompleteTask(ctx, who.actor, who.project, in.Task, in.Evidence)
	return nil, task, done(ctx, req, who, err)
}

func releaseTask(ctx context.Context, req *sdkmcp.CallToolRequest, in taskRefIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Task{}, err
	}
	task, err := who.svc.ReleaseTask(ctx, who.actor, who.project, in.Task)
	return nil, task, done(ctx, req, who, err)
}

type reviewItemIn struct {
	Requirement string   `json:"requirement"`
	Links       []string `json:"links,omitempty" jsonschema:"artifact links; omit for none"`
}

type reviewIn struct {
	Version   string         `json:"version,omitempty" jsonschema:"omit to use the latest open version"`
	Phase     string         `json:"phase"`
	SelfCheck string         `json:"selfCheck,omitempty"`
	Items     []reviewItemIn `json:"items"`
}

func requestReview(ctx context.Context, req *sdkmcp.CallToolRequest, in reviewIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Review{}, err
	}
	items := make([]app.ReviewRequestItem, 0, len(in.Items))
	for _, item := range in.Items {
		items = append(items, app.ReviewRequestItem{Requirement: item.Requirement, Links: item.Links})
	}
	review, err := who.svc.RequestReview(ctx, who.actor, who.project, app.ReviewRequest{
		Version: in.Version, Phase: in.Phase, SelfCheck: in.SelfCheck, Items: items,
	})
	return nil, review, done(ctx, req, who, err)
}

type commentIn struct {
	Target string `json:"target" jsonschema:"requirement:REQ-012, task:<uuid>, review:<uuid>, bug:BUG-12, or dependency:<uuid>"`
	Body   string `json:"body"`
}

func addComment(ctx context.Context, req *sdkmcp.CallToolRequest, in commentIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Comment{}, err
	}
	comment, err := who.svc.AddComment(ctx, who.actor, who.project, app.CommentInput{Target: in.Target, Body: in.Body})
	return nil, comment, done(ctx, req, who, err)
}

type blockerIn struct {
	Summary      string   `json:"summary"`
	WaitingOn    string   `json:"waitingOn,omitempty" jsonschema:"who or what the work is waiting on; omit if unknown"`
	Requirements []string `json:"requirements"`
	DependencyID string   `json:"dependencyId,omitempty" jsonschema:"optional external dependency this blocker is waiting on"`
}

func reportBlocker(ctx context.Context, req *sdkmcp.CallToolRequest, in blockerIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Blocker{}, err
	}
	input := app.BlockerInput{Summary: in.Summary, WaitingOn: in.WaitingOn, Requirements: in.Requirements}
	if in.DependencyID != "" {
		id, err := uuid.Parse(in.DependencyID)
		if err != nil {
			return nil, app.Blocker{}, done(ctx, req, who, &app.ValidationError{Fields: []app.FieldError{{Location: "dependencyId", Message: "invalid id"}}})
		}
		input.DependencyID = &id
	}
	blocker, err := who.svc.ReportBlocker(ctx, who.actor, who.project, input)
	return nil, blocker, done(ctx, req, who, err)
}

type docPathIn struct {
	Path string `json:"path" jsonschema:"document path, such as 方案/接口"`
}

type docOut struct {
	Path         string       `json:"path"`
	Title        string       `json:"title"`
	Body         string       `json:"body"`
	RowVersion   int          `json:"rowVersion"`
	Requirements []app.DocRef `json:"requirements"`
}

func getDoc(ctx context.Context, req *sdkmcp.CallToolRequest, in docPathIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, docOut{}, err
	}
	doc, err := who.svc.GetReadableDoc(ctx, who.actor, who.project, in.Path)
	if err != nil {
		return nil, docOut{}, done(ctx, req, who, err)
	}
	return nil, docOut{
		Path: doc.Path, Title: doc.Title, Body: doc.Body, RowVersion: doc.RowVersion, Requirements: doc.Requirements,
	}, done(ctx, req, who, nil)
}

func syncRepo(ctx context.Context, req *sdkmcp.CallToolRequest, _ struct{}) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.RepoSync{}, err
	}
	out, err := who.svc.SyncRepo(ctx, who.actor, who.project, true)
	return nil, out, done(ctx, req, who, err)
}

type saveDocIn struct {
	Path       string `json:"path"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	RowVersion int    `json:"rowVersion,omitempty" jsonschema:"0 creates the document"`
}

func saveDoc(ctx context.Context, req *sdkmcp.CallToolRequest, in saveDocIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, docOut{}, err
	}
	doc, err := who.svc.SaveDoc(ctx, who.actor, who.project, app.DocInput{
		Path: in.Path, Title: in.Title, Body: in.Body, RowVersion: in.RowVersion,
	})
	if err != nil {
		return nil, docOut{}, done(ctx, req, who, err)
	}
	return nil, docOut{
		Path: doc.Path, Title: doc.Title, Body: doc.Body, RowVersion: doc.RowVersion, Requirements: doc.Requirements,
	}, done(ctx, req, who, nil)
}

type uploadIn struct {
	ObjectType string `json:"objectType" jsonschema:"requirement, task, bug, or dependency"`
	ObjectID   string `json:"objectId"`
	Filename   string `json:"filename"`
	Media      string `json:"media,omitempty"`
	Content    string `json:"content" jsonschema:"base64 file bytes"`
}

func uploadAttachment(ctx context.Context, req *sdkmcp.CallToolRequest, in uploadIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Attachment{}, err
	}
	fail := func(err error) (*sdkmcp.CallToolResult, any, error) {
		return nil, app.Attachment{}, done(ctx, req, who, err)
	}
	switch in.ObjectType {
	case "requirement", "task", "bug", "dependency":
	default:
		return fail(&app.ValidationError{Fields: []app.FieldError{{Location: "objectType", Message: "use requirement, task, bug, or dependency"}}})
	}
	if len(in.Content) > (1024<<20)/3*4+16 {
		return fail(app.ErrTooLarge)
	}
	id, err := uuid.Parse(in.ObjectID)
	if err != nil {
		return fail(&app.ValidationError{Fields: []app.FieldError{{Location: "objectId", Message: "invalid id"}}})
	}
	raw, err := base64.StdEncoding.DecodeString(in.Content)
	if err != nil {
		return fail(&app.ValidationError{Fields: []app.FieldError{{Location: "content", Message: "content must be base64"}}})
	}
	file, err := who.svc.UploadAttachment(ctx, who.actor, who.project, in.ObjectType, id, in.Filename, in.Media, bytes.NewReader(raw))
	return nil, file, done(ctx, req, who, err)
}
