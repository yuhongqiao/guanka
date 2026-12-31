package mcp

import (
	"context"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

type sprintIn struct {
	Sprint string `json:"sprint" jsonschema:"Sprint UUID from list_sprints"`
}

type sprintEditIn struct {
	sprintIn
	RowVersion  int     `json:"rowVersion"`
	Name        *string `json:"name,omitempty"`
	Goal        *string `json:"goal,omitempty"`
	StartsOn    *string `json:"startsOn,omitempty"`
	EndsOn      *string `json:"endsOn,omitempty"`
	ReviewNotes *string `json:"reviewNotes,omitempty"`
	WentWell    *string `json:"wentWell,omitempty"`
	Improve     *string `json:"improve,omitempty"`
	Actions     *string `json:"actions,omitempty"`
}

type sprintItemsIn struct {
	sprintIn
	AddTasks    []uuid.UUID `json:"addTasks,omitempty"`
	AddBugs     []uuid.UUID `json:"addBugs,omitempty"`
	RemoveTasks []uuid.UUID `json:"removeTasks,omitempty"`
	RemoveBugs  []uuid.UUID `json:"removeBugs,omitempty"`
}

func registerSprintTools(s *sdkmcp.Server) {
	projectRead(s, "get_methodology", "Read the project's iteration and estimation settings.", (*app.Service).Methodology)
	projectRead(s, "list_sprints", "List sprints, dates, status and progress.", (*app.Service).ListSprints)
	projectTool(s, "get_sprint", "Read one sprint and its rowVersion.", func(ctx context.Context, w caller, in sprintIn) (any, error) {
		return w.svc.GetSprint(ctx, w.actor, w.project, in.Sprint)
	})
	projectTool(s, "update_sprint", "Edit sprint plan or retrospective fields according to sprint status. Supply the current rowVersion.", func(ctx context.Context, w caller, in sprintEditIn) (any, error) {
		return w.svc.UpdateSprint(ctx, w.actor, w.project, in.Sprint, app.SprintUpdate{Name: in.Name, Goal: in.Goal, StartsOn: in.StartsOn, EndsOn: in.EndsOn, ReviewNotes: in.ReviewNotes, WentWell: in.WentWell, Improve: in.Improve, Actions: in.Actions, RowVersion: in.RowVersion})
	})
	projectTool(s, "get_sprint_plan", "List sprint work and available tasks and bugs.", func(ctx context.Context, w caller, in sprintIn) (any, error) {
		return w.svc.SprintPlan(ctx, w.actor, w.project, in.Sprint)
	})
	projectTool(s, "change_sprint_items", "Add or remove tasks and bugs by UUID in a single sprint.", func(ctx context.Context, w caller, in sprintItemsIn) (any, error) {
		return w.svc.ChangeSprintItems(ctx, w.actor, w.project, in.Sprint, app.SprintItems{AddTasks: in.AddTasks, AddBugs: in.AddBugs, RemoveTasks: in.RemoveTasks, RemoveBugs: in.RemoveBugs})
	})
	projectTool(s, "get_sprint_burndown", "Read the sprint burndown series.", func(ctx context.Context, w caller, in sprintIn) (any, error) {
		rows, err := w.svc.SprintBurndown(ctx, w.actor, w.project, in.Sprint)
		return map[string]any{"items": rows}, err
	})
	projectTool(s, "get_sprint_review", "Read the sprint retrospective and outcomes.", func(ctx context.Context, w caller, in sprintIn) (any, error) {
		return w.svc.SprintReview(ctx, w.actor, w.project, in.Sprint)
	})
	projectTool(s, "sprint_actions_to_tasks", "Turn retrospective action items into tasks.", func(ctx context.Context, w caller, in sprintIn) (any, error) {
		rows, err := w.svc.SprintActionsToTasks(ctx, w.actor, w.project, in.Sprint)
		return map[string]any{"tasks": rows}, err
	})
}
