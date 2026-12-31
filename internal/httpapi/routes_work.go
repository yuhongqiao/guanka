package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"guanka/internal/app"
)

func registerWork(api huma.API, deps Deps) {
	registerVersions(api, deps)
	registerRequirements(api, deps)
	registerTasks(api, deps)
	registerReviews(api, deps)
	registerCollab(api, deps)
	registerLookup(api, deps)
	registerAgents(api, deps)
	registerMemberIntake(api, deps)
	registerDocs(api, deps)
	registerRepo(api, deps)
	registerAttachments(api, deps)
	registerBugs(api, deps)
	registerCases(api, deps)
	registerSprints(api, deps)
	registerDependencies(api, deps)
	registerEnvironments(api, deps)
	registerDelivery(api, deps)
	registerMasterDocs(api, deps)
	registerPlan(api, deps)
}

func registerVersions(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "list-versions", Method: http.MethodGet, Path: "/api/projects/{project}/versions", Tags: []string{"versions"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
		}) (*body[app.Page[app.Version]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListVersions(ctx, who, in.Project)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-version", Method: http.MethodPost, Path: "/api/projects/{project}/versions", Tags: []string{"versions"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    createVersionBody
		}) (*body[app.Version], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CreateVersion(ctx, who, in.Project, in.Body.input())
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-version", Method: http.MethodPatch, Path: "/api/projects/{project}/versions/{version}", Tags: []string{"versions"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Version string `path:"version"`
			Body    patchVersionBody
		}) (*body[app.Version], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.UpdateVersion(ctx, who, in.Project, in.Version, in.Body.input())
			return result(ctx, value, err)
		})
}

type versionFields struct {
	Code   string
	Scope  string
	Dates  map[string]string
	Status string
	Reason string
}

func (b versionFields) input() app.VersionInput {
	return app.VersionInput{Code: b.Code, Scope: b.Scope, Dates: b.Dates, Status: b.Status, Reason: b.Reason}
}

type createVersionBody struct {
	Code   string            `json:"code" doc:"Version code"`
	Scope  string            `json:"scope,omitempty" doc:"What this version covers"`
	Dates  map[string]string `json:"dates,omitempty" doc:"Planned YYYY-MM-DD for each phase. The first date on a phase is its baseline."`
	Status string            `json:"status,omitempty" doc:"Ignored on create. The version starts open."`
	Reason string            `json:"reason,omitempty" doc:"Ignored on create. The first dates do not need a reason."`
}

func (b createVersionBody) input() app.VersionInput { return versionFields(b).input() }

type patchVersionBody struct {
	Code   string            `json:"code,omitempty" doc:"Ignored. The code is in the path."`
	Scope  string            `json:"scope,omitempty" doc:"New scope. Omit to leave it unchanged."`
	Dates  map[string]string `json:"dates,omitempty" doc:"Planned dates to set. An empty string clears that phase. Omit the map to leave dates unchanged. The first date on a phase is the baseline and needs no reason. A later change, including a clear, needs reason."`
	Status string            `json:"status,omitempty" doc:"open or closed. Omit to leave it unchanged."`
	Reason string            `json:"reason,omitempty" doc:"Why a planned date changed. Required after the baseline exists. At most 500 characters."`
}

func (b patchVersionBody) input() app.VersionInput { return versionFields(b).input() }

