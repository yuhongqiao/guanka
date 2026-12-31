package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"guanka/internal/app"
	"guanka/internal/domain"
)

func registerMemberIntake(api huma.API, deps Deps) {
	const base = "/api/projects/{project}"
	tags := []string{"members"}
	huma.Register(api, huma.Operation{OperationID: "set-agent-grants", Method: http.MethodPatch, Path: base + "/agents/{agentId}/grants", Tags: tags}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		AgentID string `path:"agentId"`
		Body    app.GrantPatch
	}) (*body[domain.MemberGrants], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.AgentID, "path.agentId")
		if err != nil {
			return nil, fail(ctx, err)
		}
		v, err := svc.SetAgentGrants(ctx, who, in.Project, id, in.Body)
		return result(ctx, v, err)
	})
	huma.Register(api, huma.Operation{OperationID: "preview-member-import", Method: http.MethodPost, Path: base + "/members/preview", Tags: tags}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Body    struct {
			Text        string `json:"text" minLength:"1" maxLength:"131072"`
			DefaultRole string `json:"defaultRole" enum:"developer,tester,product,business,guest"`
		}
	}) (*body[app.MemberImport], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		people, err := app.ParseMemberSheet(in.Body.Text, in.Body.DefaultRole)
		if err != nil {
			return nil, fail(ctx, err)
		}
		v, err := svc.ImportMembers(ctx, who, in.Project, "onboard", people, nil)
		return result(ctx, v, err)
	})
	huma.Register(api, huma.Operation{OperationID: "commit-member-import", Method: http.MethodPost, Path: base + "/members/import", Tags: tags}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Body    struct {
			PreviewID uuid.UUID `json:"previewId"`
		}
	}) (*body[app.MemberImport], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		v, err := svc.ImportMembers(ctx, who, in.Project, "onboard", nil, &in.Body.PreviewID)
		return result(ctx, v, err)
	})
	huma.Register(api, huma.Operation{OperationID: "get-member-setup", Method: http.MethodGet, Path: base + "/members/setup", Tags: tags}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
	}) (*body[app.MemberSetup], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		v, err := svc.MemberSetup(ctx, who, in.Project)
		return result(ctx, v, err)
	})
	huma.Register(api, huma.Operation{OperationID: "decide-member-change", Method: http.MethodPost, Path: base + "/members/requests/{requestId}", Tags: tags}, func(ctx context.Context, in *struct {
		Project   string `path:"project"`
		RequestID string `path:"requestId"`
		Body      struct {
			Approve bool `json:"approve"`
		}
	}) (*body[app.MemberChange], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.RequestID, "path.requestId")
		if err != nil {
			return nil, fail(ctx, err)
		}
		v, err := svc.DecideMemberChange(ctx, who, in.Project, id, in.Body.Approve)
		return result(ctx, v, err)
	})
	type issued struct {
		CacheControl string `header:"Cache-Control"`
		Body         []app.InitialPassword
	}
	huma.Register(api, huma.Operation{OperationID: "issue-initial-passwords", Method: http.MethodPost, Path: base + "/members/initial-passwords", Tags: tags}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Body    struct {
			IDs []uuid.UUID `json:"ids" minItems:"1" maxItems:"50"`
		}
	}) (*issued, error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		v, err := svc.IssueInitialPasswords(ctx, who, in.Project, in.Body.IDs)
		if err != nil {
			return nil, fail(ctx, err)
		}
		return &issued{CacheControl: "no-store", Body: v}, nil
	})
}
