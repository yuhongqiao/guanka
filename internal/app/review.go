package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// ReviewRequest asks for a phase review.
type ReviewRequest struct {
	Version   string
	Phase     string
	SelfCheck string
	Items     []ReviewRequestItem
}

// ReviewRequestItem is one requirement and the links the applicant typed.
type ReviewRequestItem struct {
	Requirement string
	Links       []string
}

// VoteInput is one approver's ballot.
type VoteInput struct {
	Conclusion string
	Comment    string
	Issues     string
	Deadline   string
	Checks     []Check
	IP         string
}

// ReviewFilter selects reviews. Mine is "waiting for me".
type ReviewFilter struct {
	Status      string
	Requirement string
	Version     string
	Phase       string
	Mine        bool
}

// RequestReview opens a review and moves the covered phases to pending review.
func (s *Service) RequestReview(ctx context.Context, actor Actor, project string, in ReviewRequest) (Review, error) {
	in.Phase = trim(in.Phase)
	in.Version = trim(in.Version)
	in.SelfCheck = trim(in.SelfCheck)
	if !domain.Phase(in.Phase).Valid() {
		return Review{}, invalid("body.phase", "unknown phase")
	}
	if len(in.Items) == 0 {
		return Review{}, invalid("body.items", "name at least one requirement")
	}
	cleaned := make([][]string, len(in.Items))
	for i, item := range in.Items {
		links, err := cleanLinks(item.Links, s.prototypeURL, i)
		if err != nil {
			return Review{}, err
		}
		cleaned[i] = links
	}
	var out Review
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionRequestReview, false); err != nil {
			return err
		}
		version, err := s.resolveVersion(ctx, q, m.Project.ID, in.Version)
		if err != nil {
			return err
		}
		locked, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: version.ID, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		if v := domain.ClosedVersion(locked.Status == "closed"); v != nil {
			return v
		}
		approvers, err := q.ListCurrentApproverIDs(ctx, storedb.ListCurrentApproverIDsParams{ProjectID: m.Project.ID, Phase: in.Phase})
		if err != nil {
			return err
		}
		if v := domain.HasApprovers(len(approvers)); v != nil {
			return v
		}
		ids := make([]uuid.UUID, 0, len(in.Items))
		codes := make([]string, 0, len(in.Items))
		phaseRows := make([]storedb.RequirementPhase, 0, len(in.Items))
		var details []domain.Detail
		for _, item := range in.Items {
			req, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: trim(item.Requirement)})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			if v := domain.CanLeaveTheBacklog(req.VersionID != nil); v != nil {
				return v
			}
			row, err := q.LockRequirementPhase(ctx, storedb.LockRequirementPhaseParams{RequirementID: req.ID, Phase: in.Phase})
			if err != nil {
				return err
			}
			if v := domain.ReviewItemReady(req.Code, deref(req.VersionID) == locked.ID, domain.Status(row.Status)); v != nil {
				details = append(details, v.Details...)
			}
			reqID := req.ID
			taskRows, err := q.ListRequirementReviewTasks(ctx, storedb.ListRequirementReviewTasksParams{RequirementID: &reqID, Phase: in.Phase})
			if err != nil {
				return err
			}
			if v := domain.TasksReadyForReview(reviewTasks(req.Code, requirementReviewRows(taskRows), false)); v != nil {
				details = append(details, v.Details...)
			}
			ids = append(ids, req.ID)
			codes = append(codes, req.Code)
			phaseRows = append(phaseRows, row)
		}
		versionRows, err := q.ListVersionReviewTasks(ctx, storedb.ListVersionReviewTasksParams{VersionID: locked.ID, Phase: in.Phase})
		if err != nil {
			return err
		}
		if v := domain.TasksReadyForReview(reviewTasks(locked.Code, versionReviewRows(versionRows), true)); v != nil {
			details = append(details, v.Details...)
		}
		if len(details) > 0 {
			return &domain.Violation{
				Code:    domain.CodeReviewScopeNotReady,
				Message: "these requirements are not ready for review",
				Details: details,
			}
		}
		if err := s.severeBugs(ctx, q, m.Project.ID, domain.Phase(in.Phase), ids); err != nil {
			return err
		}
		_, userID, agentID := actorCols(actor)
		review, err := q.InsertReview(ctx, storedb.InsertReviewParams{
			VersionID: locked.ID, Phase: in.Phase, ApplicantKind: string(actor.Kind),
			ApplicantUserID: userID, ApplicantAgentID: agentID, SelfCheck: in.SelfCheck,
		})
		if err != nil {
			return err
		}
		snaps, err := s.reviewSnapshots(ctx, q, m.Project.ID, codes)
		if err != nil {
			return err
		}
		for i, id := range ids {
			links := cleaned[i]
			raw, err := json.Marshal(links)
			if err != nil {
				return err
			}
			var snapshot []byte
			if snaps != nil {
				snapshot = snaps[i]
			}
			if err := q.InsertReviewItem(ctx, storedb.InsertReviewItemParams{
				ReviewID: review.ID, RequirementID: id, ArtifactLinks: raw, Snapshot: snapshot,
			}); err != nil {
				return err
			}
			if _, err := q.SetPhasePendingReview(ctx, storedb.SetPhasePendingReviewParams{ID: phaseRows[i].ID, PendingReviewID: &review.ID}); err != nil {
				return err
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "review.requested", ObjectType: "review", ObjectID: &review.ID, Label: reviewLabel(locked.Code, in.Phase),
			Detail: map[string]any{"phase": in.Phase, "count": len(ids)},
		}); err != nil {
			return err
		}
		if err := s.deliver(ctx, q, actor, m.Project.ID, "review.requested", reviewLabel(locked.Code, in.Phase), "reviews/"+review.ID.String(), audience{users: approvers}); err != nil {
			return err
		}
		out, err = s.reviewView(ctx, q, actor, m, review, true)
		return err
	})
	return out, err
}

