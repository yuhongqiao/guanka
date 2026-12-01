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
	CodeReviewScopeNotReady    RuleCode = "REVIEW_SCOPE_NOT_READY"    // rule 6
	CodeNotAnApprover          RuleCode = "NOT_AN_APPROVER"           // §8
	CodeForbidden              RuleCode = "FORBIDDEN"                 // §8
	CodeConditionalIncomplete  RuleCode = "CONDITIONAL_INCOMPLETE"    // REQ-006: a conditional pass needs issues and a deadline
	CodeLastManager            RuleCode = "LAST_MANAGER"              // REQ-003: the last active human manager stays
	CodeVersionClosed          RuleCode = "VERSION_CLOSED"            // REQ-004: a closed version takes no new work
	CodeAccountLocked          RuleCode = "ACCOUNT_LOCKED"            // REQ-012: too many failed logins
	CodePasswordChangeRequired RuleCode = "PASSWORD_CHANGE_REQUIRED"  // REQ-012: the next login must change the password
	CodeLastAdmin              RuleCode = "LAST_ADMIN"                // REQ-012: the last active system administrator stays
	CodeOpenSevereBugs         RuleCode = "OPEN_SEVERE_BUGS"          // REQ-016: testing and release wait for severe bugs
	CodeResultsIncomplete      RuleCode = "RESULTS_INCOMPLETE"        // REQ-017: a run finishes only after every case has a result
	CodeAIReadNotAllowed       RuleCode = "AI_READ_NOT_ALLOWED"       // REQ-026: production secrets, and test secrets not marked for AI
	CodeProjectNotActive       RuleCode = "PROJECT_NOT_ACTIVE"        // REQ-013: a paused or closed project is read-only
	CodeOnboardingClosed       RuleCode = "ONBOARDING_CLOSED"         // REQ-027: backfill ends when onboarding ends
	CodeNoteRequired           RuleCode = "NOTE_REQUIRED"             // REQ-031: a master document version needs a note
	CodeZipRejected            RuleCode = "ZIP_REJECTED"              // REQ-031: a prototype zip failed the safety checks
)

// Violation explains why a rule refused a change. Rules return nil when the change is
// allowed and a *Violation when it is not.
type Violation struct {
	Code    RuleCode
	Message string
}

func (v *Violation) Error() string { return string(v.Code) + ": " + v.Message }

// IsPermission reports whether the violation is about who may act (HTTP 403) rather
// than about the current state (HTTP 409).
func (v *Violation) IsPermission() bool {
	return v.Code == CodeForbidden || v.Code == CodeNotAnApprover
}
