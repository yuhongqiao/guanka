package domain

import "testing"

func TestConclude(t *testing.T) {
	okConditional := Vote{Conclusion: VoteConditional, Issues: "补接口字段", Deadline: "2026-12-01"}
	tests := []struct {
		name    string
		rule    PassRule
		votes   []Vote
		want    Outcome
		wantErr RuleCode
	}{
		{name: "no votes yet is not a pass", rule: PassAll, want: OutcomePending},
		{name: "any with no votes waits", rule: PassAny, want: OutcomePending},
		{
			name:  "all passed",
			rule:  PassAll,
			votes: []Vote{{Conclusion: VotePass}, {Conclusion: VotePass}},
			want:  OutcomePassed,
		},
		{
			name:  "all waits for the last approver",
			rule:  PassAll,
			votes: []Vote{{Conclusion: VotePass}, {Conclusion: VotePending}},
			want:  OutcomePending,
		},
		{
			name:  "all with one conditional",
			rule:  PassAll,
			votes: []Vote{{Conclusion: VotePass}, okConditional},
			want:  OutcomeConditional,
		},
		{
			name:  "reject wins before everyone has voted",
			rule:  PassAll,
			votes: []Vote{{Conclusion: VotePass}, {Conclusion: VoteReject}, {Conclusion: VotePending}},
			want:  OutcomeRejected,
		},
		{
			name:  "any passes on the first pass",
			rule:  PassAny,
			votes: []Vote{{Conclusion: VotePass}, {Conclusion: VotePending}},
			want:  OutcomePassed,
		},
		{
			name:  "a pass beats a conditional under any",
			rule:  PassAny,
			votes: []Vote{okConditional, {Conclusion: VotePass}},
			want:  OutcomePassed,
		},
		{
			name:  "any waits while a conditional could still become a pass",
			rule:  PassAny,
			votes: []Vote{okConditional, {Conclusion: VotePending}},
			want:  OutcomePending,
		},
		{
			name:  "any is conditional once nobody can still pass",
			rule:  PassAny,
			votes: []Vote{okConditional, okConditional},
			want:  OutcomeConditional,
		},
		{
			name:  "reject beats pass",
			rule:  PassAny,
			votes: []Vote{{Conclusion: VotePass}, {Conclusion: VoteReject}},
			want:  OutcomeRejected,
		},
		{
			name:    "conditional without issues",
			rule:    PassAll,
			votes:   []Vote{{Conclusion: VoteConditional, Issues: "  ", Deadline: "2026-12-01"}},
			wantErr: CodeConditionalIncomplete,
		},
		{
			name:    "conditional without deadline",
			rule:    PassAll,
			votes:   []Vote{{Conclusion: VoteConditional, Issues: "补字段", Deadline: ""}},
			wantErr: CodeConditionalIncomplete,
		},
		{
			name:    "bad conditional is refused even when someone rejected",
			rule:    PassAny,
			votes:   []Vote{{Conclusion: VoteConditional, Issues: "", Deadline: ""}, {Conclusion: VoteReject}},
			wantErr: CodeConditionalIncomplete,
		},
		{name: "unknown rule", rule: "majority", votes: []Vote{{Conclusion: VotePass}}, wantErr: CodeStatusNotAllowed},
		{
			name:    "unknown vote",
			rule:    PassAll,
			votes:   []Vote{{Conclusion: "abstain"}},
			wantErr: CodeStatusNotAllowed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Conclude(tt.rule, tt.votes)
			if codeOf(err) != tt.wantErr {
				t.Fatalf("error = %s, want %s", codeOf(err), tt.wantErr)
			}
			if tt.wantErr != "" {
				if got != "" {
					t.Fatalf("outcome = %s, want none when the ballot is invalid", got)
				}
				return
			}
			if got != tt.want {
				t.Fatalf("outcome = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestRejectNeedsComment(t *testing.T) {
	tests := []struct {
		name       string
		conclusion VoteConclusion
		comment    string
		want       RuleCode
	}{
		{name: "pass without a comment", conclusion: VotePass},
		{name: "conditional without a comment", conclusion: VoteConditional},
		{name: "pending without a comment", conclusion: VotePending},
		{name: "reject with a comment", conclusion: VoteReject, comment: "验收标准写不清"},
		{name: "reject with only spaces", conclusion: VoteReject, comment: " \n", want: CodeReasonRequired},
		{name: "reject without a comment", conclusion: VoteReject, want: CodeReasonRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RejectNeedsComment(tt.conclusion, tt.comment)
			if codeOf(got) != tt.want {
				t.Fatalf("code = %s, want %s", codeOf(got), tt.want)
			}
			if tt.want == "" {
				return
			}
			if len(got.Details) != 1 || got.Details[0].Location != "body.comment" {
				t.Fatalf("details = %+v", got.Details)
			}
		})
	}
}

func TestConditionalIncompleteIsNotAPermissionError(t *testing.T) {
	_, err := Conclude(PassAll, []Vote{{Conclusion: VoteConditional}})
	if err == nil || err.IsPermission() {
		t.Fatalf("got %#v, want a state violation", err)
	}
}