func registerRequirements(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "handoff-requirements", Method: http.MethodPost, Path: "/api/projects/{project}/requirements/handoff", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    app.HandoffInput
		}) (*struct{}, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if err := svc.ChangeHandoffs(ctx, who, in.Project, in.Body); err != nil {
				return nil, fail(ctx, err)
			}
			return &struct{}{}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "quick-requirement-phase", Method: http.MethodPost, Path: "/api/projects/{project}/requirements/{req}/quick-phase", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Req     string `path:"req"`
			Body    app.QuickPhaseInput
		}) (*body[app.Requirement], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.QuickRequirementPhase(ctx, who, in.Project, in.Req, in.Body)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "confirm-requirement-business", Method: http.MethodPost, Path: "/api/projects/{project}/requirements/{req}/business-confirmation", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Req     string `path:"req"`
			Body    struct {
				RowVersion int `json:"rowVersion" minimum:"1" maximum:"1000000000"`
			}
		}) (*body[app.Requirement], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ConfirmRequirement(ctx, who, in.Project, in.Req, in.Body.RowVersion)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "change-requirement-lifecycle", Method: http.MethodPost, Path: "/api/projects/{project}/requirements/{req}/lifecycle", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Req     string `path:"req"`
			Body    app.RequirementLifecycleChange
		}) (*struct{}, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if err := svc.ChangeRequirementLifecycle(ctx, who, in.Project, in.Req, in.Body); err != nil {
				return nil, fail(ctx, err)
			}
			return &struct{}{}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "list-requirements", Method: http.MethodGet, Path: "/api/projects/{project}/requirements", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project       string `path:"project"`
			Version       string `query:"version"`
			Pool          bool   `query:"pool"`
			Status        string `query:"status" doc:"Current phase: not_started, in_progress, pending_review, blocked or done."`
			State         string `query:"state" doc:"open (default), closed or trash. Trash requires deletion access."`
			Overview      bool   `query:"overview" doc:"List fields, phases and bug counts only; excludes body and acceptance text."`
			Phase         string `query:"phase"`
			Priority      string `query:"priority"`
			Query         string `query:"q"`
			OwnerID       string `query:"ownerId"`
			Handoff       string `query:"handoff" enum:"pending,testing,returned,retest,verified,accepted"`
			ParticipantID string `query:"participantId"`
			ModuleID      string `query:"moduleId" doc:"Module UUID or none for unclassified."`
			Sort          string `query:"sort" doc:"code, name, priority, created or updated. Omit for planning order."`
			Order         string `query:"order" doc:"asc or desc. Defaults to desc for created, asc otherwise."`
			Limit         string `query:"limit"`
			Offset        string `query:"offset"`
		}) (*body[app.Page[app.Requirement]], error) {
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
			filter, err := requirementFilter(in.Version, in.Pool, in.Phase, in.Priority, in.Query, in.OwnerID, in.Sort, in.Order, limit, offset)
			if err != nil {
				return nil, fail(ctx, err)
			}
			filter.State, filter.Status, filter.ModuleID = in.State, in.Status, in.ModuleID
			filter.Handoff = in.Handoff
			filter.ParticipantID, err = parseOptionalID(in.ParticipantID, "query.participantId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			filter.Overview = in.Overview
			value, err := svc.ListRequirements(ctx, who, in.Project, filter)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "export-requirements", Method: http.MethodGet, Path: "/api/projects/{project}/requirements-export", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project       string `path:"project"`
			Version       string `query:"version"`
			Pool          bool   `query:"pool"`
			Status        string `query:"status" doc:"Current phase: not_started, in_progress, pending_review, blocked or done."`
			State         string `query:"state" doc:"open (default), closed or trash. Trash requires deletion access."`
			Phase         string `query:"phase"`
			Priority      string `query:"priority"`
			Query         string `query:"q"`
			OwnerID       string `query:"ownerId"`
			Handoff       string `query:"handoff" enum:"pending,testing,returned,retest,verified,accepted"`
			ParticipantID string `query:"participantId"`
			ModuleID      string `query:"moduleId" doc:"Module UUID or none for unclassified."`
			Sort          string `query:"sort" doc:"code, name, priority, created or updated. Omit for planning order."`
			Order         string `query:"order" doc:"asc or desc. Defaults to desc for created, asc otherwise."`
		}) (*body[csvFile], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			filter, err := requirementFilter(in.Version, in.Pool, in.Phase, in.Priority, in.Query, in.OwnerID, in.Sort, in.Order, 0, 0)
			if err != nil {
				return nil, fail(ctx, err)
			}
			filter.State, filter.Status, filter.ModuleID = in.State, in.Status, in.ModuleID
			filter.Handoff = in.Handoff
			filter.ParticipantID, err = parseOptionalID(in.ParticipantID, "query.participantId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			file, err := svc.ExportRequirements(ctx, who, in.Project, filter)
			if err != nil {
				return nil, fail(ctx, err)
			}
			return &body[csvFile]{Body: csvFile{Filename: in.Project + "-requirements.csv", Body: file}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "list-backlog", Method: http.MethodGet, Path: "/api/projects/{project}/backlog", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
		}) (*body[app.Page[app.Requirement]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListRequirements(ctx, who, in.Project, app.RequirementFilter{Pool: true})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-requirement", Method: http.MethodPost, Path: "/api/projects/{project}/requirements", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    createRequirementBody
		}) (*body[app.Requirement], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			input, err := in.Body.input()
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.RegisterRequirement(ctx, who, in.Project, input)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "get-requirement", Method: http.MethodGet, Path: "/api/projects/{project}/requirements/{req}", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Req     string `path:"req"`
		}) (*body[app.Requirement], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.GetRequirement(ctx, who, in.Project, in.Req)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-requirement", Method: http.MethodPatch, Path: "/api/projects/{project}/requirements/{req}", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Req     string `path:"req"`
			Body    patchRequirementBody
		}) (*body[app.Requirement], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			input, err := in.Body.input()
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.UpdateRequirement(ctx, who, in.Project, in.Req, input)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "move-requirement", Method: http.MethodPost, Path: "/api/projects/{project}/requirements/{req}/move", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Req     string `path:"req"`
			Body    moveBody
		}) (*body[app.Requirement], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			page, err := svc.MoveRequirements(ctx, who, in.Project, []string{in.Req}, in.Body.Version, in.Body.Reason)
			if err != nil {
				return nil, fail(ctx, err)
			}
			return &body[app.Requirement]{Body: page.Items[0]}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "batch-move-requirements", Method: http.MethodPost, Path: "/api/projects/{project}/requirements/batch-move", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    moveBody
		}) (*body[app.Page[app.Requirement]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.MoveRequirements(ctx, who, in.Project, in.Body.Codes, in.Body.Version, in.Body.Reason)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "start-next-phases", Method: http.MethodPost, Path: "/api/projects/{project}/requirements/start-next", Tags: []string{"requirements"}, Description: "Start each requirement's current phase when it has not started. Requirements that cannot start are listed. The others still start."},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    startNextBody
		}) (*body[app.StartNextResult], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.StartNextPhases(ctx, who, in.Project, in.Body.Codes)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "rank-requirement", Method: http.MethodPost, Path: "/api/projects/{project}/requirements/{req}/rank", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Req     string `path:"req"`
			Body    struct {
				Index int `json:"index"`
			}
		}) (*body[app.Requirement], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.RankRequirement(ctx, who, in.Project, in.Req, in.Body.Index)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "start-phase", Method: http.MethodPost, Path: "/api/projects/{project}/requirements/{req}/phases/{phase}/start", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Req     string `path:"req"`
			Phase   string `path:"phase"`
			Body    phaseChangeBody
		}) (*body[app.Requirement], error) {
			return changePhase(ctx, deps, in.Project, in.Req, in.Phase, in.Body, true)
		})
	huma.Register(api, huma.Operation{OperationID: "skip-phase", Method: http.MethodPost, Path: "/api/projects/{project}/requirements/{req}/phases/{phase}/skip", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Req     string `path:"req"`
			Phase   string `path:"phase"`
			Body    phaseChangeBody
		}) (*body[app.Requirement], error) {
			return changePhase(ctx, deps, in.Project, in.Req, in.Phase, in.Body, false)
		})
	huma.Register(api, huma.Operation{OperationID: "get-board", Method: http.MethodGet, Path: "/api/projects/{project}/board", Tags: []string{"requirements"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Version string `query:"version"`
			Stuck   string `query:"stuck"`
		}) (*body[app.Board], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.Board(ctx, who, in.Project, in.Version, truthy(in.Stuck))
			return result(ctx, value, err)
		})
}

