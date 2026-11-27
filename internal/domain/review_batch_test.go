package domain

import "testing"

func TestGateFromEarlier(t *testing.T) {
	tests := []struct {
		name    string
		earlier []Status
		want    Status
		has     bool
	}{
		{name: "first phase", earlier: nil, has: false},
		{name: "previous passed", earlier: []Status{StatusPassed}, want: StatusPassed, has: true},
		{name: "previous skipped", earlier: []Status{StatusSkipped}, want: StatusPassed, has: true},
		{name: "still in progress", earlier: []Status{StatusInProgress, StatusSkipped}, want: StatusInProgress, has: true},
		{name: "blocked earlier", earlier: []Status{StatusPassed, StatusBlocked}, want: StatusBlocked, has: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GateFromEarlier(tt.earlier, false)
			if got.HasPrevious != tt.has || (tt.has && got.Previous != tt.want) {
				t.Fatalf("gate = %+v", got)
			}
		})
	}
}

func TestCanCloseVersion(t *testing.T) {
	if CanCloseVersion(0) != nil {
		t.Fatal("no waiting review should close")
	}
	if codeOf(CanCloseVersion(1)) != CodeStatusNotAllowed {
		t.Fatal("a waiting review blocks close")
	}
}

func TestCanRestoreAgent(t *testing.T) {
	if CanRestoreAgent("human", true, false) != nil {
		t.Fatal("people are not revoked tokens")
	}
	if CanRestoreAgent("agent", false, false) != nil {
		t.Fatal("disabling a revoked agent is not a restore")
	}
	if CanRestoreAgent("agent", true, true) != nil {
		t.Fatal("an enabled token may stay active")
	}
	if codeOf(CanRestoreAgent("agent", true, false)) != CodeStatusNotAllowed {
		t.Fatal("a revoked agent cannot be restored")
	}
}

func TestReviewRequestAndWithdraw(t *testing.T) {
	if codeOf(HasApprovers(0)) != CodeReviewScopeNotReady {
		t.Fatal("no approver")
	}
	if HasApprovers(1) != nil {
		t.Fatal("one approver is enough to ask")
	}
	if codeOf(ReviewItemReady(false, StatusInProgress)) != CodeReviewScopeNotReady {
		t.Fatal("wrong version")
	}
	if codeOf(ReviewItemReady(true, StatusNotStarted)) != CodeReviewScopeNotReady {
		t.Fatal("not in progress")
	}
	if ReviewItemReady(true, StatusInProgress) != nil {
		t.Fatal("ready item")
	}
	if codeOf(CanCastVote(false)) != CodeNotAnApprover {
		t.Fatal("not an approver")
	}
	if CanCastVote(true) != nil {
		t.Fatal("approver may vote")
	}
	if codeOf(CanWithdrawReview("passed", true, false, false)) != CodeStatusNotAllowed {
		t.Fatal("finished review")
	}
	if codeOf(CanWithdrawReview("pending", false, false, false)) != CodeForbidden {
		t.Fatal("stranger")
	}
	if CanWithdrawReview("pending", false, true, false) != nil {
		t.Fatal("owner")
	}
}

func TestLinks(t *testing.T) {
	if !AcceptArtifactLink("https://example.com/a") || !AcceptArtifactLink("HTTP://example.com") {
		t.Fatal("http(s) links")
	}
	if AcceptArtifactLink("javascript:alert(1)") || AcceptArtifactLink("docs/a.md") {
		t.Fatal("artifact links are only http(s)")
	}
	if !AcceptDocPath("") || !AcceptDocPath("docs/1_需求/REQ-001.md") {
		t.Fatal("relative doc paths")
	}
	if AcceptDocPath("javascript:alert(1)") || AcceptDocPath("//evil.example") {
		t.Fatal("doc path schemes")
	}
}
