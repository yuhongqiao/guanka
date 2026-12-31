package domain

import (
	"strings"
	"testing"
	"time"
)

func TestTestRulesAllowAndDeny(t *testing.T) {
	cases := []struct {
		name string
		got  *Violation
		code RuleCode
	}{
		{"manager writes", CanWriteTest(RoleManager, false), ""},
		{"developer writes", CanWriteTest(RoleDeveloper, false), ""},
		{"tester writes", CanWriteTest(RoleTester, false), ""},
		{"developer agent writes", CanWriteTest(RoleDeveloper, true), ""},
		{"tester agent writes", CanWriteTest(RoleTester, true), ""},
		{"manager agent writes", CanWriteTest(RoleManager, true), ""},
		{"business writes", CanWriteTest(RoleBusiness, false), CodeForbidden},
		{"guest writes", CanWriteTest(RoleGuest, false), CodeForbidden},
		{"business agent writes", CanWriteTest(RoleBusiness, true), CodeForbidden},
		{"guest agent writes", CanWriteTest(RoleGuest, true), CodeForbidden},

		{"add an active case", CanAddCase(RunNotStarted, CaseActive), ""},
		{"add while the run is in progress", CanAddCase(RunInProgress, CaseActive), ""},
		{"add an obsolete case", CanAddCase(RunNotStarted, CaseObsolete), CodeStatusNotAllowed},
		{"add to a completed run", CanAddCase(RunCompleted, CaseActive), CodeStatusNotAllowed},

		{"record a pass", CanRecordResult(RunInProgress, "pass", ""), ""},
		{"record a skip", CanRecordResult(RunNotStarted, "skipped", ""), ""},
		{"record blocked", CanRecordResult(RunInProgress, "blocked", ""), ""},
		{"record a failure with the actual outcome", CanRecordResult(RunInProgress, "fail", "页面报错"), ""},
		{"record a failure without the actual outcome", CanRecordResult(RunInProgress, "fail", " "), CodeReasonRequired},
		{"record pending", CanRecordResult(RunInProgress, "pending", ""), CodeStatusNotAllowed},
		{"record an unknown result", CanRecordResult(RunInProgress, "later", ""), CodeStatusNotAllowed},
		{"record on a completed run", CanRecordResult(RunCompleted, "pass", ""), CodeStatusNotAllowed},

		{"complete when every case has a result", CanCompleteRun(RunInProgress, 2, 0), ""},
		{"complete with a pending case", CanCompleteRun(RunInProgress, 2, 1), CodeResultsIncomplete},
		{"complete an empty run", CanCompleteRun(RunNotStarted, 0, 0), CodeResultsIncomplete},
		{"complete again", CanCompleteRun(RunCompleted, 2, 0), CodeStatusNotAllowed},

		{"file a bug from a failure", CanFileBug("fail", false), ""},
		{"file a bug from a pass", CanFileBug("pass", false), CodeStatusNotAllowed},
		{"file a second bug", CanFileBug("fail", true), CodeStatusNotAllowed},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if tt.code == "" {
				if tt.got != nil {
					t.Fatalf("got %v", tt.got)
				}
				return
			}
			if tt.got == nil || tt.got.Code != tt.code {
				t.Fatalf("got %v, want %s", tt.got, tt.code)
			}
		})
	}
}

func TestPassRateLeavesOutSkipsBlocksAndPending(t *testing.T) {
	cases := []struct {
		name           string
		passed, failed int
		want           int
	}{
		{name: "nothing decided", want: 0},
		{name: "only failures", failed: 4, want: 0},
		{name: "only passes", passed: 3, want: 100},
		{name: "one pass and one failure", passed: 1, failed: 1, want: 50},
		{name: "one pass and two failures", passed: 1, failed: 2, want: 33},
		{name: "two passes and one failure", passed: 2, failed: 1, want: 66},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := PassRate(tt.passed, tt.failed); got != tt.want {
				t.Fatalf("PassRate(%d, %d) = %d, want %d", tt.passed, tt.failed, got, tt.want)
			}
		})
	}
}

func TestFailureTextKeepsTheStepsAndTheActualOutcome(t *testing.T) {
	text := FailureText("已登录", []Step{{Action: "打开退货页", Expected: "看到金额"}}, "页面报错")
	for _, part := range []string{"**前置条件**：已登录", "1. 打开退货页", "预期：看到金额", "**实际结果**：页面报错"} {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q in %q", part, text)
		}
	}
}

func TestFailureTextOmitsEmptyLines(t *testing.T) {
	cases := []struct {
		name         string
		precondition string
		steps        []Step
		actual       string
		want         string
		absent       []string
	}{
		{
			name:   "no precondition and an empty expected result",
			steps:  []Step{{Action: "打开页面", Expected: "  "}, {Action: "点保存", Expected: "出现成功"}},
			actual: "没有反应",
			want:   "1. 打开页面\n2. 点保存\n\n   预期：出现成功\n\n**实际结果**：没有反应",
			absent: []string{"前置条件", "预期：\n"},
		},
		{
			name:         "several steps",
			precondition: "已登录",
			steps:        []Step{{Action: "第一步", Expected: "甲"}, {Action: "第二步", Expected: "乙"}},
			actual:       "失败了",
			want:         "**前置条件**：已登录\n\n1. 第一步\n\n   预期：甲\n2. 第二步\n\n   预期：乙\n\n**实际结果**：失败了",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FailureText(tc.precondition, tc.steps, tc.actual)
			if got != tc.want {
				t.Fatalf("got %q", got)
			}
			for _, part := range tc.absent {
				if strings.Contains(got, part) {
					t.Fatalf("unexpected %q in %q", part, got)
				}
			}
		})
	}
}

func TestCoverageGapRemindsWithoutBlocking(t *testing.T) {
	kind, count := TestCoverageGap(0, 0)
	if kind != CoverageNone || count != 0 {
		t.Fatalf("none = %s %d", kind, count)
	}
	kind, count = TestCoverageGap(2, 2)
	if kind != CoverageNotRun || count != 2 {
		t.Fatalf("not run = %s %d", kind, count)
	}
	kind, count = TestCoverageGap(2, 0)
	if kind != "" || count != 0 {
		t.Fatalf("executed = %s %d", kind, count)
	}
}

func TestNextRunStatusStartsOnTheFirstResult(t *testing.T) {
	if NextRunStatus(RunNotStarted) != RunInProgress {
		t.Fatal(NextRunStatus(RunNotStarted))
	}
	if NextRunStatus(RunInProgress) != RunInProgress || NextRunStatus(RunCompleted) != RunCompleted {
		t.Fatal("later statuses stay")
	}
}

func TestNeedsRetest(t *testing.T) {
	change := time.Unix(100, 0)
	before, after := change.Add(-time.Second), change.Add(time.Second)
	for _, tc := range []struct {
		name            string
		created, passed time.Time
		want            bool
	}{
		{"new case", after, time.Time{}, false},
		{"never passed", before, time.Time{}, true},
		{"passed before change", before, before, true},
		{"not proven later", before, change, true},
		{"verified after change", before, after, false},
	} {
		if got := NeedsRetest(tc.created, change, tc.passed); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
