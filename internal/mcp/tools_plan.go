package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

func registerPlanTools(server *sdkmcp.Server) {
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "get_plan",
		Description: "Read one version's progress plan. version empty uses the latest open version. Returns lines (position, name, progress), tasks (ref, WBS, name, line, start, due, workdays, assignee, status, predecessors, schedule conflicts, unfinished predecessors, overdue days), milestones (code, name, date, original date, owner, criteria, linked tasks and how many are done, status, overdue days), people (id and name of each active person; a shared name includes the email), allowedActions (edit, reach, manage; empty when the plan is read-only; agents may have delegated reach, unreach, deleteLine or deleteMilestone), the workday rule, and today's date. Conflicts and unfinished predecessors are warnings. They do not block a save.",
	}, getPlan)
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "update_task_plan",
		Description: "Change plan fields of existing tasks in one transaction. One failure changes nothing. version empty uses the latest open version. task, after, and predecessor WBS codes are resolved in that version. task accepts a uuid, a WBS code such as 1.2, REQ-012/T3, or v1.0/T1. A task that is not in that version is refused. line sets the line by name and creates it when missing. clearLine removes the line. first places the task first on its line; after places it after a WBS code or task ref as those codes are at the start of this call. startsOn and dueOn are YYYY-MM-DD. A start requires a due date. clearStart and clearDue clear those dates; clearing the due date also clears the start. predecessors replaces the whole list. Each item is a WBS code or task ref, optionally followed by FS or SS (FS when omitted). An empty list clears them. Predecessors and after are resolved from the plan at the start of the call, not from earlier items in this call.",
	}, updateTaskPlan)
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "save_plan_line",
		Description: "Create a line, or rename or move one. version empty uses the latest open version. Omit id to create it at the end; name is required then. With id, name renames it and first or after moves it. id and after accept a line uuid or a line name in that version. A name match ignores surrounding spaces and case. This tool cannot delete a line.",
	}, savePlanLine)
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "create_milestone",
		Description: "Create a milestone in a version. version empty uses the latest open version. name and date (YYYY-MM-DD) are required. That first date is the original date. ownerId is an active person's uuid, name, or email, or empty. A name or email that matches nobody or more than one person is refused, and the message lists the names you can choose. tasks are task refs (v1.0/T3, REQ-012/T1, uuid) or WBS codes in the same version. Reaching, undoing and deleting use separate delegated tools.",
	}, createMilestone)
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "update_milestone",
		Description: "Change a milestone's name, date, owner, criteria, or linked tasks. id is a milestone uuid or a code such as M3, resolved in version. version empty uses the latest open version. There is no rowVersion; the current row is used. date is YYYY-MM-DD. Changing the date requires reason, records a plan change, and writes a decision under the agent's owner. ownerId accepts a uuid, a name, or an email; an empty string clears the owner. A name or email that matches nobody or more than one person is refused, and the message lists the names you can choose. tasks replaces the linked tasks; an empty list clears them. Each task is a ref or a WBS code. Reaching, undoing and deleting use separate delegated tools. This tool has no field for those.",
	}, updateMilestone)
}

func getPlan(ctx context.Context, req *sdkmcp.CallToolRequest, in versionIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Plan{}, err
	}
	plan, err := who.svc.GetPlan(ctx, who.actor, who.project, in.Version)
	return nil, plan, done(ctx, req, who, err)
}

type taskPlanEdit struct {
	Task         string    `json:"task" jsonschema:"uuid, WBS code such as 1.2, REQ-012/T3, or v1.0/T1, in version"`
	Line         *string   `json:"line,omitempty" jsonschema:"line name; created when missing"`
	ClearLine    bool      `json:"clearLine,omitempty" jsonschema:"remove the task from its line"`
	After        string    `json:"after,omitempty" jsonschema:"place it after this WBS code or task ref in version, as of the start of the call"`
	First        bool      `json:"first,omitempty" jsonschema:"place it first on its line"`
	StartsOn     *string   `json:"startsOn,omitempty" jsonschema:"YYYY-MM-DD; requires a due date"`
	ClearStart   bool      `json:"clearStart,omitempty"`
	DueOn        *string   `json:"dueOn,omitempty" jsonschema:"YYYY-MM-DD"`
	ClearDue     bool      `json:"clearDue,omitempty" jsonschema:"clear the due date and the start date"`
	Predecessors *[]string `json:"predecessors,omitempty" jsonschema:"replaces predecessors; each is a WBS code or task ref in version, optionally followed by FS or SS"`
}

