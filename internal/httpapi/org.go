package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
)

func registerOrg(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "get-user", Method: http.MethodGet, Path: "/api/users/{userId}", Tags: []string{"users"}},
		func(ctx context.Context, in *struct {
			UserID string `path:"userId"`
		}) (*body[app.User], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.UserID, "path.userId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.GetAccount(ctx, who, id)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "list-user-projects", Method: http.MethodGet, Path: "/api/users/{userId}/projects", Tags: []string{"users"}},
		func(ctx context.Context, in *struct {
			UserID string `path:"userId"`
		}) (*body[struct {
			Items []app.AccountProject `json:"items"`
		}], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.UserID, "path.userId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			items, err := svc.ListAccountProjects(ctx, who, id)
			if err != nil {
				return nil, fail(ctx, err)
			}
			if items == nil {
				items = []app.AccountProject{}
			}
			return result(ctx, struct {
				Items []app.AccountProject `json:"items"`
			}{Items: items}, nil)
		})

	huma.Register(api, huma.Operation{OperationID: "batch-users", Method: http.MethodPost, Path: "/api/users/batch", Tags: []string{"users"}},
		func(ctx context.Context, in *struct {
			Body struct {
				Password string `json:"password"`
				Text     string `json:"text"`
			}
		}) (*body[struct {
			Items []app.BatchLine `json:"items"`
		}], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			lines, err := svc.BatchCreateUsers(ctx, who, in.Body.Password, in.Body.Text)
			if err != nil {
				return nil, fail(ctx, err)
			}
			if lines == nil {
				lines = []app.BatchLine{}
			}
			return result(ctx, struct {
				Items []app.BatchLine `json:"items"`
			}{Items: lines}, nil)
		})

	huma.Register(api, huma.Operation{OperationID: "list-departments", Method: http.MethodGet, Path: "/api/departments", Tags: []string{"org"}},
		func(ctx context.Context, _ *struct{}) (*body[struct {
			Items []app.Department `json:"items"`
		}], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			items, err := svc.ListDepartments(ctx, who)
			if err != nil {
				return nil, fail(ctx, err)
			}
			if items == nil {
				items = []app.Department{}
			}
			return result(ctx, struct {
				Items []app.Department `json:"items"`
			}{Items: items}, nil)
		})

	huma.Register(api, huma.Operation{OperationID: "create-department", Method: http.MethodPost, Path: "/api/departments", Tags: []string{"org"}},
		func(ctx context.Context, in *struct {
			Body struct {
				Name      string `json:"name"`
				ParentID  string `json:"parentId,omitempty"`
				LeaderID  string `json:"leaderId,omitempty"`
				SortOrder int    `json:"sortOrder,omitempty"`
			}
		}) (*body[app.Department], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			parentID, err := parseOptionalID(in.Body.ParentID, "body.parentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			leaderID, err := parseOptionalID(in.Body.LeaderID, "body.leaderId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.CreateDepartment(ctx, who, app.DepartmentInput{
				Name: in.Body.Name, ParentID: parentID, LeaderID: leaderID, SortOrder: in.Body.SortOrder,
			})
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "update-department", Method: http.MethodPatch, Path: "/api/departments/{departmentId}", Tags: []string{"org"}},
		func(ctx context.Context, in *struct {
			DepartmentID string `path:"departmentId"`
			Body         struct {
				Name      string `json:"name"`
				ParentID  string `json:"parentId,omitempty"`
				LeaderID  string `json:"leaderId,omitempty"`
				SortOrder int    `json:"sortOrder,omitempty"`
			}
		}) (*body[app.Department], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.DepartmentID, "path.departmentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			parentID, err := parseOptionalID(in.Body.ParentID, "body.parentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			leaderID, err := parseOptionalID(in.Body.LeaderID, "body.leaderId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.UpdateDepartment(ctx, who, id, app.DepartmentInput{
				Name: in.Body.Name, ParentID: parentID, LeaderID: leaderID, SortOrder: in.Body.SortOrder,
			})
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "delete-department", Method: http.MethodDelete, Path: "/api/departments/{departmentId}", Tags: []string{"org"}},
		func(ctx context.Context, in *struct {
			DepartmentID string `path:"departmentId"`
		}) (*struct {
			Status int `json:"-"`
		}, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.DepartmentID, "path.departmentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			if err := svc.DeleteDepartment(ctx, who, id); err != nil {
				return nil, fail(ctx, err)
			}
			return &struct {
				Status int `json:"-"`
			}{Status: http.StatusNoContent}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "list-department-members", Method: http.MethodGet, Path: "/api/departments/{departmentId}/members", Tags: []string{"org"}},
		func(ctx context.Context, in *struct {
			DepartmentID string `path:"departmentId"`
		}) (*body[struct {
			Items []app.DepartmentMember `json:"items"`
		}], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.DepartmentID, "path.departmentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			items, err := svc.ListDepartmentMembers(ctx, who, id)
			if err != nil {
				return nil, fail(ctx, err)
			}
			if items == nil {
				items = []app.DepartmentMember{}
			}
			return result(ctx, struct {
				Items []app.DepartmentMember `json:"items"`
			}{Items: items}, nil)
		})

	huma.Register(api, huma.Operation{OperationID: "get-me", Method: http.MethodGet, Path: "/api/me", Tags: []string{"me"}},
		func(ctx context.Context, _ *struct{}) (*body[app.User], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.GetMe(ctx, who)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "update-me", Method: http.MethodPatch, Path: "/api/me", Tags: []string{"me"}},
		func(ctx context.Context, in *struct {
			Body struct {
				Name        string `json:"name"`
				Phone       string `json:"phone,omitempty"`
				JobTitle    string `json:"jobTitle,omitempty"`
				EmailNotify bool   `json:"emailNotify"`
			}
		}) (*body[app.User], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.UpdateProfile(ctx, who, app.ProfileInput{
				Name: in.Body.Name, Phone: in.Body.Phone, JobTitle: in.Body.JobTitle, EmailNotify: in.Body.EmailNotify,
			})
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "change-password", Method: http.MethodPost, Path: "/api/me/password", Tags: []string{"me"}},
		func(ctx context.Context, in *struct {
			Body struct {
				OldPassword string `json:"oldPassword"`
				Password    string `json:"password"`
			}
		}) (*struct {
			Status int `json:"-"`
		}, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			request, _ := ctx.Value(httpRequestKey{}).(*http.Request)
			token := ""
			if request != nil {
				token = cookieValue(request.Header.Get("Cookie"), "guanka_session")
			}
			if err := svc.ChangePassword(ctx, who, in.Body.OldPassword, in.Body.Password, token); err != nil {
				return nil, fail(ctx, err)
			}
			return &struct {
				Status int `json:"-"`
			}{Status: http.StatusNoContent}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "list-company-activity", Method: http.MethodGet, Path: "/api/activity", Tags: []string{"org"}},
		func(ctx context.Context, in *struct {
			Project string `query:"project"`
			UserID  string `query:"userId"`
			From    string `query:"from" doc:"YYYY-MM-DD, inclusive, in the service time zone."`
			To      string `query:"to" doc:"YYYY-MM-DD, inclusive, in the service time zone."`
			Limit   string `query:"limit"`
			Offset  string `query:"offset"`
		}) (*body[app.Page[app.Activity]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			limit, err := queryInt(in.Limit, "query.limit")
			if err != nil {
				return nil, fail(ctx, err)
			}
			offset, err := queryInt(in.Offset, "query.offset")
			if err != nil {
				return nil, fail(ctx, err)
			}
			userID, err := parseOptionalID(in.UserID, "query.userId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ListCompanyActivity(ctx, who, app.CompanyFilter{
				Project: in.Project, UserID: userID, From: in.From, To: in.To, Limit: limit, Offset: offset,
			})
			return result(ctx, value, err)
		})
}
