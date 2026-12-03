package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// AccountInput is a person added by an administrator. The initial password must be changed at the next login.
type AccountInput struct {
	Email        string
	Name         string
	Password     string
	JobTitle     string
	Phone        string
	GlobalRole   string
	DepartmentID *uuid.UUID
}

// CreateAccount adds a person who must change the initial password.
func (s *Service) CreateAccount(ctx context.Context, actor Actor, in AccountInput) (User, error) {
	in.Email = strings.ToLower(trim(in.Email))
	in.Name = trim(in.Name)
	in.JobTitle = trim(in.JobTitle)
	in.Phone = trim(in.Phone)
	in.GlobalRole = trim(in.GlobalRole)
	if in.GlobalRole == "" {
		in.GlobalRole = string(domain.GlobalUser)
	}
	if !validEmail(in.Email) {
		return User{}, invalid("body.email", "enter an email address")
	}
	if in.Name == "" {
		return User{}, invalid("body.name", "enter a name")
	}
	if !validPassword(in.Password) {
		return User{}, invalid("body.password", "use at least 12 characters")
	}
	if !domain.GlobalRole(in.GlobalRole).Valid() {
		return User{}, invalid("body.globalRole", "role must be admin, manager or user")
	}
	var created User
	err := s.tx(ctx, map[string]string{"user_email_key": "body.email"}, func(q *storedb.Queries) error {
		if _, err := s.requireGlobal(ctx, q, actor, domain.GlobalManageUsers); err != nil {
			return err
		}
		if in.DepartmentID != nil {
			if _, err := q.GetDepartment(ctx, *in.DepartmentID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return invalid("body.departmentId", "unknown department")
				}
				return err
			}
		}
		hash, err := HashPassword(in.Password)
		if err != nil {
			return err
		}
		id, err := q.InsertOrgUser(ctx, storedb.InsertOrgUserParams{
			Email: in.Email, Name: in.Name, PasswordHash: hash,
			IsAdmin: in.GlobalRole == string(domain.GlobalAdmin), DepartmentID: in.DepartmentID,
			JobTitle: in.JobTitle, Phone: in.Phone, GlobalRole: in.GlobalRole, MustChangePassword: true,
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			Action: "user.created", ObjectType: "user", ObjectID: &id, Label: in.Email,
		}); err != nil {
			return err
		}
		row, err := q.GetUser(ctx, id)
		if err != nil {
			return err
		}
		created, err = s.withDepartment(ctx, q, row)
		return err
	})
	return created, err
}

// BatchLine is one row of a bulk import.
type BatchLine struct {
	Line  int    `json:"line"`
	Email string `json:"email,omitempty"`
	OK    bool   `json:"ok"`
	Code  string `json:"code,omitempty"`
}

// BatchCreateUsers adds people from lines of "name,email,department".
// Each line is saved on its own, so one bad line does not undo the others.
// The text is the pasted lines or the contents of a CSV file.
func (s *Service) BatchCreateUsers(ctx context.Context, actor Actor, password, text string) ([]BatchLine, error) {
	if !validPassword(password) {
		return nil, invalid("body.password", "use at least 12 characters")
	}
	rows, err := parseBatch(text)
	if err != nil {
		return nil, err
	}
	if err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		_, err := s.requireGlobal(ctx, q, actor, domain.GlobalManageUsers)
		return err
	}); err != nil {
		return nil, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	out := make([]BatchLine, 0, len(rows))
	for _, row := range rows {
		line := BatchLine{Line: row.line, Email: strings.ToLower(trim(row.email))}
		err := s.tx(ctx, map[string]string{"user_email_key": "body.email"}, func(q *storedb.Queries) error {
			if _, err := s.requireGlobal(ctx, q, actor, domain.GlobalManageUsers); err != nil {
				return err
			}
			if trim(row.name) == "" || !validEmail(line.Email) {
				return errBatchBadLine
			}
			var departmentID *uuid.UUID
			if trim(row.department) != "" {
				found, err := q.ListDepartmentsByName(ctx, trim(row.department))
				if err != nil {
					return err
				}
				if len(found) == 0 {
					return errBatchDepartmentMissing
				}
				if len(found) > 1 {
					return errBatchDepartmentAmbiguous
				}
				departmentID = &found[0].ID
			}
			id, err := q.InsertOrgUser(ctx, storedb.InsertOrgUserParams{
				Email: line.Email, Name: trim(row.name), PasswordHash: hash,
				GlobalRole: string(domain.GlobalUser), DepartmentID: departmentID, MustChangePassword: true,
			})
			if err != nil {
				return err
			}
			return s.record(ctx, q, actor, ActivityInput{
				Action: "user.created", ObjectType: "user", ObjectID: &id, Label: line.Email,
			})
		})
		if err == nil {
			line.OK = true
		} else {
			line.Code = batchCode(err)
		}
		out = append(out, line)
	}
	return out, nil
}

