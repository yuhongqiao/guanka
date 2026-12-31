package domain

import (
	"strconv"
	"strings"
	"time"
)

// Case statuses, run statuses, and results match the test_case, test_run, and
// test_run_case columns. Rules are 模块设计 §8.

type CaseStatus string

const (
	CaseActive   CaseStatus = "active"
	CaseObsolete CaseStatus = "obsolete"
)

type RunStatus string

const (
	RunNotStarted RunStatus = "not_started"
	RunInProgress RunStatus = "in_progress"
	RunCompleted  RunStatus = "completed"
)

type RunResult string

const (
	ResultPending RunResult = "pending"
	ResultPass    RunResult = "pass"
	ResultFail    RunResult = "fail"
	ResultBlocked RunResult = "blocked"
	ResultSkipped RunResult = "skipped"
)

// CanWriteTest is rule 1. Writing a case, opening a run, and recording a result
// are the same permission as claiming a task: a manager, a developer, a tester,
// or an AI in one of those roles.
func CanWriteTest(role Role, agent bool) *Violation {
	return Allow(role, agent, false, ActionWorkTask)
}

// CanAddCase is rule 2. A completed run takes nothing more, and an obsolete
// case is not added to a new run.
func CanAddCase(run RunStatus, status CaseStatus) *Violation {
	if run == RunCompleted {
		return &Violation{Code: CodeStatusNotAllowed, Message: "a completed run takes no more cases"}
	}
	if status != CaseActive {
		return &Violation{Code: CodeStatusNotAllowed, Message: "an obsolete case cannot be added"}
	}
	return nil
}

// CanRecordResult is rule 3. The result is pass, fail, blocked, or skipped.
// A failure needs the actual outcome, because that text is copied onto the bug.
func CanRecordResult(run RunStatus, result, actual string) *Violation {
	if run == RunCompleted {
		return &Violation{Code: CodeStatusNotAllowed, Message: "a completed run is frozen"}
	}
	switch RunResult(result) {
	case ResultPass, ResultBlocked, ResultSkipped:
		return nil
	case ResultFail:
		if strings.TrimSpace(actual) == "" {
			return &Violation{Code: CodeReasonRequired, Message: "a failed result needs the actual outcome"}
		}
		return nil
	default:
		return &Violation{Code: CodeStatusNotAllowed, Message: "choose pass, fail, blocked, or skipped"}
	}
}

// CanCompleteRun is rule 5. Every case in the run needs a result, and a run
// with no cases is not finished.
func CanCompleteRun(run RunStatus, total, pending int) *Violation {
	if run == RunCompleted {
		return &Violation{Code: CodeStatusNotAllowed, Message: "this run is already completed"}
	}
	if total == 0 || pending > 0 {
		return &Violation{Code: CodeResultsIncomplete, Message: "every case needs a result before the run can be completed"}
	}
	return nil
}

const (
	// CoverageNone means the requirement has no active case.
	CoverageNone = "none"
	// CoverageNotRun means some active cases have no result in this version.
	CoverageNotRun = "not_run"
)

// TestCoverageGap is the testing-gate reminder. active is the number of cases
// that are not obsolete. notRun is how many of those have no pass, fail,
// blocked, or skipped result in a test run of this version. An empty kind
// means every active case was executed. The reminder does not block the gate.
func TestCoverageGap(active, notRun int) (kind string, count int) {
	if active <= 0 {
		return CoverageNone, 0
	}
	if notRun > 0 {
		return CoverageNotRun, notRun
	}
	return "", 0
}

// PassRate is passed ÷ (passed + failed), as an integer percent.
// Skipped, blocked, and not-run results are not part of the rate.
// It is 0 when there is no pass and no failure.
func PassRate(passed, failed int) int {
	decided := passed + failed
	if decided <= 0 {
		return 0
	}
	return passed * 100 / decided
}

// CanFileBug is rule 3. Only a failed result files a bug, and only once.
func CanFileBug(result string, filed bool) *Violation {
	if RunResult(result) != ResultFail {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a failed result files a bug"}
	}
	if filed {
		return &Violation{Code: CodeStatusNotAllowed, Message: "this result already filed a bug"}
	}
	return nil
}

// NextRunStatus moves a run to in progress the first time a result is saved.
func NextRunStatus(current RunStatus) RunStatus {
	if current == RunNotStarted {
		return RunInProgress
	}
	return current
}

// Step is one case step: what to do, and what should happen.
type Step struct {
	Action   string
	Expected string
}

// FailureText is the bug body copied from a failed execution, as Chinese
// Markdown: the precondition when there is one, numbered steps with the
// expected result under each step that has one, then the actual outcome.
func FailureText(precondition string, steps []Step, actual string) string {
	var b strings.Builder
	if text := strings.TrimSpace(precondition); text != "" {
		b.WriteString("**前置条件**：")
		b.WriteString(text)
		b.WriteString("\n\n")
	}
	n := 0
	for _, step := range steps {
		action := strings.TrimSpace(step.Action)
		expected := strings.TrimSpace(step.Expected)
		if action == "" && expected == "" {
			continue
		}
		if n > 0 {
			b.WriteByte('\n')
		}
		n++
		b.WriteString(strconv.Itoa(n))
		b.WriteString(". ")
		b.WriteString(action)
		// A blank line makes the expected result its own paragraph inside the item.
		// A soft break would leave it on the same line as the step after rendering.
		if expected != "" {
			b.WriteString("\n\n   预期：")
			b.WriteString(expected)
		}
	}
	if n > 0 {
		b.WriteString("\n\n")
	}
	b.WriteString("**实际结果**：")
	b.WriteString(strings.TrimSpace(actual))
	return b.String()
}

// NeedsRetest ignores changes before the case existed. Only a later pass clears a reminder.
func NeedsRetest(created, changed, passed time.Time) bool {
	return !changed.Before(created) && !passed.After(changed)
}