type requirementFields struct {
	Team           app.TeamInput
	ModuleID       *string
	DueOn          *string
	Version        string
	Pool           bool
	Name           string
	Priority       string
	DocPath        string
	OwnerID        string
	Body           *string
	Acceptance     *string
	StoryPoints    *float64
	ClearPoints    bool
	Source         *string
	RaisedBy       *string
	ConfirmedBy    *string
	ConfirmVia     *string
	ConfirmedAt    *string
	ClearConfirmed bool
	Related        *string
	Relation       *string
	Join           string
	Reason         string
	AffectedDocs   *[]string
}

type createRequirementBody struct {
	Team           app.TeamInput `json:"team,omitempty"`
	ModuleID       *string       `json:"moduleId,omitempty" doc:"Project module UUID, empty clears it."`
	DueOn          *string       `json:"dueOn,omitempty" doc:"Expected completion YYYY-MM-DD, empty clears it."`
	Version        string        `json:"version,omitempty" doc:"Version code. Omit to use the default open version. Ignored when pool is true."`
	Pool           bool          `json:"pool,omitempty" doc:"Put the requirement in the backlog instead of a version."`
	Name           string        `json:"name" doc:"Short name"`
	Priority       string        `json:"priority,omitempty" doc:"low, medium or high. Defaults to medium."`
	DocPath        string        `json:"docPath,omitempty" doc:"http(s) URL or a relative path. Omit to use a suggested path."`
	OwnerID        string        `json:"ownerId,omitempty" doc:"Owner user id. Omit for none."`
	Body           *string       `json:"body,omitempty"`
	Acceptance     *string       `json:"acceptance,omitempty"`
	StoryPoints    *float64      `json:"storyPoints,omitempty"`
	ClearPoints    bool          `json:"clearPoints,omitempty"`
	Source         *string       `json:"source,omitempty"`
	RaisedBy       *string       `json:"raisedBy,omitempty"`
	ConfirmedBy    *string       `json:"confirmedBy,omitempty"`
	ConfirmVia     *string       `json:"confirmVia,omitempty"`
	ConfirmedAt    *string       `json:"confirmedAt,omitempty"`
	ClearConfirmed bool          `json:"clearConfirmed,omitempty"`
	Related        *string       `json:"related,omitempty" doc:"Code of the original requirement. Send it with relation to link a supplement or a change in this same call."`
	Relation       *string       `json:"relation,omitempty" doc:"supplement or change. Required together with related."`
	Join           string        `json:"join,omitempty" doc:"change or new. Required when the target version has passed the requirement gate. change joins this version and needs a reason. new puts the requirement in the backlog, or name a version that has not passed the gate. An agent is placed in the backlog instead, and the response says a project manager decides."`
	Reason         string        `json:"reason,omitempty" doc:"Required when join is change."`
	AffectedDocs   *[]string     `json:"affectedDocs,omitempty" doc:"Master documents a supplement or a change affects: requirements, prototype, design, test_plan, or none."`
}

func (b createRequirementBody) input() (app.RequirementInput, error) {
	return requirementFields(b).input()
}

type patchRequirementBody struct {
	RowVersion     *int      `json:"rowVersion,omitempty" minimum:"1" maximum:"1000000000" doc:"Reject stale edits if supplied."`
	ModuleID       *string   `json:"moduleId,omitempty" doc:"Project module UUID, empty clears it."`
	DueOn          *string   `json:"dueOn,omitempty" doc:"Expected completion YYYY-MM-DD, empty clears it."`
	Version        string    `json:"version,omitempty" doc:"Ignored. Move the requirement to change its version."`
	Pool           bool      `json:"pool,omitempty" doc:"Ignored."`
	Name           string    `json:"name,omitempty" doc:"New name. Omit to leave it unchanged."`
	Priority       string    `json:"priority,omitempty" doc:"low, medium or high. Omit to leave it unchanged."`
	DocPath        *string   `json:"docPath,omitempty" doc:"New document path. An empty string restores the suggested path. Omit to leave it unchanged."`
	OwnerID        *string   `json:"ownerId,omitempty" doc:"New owner user id. An empty string clears the owner. Omit to leave it unchanged."`
	Body           *string   `json:"body,omitempty"`
	Acceptance     *string   `json:"acceptance,omitempty"`
	StoryPoints    *float64  `json:"storyPoints,omitempty"`
	ClearPoints    bool      `json:"clearPoints,omitempty"`
	Source         *string   `json:"source,omitempty"`
	RaisedBy       *string   `json:"raisedBy,omitempty"`
	ConfirmedBy    *string   `json:"confirmedBy,omitempty"`
	ConfirmVia     *string   `json:"confirmVia,omitempty"`
	ConfirmedAt    *string   `json:"confirmedAt,omitempty"`
	ClearConfirmed bool      `json:"clearConfirmed,omitempty"`
	Related        *string   `json:"related,omitempty"`
	Relation       *string   `json:"relation,omitempty"`
	AffectedDocs   *[]string `json:"affectedDocs,omitempty" doc:"Master documents a supplement or a change affects: requirements, prototype, design, test_plan, or none. Required when the relation is supplement or change. Omit to leave the declaration unchanged."`
}

