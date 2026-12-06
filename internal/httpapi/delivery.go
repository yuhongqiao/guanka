package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
)

func registerDelivery(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{
		OperationID: "get-delivery",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/versions/{version}/delivery",
		Tags:        []string{"delivery"},
		Description: "JSON delivery list. format=html and format=csv are files served beside this operation; any other format is 422.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Version string `path:"version"`
		Format  string `query:"format" doc:"json, html, or csv. html is a printable page and csv is a spreadsheet. This response is the JSON list."`
	}) (*body[app.Delivery], error) {
		format := strings.ToLower(strings.TrimSpace(in.Format))
		if format != "" && format != "json" {
			return nil, fail(ctx, invalidFormat())
		}
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.Delivery(ctx, who, in.Project, in.Version)
		return result(ctx, value, err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "list-plan-changes",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/versions/{version}/plan-changes",
		Tags:        []string{"delivery"},
		Description: "Plan adjustments for one version, newest first. The first date on a phase is the baseline and is not listed.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Version string `path:"version"`
	}) (*body[app.Page[app.PlanChange]], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.ListPlanChanges(ctx, who, in.Project, in.Version)
		return result(ctx, value, err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "get-review-report",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/reviews/{reviewId}/report",
		Tags:        []string{"delivery"},
		Description: "Printable HTML acceptance form, with signature and date lines.",
	}, func(ctx context.Context, in *struct {
		Project  string `path:"project"`
		ReviewID string `path:"reviewId"`
	}) (*htmlFile, error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ReviewID, "path.reviewId")
		if err != nil {
			return nil, fail(ctx, err)
		}
		file, err := svc.ReviewReport(ctx, who, in.Project, id)
		if err != nil {
			return nil, fail(ctx, err)
		}
		return &htmlFile{ContentType: file.ContentType, ContentDisposition: file.Disposition, Body: file.Body}, nil
	})
}

type htmlFile struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte
}

func invalidFormat() error {
	return &app.ValidationError{Fields: []app.FieldError{{
		Location: "query.format", Message: "format must be json, html, or csv",
	}}}
}