// ListReviews returns reviews in a project.
func (s *Service) ListReviews(ctx context.Context, actor Actor, project string, filter ReviewFilter) (Page[Review], error) {
	var out Page[Review]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		rows, err := q.ListReviewsInProject(ctx, m.Project.ID)
		if err != nil {
			return err
		}
		items := make([]Review, 0)
		for _, row := range rows {
			view, err := s.reviewView(ctx, q, actor, m, row, false)
			if err != nil {
				return err
			}
			if filter.Status != "" && view.Status != filter.Status {
				continue
			}
			if filter.Version != "" && view.Version != filter.Version {
				continue
			}
			if filter.Phase != "" && view.Phase != filter.Phase {
				continue
			}
			if filter.Requirement != "" && !reviewHas(view, filter.Requirement) {
				continue
			}
			if filter.Mine && !containsAction(view.AllowedActions, "vote") {
				continue
			}
			items = append(items, view)
		}
		out = Page[Review]{Items: items, Total: len(items)}
		return nil
	})
	return out, err
}

// GetReview returns one review.
func (s *Service) GetReview(ctx context.Context, actor Actor, project string, reviewID uuid.UUID) (Review, error) {
	var out Review
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, err := q.GetReviewInProject(ctx, storedb.GetReviewInProjectParams{ID: reviewID, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out, err = s.reviewView(ctx, q, actor, m, row, true)
		return err
	})
	return out, err
}

