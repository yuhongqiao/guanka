package domain

import "strings"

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
