package domain

import "testing"

func TestCanBackfill(t *testing.T) {
	ok := BackfillInput{
		Onboarding: true,
		From:       StatusNotStarted,
		Evidence:   "甲方 11-20 会议确认",
		PassedOn:   "2026-11-20",
		Today:      "2026-12-01",
	}
	tests := []struct {
		name string
		in   BackfillInput
		want RuleCode
	}{
		{name: "first phase with evidence and a past date", in: ok, want: ""},
		{name: "in progress can be recorded as passed", in: func() BackfillInput { n := ok; n.From = StatusInProgress; return n }(), want: ""},
		{name: "earlier phase already passed", in: func() BackfillInput {
			n := ok
			n.From = StatusNotStarted
			n.Earlier = []Status{StatusPassed}
			return n
		}(), want: ""},
		{name: "earlier phase skipped", in: func() BackfillInput {
			n := ok
			n.Earlier = []Status{StatusSkipped, StatusPassed}
			return n
		}(), want: ""},
		{name: "date is today", in: func() BackfillInput { n := ok; n.PassedOn = n.Today; return n }(), want: ""},
		{name: "agent cannot record a pass", in: func() BackfillInput { n := ok; n.Agent = true; return n }(), want: CodeForbidden},
		{name: "onboarding has ended", in: func() BackfillInput { n := ok; n.Onboarding = false; return n }(), want: CodeOnboardingClosed},
		{name: "evidence is blank", in: func() BackfillInput { n := ok; n.Evidence = "  "; return n }(), want: CodeEvidenceRequired},
		{name: "pass date is blank", in: func() BackfillInput { n := ok; n.PassedOn = ""; return n }(), want: CodeEvidenceRequired},
		{name: "pass date is after today", in: func() BackfillInput { n := ok; n.PassedOn = "2026-12-02"; return n }(), want: CodeStatusNotAllowed},
		{name: "phase is already passed", in: func() BackfillInput { n := ok; n.From = StatusPassed; return n }(), want: CodeStatusNotAllowed},
		{name: "phase is skipped", in: func() BackfillInput { n := ok; n.From = StatusSkipped; return n }(), want: CodeStatusNotAllowed},
		{name: "phase is pending review", in: func() BackfillInput { n := ok; n.From = StatusPendingReview; return n }(), want: CodeStatusNotAllowed},
		{name: "phase is blocked", in: func() BackfillInput { n := ok; n.From = StatusBlocked; return n }(), want: CodeStatusNotAllowed},
		{name: "earlier phase is not started", in: func() BackfillInput {
			n := ok
			n.Earlier = []Status{StatusNotStarted}
			return n
		}(), want: CodePreviousPhaseNotPassed},
		{name: "earlier phase is in progress", in: func() BackfillInput {
			n := ok
			n.Earlier = []Status{StatusPassed, StatusInProgress}
			return n
		}(), want: CodePreviousPhaseNotPassed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CanBackfill(tt.in)
			if tt.want == "" {
				if got != nil {
					t.Fatalf("got %s, want allow", got.Code)
				}
				return
			}
			if got == nil || got.Code != tt.want {
				t.Fatalf("got %v, want %s", got, tt.want)
			}
		})
	}
}

func TestCanFinishOnboarding(t *testing.T) {
	if got := CanFinishOnboarding(true, false); got != nil {
		t.Fatalf("a person can end onboarding: %v", got)
	}
	if got := CanFinishOnboarding(true, true); got == nil || got.Code != CodeForbidden {
		t.Fatalf("agent: %v", got)
	}
	if got := CanFinishOnboarding(false, false); got == nil || got.Code != CodeOnboardingClosed {
		t.Fatalf("already ended: %v", got)
	}
}
