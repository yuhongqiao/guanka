package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
)

func registerBugs(api huma.API, deps Deps) {
	registerBugModules(api, deps)
	huma.Register(api, huma.Operation{OperationID: "list-bugs", Method: http.MethodGet, Path: "/api/projects/{project}/bugs", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			BugListQuery
			Trash bool `query:"trash"`
		}) (*body[app.Page[app.Bug]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			filter, err := bugFilter(&in.BugListQuery)
			if err != nil {
				return nil, fail(ctx, err)
			}
			filter.Trash = in.Trash
			value, err := svc.ListBugs(ctx, who, in.Project, filter)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "export-bugs", Method: http.MethodGet, Path: "/api/projects/{project}/bugs-export", Tags: []string{"bugs"}},
		func(ctx context.Context, in *BugListQuery) (*body[csvFile], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			filter, err := bugFilter(in)
			if err != nil {
				return nil, fail(ctx, err)
			}
			file, err := svc.ExportBugs(ctx, who, in.Project, filter)
			if err != nil {
				return nil, fail(ctx, err)
			}
			return &body[csvFile]{Body: csvFile{Filename: in.Project + "-bugs.csv", Body: file}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "report-bug", Method: http.MethodPost, Path: "/api/projects/{project}/bugs", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    bugBody
		}) (*body[app.Bug], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			input, err := bugInput(in.Body, 0)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ReportBug(ctx, who, in.Project, input)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "get-bug", Method: http.MethodGet, Path: "/api/projects/{project}/bugs/{bug}", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Bug     string `path:"bug"`
		}) (*body[app.Bug], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.GetBug(ctx, who, in.Project, in.Bug)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-bug", Method: http.MethodPatch, Path: "/api/projects/{project}/bugs/{bug}", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Bug     string `path:"bug"`
			Body    bugBody
		}) (*body[app.Bug], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			input, err := bugInput(in.Body, valueOr(in.Body.RowVersion))
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.UpdateBug(ctx, who, in.Project, in.Bug, input)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "delete-bug", Method: http.MethodDelete, Path: "/api/projects/{project}/bugs/{bug}", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project    string `path:"project"`
			Bug        string `path:"bug"`
			RowVersion int    `query:"rowVersion" required:"true" minimum:"1" maximum:"1000000000"`
		}) (*struct{}, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if err := svc.SetBugDeleted(ctx, who, in.Project, in.Bug, in.RowVersion, true); err != nil {
				return nil, fail(ctx, err)
			}
			return &struct{}{}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "restore-bug", Method: http.MethodPost, Path: "/api/projects/{project}/bugs/{bug}/restore", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Bug     string `path:"bug"`
			Body    struct {
				RowVersion int `json:"rowVersion"`
			}
		}) (*struct{}, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if err := svc.SetBugDeleted(ctx, who, in.Project, in.Bug, in.Body.RowVersion, false); err != nil {
				return nil, fail(ctx, err)
			}
			return &struct{}{}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "assign-bug", Method: http.MethodPost, Path: "/api/projects/{project}/bugs/{bug}/assign", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Bug     string `path:"bug"`
			Body    bugAssignBody
		}) (*body[app.Bug], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			userID, err := parseOptionalID(deref(in.Body.UserID), "body.userId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			agentID, err := parseOptionalID(deref(in.Body.AgentID), "body.agentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.AssignBug(ctx, who, in.Project, in.Bug, userID, agentID, in.Body.RowVersion)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "resolve-bug", Method: http.MethodPost, Path: "/api/projects/{project}/bugs/{bug}/resolve", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Bug     string `path:"bug"`
			Body    bugResolveBody
		}) (*body[app.Bug], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ResolveBug(ctx, who, in.Project, in.Bug, in.Body.BugResolution, in.Body.RowVersion)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "close-bug", Method: http.MethodPost, Path: "/api/projects/{project}/bugs/{bug}/close", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Bug     string `path:"bug"`
			Body    struct {
				RowVersion int `json:"rowVersion"`
			}
		}) (*body[app.Bug], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CloseBug(ctx, who, in.Project, in.Bug, in.Body.RowVersion)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "reactivate-bug", Method: http.MethodPost, Path: "/api/projects/{project}/bugs/{bug}/reactivate", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Bug     string `path:"bug"`
			Body    struct {
				Reason     string `json:"reason"`
				RowVersion int    `json:"rowVersion"`
			}
		}) (*body[app.Bug], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ReactivateBug(ctx, who, in.Project, in.Bug, in.Body.Reason, in.Body.RowVersion)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "assign-bugs", Method: http.MethodPost, Path: "/api/projects/{project}/bug-batches/assign", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Items   []bugChangeBody `json:"items"`
				UserID  *string         `json:"userId,omitempty"`
				AgentID *string         `json:"agentId,omitempty"`
			}
		}) (*body[app.Page[app.Bug]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			userID, err := parseOptionalID(deref(in.Body.UserID), "body.userId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			agentID, err := parseOptionalID(deref(in.Body.AgentID), "body.agentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.AssignBugs(ctx, who, in.Project, bugChanges(in.Body.Items), userID, agentID)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "resolve-bugs", Method: http.MethodPost, Path: "/api/projects/{project}/bug-batches/resolve", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Items []bugChangeBody `json:"items"`
				app.BugResolution
			}
		}) (*body[app.Page[app.Bug]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ResolveBugs(ctx, who, in.Project, bugChanges(in.Body.Items), in.Body.BugResolution)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "confirm-bug", Method: http.MethodPost, Path: "/api/projects/{project}/bugs/{bug}/confirm", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Bug     string `path:"bug"`
			Body    struct {
				RowVersion int `json:"rowVersion"`
			}
		}) (*body[app.Bug], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ConfirmBug(ctx, who, in.Project, in.Bug, in.Body.RowVersion)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "copy-bug", Method: http.MethodPost, Path: "/api/projects/{project}/bugs/{bug}/copy", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Bug     string `path:"bug"`
			Body    deriveBugBody
		}) (*body[app.Bug], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CopyBug(ctx, who, in.Project, app.BugChange{Code: in.Bug, RowVersion: in.Body.RowVersion}, in.Body.Title)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "convert-bug", Method: http.MethodPost, Path: "/api/projects/{project}/bugs/{bug}/convert", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Bug     string `path:"bug"`
			Body    deriveBugBody
		}) (*body[app.Requirement], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ConvertBug(ctx, who, in.Project, app.BugChange{Code: in.Bug, RowVersion: in.Body.RowVersion}, in.Body.Title)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-bugs", Method: http.MethodPost, Path: "/api/projects/{project}/bug-batches/update", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Items    []bugChangeBody `json:"items"`
				ModuleID *string         `json:"moduleId,omitempty"`
				Priority *int            `json:"priority,omitempty"`
			}
		}) (*body[app.Page[app.Bug]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.UpdateBugs(ctx, who, in.Project, bugChanges(in.Body.Items), in.Body.ModuleID, in.Body.Priority)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "reactivate-bugs", Method: http.MethodPost, Path: "/api/projects/{project}/bug-batches/reactivate", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Items  []bugChangeBody `json:"items"`
				Reason string          `json:"reason"`
			}
		}) (*body[app.Page[app.Bug]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ReactivateBugs(ctx, who, in.Project, bugChanges(in.Body.Items), in.Body.Reason)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "close-bugs", Method: http.MethodPost, Path: "/api/projects/{project}/bug-batches/close", Tags: []string{"bugs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Items []bugChangeBody `json:"items"`
			}
		}) (*body[app.Page[app.Bug]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CloseBugs(ctx, who, in.Project, bugChanges(in.Body.Items))
			return result(ctx, value, err)
		})
}