// Vote records one approver's ballot and applies the conclusion when the rule is met.
func (s *Service) Vote(ctx context.Context, actor Actor, project string, reviewID uuid.UUID, in VoteInput) (Review, error) {
	if actor.Kind != KindHuman {
		return Review{}, forbid("agents cannot accept or reject a phase")
	}
	in.Conclusion = trim(in.Conclusion)
	in.Comment = trim(in.Comment)
	in.Issues = trim(in.Issues)
	in.Deadline = trim(in.Deadline)
	var out Review
	err := s.tx(ctx, map[string]string{"review_vote_unique": "body.conclusion"}, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		row, err := q.LockReview(ctx, storedb.LockReviewParams{ID: reviewID, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if row.Status != string(domain.OutcomePending) {
			return statusNot("this review is no longer waiting")
		}
		approvers, err := q.ListCurrentApproverIDs(ctx, storedb.ListCurrentApproverIDsParams{ProjectID: m.Project.ID, Phase: row.Phase})
		if err != nil {
			return err
		}
		if !containsID(approvers, actor.UserID) {
			if err := m.can(domain.ActionApprove, false); err != nil {
				return err
			}
			return domain.CanCastVote(false)
		}
		if err := m.can(domain.ActionApprove, true); err != nil {
			return err
		}
		texts, err := q.ListCriteriaTexts(ctx, storedb.ListCriteriaTextsParams{ProjectID: m.Project.ID, Phase: row.Phase})
		if err != nil {
			return err
		}
		items, err := q.ListReviewItems(ctx, row.ID)
		if err != nil {
			return err
		}
		texts = append(texts, acceptanceCriteria(row.Phase, items)...)
		checks, err := normalizeChecks(texts, in.Checks)
		if err != nil {
			return err
		}
		var deadline *time.Time
		if in.Conclusion == string(domain.VoteConditional) {
			if in.Issues == "" || in.Deadline == "" {
				return &domain.Violation{Code: domain.CodeConditionalIncomplete, Message: "a conditional pass needs the remaining issues and a deadline"}
			}
			day, err := s.parseDate(in.Deadline)
			if err != nil {
				return invalid("body.deadline", "use YYYY-MM-DD")
			}
			if s.beforeToday(day) {
				return invalid("body.deadline", "the deadline cannot be before today")
			}
			deadline = &day
		}
		if in.Conclusion != string(domain.VotePass) && in.Conclusion != string(domain.VoteConditional) && in.Conclusion != string(domain.VoteReject) {
			return invalid("body.conclusion", "conclusion must be pass, conditional or reject")
		}
		if v := domain.RejectNeedsComment(domain.VoteConclusion(in.Conclusion), in.Comment); v != nil {
			return v
		}
		raw, err := json.Marshal(checks)
		if err != nil {
			return err
		}
		var ip *string
		if trim(in.IP) != "" {
			value := trim(in.IP)
			ip = &value
		}
		if _, err := q.InsertReviewVote(ctx, storedb.InsertReviewVoteParams{
			ReviewID: row.ID, UserID: actor.UserID, Conclusion: in.Conclusion, Comment: in.Comment,
			Checks: raw, Issues: in.Issues, Deadline: deadline, VotedAt: s.Now(), VoterIp: ip,
		}); err != nil {
			return err
		}
		versionCode, err := q.VersionCode(ctx, row.VersionID)
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "review.voted", ObjectType: "review", ObjectID: &row.ID, Label: reviewLabel(versionCode, row.Phase),
			Detail: map[string]any{"conclusion": in.Conclusion, "comment": trim(in.Comment)},
		}); err != nil {
			return err
		}
		if err := s.finishReview(ctx, q, actor, m.Project.ID, row); err != nil {
			return err
		}
		fresh, err := q.GetReviewInProject(ctx, storedb.GetReviewInProjectParams{ID: row.ID, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		out, err = s.reviewView(ctx, q, actor, m, fresh, true)
		return err
	})
	return out, err
}

// WithdrawReview returns a pending review to in progress.
func (s *Service) WithdrawReview(ctx context.Context, actor Actor, project string, reviewID uuid.UUID) (Review, error) {
	var out Review
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if m.Agent && !m.AgentGrants.WithdrawReviews {
			return forbid("withdrawal is not delegated")
		}
		if err := m.can(domain.ActionRequestReview, false); err != nil {
			return err
		}
		row, err := q.LockReview(ctx, storedb.LockReviewParams{ID: reviewID, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		owner := false
		if !m.Agent && row.ApplicantAgentID != nil {
			agent, err := q.GetAgentInProject(ctx, storedb.GetAgentInProjectParams{ID: *row.ApplicantAgentID, ProjectID: m.Project.ID})
			if errors.Is(err, pgx.ErrNoRows) {
				owner = false
			} else if err != nil {
				return err
			} else {
				owner = agent.OwnerID == actor.UserID
			}
		}
		applicant := row.ApplicantUserID != nil && *row.ApplicantUserID == actor.UserID
		if m.Agent {
			applicant = row.ApplicantAgentID != nil && *row.ApplicantAgentID == actor.AgentID
		}
		if v := domain.CanWithdrawReview(row.Status, applicant, owner, m.Role == domain.RoleManager && !m.Agent); v != nil {
			return v
		}
		if err := s.returnPhases(ctx, q, actor, m.Project.ID, row, "withdrawn"); err != nil {
			return err
		}
		fresh, err := q.GetReviewInProject(ctx, storedb.GetReviewInProjectParams{ID: row.ID, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		out, err = s.reviewView(ctx, q, actor, m, fresh, true)
		return err
	})
	return out, err
}

func (s *Service) recomputeProjectReviews(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID) error {
	rows, err := q.ListPendingReviewsInProject(ctx, projectID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := s.finishReview(ctx, q, actor, projectID, row); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) finishReview(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, row storedb.Review) error {
	if row.Status != string(domain.OutcomePending) {
		return nil
	}
	rule, err := q.GetPassRule(ctx, storedb.GetPassRuleParams{ProjectID: projectID, Phase: row.Phase})
	if err != nil {
		return err
	}
	approvers, err := q.ListCurrentApproverIDs(ctx, storedb.ListCurrentApproverIDsParams{ProjectID: projectID, Phase: row.Phase})
	if err != nil {
		return err
	}
	votes, err := q.ListReviewVotes(ctx, row.ID)
	if err != nil {
		return err
	}
	byUser := map[uuid.UUID]storedb.ReviewVote{}
	for _, vote := range votes {
		byUser[vote.UserID] = vote
	}
	ballots := make([]domain.Vote, 0, len(approvers))
	var issues []string
	var earliest *time.Time
	for _, id := range approvers {
		vote, ok := byUser[id]
		if !ok {
			ballots = append(ballots, domain.Vote{Conclusion: domain.VotePending})
			continue
		}
		ballots = append(ballots, domain.Vote{
			Conclusion: domain.VoteConclusion(vote.Conclusion), Issues: vote.Issues, Deadline: formatDate(vote.Deadline),
		})
		if vote.Conclusion == string(domain.VoteConditional) {
			if trim(vote.Issues) != "" {
				issues = append(issues, trim(vote.Issues))
			}
			if vote.Deadline != nil && (earliest == nil || vote.Deadline.Before(*earliest)) {
				day := *vote.Deadline
				earliest = &day
			}
		}
	}
	outcome, v := domain.Conclude(domain.PassRule(rule), ballots)
	if v != nil {
		return v
	}
	if outcome == domain.OutcomePending {
		return nil
	}
	if outcome == domain.OutcomeRejected {
		return s.returnPhases(ctx, q, actor, projectID, row, string(outcome))
	}
	phases, err := q.PhasesForReview(ctx, &row.ID)
	if err != nil {
		return err
	}
	reqIDs := make([]uuid.UUID, 0, len(phases))
	for _, phase := range phases {
		if v := domain.CanMarkPassed(domain.Status(phase.Status), true); v != nil {
			return v
		}
		if _, err := q.SetPhaseAfterReview(ctx, storedb.SetPhaseAfterReviewParams{
			ID: phase.ID, Status: string(domain.StatusPassed), PendingReviewID: &row.ID,
		}); err != nil {
			return err
		}
		reqIDs = append(reqIDs, phase.RequirementID)
		reqCode, err := q.RequirementCode(ctx, phase.RequirementID)
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &projectID, Action: "phase.passed", ObjectType: "requirement", ObjectID: &phase.RequirementID, Label: reqCode,
			Detail: map[string]any{"phase": row.Phase, "before": "pending_review", "after": "passed"},
		}); err != nil {
			return err
		}
	}
	n, err := s.markTasksPassed(ctx, q, row.VersionID, row.Phase, reqIDs)
	if err != nil {
		return err
	}
	if _, err := q.SetReviewResult(ctx, storedb.SetReviewResultParams{
		ID: row.ID, Status: string(outcome), Issues: strings.Join(issues, "\n"), Deadline: earliest,
	}); err != nil {
		return err
	}
	title, err := reviewTitle(ctx, q, row)
	if err != nil {
		return err
	}
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &projectID, Action: "review.concluded", ObjectType: "review", ObjectID: &row.ID, Label: title,
		Detail: map[string]any{"status": string(outcome), "tasks": n},
	}); err != nil {
		return err
	}
	if err := s.notifyConclusion(ctx, q, actor, projectID, row, title); err != nil {
		return err
	}
	if row.Phase == string(domain.PhaseDesign) {
		if err := s.maybeDesignBaseline(ctx, q, actor, projectID, row.VersionID); err != nil {
			return err
		}
	}
	if outcome == domain.OutcomePassed || outcome == domain.OutcomeConditional {
		if err := s.recordApprovedVersions(ctx, q, projectID, row.ID); err != nil {
			return err
		}
		return s.recordTestFacts(ctx, q, projectID, row.VersionID, row.ID, row.Phase)
	}
	return nil
}

