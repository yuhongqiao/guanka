package mcp

import (
	"context"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

type caseListIn struct {
	sortedPage
	Requirement string `json:"requirement,omitempty"`
	Run         string `json:"run,omitempty"`
	Pending     bool   `json:"pending,omitempty"`
	Search      string `json:"search,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Priority    string `json:"priority,omitempty"`
	Status      string `json:"status,omitempty" jsonschema:"active or obsolete"`
	Retest      string `json:"retest,omitempty" jsonschema:"all for any reminder, change for changed requirements, regression for resolved bugs, waiting for open bugs. Omit for all cases."`
}

type resultIn struct {
	Case     string `json:"case"`
	Result   string `json:"result"`
	Actual   string `json:"actual,omitempty"`
	FileBug  bool   `json:"fileBug,omitempty"`
	Severity int    `json:"severity,omitempty" jsonschema:"Required when fileBug is true, from 1 to 4. 1、2 级会挡测试关."`
}

type recordResultsIn struct {
	Run   string     `json:"run" jsonschema:"test run code, such as TR-1"`
	Items []resultIn `json:"items"`
}

type createCaseIn struct {
	Requirement  string         `json:"requirement"`
	Title        string         `json:"title"`
	Kind         string         `json:"kind,omitempty"`
	Priority     int            `json:"priority,omitempty"`
	Precondition string         `json:"precondition,omitempty"`
	Steps        []app.CaseStep `json:"steps"`
}

type caseIn struct {
	Case string `json:"case" jsonschema:"Case code, such as C-1"`
}

type updateCaseIn struct {
	caseIn
	RowVersion   int             `json:"rowVersion"`
	Requirement  *string         `json:"requirement,omitempty"`
	Title        *string         `json:"title,omitempty"`
	Kind         *string         `json:"kind,omitempty"`
	Priority     *int            `json:"priority,omitempty"`
	Precondition *string         `json:"precondition,omitempty"`
	Steps        *[]app.CaseStep `json:"steps,omitempty"`
	Status       *string         `json:"status,omitempty" jsonschema:"active or obsolete"`
}

type createRunIn struct {
	Run          string   `json:"run,omitempty" jsonschema:"Existing run code to append cases to"`
	Name         string   `json:"name,omitempty"`
	Version      string   `json:"version,omitempty"`
	Cases        []string `json:"cases,omitempty"`
	Requirements []string `json:"requirements,omitempty" jsonschema:"Include all active cases of each requirement"`
	OwnerID      string   `json:"ownerId,omitempty" jsonschema:"Defaults to this AI's owner"`
	StartsOn     string   `json:"startsOn,omitempty"`
	EndsOn       string   `json:"endsOn,omitempty"`
}

type runIn struct {
	Run string `json:"run" jsonschema:"Test run code, such as TR-1"`
}

type runListIn struct {
	sortedPage
	Search  string `json:"search,omitempty"`
	Version string `json:"version,omitempty"`
	Status  string `json:"status,omitempty" jsonschema:"not_started, in_progress or completed"`
}

type updateRunIn struct {
	runIn
	Name     string `json:"name"`
	OwnerID  string `json:"ownerId"`
	StartsOn string `json:"startsOn" jsonschema:"YYYY-MM-DD or empty for no start"`
	EndsOn   string `json:"endsOn" jsonschema:"YYYY-MM-DD or empty for no end"`
}

func registerCaseTools(s *sdkmcp.Server) {
	projectTool(s, "list_test_cases", "Search cases by requirement (module), run, reminders or other filters. run with pending=true returns cases awaiting results.", func(ctx context.Context, w caller, in caseListIn) (any, error) {
		return w.svc.ListCases(ctx, w.actor, w.project, app.CaseFilter{Requirement: in.Requirement, Run: in.Run, Pending: in.Pending, Search: in.Search, Kind: in.Kind, Priority: in.Priority, Status: in.Status, Retest: in.Retest, Sort: in.Sort, Order: in.Order, Limit: in.Limit, Offset: int(in.Offset)})
	})
	projectTool(s, "get_test_case", "Read a case, executions, linked bugs and rowVersion.", func(ctx context.Context, w caller, in caseIn) (any, error) {
		return w.svc.GetCase(ctx, w.actor, w.project, in.Case)
	})
	projectTool(s, "create_test_case", "Write a test case on a requirement. kind is functional, api, performance, security or other. priority is 1 to 4.", func(ctx context.Context, w caller, in createCaseIn) (any, error) {
		return w.svc.CreateCase(ctx, w.actor, w.project, app.CaseInput{Title: in.Title, Requirement: in.Requirement, Kind: in.Kind, Priority: in.Priority, Precondition: in.Precondition, Steps: in.Steps})
	})
	projectTool(s, "update_test_case", "Edit a case using rowVersion. Omitted fields stay unchanged. status=obsolete retires it. steps replaces all steps.", func(ctx context.Context, w caller, in updateCaseIn) (any, error) {
		row, err := w.svc.GetCase(ctx, w.actor, w.project, in.Case)
		if err != nil {
			return nil, err
		}
		return w.svc.UpdateCase(ctx, w.actor, w.project, in.Case, app.CaseInput{
			Title: orCurrent(in.Title, row.Title), Requirement: orCurrent(in.Requirement, row.Requirement), Kind: orCurrent(in.Kind, row.Kind),
			Priority: orCurrent(in.Priority, row.Priority), Precondition: orCurrent(in.Precondition, row.Precondition), Steps: orCurrent(in.Steps, row.Steps),
			Status: orCurrent(in.Status, row.Status), RowVersion: in.RowVersion,
		})
	})
	projectTool(s, "case_coverage", "Show coverage by requirement for a version.", func(ctx context.Context, w caller, in versionIn) (any, error) {
		return w.svc.CaseCoverage(ctx, w.actor, w.project, in.Version)
	})
	projectTool(s, "list_test_gaps", "Find missing tests and execution gaps for requirement codes in one version.", func(ctx context.Context, w caller, in struct {
		versionIn
		Requirements []string `json:"requirements"`
	}) (any, error) {
		return w.svc.ListTestGaps(ctx, w.actor, w.project, in.Version, in.Requirements)
	})
	projectTool(s, "list_test_runs", "List test runs, progress, pending counts and pass rates.", func(ctx context.Context, w caller, in runListIn) (any, error) {
		return w.svc.ListRuns(ctx, w.actor, w.project, app.RunFilter{Search: in.Search, Version: in.Version, Status: in.Status, Sort: in.Sort, Order: in.Order, Limit: in.Limit, Offset: int(in.Offset)})
	})
	projectTool(s, "get_test_run", "Read a test run with its cases and results.", func(ctx context.Context, w caller, in runIn) (any, error) {
		return w.svc.GetRun(ctx, w.actor, w.project, in.Run)
	})
	projectTool(s, "create_test_run", "Create a run and add cases atomically using name and version. To append, send only run and cases or requirements. Edit the run with update_test_run.", func(ctx context.Context, w caller, in createRunIn) (any, error) {
		add := app.AddCasesInput{Cases: in.Cases, Requirements: in.Requirements}
		if in.Run != "" {
			if in.Name != "" || in.Version != "" || in.OwnerID != "" || in.StartsOn != "" || in.EndsOn != "" {
				return nil, &app.ValidationError{Fields: []app.FieldError{{Location: "run", Message: "追加用例时只传 run、cases 或 requirements；修改测试单请用 update_test_run"}}}
			}
			return w.svc.AddCases(ctx, w.actor, w.project, in.Run, add)
		}
		if in.OwnerID == "" {
			in.OwnerID = w.actor.OwnerID.String()
		}
		return w.svc.CreateRunWithCases(ctx, w.actor, w.project, app.RunInput{Name: in.Name, Version: in.Version, OwnerID: in.OwnerID, StartsOn: in.StartsOn, EndsOn: in.EndsOn}, add)
	})
	projectTool(s, "update_test_run", "Replace a writable run's name, human owner and dates. Read get_test_run first; pass both dates to preserve them.", func(ctx context.Context, w caller, in updateRunIn) (any, error) {
		return w.svc.UpdateRun(ctx, w.actor, w.project, in.Run, app.RunInput{Name: in.Name, OwnerID: in.OwnerID, StartsOn: in.StartsOn, EndsOn: in.EndsOn})
	})
	projectTool(s, "record_test_results", "Record pass, fail, blocked or skipped. Failure needs actual. fileBug requires severity from 1 to 4. 1、2 级会挡测试关.", func(ctx context.Context, w caller, in recordResultsIn) (any, error) {
		items := make([]app.ResultInput, len(in.Items))
		for i, item := range in.Items {
			items[i] = app.ResultInput{Case: item.Case, Result: item.Result, Actual: item.Actual, FileBug: item.FileBug, Severity: item.Severity}
		}
		return w.svc.RecordResults(ctx, w.actor, w.project, in.Run, items)
	})
	projectTool(s, "file_run_bug", "Report a bug for an already recorded failure. Severity 1 or 2 blocks testing and release.", func(ctx context.Context, w caller, in struct {
		runIn
		caseIn
		Severity int `json:"severity"`
	}) (any, error) {
		return w.svc.FileRunBug(ctx, w.actor, w.project, in.Run, in.Case, in.Severity)
	})
	projectTool(s, "complete_test_run", "Finish a run after recording all results. This does not approve the testing gate.", func(ctx context.Context, w caller, in runIn) (any, error) {
		return w.svc.CompleteRun(ctx, w.actor, w.project, in.Run)
	})
}
