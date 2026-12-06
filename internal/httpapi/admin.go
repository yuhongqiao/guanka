package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
)

func registerAdmin(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "get-settings-general", Method: http.MethodGet, Path: "/api/admin/settings/general", Tags: []string{"admin"}},
		func(ctx context.Context, _ *struct{}) (*body[app.GeneralSettings], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ReadGeneral(ctx, who)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "put-settings-general", Method: http.MethodPut, Path: "/api/admin/settings/general", Tags: []string{"admin"}},
		func(ctx context.Context, in *struct{ Body app.GeneralInput }) (*body[app.GeneralSettings], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if err := svc.SaveGeneral(ctx, who, in.Body); err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ReadGeneral(ctx, who)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "get-settings-access", Method: http.MethodGet, Path: "/api/admin/settings/access", Tags: []string{"admin"}},
		func(ctx context.Context, _ *struct{}) (*body[app.AccessSettings], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ReadAccess(ctx, who)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "put-settings-access", Method: http.MethodPut, Path: "/api/admin/settings/access", Tags: []string{"admin"}},
		func(ctx context.Context, in *struct{ Body app.AccessInput }) (*body[app.AccessSettings], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if err := svc.SaveAccess(ctx, who, in.Body); err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ReadAccess(ctx, who)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "get-settings-gates", Method: http.MethodGet, Path: "/api/admin/settings/gates", Tags: []string{"admin"}},
		func(ctx context.Context, _ *struct{}) (*body[app.GateSettings], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ReadGates(ctx, who)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "put-settings-gates", Method: http.MethodPut, Path: "/api/admin/settings/gates", Tags: []string{"admin"}},
		func(ctx context.Context, in *struct {
			Body struct {
				Phases []app.GatePhase `json:"phases"`
			}
		}) (*body[app.GateSettings], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if err := svc.SaveGates(ctx, who, in.Body.Phases); err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ReadGates(ctx, who)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "get-settings-mail", Method: http.MethodGet, Path: "/api/admin/settings/mail", Tags: []string{"admin"}},
		func(ctx context.Context, _ *struct{}) (*body[app.MailSettings], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ReadMail(ctx, who)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "put-settings-mail", Method: http.MethodPut, Path: "/api/admin/settings/mail", Tags: []string{"admin"}},
		func(ctx context.Context, in *struct{ Body app.MailInput }) (*body[app.MailSettings], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if err := svc.SaveMail(ctx, who, in.Body); err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ReadMail(ctx, who)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "test-settings-mail", Method: http.MethodPost, Path: "/api/admin/settings/mail/test", Tags: []string{"admin"}},
		func(ctx context.Context, in *struct {
			Body struct {
				To string `json:"to"`
			}
		}) (*body[struct {
			Sent bool `json:"sent"`
		}], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if err := svc.SendTestMail(ctx, who, in.Body.To); err != nil {
				return nil, fail(ctx, err)
			}
			return result(ctx, struct {
				Sent bool `json:"sent"`
			}{Sent: true}, nil)
		})

	huma.Register(api, huma.Operation{OperationID: "get-settings-oidc", Method: http.MethodGet, Path: "/api/admin/settings/oidc", Tags: []string{"admin"}},
		func(ctx context.Context, _ *struct{}) (*body[app.OIDCSettings], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ReadOIDC(ctx, who)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "put-settings-oidc", Method: http.MethodPut, Path: "/api/admin/settings/oidc", Tags: []string{"admin"}},
		func(ctx context.Context, in *struct{ Body app.OIDCInput }) (*body[app.OIDCSettings], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if err := svc.SaveOIDC(ctx, who, in.Body); err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ReadOIDC(ctx, who)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "get-settings-signup", Method: http.MethodGet, Path: "/api/admin/settings/signup", Tags: []string{"admin"}},
		func(ctx context.Context, _ *struct{}) (*body[app.SignupSettings], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			svc.SetSignupFromEnv(deps.Config.AllowSignup)
			value, err := svc.ReadSignup(ctx, who)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "put-settings-signup", Method: http.MethodPut, Path: "/api/admin/settings/signup", Tags: []string{"admin"}},
		func(ctx context.Context, in *struct{ Body app.SignupInput }) (*body[app.SignupSettings], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			svc.SetSignupFromEnv(deps.Config.AllowSignup)
			if err := svc.SaveSignup(ctx, who, in.Body); err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ReadSignup(ctx, who)
			return result(ctx, value, err)
		})

	huma.Register(api, huma.Operation{OperationID: "get-system", Method: http.MethodGet, Path: "/api/admin/system", Tags: []string{"admin"}},
		func(ctx context.Context, _ *struct{}) (*body[app.SystemInfo], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ReadSystem(ctx, who, Version)
			return result(ctx, value, err)
		})
}
