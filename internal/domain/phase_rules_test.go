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

func TestSummarizeGateLeavesOutAppendedRequirements(t *testing.T) {
	passed := StatusPassed
	open := StatusInProgress
	waiting := StatusNotStarted
	cases := []struct {
		name     string
		rows     []GateRow
		want     Status
		excluded int
	}{
		{"no rows", nil, StatusNotStarted, 0},
		{"only counted passed", []GateRow{{passed, true}, {passed, true}}, StatusPassed, 0},
		{"appended not counted keeps the gate passed", []GateRow{{passed, true}, {waiting, false}}, StatusPassed, 1},
		{"only appended stays passed", []GateRow{{waiting, false}, {open, false}}, StatusPassed, 2},
		{"a later phase still counts the appended requirement", []GateRow{{passed, true}, {waiting, true}}, StatusInProgress, 0},
		{"skipped counted and appended excluded", []GateRow{{StatusSkipped, true}, {waiting, false}}, StatusSkipped, 1},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, excluded := SummarizeGate(tt.rows)
			if got != tt.want || excluded != tt.excluded {
				t.Fatalf("got %s excluded %d, want %s excluded %d", got, excluded, tt.want, tt.excluded)
			}
		})
	}
}

func TestCountsInGate(t *testing.T) {
	exempt := []string{"requirement", "prototype", "design"}
	if CountsInGate(false, exempt, PhaseRequirement) != true {
		t.Fatal("a normal requirement always counts")
	}
	if CountsInGate(true, exempt, PhaseDesign) != false {
		t.Fatal("an appended requirement skips a gate that was already passed")
	}
	if CountsInGate(true, exempt, PhaseDevelopment) != true {
		t.Fatal("later phases still count")
	}
	if CountsInGate(true, nil, PhaseRequirement) != true {
		t.Fatal("nothing exempt counts every phase")
	}
}

func TestNextPhaseAndAutoStart(t *testing.T) {
	six := func(fill Status) []Status {
		out := make([]Status, 6)
		for i := range out {
			out[i] = fill
		}
		return out
	}
	ready := six(StatusPassed)
	ready[5] = StatusNotStarted
	if !ReleaseCanAutoStart(ready) {
		t.Fatal("release should start when earlier phases are passed")
	}
	blocked := append([]Status(nil), ready...)
	blocked[4] = StatusInProgress
	if ReleaseCanAutoStart(blocked) {
		t.Fatal("testing still open")
	}
	if ReleaseCanAutoStart(six(StatusPassed)) {
		t.Fatal("release already passed")
	}
	skipped := six(StatusSkipped)
	skipped[5] = StatusNotStarted
	if !ReleaseCanAutoStart(skipped) {
		t.Fatal("skipped earlier phases still open release")
	}
	phase, err := NextPhaseToStart(ready)
	if err != nil || phase != PhaseRelease {
		t.Fatalf("next %s %v", phase, err)
	}
	started := six(StatusPassed)
	started[4] = StatusInProgress
	started[5] = StatusNotStarted
	if _, err := NextPhaseToStart(started); codeOf(err) != CodePhaseAlreadyStarted {
		t.Fatal("current phase already started")
	}
	if _, err := NextPhaseToStart(six(StatusPassed)); codeOf(err) != CodeStatusNotAllowed {
		t.Fatal("nothing left")
	}
	if DeploymentStartsRelease(ResultSuccess, PurposeProduction) != true {
		t.Fatal("production success starts release")
	}
	for _, result := range []DeploymentResult{ResultFailed, ResultRolledBack} {
		if DeploymentStartsRelease(result, PurposeProduction) {
			t.Fatalf("%s must not start release", result)
		}
	}
	for _, purpose := range []EnvironmentPurpose{PurposeDevelopment, PurposeTest, PurposeAcceptance} {
		if DeploymentStartsRelease(ResultSuccess, purpose) {
			t.Fatalf("%s must not start release", purpose)
		}
	}
}

