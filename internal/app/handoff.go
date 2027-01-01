package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// An omitted slot keeps its value. An empty string clears an optional slot.
type TeamInput struct {
	ProductID   *string `json:"productId,omitempty"`
	DeveloperID *string `json:"developerId,omitempty"`
	TesterID    *string `json:"testerId,omitempty"`
}
type HandoffTarget struct {
	Code       string `json:"code" minLength:"1"`
	RowVersion int    `json:"rowVersion" minimum:"1" maximum:"1000000000"`
}
type HandoffInput struct {
	Items       []HandoffTarget `json:"items" minItems:"1" maxItems:"50"`
	Action      string          `json:"action" enum:"assign,submit,start,return,pass,accept"`
	Team        TeamInput       `json:"team,omitempty"`
	Note        string          `json:"note,omitempty" maxLength:"500"`
	Environment *string         `json:"environment,omitempty" maxLength:"100"`
}

func applyTeam(ctx context.Context, q *storedb.Queries, row *storedb.Requirement, in TeamInput) error {
	for _, slot := range []struct {
		key  string
		raw  *string
		dest **uuid.UUID
	}{
		{"productId", in.ProductID, &row.ProductID}, {"developerId", in.DeveloperID, &row.DeveloperID}, {"testerId", in.TesterID, &row.TesterID},
	} {
		if slot.raw == nil {
			continue
		}
		if *slot.raw == "" {
			*slot.dest = nil
			continue
		}
		id, err := uuid.Parse(*slot.raw)
		if err != nil {
			return invalid("body.team."+slot.key, "invalid team member")
		}
		*slot.dest = &id
	}
	return validateTeam(ctx, q, *row)
}

func validateTeam(ctx context.Context, q *storedb.Queries, row storedb.Requirement) error {
	for _, slot := range []struct {
		key string
		id  *uuid.UUID
	}{{"productId", row.ProductID}, {"developerId", row.DeveloperID}, {"testerId", row.TesterID}} {
		if slot.id == nil {
			continue
		}
		member, err := q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: row.ProjectID, UserID: slot.id})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err != nil || !domain.TeamRole(slot.key, domain.Role(member.Role)) {
			return invalid("body.team."+slot.key, "choose an active project member with the matching role")
		}
	}
	return nil
}

func handoffActions(m membership, item Requirement) []string {
	testing := false
	for _, p := range item.Phases {
		if p.Status == "blocked" || p.Status == "pending_review" {
			return []string{"assign"}
		}
		if p.Phase == "testing" {
			testing = p.Status == "in_progress"
		}
	}
	responsible := m.Member.UserID
	if m.Agent {
		responsible = m.AgentOwnerID
	}
	mine := func(id *uuid.UUID) bool { return id != nil && sameID(id, responsible) }
	return (domain.Handoff{
		Role: m.Role, Agent: m.Agent, State: item.Handoff,
		Testing:   testing && item.Version != "" && item.CurrentPhase == "testing",
		Developer: item.DeveloperID == nil || mine(item.DeveloperID),
		Tester:    mine(item.TesterID), Product: mine(item.ProductID),
	}).Actions()
}