func (s *Service) returnPhases(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, row storedb.Review, status string) error {
	phases, err := q.PhasesForReview(ctx, &row.ID)
	if err != nil {
		return err
	}
	for _, phase := range phases {
		if _, err := q.SetPhaseAfterReview(ctx, storedb.SetPhaseAfterReviewParams{
			ID: phase.ID, Status: string(domain.StatusInProgress), PendingReviewID: &row.ID,
		}); err != nil {
			return err
		}
		reqCode, err := q.RequirementCode(ctx, phase.RequirementID)
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &projectID, Action: "phase.returned", ObjectType: "requirement", ObjectID: &phase.RequirementID, Label: reqCode,
			Detail: map[string]any{"phase": row.Phase, "before": "pending_review", "after": "in_progress"},
		}); err != nil {
			return err
		}
	}
	if _, err := q.SetReviewResult(ctx, storedb.SetReviewResultParams{ID: row.ID, Status: status, Issues: "", Deadline: nil}); err != nil {
		return err
	}
	action := "review.concluded"
	if status == "withdrawn" {
		action = "review.withdrawn"
	}
	title, err := reviewTitle(ctx, q, row)
	if err != nil {
		return err
	}
	if action == "review.concluded" {
		if err := s.notifyConclusion(ctx, q, actor, projectID, row, title); err != nil {
			return err
		}
	}
	return s.record(ctx, q, actor, ActivityInput{
		ProjectID: &projectID, Action: action, ObjectType: "review", ObjectID: &row.ID, Label: title,
		Detail: map[string]any{"status": status},
	})
}

func (s *Service) notifyConclusion(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, row storedb.Review, title string) error {
	to := assigned(row.ApplicantUserID, row.ApplicantAgentID)
	to.managers = true
	return s.deliver(ctx, q, actor, projectID, "review.concluded", title, "reviews/"+row.ID.String(), to)
}

func reviewTitle(ctx context.Context, q *storedb.Queries, row storedb.Review) (string, error) {
	code, err := q.VersionCode(ctx, row.VersionID)
	if err != nil {
		return "", err
	}
	return reviewLabel(code, row.Phase), nil
}

