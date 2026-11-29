package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"guanka/internal/app"
)

func registerSprints(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "list-sprints", Method: http.MethodGet, Path: "/api/projects/{project}/sprints", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
		}) (*body[app.Page[app.Sprint]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListSprints(ctx, who, in.Project)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-sprint", Method: http.MethodPost, Path: "/api/projects/{project}/sprints", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Version  string  `json:"version,omitempty"`
				Name     string  `json:"name"`
				Goal     string  `json:"goal,omitempty"`
				StartsOn *string `json:"startsOn,omitempty"`
				EndsOn   *string `json:"endsOn,omitempty"`
			}
		}) (*body[app.Sprint], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			input := app.SprintInput{Version: in.Body.Version, Name: in.Body.Name, Goal: in.Body.Goal}
			if in.Body.StartsOn != nil {
				input.StartsOn = *in.Body.StartsOn
			}
			if in.Body.EndsOn != nil {
				input.EndsOn = *in.Body.EndsOn
			}
			value, err := svc.CreateSprint(ctx, who, in.Project, input)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "get-sprint", Method: http.MethodGet, Path: "/api/projects/{project}/sprints/{sprintId}", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			SprintID string `path:"sprintId"`
		}) (*body[app.Sprint], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.GetSprint(ctx, who, in.Project, in.SprintID)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-sprint", Method: http.MethodPatch, Path: "/api/projects/{project}/sprints/{sprintId}", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			SprintID string `path:"sprintId"`
			Body     struct {
				Name        *string `json:"name,omitempty"`
				Goal        *string `json:"goal,omitempty"`
				StartsOn    *string `json:"startsOn,omitempty"`
				EndsOn      *string `json:"endsOn,omitempty"`
				ReviewNotes *string `json:"reviewNotes,omitempty"`
				WentWell    *string `json:"wentWell,omitempty"`
				Improve     *string `json:"improve,omitempty"`
				Actions     *string `json:"actions,omitempty"`
				RowVersion  int     `json:"rowVersion"`
			}
		}) (*body[app.Sprint], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.UpdateSprint(ctx, who, in.Project, in.SprintID, app.SprintUpdate{
				Name: in.Body.Name, Goal: in.Body.Goal, StartsOn: in.Body.StartsOn, EndsOn: in.Body.EndsOn,
				ReviewNotes: in.Body.ReviewNotes, WentWell: in.Body.WentWell, Improve: in.Body.Improve, Actions: in.Body.Actions,
				RowVersion: in.Body.RowVersion,
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "start-sprint", Method: http.MethodPost, Path: "/api/projects/{project}/sprints/{sprintId}/start", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			SprintID string `path:"sprintId"`
			Body     struct {
				RowVersion int `json:"rowVersion"`
			}
		}) (*body[app.Sprint], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.StartSprint(ctx, who, in.Project, in.SprintID, in.Body.RowVersion)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "close-sprint", Method: http.MethodPost, Path: "/api/projects/{project}/sprints/{sprintId}/close", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			SprintID string `path:"sprintId"`
			Body     struct {
				Move       string `json:"move,omitempty"`
				RowVersion int    `json:"rowVersion"`
			}
		}) (*body[app.Sprint], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CloseSprint(ctx, who, in.Project, in.SprintID, in.Body.Move, in.Body.RowVersion)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "sprint-plan", Method: http.MethodGet, Path: "/api/projects/{project}/sprints/{sprintId}/plan", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			SprintID string `path:"sprintId"`
		}) (*body[app.SprintPlan], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.SprintPlan(ctx, who, in.Project, in.SprintID)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "sprint-items", Method: http.MethodPost, Path: "/api/projects/{project}/sprints/{sprintId}/items", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			SprintID string `path:"sprintId"`
			Body     struct {
				AddTasks    []string `json:"addTasks,omitempty"`
				AddBugs     []string `json:"addBugs,omitempty"`
				RemoveTasks []string `json:"removeTasks,omitempty"`
				RemoveBugs  []string `json:"removeBugs,omitempty"`
			}
		}) (*body[app.SprintPlan], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			items, err := sprintItemIDs(in.Body.AddTasks, in.Body.AddBugs, in.Body.RemoveTasks, in.Body.RemoveBugs)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ChangeSprintItems(ctx, who, in.Project, in.SprintID, items)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "sprint-burndown", Method: http.MethodGet, Path: "/api/projects/{project}/sprints/{sprintId}/burndown", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			SprintID string `path:"sprintId"`
		}) (*body[[]app.BurndownPoint], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.SprintBurndown(ctx, who, in.Project, in.SprintID)
			if err != nil {
				return nil, fail(ctx, err)
			}
			if value == nil {
				value = []app.BurndownPoint{}
			}
			return result(ctx, value, nil)
		})
	huma.Register(api, huma.Operation{OperationID: "sprint-review", Method: http.MethodGet, Path: "/api/projects/{project}/sprints/{sprintId}/review", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			SprintID string `path:"sprintId"`
		}) (*body[app.SprintReview], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.SprintReview(ctx, who, in.Project, in.SprintID)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "sprint-actions", Method: http.MethodPost, Path: "/api/projects/{project}/sprints/{sprintId}/actions", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			SprintID string `path:"sprintId"`
		}) (*body[[]app.Task], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.SprintActionsToTasks(ctx, who, in.Project, in.SprintID)
			if err != nil {
				return nil, fail(ctx, err)
			}
			if value == nil {
				value = []app.Task{}
			}
			return result(ctx, value, nil)
		})
	huma.Register(api, huma.Operation{OperationID: "get-methodology", Method: http.MethodGet, Path: "/api/projects/{project}/settings/methodology", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
		}) (*body[app.Methodology], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.Methodology(ctx, who, in.Project)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-methodology", Method: http.MethodPut, Path: "/api/projects/{project}/settings/methodology", Tags: []string{"sprints"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    app.Methodology
		}) (*body[app.Methodology], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.UpdateMethodology(ctx, who, in.Project, in.Body)
			return result(ctx, value, err)
		})
}

func sprintItemIDs(addTasks, addBugs, removeTasks, removeBugs []string) (app.SprintItems, error) {
	parse := func(values []string, location string) ([]uuid.UUID, error) {
		out := make([]uuid.UUID, 0, len(values))
		for _, value := range values {
			id, err := uuid.Parse(value)
			if err != nil {
				return nil, &app.ValidationError{Fields: []app.FieldError{{Location: location, Message: "invalid id"}}}
			}
			out = append(out, id)
		}
		return out, nil
	}
	var items app.SprintItems
	var err error
	if items.AddTasks, err = parse(addTasks, "body.addTasks"); err != nil {
		return items, err
	}
	if items.AddBugs, err = parse(addBugs, "body.addBugs"); err != nil {
		return items, err
	}
	if items.RemoveTasks, err = parse(removeTasks, "body.removeTasks"); err != nil {
		return items, err
	}
	items.RemoveBugs, err = parse(removeBugs, "body.removeBugs")
	return items, err
}