func (b patchRequirementBody) input() (app.RequirementInput, error) {
	fields := requirementFields{ModuleID: b.ModuleID, DueOn: b.DueOn,
		Version: b.Version, Pool: b.Pool, Name: b.Name, Priority: b.Priority,
		Body: b.Body, Acceptance: b.Acceptance, StoryPoints: b.StoryPoints, ClearPoints: b.ClearPoints,
		Source: b.Source, RaisedBy: b.RaisedBy, ConfirmedBy: b.ConfirmedBy, ConfirmVia: b.ConfirmVia,
		ConfirmedAt: b.ConfirmedAt, ClearConfirmed: b.ClearConfirmed, Related: b.Related, Relation: b.Relation,
	}
	out, err := fields.input()
	if err != nil {
		return app.RequirementInput{}, err
	}
	out.RowVersion = b.RowVersion
	if b.DocPath != nil {
		out.DocPath = strings.TrimSpace(*b.DocPath)
		out.DocPathSet = true
	}
	if b.OwnerID != nil {
		text := strings.TrimSpace(*b.OwnerID)
		if text == "" {
			out.ClearOwner = true
		} else {
			owner, err := parseOptionalID(text, "body.ownerId")
			if err != nil {
				return app.RequirementInput{}, err
			}
			out.OwnerID = owner
		}
	}
	if b.AffectedDocs != nil {
		out.AffectedDocs = *b.AffectedDocs
		if out.AffectedDocs == nil {
			out.AffectedDocs = []string{}
		}
		out.AffectedDocsSet = true
	}
	return out, nil
}

func (b requirementFields) input() (app.RequirementInput, error) {
	owner, err := parseOptionalID(b.OwnerID, "body.ownerId")
	if err != nil {
		return app.RequirementInput{}, err
	}
	confirmedAt, clearConfirmed, err := parseOptionalTime(b.ConfirmedAt, "body.confirmedAt")
	if err != nil {
		return app.RequirementInput{}, err
	}
	if b.ClearConfirmed {
		clearConfirmed = true
		confirmedAt = nil
	}
	out := app.RequirementInput{Team: b.Team, ModuleID: b.ModuleID, DueOn: b.DueOn,
		Version: b.Version, Pool: b.Pool, Name: b.Name, Priority: b.Priority, DocPath: b.DocPath, OwnerID: owner,
		Body: b.Body, Acceptance: b.Acceptance, StoryPoints: b.StoryPoints, ClearPoints: b.ClearPoints,
		Source: b.Source, RaisedBy: b.RaisedBy, ConfirmedBy: b.ConfirmedBy, ConfirmVia: b.ConfirmVia,
		ConfirmedAt: confirmedAt, ClearConfirmed: clearConfirmed, Related: b.Related, Relation: b.Relation,
		Join: b.Join, Reason: b.Reason,
	}
	if b.AffectedDocs != nil {
		out.AffectedDocs = *b.AffectedDocs
		if out.AffectedDocs == nil {
			out.AffectedDocs = []string{}
		}
		out.AffectedDocsSet = true
	}
	return out, nil
}

type moveBody struct {
	Version string   `json:"version,omitempty" doc:"Target version. Omit or leave empty to move back to the backlog."`
	Codes   []string `json:"codes,omitempty" doc:"Requirement codes. Required for a batch move."`
	Reason  string   `json:"reason,omitempty" doc:"Required when the move enters or leaves a version that has passed the requirement gate. Only a project manager can make that move."`
}

type startNextBody struct {
	Codes []string `json:"codes" doc:"Requirement codes."`
}

type csvFile struct {
	Filename string `json:"filename"`
	Body     string `json:"body"`
}

func requirementFilter(version string, pool bool, phase, priority, query, ownerID, sort, order string, limit, offset int) (app.RequirementFilter, error) {
	owner, err := parseOptionalID(ownerID, "query.ownerId")
	if err != nil {
		return app.RequirementFilter{}, err
	}
	return app.RequirementFilter{
		Version: version, Pool: pool, Phase: phase, Priority: priority, Query: query, OwnerID: owner,
		Sort: sort, Order: order, Limit: limit, Offset: offset,
	}, nil
}

func parsePlanTime(value *string, location string) (*time.Time, bool, error) {
	if value == nil {
		return nil, false, nil
	}
	text := strings.TrimSpace(*value)
	if text == "" {
		return nil, true, nil
	}
	parsed, err := time.Parse("2006-01-02", text)
	if err != nil {
		return nil, false, &app.ValidationError{Fields: []app.FieldError{{
			Location: location, Message: fmt.Sprintf("got %s; use YYYY-MM-DD", text),
		}}}
	}
	return &parsed, false, nil
}

func parseOptionalTime(value *string, location string) (*time.Time, bool, error) {
	if value == nil {
		return nil, false, nil
	}
	text := strings.TrimSpace(*value)
	if text == "" {
		return nil, true, nil
	}
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		parsed, err = time.Parse("2006-01-02", text)
	}
	if err != nil {
		return nil, false, &app.ValidationError{Fields: []app.FieldError{{Location: location, Message: "use a date or an RFC3339 time"}}}
	}
	return &parsed, false, nil
}

type phaseChangeBody struct {
	RowVersion *int   `json:"rowVersion,omitempty" doc:"Required when skipping a phase. Optional when starting one."`
	Force      bool   `json:"force,omitempty" doc:"Open the phase even if the previous one has not passed. Defaults to false."`
	Reason     string `json:"reason,omitempty" doc:"Why the phase is being forced open or skipped."`
}

func changePhase(ctx context.Context, deps Deps, project, req, phase string, body phaseChangeBody, start bool) (*body[app.Requirement], error) {
	who, svc, err := actorService(ctx, deps)
	if err != nil {
		return nil, err
	}
	change := app.PhaseChange{RowVersion: body.RowVersion, Force: body.Force, Reason: body.Reason}
	if start {
		value, err := svc.StartPhase(ctx, who, project, req, phase, change)
		return result(ctx, value, err)
	}
	value, err := svc.SkipPhase(ctx, who, project, req, phase, change)
	return result(ctx, value, err)
}