type batchRow struct {
	line       int
	name       string
	email      string
	department string
}

func parseBatch(text string) ([]batchRow, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var rows []batchRow
	for i, raw := range strings.Split(text, "\n") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		parts := strings.Split(raw, ",")
		if len(rows) == 0 && len(parts) >= 1 {
			head := strings.ToLower(trim(parts[0]))
			if head == "姓名" || head == "name" {
				continue
			}
		}
		row := batchRow{line: i + 1}
		if len(parts) >= 1 {
			row.name = parts[0]
		}
		if len(parts) >= 2 {
			row.email = parts[1]
		}
		if len(parts) >= 3 {
			row.department = parts[2]
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, invalid("body.text", "paste at least one line")
	}
	return rows, nil
}

// batchLineError is one row's failure. The text is the code on that row, not an API error code.
type batchLineError string

func (e batchLineError) Error() string { return string(e) }

const (
	errBatchBadLine             batchLineError = "BAD_LINE"
	errBatchDepartmentMissing   batchLineError = "DEPARTMENT_NOT_FOUND"
	errBatchDepartmentAmbiguous batchLineError = "DEPARTMENT_AMBIGUOUS"
)

func batchCode(err error) string {
	var line batchLineError
	if errors.As(err, &line) {
		return string(line)
	}
	var invalid *ValidationError
	if errors.As(err, &invalid) {
		return "VALIDATION_FAILED"
	}
	var exists *AlreadyExistsError
	if errors.As(err, &exists) {
		return "ALREADY_EXISTS"
	}
	if errors.Is(err, ErrNotFound) {
		return "NOT_FOUND"
	}
	return "INTERNAL"
}

// ProfileInput is what a person may change about themselves.
type ProfileInput struct {
	Name        string
	Phone       string
	JobTitle    string
	EmailNotify bool
}

// GetMe returns the caller's own account, including the department name.
func (s *Service) GetMe(ctx context.Context, actor Actor) (User, error) {
	var out User
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		if actor.Kind != KindHuman {
			return ErrUnauthenticated
		}
		row, err := q.GetUser(ctx, actor.UserID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrUnauthenticated
			}
			return err
		}
		if row.Status != "active" {
			return ErrUnauthenticated
		}
		out, err = s.withDepartment(ctx, q, row)
		return err
	})
	return out, err
}

// UpdateProfile changes the caller's name, phone, job title and mail switch.
func (s *Service) UpdateProfile(ctx context.Context, actor Actor, in ProfileInput) (User, error) {
	in.Name = trim(in.Name)
	in.Phone = trim(in.Phone)
	in.JobTitle = trim(in.JobTitle)
	if in.Name == "" {
		return User{}, invalid("body.name", "enter a name")
	}
	var out User
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		if actor.Kind != KindHuman {
			return ErrUnauthenticated
		}
		row, err := q.GetUser(ctx, actor.UserID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrUnauthenticated
			}
			return err
		}
		if err := q.UpdateUserProfile(ctx, storedb.UpdateUserProfileParams{
			ID: row.ID, Name: in.Name, JobTitle: in.JobTitle, Phone: in.Phone,
			DepartmentID: row.DepartmentID, EmailNotify: in.EmailNotify,
		}); err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			Action: "user.updated", ObjectType: "user", ObjectID: &row.ID, Label: in.Name,
		}); err != nil {
			return err
		}
		row.Name = in.Name
		row.JobTitle = in.JobTitle
		row.Phone = in.Phone
		row.EmailNotify = in.EmailNotify
		out, err = s.withDepartment(ctx, q, row)
		return err
	})
	return out, err
}

// ChangePassword checks the current password, stores the new one, and drops every other session.
func (s *Service) ChangePassword(ctx context.Context, actor Actor, oldPassword, newPassword, token string) error {
	if !validPassword(newPassword) {
		return invalid("body.password", "use at least 12 characters")
	}
	if oldPassword == "" {
		return invalid("body.oldPassword", "enter the current password")
	}
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		if actor.Kind != KindHuman {
			return ErrUnauthenticated
		}
		row, err := q.GetUser(ctx, actor.UserID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrUnauthenticated
			}
			return err
		}
		if !CheckPassword(row.PasswordHash, oldPassword) {
			return invalid("body.oldPassword", "the current password is wrong")
		}
		hash, err := HashPassword(newPassword)
		if err != nil {
			return err
		}
		if err := q.SetUserPassword(ctx, storedb.SetUserPasswordParams{
			ID: row.ID, PasswordHash: hash, MustChangePassword: false,
		}); err != nil {
			return err
		}
		if err := q.DeleteOtherSessions(ctx, storedb.DeleteOtherSessionsParams{
			UserID: row.ID, TokenHash: hashToken(token),
		}); err != nil {
			return err
		}
		return s.record(ctx, q, actor, ActivityInput{
			Action: "user.password_changed", ObjectType: "user", ObjectID: &row.ID, Label: row.Email,
		})
	})
}

