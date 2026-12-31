package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
)

func registerDesk(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "my-desk", Method: http.MethodGet, Path: "/api/my", Tags: []string{"desk"},
		Summary: "Workbench: my handoffs, tasks, bugs, reviews, cases, blockers, agent tasks, and tasks I can claim"},
		func(ctx context.Context, in *struct {
			Kind     string `query:"kind" doc:"todos, done, created, handoffs, tasks, bugs, reviews, cases, blockers, agentTasks or claimable. Defaults to tasks for legacy callers."`
			Category string `query:"category" doc:"Filter by work item kind."`
			Q        string `query:"q" maxLength:"200"`
			Project  string `query:"project"`
			Limit    int    `query:"limit" minimum:"1" maximum:"200"`
			Offset   int    `query:"offset" minimum:"0" maximum:"2147483647"`
			Sprint   string `query:"sprint" doc:"current limits tasks to the active sprint. Claimable tasks are always the active sprint."`
		}) (*body[app.Desk], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.MyDesk(ctx, who, app.DeskQuery{Kind: in.Kind, Sprint: in.Sprint, Category: in.Category, Project: in.Project, Search: in.Q, Limit: in.Limit, Offset: in.Offset})
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "project-portfolio", Method: http.MethodGet, Path: "/api/portfolio", Tags: []string{"desk"},
		Summary: "Project overview with health and totals"},
		func(ctx context.Context, in *struct {
			Status       string `query:"status" doc:"active, paused, or closed."`
			DepartmentID string `query:"departmentId"`
			OwnerID      string `query:"ownerId"`
			Health       string `query:"health" doc:"red, yellow, green, or none."`
			Q            string `query:"q" doc:"Matches the project name or code."`
			Sort         string `query:"sort" doc:"health, name, owner, department, status, version, phase, progress, blockers, pending, severe, overdue, or activity."`
			Order        string `query:"order" doc:"asc or desc."`
			Limit        string `query:"limit"`
			Offset       string `query:"offset"`
		}) (*body[app.Portfolio], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			departmentID, err := parseOptionalID(in.DepartmentID, "query.departmentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			ownerID, err := parseOptionalID(in.OwnerID, "query.ownerId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			limit, err := queryInt(in.Limit, "query.limit")
			if err != nil {
				return nil, fail(ctx, err)
			}
			offset, err := queryInt(in.Offset, "query.offset")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.Portfolio(ctx, who, app.PortfolioQuery{
				Status: in.Status, DepartmentID: departmentID, OwnerID: ownerID, Health: in.Health,
				Q: in.Q, Sort: in.Sort, Order: in.Order, Limit: limit, Offset: offset,
			})
			return result(ctx, value, err)
		})
}
