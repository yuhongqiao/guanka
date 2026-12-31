package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
)

func registerBugModules(api huma.API, deps Deps) {
	const path = "/api/projects/{project}/bug-modules"
	huma.Register(api, huma.Operation{OperationID: "list-bug-modules", Method: http.MethodGet, Path: path, Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
		}) (*body[app.BugModules], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListBugModules(ctx, who, in.Project)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-bug-module", Method: http.MethodPost, Path: path, Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Name string `json:"name" minLength:"1" maxLength:"40"`
			}
		}) (*body[app.BugModule], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.SaveBugModule(ctx, who, in.Project, nil, in.Body.Name, 0)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "rename-bug-module", Method: http.MethodPatch, Path: path + "/{module}", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Module  string `path:"module"`
			Body    struct {
				Name       string `json:"name" minLength:"1" maxLength:"40"`
				RowVersion int    `json:"rowVersion"`
			}
		}) (*body[app.BugModule], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.Module, "path.module")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.SaveBugModule(ctx, who, in.Project, &id, in.Body.Name, in.Body.RowVersion)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "delete-bug-module", Method: http.MethodDelete, Path: path + "/{module}", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project    string `path:"project"`
			Module     string `path:"module"`
			RowVersion int    `query:"rowVersion" required:"true" minimum:"1" maximum:"1000000000"`
		}) (*struct{}, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.Module, "path.module")
			if err != nil {
				return nil, fail(ctx, err)
			}
			if err := svc.DeleteBugModule(ctx, who, in.Project, id, in.RowVersion); err != nil {
				return nil, fail(ctx, err)
			}
			return &struct{}{}, nil
		})
}
