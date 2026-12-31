package domain

// RuleCode identifies why a change was refused. It is stable: the API returns it to
// the web app and MCP tools return it to agents. Rule numbers refer to
// docs/3_方案/总体方案.md §7.
type RuleCode string

const (
	CodePreviousPhaseNotPassed RuleCode = "PREVIOUS_PHASE_NOT_PASSED" // rule 1
	CodeStatusNotAllowed       RuleCode = "STATUS_NOT_ALLOWED"        // rule 2 and §8
	CodeReasonRequired         RuleCode = "REASON_REQUIRED"           // rules 2 and 8
	CodeBlockerRequired        RuleCode = "BLOCKER_REQUIRED"          // rule 3
	CodeTaskAlreadyClaimed     RuleCode = "TASK_ALREADY_CLAIMED"      // rule 4
	CodeEvidenceRequired       RuleCode = "EVIDENCE_REQUIRED"         // rule 5
	CodeReviewScopeNotReady    RuleCode = "REVIEW_SCOPE_NOT_READY"    // rule 6: mixed version, phase not in progress, or a task still open
	CodeNoApprover             RuleCode = "NO_APPROVER"               // rule 6: requesting a review when this phase has no approver
	CodeNotAnApprover          RuleCode = "NOT_AN_APPROVER"           // §8
	CodeForbidden              RuleCode = "FORBIDDEN"                 // §8
	CodeConditionalIncomplete  RuleCode = "CONDITIONAL_INCOMPLETE"    // REQ-006: a conditional pass needs issues and a deadline
	CodeLastManager            RuleCode = "LAST_MANAGER"              // REQ-003: the last active human manager stays
	CodeVersionClosed          RuleCode = "VERSION_CLOSED"            // REQ-004: a closed version takes no new work
	CodeAccountLocked          RuleCode = "ACCOUNT_LOCKED"            // REQ-012: too many failed logins
	CodePasswordChangeRequired RuleCode = "PASSWORD_CHANGE_REQUIRED"  // REQ-012: the next login must change the password
	CodeLastAdmin              RuleCode = "LAST_ADMIN"                // REQ-012: the last active system administrator stays
	CodeDepartmentInUse        RuleCode = "DEPARTMENT_IN_USE"         // REQ-008: a project still references this department
	CodeBugModuleInUse         RuleCode = "BUG_MODULE_IN_USE"         // REQ-016: bugs, including trashed ones, still reference this module
	CodeRequirementBusy        RuleCode = "REQUIREMENT_BUSY"          // REQ-014: resolve tasks, reviews and blockers before archiving
	CodeOpenSevereBugs         RuleCode = "OPEN_SEVERE_BUGS"          // REQ-016: testing and release wait for severe bugs
	CodeResultsIncomplete      RuleCode = "RESULTS_INCOMPLETE"        // REQ-017: a run finishes only after every case has a result
	CodeAIReadNotAllowed       RuleCode = "AI_READ_NOT_ALLOWED"       // REQ-026: production secrets, and test secrets not marked for AI
	CodeProjectNotActive       RuleCode = "PROJECT_NOT_ACTIVE"        // REQ-013: a paused or closed project is read-only
	CodeOnboardingClosed       RuleCode = "ONBOARDING_CLOSED"         // REQ-027: backfill ends when onboarding ends
	CodeNoteRequired           RuleCode = "NOTE_REQUIRED"             // REQ-031: a master document version needs a note
	CodeZipRejected            RuleCode = "ZIP_REJECTED"              // REQ-031: a prototype zip failed the safety checks
	CodeOIDCStateInvalid       RuleCode = "OIDC_STATE_INVALID"        // REQ-022: the browser session does not match this callback
	CodeOIDCNonceInvalid       RuleCode = "OIDC_NONCE_INVALID"        // REQ-022: the identity token was not issued for this login
	CodeOIDCTokenInvalid       RuleCode = "OIDC_TOKEN_INVALID"        // REQ-022: the identity token or the provider was rejected
	CodeOIDCDomainDenied       RuleCode = "OIDC_DOMAIN_DENIED"        // REQ-022: the email domain is not allowed to use single sign-on
	CodeOIDCUserUnknown        RuleCode = "OIDC_USER_UNKNOWN"         // REQ-022: no account uses this email and auto-create is off
	CodeOIDCAccountDisabled    RuleCode = "OIDC_ACCOUNT_DISABLED"     // REQ-022: the matched account is not active
	CodeOIDCNotConfigured      RuleCode = "OIDC_NOT_CONFIGURED"       // REQ-022: single sign-on is not set up
	CodeSMTPFailed             RuleCode = "SMTP_FAILED"               // REQ-022: the mail server refused the message
	CodeSignupDomainDenied     RuleCode = "SIGNUP_DOMAIN_DENIED"      // REQ-022: the email domain is not allowed to register
	CodeJoinRequired           RuleCode = "JOIN_REQUIRED"             // REQ-014: a version past the requirement gate needs change or new
	CodeAssigneeCannotWork     RuleCode = "ASSIGNEE_CANNOT_WORK"      // §8: the assignee's role cannot finish this phase
	CodePhaseAlreadyStarted    RuleCode = "PHASE_ALREADY_STARTED"     // the requirement's current phase is no longer not started
	CodeSprintsUnfinished      RuleCode = "SPRINTS_UNFINISHED"        // rule 10: a version cannot close while a sprint still has work
	CodeVersionHasUnfinished   RuleCode = "VERSION_HAS_UNFINISHED"    // rule 10: a version cannot close while a requirement is unfinished
	CodePlanCycle              RuleCode = "PLAN_CYCLE"                // §22.2 rule 4: predecessors form a cycle
)

// Detail is one fact a client translates. Location is a stable key such as
// "name", "role", or "phase". Message is the raw value, not a sentence.
type Detail struct {
	Location string
	Message  string
}

// Violation explains why a rule refused a change. Rules return nil when the change is
// allowed and a *Violation when it is not.
type Violation struct {
	Code    RuleCode
	Message string
	Details []Detail
}

func (v *Violation) Error() string { return string(v.Code) + ": " + v.Message }

// IsPermission reports whether the violation is about who may act (HTTP 403) rather
// than about the current state (HTTP 409).
func (v *Violation) IsPermission() bool {
	switch v.Code {
	case CodeForbidden, CodeNotAnApprover, CodeOIDCDomainDenied, CodeOIDCUserUnknown, CodeOIDCAccountDisabled, CodeSignupDomainDenied:
		return true
	default:
		return false
	}
}
