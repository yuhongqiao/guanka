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
		func(ctx context.Context, in *struct {
			Status string `query:"status" doc:"active, paused, or closed. Empty lists every status."`
		}) (*body[app.ProjectPage], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListProjects(ctx, who, in.Status)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "create-project", Method: http.MethodPost, Path: "/api/projects", Tags: []string{"projects"}},
		func(ctx context.Context, in *struct {
			Body struct {
				Code         string `json:"code"`
				Name         string `json:"name"`
				Summary      string `json:"summary,omitempty"`
				DepartmentID string `json:"departmentId,omitempty"`
				OwnerID      string `json:"ownerId,omitempty" doc:"Person responsible for the project. Empty means the caller. Must be an active user."`
				StartsOn     string `json:"startsOn,omitempty" doc:"YYYY-MM-DD. Empty means none."`
				EndsOn       string `json:"endsOn,omitempty" doc:"YYYY-MM-DD. Empty means none."`
				Template     string `json:"template,omitempty" doc:"Project template id. Empty uses zh-CN."`
				Onboarding   bool   `json:"onboarding,omitempty" doc:"Open the onboarding window so passed phases can be recorded."`
			}
		}) (*body[app.Project], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.OpenProject(ctx, who, app.ProjectInput{
				Code: in.Body.Code, Name: in.Body.Name, Summary: in.Body.Summary,
				DepartmentID: in.Body.DepartmentID, OwnerID: in.Body.OwnerID, StartsOn: in.Body.StartsOn, EndsOn: in.Body.EndsOn,
				Template: in.Body.Template, Onboarding: in.Body.Onboarding,
			})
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
				Name         *string `json:"name,omitempty"`
				Summary      *string `json:"summary,omitempty"`
				DepartmentID *string `json:"departmentId,omitempty" doc:"Empty clears the department."`
				OwnerID      *string `json:"ownerId,omitempty" doc:"An active human project manager of this project."`
				StartsOn     *string `json:"startsOn,omitempty" doc:"YYYY-MM-DD. Empty clears the date."`
				EndsOn       *string `json:"endsOn,omitempty" doc:"YYYY-MM-DD. Empty clears the date."`
				Status       *string `json:"status,omitempty" doc:"active, paused, or closed."`
			}
		}) (*body[app.Project], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.PatchProject(ctx, who, in.Project, app.ProjectPatch{
				Name: in.Body.Name, Summary: in.Body.Summary, DepartmentID: in.Body.DepartmentID,
				OwnerID: in.Body.OwnerID, StartsOn: in.Body.StartsOn, EndsOn: in.Body.EndsOn, Status: in.Body.Status,
			})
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
				Username string `json:"username,omitempty"`
				Email    string `json:"email,omitempty"`
				Role     string `json:"role"`
			}
		}) (*body[app.Member], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			login, err := loginInput(in.Body.Username, in.Body.Email)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.AddMember(ctx, who, in.Project, login, in.Body.Role)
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
