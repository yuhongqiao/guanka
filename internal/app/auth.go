package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

const (
	sessionIdle  = 30 * 24 * time.Hour
	sessionTouch = time.Hour
)

const defaultAdminEmail = "admin@guanka.local"

// IssuedAdmin is the first administrator this process just created with a
// generated password. Password is empty when nothing was created, or when the
// deployer already chose ADMIN_PASSWORD.
type IssuedAdmin struct {
	Email    string
	Password string
}

// BootstrapAdmin creates the first administrator when the database has no users.
// An empty email and password creates admin@guanka.local with a random password
// and returns it once. A set but invalid pair returns a validation error so the
// process can refuse to start. A later start, or a second process that lost the
// race, returns an empty IssuedAdmin.
func (s *Service) BootstrapAdmin(ctx context.Context, email, password string) (IssuedAdmin, error) {
	email = trim(email)
	if email == "" && password == "" {
		return s.issueDefaultAdmin(ctx)
	}
	if email == "" || password == "" || !validEmail(email) || !validPassword(password) {
		return IssuedAdmin{}, invalid("env.ADMIN_EMAIL", "ADMIN_EMAIL must be an email and ADMIN_PASSWORD must be at least 8 characters")
	}
	err := s.tx(ctx, map[string]string{"user_email_key": "env.ADMIN_EMAIL"}, func(q *storedb.Queries) error {
		n, err := q.CountUsers(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		return s.insertUser(ctx, q, System(SourceJob), email, emailLocal(email), password, true)
	})
	return IssuedAdmin{}, err
}

func (s *Service) issueDefaultAdmin(ctx context.Context) (IssuedAdmin, error) {
	password, err := readablePassword()
	if err != nil {
		return IssuedAdmin{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return IssuedAdmin{}, err
	}
	issued := IssuedAdmin{Email: defaultAdminEmail, Password: password}
	err = s.tx(ctx, map[string]string{"user_email_key": "env.ADMIN_EMAIL"}, func(q *storedb.Queries) error {
		n, err := q.CountUsers(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			issued = IssuedAdmin{}
			return nil
		}
		id, err := q.InsertOrgUser(ctx, storedb.InsertOrgUserParams{
			Email: defaultAdminEmail, Name: "管理员", PasswordHash: hash,
			IsAdmin: true, GlobalRole: string(domain.GlobalAdmin), MustChangePassword: true,
		})
		if err != nil {
			return err
		}
		return s.record(ctx, q, System(SourceJob), ActivityInput{
			Action: "user.created", ObjectType: "user", ObjectID: &id, Label: defaultAdminEmail,
		})
	})
	if err != nil {
		var exists *AlreadyExistsError
		if errors.As(err, &exists) {
			return IssuedAdmin{}, nil
		}
		return IssuedAdmin{}, err
	}
	return issued, nil
}

// Login checks the username or email and password and opens a session.
// ip is the client address used for the 10-attempts-per-minute limit.
func (s *Service) Login(ctx context.Context, login, password, ip string) (LoginResult, error) {
	if !s.loginLimit.allow(loginLimitKey(ip)) {
		return LoginResult{}, ErrRateLimited
	}
	login = strings.ToLower(trim(login))
	var user storedb.User
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		row, err := q.GetUserByLogin(ctx, login)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		user = row
		return nil
	})
	if err != nil {
		return LoginResult{}, err
	}
	// Hashing stays outside the transaction and shares a small set of slots.
	// A missing or disabled account is hashed too, so it takes as long as a wrong password.
	matched := false
	if err := s.withPassword(ctx, func() {
		if user.ID == uuid.Nil {
			burnPasswordTime(password)
			return
		}
		matched = CheckPassword(user.PasswordHash, password)
	}); err != nil {
		return LoginResult{}, err
	}
	if user.ID != uuid.Nil && user.Status == "active" && loginLock(user).Locked(s.Now()) {
		return LoginResult{}, ErrAccountLocked
	}
	if user.ID == uuid.Nil || !matched || user.Status != "active" {
		if user.ID != uuid.Nil && user.Status == "active" {
			locked, err := s.noteLoginFailure(ctx, user.ID)
			if err != nil {
				return LoginResult{}, err
			}
			if locked {
				return LoginResult{}, ErrAccountLocked
			}
		}
		return LoginResult{}, ErrInvalidCredentials
	}
	var result LoginResult
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		fresh, err := q.GetUser(ctx, user.ID)
		if err != nil {
			return err
		}
		if fresh.Status != "active" {
			return ErrInvalidCredentials
		}
		if loginLock(fresh).Locked(s.Now()) {
			return ErrAccountLocked
		}
		opened, err := s.openSession(ctx, q, fresh)
		if err != nil {
			return err
		}
		result = opened
		return nil
	})
	return result, err
}

