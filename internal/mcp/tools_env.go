package mcp

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

func registerEnvTools(server *sdkmcp.Server) {
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "record_deployment",
		Description: "Record a release, without deploying code. environment is the environment uuid (from get_board environments). result is success, failed, or rolled_back. With bugs and no explicit requirements, record only the fixes. Otherwise absent requirements default to testing-passed on production or development-passed elsewhere. An empty list includes none. version may be empty. A closed version is still accepted. deployedAt is when it happened; omit it to use now. A time without a zone is read in the server timezone and cannot be later than now.",
	}, recordDeployment)
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "get_test_credential",
		Description: "Read one test secret that is marked for an AI. Production secrets and unmarked test secrets are refused. Each read is audited and the secret is not written to the activity log. The id is in get_board environments.",
	}, getTestCredential)
}

type recordDeploymentIn struct {
	Environment  string          `json:"environment" jsonschema:"environment uuid"`
	Version      string          `json:"version,omitempty" jsonschema:"version code; empty records no version"`
	Commit       string          `json:"commit,omitempty" jsonschema:"commit or package; optional only for bug-only records"`
	Bugs         []app.BugChange `json:"bugs,omitempty" jsonschema:"1-100 fixed bugs with code and rowVersion from list_bugs. With no explicit requirements only records these fixes; does not change the live build. For rollback include affected bugs again."`
	Result       string          `json:"result" jsonschema:"success, failed, or rolled_back"`
	Note         string          `json:"note,omitempty"`
	DeployedAt   string          `json:"deployedAt,omitempty" jsonschema:"when it happened; omit for now; a date or RFC3339 time; a time without a zone is read in the server timezone; cannot be later than now"`
	Requirements []string        `json:"requirements,omitempty" jsonschema:"requirement codes; defaults apply only when no bugs are specified"`
}

func recordDeployment(ctx context.Context, req *sdkmcp.CallToolRequest, in recordDeploymentIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Deployment{}, err
	}
	id, err := uuid.Parse(strings.TrimSpace(in.Environment))
	if err != nil {
		return nil, app.Deployment{}, done(ctx, req, who, environmentParamError())
	}
	row, err := who.svc.RecordDeployment(ctx, who.actor, who.project, app.DeploymentInput{
		EnvironmentID: id, Version: in.Version, Commit: in.Commit, Result: in.Result, Note: in.Note,
		DeployedAt: in.DeployedAt, Requirements: in.Requirements, Bugs: in.Bugs,
	})
	return nil, row, done(ctx, req, who, environmentParam(err))
}

func environmentParamError() error {
	return &app.ValidationError{Fields: []app.FieldError{{
		Location: "environment", Message: "环境的 id 在 get_board 的 environments 里",
	}}}
}

func environmentParam(err error) error {
	var invalid *app.ValidationError
	if errors.As(err, &invalid) {
		for i := range invalid.Fields {
			if invalid.Fields[i].Location == "body.environmentId" {
				invalid.Fields[i].Location = "environment"
				invalid.Fields[i].Message = "环境的 id 在 get_board 的 environments 里"
			}
		}
	}
	return err
}

type getTestCredentialIn struct {
	ID string `json:"id" jsonschema:"credential uuid"`
}

func getTestCredential(ctx context.Context, req *sdkmcp.CallToolRequest, in getTestCredentialIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.RevealedCredential{}, err
	}
	id, err := uuid.Parse(strings.TrimSpace(in.ID))
	if err != nil {
		return nil, app.RevealedCredential{}, done(ctx, req, who, &app.ValidationError{Fields: []app.FieldError{{
			Location: "body.id", Message: "invalid id",
		}}})
	}
	row, err := who.svc.ReadTestCredential(ctx, who.actor, who.project, id)
	return nil, row, done(ctx, req, who, err)
}
