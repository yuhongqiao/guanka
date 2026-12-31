package app

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// AccountMatch deliberately omits global roles, departments, names and identifiers.
type AccountMatch struct {
	Username string `json:"username,omitempty"`
	Email    string `json:"email"`
	Status   string `json:"status"`
	Role     string `json:"role,omitempty"`
}

// LookupAccounts matches only the supplied identifiers for a delegated import.
func (s *Service) LookupAccounts(ctx context.Context, actor Actor, project string, emails, usernames []string) (Page[AccountMatch], error) {
	if len(emails)+len(usernames) < 1 || len(emails)+len(usernames) > 50 {
		return Page[AccountMatch]{}, invalid("emails", "send 1 to 50 identifiers")
	}
	for i, email := range emails {
		emails[i] = strings.ToLower(trim(email))
		if !validEmail(emails[i]) || len(emails[i]) > 320 {
			return Page[AccountMatch]{}, invalid("emails", "check email addresses")
		}
	}
	for i, name := range usernames {
		usernames[i] = strings.ToLower(trim(name))
		if !domain.ValidUsername(usernames[i]) {
			return Page[AccountMatch]{}, invalid("usernames", "check usernames")
		}
	}
	logins := append(emails, usernames...)
	var out Page[AccountMatch]
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		g, err := m.intakeGrants()
		if err != nil {
			return err
		}
		if !g.CreateUsers && !g.AddMembers {
			return forbid("account lookup requires onboarding access")
		}
		users, err := lookupPeople(ctx, q, m.Project.ID, logins)
		if err != nil {
			return err
		}
		for i, login := range logins {
			u, ok := users[login]
			status := u.Status
			if !ok {
				status = "missing"
			} else if u.MemberStatus == "disabled" {
				status = "disabled"
			} else if u.Role != "" && status == "active" {
				status = "member"
			}
			item := AccountMatch{Status: status, Role: u.Role}
			if i < len(emails) {
				item.Email = login
			} else {
				item.Username = login
			}
			out.Items = append(out.Items, item)
		}
		out.Total = len(out.Items)
		return nil
	})
	return out, err
}

// IntakeDepartments exposes the tree without the member directory.
func (s *Service) IntakeDepartments(ctx context.Context, actor Actor, project string) (Page[Department], error) {
	out := Page[Department]{Items: []Department{}}
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		g, err := m.intakeGrants()
		if err != nil {
			return err
		}
		if !g.CreateUsers && !g.EditUsers && !g.EditDepartments && !g.DeleteDepartments {
			return forbid("department lookup requires a department or account creation grant")
		}
		rows, err := q.ListDepartments(ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			out.Items = append(out.Items, Department{ID: row.ID, Name: row.Name, ParentID: row.ParentID})
		}
		out.Total = len(out.Items)
		return nil
	})
	return out, err
}

// MemberSetup is only available to human managers and administrators.
type MemberSetup struct {
	Requests []ChangeRequest  `json:"requests"`
	Initial  []InitialAccount `json:"initial"`
}

// ChangeRequest shows the previous and proposed role before a human decides.
type ChangeRequest struct {
	Username    string    `json:"username,omitempty"`
	ID          uuid.UUID `json:"id"`
	Agent       string    `json:"agent"`
	Name        string    `json:"name"`
	Email       string    `json:"email"`
	CurrentRole string    `json:"currentRole"`
	Role        string    `json:"role"`
	Disable     bool      `json:"disable"`
	Stale       bool      `json:"stale"`
}

// InitialAccount has not received a login password yet.
type InitialAccount struct {
	Username string    `json:"username,omitempty"`
	ID       uuid.UUID `json:"id"`
	Email    string    `json:"email"`
	Name     string    `json:"name"`
}

// MemberSetup lists pending work without issuing any passwords.
func (s *Service) MemberSetup(ctx context.Context, actor Actor, project string) (MemberSetup, error) {
	out := MemberSetup{Requests: []ChangeRequest{}, Initial: []InitialAccount{}}
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err = m.permit(domain.ActionManage, false); err != nil {
			return err
		}
		if m.Role == domain.RoleManager {
			requests, err := q.ListMemberRequests(ctx, m.Project.ID)
			if err != nil {
				return err
			}
			for _, r := range requests {
				out.Requests = append(out.Requests, ChangeRequest{ID: r.ID, Agent: r.Agent, Name: r.Name, Username: r.Username, Email: r.Email, CurrentRole: r.CurrentRole, Role: r.Role, Disable: r.Disable, Stale: r.Stale})
			}
		}
		if m.Global == domain.GlobalAdmin {
			rows, err := q.ListInitialUsers(ctx, &m.Project.ID)
			if err != nil {
				return err
			}
			for _, u := range rows {
				out.Initial = append(out.Initial, InitialAccount{ID: u.ID, Username: u.Username, Email: u.Email, Name: u.Name})
			}
		}
		return nil
	})
	return out, err
}

// InitialPassword is returned once to an authenticated web administrator.
type InitialPassword struct {
	Username string `json:"username,omitempty"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// IssueInitialPasswords cannot reset an existing password, even after an admin reset.
func (s *Service) IssueInitialPasswords(ctx context.Context, actor Actor, project string, ids []uuid.UUID) ([]InitialPassword, error) {
	if len(ids) < 1 || len(ids) > 50 {
		return nil, invalid("body.ids", "select 1 to 50 users")
	}
	var out []InitialPassword
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.lockIntake(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if _, err = s.requireGlobal(ctx, q, actor, domain.GlobalManageUsers); err != nil {
			return err
		}
		for _, id := range ids {
			password := rand.Text()
			var hash string
			var hashErr error
			if err = s.withPassword(ctx, func() { hash, hashErr = HashPassword(password) }); err != nil {
				return err
			}
			if hashErr != nil {
				return hashErr
			}
			account, err := q.IssueInitialPassword(ctx, storedb.IssueInitialPasswordParams{ID: id, InitialProjectID: &m.Project.ID, PasswordHash: hash})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			if err = s.record(ctx, q, actor, ActivityInput{Action: "user.initial_issued", ObjectType: "user", ObjectID: &id, Label: accountLabel(account.Username, account.Email)}); err != nil {
				return err
			}
			out = append(out, InitialPassword{Username: account.Username, Email: account.Email, Password: password})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
