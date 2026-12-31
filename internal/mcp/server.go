// Package mcp serves the Guanka tools over Streamable HTTP at /mcp.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/domain"
)

type caller struct {
	svc     *app.Service
	actor   app.Actor
	project string
}

type callerKey struct{}

// ToolNames is the only set of tools an AI can call. There is no approve,
// skip or grant tool. Closure and membership actions require separate grants.
func ToolNames() []string {
	return []string{
		"get_board", "get_requirement", "get_rules", "move_requirement",
		"start_phase", "create_task", "claim_task", "log_effort",
		"get_doc", "sync_repo", "save_doc", "upload_attachment",
		"complete_task", "cancel_task", "batch_cancel_tasks", "release_task", "request_review", "add_comment",
		"report_blocker",
		"list_bug_modules", "create_bug_module", "import_bugs", "list_bugs", "export_bugs", "get_bug", "report_bug",
		"confirm_bug", "copy_bug", "convert_bug_to_requirement", "update_bugs", "reactivate_bugs",
		"update_bug", "assign_bug", "assign_bugs", "resolve_bug",
		"resolve_bugs", "close_bug", "batch_close_bugs", "reactivate_bug",
		"list_test_cases", "get_test_case", "create_test_case", "update_test_case",
		"case_coverage", "list_test_gaps", "list_test_runs", "get_test_run",
		"create_test_run", "update_test_run", "record_test_results", "file_run_bug",
		"complete_test_run",
		"create_dependency", "update_dependency",
		"list_docs", "preview_doc", "list_doc_versions", "compare_docs",
		"get_master_docs", "compare_master_docs", "download_master_doc", "list_attachments",
		"download_attachment", "delete_attachment", "get_repo", "list_repo_docs",
		"get_repo_doc", "download_repo_doc", "download_repo_template", "export_plan",
		"export_delivery", "get_review_report",
		"record_deployment", "get_test_credential",
		"get_master_doc", "submit_master_doc", "list_baselines",
		"get_plan", "update_task_plan", "save_plan_line", "create_milestone",
		"update_milestone",
		"get_project", "list_members", "list_versions", "list_templates", "get_onboarding",
		"lookup_code", "list_activity", "list_comments", "list_decisions",
		"list_blockers", "clear_blocker", "list_dependencies", "get_dependency",
		"list_reviews", "get_review", "list_plan_changes", "get_delivery",
		"list_environments", "list_deployments", "list_credentials",
		"get_methodology", "list_sprints", "get_sprint", "update_sprint",
		"get_sprint_plan", "change_sprint_items", "get_sprint_burndown", "get_sprint_review",
		"sprint_actions_to_tasks",
		"close_requirement", "reopen_requirement", "delete_requirement", "restore_requirement",
		"handoff_requirements", "list_requirements", "export_requirements", "create_requirement", "update_requirement",
		"batch_move_requirements", "rank_requirement", "start_next_phases", "list_tasks",
		"export_tasks", "get_task", "update_task", "assign_task", "list_my_todos",
		"list_efforts", "preview_task_import", "commit_task_import",
		"lookup_users", "list_departments", "preview_member_import", "batch_create_users",
		"batch_add_members", "onboard_members", "update_member_role", "remove_member",
		"get_agent_permissions", "rename_bug_module", "delete_bug_module", "delete_bug", "restore_bug",
		"delete_plan_line", "delete_milestone", "create_department", "rename_department", "delete_department", "update_user_profile", "disable_user",
		"update_project", "create_version", "update_version", "add_decision", "create_baseline", "withdraw_review",
		"reach_milestone", "unreach_milestone", "create_environment", "update_environment",
		"create_sprint", "start_sprint", "close_sprint", "update_methodology",
	}
}

