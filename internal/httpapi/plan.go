package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
)

func registerPlan(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "get-plan", Method: http.MethodGet, Path: "/api/projects/{project}/plan", Tags: []string{"plan"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Version string `query:"version" doc:"Version code. Omit to use the latest open version."`
		}) (*body[app.Plan], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.GetPlan(ctx, who, in.Project, in.Version)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "export-plan", Method: http.MethodGet, Path: "/api/projects/{project}/plan-export", Tags: []string{"plan"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Version string `query:"version" doc:"Version code. Omit to use the latest open version."`
		}) (*body[csvFile], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			file, err := svc.ExportPlan(ctx, who, in.Project, in.Version)
			if err != nil {
				return nil, fail(ctx, err)
			}
			return &body[csvFile]{Body: csvFile{Filename: file.Filename, Body: file.Body}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "create-plan-line", Method: http.MethodPost, Path: "/api/projects/{project}/plan-lines", Tags: []string{"plan"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    planLineBody
		}) (*body[app.PlanLineView], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CreatePlanLine(ctx, who, in.Project, app.PlanLineInput{Version: in.Body.Version, Name: in.Body.Name})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-plan-line", Method: http.MethodPatch, Path: "/api/projects/{project}/plan-lines/{lineId}", Tags: []string{"plan"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			LineID  string `path:"lineId"`
			Body    planLinePatchBody
		}) (*body[app.PlanLineView], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.UpdatePlanLine(ctx, who, in.Project, in.LineID, app.PlanLineUpdate{
				Name: in.Body.Name, After: in.Body.After, First: in.Body.First,
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "delete-plan-line", Method: http.MethodDelete, Path: "/api/projects/{project}/plan-lines/{lineId}", Tags: []string{"plan"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			LineID  string `path:"lineId"`
		}) (*struct {
			Status int `json:"-"`
		}, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if err := svc.DeletePlanLine(ctx, who, in.Project, in.LineID); err != nil {
				return nil, fail(ctx, err)
			}
			return &struct {
				Status int `json:"-"`
			}{Status: http.StatusNoContent}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "create-milestone", Method: http.MethodPost, Path: "/api/projects/{project}/milestones", Tags: []string{"plan"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    milestoneBody
		}) (*body[app.MilestoneView], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			input, err := milestoneCreate(in.Body)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.CreateMilestone(ctx, who, in.Project, input)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-milestone", Method: http.MethodPatch, Path: "/api/projects/{project}/milestones/{milestoneId}", Tags: []string{"plan"}},
		func(ctx context.Context, in *struct {
			Project     string `path:"project"`
			MilestoneID string `path:"milestoneId"`
			Body        milestonePatchBody
		}) (*body[app.MilestoneView], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			patch, err := milestoneUpdate(in.Body)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.UpdateMilestone(ctx, who, in.Project, in.MilestoneID, patch)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "delete-milestone", Method: http.MethodDelete, Path: "/api/projects/{project}/milestones/{milestoneId}", Tags: []string{"plan"}},
		func(ctx context.Context, in *struct {
			Project     string `path:"project"`
			MilestoneID string `path:"milestoneId"`
		}) (*struct {
			Status int `json:"-"`
		}, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if err := svc.DeleteMilestone(ctx, who, in.Project, in.MilestoneID); err != nil {
				return nil, fail(ctx, err)
			}
			return &struct {
				Status int `json:"-"`
			}{Status: http.StatusNoContent}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "reach-milestone", Method: http.MethodPost, Path: "/api/projects/{project}/milestones/{milestoneId}/reach", Tags: []string{"plan"}},
		func(ctx context.Context, in *struct {
			Project     string `path:"project"`
			MilestoneID string `path:"milestoneId"`
			Body        reachBody
		}) (*body[app.MilestoneView], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			input, err := reachInput(in.Body)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ReachMilestone(ctx, who, in.Project, in.MilestoneID, input)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "unreach-milestone", Method: http.MethodPost, Path: "/api/projects/{project}/milestones/{milestoneId}/unreach", Tags: []string{"plan"}},
		func(ctx context.Context, in *struct {
			Project     string `path:"project"`
			MilestoneID string `path:"milestoneId"`
			Body        struct {
				Reason     string `json:"reason" doc:"Why the reached mark is undone."`
				RowVersion int    `json:"rowVersion"`
			}
		}) (*body[app.MilestoneView], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.UnreachMilestone(ctx, who, in.Project, in.MilestoneID, app.UnreachInput{
				Reason: in.Body.Reason, RowVersion: in.Body.RowVersion,
			})
			return result(ctx, value, err)
		})
}

type planLineBody struct {
	Version string `json:"version,omitempty" doc:"Version code. Omit to use the latest open version."`
	Name    string `json:"name"`
}

type planLinePatchBody struct {
	Name  *string `json:"name,omitempty"`
	After string  `json:"after,omitempty" doc:"Place this line after another line's id. Omit with first to leave the order."`
	First bool    `json:"first,omitempty" doc:"Place this line first."`
}

type milestoneBody struct {
	Version  string   `json:"version,omitempty"`
	Name     string   `json:"name"`
	Date     string   `json:"date" doc:"YYYY-MM-DD. This first date is the original date."`
	OwnerID  *string  `json:"ownerId,omitempty" doc:"An active person in this project. Omit for none."`
	Criteria string   `json:"criteria,omitempty"`
	Tasks    []string `json:"tasks,omitempty" doc:"Task refs, uuids, or WBS codes in this version."`
}

type milestonePatchBody struct {
	Name       *string   `json:"name,omitempty"`
	Date       *string   `json:"date,omitempty" doc:"YYYY-MM-DD. Changing the date requires reason."`
	OwnerID    *string   `json:"ownerId,omitempty" doc:"Empty string clears the owner."`
	Criteria   *string   `json:"criteria,omitempty"`
	Tasks      *[]string `json:"tasks,omitempty" doc:"Replaces the linked tasks. An empty list clears them."`
	Reason     string    `json:"reason,omitempty" doc:"Required when the date changes."`
	RowVersion int       `json:"rowVersion"`
}

type reachBody struct {
	Date       *string `json:"date,omitempty" doc:"YYYY-MM-DD. Omit to use today. Cannot be after today."`
	Note       string  `json:"note,omitempty" doc:"Required when a linked task is not done."`
	RowVersion int     `json:"rowVersion"`
}

func milestoneCreate(body milestoneBody) (app.MilestoneInput, error) {
	date, err := parseDate(body.Date, "body.date")
	if err != nil {
		return app.MilestoneInput{}, err
	}
	owner, err := ownerFromBody(body.OwnerID)
	if err != nil {
		return app.MilestoneInput{}, err
	}
	tasks := body.Tasks
	if tasks == nil {
		tasks = []string{}
	}
	return app.MilestoneInput{Version: body.Version, Name: body.Name, Date: &date, OwnerID: owner, Criteria: body.Criteria, Tasks: tasks}, nil
}

func milestoneUpdate(body milestonePatchBody) (app.MilestonePatch, error) {
	patch := app.MilestonePatch{
		Name: body.Name, Criteria: body.Criteria, Tasks: body.Tasks, Reason: body.Reason, RowVersion: body.RowVersion,
	}
	if body.Date != nil {
		date, err := parseDate(*body.Date, "body.date")
		if err != nil {
			return app.MilestonePatch{}, err
		}
		patch.Date = &date
	}
	if body.OwnerID != nil && strings.TrimSpace(*body.OwnerID) == "" {
		patch.ClearOwner = true
		return patch, nil
	}
	owner, err := ownerFromBody(body.OwnerID)
	if err != nil {
		return app.MilestonePatch{}, err
	}
	patch.OwnerID = owner
	return patch, nil
}

func reachInput(body reachBody) (app.ReachInput, error) {
	input := app.ReachInput{Note: body.Note, RowVersion: body.RowVersion}
	if body.Date == nil || strings.TrimSpace(*body.Date) == "" {
		return input, nil
	}
	date, err := parseDate(*body.Date, "body.date")
	if err != nil {
		return app.ReachInput{}, err
	}
	input.Date = &date
	return input, nil
}

func parseDate(value, location string) (time.Time, error) {
	text := strings.TrimSpace(value)
	parsed, err := time.Parse("2006-01-02", text)
	if err != nil {
		shown := app.ClipEcho(text)
		if shown == "" {
			shown = "empty"
		}
		return time.Time{}, &app.ValidationError{Fields: []app.FieldError{{
			Location: location, Message: fmt.Sprintf("got %s; use YYYY-MM-DD", shown),
		}}}
	}
	return parsed, nil
}
