package mcp

import (
	"context"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

// UUID is a byte array in Go but a string on the wire. Infer the same
// representation for optional IDs, nested task inputs and lists of IDs.
func toolSchema[I any]() *jsonschema.Schema {
	schema, err := jsonschema.For[I](&jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[uuid.UUID](): {Type: "string", Format: "uuid"},
	}})
	if err != nil {
		panic(err)
	}
	return schema
}

// The caller and project always come from the authenticated request, never tool arguments.
func projectTool[I any](server *sdkmcp.Server, name, description string, run func(context.Context, caller, I) (any, error)) {
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: name, Description: description, InputSchema: toolSchema[I]()}, func(ctx context.Context, req *sdkmcp.CallToolRequest, in I) (*sdkmcp.CallToolResult, any, error) {
		who, err := session(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := run(ctx, who, in)
		return nil, out, done(ctx, req, who, err)
	})
}

func projectRead[T any](server *sdkmcp.Server, name, description string, read func(*app.Service, context.Context, app.Actor, string) (T, error)) {
	projectTool(server, name, description, func(ctx context.Context, w caller, _ struct{}) (any, error) {
		return read(w.svc, ctx, w.actor, w.project)
	})
}

type paging struct {
	Limit  int   `json:"limit,omitempty" jsonschema:"Page size, 1 to 200"`
	Offset int32 `json:"offset,omitempty" jsonschema:"Zero-based offset"`
}

type sortedPage struct {
	paging
	Sort  string `json:"sort,omitempty"`
	Order string `json:"order,omitempty" jsonschema:"asc or desc"`
}

type idIn struct {
	ID uuid.UUID `json:"id" jsonschema:"Object UUID in this project"`
}

type codeIn struct {
	Code string `json:"code"`
}

type activityIn struct {
	paging
	UserID     *uuid.UUID `json:"userId,omitempty"`
	AgentID    *uuid.UUID `json:"agentId,omitempty"`
	ObjectType string     `json:"objectType,omitempty"`
	ObjectID   *uuid.UUID `json:"objectId,omitempty"`
	From       string     `json:"from,omitempty"`
	To         string     `json:"to,omitempty"`
}

type commentsIn struct {
	paging
	Target string `json:"target" jsonschema:"Same target as add_comment"`
}

type decisionsIn struct {
	paging
	Search string `json:"search,omitempty"`
}

type reviewsIn struct {
	Status      string `json:"status,omitempty"`
	Requirement string `json:"requirement,omitempty"`
	Version     string `json:"version,omitempty"`
	Phase       string `json:"phase,omitempty"`
}

