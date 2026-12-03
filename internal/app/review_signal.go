package app

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// missingAcceptance reports a requirement or testing review whose requirement
// has no acceptance lines. Other phases do not ask for them on the review.
func missingAcceptance(phase, acceptance string) bool {
	if phase != string(domain.PhaseRequirement) && phase != string(domain.PhaseTesting) {
		return false
	}
	return len(domain.AcceptanceLines(acceptance)) == 0
}

type coveredReview struct {
	id        uuid.UUID
	versionID uuid.UUID
	phase     string
	status    string
	createdAt time.Time
	updatedAt time.Time
	reqs      []uuid.UUID
}

func groupCoverage(rows []storedb.ListReviewCoverageRow) []coveredReview {
	var out []coveredReview
	for _, row := range rows {
		if len(out) == 0 || out[len(out)-1].id != row.ReviewID {
			out = append(out, coveredReview{
				id: row.ReviewID, versionID: row.VersionID, phase: row.Phase, status: row.Status,
				createdAt: row.CreatedAt, updatedAt: row.UpdatedAt,
			})
		}
		last := &out[len(out)-1]
		last.reqs = append(last.reqs, row.RequirementID)
	}
	return out
}

func covers(review coveredReview, requirement uuid.UUID) bool {
	for _, id := range review.reqs {
		if id == requirement {
			return true
		}
	}
	return false
}

func overlaps(left, right []uuid.UUID) bool {
	for _, id := range left {
		if covers(coveredReview{reqs: right}, id) {
			return true
		}
	}
	return false
}

// reviewBefore reports whether left was opened before right. Equal timestamps
// use the id so the order stays stable.
func reviewBefore(leftCreated time.Time, leftID uuid.UUID, rightCreated time.Time, rightID uuid.UUID) bool {
	if leftCreated.Before(rightCreated) {
		return true
	}
	if leftCreated.After(rightCreated) {
		return false
	}
	return leftID.String() < rightID.String()
}

func (s *Service) loadCoverage(ctx context.Context, q *storedb.Queries, projectID uuid.UUID) ([]coveredReview, map[uuid.UUID][]string, map[uuid.UUID]time.Time, error) {
	rows, err := q.ListReviewCoverage(ctx, projectID)
	if err != nil {
		return nil, nil, nil, err
	}
	votes, err := q.ListRejectVotes(ctx, projectID)
	if err != nil {
		return nil, nil, nil, err
	}
	comments := map[uuid.UUID][]string{}
	lastVote := map[uuid.UUID]time.Time{}
	for _, vote := range votes {
		comments[vote.ReviewID] = append(comments[vote.ReviewID], vote.VoterName+"："+strings.TrimSpace(vote.Comment))
		if vote.VotedAt.After(lastVote[vote.ReviewID]) {
			lastVote[vote.ReviewID] = vote.VotedAt
		}
	}
	return groupCoverage(rows), comments, lastVote, nil
}

// rejectionFor is the latest non-withdrawn review of this requirement and phase
// when that review was rejected. A newer request, even a pending one, hides it.
func (s *Service) rejectionFor(links []coveredReview, comments map[uuid.UUID][]string, lastVote map[uuid.UUID]time.Time, requirement uuid.UUID, phase string) *Rejection {
	var latest *coveredReview
	for i := range links {
		link := &links[i]
		if link.phase != phase || link.status == "withdrawn" || !covers(*link, requirement) {
			continue
		}
		if latest == nil || reviewBefore(latest.createdAt, latest.id, link.createdAt, link.id) {
			latest = link
		}
	}
	if latest == nil || latest.status != string(domain.OutcomeRejected) {
		return nil
	}
	when := latest.updatedAt
	if when.IsZero() {
		when = lastVote[latest.id]
	}
	date := ""
	if !when.IsZero() {
		date = when.In(s.Now().Location()).Format("2006-01-02")
	}
	lines := comments[latest.id]
	if lines == nil {
		lines = []string{}
	}
	return &Rejection{ReviewID: latest.id, Phase: latest.phase, Date: date, Comments: lines}
}

func inProgressPhase(phases []string) string {
	all := domain.AllPhases()
	for i, status := range phases {
		if i < len(all) && status == string(domain.StatusInProgress) {
			return string(all[i])
		}
	}
	return ""
}

func (s *Service) reviewNeighbors(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, row storedb.Review, reqs []uuid.UUID) (*ReviewNeighbor, *ReviewNeighbor, error) {
	links, _, _, err := s.loadCoverage(ctx, q, projectID)
	if err != nil {
		return nil, nil, err
	}
	var previous, next *coveredReview
	for i := range links {
		link := &links[i]
		if link.id == row.ID || link.versionID != row.VersionID || link.phase != row.Phase || link.status == "withdrawn" {
			continue
		}
		if !overlaps(link.reqs, reqs) {
			continue
		}
		if reviewBefore(link.createdAt, link.id, row.CreatedAt, row.ID) {
			if previous == nil || reviewBefore(previous.createdAt, previous.id, link.createdAt, link.id) {
				previous = link
			}
			continue
		}
		if next == nil || reviewBefore(link.createdAt, link.id, next.createdAt, next.id) {
			next = link
		}
	}
	return neighborOf(previous), neighborOf(next), nil
}

func neighborOf(link *coveredReview) *ReviewNeighbor {
	if link == nil {
		return nil
	}
	return &ReviewNeighbor{ID: link.id, Status: link.status, CreatedAt: link.createdAt}
}
