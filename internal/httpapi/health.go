package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// HealthBody is the response of GET /api/health.
type HealthBody struct {
	Status string `json:"status" enum:"ok" doc:"Always ok while the server is up"`
}

type healthOutput struct{ Body HealthBody }

func registerHealth(api huma.API, _ Deps) {
	huma.Register(api, huma.Operation{
		OperationID: "get-health",
		Method:      http.MethodGet,
		Path:        "/api/health",
		Summary:     "Health check",
		Tags:        []string{"meta"},
	}, func(context.Context, *struct{}) (*healthOutput, error) {
		return &healthOutput{Body: HealthBody{Status: "ok"}}, nil
	})
}
