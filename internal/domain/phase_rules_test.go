package domain

import "testing"

func TestPreviousPhaseAllowsWork(t *testing.T) {
	tests := []struct {
		name    string
		gate    Gate
		force   bool
		manager bool
		agent   bool
		reason  string
		want    RuleCode
	}{
		{name: "requirement phase has no previous", gate: Gate{}, want: ""},
		{name: "previous passed", gate: Gate{HasPrevious: true, Previous: StatusPassed}, want: ""},
		{name: "previous skipped", gate: Gate{HasPrevious: true, Previous: StatusSkipped}, want: ""},
		{name: "previous in progress", gate: Gate{HasPrevious: true, Previous: StatusInProgress}, want: CodePreviousPhaseNotPassed},
		{name: "previous not started", gate: Gate{HasPrevious: true, Previous: StatusNotStarted}, want: CodePreviousPhaseNotPassed},
		{name: "previous pending review", gate: Gate{HasPrevious: true, Previous: StatusPendingReview}, want: CodePreviousPhaseNotPassed},
		{name: "previous blocked", gate: Gate{HasPrevious: true, Previous: StatusBlocked}, want: CodePreviousPhaseNotPassed},
		{name: "previous unknown", gate: Gate{HasPrevious: true, Previous: "nope"}, want: CodePreviousPhaseNotPassed},
		{
			name:    "force by manager with reason",
			gate:    Gate{HasPrevious: true, Previous: StatusInProgress},
			force:   true,
			manager: true,
			reason:  "客户要求先做原型",
			want:    "",
		},
		{
			name:    "force without reason",
			gate:    Gate{HasPrevious: true, Previous: StatusNotStarted},
			force:   true,
			manager: true,
			reason:  "   ",
			want:    CodeReasonRequired,
		},
		{
			name:    "force by someone who is not the manager",
			gate:    Gate{HasPrevious: true, Previous: StatusNotStarted},
			force:   true,
			manager: false,
			reason:  "because",
			want:    CodeForbidden,
		},
		{
			name:    "agent cannot force even as project manager",
			gate:    Gate{HasPrevious: true, Previous: StatusNotStarted},
			force:   true,
			manager: true,
			agent:   true,
			reason:  "because",
			want:    CodeForbidden,
		},
		{
			name:    "agent may start when the previous phase already passed",
			gate:    Gate{HasPrevious: true, Previous: StatusPassed},
			manager: true,
			agent:   true,
			want:    "",
		},
		{
			name:    "already allowed, so a force flag adds nothing",
			gate:    Gate{HasPrevious: true, Previous: StatusPassed},
			force:   true,
			manager: false,
			reason:  "",
			want:    "",
		},
		{
			name: "already force-opened",
			gate: Gate{HasPrevious: true, Previous: StatusNotStarted, ForcedOpen: true},
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, fn := range []struct {
				name string
				call func() *Violation
			}{
				{"start", func() *Violation {
					return CanStartPhase(StatusNotStarted, tt.gate, tt.force, tt.manager, tt.agent, tt.reason)
				}},
				{"task", func() *Violation { return CanCreateTask(tt.gate, tt.force, tt.manager, tt.agent, tt.reason) }},
			} {
				if got := codeOf(fn.call()); got != tt.want {
					t.Errorf("%s = %s, want %s", fn.name, got, tt.want)
				}
			}
		})
	}
}

func TestPassedComesOnlyFromReview(t *testing.T) {
	if got := codeOf(CanMarkPassed(StatusPendingReview, true)); got != "" {
		t.Fatalf("pending review, from review = %s", got)
	}
	if got := codeOf(CanMarkPassed(StatusPendingReview, false)); got != CodeStatusNotAllowed {
		t.Fatalf("direct edit = %s, want %s", got, CodeStatusNotAllowed)
	}
	for _, from := range []Status{StatusNotStarted, StatusInProgress, StatusPassed, StatusBlocked, StatusSkipped} {
		if got := codeOf(CanMarkPassed(from, true)); got != CodeStatusNotAllowed {
			t.Errorf("from %s = %s, want %s", from, got, CodeStatusNotAllowed)
		}
	}
}

func TestStartOnlyFromNotStarted(t *testing.T) {
	gate := Gate{HasPrevious: true, Previous: StatusPassed}
	for _, from := range []Status{StatusInProgress, StatusPendingReview, StatusPassed, StatusBlocked, StatusSkipped} {
		if got := codeOf(CanStartPhase(from, gate, false, true, false, "")); got != CodeStatusNotAllowed {
			t.Errorf("start from %s = %s, want %s", from, got, CodeStatusNotAllowed)
		}
	}
}

