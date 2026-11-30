package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"guanka/internal/app"
)

func registerDependencies(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "list-dependencies", Method: http.MethodGet, Path: "/api/projects/{project}/dependencies", Tags: []string{"dependencies"}},
		func(ctx context.Context, in *dependencyListQuery) (*body[app.Page[app.Dependency]], error) {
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
			value, err := svc.ListDependencies(ctx, who, in.Project, app.DependencyFilter{
				Search: in.Search, Kind: in.Kind, Status: in.Status, OwnerID: in.Owner,
				Open: in.Open == "1", Sort: in.Sort, Order: in.Order, Limit: limit, Offset: offset,
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-dependency", Method: http.MethodPost, Path: "/api/projects/{project}/dependencies", Tags: []string{"dependencies"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    dependencyBody
		}) (*body[app.Dependency], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			input, err := dependencyCreate(in.Body)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.CreateDependency(ctx, who, in.Project, input)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "get-dependency", Method: http.MethodGet, Path: "/api/projects/{project}/dependencies/{dependencyId}", Tags: []string{"dependencies"}},
		func(ctx context.Context, in *struct {
			Project      string `path:"project"`
			DependencyID string `path:"dependencyId"`
		}) (*body[app.Dependency], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.DependencyID, "path.dependencyId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.GetDependency(ctx, who, in.Project, id)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-dependency", Method: http.MethodPatch, Path: "/api/projects/{project}/dependencies/{dependencyId}", Tags: []string{"dependencies"}},
		func(ctx context.Context, in *struct {
			Project      string `path:"project"`
			DependencyID string `path:"dependencyId"`
			Body         dependencyPatchBody
		}) (*body[app.Dependency], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.DependencyID, "path.dependencyId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			patch, err := dependencyUpdate(in.Body)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.UpdateDependency(ctx, who, in.Project, id, patch)
			return result(ctx, value, err)
		})
}

type dependencyListQuery struct {
	Project string `path:"project"`
	Search  string `query:"search"`
	Kind    string `query:"kind"`
	Status  string `query:"status"`
	Owner   string `query:"owner"`
	Open    string `query:"open" doc:"1 keeps only unfinished dependencies."`
	Sort    string `query:"sort" doc:"updated or name."`
	Order   string `query:"order" doc:"asc or desc."`
	Limit   string `query:"limit"`
	Offset  string `query:"offset"`
}

type dependencyBody struct {
	Name         string   `json:"name"`
	Party        string   `json:"party" doc:"The other organisation. Do not put passwords here."`
	Contact      string   `json:"contact,omitempty" doc:"A person and how to reach them. Do not put passwords here."`
	Kind         string   `json:"kind" doc:"payment, invoice, hardware, system, data, or other."`
	Status       string   `json:"status,omitempty" doc:"waiting, received, developing, integrating, done, or wont. Defaults to waiting."`
	OwnerID      *string  `json:"ownerId,omitempty"`
	Needed       string   `json:"needed,omitempty" doc:"What the other party still has to provide."`
	Progress     string   `json:"progress,omitempty" doc:"What has already been done."`
	VerifyNote   string   `json:"verifyNote,omitempty" doc:"Required when status is done."`
	SkipReason   string   `json:"skipReason,omitempty" doc:"Required when status is wont."`
	AgreedOn     string   `json:"agreedOn,omitempty" doc:"YYYY-MM-DD. The day the other party promised to provide or finish this. Empty is allowed."`
	Requirements []string `json:"requirements,omitempty" doc:"Requirement codes in this project."`
}

type dependencyPatchBody struct {
	Name         *string   `json:"name,omitempty"`
	Party        *string   `json:"party,omitempty"`
	Contact      *string   `json:"contact,omitempty"`
	Kind         *string   `json:"kind,omitempty" doc:"payment, invoice, hardware, system, data, or other."`
	Status       *string   `json:"status,omitempty" doc:"waiting, received, developing, integrating, done, or wont."`
	OwnerID      *string   `json:"ownerId,omitempty" doc:"Empty string clears the owner."`
	Needed       *string   `json:"needed,omitempty"`
	Progress     *string   `json:"progress,omitempty"`
	VerifyNote   *string   `json:"verifyNote,omitempty"`
	SkipReason   *string   `json:"skipReason,omitempty"`
	AgreedOn     *string   `json:"agreedOn,omitempty" doc:"YYYY-MM-DD. Empty clears the agreed date."`
	Requirements *[]string `json:"requirements,omitempty" doc:"Replaces the linked requirements. Empty clears them."`
	RowVersion   int       `json:"rowVersion"`
}

func dependencyCreate(body dependencyBody) (app.DependencyInput, error) {
	owner, err := ownerFromBody(body.OwnerID)
	if err != nil {
		return app.DependencyInput{}, err
	}
	return app.DependencyInput{
		Name: body.Name, Party: body.Party, Contact: body.Contact, Kind: body.Kind, Status: body.Status,
		OwnerID: owner, Needed: body.Needed, Progress: body.Progress, VerifyNote: body.VerifyNote,
		SkipReason: body.SkipReason, AgreedOn: body.AgreedOn, Requirements: body.Requirements,
	}, nil
}

func dependencyUpdate(body dependencyPatchBody) (app.DependencyPatch, error) {
	patch := app.DependencyPatch{
		Name: body.Name, Party: body.Party, Contact: body.Contact, Kind: body.Kind, Status: body.Status,
		Needed: body.Needed, Progress: body.Progress, VerifyNote: body.VerifyNote, SkipReason: body.SkipReason,
		AgreedOn: body.AgreedOn, Requirements: body.Requirements, RowVersion: body.RowVersion,
	}
	if body.OwnerID != nil && strings.TrimSpace(*body.OwnerID) == "" {
		patch.ClearOwner = true
		return patch, nil
	}
	owner, err := ownerFromBody(body.OwnerID)
	if err != nil {
		return app.DependencyPatch{}, err
	}
	patch.OwnerID = owner
	return patch, nil
}

func ownerFromBody(value *string) (*uuid.UUID, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, nil
	}
	id, err := parseID(*value, "body.ownerId")
	if err != nil {
		return nil, err
	}
	return &id, nil
}