type updateTaskPlanIn struct {
	Version string         `json:"version,omitempty" jsonschema:"version code; empty uses the latest open version. task, after, and predecessor WBS codes are resolved here"`
	Tasks   []taskPlanEdit `json:"tasks" jsonschema:"every edit is applied, or none are"`
}

func updateTaskPlan(ctx context.Context, req *sdkmcp.CallToolRequest, in updateTaskPlanIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, struct {
			Tasks []app.Task `json:"tasks"`
		}{}, err
	}
	edits := make([]app.TaskPlanUpdate, 0, len(in.Tasks))
	for i, item := range in.Tasks {
		edit := app.TaskPlanUpdate{
			Task: item.Task, Line: item.Line, ClearLine: item.ClearLine, After: item.After, First: item.First,
			ClearStart: item.ClearStart, ClearDue: item.ClearDue, Predecessors: item.Predecessors,
		}
		at := fmt.Sprintf("tasks[%d].", i)
		if item.StartsOn != nil {
			start, clear, err := parsePlanDate(*item.StartsOn, at+"startsOn")
			if err != nil {
				return nil, struct {
					Tasks []app.Task `json:"tasks"`
				}{}, done(ctx, req, who, err)
			}
			if clear {
				edit.ClearStart = true
			} else {
				edit.StartsOn = start
			}
		}
		if item.DueOn != nil {
			due, clear, err := parsePlanDate(*item.DueOn, at+"dueOn")
			if err != nil {
				return nil, struct {
					Tasks []app.Task `json:"tasks"`
				}{}, done(ctx, req, who, err)
			}
			if clear {
				edit.ClearDue = true
			} else {
				edit.DueOn = due
			}
		}
		edits = append(edits, edit)
	}
	tasks, err := who.svc.UpdateTaskPlans(ctx, who.actor, who.project, in.Version, edits)
	if tasks == nil {
		tasks = []app.Task{}
	}
	return nil, struct {
		Tasks []app.Task `json:"tasks"`
	}{Tasks: tasks}, done(ctx, req, who, err)
}

type savePlanLineIn struct {
	ID      string  `json:"id,omitempty" jsonschema:"line uuid or name in version; omit to create a line. A name match ignores surrounding spaces and case"`
	Version string  `json:"version,omitempty" jsonschema:"version code; empty uses the latest open version. id and after are resolved in this version"`
	Name    *string `json:"name,omitempty" jsonschema:"required when creating"`
	After   string  `json:"after,omitempty" jsonschema:"place this line after another line's uuid or name in version"`
	First   bool    `json:"first,omitempty" jsonschema:"place this line first"`
}

func savePlanLine(ctx context.Context, req *sdkmcp.CallToolRequest, in savePlanLineIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.PlanLineView{}, err
	}
	if strings.TrimSpace(in.ID) == "" {
		name := ""
		if in.Name != nil {
			name = *in.Name
		}
		row, err := who.svc.CreatePlanLine(ctx, who.actor, who.project, app.PlanLineInput{Version: in.Version, Name: name})
		return nil, row, done(ctx, req, who, err)
	}
	row, err := who.svc.UpdatePlanLine(ctx, who.actor, who.project, in.ID, app.PlanLineUpdate{
		Name: in.Name, After: in.After, First: in.First, Version: in.Version, Scoped: true,
	})
	return nil, row, done(ctx, req, who, err)
}

type milestoneWrite struct {
	Version  string   `json:"version,omitempty"`
	Name     string   `json:"name"`
	Date     string   `json:"date" jsonschema:"YYYY-MM-DD; this first date is the original date"`
	OwnerID  string   `json:"ownerId,omitempty" jsonschema:"an active person's uuid, name, or email; empty means none"`
	Criteria string   `json:"criteria,omitempty"`
	Tasks    []string `json:"tasks,omitempty" jsonschema:"task refs or WBS codes in this version"`
}