// RegistrationInput also accepts the existing email-only registration form.
type RegistrationInput struct {
	Name     string `json:"name" maxLength:"128"`
	Username string `json:"username,omitempty"`
	Email    string `json:"email,omitempty"`
	Password string `json:"password"`
}

// Register creates an ordinary account and signs it in. The person chose the
// password, so they are not asked to change it. The same address cannot register twice.
func (s *Service) Register(ctx context.Context, in RegistrationInput, ip string) (LoginResult, error) {
	if !s.loginLimit.allow(loginLimitKey(ip)) {
		return LoginResult{}, ErrRateLimited
	}
	name := trim(in.Name)
	username := strings.ToLower(trim(in.Username))
	password := in.Password
	email := strings.ToLower(trim(in.Email))
	if name == "" || strings.ContainsRune(name, 0) {
		return LoginResult{}, invalid("body.name", "enter a name")
	}
	if err := validateIdentity(username, email); err != nil {
		return LoginResult{}, err
	}
	if !validPassword(password) {
		return LoginResult{}, invalid("body.password", "use at least 8 characters")
	}
	var open bool
	var domains []string
	if err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		stored, _, err := loadSignup(ctx, q)
		if err != nil {
			return err
		}
		open = domain.SignupOpen(s.signupFromEnv.Load(), stored.AllowSignup)
		domains = stored.EmailDomains
		return nil
	}); err != nil {
		return LoginResult{}, err
	}
	if !open {
		return LoginResult{}, &domain.Violation{Code: domain.CodeForbidden, Message: "sign-up is closed"}
	}
	if !domain.EmailDomainAllowed(email, domains, true) {
		return LoginResult{}, &domain.Violation{Code: domain.CodeSignupDomainDenied, Message: "this email domain cannot register"}
	}
	var hash string
	var hashErr error
	if err := s.withPassword(ctx, func() { hash, hashErr = HashPassword(password) }); err != nil {
		return LoginResult{}, err
	}
	if hashErr != nil {
		return LoginResult{}, hashErr
	}
	var result LoginResult
	err := s.tx(ctx, accountKeys, func(q *storedb.Queries) error {
		id, err := q.InsertOrgUser(ctx, storedb.InsertOrgUserParams{
			Username: username, Email: email, Name: name, PasswordHash: hash,
			GlobalRole: string(domain.GlobalUser), MustChangePassword: false,
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, System(SourceWeb), ActivityInput{
			Action: "user.created", ObjectType: "user", ObjectID: &id, Label: accountLabel(username, email),
		}); err != nil {
			return err
		}
		row, err := q.GetUser(ctx, id)
		if err != nil {
			return err
		}
		opened, err := s.openSession(ctx, q, row)
		if err != nil {
			return err
		}
		result = opened
		return nil
	})
	return result, err
}

func (s *Service) openSession(ctx context.Context, q *storedb.Queries, fresh storedb.User) (LoginResult, error) {
	token, hash, err := newSecret()
	if err != nil {
		return LoginResult{}, err
	}
	now := s.Now()
	if _, err := q.InsertSession(ctx, storedb.InsertSessionParams{
		TokenHash: hash, UserID: fresh.ID, ExpiresAt: now.Add(sessionIdle), LastSeenAt: now,
	}); err != nil {
		return LoginResult{}, err
	}
	if err := q.SetLastLogin(ctx, storedb.SetLastLoginParams{ID: fresh.ID, LastLoginAt: &now}); err != nil {
		return LoginResult{}, err
	}
	fresh.LastLoginAt = &now
	fresh.FailedLogins = 0
	fresh.FailedWindowAt = nil
	fresh.LockedUntil = nil
	return LoginResult{Token: token, ExpiresAt: now.Add(sessionIdle), User: toUser(fresh, now)}, nil
}

