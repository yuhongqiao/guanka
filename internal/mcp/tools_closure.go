package mcp

import (
	"context"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/domain"
)

type closureBatchIn struct {
	Reason    string     `json:"reason,omitempty" jsonschema:"Required on preview. Cancellation rationale or verification evidence recorded for each item."`
	PreviewID *uuid.UUID `json:"previewId,omitempty"`
	Confirm   bool       `json:"confirm,omitempty"`
}

func registerClosureTools(s *sdkmcp.Server) {
	projectTool(s, "cancel_task", "Cancel one unpassed task, not complete or approve it. Requires project manager delegation. Use the current rowVersion from get_task.", func(ctx context.Context, w caller, in struct {
		Task       string `json:"task" jsonschema:"Task ref (REQ-012/T3 or v1.0/T1) or UUID"`
		RowVersion int    `json:"rowVersion"`
		Reason     string `json:"reason"`
	}) (any, error) {
		return w.svc.AgentClosure(ctx, w.actor, w.project, domain.CancelTask, app.ClosureTarget{Ref: in.Task, RowVersion: in.RowVersion}, in.Reason)
	})
	projectTool(s, "close_bug", "Close one resolved bug after verification. Requires project manager delegation. Use the current rowVersion from get_bug.", func(ctx context.Context, w caller, in struct {
		bugEditIn
		Reason string `json:"reason" jsonschema:"Verification evidence"`
	}) (any, error) {
		return w.svc.AgentClosure(ctx, w.actor, w.project, domain.CloseBug, app.ClosureTarget{Ref: in.Bug, RowVersion: in.RowVersion}, in.Reason)
	})
	const steps = " Requires project manager delegation. Preview 1-100 items with reason. Show the user the preview and wait for confirmation. Then call this same tool with only previewId and confirm=true within 10 minutes. One failure rolls back all."
	projectTool(s, "batch_cancel_tasks", "Cancel unpassed tasks, not complete them. Use ref and rowVersion from list_tasks."+steps, func(ctx context.Context, w caller, in struct {
		closureBatchIn
		Items []app.ClosureTarget `json:"items,omitempty"`
	}) (any, error) {
		return w.svc.BatchClosure(ctx, w.actor, w.project, domain.CancelTask, in.Items, in.Reason, in.PreviewID, in.Confirm)
	})
	projectTool(s, "batch_close_bugs", "Close verified resolved bugs. Use code and rowVersion from list_bugs."+steps, func(ctx context.Context, w caller, in struct {
		closureBatchIn
		Items []struct {
			Code       string `json:"code"`
			RowVersion int    `json:"rowVersion"`
		} `json:"items,omitempty"`
	}) (any, error) {
		var items []app.ClosureTarget
		if in.Items != nil {
			items = make([]app.ClosureTarget, len(in.Items))
			for i, item := range in.Items {
				items[i] = app.ClosureTarget{Ref: item.Code, RowVersion: item.RowVersion}
			}
		}
		return w.svc.BatchClosure(ctx, w.actor, w.project, domain.CloseBug, items, in.Reason, in.PreviewID, in.Confirm)
	})
}