func (s *Service) countMine(ctx context.Context, q *storedb.Queries, m membership) int {
	if m.Agent || m.Member.UserID == nil {
		return 0
	}
	rows, err := q.ListReviewsInProject(ctx, m.Project.ID)
	if err != nil {
		return 0
	}
	n := 0
	for _, row := range rows {
		if row.Status != string(domain.OutcomePending) {
			continue
		}
		approvers, err := q.ListCurrentApproverIDs(ctx, storedb.ListCurrentApproverIDsParams{ProjectID: m.Project.ID, Phase: row.Phase})
		if err != nil || !containsID(approvers, *m.Member.UserID) {
			continue
		}
		votes, err := q.ListReviewVotes(ctx, row.ID)
		if err != nil {
			continue
		}
		voted := false
		for _, vote := range votes {
			if vote.UserID == *m.Member.UserID {
				voted = true
			}
		}
		if !voted {
			n++
		}
	}
	return n
}

func (s *Service) reviewView(ctx context.Context, q *storedb.Queries, actor Actor, m membership, row storedb.Review, links bool) (Review, error) {
	versionCode := ""
	versions, err := q.ListVersions(ctx, m.Project.ID)
	if err != nil {
		return Review{}, err
	}
	for _, version := range versions {
		if version.ID == row.VersionID {
			versionCode = version.Code
		}
	}
	items, err := q.ListReviewItems(ctx, row.ID)
	if err != nil {
		return Review{}, err
	}
	viewItems := make([]ReviewItem, 0, len(items))
	for _, item := range items {
		var links []string
		if err := json.Unmarshal(item.ArtifactLinks, &links); err != nil {
			return Review{}, err
		}
		if links == nil {
			links = []string{}
		}
		hint, err := s.masterHint(ctx, q, m.Project.ID, storedb.Requirement{
			Code: item.Code, CreatedAt: item.CreatedAt, AffectedDocs: item.AffectedDocs,
		}, row.Phase)
		if err != nil {
			return Review{}, err
		}
		viewItem := ReviewItem{Requirement: item.Code, Name: item.Name, Links: links, MasterDocHint: hint}
		if missingAcceptance(row.Phase, item.Acceptance) {
			viewItem.NoAcceptance = true
		}
		viewItems = append(viewItems, viewItem)
	}
	if err := s.attachReviewFiles(ctx, q, m.Project.ID, items, viewItems); err != nil {
		return Review{}, err
	}
	if err := s.attachResolvedBugs(ctx, q, m.Project.ID, row.Phase, items, viewItems); err != nil {
		return Review{}, err
	}
	texts, err := q.ListCriteriaTexts(ctx, storedb.ListCriteriaTextsParams{ProjectID: m.Project.ID, Phase: row.Phase})
	if err != nil {
		return Review{}, err
	}
	texts = append(texts, acceptanceCriteria(row.Phase, items)...)
	approvers, err := q.ListCurrentApproverIDs(ctx, storedb.ListCurrentApproverIDsParams{ProjectID: m.Project.ID, Phase: row.Phase})
	if err != nil {
		return Review{}, err
	}
	votes, err := q.ListReviewVotes(ctx, row.ID)
	if err != nil {
		return Review{}, err
	}
	byUser := map[uuid.UUID]storedb.ReviewVote{}
	for _, vote := range votes {
		byUser[vote.UserID] = vote
	}
	members, err := q.ListProjectMembers(ctx, m.Project.ID)
	if err != nil {
		return Review{}, err
	}
	nameOf := map[uuid.UUID]string{}
	for _, member := range members {
		if member.UserID != nil {
			nameOf[*member.UserID] = member.DisplayName
		}
	}
	if err := attachReviewTasks(ctx, q, m.Project.ID, row.Phase, items, viewItems, members); err != nil {
		return Review{}, err
	}
	ballots := make([]Ballot, 0, len(approvers))
	voted := false
	for _, id := range approvers {
		ballot := Ballot{UserID: id, Name: nameOf[id], Conclusion: string(domain.VotePending), Checks: []Check{}}
		if vote, ok := byUser[id]; ok {
			ballot.Conclusion = vote.Conclusion
			ballot.Comment = vote.Comment
			ballot.Issues = vote.Issues
			ballot.Deadline = formatDate(vote.Deadline)
			ballot.VotedAt = vote.VotedAt
			if len(vote.Checks) > 0 {
				if err := json.Unmarshal(vote.Checks, &ballot.Checks); err != nil {
					return Review{}, err
				}
			}
			if m.Member.UserID != nil && *m.Member.UserID == id {
				voted = true
			}
		}
		if ballot.Checks == nil {
			ballot.Checks = []Check{}
		}
		ballots = append(ballots, ballot)
	}
	applicant := ""
	owner := ""
	var ownerID uuid.UUID
	if row.ApplicantUserID != nil {
		applicant = nameOf[*row.ApplicantUserID]
	}
	if row.ApplicantAgentID != nil {
		agent, err := q.GetAgentInProject(ctx, storedb.GetAgentInProjectParams{ID: *row.ApplicantAgentID, ProjectID: m.Project.ID})
		if err == nil {
			applicant = agent.Name
			ownerID = agent.OwnerID
			if user, err := q.GetUser(ctx, agent.OwnerID); err == nil {
				owner = user.Name
			}
		}
	}
	actions := []string{}
	if row.Status == string(domain.OutcomePending) && m.Member.UserID != nil && containsID(approvers, *m.Member.UserID) && !voted &&
		m.can(domain.ActionApprove, true) == nil {
		actions = append(actions, "vote")
	}
	if row.Status == string(domain.OutcomePending) && actorMayWithdraw(actor, m, row, ownerID) && m.can(domain.ActionRequestReview, false) == nil {
		actions = append(actions, "withdraw")
	}
	if texts == nil {
		texts = []string{}
	}
	approved, err := s.approvedDocs(ctx, q, row.ID)
	if err != nil {
		return Review{}, err
	}
	current := []MasterRef{}
	var previous, next *ReviewNeighbor
	if links {
		if row.Status == string(domain.OutcomePending) {
			current, err = s.currentMasterDocs(ctx, q, m.Project.ID)
			if err != nil {
				return Review{}, err
			}
		}
		reqIDs := make([]uuid.UUID, 0, len(items))
		for _, item := range items {
			reqIDs = append(reqIDs, item.RequirementID)
		}
		previous, next, err = s.reviewNeighbors(ctx, q, m.Project.ID, row, reqIDs)
		if err != nil {
			return Review{}, err
		}
	}
	view := Review{
		ID: row.ID, Version: versionCode, Phase: row.Phase, Status: row.Status, SelfCheck: row.SelfCheck,
		Issues: row.Issues, Deadline: formatDate(row.Deadline), ApplicantName: applicant, ApplicantKind: row.ApplicantKind,
		OwnerName: owner, Items: viewItems, Approvers: ballots, Criteria: texts,
		Testing: []TestingFact{}, ApprovedTesting: []TestingFact{}, TestGaps: []TestGap{},
		ApprovedDocs: approved, CurrentDocs: current, Previous: previous, Next: next,
		AllowedActions: m.shown(actions), CreatedAt: row.CreatedAt,
	}
	if row.Phase == string(domain.PhaseTesting) || row.Phase == string(domain.PhaseRelease) {
		g, err := s.loadTestGraph(ctx, q, m.Project.ID)
		if err != nil {
			return Review{}, err
		}
		view.Testing = testingFacts(g, row.VersionID, viewItems)
		if row.Phase == string(domain.PhaseTesting) {
			view.TestGaps = testGaps(g, row.VersionID, viewItems)
		}
		if row.Status == string(domain.OutcomePassed) || row.Status == string(domain.OutcomeConditional) {
			approvedFacts, err := s.approvedTesting(ctx, q, row.ID)
			if err != nil {
				return Review{}, err
			}
			view.ApprovedTesting = approvedFacts
		}
	}
	if row.Phase == string(domain.PhaseRelease) {
		deployed, err := s.ProductionDeployments(ctx, q, m.Project.ID, row.VersionID)
		if err != nil {
			return Review{}, err
		}
		view.ProductionDeployments = deployed
	}
	return view, nil
}

