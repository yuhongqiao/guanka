package domain

import "strings"

// HasApprovers refuses a review request when the phase has nobody who can vote.
// That case is NO_APPROVER, not REVIEW_SCOPE_NOT_READY: a new project usually
// has no approver yet, and the client has to say so on its own.
func HasApprovers(count int) *Violation {
	if count > 0 {
		return nil
	}
	return &Violation{Code: CodeNoApprover, Message: "this phase has no approver"}
}

// ReviewItemReady is the per-requirement check before a review is stored.
// code is the requirement code, written into Details so the client can name it.
// sameVersion is false when the requirement belongs to another version.
func ReviewItemReady(code string, sameVersion bool, phase Status) *Violation {
	if !sameVersion {
		return &Violation{
			Code:    CodeReviewScopeNotReady,
			Message: "every requirement must belong to the same version",
			Details: []Detail{{Location: code, Message: "mixed_version"}},
		}
	}
	if phase != StatusInProgress {
		return &Violation{
			Code:    CodeReviewScopeNotReady,
			Message: "this requirement is not in progress in this phase",
			Details: []Detail{{Location: code, Message: "phase_not_in_progress"}},
		}
	}
	return nil
}

// RejectNeedsComment refuses a rejection that does not say what to change.
// The detail location is the comment field, so the page can show it there.
func RejectNeedsComment(conclusion VoteConclusion, comment string) *Violation {
	if conclusion != VoteReject || strings.TrimSpace(comment) != "" {
		return nil
	}
	return &Violation{
		Code:    CodeReasonRequired,
		Message: "a rejection needs a comment so the applicant knows what to change",
		Details: []Detail{{Location: "body.comment", Message: "required"}},
	}
}

// CanCastVote refuses a ballot from someone who is not a current approver.
func CanCastVote(approver bool) *Violation {
	if approver {
		return nil
	}
	return &Violation{Code: CodeNotAnApprover, Message: "only an approver for this phase can accept or reject it"}
}

// CanWithdrawReview decides who may take a waiting review back.
// applicant is the human who asked, owner is the human responsible for the AI that asked,
// and humanManager is a project manager who is not an AI.
func CanWithdrawReview(status string, applicant, owner, humanManager bool) *Violation {
	if status != string(OutcomePending) {
		return &Violation{Code: CodeStatusNotAllowed, Message: "only a review that is waiting can be withdrawn"}
	}
	if applicant || owner || humanManager {
		return nil
	}
	return &Violation{Code: CodeForbidden, Message: "only the applicant, the agent's owner or a project manager can withdraw this review"}
}

// PassRule is how a phase turns votes into one conclusion. It is stored on phase_config.
type PassRule string

const (
	PassAll PassRule = "all" // 全部通过才算通过
	PassAny PassRule = "any" // 任一通过即可
)

// Valid reports whether r is a known pass rule.
func (r PassRule) Valid() bool { return r == PassAll || r == PassAny }

// VoteConclusion is one approver's answer. Empty and pending both mean "not voted yet".
type VoteConclusion string

const (
	VotePending     VoteConclusion = "pending"
	VotePass        VoteConclusion = "pass"
	VoteConditional VoteConclusion = "conditional"
	VoteReject      VoteConclusion = "reject"
)

// Outcome is the review's conclusion so far. Pending means the pass rule is not satisfied yet.
type Outcome string

const (
	OutcomePending     Outcome = "pending"
	OutcomePassed      Outcome = "passed"
	OutcomeConditional Outcome = "conditional"
	OutcomeRejected    Outcome = "rejected"
)

// Vote is one approver's ballot. The caller passes every configured approver;
// someone who has not voted is pending. Deadline is the calendar date the caller
// already accepted; this package only checks that a conditional vote has one.
type Vote struct {
	Conclusion VoteConclusion
	Issues     string
	Deadline   string
}

// Conclude applies the phase pass rule.
// Any reject wins, including when other people have not voted.
// A conditional vote without remaining issues and a deadline is refused before a
// conclusion is calculated, so a bad ballot cannot be stored as a result.
// With no votes yet the outcome is pending for both rules: an empty "all" is not a pass.
func Conclude(rule PassRule, votes []Vote) (Outcome, *Violation) {
	if !rule.Valid() {
		return "", &Violation{Code: CodeStatusNotAllowed, Message: "unknown pass rule"}
	}
	var passed, conditional, rejected, pending int
	for _, vote := range votes {
		switch vote.Conclusion {
		case "", VotePending:
			pending++
		case VotePass:
			passed++
		case VoteReject:
			rejected++
		case VoteConditional:
			if strings.TrimSpace(vote.Issues) == "" || strings.TrimSpace(vote.Deadline) == "" {
				return "", &Violation{
					Code:    CodeConditionalIncomplete,
					Message: "a conditional pass needs the remaining issues and a deadline",
				}
			}
			conditional++
		default:
			return "", &Violation{Code: CodeStatusNotAllowed, Message: "unknown vote"}
		}
	}
	if rejected > 0 {
		return OutcomeRejected, nil
	}
	switch rule {
	case PassAny:
		if passed > 0 {
			return OutcomePassed, nil
		}
		// Someone may still pass or reject. A conditional result waits until every approver has voted.
		if pending > 0 || conditional == 0 {
			return OutcomePending, nil
		}
		return OutcomeConditional, nil
	case PassAll:
		if pending > 0 || passed+conditional == 0 {
			return OutcomePending, nil
		}
		if conditional > 0 {
			return OutcomeConditional, nil
		}
		return OutcomePassed, nil
	default:
		return "", &Violation{Code: CodeStatusNotAllowed, Message: "unknown pass rule"}
	}
}