// Department is one node of the company tree.
type Department struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	ParentID   *uuid.UUID `json:"parentId,omitempty"`
	LeaderID   *uuid.UUID `json:"leaderId,omitempty"`
	LeaderName string     `json:"leaderName,omitempty"`
	SortOrder  int        `json:"sortOrder"`
	UserCount  int        `json:"userCount"`
}

// DepartmentMember is a person shown on the department page.
type DepartmentMember struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Email      string    `json:"email"`
	JobTitle   string    `json:"jobTitle,omitempty"`
	GlobalRole string    `json:"globalRole"`
	Status     string    `json:"status"`
}

// DepartmentInput creates or edits a department.
type DepartmentInput struct {
	Name      string
	ParentID  *uuid.UUID
	LeaderID  *uuid.UUID
	SortOrder int
}

// ListDepartments returns the whole tree as a flat list. Members of one department come from ListDepartmentMembers.
func (s *Service) ListDepartments(ctx context.Context, actor Actor) ([]Department, error) {
	var out []Department
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireGlobal(ctx, q, actor, domain.GlobalViewOrg); err != nil {
			return err
		}
		rows, err := q.ListDepartments(ctx)
		if err != nil {
			return err
		}
		out = make([]Department, 0, len(rows))
		for _, row := range rows {
			out = append(out, Department{
				ID: row.ID, Name: row.Name, ParentID: row.ParentID, LeaderID: row.LeaderID,
				LeaderName: row.LeaderName, SortOrder: int(row.SortOrder), UserCount: int(row.UserCount),
			})
		}
		return nil
	})
	return out, err
}

// AccountProject is one project a person belongs to.
type AccountProject struct {
	ID     uuid.UUID `json:"id"`
	Code   string    `json:"code"`
	Name   string    `json:"name"`
	Role   string    `json:"role"`
	Status string    `json:"status"`
}

// GetAccount returns one person for someone who can see the organization.
func (s *Service) GetAccount(ctx context.Context, actor Actor, id uuid.UUID) (User, error) {
	var out User
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireGlobal(ctx, q, actor, domain.GlobalViewOrg); err != nil {
			return err
		}
		row, err := q.GetUser(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out, err = s.withDepartment(ctx, q, row)
		return err
	})
	return out, err
}

// ListAccountProjects returns every project membership for one person, including paused ones.
func (s *Service) ListAccountProjects(ctx context.Context, actor Actor, id uuid.UUID) ([]AccountProject, error) {
	var out []AccountProject
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireGlobal(ctx, q, actor, domain.GlobalViewOrg); err != nil {
			return err
		}
		if _, err := q.GetUser(ctx, id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		rows, err := q.ListUserMemberships(ctx, &id)
		if err != nil {
			return err
		}
		out = make([]AccountProject, 0, len(rows))
		for _, row := range rows {
			out = append(out, AccountProject{ID: row.ID, Code: row.Code, Name: row.Name, Role: row.Role, Status: row.Status})
		}
		return nil
	})
	return out, err
}

// ListDepartmentMembers returns the people in one department.
func (s *Service) ListDepartmentMembers(ctx context.Context, actor Actor, id uuid.UUID) ([]DepartmentMember, error) {
	var out []DepartmentMember
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireGlobal(ctx, q, actor, domain.GlobalViewOrg); err != nil {
			return err
		}
		if _, err := q.GetDepartment(ctx, id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		rows, err := q.ListDepartmentMembers(ctx, &id)
		if err != nil {
			return err
		}
		out = make([]DepartmentMember, 0, len(rows))
		for _, row := range rows {
			out = append(out, DepartmentMember{
				ID: row.ID, Name: row.Name, Email: row.Email, JobTitle: row.JobTitle,
				GlobalRole: row.GlobalRole, Status: row.Status,
			})
		}
		return nil
	})
	return out, err
}

