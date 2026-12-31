package mcp

import (
	"strings"
	"testing"

	"guanka/internal/app"
	"guanka/internal/domain"
)

func TestNextStepNamesTheCause(t *testing.T) {
	start := nextStep(domain.CodePreviousPhaseNotPassed)
	if !strings.Contains(start, "start_phase") || strings.Contains(start, "finish the tasks") {
		t.Fatalf("previous phase hint = %q", start)
	}
	plain := explainViolation(&domain.Violation{Code: domain.CodePreviousPhaseNotPassed, Message: "the previous phase must be passed or skipped"})
	if !strings.Contains(plain, "start_phase") || strings.Contains(plain, "方案关通过后再建") {
		t.Fatalf("start phase hint = %q", plain)
	}
	blocked := explainViolation(&domain.Violation{
		Code:    domain.CodePreviousPhaseNotPassed,
		Message: "the previous phase must be passed or skipped",
		Details: []domain.Detail{{Location: "phase", Message: "design"}},
	})
	const wantNext = "Next: 前面的关（方案）通过后才能建这一关的任务。开发任务可以先写进开发方案的任务拆分里，方案关通过后再建"
	if !strings.Contains(blocked, "PREVIOUS_PHASE_NOT_PASSED") || !strings.Contains(blocked, wantNext) || strings.Contains(blocked, "start_phase") || strings.HasSuffix(blocked, ".") {
		t.Fatalf("create task hint = %q", blocked)
	}
	if !strings.Contains(nextStep(domain.CodeReviewScopeNotReady), "request_review") {
		t.Fatal(nextStep(domain.CodeReviewScopeNotReady))
	}
	if !strings.Contains(nextStep(domain.CodeNoApprover), "approver") || strings.HasSuffix(nextStep(domain.CodeNoApprover), ".") {
		t.Fatal(nextStep(domain.CodeNoApprover))
	}
	named := explainViolation(&domain.Violation{
		Code:    domain.CodeReviewScopeNotReady,
		Message: "these requirements are not ready for review",
		Details: []domain.Detail{{Location: "REQ-001/T2", Message: "task_unfinished"}},
	})
	if !strings.Contains(named, "REVIEW_SCOPE_NOT_READY") || !strings.Contains(named, "REQ-001/T2 task_unfinished") {
		t.Fatal(named)
	}
	severe := nextStep(domain.CodeOpenSevereBugs)
	if !strings.Contains(severe, "close_bug") || !strings.Contains(severe, "request_review") {
		t.Fatal(severe)
	}
	if !strings.Contains(nextStep(domain.CodeResultsIncomplete), "record a result") {
		t.Fatal(nextStep(domain.CodeResultsIncomplete))
	}
	if !strings.Contains(nextStep(domain.CodeNoteRequired), "note") || strings.HasSuffix(nextStep(domain.CodeNoteRequired), ".") {
		t.Fatal(nextStep(domain.CodeNoteRequired))
	}
	if !strings.Contains(nextStep(domain.CodeZipRejected), "index.html") || strings.HasSuffix(nextStep(domain.CodeZipRejected), ".") {
		t.Fatal(nextStep(domain.CodeZipRejected))
	}
	assignee := explain(domain.AssigneeCannotWork("甲方业务（虚构）", domain.RoleBusiness, domain.PhaseRequirement))
	if !strings.Contains(assignee.Error(), "ASSIGNEE_CANNOT_WORK: 甲方业务（虚构） has the business role and cannot work on requirement-phase tasks") || strings.Contains(assignee.Error(), "|") {
		t.Fatal(assignee)
	}
	exists := explain(&app.AlreadyExistsError{Location: "body.code"})
	if !strings.Contains(exists.Error(), "ALREADY_EXISTS: code ") || !strings.Contains(exists.Error(), "Next:") || strings.Contains(exists.Error(), "body.") {
		t.Fatal(exists)
	}
	link := explain(&app.ValidationError{Fields: []app.FieldError{{Location: "body.items[0].links[0]", Message: "原型预览地址会过期，不能当产物链接"}}})
	if link.Error() != "VALIDATION_FAILED: items[0].links[0] 原型预览地址会过期，不能当产物链接" {
		t.Fatal(link)
	}
	severity := explain(&app.ValidationError{Fields: []app.FieldError{{Location: "body.severity", Message: "required"}}})
	if !strings.Contains(severity.Error(), "VALIDATION_FAILED: severity ") || strings.Contains(severity.Error(), "body.") {
		t.Fatal(severity)
	}
	query := explain(&app.ValidationError{Fields: []app.FieldError{{Location: "query.run", Message: "unknown run"}}})
	if !strings.Contains(query.Error(), "VALIDATION_FAILED: run ") || strings.Contains(query.Error(), "query.") {
		t.Fatal(query)
	}
	kept := explain(&app.ValidationError{Fields: []app.FieldError{{Location: "environment", Message: "环境的 id 在 get_board 的 environments 里"}}})
	if !strings.Contains(kept.Error(), "VALIDATION_FAILED: environment ") {
		t.Fatal(kept)
	}
	for _, err := range []error{app.ErrNotFound, app.ErrConflict, app.ErrRateLimited} {
		got := explain(err)
		if strings.HasSuffix(got.Error(), ".") {
			t.Fatalf("error string ends with punctuation: %q", got)
		}
	}
}