// BugListQuery contains the filters shared by the ledger and normal export.
type BugListQuery struct {
	Release            string `query:"release" doc:"published, unpublished, unnecessary, waiting, verifiable or preproduction"`
	ReleaseEnvironment string `query:"releaseEnvironment" doc:"Environment UUID. Limits availability checks to this environment."`
	Resolver           string `query:"resolver" doc:"Member UUID or me"`
	FixedVersion       string `query:"fixedVersion"`
	Confirmation       string `query:"confirmation" doc:"pending or confirmed, active bugs only"`
	Project            string `path:"project"`
	ModuleID           string `query:"moduleId" doc:"Module UUID or none for unclassified"`
	Search             string `query:"search"`
	Status             string `query:"status"`
	Severity           string `query:"severity"`
	Priority           string `query:"priority"`
	Kind               string `query:"kind"`
	Assignee           string `query:"assignee"`
	Reporter           string `query:"reporter"`
	Version            string `query:"version"`
	Requirement        string `query:"requirement"`
	Sort               string `query:"sort" doc:"created (default), number, severity, priority, status or updated. Status groups are active, resolved, closed in ascending order, newest first within each group."`
	Order              string `query:"order" doc:"asc or desc (default)"`
	Open               string `query:"open"`
	Ledger             bool   `query:"ledger"`
	HasImage           bool   `query:"hasImage"`
	Limit              string `query:"limit"`
	Offset             string `query:"offset"`
}