// CreateDepartment adds a department.
func (s *Service) CreateDepartment(ctx context.Context, actor Actor, in DepartmentInput) (Department, error) {
	in.Name = trim(in.Name)
	if in.Name == "" {
		return Department{}, invalid("body.name", "enter a name")
	}
	var out Department
	err := s.tx(ctx, departmentConstraints(), func(q *storedb.Queries) error {
		if _, err := s.requireGlobal(ctx, q, actor, domain.GlobalManageDept); err != nil {
			return err
		}
		if err := s.checkDepartment(ctx, q, uuid.Nil, in); err != nil {
			return err
		}
		row, err := q.InsertDepartment(ctx, storedb.InsertDepartmentParams{
			Name: in.Name, ParentID: in.ParentID, LeaderID: in.LeaderID, SortOrder: int32(in.SortOrder),
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			Action: "department.created", ObjectType: "department", ObjectID: &row.ID, Label: row.Name,
		}); err != nil {
			return err
		}
		out = Department{ID: row.ID, Name: row.Name, ParentID: row.ParentID, LeaderID: row.LeaderID, SortOrder: int(row.SortOrder)}
		return nil
	})
	return out, err
}

// UpdateDepartment renames a department or moves it.
func (s *Service) UpdateDepartment(ctx context.Context, actor Actor, id uuid.UUID, in DepartmentInput) (Department, error) {
	in.Name = trim(in.Name)
	if in.Name == "" {
		return Department{}, invalid("body.name", "enter a name")
	}
	var out Department
	err := s.tx(ctx, departmentConstraints(), func(q *storedb.Queries) error {
		if _, err := s.requireGlobal(ctx, q, actor, domain.GlobalManageDept); err != nil {
			return err
		}
		current, err := q.GetDepartment(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := s.checkDepartment(ctx, q, id, in); err != nil {
			return err
		}
		row, err := q.UpdateDepartment(ctx, storedb.UpdateDepartmentParams{
			ID: id, Name: in.Name, ParentID: in.ParentID, LeaderID: in.LeaderID, SortOrder: int32(in.SortOrder),
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			Action: "department.updated", ObjectType: "department", ObjectID: &id, Label: row.Name,
			Detail: map[string]any{"before": current.Name, "after": row.Name},
		}); err != nil {
			return err
		}
		out = Department{ID: row.ID, Name: row.Name, ParentID: row.ParentID, LeaderID: row.LeaderID, SortOrder: int(row.SortOrder)}
		return nil
	})
	return out, err
}

// DeleteDepartment removes a department that has no people and no children.
func (s *Service) DeleteDepartment(ctx context.Context, actor Actor, id uuid.UUID) error {
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireGlobal(ctx, q, actor, domain.GlobalManageDept); err != nil {
			return err
		}
		row, err := q.GetDepartment(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		users, err := q.CountDepartmentUsers(ctx, &id)
		if err != nil {
			return err
		}
		children, err := q.CountChildDepartments(ctx, &id)
		if err != nil {
			return err
		}
		if v := domain.CanDeleteDepartment(int(users), int(children)); v != nil {
			return v
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			Action: "department.deleted", ObjectType: "department", ObjectID: &id, Label: row.Name,
		}); err != nil {
			return err
		}
		return q.DeleteDepartment(ctx, id)
	})
}

func (s *Service) checkDepartment(ctx context.Context, q *storedb.Queries, self uuid.UUID, in DepartmentInput) error {
	if in.LeaderID != nil {
		leader, err := q.GetUser(ctx, *in.LeaderID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && leader.Status != "active") {
			return invalid("body.leaderId", "the leader must be an active person")
		}
		if err != nil {
			return err
		}
	}
	ancestors, err := departmentAncestors(ctx, q, self, in.ParentID)
	if err != nil {
		return err
	}
	if v := domain.DepartmentDepthOK(ancestors + 1 + departmentHeight(ctx, q, self)); v != nil {
		return v
	}
	return nil
}

func departmentAncestors(ctx context.Context, q *storedb.Queries, self uuid.UUID, parent *uuid.UUID) (int, error) {
	n := 0
	seen := map[uuid.UUID]bool{}
	id := parent
	for id != nil {
		if *id == self || seen[*id] {
			return 0, statusNot("a department cannot be placed under itself")
		}
		seen[*id] = true
		n++
		if v := domain.DepartmentDepthOK(n); v != nil && parent != nil {
			// The parent chain alone is already too deep for a new child.
			if n > 5 {
				return n, v
			}
		}
		row, err := q.GetDepartment(ctx, *id)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, invalid("body.parentId", "unknown department")
		}
		if err != nil {
			return 0, err
		}
		id = row.ParentID
	}
	return n, nil
}

