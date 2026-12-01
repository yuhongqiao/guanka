package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
)

func registerOnboarding(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{
		OperationID: "list-templates", Method: http.MethodGet, Path: "/api/templates",
		Tags: []string{"onboarding"}, Summary: "Project templates",
		Description: "The installed project templates. A new project uses zh-CN when it does not name one.",
	}, func(ctx context.Context, _ *struct{}) (*body[app.Page[app.TemplateItem]], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.ListTemplates(ctx, who)
		return result(ctx, value, err)
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-onboarding", Method: http.MethodGet, Path: "/api/projects/{project}/onboarding",
		Tags: []string{"onboarding"}, Summary: "Onboarding window",
		Description: "Progress of an existing project being brought in: repository sync, imported requirements, backfilled phases, and external dependencies. instructions is the text to give an AI. allowedActions includes backfill and finish while a person who manages the project still has the window open, and download for anyone who can view it.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
	}) (*body[app.Onboarding], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.GetOnboarding(ctx, who, in.Project)
		return result(ctx, value, err)
	})

	huma.Register(api, huma.Operation{
		OperationID: "backfill-phases", Method: http.MethodPost, Path: "/api/projects/{project}/onboarding/backfill",
		Tags: []string{"onboarding"}, Summary: "Record phases that already passed",
		Description: "A person who manages the project marks phases passed without a review, while onboarding is open. Each item needs the real pass date, the evidence, and rowVersion. The batch is all or nothing. An AI cannot call it. After onboarding ends the response is 409 ONBOARDING_CLOSED.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Body    struct {
			Items []struct {
				Requirement string `json:"requirement"`
				Phase       string `json:"phase"`
				PassedOn    string `json:"passedOn" format:"date" doc:"YYYY-MM-DD. The day the phase actually passed."`
				Evidence    string `json:"evidence" doc:"Why this phase counts as passed. At most 500 characters."`
				RowVersion  int    `json:"rowVersion"`
			} `json:"items" minItems:"1" maxItems:"60"`
		}
	}) (*body[app.Onboarding], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		items := make([]app.BackfillItem, 0, len(in.Body.Items))
		for _, item := range in.Body.Items {
			items = append(items, app.BackfillItem{
				Requirement: item.Requirement, Phase: item.Phase, PassedOn: item.PassedOn,
				Evidence: item.Evidence, RowVersion: item.RowVersion,
			})
		}
		value, err := svc.Backfill(ctx, who, in.Project, items)
		return result(ctx, value, err)
	})

	huma.Register(api, huma.Operation{
		OperationID: "finish-onboarding", Method: http.MethodPost, Path: "/api/projects/{project}/onboarding/finish",
		Tags: []string{"onboarding"}, Summary: "End onboarding",
		Description: "Closes the window. Further backfill is refused. The request body is an empty object.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
	}) (*body[app.Onboarding], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.FinishOnboarding(ctx, who, in.Project)
		return result(ctx, value, err)
	})

	huma.Register(api, huma.Operation{
		OperationID: "download-repo-template", Method: http.MethodGet, Path: "/api/projects/{project}/repo-template",
		Tags: []string{"onboarding"}, Summary: "Download the repository template",
		Description: "A zip with the document directories, the board README, AGENTS.md, and .mcp.json. The token placeholder is ${GUANKA_TOKEN}. Anyone who can view the project can download it, including after onboarding ends.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
	}) (*htmlFile, error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		file, err := svc.RepoTemplate(ctx, who, in.Project)
		if err != nil {
			return nil, fail(ctx, err)
		}
		return &htmlFile{ContentType: file.ContentType, ContentDisposition: file.Disposition, Body: file.Body}, nil
	})
}