func (s *Service) noteLoginFailure(ctx context.Context, userID uuid.UUID) (bool, error) {
	locked := false
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		row, err := q.GetUser(ctx, userID)
		if err != nil {
			return err
		}
		now := s.Now()
		next := loginLock(row).Fail(now)
		locked = next.Locked(now)
		return q.SetLoginFailure(ctx, storedb.SetLoginFailureParams{
			ID: userID, FailedLogins: int32(next.Failures), FailedWindowAt: timePtr(next.Window), LockedUntil: timePtr(next.Until),
		})
	})
	return locked, err
}

// Logout deletes the session for token. An unknown token still succeeds.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		return q.DeleteSessionByToken(ctx, hashToken(token))
	})
}

// Session is the person behind a cookie, and whether the idle timer was extended.
type Session struct {
	User      User
	Renewed   bool
	ExpiresAt time.Time
}

// CurrentUser returns the person for a session token and slides the idle expiry.
// An expired or disabled session is deleted in its own transaction, so the delete
// is not rolled back with the unauthenticated error.
func (s *Service) CurrentUser(ctx context.Context, token string) (Session, error) {
	var view Session
	var drop bool
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		row, err := q.GetSessionByToken(ctx, hashToken(token))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUnauthenticated
		}
		if err != nil {
			return err
		}
		now := s.Now()
		if !row.ExpiresAt.After(now) || row.UserStatus != "active" {
			drop = true
			return ErrUnauthenticated
		}
		if !row.LastSeenAt.After(now.Add(-sessionTouch)) {
			n, err := q.TouchSession(ctx, storedb.TouchSessionParams{
				ID: row.SessionID, LastSeenAt: now, ExpiresAt: now.Add(sessionIdle), LastSeenAt_2: now.Add(-sessionTouch),
			})
			if err != nil {
				return err
			}
			if n > 0 {
				view.Renewed = true
				view.ExpiresAt = now.Add(sessionIdle)
			}
		}
		view.User = userFromSession(row, s.Now())
		return nil
	})
	if drop {
		_ = s.tx(ctx, nil, func(q *storedb.Queries) error {
			return q.DeleteSessionByToken(ctx, hashToken(token))
		})
	}
	return view, err
}

// CreateUser adds a person. Only an administrator can call it.
func (s *Service) CreateUser(ctx context.Context, actor Actor, email, name, password string, isAdmin bool) (User, error) {
	email = strings.ToLower(trim(email))
	name = trim(name)
	if !validEmail(email) {
		return User{}, invalid("body.email", "enter an email address")
	}
	if name == "" {
		return User{}, invalid("body.name", "enter a name")
	}
	if !validPassword(password) {
		return User{}, invalid("body.password", "use at least 8 characters")
	}
	var created User
	err := s.tx(ctx, map[string]string{"user_email_key": "body.email"}, func(q *storedb.Queries) error {
		if _, err := s.requireAdmin(ctx, q, actor); err != nil {
			return err
		}
		if err := s.insertUser(ctx, q, actor, email, name, password, isAdmin); err != nil {
			return err
		}
		row, err := q.GetUserByEmail(ctx, email)
		if err != nil {
			return err
		}
		created = toUser(row, s.Now())
		return nil
	})
	return created, err
}

// UserQuery filters the company directory. Empty fields mean "any".
type UserQuery struct {
	Text         string
	Role         string
	Status       string
	DepartmentID *uuid.UUID
	Limit        int
	Offset       int
}

// ListUsers returns people. A system administrator or a manager can call it.
func (s *Service) ListUsers(ctx context.Context, actor Actor, query UserQuery) (Page[User], error) {
	lim, off, err := page(query.Limit, query.Offset)
	if err != nil {
		return Page[User]{}, err
	}
	query.Text = strings.ToLower(trim(query.Text))
	query.Role = trim(query.Role)
	query.Status = trim(query.Status)
	if query.Role != "" && !domain.GlobalRole(query.Role).Valid() {
		return Page[User]{}, invalid("query.role", "role must be admin, manager or user")
	}
	if query.Status != "" && query.Status != "active" && query.Status != "disabled" && query.Status != "locked" {
		return Page[User]{}, invalid("query.status", "status must be active, disabled or locked")
	}
	var out Page[User]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireGlobal(ctx, q, actor, domain.GlobalViewOrg); err != nil {
			return err
		}
		args := storedb.SearchUsersParams{
			Query: query.Text, DepartmentID: query.DepartmentID, Role: query.Role, Status: query.Status,
			AsOf: s.Now(), RowLimit: lim, RowOffset: off,
		}
		rows, err := q.SearchUsers(ctx, args)
		if err != nil {
			return err
		}
		total, err := q.CountSearchUsers(ctx, storedb.CountSearchUsersParams{
			Query: query.Text, DepartmentID: query.DepartmentID, Role: query.Role, Status: query.Status, AsOf: s.Now(),
		})
		if err != nil {
			return err
		}
		items := make([]User, 0, len(rows))
		for _, row := range rows {
			item := toUser(storedb.User{
				ID: row.ID, Username: row.Username, Email: row.Email, Name: row.Name, IsAdmin: row.IsAdmin, Status: row.Status,
				DepartmentID: row.DepartmentID, JobTitle: row.JobTitle, Phone: row.Phone, GlobalRole: row.GlobalRole,
				LockedUntil: row.LockedUntil, LastLoginAt: row.LastLoginAt, MustChangePassword: row.MustChangePassword,
				EmailNotify: row.EmailNotify,
			}, s.Now())
			item.DepartmentName = row.DepartmentName
			items = append(items, item)
		}
		out = Page[User]{Items: items, Total: int(total)}
		return nil
	})
	return out, err
}