func registerTasks(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "list-tasks", Method: http.MethodGet, Path: "/api/projects/{project}/tasks", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project     string `path:"project"`
			Requirement string `query:"requirement"`
			Version     string `query:"version" doc:"Version code. all means every version and is not a version code."`
			Phase       string `query:"phase"`
			Assignee    string `query:"assignee"`
			Status      string `query:"status"`
			Priority    string `query:"priority"`
			Overdue     string `query:"overdue"`
			Sprint      string `query:"sprint"`
			Query       string `query:"q"`
			Sort        string `query:"sort"`
			Order       string `query:"order"`
			Limit       string `query:"limit"`
			Offset      string `query:"offset"`
		}) (*body[app.Page[app.Task]], error) {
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
			value, err := svc.ListTasks(ctx, who, in.Project, app.TaskFilter{
				Requirement: in.Requirement, Version: in.Version, Phase: in.Phase,
				Assignee: in.Assignee, Status: in.Status, Priority: in.Priority, Overdue: truthy(in.Overdue),
				Sprint: in.Sprint, Query: in.Query, Sort: in.Sort, Order: in.Order, Limit: limit, Offset: offset,
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-requirement-task", Method: http.MethodPost, Path: "/api/projects/{project}/requirements/{req}/tasks", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Req     string `path:"req"`
			Body    taskBody
		}) (*body[app.Task], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			input, err := in.Body.input()
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.CreateRequirementTask(ctx, who, in.Project, in.Req, input)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-version-task", Method: http.MethodPost, Path: "/api/projects/{project}/versions/{version}/tasks", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Version string `path:"version"`
			Body    taskBody
		}) (*body[app.Task], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			input, err := in.Body.input()
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.CreateVersionTask(ctx, who, in.Project, in.Version, input)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "claim-task", Method: http.MethodPost, Path: "/api/projects/{project}/tasks/{taskId}/claim", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			TaskID  string `path:"taskId"`
		}) (*body[app.Task], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ClaimTask(ctx, who, in.Project, in.TaskID)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "release-task", Method: http.MethodPost, Path: "/api/projects/{project}/tasks/{taskId}/release", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			TaskID  string `path:"taskId"`
		}) (*body[app.Task], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ReleaseTask(ctx, who, in.Project, in.TaskID)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "complete-task", Method: http.MethodPost, Path: "/api/projects/{project}/tasks/{taskId}/complete", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			TaskID  string `path:"taskId"`
			Body    struct {
				Evidence string `json:"evidence" doc:"测试命令和结果、提交号"`
			}
		}) (*body[app.Task], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CompleteTask(ctx, who, in.Project, in.TaskID, in.Body.Evidence)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "cancel-task", Method: http.MethodPost, Path: "/api/projects/{project}/tasks/{taskId}/cancel", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			TaskID  string `path:"taskId"`
			Body    struct {
				RowVersion int    `json:"rowVersion"`
				Reason     string `json:"reason"`
			}
		}) (*body[app.Task], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CancelTask(ctx, who, in.Project, in.TaskID, in.Body.RowVersion, in.Body.Reason)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "get-task", Method: http.MethodGet, Path: "/api/projects/{project}/tasks/{taskId}", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			TaskID  string `path:"taskId"`
		}) (*body[app.Task], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.GetTask(ctx, who, in.Project, in.TaskID)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-task", Method: http.MethodPatch, Path: "/api/projects/{project}/tasks/{taskId}", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			TaskID  string `path:"taskId"`
			Body    taskPatchBody
		}) (*body[app.Task], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			input, err := in.Body.input()
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.UpdateTask(ctx, who, in.Project, in.TaskID, input)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "assign-task", Method: http.MethodPost, Path: "/api/projects/{project}/tasks/{taskId}/assign", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			TaskID  string `path:"taskId"`
			Body    struct {
				UserID  string `json:"userId,omitempty" doc:"Person to assign. Omit to assign an AI instead."`
				AgentID string `json:"agentId,omitempty" doc:"AI to assign. Omit to assign a person instead."`
			}
		}) (*body[app.Task], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			userID, err := parseOptionalID(in.Body.UserID, "body.userId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			agentID, err := parseOptionalID(in.Body.AgentID, "body.agentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.AssignTask(ctx, who, in.Project, in.TaskID, userID, agentID)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "list-efforts", Method: http.MethodGet, Path: "/api/projects/{project}/tasks/{taskId}/efforts", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			TaskID  string `path:"taskId"`
		}) (*body[[]app.Effort], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListEfforts(ctx, who, in.Project, in.TaskID)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "log-effort", Method: http.MethodPost, Path: "/api/projects/{project}/tasks/{taskId}/efforts", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			TaskID  string `path:"taskId"`
			Body    struct {
				Hours          float64  `json:"hours"`
				SpentOn        string   `json:"spentOn,omitempty" doc:"YYYY-MM-DD. Omit to use today."`
				RemainingHours *float64 `json:"remainingHours,omitempty"`
				Note           string   `json:"note,omitempty"`
			}
		}) (*body[app.Task], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.LogEffort(ctx, who, in.Project, in.TaskID, app.EffortInput{
				Hours: in.Body.Hours, SpentOn: in.Body.SpentOn, Remaining: in.Body.RemainingHours, Note: in.Body.Note,
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "export-tasks", Method: http.MethodGet, Path: "/api/projects/{project}/tasks-export", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project     string `path:"project"`
			Requirement string `query:"requirement"`
			Version     string `query:"version" doc:"Version code. all means every version and is not a version code."`
			Phase       string `query:"phase"`
			Assignee    string `query:"assignee"`
			Status      string `query:"status"`
			Priority    string `query:"priority"`
			Overdue     string `query:"overdue"`
			Sprint      string `query:"sprint"`
			Query       string `query:"q"`
			Sort        string `query:"sort"`
			Order       string `query:"order"`
		}) (*body[csvFile], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			file, err := svc.ExportTasks(ctx, who, in.Project, app.TaskFilter{
				Requirement: in.Requirement, Version: in.Version, Phase: in.Phase,
				Assignee: in.Assignee, Status: in.Status, Priority: in.Priority, Overdue: truthy(in.Overdue),
				Sprint: in.Sprint, Query: in.Query, Sort: in.Sort, Order: in.Order,
			})
			if err != nil {
				return nil, fail(ctx, err)
			}
			return &body[csvFile]{Body: csvFile{Filename: in.Project + "-tasks.csv", Body: file}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "preview-task-import", Method: http.MethodPost, Path: "/api/projects/{project}/task-imports", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    taskImportBody
		}) (*body[app.TaskImport], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.PreviewTaskImport(ctx, who, in.Project, in.Body.Version, in.Body.Text)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "commit-task-import", Method: http.MethodPost, Path: "/api/projects/{project}/task-imports/commit", Tags: []string{"tasks"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    taskImportBody
		}) (*body[app.TaskImport], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CommitTaskImport(ctx, who, in.Project, in.Body.Version, in.Body.Text)
			return result(ctx, value, err)
		})
}

