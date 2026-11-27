package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/store/storedb"
)

const (
	sessionIdle  = 30 * 24 * time.Hour
	sessionTouch = time.Hour
)

// BootstrapAdmin creates the first administrator when the database has no users.
// An empty email and password with no users returns ErrNoAdmin. A set but invalid
// pair returns a validation error so the process can refuse to start.
func (s *Service) BootstrapAdmin(ctx context.Context, email, password string) error {
	email = trim(email)
	if email == "" && password == "" {
		n, err := storedb.New(s.pool).CountUsers(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNoAdmin
		}
		return nil
	}
	if email == "" || password == "" || !validEmail(email) || !validPassword(password) {
		return invalid("env.ADMIN_EMAIL", "ADMIN_EMAIL must be an email and ADMIN_PASSWORD must be at least 12 characters")
	}
	return s.tx(ctx, map[string]string{"user_email_key": "env.ADMIN_EMAIL"}, func(q *storedb.Queries) error {
		n, err := q.CountUsers(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		return s.insertUser(ctx, q, System(SourceJob), email, emailLocal(email), password, true)
	})
}

// Login checks the email and password and opens a session.
// ip is the client address used for the 10-attempts-per-minute limit.
func (s *Service) Login(ctx context.Context, email, password, ip string) (LoginResult, error) {
	if !s.loginLimit.allow(loginLimitKey(ip)) {
		return LoginResult{}, ErrRateLimited
	}
	email = strings.ToLower(trim(email))
	var user storedb.User
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		row, err := q.GetUserByEmail(ctx, email)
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
	if user.ID == uuid.Nil || !matched || user.Status != "active" {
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
		token, hash, err := newSecret()
		if err != nil {
			return err
		}
		now := s.Now()
		if _, err := q.InsertSession(ctx, storedb.InsertSessionParams{
			TokenHash: hash, UserID: fresh.ID, ExpiresAt: now.Add(sessionIdle), LastSeenAt: now,
		}); err != nil {
			return err
		}
		result = LoginResult{Token: token, ExpiresAt: now.Add(sessionIdle), User: toUser(fresh)}
		return nil
	})
	return result, err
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
		view.User = User{ID: row.UserID, Email: row.Email, Name: row.Name, IsAdmin: row.IsAdmin, Status: row.UserStatus}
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
		return User{}, invalid("body.password", "use at least 12 characters")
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
		created = toUser(row)
		return nil
	})
	return created, err
}

// ListUsers returns people. Only an administrator can call it.
func (s *Service) ListUsers(ctx context.Context, actor Actor, limit, offset int) (Page[User], error) {
	lim, off, err := page(limit, offset)
	if err != nil {
		return Page[User]{}, err
	}
	var out Page[User]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireAdmin(ctx, q, actor); err != nil {
			return err
		}
		rows, err := q.ListUsers(ctx, storedb.ListUsersParams{Limit: lim, Offset: off})
		if err != nil {
			return err
		}
		total, err := q.CountUserRows(ctx)
		if err != nil {
			return err
		}
		items := make([]User, 0, len(rows))
		for _, row := range rows {
			items = append(items, toUser(row))
		}
		out = Page[User]{Items: items, Total: int(total)}
		return nil
	})
	return out, err
}

// UserPatch changes status, password or the administrator flag. Nil fields stay as they are.
type UserPatch struct {
	Status   *string
	Password *string
	IsAdmin  *bool
}

// UpdateUser applies a patch. Disabling a user or resetting a password deletes their sessions.
func (s *Service) UpdateUser(ctx context.Context, actor Actor, userID uuid.UUID, patch UserPatch) (User, error) {
	var updated User
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		admin, err := s.requireAdmin(ctx, q, actor)
		if err != nil {
			return err
		}
		row, err := q.GetUser(ctx, userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		status := row.Status
		if patch.Status != nil {
			status = trim(*patch.Status)
			if status != "active" && status != "disabled" {
				return invalid("body.status", "status must be active or disabled")
			}
			if status == "disabled" && userID == admin.ID {
				return forbid("you cannot disable your own account")
			}
		}
		isAdmin := row.IsAdmin
		if patch.IsAdmin != nil {
			isAdmin = *patch.IsAdmin
			if !isAdmin && userID == admin.ID {
				return forbid("you cannot remove your own administrator access")
			}
		}
		if patch.Password != nil && !validPassword(*patch.Password) {
			return invalid("body.password", "use at least 12 characters")
		}
		if status != row.Status {
			if err := q.SetUserStatus(ctx, storedb.SetUserStatusParams{ID: userID, Status: status}); err != nil {
				return err
			}
		}
		if patch.Password != nil {
			hash, err := HashPassword(*patch.Password)
			if err != nil {
				return err
			}
			if err := q.SetUserPassword(ctx, storedb.SetUserPasswordParams{ID: userID, PasswordHash: hash}); err != nil {
				return err
			}
		}
		if isAdmin != row.IsAdmin {
			if err := q.SetUserAdmin(ctx, storedb.SetUserAdminParams{ID: userID, IsAdmin: isAdmin}); err != nil {
				return err
			}
		}
		if status == "disabled" || patch.Password != nil {
			if err := q.DeleteUserSessions(ctx, userID); err != nil {
				return err
			}
		}
		if status == "disabled" && status != row.Status {
			ids, err := q.ListUserProjectIDs(ctx, &userID)
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := s.recomputeProjectReviews(ctx, q, actor, id); err != nil {
					return err
				}
			}
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			Action: "user.updated", ObjectType: "user", ObjectID: &userID, Label: row.Name,
			Detail: map[string]any{
				"before": map[string]any{"status": row.Status, "isAdmin": row.IsAdmin},
				"after":  map[string]any{"status": status, "isAdmin": isAdmin},
			},
		}); err != nil {
			return err
		}
		row.Status = status
		row.IsAdmin = isAdmin
		updated = toUser(row)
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

func toUser(row storedb.User) User {
	return User{ID: row.ID, Email: row.Email, Name: row.Name, IsAdmin: row.IsAdmin, Status: row.Status}
}

func emailLocal(email string) string {
	name, _, _ := strings.Cut(email, "@")
	return name
}
