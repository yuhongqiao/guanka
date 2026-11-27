package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"guanka/internal/app"
)

type body[T any] struct{ Body T }

func result[T any](ctx context.Context, value T, err error) (*body[T], error) {
	if err != nil {
		return nil, fail(ctx, err)
	}
	return &body[T]{Body: value}, nil
}

func badID(location string) error {
	return &app.ValidationError{Fields: []app.FieldError{{Location: location, Message: "invalid id"}}}
}

func parseID(value, location string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.UUID{}, badID(location)
	}
	return id, nil
}

func parseOptionalID(value, location string) (*uuid.UUID, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	id, err := parseID(value, location)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func truthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func queryInt(value string, location string) (int, error) {
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, &app.ValidationError{Fields: []app.FieldError{{Location: location, Message: "must be a number"}}}
	}
	return n, nil
}

func registerAuth(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "login", Method: http.MethodPost, Path: "/api/auth/login", Tags: []string{"auth"}},
		func(ctx context.Context, in *struct {
			Body struct {
				Email    string `json:"email"`
				Password string `json:"password"`
			}
		}) (*struct {
			SetCookie string `header:"Set-Cookie"`
			Body      app.User
		}, error) {
			svc, err := deps.service()
			if err != nil {
				return nil, fail(ctx, err)
			}
			request, _ := ctx.Value(httpRequestKey{}).(*http.Request)
			logged, err := svc.Login(ctx, in.Body.Email, in.Body.Password, deps.ClientIP(request))
			if err != nil {
				return nil, fail(ctx, err)
			}
			maxAge := int(time.Until(logged.ExpiresAt).Seconds())
			if maxAge < 0 {
				maxAge = 0
			}
			return &struct {
				SetCookie string `header:"Set-Cookie"`
				Body      app.User
			}{SetCookie: deps.SessionCookie(logged.Token, maxAge).String(), Body: logged.User}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "logout", Method: http.MethodPost, Path: "/api/auth/logout", Tags: []string{"auth"}},
		func(ctx context.Context, _ *struct{}) (*struct {
			Status    int    `json:"-"`
			SetCookie string `header:"Set-Cookie"`
		}, error) {
			svc, err := deps.service()
			if err != nil {
				return nil, fail(ctx, err)
			}
			request, _ := ctx.Value(httpRequestKey{}).(*http.Request)
			token := ""
			if request != nil {
				token = cookieValue(request.Header.Get("Cookie"), "guanka_session")
			}
			if err := svc.Logout(ctx, token); err != nil {
				return nil, fail(ctx, err)
			}
			return &struct {
				Status    int    `json:"-"`
				SetCookie string `header:"Set-Cookie"`
			}{Status: http.StatusNoContent, SetCookie: deps.SessionCookie("", -1).String()}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "me", Method: http.MethodGet, Path: "/api/auth/me", Tags: []string{"auth"}},
		func(ctx context.Context, _ *struct{}) (*body[app.User], error) {
			user, ok := requestContextUser(ctx)
			if !ok {
				return nil, fail(ctx, app.ErrUnauthenticated)
			}
			return result(ctx, user, nil)
		})

	huma.Register(api, huma.Operation{OperationID: "list-users", Method: http.MethodGet, Path: "/api/users", Tags: []string{"users"}},
		func(ctx context.Context, in *struct {
			Limit  string `query:"limit"`
			Offset string `query:"offset"`
		}) (*body[app.Page[app.User]], error) {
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
			value, err := svc.ListUsers(ctx, who, limit, offset)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "create-user", Method: http.MethodPost, Path: "/api/users", Tags: []string{"users"}},
		func(ctx context.Context, in *struct {
			Body struct {
				Email    string `json:"email"`
				Name     string `json:"name"`
				Password string `json:"password"`
				IsAdmin  bool   `json:"isAdmin"`
			}
		}) (*body[app.User], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CreateUser(ctx, who, in.Body.Email, in.Body.Name, in.Body.Password, in.Body.IsAdmin)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "update-user", Method: http.MethodPatch, Path: "/api/users/{userId}", Tags: []string{"users"}},
		func(ctx context.Context, in *struct {
			UserID string `path:"userId"`
			Body   struct {
				Status   *string `json:"status,omitempty"`
				Password *string `json:"password,omitempty"`
				IsAdmin  *bool   `json:"isAdmin,omitempty"`
			}
		}) (*body[app.User], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.UserID, "path.userId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.UpdateUser(ctx, who, id, app.UserPatch{Status: in.Body.Status, Password: in.Body.Password, IsAdmin: in.Body.IsAdmin})
			return result(ctx, value, err)
		})
}

func requestContextUser(ctx context.Context) (app.User, bool) {
	user, ok := ctx.Value(currentUserKey{}).(app.User)
	return user, ok
}

func actorService(ctx context.Context, deps Deps) (app.Actor, *app.Service, error) {
	svc, err := deps.service()
	if err != nil {
		return app.Actor{}, nil, fail(ctx, err)
	}
	user, ok := requestContextUser(ctx)
	if !ok {
		return app.Actor{}, nil, fail(ctx, app.ErrUnauthenticated)
	}
	return app.Human(user.ID, app.SourceWeb), svc, nil
}