type bugBody struct {
	ModuleID    *string `json:"moduleId,omitempty" doc:"Module UUID. Omit to keep, empty string to clear."`
	Title       string  `json:"title"`
	Steps       *string `json:"steps,omitempty"`
	Severity    *int    `json:"severity,omitempty"`
	Priority    *int    `json:"priority,omitempty"`
	Kind        *string `json:"kind,omitempty"`
	Version     *string `json:"version,omitempty"`
	Requirement *string `json:"requirement,omitempty"`
	Task        *string `json:"task,omitempty"`
	UserID      *string `json:"userId,omitempty"`
	AgentID     *string `json:"agentId,omitempty"`
	DueOn       *string `json:"dueOn,omitempty"`
	RowVersion  *int    `json:"rowVersion,omitempty"`
}

type bugAssignBody struct {
	UserID     *string `json:"userId,omitempty"`
	AgentID    *string `json:"agentId,omitempty"`
	RowVersion int     `json:"rowVersion"`
}

type bugResolveBody struct {
	app.BugResolution
	RowVersion int `json:"rowVersion"`
}

type deriveBugBody struct {
	Title      string `json:"title"`
	RowVersion int    `json:"rowVersion"`
}

type bugChangeBody struct {
	Code       string `json:"code"`
	RowVersion int    `json:"rowVersion"`
}

func bugFilter(in *BugListQuery) (app.BugFilter, error) {
	limit, err := queryInt(in.Limit, "query.limit")
	if err != nil {
		return app.BugFilter{}, err
	}
	offset, err := queryInt(in.Offset, "query.offset")
	if err != nil {
		return app.BugFilter{}, err
	}
	return app.BugFilter{
		Release: in.Release, ReleaseEnvironment: in.ReleaseEnvironment, Resolver: in.Resolver,
		Confirmation: in.Confirmation, FixedVersion: in.FixedVersion, ModuleID: in.ModuleID, Search: in.Search, Status: in.Status, Severity: in.Severity, Priority: in.Priority, Kind: in.Kind,
		Assignee: in.Assignee, Reporter: in.Reporter, Version: in.Version, Requirement: in.Requirement,
		Sort: in.Sort, Order: in.Order, Open: truthy(in.Open), Ledger: in.Ledger, HasImage: in.HasImage, Limit: limit, Offset: offset,
	}, nil
}

func bugInput(body bugBody, rowVersion int) (app.BugInput, error) {
	userID, err := parseOptionalID(deref(body.UserID), "body.userId")
	if err != nil {
		return app.BugInput{}, err
	}
	agentID, err := parseOptionalID(deref(body.AgentID), "body.agentId")
	if err != nil {
		return app.BugInput{}, err
	}
	return app.BugInput{
		ModuleID: body.ModuleID, Title: body.Title, Steps: deref(body.Steps), Severity: valueOr(body.Severity), Priority: valueOr(body.Priority), Kind: deref(body.Kind),
		Version: deref(body.Version), Requirement: deref(body.Requirement), Task: deref(body.Task),
		UserID: userID, AgentID: agentID, DueOn: deref(body.DueOn), RowVersion: rowVersion,
	}, nil
}

func valueOr(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func bugChanges(items []bugChangeBody) []app.BugChange {
	out := make([]app.BugChange, 0, len(items))
	for _, item := range items {
		out = append(out, app.BugChange{Code: item.Code, RowVersion: item.RowVersion})
	}
	return out
}
