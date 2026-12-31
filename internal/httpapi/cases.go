package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
)

func registerCases(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "list-cases", Method: http.MethodGet, Path: "/api/projects/{project}/cases", Tags: []string{"cases"}},
		func(ctx context.Context, in *caseListQuery) (*body[app.Page[app.TestCase]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			filter, err := caseFilter(in)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ListCases(ctx, who, in.Project, filter)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "case-coverage", Method: http.MethodGet, Path: "/api/projects/{project}/case-coverage", Tags: []string{"cases"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Version string `query:"version"`
		}) (*body[app.Page[app.CoverageRow]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CaseCoverage(ctx, who, in.Project, in.Version)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-case", Method: http.MethodPost, Path: "/api/projects/{project}/cases", Tags: []string{"cases"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    caseBody
		}) (*body[app.TestCase], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CreateCase(ctx, who, in.Project, caseInput(in.Body, 0))
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "get-case", Method: http.MethodGet, Path: "/api/projects/{project}/cases/{case}", Tags: []string{"cases"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Case    string `path:"case"`
		}) (*body[app.TestCase], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.GetCase(ctx, who, in.Project, in.Case)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-case", Method: http.MethodPatch, Path: "/api/projects/{project}/cases/{case}", Tags: []string{"cases"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Case    string `path:"case"`
			Body    caseBody
		}) (*body[app.TestCase], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.UpdateCase(ctx, who, in.Project, in.Case, caseInput(in.Body, valueOr(in.Body.RowVersion)))
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "list-test-runs", Method: http.MethodGet, Path: "/api/projects/{project}/test-runs", Tags: []string{"cases"}},
		func(ctx context.Context, in *runListQuery) (*body[app.Page[app.TestRun]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			filter, err := runFilter(in)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ListRuns(ctx, who, in.Project, filter)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-test-run", Method: http.MethodPost, Path: "/api/projects/{project}/test-runs", Tags: []string{"cases"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    runBody
		}) (*body[app.TestRun], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CreateRun(ctx, who, in.Project, runInput(in.Body))
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "get-test-run", Method: http.MethodGet, Path: "/api/projects/{project}/test-runs/{run}", Tags: []string{"cases"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Run     string `path:"run"`
		}) (*body[app.TestRun], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.GetRun(ctx, who, in.Project, in.Run)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-test-run", Method: http.MethodPatch, Path: "/api/projects/{project}/test-runs/{run}", Tags: []string{"cases"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Run     string `path:"run"`
			Body    runBody
		}) (*body[app.TestRun], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.UpdateRun(ctx, who, in.Project, in.Run, runInput(in.Body))
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "add-run-cases", Method: http.MethodPost, Path: "/api/projects/{project}/test-runs/{run}/cases", Tags: []string{"cases"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Run     string `path:"run"`
			Body    struct {
				Cases       []string `json:"cases,omitempty"`
				Requirement string   `json:"requirement,omitempty"`
			}
		}) (*body[app.TestRun], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.AddCases(ctx, who, in.Project, in.Run, app.AddCasesInput{Cases: in.Body.Cases, Requirement: in.Body.Requirement})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "record-run-results", Method: http.MethodPost, Path: "/api/projects/{project}/test-runs/{run}/results", Tags: []string{"cases"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Run     string `path:"run"`
			Body    struct {
				Items []resultBody `json:"items"`
			}
		}) (*body[app.TestRun], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			items := make([]app.ResultInput, 0, len(in.Body.Items))
			for _, item := range in.Body.Items {
				items = append(items, app.ResultInput{
					Case: item.Case, Result: item.Result, Actual: item.Actual, FileBug: item.FileBug, Severity: item.Severity,
				})
			}
			value, err := svc.RecordResults(ctx, who, in.Project, in.Run, items)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "file-run-bug", Method: http.MethodPost, Path: "/api/projects/{project}/test-runs/{run}/cases/{case}/bug", Tags: []string{"cases"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Run     string `path:"run"`
			Case    string `path:"case"`
			Body    fileBugBody
		}) (*body[app.TestRun], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.FileRunBug(ctx, who, in.Project, in.Run, in.Case, in.Body.Severity)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "complete-test-run", Method: http.MethodPost, Path: "/api/projects/{project}/test-runs/{run}/complete", Tags: []string{"cases"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Run     string `path:"run"`
		}) (*body[app.TestRun], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CompleteRun(ctx, who, in.Project, in.Run)
			return result(ctx, value, err)
		})
}