type taskBody struct {
	Phase           string    `json:"phase"`
	Name            string    `json:"name"`
	DoneWhen        string    `json:"doneWhen,omitempty" doc:"How to tell the task is done. Omit if it is not known yet."`
	Priority        *int      `json:"priority,omitempty"`
	DueOn           *string   `json:"dueOn,omitempty"`
	EstimateHours   *float64  `json:"estimateHours,omitempty"`
	AssigneeUserID  *string   `json:"assigneeUserId,omitempty"`
	AssigneeAgentID *string   `json:"assigneeAgentId,omitempty"`
	Line            string    `json:"line,omitempty" doc:"Line name. A missing line is created."`
	After           string    `json:"after,omitempty" doc:"Place the task after this WBS code, task ref, or uuid."`
	First           bool      `json:"first,omitempty" doc:"Place the task first on its line."`
	StartsOn        *string   `json:"startsOn,omitempty" doc:"YYYY-MM-DD. A start requires a due date."`
	WBS             string    `json:"wbs,omitempty" doc:"Label used by predecessors in the same batch. The stored number is computed."`
	Predecessors    *[]string `json:"predecessors,omitempty" doc:"Each item is a WBS code or task ref, optionally followed by FS or SS."`
}

func (b taskBody) input() (app.TaskInput, error) {
	in := app.TaskInput{
		Phase: b.Phase, Name: b.Name, DoneWhen: b.DoneWhen, Priority: b.Priority, Estimate: b.EstimateHours,
	}
	if b.DueOn != nil {
		due, clear, err := parsePlanTime(b.DueOn, "body.dueOn")
		if err != nil {
			return in, err
		}
		if !clear {
			in.DueOn = due
		}
	}
	if b.AssigneeUserID != nil {
		id, err := parseOptionalID(*b.AssigneeUserID, "body.assigneeUserId")
		if err != nil {
			return in, err
		}
		in.AssigneeUser = id
	}
	if b.AssigneeAgentID != nil {
		id, err := parseOptionalID(*b.AssigneeAgentID, "body.assigneeAgentId")
		if err != nil {
			return in, err
		}
		in.AssigneeAgent = id
	}
	in.Line = strings.TrimSpace(b.Line)
	in.After = strings.TrimSpace(b.After)
	in.First = b.First
	in.WBS = strings.TrimSpace(b.WBS)
	start, clear, err := parsePlanTime(b.StartsOn, "body.startsOn")
	if err != nil {
		return in, err
	}
	if !clear {
		in.StartsOn = start
	}
	if b.Predecessors != nil {
		copied := append([]string(nil), (*b.Predecessors)...)
		in.Predecessors = &copied
	}
	return in, nil
}

type taskPatchBody struct {
	Priority      *int      `json:"priority,omitempty"`
	DueOn         *string   `json:"dueOn,omitempty"`
	ClearDue      *bool     `json:"clearDue,omitempty"`
	EstimateHours *float64  `json:"estimateHours,omitempty"`
	ClearEstimate *bool     `json:"clearEstimate,omitempty"`
	Line          *string   `json:"line,omitempty" doc:"Line name. A missing line is created. Empty removes the line when clearLine is also set."`
	ClearLine     *bool     `json:"clearLine,omitempty" doc:"Remove the task from its line."`
	After         *string   `json:"after,omitempty" doc:"Place the task after this WBS code, task ref, or uuid."`
	First         *bool     `json:"first,omitempty" doc:"Place the task first on its line."`
	StartsOn      *string   `json:"startsOn,omitempty" doc:"YYYY-MM-DD. A start requires a due date. Empty clears it."`
	ClearStart    *bool     `json:"clearStart,omitempty"`
	Predecessors  *[]string `json:"predecessors,omitempty" doc:"Replaces predecessors. An empty list clears them. Each item is a WBS code or task ref, optionally followed by FS or SS."`
}