func TestSkipNeedsAManagerAndAReason(t *testing.T) {
	tests := []struct {
		name    string
		from    Status
		open    int
		manager bool
		agent   bool
		reason  string
		want    RuleCode
	}{
		{name: "manager skips not started", from: StatusNotStarted, manager: true, reason: "本版不做原型", want: ""},
		{name: "manager skips in progress", from: StatusInProgress, manager: true, reason: "改做别的", want: ""},
		{name: "open tasks block the skip", from: StatusInProgress, manager: true, reason: "跳过", open: 1, want: CodeStatusNotAllowed},
		{name: "blank reason", from: StatusNotStarted, manager: true, reason: " ", want: CodeReasonRequired},
		{name: "not the manager", from: StatusNotStarted, manager: false, reason: "跳过", want: CodeForbidden},
		{name: "agent manager cannot skip", from: StatusNotStarted, manager: true, agent: true, reason: "跳过", want: CodeForbidden},
		{name: "already passed", from: StatusPassed, manager: true, reason: "跳过", want: CodeStatusNotAllowed},
		{name: "blocked", from: StatusBlocked, manager: true, reason: "跳过", want: CodeStatusNotAllowed},
		{name: "pending review", from: StatusPendingReview, manager: true, reason: "跳过", want: CodeStatusNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := codeOf(CanSkip(tt.from, tt.open, tt.manager, tt.agent, tt.reason)); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestBlockNeedsABlockerAndUnblockRestoresTheOldStatus(t *testing.T) {
	open := []Status{StatusNotStarted, StatusInProgress}
	for _, from := range open {
		if got := codeOf(CanBlock(from, "blocker-1")); got != "" {
			t.Errorf("block %s = %s", from, got)
		}
		restored, err := RestoreStatus(from)
		if err != nil || restored != from {
			t.Errorf("restore %s = %s, %v", from, restored, err)
		}
	}
	// Pending review must be withdrawn or rejected before the phase can be blocked.
	closed := []Status{StatusPendingReview, StatusPassed, StatusSkipped, StatusBlocked, "nope"}
	for _, from := range closed {
		if got := codeOf(CanBlock(from, "blocker-1")); got != CodeStatusNotAllowed {
			t.Errorf("block %s = %s, want %s", from, got, CodeStatusNotAllowed)
		}
	}
	if got := codeOf(CanBlock(StatusInProgress, "  ")); got != CodeBlockerRequired {
		t.Fatalf("missing blocker = %s", got)
	}
	for _, saved := range []Status{StatusPendingReview, StatusPassed, StatusSkipped, StatusBlocked, ""} {
		if _, err := RestoreStatus(saved); codeOf(err) != CodeStatusNotAllowed {
			t.Errorf("restore %s = %v", saved, err)
		}
	}
}

func TestSummarizePhase(t *testing.T) {
	tests := []struct {
		name     string
		statuses []Status
		want     Status
	}{
		{name: "empty", want: StatusNotStarted},
		{name: "all skipped", statuses: []Status{StatusSkipped, StatusSkipped}, want: StatusSkipped},
		{name: "one skipped", statuses: []Status{StatusSkipped}, want: StatusSkipped},
		{name: "all passed", statuses: []Status{StatusPassed, StatusPassed}, want: StatusPassed},
		{name: "passed and skipped", statuses: []Status{StatusPassed, StatusSkipped}, want: StatusPassed},
		{name: "pending review", statuses: []Status{StatusPassed, StatusPendingReview, StatusSkipped}, want: StatusPendingReview},
		{name: "pending review beats in progress", statuses: []Status{StatusInProgress, StatusPendingReview}, want: StatusPendingReview},
		{name: "pending review and blocked", statuses: []Status{StatusPendingReview, StatusBlocked}, want: StatusPendingReview},
		{name: "one in progress", statuses: []Status{StatusPassed, StatusInProgress}, want: StatusInProgress},
		{name: "in progress and not started", statuses: []Status{StatusInProgress, StatusNotStarted}, want: StatusInProgress},
		{name: "in progress and blocked", statuses: []Status{StatusInProgress, StatusBlocked}, want: StatusInProgress},
		{name: "not started among passed", statuses: []Status{StatusPassed, StatusNotStarted}, want: StatusInProgress},
		{name: "blocked is not a gate status", statuses: []Status{StatusPassed, StatusBlocked}, want: StatusInProgress},
		{name: "all not started", statuses: []Status{StatusNotStarted, StatusNotStarted}, want: StatusNotStarted},
		{name: "not started and skipped", statuses: []Status{StatusNotStarted, StatusSkipped}, want: StatusNotStarted},
		{name: "not started and blocked", statuses: []Status{StatusNotStarted, StatusBlocked}, want: StatusNotStarted},
		{name: "only blocked", statuses: []Status{StatusBlocked}, want: StatusNotStarted},
		{name: "unknown counts as not passed", statuses: []Status{StatusPassed, "nope"}, want: StatusInProgress},
		{name: "unknown alone", statuses: []Status{"nope"}, want: StatusNotStarted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SummarizePhase(tt.statuses); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestCurrentIndexAndClosedVersion(t *testing.T) {
	idx, ok := CurrentIndex([]Status{StatusPassed, StatusSkipped, StatusInProgress, StatusNotStarted})
	if !ok || idx != 2 {
		t.Fatalf("current = %d %v", idx, ok)
	}
	if _, ok := CurrentIndex([]Status{StatusPassed, StatusSkipped}); ok {
		t.Fatal("a finished version has no current phase")
	}
	if codeOf(ClosedVersion(true)) != CodeVersionClosed {
		t.Fatal("closed")
	}
	if ClosedVersion(false) != nil {
		t.Fatal("open")
	}
}