type caseListQuery struct {
	Project     string `path:"project"`
	Search      string `query:"search"`
	Requirement string `query:"requirement"`
	Kind        string `query:"kind"`
	Priority    string `query:"priority"`
	Status      string `query:"status"`
	Sort        string `query:"sort"`
	Order       string `query:"order"`
	Run         string `query:"run"`
	Retest      string `query:"retest"`
	Pending     string `query:"pending"`
	Limit       string `query:"limit"`
	Offset      string `query:"offset"`
}

type caseStepBody struct {
	Action   string `json:"action"`
	Expected string `json:"expected"`
}

type caseBody struct {
	Title        string         `json:"title"`
	Requirement  string         `json:"requirement"`
	Kind         string         `json:"kind,omitempty"`
	Priority     *int           `json:"priority,omitempty"`
	Precondition string         `json:"precondition,omitempty"`
	Steps        []caseStepBody `json:"steps"`
	Status       string         `json:"status,omitempty"`
	RowVersion   *int           `json:"rowVersion,omitempty"`
}

type runListQuery struct {
	Project string `path:"project"`
	Search  string `query:"search"`
	Version string `query:"version"`
	Status  string `query:"status"`
	Sort    string `query:"sort"`
	Order   string `query:"order"`
	Limit   string `query:"limit"`
	Offset  string `query:"offset"`
}

type runBody struct {
	Name     string `json:"name"`
	Version  string `json:"version,omitempty"`
	OwnerID  string `json:"ownerId,omitempty"`
	StartsOn string `json:"startsOn,omitempty"`
	EndsOn   string `json:"endsOn,omitempty"`
}

type resultBody struct {
	Case     string `json:"case"`
	Result   string `json:"result"`
	Actual   string `json:"actual,omitempty"`
	FileBug  bool   `json:"fileBug,omitempty"`
	Severity int    `json:"severity,omitempty" doc:"Required when fileBug is true. 1 to 4. Levels 1 and 2 block the testing gate."`
}

type fileBugBody struct {
	Severity int `json:"severity" minimum:"1" maximum:"4" doc:"Required. 1 fatal, 2 severe, 3 normal, 4 minor. Levels 1 and 2 block the testing gate."`
}

func caseFilter(in *caseListQuery) (app.CaseFilter, error) {
	limit, err := queryInt(in.Limit, "query.limit")
	if err != nil {
		return app.CaseFilter{}, err
	}
	offset, err := queryInt(in.Offset, "query.offset")
	if err != nil {
		return app.CaseFilter{}, err
	}
	return app.CaseFilter{
		Search: in.Search, Requirement: in.Requirement, Kind: in.Kind, Priority: in.Priority, Status: in.Status,
		Sort: in.Sort, Order: in.Order, Run: in.Run, Retest: in.Retest, Pending: truthy(in.Pending), Limit: limit, Offset: offset,
	}, nil
}

func caseInput(body caseBody, rowVersion int) app.CaseInput {
	steps := make([]app.CaseStep, 0, len(body.Steps))
	for _, step := range body.Steps {
		steps = append(steps, app.CaseStep{Action: step.Action, Expected: step.Expected})
	}
	return app.CaseInput{
		Title: body.Title, Requirement: body.Requirement, Kind: body.Kind, Priority: valueOr(body.Priority),
		Precondition: body.Precondition, Steps: steps, Status: body.Status, RowVersion: rowVersion,
	}
}

func runFilter(in *runListQuery) (app.RunFilter, error) {
	limit, err := queryInt(in.Limit, "query.limit")
	if err != nil {
		return app.RunFilter{}, err
	}
	offset, err := queryInt(in.Offset, "query.offset")
	if err != nil {
		return app.RunFilter{}, err
	}
	return app.RunFilter{
		Search: in.Search, Version: in.Version, Status: in.Status,
		Sort: in.Sort, Order: in.Order, Limit: limit, Offset: offset,
	}, nil
}

func runInput(body runBody) app.RunInput {
	return app.RunInput{Name: body.Name, Version: body.Version, OwnerID: body.OwnerID, StartsOn: body.StartsOn, EndsOn: body.EndsOn}
}
