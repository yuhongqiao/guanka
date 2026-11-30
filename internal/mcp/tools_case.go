package mcp

import (
	"context"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

func registerCaseTools(server *sdkmcp.Server) {
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "list_test_cases", Description: "List test cases. requirement limits them to one requirement. run with pending=true lists cases still waiting in that test run."}, listTestCases)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "record_test_results", Description: "Record results for cases in a test run. result is pass, fail, blocked, or skipped. A failure needs actual. fileBug opens a bug from that failure and then severity is required, from 1 to 4. 1、2 级会挡测试关."}, recordTestResults)
}

type caseListIn struct {
	Requirement string `json:"requirement,omitempty"`
	Run         string `json:"run,omitempty"`
	Pending     bool   `json:"pending,omitempty"`
}

func listTestCases(ctx context.Context, _ *sdkmcp.CallToolRequest, in caseListIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Page[app.TestCase]{}, err
	}
	page, err := who.svc.ListCases(ctx, who.actor, who.project, app.CaseFilter{
		Requirement: in.Requirement, Run: in.Run, Pending: in.Pending, Limit: 50,
	})
	return nil, page, done(ctx, who, err)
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

func recordTestResults(ctx context.Context, _ *sdkmcp.CallToolRequest, in recordResultsIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.TestRun{}, err
	}
	items := make([]app.ResultInput, 0, len(in.Items))
	for _, item := range in.Items {
		items = append(items, app.ResultInput{Case: item.Case, Result: item.Result, Actual: item.Actual, FileBug: item.FileBug, Severity: item.Severity})
	}
	run, err := who.svc.RecordResults(ctx, who.actor, who.project, in.Run, items)
	return nil, run, done(ctx, who, err)
}