// UserPatch changes an account. Nil fields stay as they are.
// DepartmentSet with a nil DepartmentID clears the department.
type UserPatch struct {
	Status        *string
	Password      *string
	IsAdmin       *bool
	Name          *string
	JobTitle      *string
	Phone         *string
	GlobalRole    *string
	DepartmentID  *uuid.UUID
	DepartmentSet bool
	Unlock        bool
}

func (s *Service) disableAccount(ctx context.Context, q *storedb.Queries, actor Actor, id uuid.UUID) error {
	if err := q.SetUserStatus(ctx, storedb.SetUserStatusParams{ID: id, Status: "disabled"}); err != nil {
		return err
	}
	if err := q.DeleteUserSessions(ctx, id); err != nil {
		return err
	}
	ids, err := q.ListUserProjectIDs(ctx, &id)
	if err != nil {
		return err
	}
	for _, projectID := range ids {
		if err := s.recomputeProjectReviews(ctx, q, actor, projectID); err != nil {
			return err
		}
	}
	return nil
}

func saveUserProfile(ctx context.Context, q *storedb.Queries, row *storedb.User, patch UserPatch) error {
	if patch.Name != nil {
		row.Name = trim(*patch.Name)
		if row.Name == "" {
			return invalid("body.name", "enter a name")
		}
	}
	if patch.JobTitle != nil {
		row.JobTitle = trim(*patch.JobTitle)
	}
	if patch.Phone != nil {
		row.Phone = trim(*patch.Phone)
	}
	if patch.DepartmentSet {
		row.DepartmentID = patch.DepartmentID
		if patch.DepartmentID != nil {
			if _, err := q.GetDepartment(ctx, *patch.DepartmentID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return invalid("body.departmentId", "unknown department")
				}
				return err
			}
		}
	}
	return q.UpdateUserProfile(ctx, storedb.UpdateUserProfileParams{ID: row.ID, Name: row.Name, JobTitle: row.JobTitle, Phone: row.Phone, DepartmentID: row.DepartmentID, EmailNotify: row.EmailNotify})
}

// MemberProfilePatch deliberately excludes login, status, passwords and roles.
type MemberProfilePatch struct {
	Name         *string
	JobTitle     *string
	DepartmentID *uuid.UUID
}

func (s *Service) EditUserByAgent(ctx context.Context, actor Actor, project string, id uuid.UUID, login string, in MemberProfilePatch) error {
	if trim(login) == "" || (in.Name == nil && in.JobTitle == nil && in.DepartmentID == nil) {
		return invalid("body", "provide an exact login and at least one profile field")
	}
	return s.changeMemberAccount(ctx, actor, project, id, trim(login), in, "")
}

// DisableUserByAgent never changes passwords, roles or historical ownership.
func (s *Service) DisableUserByAgent(ctx context.Context, actor Actor, project string, id uuid.UUID, login, reason string) error {
	login, reason = trim(login), trim(reason)
	if login == "" || reason == "" {
		return invalid("body", "provide the exact login and a reason")
	}
	return s.changeMemberAccount(ctx, actor, project, id, login, MemberProfilePatch{}, reason)
}

