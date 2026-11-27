package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/domain"
)

// Example module: the data comes from the domain package, and the response schema
// (including the list of allowed values) is generated from it, so the web app's types
// can never disagree with the server.

// PhasesBody is the response of GET /api/meta/phases.
type PhasesBody struct {
	Phases   []PhaseItem  `json:"phases" doc:"Every phase, in order"`
	Statuses []StatusName `json:"statuses" doc:"Every status a phase can have"`
}

// PhaseItem is one phase and its position, 0 being the first.
type PhaseItem struct {
	Key   PhaseName `json:"key"`
	Order int       `json:"order" minimum:"0"`
}

// PhaseName is a phase key. Its schema lists every phase from the domain package.
type PhaseName string

// Schema documents PhaseName as the domain phase enum so the OpenAPI description cannot drift.
func (PhaseName) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Type: huma.TypeString, Enum: enumOf(domain.AllPhases())}
}

// StatusName is a status key. Its schema lists every status from the domain package.
type StatusName string

// Schema documents StatusName as the domain status enum so the OpenAPI description cannot drift.
func (StatusName) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Type: huma.TypeString, Enum: enumOf(domain.AllStatuses())}
}

func enumOf[T ~string](values []T) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

type phasesOutput struct{ Body PhasesBody }

func registerMeta(api huma.API, _ Deps) {
	huma.Register(api, huma.Operation{
		OperationID: "get-phases",
		Method:      http.MethodGet,
		Path:        "/api/meta/phases",
		Summary:     "Phase order and status vocabulary",
		Tags:        []string{"meta"},
	}, func(context.Context, *struct{}) (*phasesOutput, error) {
		// A nil slice encodes as null. Lists are empty arrays when there is nothing to return.
		out := &phasesOutput{Body: PhasesBody{
			Phases:   make([]PhaseItem, 0, len(domain.AllPhases())),
			Statuses: make([]StatusName, 0, len(domain.AllStatuses())),
		}}
		for i, p := range domain.AllPhases() {
			out.Body.Phases = append(out.Body.Phases, PhaseItem{Key: PhaseName(p), Order: i})
		}
		for _, s := range domain.AllStatuses() {
			out.Body.Statuses = append(out.Body.Statuses, StatusName(s))
		}
		return out, nil
	})
}
