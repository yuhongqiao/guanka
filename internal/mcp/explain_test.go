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
	if !strings.Contains(nextStep(domain.CodeReviewScopeNotReady), "request_review") {
		t.Fatal(nextStep(domain.CodeReviewScopeNotReady))
	}
	severe := nextStep(domain.CodeOpenSevereBugs)
	if !strings.Contains(severe, "person") || !strings.Contains(severe, "request_review") {
		t.Fatal(severe)
	}
	if !strings.Contains(nextStep(domain.CodeResultsIncomplete), "record a result") {
		t.Fatal(nextStep(domain.CodeResultsIncomplete))
	}
	exists := explain(&app.AlreadyExistsError{Location: "body.code"})
	if !strings.Contains(exists.Error(), "ALREADY_EXISTS") || !strings.Contains(exists.Error(), "Next:") {
		t.Fatal(exists)
	}
	for _, err := range []error{app.ErrNotFound, app.ErrConflict, app.ErrRateLimited} {
		got := explain(err)
		if strings.HasSuffix(got.Error(), ".") {
			t.Fatalf("error string ends with punctuation: %q", got)
		}
	}
}
