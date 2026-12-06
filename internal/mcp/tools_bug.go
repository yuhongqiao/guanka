package mcp

import (
	"context"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

func registerBugTools(server *sdkmcp.Server) {
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "list_bugs", Description: "List bugs. assignee=me lists bugs assigned to you. open=true hides closed bugs."}, listBugs)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "report_bug", Description: "Report a bug. It starts active. severity and priority are 1 to 4."}, reportBug)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "resolve_bug", Description: "Resolve an active bug. resolution is fixed, wontfix, duplicate, by_design, not_repro, deferred, or external. duplicate needs duplicateOf."}, resolveBug)
}

type bugListIn struct {
	Search      string `json:"search,omitempty"`
	Status      string `json:"status,omitempty"`
	Severity    string `json:"severity,omitempty"`
	Assignee    string `json:"assignee,omitempty" jsonschema:"me or a member id"`
	Reporter    string `json:"reporter,omitempty"`
	Requirement string `json:"requirement,omitempty"`
	Open        bool   `json:"open,omitempty"`
}

func listBugs(ctx context.Context, req *sdkmcp.CallToolRequest, in bugListIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Page[app.Bug]{}, err
	}
	page, err := who.svc.ListBugs(ctx, who.actor, who.project, app.BugFilter{
		Search: in.Search, Status: in.Status, Severity: in.Severity, Assignee: in.Assignee,
		Reporter: in.Reporter, Requirement: in.Requirement, Open: in.Open, Limit: 50,
	})
	return nil, page, done(ctx, req, who, err)
}

type reportBugIn struct {
	Title       string `json:"title"`
	Steps       string `json:"steps,omitempty"`
	Severity    int    `json:"severity,omitempty"`
	Priority    int    `json:"priority,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Version     string `json:"version,omitempty"`
	Requirement string `json:"requirement,omitempty"`
	Task        string `json:"task,omitempty"`
}

func reportBug(ctx context.Context, req *sdkmcp.CallToolRequest, in reportBugIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Bug{}, err
	}
	bug, err := who.svc.ReportBug(ctx, who.actor, who.project, app.BugInput{
		Title: in.Title, Steps: in.Steps, Severity: in.Severity, Priority: in.Priority, Kind: in.Kind,
		Version: in.Version, Requirement: in.Requirement, Task: in.Task,
	})
	return nil, bug, done(ctx, req, who, err)
}

type resolveBugIn struct {
	Bug         string `json:"bug" jsonschema:"bug code, such as BUG-12"`
	Resolution  string `json:"resolution"`
	DuplicateOf string `json:"duplicateOf,omitempty"`
	RowVersion  int    `json:"rowVersion"`
}

func resolveBug(ctx context.Context, req *sdkmcp.CallToolRequest, in resolveBugIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Bug{}, err
	}
	bug, err := who.svc.ResolveBug(ctx, who.actor, who.project, in.Bug, in.Resolution, in.DuplicateOf, in.RowVersion)
	return nil, bug, done(ctx, req, who, err)
}