func (b taskPatchBody) input() (app.TaskInput, error) {
	in := app.TaskInput{Priority: b.Priority, Estimate: b.EstimateHours}
	if b.ClearEstimate != nil {
		in.ClearEstimate = *b.ClearEstimate
	}
	if b.ClearDue != nil {
		in.ClearDue = *b.ClearDue
	}
	due, clear, err := parsePlanTime(b.DueOn, "body.dueOn")
	if err != nil {
		return in, err
	}
	if clear {
		in.ClearDue = true
	} else {
		in.DueOn = due
	}
	if b.Line != nil {
		in.Line = strings.TrimSpace(*b.Line)
	}
	if b.ClearLine != nil {
		in.ClearLine = *b.ClearLine
	}
	if b.After != nil {
		in.After = strings.TrimSpace(*b.After)
	}
	if b.First != nil {
		in.First = *b.First
	}
	start, clearStart, err := parsePlanTime(b.StartsOn, "body.startsOn")
	if err != nil {
		return in, err
	}
	if clearStart {
		in.ClearStart = true
	} else {
		in.StartsOn = start
	}
	if b.ClearStart != nil && *b.ClearStart {
		in.ClearStart = true
	}
	if b.Predecessors != nil {
		copied := append([]string(nil), (*b.Predecessors)...)
		in.Predecessors = &copied
	}
	return in, nil
}

type taskImportBody struct {
	Version string `json:"version"`
	Text    string `json:"text"`
}