func (s *Service) changeMemberAccount(ctx context.Context, actor Actor, project string, id uuid.UUID, login string, patch MemberProfilePatch, disableReason string) error {
	disabling := disableReason != ""
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.lockIntake(ctx, q, actor, project)
		if err != nil {
			return err
		}
		granted := m.AgentGrants.EditUsers
		if disabling {
			granted = m.AgentGrants.DisableUsers
		}
		if v := domain.AllowDelegation(m.Role, granted); v != nil {
			return v
		}
		member, err := q.GetActiveHumanMember(ctx, storedb.GetActiveHumanMemberParams{ProjectID: m.Project.ID, UserID: &id})
		if err != nil {
			return err
		}
		u, err := q.LockUser(ctx, id)
		if err != nil {
			return err
		}
		ids, err := q.ListUserProjectIDs(ctx, &id)
		if err != nil {
			return err
		}
		protected, err := q.ProtectedAccount(ctx, id)
		if err != nil {
			return err
		}
		protected = protected || id == actor.OwnerID || u.Status != "active" || u.IsAdmin
		if v := domain.CanManageMemberAccount(domain.GlobalRole(u.GlobalRole), domain.Role(member.Role), protected, len(ids) == 1 && ids[0] == m.Project.ID); v != nil {
			return v
		}
		if !strings.EqualFold(login, u.Username) && !strings.EqualFold(login, u.Email) {
			return ErrConflict
		}
		detail := map[string]any{}
		if disabling {
			if err := s.disableAccount(ctx, q, actor, id); err != nil {
				return err
			}
			detail["before"] = map[string]string{"status": "active"}
			detail["after"] = map[string]string{"status": "disabled"}
			detail["reason"] = disableReason
		} else {
			in := UserPatch{Name: patch.Name, JobTitle: patch.JobTitle, DepartmentID: patch.DepartmentID, DepartmentSet: patch.DepartmentID != nil}
			if err := saveUserProfile(ctx, q, &u, in); err != nil {
				return err
			}
			detail["profile"] = true
		}
		return s.record(ctx, q, actor, ActivityInput{ProjectID: &m.Project.ID, Action: "user.updated", ObjectType: "user", ObjectID: &id, Label: u.Name, Detail: detail})
	})
}

// UpdateUser applies a patch. Disabling a user or resetting a password deletes their sessions.
func (s *Service) UpdateUser(ctx context.Context, actor Actor, userID uuid.UUID, patch UserPatch) (User, error) {
	var updated User
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		admin, err := s.requireAdmin(ctx, q, actor)
		if err != nil {
			return err
		}
		row, err := q.LockUser(ctx, userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		beforeStatus, beforeRole := row.Status, row.GlobalRole
		status := row.Status
		if patch.Status != nil {
			status = trim(*patch.Status)
			if status != "active" && status != "disabled" {
				return invalid("body.status", "status must be active or disabled")
			}
		}
		role := domain.GlobalRole(row.GlobalRole)
		if patch.GlobalRole != nil {
			role = domain.GlobalRole(trim(*patch.GlobalRole))
			if !role.Valid() {
				return invalid("body.globalRole", "role must be admin, manager or user")
			}
		} else if patch.IsAdmin != nil {
			if *patch.IsAdmin {
				role = domain.GlobalAdmin
			} else {
				role = domain.GlobalUser
			}
		}
		if patch.Name != nil || patch.JobTitle != nil || patch.Phone != nil || patch.DepartmentSet {
			if err := saveUserProfile(ctx, q, &row, patch); err != nil {
				return err
			}
		}
		if patch.Password != nil && !validPassword(*patch.Password) {
			return invalid("body.password", "use at least 8 characters")
		}
		self := userID == admin.ID
		removing := row.GlobalRole == string(domain.GlobalAdmin) && row.Status == "active" &&
			(status != "active" || role != domain.GlobalAdmin)
		if removing {
			n, err := q.CountActiveAdmins(ctx)
			if err != nil {
				return err
			}
			if v := domain.KeepLastAdmin(int(n), true); v != nil {
				return v
			}
		}
		disabling := status == "disabled" && status != row.Status
		if disabling {
			if v := domain.CanDisableSelf(self); v != nil {
				return v
			}
		}
		if role != domain.GlobalRole(row.GlobalRole) {
			if v := domain.CanChangeOwnRole(self, role); v != nil {
				return v
			}
		}
		if disabling {
			if err := s.disableAccount(ctx, q, actor, userID); err != nil {
				return err
			}
		} else if status != row.Status {
			if err := q.SetUserStatus(ctx, storedb.SetUserStatusParams{ID: userID, Status: status}); err != nil {
				return err
			}
		}
		if patch.Password != nil {
			hash, err := HashPassword(*patch.Password)
			if err != nil {
				return err
			}
			if err := q.SetUserPassword(ctx, storedb.SetUserPasswordParams{ID: userID, PasswordHash: hash, MustChangePassword: true}); err != nil {
				return err
			}
			row.MustChangePassword = true
		}
		if string(role) != row.GlobalRole {
			if err := q.SetUserGlobalRole(ctx, storedb.SetUserGlobalRoleParams{ID: userID, GlobalRole: string(role)}); err != nil {
				return err
			}
			row.GlobalRole = string(role)
			row.IsAdmin = role == domain.GlobalAdmin
		}
		if patch.Unlock {
			if err := q.SetLoginFailure(ctx, storedb.SetLoginFailureParams{ID: userID}); err != nil {
				return err
			}
			row.LockedUntil = nil
			row.FailedLogins = 0
			row.FailedWindowAt = nil
		}
		if (status == "disabled" || patch.Password != nil) && !disabling {
			if err := q.DeleteUserSessions(ctx, userID); err != nil {
				return err
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			Action: "user.updated", ObjectType: "user", ObjectID: &userID, Label: row.Name,
			Detail: map[string]any{
				"before": map[string]any{"status": beforeStatus, "globalRole": beforeRole},
				"after":  map[string]any{"status": status, "globalRole": string(role)},
			},
		}); err != nil {
			return err
		}
		row.Status = status
		updated = toUser(row, s.Now())
		return nil
	})
	return updated, err
}