func createMilestone(ctx context.Context, req *sdkmcp.CallToolRequest, in milestoneWrite) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.MilestoneView{}, err
	}
	date, _, err := parsePlanDate(in.Date, "date")
	if err != nil {
		return nil, app.MilestoneView{}, done(ctx, req, who, err)
	}
	if date == nil {
		return nil, app.MilestoneView{}, done(ctx, req, who, &app.ValidationError{Fields: []app.FieldError{{
			Location: "date", Message: "got empty; use YYYY-MM-DD",
		}}})
	}
	row, err := who.svc.CreateMilestone(ctx, who.actor, who.project, app.MilestoneInput{
		Version: in.Version, Name: in.Name, Date: date, OwnerToken: in.OwnerID, Criteria: in.Criteria, Tasks: in.Tasks,
	})
	return nil, row, done(ctx, req, who, err)
}

type updateMilestoneIn struct {
	ID       string    `json:"id" jsonschema:"milestone uuid or code such as M3, in version"`
	Version  string    `json:"version,omitempty" jsonschema:"version code; empty uses the latest open version"`
	Name     *string   `json:"name,omitempty"`
	Date     *string   `json:"date,omitempty" jsonschema:"YYYY-MM-DD; changing it requires reason"`
	OwnerID  *string   `json:"ownerId,omitempty" jsonschema:"uuid, name, or email; empty string clears the owner"`
	Criteria *string   `json:"criteria,omitempty"`
	Tasks    *[]string `json:"tasks,omitempty" jsonschema:"replaces linked tasks; refs or WBS codes"`
	Reason   string    `json:"reason,omitempty" jsonschema:"required when the date changes"`
}

func updateMilestone(ctx context.Context, req *sdkmcp.CallToolRequest, in updateMilestoneIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.MilestoneView{}, err
	}
	patch := app.MilestonePatch{
		Name: in.Name, Criteria: in.Criteria, Tasks: in.Tasks, Reason: in.Reason, UseCurrent: true,
		Version: in.Version, Scoped: true,
	}
	if in.Date != nil {
		date, clear, err := parsePlanDate(*in.Date, "date")
		if err != nil || clear {
			if err == nil {
				err = &app.ValidationError{Fields: []app.FieldError{{Location: "date", Message: "got empty; use YYYY-MM-DD"}}}
			}
			return nil, app.MilestoneView{}, done(ctx, req, who, err)
		}
		patch.Date = date
	}
	if in.OwnerID != nil && strings.TrimSpace(*in.OwnerID) == "" {
		patch.ClearOwner = true
	} else if in.OwnerID != nil {
		patch.OwnerToken = *in.OwnerID
	}
	row, err := who.svc.UpdateMilestone(ctx, who.actor, who.project, in.ID, patch)
	return nil, row, done(ctx, req, who, err)
}

func planTaskInput(phase, name, doneWhen, line, startsOn, dueOn, wbs, loc string, preds []string) (app.TaskInput, error) {
	in := app.TaskInput{Phase: phase, Name: name, DoneWhen: doneWhen, Line: line, WBS: wbs}
	if preds != nil {
		copied := append([]string(nil), preds...)
		in.Predecessors = &copied
	}
	if strings.TrimSpace(startsOn) != "" {
		start, _, err := parsePlanDate(startsOn, loc+"startsOn")
		if err != nil {
			return in, err
		}
		in.StartsOn = start
	}
	if strings.TrimSpace(dueOn) != "" {
		due, _, err := parsePlanDate(dueOn, loc+"dueOn")
		if err != nil {
			return in, err
		}
		in.DueOn = due
	}
	return in, nil
}

func parsePlanDate(value, location string) (*time.Time, bool, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return nil, true, nil
	}
	parsed, err := time.Parse("2006-01-02", text)
	if err != nil {
		return nil, false, &app.ValidationError{Fields: []app.FieldError{{Location: location, Message: fmt.Sprintf("got %s; use YYYY-MM-DD", app.ClipEcho(text))}}}
	}
	return &parsed, false, nil
}

func planRules() []string {
	return []string{
		"可以新建、改名和移动主线。未授权 deletePlanLines 时不能删除主线。",
		"可以改任务的主线、位置、开始日期、截止日期和前置。传了前置就整体替换。清空用 clearLine、clearStart、clearDue。",
		"可以新建和修改里程碑。改日期必须写 reason。未授权 manageMilestones 时不能把里程碑标为已达成或撤销达成。未授权 deleteMilestones 时不能删除里程碑。",
		"排期冲突和前置未完成只是提示，不拦保存。前置和位置按这次调用开始时的编号解析。",
		"版本关闭、项目暂停或关闭后，进度计划只读。",
	}
}