type dependencyListIn struct {
	sortedPage
	Search  string `json:"search,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Status  string `json:"status,omitempty"`
	OwnerID string `json:"ownerId,omitempty"`
	Open    bool   `json:"open,omitempty"`
}

type deploymentListIn struct {
	sortedPage
	EnvironmentID *uuid.UUID `json:"environmentId,omitempty"`
	Version       string     `json:"version,omitempty"`
	Purpose       string     `json:"purpose,omitempty"`
	Search        string     `json:"search,omitempty"`
}

type credentialsIn struct {
	paging
	EnvironmentID *uuid.UUID `json:"environmentId,omitempty"`
	DependencyID  *uuid.UUID `json:"dependencyId,omitempty"`
}

func registerProjectTools(s *sdkmcp.Server) {
	projectRead(s, "get_project", "Read the current project, health and role.", (*app.Service).GetProject)
	projectRead(s, "list_members", "List project members. Use userId or agentId, not the membership id, for assignment.", (*app.Service).ListMembers)
	projectRead(s, "list_versions", "List project versions, scope, status and dates.", (*app.Service).ListVersions)
	projectTool(s, "list_templates", "List available project document templates.", func(ctx context.Context, w caller, _ struct{}) (any, error) {
		return w.svc.ListTemplates(ctx, w.actor)
	})
	projectRead(s, "get_onboarding", "Check project setup progress.", (*app.Service).GetOnboarding)
	projectTool(s, "lookup_code", "Find a project object by its code.", func(ctx context.Context, w caller, in codeIn) (any, error) {
		return w.svc.Lookup(ctx, w.actor, w.project, in.Code)
	})
	projectTool(s, "list_activity", "Filter project activity by actor, object or date range. Credential audit events are human-only.", func(ctx context.Context, w caller, in activityIn) (any, error) {
		return w.svc.ListActivity(ctx, w.actor, w.project, app.ActivityFilter{UserID: in.UserID, AgentID: in.AgentID, ObjectType: in.ObjectType, ObjectID: in.ObjectID, From: in.From, To: in.To, Limit: in.Limit, Offset: int(in.Offset)})
	})
	projectTool(s, "list_comments", "Read a discussion, including older comments.", func(ctx context.Context, w caller, in commentsIn) (any, error) {
		return w.svc.ListComments(ctx, w.actor, w.project, in.Target, in.Limit, int(in.Offset))
	})
	projectTool(s, "list_decisions", "Search the project decision log.", func(ctx context.Context, w caller, in decisionsIn) (any, error) {
		return w.svc.ListDecisions(ctx, w.actor, w.project, in.Search, in.Limit, int(in.Offset))
	})
	projectTool(s, "list_blockers", "List project blockers by status.", func(ctx context.Context, w caller, in struct {
		Status string `json:"status,omitempty"`
	}) (any, error) {
		return w.svc.ListBlockers(ctx, w.actor, w.project, in.Status)
	})
	projectTool(s, "clear_blocker", "Clear a blocker by UUID and restore affected requirements to their prior status.", func(ctx context.Context, w caller, in idIn) (any, error) {
		return w.svc.ClearBlocker(ctx, w.actor, w.project, in.ID)
	})
	projectTool(s, "list_dependencies", "Search external dependencies; open excludes finished items.", func(ctx context.Context, w caller, in dependencyListIn) (any, error) {
		return w.svc.ListDependencies(ctx, w.actor, w.project, app.DependencyFilter{Search: in.Search, Kind: in.Kind, Status: in.Status, OwnerID: in.OwnerID, Open: in.Open, Sort: in.Sort, Order: in.Order, Limit: in.Limit, Offset: int(in.Offset)})
	})
	projectTool(s, "get_dependency", "Read an external dependency by UUID.", func(ctx context.Context, w caller, in idIn) (any, error) {
		return w.svc.GetDependency(ctx, w.actor, w.project, in.ID)
	})
	projectTool(s, "list_reviews", "Find reviews by phase, version, requirement or status.", func(ctx context.Context, w caller, in reviewsIn) (any, error) {
		return w.svc.ListReviews(ctx, w.actor, w.project, app.ReviewFilter{Status: in.Status, Phase: in.Phase, Version: in.Version, Requirement: in.Requirement})
	})
	projectTool(s, "get_review", "Read a review by UUID, including votes and evidence. Only people can vote.", func(ctx context.Context, w caller, in idIn) (any, error) {
		return w.svc.GetReview(ctx, w.actor, w.project, in.ID)
	})
	projectTool(s, "list_plan_changes", "Read the plan change history for a version code.", func(ctx context.Context, w caller, in codeIn) (any, error) {
		return w.svc.ListPlanChanges(ctx, w.actor, w.project, in.Code)
	})
	projectTool(s, "get_delivery", "Read the delivery checklist and release evidence for a version code.", func(ctx context.Context, w caller, in codeIn) (any, error) {
		return w.svc.Delivery(ctx, w.actor, w.project, in.Code)
	})
	projectRead(s, "list_environments", "List project environments and deployed versions. No secrets.", (*app.Service).ListEnvironments)
	projectTool(s, "list_deployments", "Filter deployment records by environment, version, purpose or text.", func(ctx context.Context, w caller, in deploymentListIn) (any, error) {
		return w.svc.ListDeployments(ctx, w.actor, w.project, app.DeploymentFilter{EnvironmentID: in.EnvironmentID, Version: in.Version, Purpose: in.Purpose, Search: in.Search, Sort: in.Sort, Order: in.Order, Limit: in.Limit, Offset: int(in.Offset)})
	})
	projectTool(s, "list_credentials", "List AI-readable test credential IDs and names without secrets. Use get_test_credential for a specific value.", func(ctx context.Context, w caller, in credentialsIn) (any, error) {
		return w.svc.ListCredentials(ctx, w.actor, w.project, app.CredentialFilter{EnvironmentID: in.EnvironmentID, DependencyID: in.DependencyID, Limit: in.Limit, Offset: int(in.Offset)})
	})
}

func orCurrent[T any](patch *T, current T) T {
	if patch != nil {
		return *patch
	}
	return current
}

func csvResult(csv string, err error) (any, error) {
	return map[string]string{"csv": csv}, err
}
