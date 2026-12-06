package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
)

func registerLookup(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{
		OperationID: "lookup-code", Method: http.MethodGet, Path: "/api/projects/{project}/lookup",
		Tags: []string{"lookup"},
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Code    string `query:"code"`
	}) (*body[app.LookupHit], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.Lookup(ctx, who, in.Project, in.Code)
		return result(ctx, value, err)
	})
}
