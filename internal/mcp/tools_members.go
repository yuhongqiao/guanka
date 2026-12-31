package mcp

import (
	"context"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

type confirmImport struct {
	PreviewID uuid.UUID `json:"previewId"`
	Confirm   bool      `json:"confirm" jsonschema:"Only true after the user has reviewed the exact preview"`
}

func registerMemberTools(s *sdkmcp.Server) {
	projectTool(s, "lookup_users", "With delegated user creation or addition, check 1–50 exact usernames or emails. No directory search.", func(ctx context.Context, w caller, in struct {
		Emails    []string `json:"emails,omitempty"`
		Usernames []string `json:"usernames,omitempty"`
	}) (any, error) {
		return w.svc.LookupAccounts(ctx, w.actor, w.project, in.Emails, in.Usernames)
	})
	projectRead(s, "list_departments", "List department names and tree for delegated account creation or department operations.", (*app.Service).IntakeDepartments)
	projectTool(s, "preview_member_import", "Check 1–50 people by exact username or email. mode=create creates ordinary accounts only; add adds existing accounts only; onboard does both where authorized. Each person needs username or email (at least one, both must match the same identity; username: 2-32 ASCII letters, digits, dot, underscore or hyphen, start with letter or digit), name (required to create), optional department name, and role (developer, tester, product, business or guest for project access). Only create/add/onboard rows will run. Never guess missing data. Show the plan and ask before committing. Only the latest preview for this caller lasts 15 minutes.", func(ctx context.Context, w caller, in struct {
		Mode   string             `json:"mode" jsonschema:"create, add or onboard"`
		People []app.IntakePerson `json:"people"`
	}) (any, error) {
		return w.svc.ImportMembers(ctx, w.actor, w.project, in.Mode, in.People, nil)
	})
	for _, op := range []struct{ name, mode string }{
		{"batch_create_users", "create"}, {"batch_add_members", "add"}, {"onboard_members", "onboard"},
	} {
		projectTool(s, op.name, "Commit the confirmed preview_member_import with mode="+op.mode+". Recheck skipped rows. New passwords are issued only by a human administrator on the web.", func(ctx context.Context, w caller, in confirmImport) (any, error) {
			if !in.Confirm {
				return nil, &app.ValidationError{Fields: []app.FieldError{{Location: "confirm", Message: "review the preview with the user first"}}}
			}
			return w.svc.ImportMembers(ctx, w.actor, w.project, op.mode, nil, &in.PreviewID)
		})
	}
	projectTool(s, "update_member_role", "Change an active human's project role by membership id from list_members. Changes to or from manager require human approval on the web. Pending is not applied.", func(ctx context.Context, w caller, in struct {
		MemberID uuid.UUID `json:"memberId"`
		Role     string    `json:"role" jsonschema:"manager, developer, tester, product, business or guest"`
	}) (any, error) {
		return w.svc.ChangeMemberByAgent(ctx, w.actor, w.project, in.MemberID, in.Role, false)
	})
	projectTool(s, "remove_member", "Request deactivation of a human membership by membership id, never delete an account. A human project manager must confirm on the web.", func(ctx context.Context, w caller, in struct {
		MemberID uuid.UUID `json:"memberId"`
	}) (any, error) {
		return w.svc.ChangeMemberByAgent(ctx, w.actor, w.project, in.MemberID, "", true)
	})
}
