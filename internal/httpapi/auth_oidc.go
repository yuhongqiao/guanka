package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
	"guanka/internal/domain"
)

type oidcRedirect struct {
	Status    int           `json:"-"`
	Location  string        `header:"Location"`
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

func registerOIDC(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{
		OperationID: "oidc-start", Method: http.MethodGet, Path: "/api/auth/oidc/start",
		Tags: []string{"auth"}, Summary: "Start single sign-on", DefaultStatus: http.StatusFound,
	}, func(ctx context.Context, _ *struct{}) (*oidcRedirect, error) {
		svc, err := deps.service()
		if err != nil {
			return nil, fail(ctx, err)
		}
		authURL, sealed, err := svc.BeginOIDC(ctx)
		if err != nil {
			return oidcBrowserError(ctx, deps, err)
		}
		return &oidcRedirect{
			Status: http.StatusFound, Location: authURL,
			SetCookie: []http.Cookie{oidcCookie(deps, sealed, 600)},
		}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "oidc-callback", Method: http.MethodGet, Path: "/api/auth/oidc/callback",
		Tags: []string{"auth"}, Summary: "Finish single sign-on", DefaultStatus: http.StatusFound,
	}, func(ctx context.Context, in *struct {
		Code   string `query:"code"`
		State  string `query:"state"`
		Cookie string `cookie:"guanka_oidc"`
	}) (*oidcRedirect, error) {
		svc, err := deps.service()
		if err != nil {
			return nil, fail(ctx, err)
		}
		request, _ := ctx.Value(httpRequestKey{}).(*http.Request)
		result, err := svc.FinishOIDC(ctx, in.Cookie, in.Code, in.State, deps.ClientIP(request))
		if err != nil {
			return oidcBrowserError(ctx, deps, err)
		}
		maxAge := int(time.Until(result.ExpiresAt).Seconds())
		if maxAge < 0 {
			maxAge = 0
		}
		return &oidcRedirect{
			Status: http.StatusFound, Location: "/my",
			SetCookie: []http.Cookie{*deps.SessionCookie(result.Token, maxAge), oidcCookie(deps, "", -1)},
		}, nil
	})
}

func oidcBrowserError(ctx context.Context, deps Deps, err error) (*oidcRedirect, error) {
	code := ""
	var violation *domain.Violation
	switch {
	case errors.As(err, &violation):
		code = string(violation.Code)
	case errors.Is(err, app.ErrRateLimited):
		code = "RATE_LIMITED"
	default:
		return nil, fail(ctx, err)
	}
	return &oidcRedirect{
		Status: http.StatusFound, Location: "/login?oidc=" + url.QueryEscape(code),
		SetCookie: []http.Cookie{oidcCookie(deps, "", -1)},
	}, nil
}

func oidcCookie(deps Deps, value string, maxAge int) http.Cookie {
	return http.Cookie{
		Name: "guanka_oidc", Value: value, Path: "/api/auth/oidc", HttpOnly: true,
		Secure: deps.secureCookie(), SameSite: http.SameSiteLaxMode, MaxAge: maxAge,
	}
}