func TestVersionSprintClose(t *testing.T) {
	if VersionSprintClose(nil) != nil {
		t.Fatal("no active sprint")
	}
	if VersionSprintClose([]SprintLeftover{{Code: "S1"}}) != nil {
		t.Fatal("finished sprint closes with the version")
	}
	got := VersionSprintClose([]SprintLeftover{{Code: "S1", Tasks: 2, Bugs: 1}, {Code: "S2"}})
	if codeOf(got) != CodeSprintsUnfinished || got.Message != "S1: 2 tasks, 1 bugs" {
		t.Fatalf("%+v", got)
	}
	if codeOf(VersionHasUnfinished(nil)) != "" {
		t.Fatal("empty")
	}
	unfinished := VersionHasUnfinished([]UnfinishedRequirement{{
		Code: "REQ-003", Name: "收银", Phase: PhaseTesting, Status: StatusBlocked,
	}})
	if codeOf(unfinished) != CodeVersionHasUnfinished || unfinished.Message != "REQ-003 testing blocked" {
		t.Fatalf("unfinished %v", unfinished)
	}
	if len(unfinished.Details) != 1 || unfinished.Details[0].Location != "REQ-003" || unfinished.Details[0].Message != "收银|testing|blocked" {
		t.Fatalf("details %+v", unfinished.Details)
	}
	if RequirementSettled([]Status{StatusPassed, StatusPassed, StatusPassed, StatusPassed, StatusPassed, StatusSkipped}) != true {
		t.Fatal("settled")
	}
	if RequirementSettled([]Status{StatusPassed, StatusBlocked, StatusNotStarted, StatusNotStarted, StatusNotStarted, StatusNotStarted}) {
		t.Fatal("blocked is unfinished")
	}
	both := VersionSprintClose([]SprintLeftover{{Code: "S1", Tasks: 1}, {Code: "S2", Bugs: 3}})
	if both.Message != "S1: 1 tasks, 0 bugs; S2: 0 tasks, 3 bugs" {
		t.Fatalf("%s", both.Message)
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

func TestQuickIteration(t *testing.T) {
	n, w, s, p := StatusNotStarted, StatusInProgress, StatusSkipped, StatusPassed
	for _, tc := range []struct {
		name   string
		states []Status
		task   int
		target Phase
		block  string
	}{
		{"new", []Status{w, n, n, n, n, n}, -1, PhaseDevelopment, ""},
		{"keep settled gates", []Status{p, s, w, n, n, n}, -1, PhaseDevelopment, ""},
		{"already working", []Status{w, n, n, w, n, n}, 3, PhaseDevelopment, ""},
		{"handoff", []Status{s, s, s, w, n, n}, -1, PhaseTesting, ""},
		{"earlier task", []Status{w, n, n, n, n, n}, 1, PhaseDevelopment, "tasks"},
		{"development task", []Status{s, s, s, w, n, n}, 3, PhaseTesting, "tasks"},
		{"waiting review", []Status{StatusPendingReview, n, n, n, n, n}, -1, PhaseDevelopment, "pending_review"},
		{"blocked target", []Status{w, n, n, StatusBlocked, n, n}, -1, PhaseDevelopment, "blocked"},
		{"settled target", []Status{w, n, n, p, n, n}, -1, "", ""},
		{"testing", []Status{s, s, s, s, w, n}, -1, "", ""},
		{"no release shortcut", []Status{p, s, s, p, p, n}, -1, "", ""},
		{"done", []Status{p, s, s, p, p, p}, -1, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tasks := make([]int64, 6)
			if tc.task >= 0 {
				tasks[tc.task] = 1
			}
			if phase, reason := QuickIteration(tc.states, tasks); phase != tc.target || reason != tc.block {
				t.Fatalf("got %s %q", phase, reason)
			}
		})
	}
}