// NewHandler authenticates the bearer token, then serves MCP.
// get is called on every request so the process can connect the database after startup.
func NewHandler(get func() *app.Service) http.Handler {
	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "guanka", Version: "0.1.0"}, nil)
	registerTools(server)
	inner := sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server { return server }, &sdkmcp.StreamableHTTPOptions{
		Stateless:                  true,
		DisableLocalhostProtection: true,
		MaxRequestBodyBytes:        -1, // The authenticated handler bounds the body using the live upload limit.
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		svc := get()
		if svc == nil {
			writeCode(w, http.StatusInternalServerError, "INTERNAL", "internal server error")
			return
		}
		token := bearer(r.Header.Get("Authorization"))
		actor, project, err := svc.AuthenticateAgent(r.Context(), token)
		if err != nil {
			writeAuth(w, err)
			return
		}
		// Allow one base64 file plus 64 KiB of JSON and tool metadata. Keep the
		// SDK default for non-file calls on servers with a smaller upload limit.
		maxBody := max(int64(sdkmcp.DefaultMaxRequestBodyBytes), (svc.UploadLimit()+2)/3*4+(64<<10))
		if r.ContentLength > maxBody {
			writeCode(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "request exceeds the MCP upload limit")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		ctx := context.WithValue(r.Context(), callerKey{}, caller{svc: svc, actor: actor, project: project})
		inner.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearer(header string) string {
	const prefix = "bearer "
	if len(header) < len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}

func writeAuth(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, app.ErrRateLimited):
		writeCode(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests")
	case errors.Is(err, app.ErrUnauthenticated):
		writeCode(w, http.StatusUnauthorized, "UNAUTHENTICATED", "sign in")
	default:
		slog.Error("mcp auth", "error", err)
		writeCode(w, http.StatusInternalServerError, "INTERNAL", "internal server error")
	}
}

func writeCode(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func session(ctx context.Context) (caller, error) {
	value, ok := ctx.Value(callerKey{}).(caller)
	if !ok || value.svc == nil {
		return caller{}, errors.New("missing mcp session")
	}
	return value, nil
}

func done(ctx context.Context, req *sdkmcp.CallToolRequest, who caller, err error) error {
	if err != nil {
		explained := explain(err)
		logToolError(req, who, err, explained)
		return explained
	}
	if noteErr := who.svc.NoteAgentUse(ctx, who.actor.AgentID); noteErr != nil {
		slog.Error("mcp last used", "error", noteErr)
	}
	return nil
}

// logToolError matches HTTP: a 5xx is ERROR with the cause, and a refusal the
// caller can fix (bad input, a rule, a missing row, a conflict) is INFO.
// explained is the text returned to the AI. Token authentication stays in writeAuth.
func logToolError(req *sdkmcp.CallToolRequest, who caller, err, explained error) {
	name := ""
	if req != nil && req.Params != nil {
		name = req.Params.Name
	}
	text := explained.Error()
	if serverError(err) {
		slog.Error("mcp tool", "tool", name, "project", who.project, "error", text, "cause", err)
		return
	}
	slog.Info("mcp tool", "tool", name, "project", who.project, "error", text)
}

// serverError reports an error HTTP would answer with 5xx. The cases match fail in httpapi.
func serverError(err error) bool {
	var violation *domain.Violation
	if errors.As(err, &violation) {
		return false
	}
	var exists *app.AlreadyExistsError
	if errors.As(err, &exists) {
		return false
	}
	var invalid *app.ValidationError
	if errors.As(err, &invalid) {
		return false
	}
	switch {
	case errors.Is(err, app.ErrNotFound),
		errors.Is(err, app.ErrConflict),
		errors.Is(err, app.ErrUnauthenticated),
		errors.Is(err, app.ErrInvalidCredentials),
		errors.Is(err, app.ErrAccountLocked),
		errors.Is(err, app.ErrRateLimited),
		errors.Is(err, app.ErrTooLarge),
		errors.Is(err, app.ErrInvalidSignature),
		errors.Is(err, app.ErrSyncFailed):
		return false
	default:
		return true
	}
}

func explain(err error) error {
	var conflict *app.BugImportConflict
	if errors.As(err, &conflict) {
		return errors.New("CONFLICT: " + conflict.Reason + ". Next: verify the affected records, preview again and obtain confirmation before retrying")
	}
	var closed *app.PhaseClosedError
	if errors.As(err, &closed) && closed.Violation != nil {
		return errors.New(explainPhaseClosed(closed))
	}
	var violation *domain.Violation
	if errors.As(err, &violation) {
		return errors.New(explainViolation(violation))
	}
	var invalid *app.ValidationError
	if errors.As(err, &invalid) && len(invalid.Fields) > 0 {
		return errors.New("VALIDATION_FAILED: " + toolLocation(invalid.Fields[0].Location) + " " + invalid.Fields[0].Message)
	}
	var exists *app.AlreadyExistsError
	if errors.As(err, &exists) {
		return errors.New("ALREADY_EXISTS: " + toolLocation(exists.Location) + " is already used. Next: choose another value")
	}
	switch {
	case errors.Is(err, app.ErrNotFound):
		return errors.New("NOT_FOUND: not found. Next: check the project token and the code")
	case errors.Is(err, app.ErrConflict):
		return errors.New("CONFLICT: this was changed by someone else. Next: read it again and retry")
	case errors.Is(err, app.ErrTooLarge):
		return errors.New("PAYLOAD_TOO_LARGE: the file is larger than MAX_UPLOAD_MB. Next: send a smaller file")
	case errors.Is(err, app.ErrRateLimited):
		return errors.New("RATE_LIMITED: this repository was synced less than a minute ago. Next: wait and call sync_repo again")
	case errors.Is(err, app.ErrSyncFailed):
		reason := app.SyncFailureReason(err)
		return errors.New("SYNC_FAILED: the repository could not be fetched (" + reason + "). Next: " + syncFailureNext(reason))
	case errors.Is(err, app.ErrInvalidSignature):
		return errors.New("INVALID_SIGNATURE: the webhook signature does not match. Next: check the secret configured on the git host")
	default:
		return errors.New("INTERNAL: the call failed. Next: tell the user and do not retry unchanged")
	}
}

func syncFailureNext(reason string) string {
	switch reason {
	case "auth":
		return "check the credential and that it can read the repository"
	case "not_found":
		return "check the address and the branch"
	case "network":
		return "check the address, the network, or the certificate"
	default:
		return "the server log has the details"
	}
}

func explainPhaseClosed(closed *app.PhaseClosedError) string {
	v := closed.Violation
	loc := "phase"
	if len(v.Details) > 0 {
		loc = toolLocation(v.Details[0].Location)
	}
	next := nextStep(domain.CodeStatusNotAllowed)
	if closed.Version {
		next = "Next: use a phase the message lists"
	}
	return string(v.Code) + ": " + loc + " " + v.Message + ". " + next
}

func explainViolation(v *domain.Violation) string {
	text := string(v.Code) + ": " + v.Message
	if len(v.Details) > 0 {
		parts := make([]string, len(v.Details))
		for i, detail := range v.Details {
			parts[i] = toolLocation(detail.Location) + " " + detail.Message
		}
		text += " (" + strings.Join(parts, "; ") + ")"
	}
	if v.Code == domain.CodePreviousPhaseNotPassed {
		if phase := detailValue(v, "phase"); phase != "" {
			return text + ". " + createTaskPhaseNext(phase)
		}
	}
	if v.Code == domain.CodeReasonRequired && strings.Contains(v.Message, "changing a milestone date") {
		return text + ". Next: call update_milestone again with a reason"
	}
	return text + ". " + nextStep(v.Code)
}

// toolLocation is the name the AI passed. HTTP field paths start with body., query., or path.
func toolLocation(location string) string {
	for _, prefix := range []string{"body.", "query.", "path."} {
		if rest, ok := strings.CutPrefix(location, prefix); ok {
			return rest
		}
	}
	return location
}

func detailValue(v *domain.Violation, location string) string {
	for _, detail := range v.Details {
		if detail.Location == location {
			return detail.Message
		}
	}
	return ""
}

func createTaskPhaseNext(phase string) string {
	return "Next: 前面的关（" + phaseWord(phase) + "）通过后才能建这一关的任务。开发任务可以先写进开发方案的任务拆分里，方案关通过后再建"
}

func phaseWord(phase string) string {
	switch phase {
	case "requirement":
		return "需求"
	case "prototype":
		return "原型"
	case "design":
		return "方案"
	case "development":
		return "开发"
	case "testing":
		return "测试"
	case "release":
		return "上线"
	default:
		return phase
	}
}

func nextStep(code domain.RuleCode) string {
	switch code {
	case domain.CodeRequirementBusy:
		return "Next: call get_requirement; resolve open tasks, pending reviews and blockers before retrying"
	case domain.CodePreviousPhaseNotPassed:
		return "Next: call get_requirement and start_phase only after every earlier phase is passed or skipped"
	case domain.CodeStatusNotAllowed:
		return "Next: call get_requirement and use the phase status it shows"
	case domain.CodeDepartmentInUse:
		return "Next: ask a project manager to change the linked project's department before retrying"
	case domain.CodeTaskAlreadyClaimed:
		return "Next: claim a different task"
	case domain.CodeEvidenceRequired:
		return "Next: call complete_task with the test command and result"
	case domain.CodeReviewScopeNotReady:
		return "Next: call get_requirement, fix the items named in the details, then request_review"
	case domain.CodeNoApprover:
		return "Next: ask a project manager to add an approver for this phase, then request_review"
	case domain.CodePlanCycle:
		return "Next: remove one predecessor on this cycle"
	case domain.CodeReasonRequired:
		return "Next: provide the required reason if authorized, otherwise ask a person"
	case domain.CodeForbidden, domain.CodeNotAnApprover:
		return "Next: ask a person with permission; do not bypass the refusal"
	case domain.CodeVersionClosed:
		return "Next: ask a person to reopen the version"
	case domain.CodeOpenSevereBugs:
		return "Next: have the named severity 1 and 2 bugs verified and closed (close_bug requires delegation), then request_review again"
	case domain.CodeResultsIncomplete:
		return "Next: record a result for every case in the run, then complete it"
	case domain.CodeAIReadNotAllowed:
		return "Next: only a test credential with allow AI can be read; production stays for a person on the web"
	case domain.CodeRepoNotBound:
		return "Next: ask a person to bind the repository in project settings"
	case domain.CodeNoteRequired:
		return "Next: send a note that says what changed"
	case domain.CodeZipRejected:
		return "Next: send a zip that contains index.html, with no links or parent paths, and within the size limit"
	default:
		return "Next: do not bypass the refusal. Tell the user"
	}
}
