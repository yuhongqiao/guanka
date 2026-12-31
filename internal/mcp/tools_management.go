package mcp

import (
	"context"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

type versionPlanIn struct {
	Code  string            `json:"code"`
	Scope string            `json:"scope,omitempty"`
	Dates map[string]string `json:"dates,omitempty" jsonschema:"Phase to YYYY-MM-DD; empty string clears a date"`
}

func registerManagementTools(s *sdkmcp.Server) {
	projectTool(s, "update_project", "Requires editProject. Edit name, summary or dates only; no changes to ownership, department or status.", func(ctx context.Context, w caller, in struct {
		Name     *string `json:"name,omitempty"`
		Summary  *string `json:"summary,omitempty"`
		StartsOn *string `json:"startsOn,omitempty"`
		EndsOn   *string `json:"endsOn,omitempty"`
	}) (any, error) {
		return w.svc.PatchProject(ctx, w.actor, w.project, app.ProjectPatch{Name: in.Name, Summary: in.Summary, StartsOn: in.StartsOn, EndsOn: in.EndsOn})
	})
	projectTool(s, "create_version", "Requires manageVersions. Create a version with optional phase dates.", func(ctx context.Context, w caller, in versionPlanIn) (any, error) {
		return w.svc.CreateVersion(ctx, w.actor, w.project, app.VersionInput{Code: in.Code, Scope: in.Scope, Dates: in.Dates})
	})
	projectTool(s, "update_version", "Requires manageVersions. Adjust scope, schedule or open/closed status. Changing a baseline date requires reason; closing also closes its sprints.", func(ctx context.Context, w caller, in struct {
		versionPlanIn
		Status string `json:"status,omitempty"`
		Reason string `json:"reason,omitempty"`
	}) (any, error) {
		return w.svc.UpdateVersion(ctx, w.actor, w.project, in.Code, app.VersionInput{Scope: in.Scope, Dates: in.Dates, Status: in.Status, Reason: in.Reason})
	})
	projectTool(s, "add_decision", "Requires addDecisions. Append a decision with reason, attributed to this agent and its owner. Cannot change gates.", func(ctx context.Context, w caller, in struct {
		Summary string `json:"summary"`
		Reason  string `json:"reason"`
		Impact  string `json:"impact,omitempty"`
	}) (any, error) {
		return w.svc.AddDecision(ctx, w.actor, w.project, app.DecisionInput{Summary: in.Summary, Reason: in.Reason, Impact: in.Impact})
	})
	projectTool(s, "create_baseline", "Requires createBaselines. Snapshot the master documents, requirements and testing facts without approving a phase.", func(ctx context.Context, w caller, in struct {
		Name    string `json:"name"`
		Version string `json:"version,omitempty"`
	}) (any, error) {
		return w.svc.CreateBaseline(ctx, w.actor, w.project, in.Name, in.Version)
	})
	projectTool(s, "withdraw_review", "Requires withdrawReviews. Withdraw only this agent's own pending review; never vote or approve.", func(ctx context.Context, w caller, in idIn) (any, error) {
		return w.svc.WithdrawReview(ctx, w.actor, w.project, in.ID)
	})
	projectTool(s, "reach_milestone", "Requires manageMilestones. Mark a milestone reached (not a phase acceptance). Explain unfinished work in note.", func(ctx context.Context, w caller, in struct {
		idIn
		RowVersion int    `json:"rowVersion"`
		Date       string `json:"date,omitempty" jsonschema:"YYYY-MM-DD, defaults to today"`
		Note       string `json:"note,omitempty"`
	}) (any, error) {
		day, _, err := parsePlanDate(in.Date, "date")
		if err != nil {
			return nil, err
		}
		return w.svc.ReachMilestone(ctx, w.actor, w.project, in.ID.String(), app.ReachInput{Date: day, Note: in.Note, RowVersion: in.RowVersion})
	})
	projectTool(s, "unreach_milestone", "Requires manageMilestones. Undo a reached milestone, supplying the reason.", func(ctx context.Context, w caller, in struct {
		idIn
		RowVersion int    `json:"rowVersion"`
		Reason     string `json:"reason"`
	}) (any, error) {
		return w.svc.UnreachMilestone(ctx, w.actor, w.project, in.ID.String(), app.UnreachInput{Reason: in.Reason, RowVersion: in.RowVersion})
	})
	projectTool(s, "create_environment", "Requires editEnvironments. Register an environment without credentials. Never include secrets in notes or URLs.", func(ctx context.Context, w caller, in struct {
		Name    string     `json:"name"`
		Purpose string     `json:"purpose"`
		URL     string     `json:"url,omitempty"`
		Note    string     `json:"note,omitempty"`
		OwnerID *uuid.UUID `json:"ownerId,omitempty"`
	}) (any, error) {
		return w.svc.CreateEnvironment(ctx, w.actor, w.project, app.EnvironmentInput(in))
	})
	projectTool(s, "update_environment", "Requires editEnvironments. Update description and owner only. Do not include secrets.", func(ctx context.Context, w caller, in struct {
		idIn
		RowVersion int        `json:"rowVersion"`
		Name       *string    `json:"name,omitempty"`
		Purpose    *string    `json:"purpose,omitempty"`
		URL        *string    `json:"url,omitempty"`
		Note       *string    `json:"note,omitempty"`
		OwnerID    *uuid.UUID `json:"ownerId,omitempty"`
		ClearOwner bool       `json:"clearOwner,omitempty"`
	}) (any, error) {
		return w.svc.UpdateEnvironment(ctx, w.actor, w.project, in.ID, app.EnvironmentPatch{Name: in.Name, Purpose: in.Purpose, URL: in.URL, Note: in.Note, OwnerID: in.OwnerID, ClearOwner: in.ClearOwner, RowVersion: in.RowVersion})
	})
	projectTool(s, "create_sprint", "Requires manageSprints. Create a planned sprint. Omitted dates use project defaults.", func(ctx context.Context, w caller, in struct {
		Version  string `json:"version"`
		Name     string `json:"name"`
		Goal     string `json:"goal,omitempty"`
		StartsOn string `json:"startsOn,omitempty"`
		EndsOn   string `json:"endsOn,omitempty"`
	}) (any, error) {
		return w.svc.CreateSprint(ctx, w.actor, w.project, app.SprintInput(in))
	})
	projectTool(s, "start_sprint", "Requires manageSprints. Start a planned sprint.", func(ctx context.Context, w caller, in struct {
		sprintIn
		RowVersion int `json:"rowVersion"`
	}) (any, error) {
		return w.svc.StartSprint(ctx, w.actor, w.project, in.Sprint, in.RowVersion)
	})
	projectTool(s, "close_sprint", "Requires manageSprints. Close an active sprint. Move unfinished items to next or unscheduled.", func(ctx context.Context, w caller, in struct {
		sprintIn
		RowVersion int    `json:"rowVersion"`
		Move       string `json:"move,omitempty"`
	}) (any, error) {
		return w.svc.CloseSprint(ctx, w.actor, w.project, in.Sprint, in.Move, in.RowVersion)
	})
	projectTool(s, "update_methodology", "Requires manageSprints. Update sprint length and reminders. Skipped phases cannot be changed by agents.", func(ctx context.Context, w caller, in app.MethodologyPatch) (any, error) {
		return w.svc.PatchMethodology(ctx, w.actor, w.project, in)
	})
}