// ChangeHandoffs applies the entire selection or none. It cannot advance formal gates.
func (s *Service) ChangeHandoffs(ctx context.Context, actor Actor, project string, in HandoffInput) error {
	if len(in.Items) == 0 || len(in.Items) > 50 {
		return invalid("body.items", "select 1 to 50 requirements")
	}
	if in.Action == "assign" && in.Team == (TeamInput{}) {
		return invalid("body.team", "choose at least one role")
	}
	if in.Action != "assign" && in.Action != "submit" && len(in.Items) > 1 {
		return invalid("body.items", "review one requirement at a time")
	}
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.lockIntake(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionRequirement, false); err != nil {
			return err
		}
		for _, target := range in.Items {
			if err := cleanRowVersion(target.RowVersion); err != nil {
				return err
			}
			ref, err := q.RequirementForLifecycle(ctx, storedb.RequirementForLifecycleParams{ProjectID: m.Project.ID, Code: target.Code})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			if ref.VersionID != nil {
				v, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: *ref.VersionID, ProjectID: m.Project.ID})
				if err != nil {
					return err
				}
				if problem := domain.ClosedVersion(v.Status == "closed"); problem != nil {
					return problem
				}
			}
			row, err := q.GetRequirementByCode(ctx, storedb.GetRequirementByCodeParams{ProjectID: m.Project.ID, Code: target.Code})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			if int(row.RowVersion) != target.RowVersion || !sameID(row.VersionID, ref.VersionID) {
				return ErrConflict
			}
			if in.Action != "assign" {
				if _, err := q.LockRequirementPhase(ctx, storedb.LockRequirementPhaseParams{RequirementID: row.ID, Phase: string(domain.PhaseTesting)}); err != nil {
					return err
				}
				items := []Requirement{requirementSummary(row)}
				if err := fillRequirementPhases(ctx, q, m, items); err != nil {
					return err
				}
				if !slices.Contains(items[0].HandoffActions, in.Action) {
					return forbid("handoff is not available to this member at this step")
				}
			}
			if _, err := s.saveHandoff(ctx, q, actor, row, in); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) saveHandoff(ctx context.Context, q *storedb.Queries, actor Actor, row storedb.Requirement, in HandoffInput) (storedb.Requirement, error) {
	before := row
	in.Note = trim(in.Note)
	if utf8.RuneCountInString(in.Note) > 500 || strings.ContainsRune(in.Note, 0) {
		return row, invalid("body.note", "invalid handoff text")
	}
	if in.Action == "submit" && in.Environment != nil {
		row.TestEnvironment = trim(*in.Environment)
		if utf8.RuneCountInString(row.TestEnvironment) > 100 || strings.ContainsRune(row.TestEnvironment, 0) {
			return row, invalid("body.environment", "invalid test environment")
		}
	}
	if in.Action == "return" && in.Note == "" {
		return row, invalid("body.note", "explain the return")
	}
	// A reviewer can fill a missing destination, not redirect an existing assignment.
	if in.Team != (TeamInput{}) && in.Action != "assign" && in.Action != "submit" {
		fillDeveloper := in.Action == "return" && row.DeveloperID == nil && in.Team.ProductID == nil && in.Team.TesterID == nil
		fillProduct := in.Action == "pass" && row.ProductID == nil && in.Team.DeveloperID == nil && in.Team.TesterID == nil
		if !fillDeveloper && !fillProduct {
			return row, invalid("body.team", "assign separately")
		}
	}
	if err := applyTeam(ctx, q, &row, in.Team); err != nil {
		return row, err
	}
	if in.Action != "assign" {
		row.Handoff = domain.NextHandoff(row.Handoff, in.Action)
		if in.Note != "" || in.Action == "submit" {
			row.HandoffNote = in.Note
		}
	}
	if row.Handoff != "" && row.TesterID == nil {
		return row, invalid("body.team.testerId", "select a tester")
	}
	if row.Handoff == "returned" && row.DeveloperID == nil {
		return row, invalid("body.team.developerId", "select a developer")
	}
	if row.Handoff == "verified" && row.ProductID == nil {
		return row, invalid("body.team.productId", "select a product manager")
	}
	row, err := q.UpdateHandoff(ctx, storedb.UpdateHandoffParams{ID: row.ID, RowVersion: row.RowVersion, ProductID: row.ProductID, DeveloperID: row.DeveloperID, TesterID: row.TesterID, Handoff: row.Handoff, HandoffNote: row.HandoffNote, TestEnvironment: row.TestEnvironment})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrConflict
	}
	if err != nil {
		return row, err
	}
	if err := s.notifyHandoff(ctx, q, actor, before, row, in.Action); err != nil {
		return row, err
	}
	err = s.record(ctx, q, actor, ActivityInput{ProjectID: &row.ProjectID, Action: "requirement.handoff", ObjectType: "requirement", ObjectID: &row.ID, Label: row.Code, Detail: map[string]any{"action": in.Action, "from": before.Handoff, "to": row.Handoff, "productId": row.ProductID, "developerId": row.DeveloperID, "testerId": row.TesterID, "note": row.HandoffNote, "environment": row.TestEnvironment}})
	return row, err
}

func (s *Service) notifyHandoff(ctx context.Context, q *storedb.Queries, actor Actor, before, row storedb.Requirement, action string) error {
	var next *uuid.UUID
	switch action {
	case "submit":
		s.refreshDesk(q, before.DeveloperID)
		next = row.TesterID
	case "return":
		if before.Handoff == "verified" {
			s.refreshDesk(q, before.ProductID)
		} else {
			s.refreshDesk(q, before.TesterID)
		}
		next = row.DeveloperID
	case "start":
		s.refreshDesk(q, row.TesterID)
	case "pass":
		s.refreshDesk(q, before.TesterID)
		next = row.ProductID
	case "accept":
		s.refreshDesk(q, before.ProductID)
	}
	title, link := row.Code+" "+row.Name, "requirements/"+row.Code
	if next != nil {
		s.refreshDesk(q, next)
		if err := s.deliver(ctx, q, actor, row.ProjectID, "requirement."+action, title, link, assigned(next, nil)); err != nil {
			return err
		}
	}
	var to audience
	for _, pair := range [][2]*uuid.UUID{{before.ProductID, row.ProductID}, {before.DeveloperID, row.DeveloperID}, {before.TesterID, row.TesterID}} {
		if !sameID(pair[0], pair[1]) {
			s.refreshDesk(q, pair[0])
		}
		if id := pair[1]; id != nil && !sameID(id, pair[0]) && !sameID(id, next) {
			to.users = append(to.users, *id)
		}
	}
	return s.deliver(ctx, q, actor, row.ProjectID, "requirement.assigned", title, link, to)
}
