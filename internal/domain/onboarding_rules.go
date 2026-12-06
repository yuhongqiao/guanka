package domain

import "strings"

// BackfillInput is one phase a person records as already passed during onboarding.
// Earlier holds the phases before this one. A phase recorded in the same batch
// counts after the caller has applied it.
type BackfillInput struct {
	Onboarding bool
	Agent      bool
	From       Status
	Earlier    []Status
	Evidence   string
	PassedOn   string
	Today      string
}

// CanBackfill reports whether this phase may be marked passed without a review.
// Only a person can do it, only while the project is in onboarding, and only
// for a phase that has not already been closed. The evidence and the real pass
// date are both required. The date is YYYY-MM-DD and is not after today.
func CanBackfill(in BackfillInput) *Violation {
	if in.Agent {
		return forbidden("only a person can record a phase that already passed")
	}
	if !in.Onboarding {
		return &Violation{Code: CodeOnboardingClosed, Message: "onboarding has ended"}
	}
	if strings.TrimSpace(in.Evidence) == "" {
		return &Violation{Code: CodeEvidenceRequired, Message: "recording a passed phase needs the evidence"}
	}
	if strings.TrimSpace(in.PassedOn) == "" {
		return &Violation{Code: CodeEvidenceRequired, Message: "recording a passed phase needs the date it passed"}
	}
	if in.Today != "" && in.PassedOn > in.Today {
		return &Violation{Code: CodeStatusNotAllowed, Message: "the pass date is after today"}
	}
	if in.From != StatusNotStarted && in.From != StatusInProgress {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a not-started or in-progress phase can be recorded as already passed"}
	}
	for _, earlier := range in.Earlier {
		if earlier != StatusPassed && earlier != StatusSkipped {
			return &Violation{Code: CodePreviousPhaseNotPassed, Message: "earlier phases must already be passed or skipped"}
		}
	}
	return nil
}

// CanFinishOnboarding reports whether the onboarding window may be closed.
func CanFinishOnboarding(onboarding, agent bool) *Violation {
	if agent {
		return forbidden("only a person can end onboarding")
	}
	if !onboarding {
		return &Violation{Code: CodeOnboardingClosed, Message: "onboarding has already ended"}
	}
	return nil
}