const (
	reviewFileUnchanged = "unchanged"
	reviewFileChanged   = "changed"
	reviewFileDeleted   = "deleted"
	reviewFileAdded     = "added"
)

// storedFile is one repository file saved on review_item.snapshot.
type storedFile struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Blob   string `json:"blob"`
	Commit string `json:"commit"`
}

// reviewSnapshots stores the files linked to each requirement. A project with
// no repository returns nil, and the column stays NULL. A requirement with no
// linked files stores an empty list, so a file linked later counts as added.
func (s *Service) reviewSnapshots(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, codes []string) ([][]byte, error) {
	repo, err := q.GetRepoByProject(ctx, projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.ListArtifacts(ctx, repo.ID)
	if err != nil {
		return nil, err
	}
	grouped := map[string][]storedFile{}
	for _, row := range rows {
		file := storedFile{Path: row.Path, Kind: row.Kind, Title: row.Title, Blob: row.BlobID, Commit: row.CommitID}
		for _, code := range domain.SplitCodes(row.RequirementCode) {
			grouped[code] = append(grouped[code], file)
		}
	}
	out := make([][]byte, len(codes))
	for i, code := range codes {
		files := grouped[code]
		if files == nil {
			files = []storedFile{}
		}
		sort.Slice(files, func(a, b int) bool { return files[a].Path < files[b].Path })
		raw, err := json.Marshal(files)
		if err != nil {
			return nil, err
		}
		out[i] = raw
	}
	return out, nil
}

// attachReviewFiles compares each stored snapshot with the files from the
// latest successful sync. A NULL snapshot is left out and is not treated as
// "added". SyncedAt is that success. SyncFailedAt is set when the newest sync
// failed after it; the file rows still come from the success.
func (s *Service) attachReviewFiles(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, items []storedb.ListReviewItemsRow, view []ReviewItem) error {
	if !anySnapshot(items) {
		return nil
	}
	byPath := map[string]storedb.ListArtifactsRow{}
	byCode := map[string][]storedb.ListArtifactsRow{}
	repo, err := q.GetRepoByProject(ctx, projectID)
	if err == nil {
		rows, err := q.ListArtifacts(ctx, repo.ID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			byPath[row.Path] = row
			for _, code := range domain.SplitCodes(row.RequirementCode) {
				byCode[code] = append(byCode[code], row)
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	okSync, err := s.lastSuccessfulSync(ctx, q, projectID)
	if err != nil {
		return err
	}
	last, err := s.lastSync(ctx, q, projectID)
	if err != nil {
		return err
	}
	var syncedAt *time.Time
	if okSync != nil {
		at := okSync.SyncedAt
		syncedAt = &at
	}
	// The newest repo.synced row is a failure, and an earlier one succeeded.
	var syncFailedAt *time.Time
	if last != nil && !last.OK && okSync != nil {
		at := last.SyncedAt
		syncFailedAt = &at
	}
	for i, item := range items {
		if !snapshotStored(item.Snapshot) {
			continue
		}
		var stored []storedFile
		if err := json.Unmarshal(item.Snapshot, &stored); err != nil {
			return err
		}
		view[i].Files = compareSnapshot(stored, byPath, byCode[item.Code])
		view[i].SyncedAt = syncedAt
		view[i].SyncFailedAt = syncFailedAt
	}
	return nil
}

func anySnapshot(items []storedb.ListReviewItemsRow) bool {
	for _, item := range items {
		if snapshotStored(item.Snapshot) {
			return true
		}
	}
	return false
}

func snapshotStored(raw []byte) bool {
	text := strings.TrimSpace(string(raw))
	return text != "" && text != "null"
}

func compareSnapshot(stored []storedFile, byPath map[string]storedb.ListArtifactsRow, current []storedb.ListArtifactsRow) []ReviewFile {
	seen := map[string]struct{}{}
	out := make([]ReviewFile, 0, len(stored)+len(current))
	for _, file := range stored {
		seen[file.Path] = struct{}{}
		status := reviewFileUnchanged
		currentCommit := ""
		now, ok := byPath[file.Path]
		if !ok {
			status = reviewFileDeleted
		} else if now.BlobID != file.Blob {
			status = reviewFileChanged
			currentCommit = now.CommitID
		}
		out = append(out, ReviewFile{
			Path: file.Path, Kind: file.Kind, Title: file.Title,
			Commit: file.Commit, Status: status, CurrentCommit: currentCommit,
		})
	}
	for _, row := range current {
		if _, ok := seen[row.Path]; ok {
			continue
		}
		out = append(out, ReviewFile{
			Path: row.Path, Kind: row.Kind, Title: row.Title, Status: reviewFileAdded,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// attachResolvedBugs reminds, on a testing or release review, which covered
// requirements still have bugs that are resolved but not closed. It does not
// change the gate: an unclosed severity 1 or 2 bug still blocks the request.
func (s *Service) attachResolvedBugs(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, phase string, items []storedb.ListReviewItemsRow, view []ReviewItem) error {
	if phase != string(domain.PhaseTesting) && phase != string(domain.PhaseRelease) {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.RequirementID)
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.ListResolvedBugs(ctx, storedb.ListResolvedBugsParams{ProjectID: projectID, RequirementIds: ids})
	if err != nil {
		return err
	}
	byReq := map[string][]string{}
	for _, row := range rows {
		byReq[row.RequirementCode] = append(byReq[row.RequirementCode], row.Code)
	}
	for i := range view {
		if codes := byReq[view[i].Requirement]; len(codes) > 0 {
			view[i].ResolvedBugs = codes
		}
	}
	return nil
}

func actorMayWithdraw(actor Actor, m membership, row storedb.Review, ownerID uuid.UUID) bool {
	if m.Agent {
		return m.AgentGrants.WithdrawReviews && row.ApplicantAgentID != nil && *row.ApplicantAgentID == actor.AgentID
	}
	if row.ApplicantUserID != nil && *row.ApplicantUserID == actor.UserID {
		return true
	}
	if ownerID != uuid.Nil && ownerID == actor.UserID {
		return true
	}
	return m.Role == domain.RoleManager && !m.Agent
}

type taskCodeStatus struct {
	code   string
	status string
}

func requirementReviewRows(rows []storedb.ListRequirementReviewTasksRow) []taskCodeStatus {
	out := make([]taskCodeStatus, len(rows))
	for i, row := range rows {
		out[i] = taskCodeStatus{code: row.Code, status: row.Status}
	}
	return out
}

func versionReviewRows(rows []storedb.ListVersionReviewTasksRow) []taskCodeStatus {
	out := make([]taskCodeStatus, len(rows))
	for i, row := range rows {
		out[i] = taskCodeStatus{code: row.Code, status: row.Status}
	}
	return out
}

func reviewTasks(prefix string, rows []taskCodeStatus, dropPassed bool) []domain.ReviewTask {
	out := make([]domain.ReviewTask, 0, len(rows))
	for _, row := range rows {
		if dropPassed && row.status == string(domain.TaskStatusPassed) {
			continue
		}
		out = append(out, domain.ReviewTask{Code: prefix + "/" + row.code, Status: domain.TaskStatus(row.status)})
	}
	return out
}

func normalizeChecks(texts []string, got []Check) ([]Check, error) {
	if len(got) != len(texts) {
		return nil, invalid("body.checks", "judge every gate criterion")
	}
	out := make([]Check, 0, len(texts))
	for i, text := range texts {
		if sent := trim(got[i].Text); sent != "" && sent != text {
			return nil, ErrConflict
		}
		result := trim(got[i].Result)
		if result != "pass" && result != "fail" && result != "na" {
			return nil, invalid("body.checks", "each criterion is pass, fail or na")
		}
		out = append(out, Check{Text: text, Result: result})
	}
	return out, nil
}

// prototypeLinkRefusal is the reason a preview address cannot be stored on a review.
const prototypeLinkRefusal = "原型预览地址会过期，不能当产物链接。评审页会列出当前的原型版本；要指到某一页，在自查说明里写页面名。"

func cleanLinks(links []string, prototypeURL string, item int) ([]string, error) {
	out := make([]string, 0, len(links))
	for j, link := range links {
		link = trim(link)
		if link == "" {
			continue
		}
		loc := fmt.Sprintf("body.items[%d].links[%d]", item, j)
		if !domain.AcceptArtifactLink(link) {
			return nil, invalid(loc, "links must be http or https")
		}
		if domain.PrototypePreviewLink(link, prototypeURL) {
			return nil, invalid(loc, prototypeLinkRefusal)
		}
		out = append(out, link)
	}
	return out, nil
}

func attachReviewTasks(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, phase string, items []storedb.ListReviewItemsRow, view []ReviewItem, members []storedb.ListProjectMembersRow) error {
	tasks, err := q.ListTasksInProject(ctx, projectID)
	if err != nil {
		return err
	}
	users, agents := assigneeMaps(members)
	owners := map[uuid.UUID]string{}
	for _, member := range members {
		if member.AgentID != nil {
			owners[*member.AgentID] = member.OwnerName
		}
	}
	byReq := map[uuid.UUID][]storedb.Task{}
	for _, task := range tasks {
		if task.RequirementID == nil || task.Phase != phase {
			continue
		}
		byReq[*task.RequirementID] = append(byReq[*task.RequirementID], task)
	}
	for i := range view {
		rows := byReq[items[i].RequirementID]
		slices.SortStableFunc(rows, func(a, b storedb.Task) int {
			if a.Number != b.Number {
				return int(a.Number - b.Number)
			}
			return strings.Compare(a.Code, b.Code)
		})
		view[i].Tasks = make([]ReviewTask, 0, len(rows))
		for _, task := range rows {
			item := ReviewTask{
				Ref: items[i].Code + "/" + task.Code, Name: task.Name, Status: task.Status,
				DoneWhen: task.DoneWhen, Evidence: task.Evidence,
			}
			if task.AssigneeKind != nil {
				item.AssigneeKind = *task.AssigneeKind
			}
			if task.AssigneeUserID != nil {
				item.AssigneeName = users[*task.AssigneeUserID]
			}
			if task.AssigneeAgentID != nil {
				item.AssigneeName = agents[*task.AssigneeAgentID]
				item.AssigneeOwner = owners[*task.AssigneeAgentID]
			}
			view[i].Tasks = append(view[i].Tasks, item)
		}
	}
	return nil
}

func containsID(ids []uuid.UUID, id uuid.UUID) bool {
	for _, item := range ids {
		if item == id {
			return true
		}
	}
	return false
}

func containsAction(actions []string, action string) bool {
	for _, item := range actions {
		if item == action {
			return true
		}
	}
	return false
}

func acceptanceCriteria(phase string, items []storedb.ListReviewItemsRow) []string {
	if phase != string(domain.PhaseRequirement) && phase != string(domain.PhaseTesting) {
		return nil
	}
	var lines []string
	for _, item := range items {
		for _, line := range domain.AcceptanceLines(item.Acceptance) {
			lines = append(lines, item.Code+": "+line)
		}
	}
	return lines
}

func reviewHas(review Review, code string) bool {
	for _, item := range review.Items {
		if item.Requirement == code {
			return true
		}
	}
	return false
}