func (s *Service) insertUser(ctx context.Context, q *storedb.Queries, actor Actor, email, name, password string, isAdmin bool) error {
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	id, err := q.InsertUser(ctx, storedb.InsertUserParams{
		Email: strings.ToLower(email), Name: name, PasswordHash: hash, IsAdmin: isAdmin,
	})
	if err != nil {
		return err
	}
	return s.record(ctx, q, actor, ActivityInput{
		Action: "user.created", ObjectType: "user", ObjectID: &id, Label: strings.ToLower(email),
	})
}

func (s *Service) requireAdmin(ctx context.Context, q *storedb.Queries, actor Actor) (storedb.User, error) {
	if actor.Kind != KindHuman {
		return storedb.User{}, forbid("only an administrator can do that")
	}
	row, err := q.GetUser(ctx, actor.UserID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && row.Status != "active" {
		return storedb.User{}, ErrUnauthenticated
	}
	if err != nil {
		return storedb.User{}, err
	}
	if !row.IsAdmin {
		return storedb.User{}, forbid("only an administrator can do that")
	}
	return row, nil
}

func toUser(row storedb.User, now time.Time) User {
	return User{
		ID: row.ID, Username: row.Username, Email: row.Email, Name: row.Name, IsAdmin: row.IsAdmin, Status: row.Status,
		GlobalRole: row.GlobalRole, JobTitle: row.JobTitle, Phone: row.Phone, DepartmentID: row.DepartmentID,
		EmailNotify: row.Email != "" && row.EmailNotify, MustChangePassword: row.MustChangePassword, LastLoginAt: row.LastLoginAt,
		Locked: row.LockedUntil != nil && row.LockedUntil.After(now),
	}
}

func userFromSession(row storedb.GetSessionByTokenRow, now time.Time) User {
	return User{
		ID: row.UserID, Username: row.Username, Email: row.Email, Name: row.Name, IsAdmin: row.IsAdmin, Status: row.UserStatus,
		GlobalRole: row.GlobalRole, JobTitle: row.JobTitle, Phone: row.Phone, DepartmentID: row.DepartmentID,
		EmailNotify: row.Email != "" && row.EmailNotify, MustChangePassword: row.MustChangePassword, LastLoginAt: row.LastLoginAt,
		Locked: row.LockedUntil != nil && row.LockedUntil.After(now),
	}
}

func loginLock(row storedb.User) domain.LoginLock {
	lock := domain.LoginLock{Failures: int(row.FailedLogins)}
	if row.FailedWindowAt != nil {
		lock.Window = *row.FailedWindowAt
	}
	if row.LockedUntil != nil {
		lock.Until = *row.LockedUntil
	}
	return lock
}

func timePtr(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

func emailLocal(email string) string {
	name, _, _ := strings.Cut(email, "@")
	return name
}
