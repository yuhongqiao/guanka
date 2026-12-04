package mcp

import (
	"context"
	"strings"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

func registerDependencyTools(server *sdkmcp.Server) {
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "create_dependency",
		Description: "Register an external dependency. name, party and kind are required. status defaults to waiting. agreedOn is YYYY-MM-DD and may be empty. Marking it done or wont is refused for an AI.",
	}, createDependency)
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "update_dependency",
		Description: "Update an external dependency. Fields match the HTTP patch except there is no rowVersion. An empty ownerId clears the owner. An empty agreedOn clears the date. The result lists linked blockers. Open ones stay open; this call does not clear them. Marking it done or wont is refused for an AI.",
	}, updateDependency)
}

type createDependencyIn struct {
	Name         string   `json:"name"`
	Party        string   `json:"party" jsonschema:"the other organisation; do not put passwords here"`
	Contact      string   `json:"contact,omitempty" jsonschema:"a person and how to reach them; do not put passwords here"`
	Kind         string   `json:"kind" jsonschema:"payment, invoice, hardware, system, data, or other"`
	Status       string   `json:"status,omitempty" jsonschema:"waiting, received, developing, integrating, done, or wont"`
	OwnerID      string   `json:"ownerId,omitempty"`
	Needed       string   `json:"needed,omitempty"`
	Progress     string   `json:"progress,omitempty"`
	VerifyNote   string   `json:"verifyNote,omitempty" jsonschema:"required when status is done"`
	SkipReason   string   `json:"skipReason,omitempty" jsonschema:"required when status is wont"`
	AgreedOn     string   `json:"agreedOn,omitempty" jsonschema:"YYYY-MM-DD, the day the other party promised"`
	Requirements []string `json:"requirements,omitempty" jsonschema:"requirement codes in this project"`
}

func createDependency(ctx context.Context, req *sdkmcp.CallToolRequest, in createDependencyIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Dependency{}, err
	}
	owner, err := parseOwner(in.OwnerID)
	if err != nil {
		return nil, app.Dependency{}, done(ctx, req, who, err)
	}
	row, err := who.svc.CreateDependency(ctx, who.actor, who.project, app.DependencyInput{
		Name: in.Name, Party: in.Party, Contact: in.Contact, Kind: in.Kind, Status: in.Status,
		OwnerID: owner, Needed: in.Needed, Progress: in.Progress, VerifyNote: in.VerifyNote,
		SkipReason: in.SkipReason, AgreedOn: in.AgreedOn, Requirements: in.Requirements,
	})
	return nil, row, done(ctx, req, who, err)
}

type updateDependencyIn struct {
	ID           string    `json:"id" jsonschema:"dependency uuid"`
	Name         *string   `json:"name,omitempty"`
	Party        *string   `json:"party,omitempty"`
	Contact      *string   `json:"contact,omitempty"`
	Kind         *string   `json:"kind,omitempty" jsonschema:"payment, invoice, hardware, system, data, or other"`
	Status       *string   `json:"status,omitempty" jsonschema:"waiting, received, developing, integrating, done, or wont"`
	OwnerID      *string   `json:"ownerId,omitempty" jsonschema:"empty string clears the owner"`
	Needed       *string   `json:"needed,omitempty"`
	Progress     *string   `json:"progress,omitempty"`
	VerifyNote   *string   `json:"verifyNote,omitempty"`
	SkipReason   *string   `json:"skipReason,omitempty"`
	AgreedOn     *string   `json:"agreedOn,omitempty" jsonschema:"YYYY-MM-DD; empty clears the date"`
	Requirements *[]string `json:"requirements,omitempty" jsonschema:"replaces the linked requirements"`
}

func updateDependency(ctx context.Context, req *sdkmcp.CallToolRequest, in updateDependencyIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.Dependency{}, err
	}
	id, err := uuid.Parse(strings.TrimSpace(in.ID))
	if err != nil {
		return nil, app.Dependency{}, done(ctx, req, who, &app.ValidationError{Fields: []app.FieldError{{
			Location: "body.id", Message: "invalid id",
		}}})
	}
	patch := app.DependencyPatch{
		Name: in.Name, Party: in.Party, Contact: in.Contact, Kind: in.Kind, Status: in.Status,
		Needed: in.Needed, Progress: in.Progress, VerifyNote: in.VerifyNote, SkipReason: in.SkipReason,
		AgreedOn: in.AgreedOn, Requirements: in.Requirements, UseCurrent: true,
	}
	if in.OwnerID != nil && strings.TrimSpace(*in.OwnerID) == "" {
		patch.ClearOwner = true
	} else {
		owner, ownerErr := parseOwner(deref(in.OwnerID))
		if ownerErr != nil {
			return nil, app.Dependency{}, done(ctx, req, who, ownerErr)
		}
		patch.OwnerID = owner
	}
	row, err := who.svc.UpdateDependency(ctx, who.actor, who.project, id, patch)
	return nil, row, done(ctx, req, who, err)
}

func parseOwner(value string) (*uuid.UUID, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	id, err := uuid.Parse(value)
	if err != nil {
		return nil, &app.ValidationError{Fields: []app.FieldError{{Location: "body.ownerId", Message: "invalid id"}}}
	}
	return &id, nil
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
