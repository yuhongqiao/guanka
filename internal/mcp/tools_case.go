package mcp

import (
	"context"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

func registerCaseTools(server *sdkmcp.Server) {
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "list_test_cases", Description: "List test cases. requirement limits them to one requirement. run with pending=true lists cases still waiting in that test run."}, listTestCases)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "create_test_case", Description: "Write a test case on a requirement. Steps are the action and the expected result. kind is functional, api, performance, security, or other. priority is 1 to 4."}, createTestCase)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "create_test_run", Description: "Open a test run, or add cases to one that already exists. Pass run to append. Otherwise pass name and version. cases names individual cases. requirements adds every active case of those requirements. The owner is this AI's owner."}, createTestRun)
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

type caseStepIn struct {
	Action   string `json:"action"`
	Expected string `json:"expected"`
}

type createCaseIn struct {
	Requirement  string       `json:"requirement"`
	Title        string       `json:"title"`
	Kind         string       `json:"kind,omitempty"`
	Priority     int          `json:"priority,omitempty"`
	Precondition string       `json:"precondition,omitempty"`
	Steps        []caseStepIn `json:"steps"`
}

func createTestCase(ctx context.Context, _ *sdkmcp.CallToolRequest, in createCaseIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.TestCase{}, err
	}
	steps := make([]app.CaseStep, 0, len(in.Steps))
	for _, step := range in.Steps {
		steps = append(steps, app.CaseStep{Action: step.Action, Expected: step.Expected})
	}
	created, err := who.svc.CreateCase(ctx, who.actor, who.project, app.CaseInput{
		Title: in.Title, Requirement: in.Requirement, Kind: in.Kind, Priority: in.Priority,
		Precondition: in.Precondition, Steps: steps,
	})
	return nil, created, done(ctx, who, err)
}

type createRunIn struct {
	Run          string   `json:"run,omitempty" jsonschema:"Existing run code, such as TR-1. When set, the cases are added to that run."`
	Name         string   `json:"name,omitempty"`
	Version      string   `json:"version,omitempty"`
	Cases        []string `json:"cases,omitempty"`
	Requirements []string `json:"requirements,omitempty" jsonschema:"Requirement codes. Every active case of each one is added."`
}

func createTestRun(ctx context.Context, _ *sdkmcp.CallToolRequest, in createRunIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.TestRun{}, err
	}
	add := app.AddCasesInput{Cases: in.Cases, Requirements: in.Requirements}
	if in.Run != "" {
		run, err := who.svc.AddCases(ctx, who.actor, who.project, in.Run, add)
		return nil, run, done(ctx, who, err)
	}
	owner := ""
	if who.actor.OwnerID != uuid.Nil {
		owner = who.actor.OwnerID.String()
	}
	run, err := who.svc.CreateRun(ctx, who.actor, who.project, app.RunInput{
		Name: in.Name, Version: in.Version, OwnerID: owner,
	})
	if err != nil || (len(in.Cases) == 0 && len(in.Requirements) == 0) {
		return nil, run, done(ctx, who, err)
	}
	run, err = who.svc.AddCases(ctx, who.actor, who.project, run.Code, add)
	return nil, run, done(ctx, who, err)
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