func departmentHeight(ctx context.Context, q *storedb.Queries, id uuid.UUID) int {
	if id == uuid.Nil {
		return 0
	}
	rows, err := q.ListDepartments(ctx)
	if err != nil {
		return 0
	}
	var walk func(uuid.UUID) int
	walk = func(current uuid.UUID) int {
		height := 0
		for _, row := range rows {
			if row.ParentID != nil && *row.ParentID == current {
				if next := 1 + walk(row.ID); next > height {
					height = next
				}
			}
		}
		return height
	}
	return walk(id)
}

func departmentConstraints() map[string]string {
	return map[string]string{
		"department_sibling_name_key": "body.name",
		"department_root_name_key":    "body.name",
	}
}

// CompanyFilter selects the company-wide activity feed.
// From and To are YYYY-MM-DD, inclusive, in the service time zone. Either may be empty.
type CompanyFilter struct {
	Project string
	UserID  *uuid.UUID
	From    string
	To      string
	Limit   int
	Offset  int
}

// ListCompanyActivity returns every project's feed for an administrator or a manager.
func (s *Service) ListCompanyActivity(ctx context.Context, actor Actor, filter CompanyFilter) (Page[Activity], error) {
	lim, off, err := page(filter.Limit, filter.Offset)
	if err != nil {
		return Page[Activity]{}, err
	}
	var out Page[Activity]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireGlobal(ctx, q, actor, domain.GlobalViewActivity); err != nil {
			return err
		}
		var projectID *uuid.UUID
		if trim(filter.Project) != "" {
			project, err := q.GetProjectByCode(ctx, trim(filter.Project))
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			projectID = &project.ID
		}
		start, end, empty, err := s.activitySpan(filter.From, filter.To)
		if err != nil {
			return err
		}
		if empty {
			out = Page[Activity]{Items: []Activity{}, Total: 0}
			return nil
		}
		rows, err := q.ListCompanyActivity(ctx, storedb.ListCompanyActivityParams{
			ProjectID: projectID, ActorUserID: filter.UserID, CreatedFrom: start, CreatedTo: end,
			RowLimit: lim, RowOffset: off,
		})
		if err != nil {
			return err
		}
		total, err := q.CountCompanyActivity(ctx, storedb.CountCompanyActivityParams{
			ProjectID: projectID, ActorUserID: filter.UserID, CreatedFrom: start, CreatedTo: end,
		})
		if err != nil {
			return err
		}
		items := make([]Activity, 0, len(rows))
		for _, row := range rows {
			name := row.ActorName
			if row.ActorKind == string(KindAgent) {
				name = row.AgentName
			}
			label, note := activityLabelNote(row.Detail)
			objectID := ""
			if row.ObjectID != nil {
				objectID = row.ObjectID.String()
			}
			items = append(items, Activity{
				ID: row.ID, Action: row.Action, Label: label, Note: note, ActorKind: row.ActorKind, ActorName: name,
				OwnerName: row.OwnerName, ObjectType: row.ObjectType, ObjectID: objectID,
				Project: row.ProjectCode, CreatedAt: row.CreatedAt,
			})
		}
		out = Page[Activity]{Items: items, Total: int(total)}
		return nil
	})
	return out, err
}

func (s *Service) requireGlobal(ctx context.Context, q *storedb.Queries, actor Actor, action domain.GlobalAction) (storedb.User, error) {
	if actor.Kind != KindHuman {
		return storedb.User{}, forbid("only a person can do that")
	}
	row, err := q.GetUser(ctx, actor.UserID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && row.Status != "active" {
		return storedb.User{}, ErrUnauthenticated
	}
	if err != nil {
		return storedb.User{}, err
	}
	if v := domain.AllowGlobal(domain.GlobalRole(row.GlobalRole), action, false); v != nil {
		return storedb.User{}, v
	}
	return row, nil
}

func (s *Service) withDepartment(ctx context.Context, q *storedb.Queries, row storedb.User) (User, error) {
	view := toUser(row, s.Now())
	if row.DepartmentID == nil {
		return view, nil
	}
	dept, err := q.GetDepartment(ctx, *row.DepartmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return view, nil
	}
	if err != nil {
		return User{}, err
	}
	view.DepartmentName = dept.Name
	return view, nil
}

func everyoneMayCreate(ctx context.Context, q *storedb.Queries) bool {
	row, err := q.GetSetting(ctx, "group:"+SettingAccess)
	if err != nil {
		return false
	}
	var body map[string]any
	if json.Unmarshal([]byte(row.Value), &body) != nil {
		return false
	}
	flag, _ := body["allowEveryone"].(bool)
	return flag
}