func registerReviews(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "list-test-gaps", Method: http.MethodGet, Path: "/api/projects/{project}/test-gaps", Tags: []string{"reviews"}},
		func(ctx context.Context, in *struct {
			Project     string `path:"project"`
			Version     string `query:"version" doc:"Version code. Omit to use the default open version."`
			Requirement string `query:"requirement" doc:"Comma-separated requirement codes."`
		}) (*body[app.TestGapList], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListTestGaps(ctx, who, in.Project, in.Version, splitCodes(in.Requirement))
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "list-reviews", Method: http.MethodGet, Path: "/api/projects/{project}/reviews", Tags: []string{"reviews"}},
		func(ctx context.Context, in *struct {
			Project     string `path:"project"`
			Status      string `query:"status"`
			Requirement string `query:"requirement"`
			Version     string `query:"version"`
			Phase       string `query:"phase"`
			Mine        string `query:"mine"`
		}) (*body[app.Page[app.Review]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListReviews(ctx, who, in.Project, app.ReviewFilter{
				Status: in.Status, Requirement: in.Requirement, Version: in.Version, Phase: in.Phase, Mine: truthy(in.Mine),
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "request-review", Method: http.MethodPost, Path: "/api/projects/{project}/reviews", Tags: []string{"reviews"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Version   string `json:"version,omitempty" doc:"Version code. Omit to use the default open version."`
				Phase     string `json:"phase"`
				SelfCheck string `json:"selfCheck,omitempty" doc:"What the applicant checked before asking for review."`
				Items     []struct {
					Requirement string   `json:"requirement"`
					Links       []string `json:"links,omitempty" doc:"Artifact links for this requirement. Omit for none."`
				} `json:"items"`
			}
		}) (*body[app.Review], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			items := make([]app.ReviewRequestItem, 0, len(in.Body.Items))
			for _, item := range in.Body.Items {
				items = append(items, app.ReviewRequestItem{Requirement: item.Requirement, Links: item.Links})
			}
			value, err := svc.RequestReview(ctx, who, in.Project, app.ReviewRequest{
				Version: in.Body.Version, Phase: in.Body.Phase, SelfCheck: in.Body.SelfCheck, Items: items,
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "get-review", Method: http.MethodGet, Path: "/api/projects/{project}/reviews/{reviewId}", Tags: []string{"reviews"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			ReviewID string `path:"reviewId"`
		}) (*body[app.Review], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.ReviewID, "path.reviewId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.GetReview(ctx, who, in.Project, id)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "vote-review", Method: http.MethodPost, Path: "/api/projects/{project}/reviews/{reviewId}/votes", Tags: []string{"reviews"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			ReviewID string `path:"reviewId"`
			Body     struct {
				Conclusion string      `json:"conclusion" doc:"pass, conditional or reject"`
				Comment    string      `json:"comment,omitempty"`
				Issues     string      `json:"issues,omitempty" doc:"Required with deadline when the conclusion is conditional."`
				Deadline   string      `json:"deadline,omitempty" doc:"YYYY-MM-DD. Required when the conclusion is conditional."`
				Checks     []app.Check `json:"checks,omitempty" doc:"One judgment for each gate criterion. Omit when there are none."`
			}
		}) (*body[app.Review], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.ReviewID, "path.reviewId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			request, _ := ctx.Value(httpRequestKey{}).(*http.Request)
			value, err := svc.Vote(ctx, who, in.Project, id, app.VoteInput{
				Conclusion: in.Body.Conclusion, Comment: in.Body.Comment, Issues: in.Body.Issues,
				Deadline: in.Body.Deadline, Checks: in.Body.Checks, IP: deps.ClientIP(request),
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "withdraw-review", Method: http.MethodPost, Path: "/api/projects/{project}/reviews/{reviewId}/withdraw", Tags: []string{"reviews"}},
		func(ctx context.Context, in *struct {
			Project  string `path:"project"`
			ReviewID string `path:"reviewId"`
		}) (*body[app.Review], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.ReviewID, "path.reviewId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.WithdrawReview(ctx, who, in.Project, id)
			return result(ctx, value, err)
		})
}

func registerCollab(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "list-blockers", Method: http.MethodGet, Path: "/api/projects/{project}/blockers", Tags: []string{"collab"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Status  string `query:"status"`
		}) (*body[app.Page[app.Blocker]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListBlockers(ctx, who, in.Project, in.Status)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "report-blocker", Method: http.MethodPost, Path: "/api/projects/{project}/blockers", Tags: []string{"collab"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Summary      string   `json:"summary"`
				WaitingOn    string   `json:"waitingOn,omitempty" doc:"Who or what the work is waiting on."`
				Requirements []string `json:"requirements"`
				DependencyID *string  `json:"dependencyId,omitempty" doc:"Optional external dependency this blocker is waiting on."`
			}
		}) (*body[app.Blocker], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			var dependencyID *uuid.UUID
			if in.Body.DependencyID != nil && strings.TrimSpace(*in.Body.DependencyID) != "" {
				id, err := parseID(*in.Body.DependencyID, "body.dependencyId")
				if err != nil {
					return nil, fail(ctx, err)
				}
				dependencyID = &id
			}
			value, err := svc.ReportBlocker(ctx, who, in.Project, app.BlockerInput{
				Summary: in.Body.Summary, WaitingOn: in.Body.WaitingOn, Requirements: in.Body.Requirements,
				DependencyID: dependencyID,
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "clear-blocker", Method: http.MethodPost, Path: "/api/projects/{project}/blockers/{blockerId}/clear", Tags: []string{"collab"}},
		func(ctx context.Context, in *struct {
			Project   string `path:"project"`
			BlockerID string `path:"blockerId"`
		}) (*body[app.Blocker], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.BlockerID, "path.blockerId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ClearBlocker(ctx, who, in.Project, id)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "list-decisions", Method: http.MethodGet, Path: "/api/projects/{project}/decisions", Tags: []string{"collab"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Query   string `query:"q"`
			Limit   string `query:"limit"`
			Offset  string `query:"offset"`
		}) (*body[app.Page[app.Decision]], error) {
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
			value, err := svc.ListDecisions(ctx, who, in.Project, in.Query, limit, offset)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "add-decision", Method: http.MethodPost, Path: "/api/projects/{project}/decisions", Tags: []string{"collab"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Summary string `json:"summary"`
				Reason  string `json:"reason"`
				Impact  string `json:"impact,omitempty"`
			}
		}) (*body[app.Decision], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.AddDecision(ctx, who, in.Project, app.DecisionInput{Summary: in.Body.Summary, Reason: in.Body.Reason, Impact: in.Body.Impact})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "list-comments", Method: http.MethodGet, Path: "/api/projects/{project}/comments", Tags: []string{"collab"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Target  string `query:"target"`
			Limit   string `query:"limit"`
			Offset  string `query:"offset"`
		}) (*body[app.Page[app.Comment]], error) {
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
			value, err := svc.ListComments(ctx, who, in.Project, in.Target, limit, offset)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "add-comment", Method: http.MethodPost, Path: "/api/projects/{project}/comments", Tags: []string{"collab"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Target string `json:"target"`
				Body   string `json:"body"`
			}
		}) (*body[app.Comment], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.AddComment(ctx, who, in.Project, app.CommentInput{Target: in.Body.Target, Body: in.Body.Body})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "list-activity", Method: http.MethodGet, Path: "/api/projects/{project}/activity", Tags: []string{"collab"}},
		func(ctx context.Context, in *struct {
			Project    string `path:"project"`
			UserID     string `query:"userId"`
			AgentID    string `query:"agentId"`
			ObjectType string `query:"objectType"`
			ObjectID   string `query:"objectId"`
			From       string `query:"from" doc:"YYYY-MM-DD, inclusive, in the service time zone."`
			To         string `query:"to" doc:"YYYY-MM-DD, inclusive, in the service time zone."`
			Limit      string `query:"limit"`
			Offset     string `query:"offset"`
		}) (*body[app.Page[app.Activity]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			userID, err := parseOptionalID(in.UserID, "query.userId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			agentID, err := parseOptionalID(in.AgentID, "query.agentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			objectID, err := parseOptionalID(in.ObjectID, "query.objectId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			limit, err := queryInt(in.Limit, "query.limit")
			if err != nil {
				return nil, fail(ctx, err)
			}
			offset, err := queryInt(in.Offset, "query.offset")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ListActivity(ctx, who, in.Project, app.ActivityFilter{
				UserID: userID, AgentID: agentID, ObjectType: in.ObjectType, ObjectID: objectID,
				From: in.From, To: in.To, Limit: limit, Offset: offset,
			})
			if err == nil {
				for i := range value.Items {
					ref := actorRef(value.Items[i].ActorKind, "", value.Items[i].ActorName, value.Items[i].OwnerName)
					value.Items[i].ActorName = ref.Name
				}
			}
			return result(ctx, value, err)
		})
}

func registerAgents(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "list-agents", Method: http.MethodGet, Path: "/api/projects/{project}/agents", Tags: []string{"agents"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
		}) (*body[app.Page[app.AIAgent]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListAgents(ctx, who, in.Project)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-agent", Method: http.MethodPost, Path: "/api/projects/{project}/agents", Tags: []string{"agents"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Name    string `json:"name"`
				Kind    string `json:"kind,omitempty" doc:"claude, codex or other. Defaults to claude."`
				Role    string `json:"role,omitempty" doc:"Project role. Defaults to developer."`
				OwnerID string `json:"ownerId,omitempty" doc:"Person responsible for this AI. Omit to use the caller."`
			}
		}) (*body[app.CreatedAgent], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			owner, err := parseOptionalID(in.Body.OwnerID, "body.ownerId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.CreateAgent(ctx, who, in.Project, app.AgentInput{
				Name: in.Body.Name, Kind: in.Body.Kind, Role: in.Body.Role, OwnerID: owner,
			}, deps.publicURL())
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "revoke-agent", Method: http.MethodPost, Path: "/api/projects/{project}/agents/{agentId}/revoke", Tags: []string{"agents"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			AgentID string `path:"agentId"`
		}) (*struct {
			Status int `json:"-"`
		}, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.AgentID, "path.agentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			if err := svc.RevokeAgent(ctx, who, in.Project, id); err != nil {
				return nil, fail(ctx, err)
			}
			return &struct {
				Status int `json:"-"`
			}{Status: http.StatusNoContent}, nil
		})
}
