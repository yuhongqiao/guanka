package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"guanka/internal/app"
)

func registerProject(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "list-projects", Method: http.MethodGet, Path: "/api/projects", Tags: []string{"projects"}},
		func(ctx context.Context, _ *struct{}) (*body[app.Page[app.Project]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListProjects(ctx, who)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "create-project", Method: http.MethodPost, Path: "/api/projects", Tags: []string{"projects"}},
		func(ctx context.Context, in *struct {
			Body struct {
				Code string `json:"code"`
				Name string `json:"name"`
			}
		}) (*body[app.Project], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CreateProject(ctx, who, in.Body.Code, in.Body.Name)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "get-project", Method: http.MethodGet, Path: "/api/projects/{project}", Tags: []string{"projects"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
		}) (*body[app.Project], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.GetProject(ctx, who, in.Project)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "update-project", Method: http.MethodPatch, Path: "/api/projects/{project}", Tags: []string{"projects"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Name string `json:"name"`
			}
		}) (*body[app.Project], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.UpdateProject(ctx, who, in.Project, in.Body.Name)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "list-members", Method: http.MethodGet, Path: "/api/projects/{project}/members", Tags: []string{"projects"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
		}) (*body[app.Page[app.Member]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListMembers(ctx, who, in.Project)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "add-member", Method: http.MethodPost, Path: "/api/projects/{project}/members", Tags: []string{"projects"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Email string `json:"email"`
				Role  string `json:"role"`
			}
		}) (*body[app.Member], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.AddMember(ctx, who, in.Project, in.Body.Email, in.Body.Role)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "update-member", Method: http.MethodPatch, Path: "/api/projects/{project}/members/{memberId}", Tags: []string{"projects"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			MemberID string `path:"memberId"`
			Body     struct {
				Role   string `json:"role"`
				Status string `json:"status"`
			}
		}) (*body[app.Member], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.MemberID, "path.memberId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.UpdateMember(ctx, who, in.Project, id, in.Body.Role, in.Body.Status)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "list-phases", Method: http.MethodGet, Path: "/api/projects/{project}/phases", Tags: []string{"projects"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
		}) (*body[[]app.PhaseConfig], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListPhaseConfigs(ctx, who, in.Project)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "update-phase", Method: http.MethodPut, Path: "/api/projects/{project}/phases/{phase}", Tags: []string{"projects"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Phase   string `path:"phase"`
			Body    struct {
				PassRule    string   `json:"passRule"`
				Criteria    []string `json:"criteria"`
				ApproverIDs []string `json:"approverIds"`
			}
		}) (*body[app.PhaseConfig], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			ids := make([]uuid.UUID, 0, len(in.Body.ApproverIDs))
			for _, raw := range in.Body.ApproverIDs {
				id, err := parseID(raw, "body.approverIds")
				if err != nil {
					return nil, fail(ctx, err)
				}
				ids = append(ids, id)
			}
			value, err := svc.UpdatePhaseConfig(ctx, who, in.Project, in.Phase, in.Body.PassRule, in.Body.Criteria, ids)
			return result(ctx, value, err)
		})
}
