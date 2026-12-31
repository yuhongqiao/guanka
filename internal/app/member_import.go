package app

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/store/storedb"
)

// IntakePerson is a human identity. Only exact username or email matches are reused.
type IntakePerson struct {
	Name       string `json:"name,omitempty"`
	Username   string `json:"username,omitempty"`
	Email      string `json:"email,omitempty"`
	Department string `json:"department,omitempty"`
	Role       string `json:"role,omitempty"`
}

// ImportLine keeps the user's input and the action or reason for skipping this row.
type ImportLine struct {
	IntakePerson
	Line        int    `json:"line"`
	Action      string `json:"action"`
	CurrentRole string `json:"currentRole,omitempty"`
}

// MemberImport is a bound preview or its committed result, never a password.
type MemberImport struct {
	PreviewID *uuid.UUID   `json:"previewId,omitempty"`
	Items     []ImportLine `json:"items"`
	Count     int          `json:"count"`
	Committed bool         `json:"committed"`
	Handoff   string       `json:"handoff,omitempty"`
}

type plannedPerson struct {
	ImportLine
	UserID       uuid.UUID
	DepartmentID uuid.UUID
}

func (p plannedPerson) writes() bool {
	return p.Action == "create" || p.Action == "add" || p.Action == "onboard"
}

func usernameHeader(value string) bool {
	return trim(value) == "登录名" || strings.EqualFold(trim(value), "username")
}

// ParseMemberSheet accepts the same columns from Excel and CSV.
func ParseMemberSheet(text, defaultRole string) ([]IntakePerson, error) {
	if len(text) > 128<<10 {
		return nil, invalid("body.text", "sheet too large")
	}
	var items []IntakePerson
	withUsername := false
	for _, line := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		if trim(line) == "" {
			continue
		}
		if len(items) >= 50 {
			return nil, invalid("body.text", "send at most 50 people")
		}
		r := csv.NewReader(strings.NewReader(line))
		if strings.Contains(line, "\t") {
			r.Comma = '\t'
		}
		cols, err := r.Read()
		if err != nil || len(cols) < 2 || len(cols) > 5 {
			items = append(items, IntakePerson{})
			continue
		}
		header := strings.ToLower(trim(cols[0]))
		if len(items) == 0 && (header == "姓名" || header == "name") && (usernameHeader(cols[1]) || trim(cols[1]) == "邮箱" || strings.EqualFold(trim(cols[1]), "email")) {
			withUsername = usernameHeader(cols[1])
			continue
		}
		person := IntakePerson{Name: cols[0], Role: defaultRole}
		if withUsername {
			person.Username = cols[1]
			cols = cols[1:]
		}
		if len(cols) > 4 {
			items = append(items, IntakePerson{})
			continue
		}
		if len(cols) > 1 {
			person.Email = cols[1]
		}
		if len(cols) > 2 {
			person.Department = cols[2]
		}
		if len(cols) > 3 && trim(cols[3]) != "" {
			person.Role = cols[3]
		}
		items = append(items, person)
	}
	return items, nil
}

func normalizePerson(p IntakePerson) IntakePerson {
	p.Username = strings.ToLower(trim(p.Username))
	p.Email = strings.ToLower(trim(p.Email))
	p.Name, p.Department = trim(p.Name), trim(p.Department)
	p.Role = strings.ToLower(trim(p.Role))
	switch p.Role {
	case "开发":
		p.Role = "developer"
	case "测试":
		p.Role = "tester"
	case "产品", "产品经理":
		p.Role = "product"
	case "业务":
		p.Role = "business"
	case "访客":
		p.Role = "guest"
	case "项目经理":
		p.Role = "manager"
	}
	return p
}

func lookupPeople(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, logins []string) (map[string]storedb.LookupIntakeUsersRow, error) {
	users, err := q.LookupIntakeUsers(ctx, storedb.LookupIntakeUsersParams{ProjectID: projectID, Logins: logins})
	if err != nil {
		return nil, err
	}
	byLogin := make(map[string]storedb.LookupIntakeUsersRow, len(users))
	for _, u := range users {
		if u.Username != "" {
			byLogin[u.Username] = u
		}
		if u.Email != "" {
			byLogin[strings.ToLower(u.Email)] = u
		}
	}
	return byLogin, nil
}

func planMemberImport(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, g domain.MemberGrants, mode string, people []IntakePerson) ([]plannedPerson, error) {
	if len(people) < 1 || len(people) > 50 {
		return nil, invalid("people", "send 1 to 50 rows")
	}
	logins := make([]string, 0, len(people)*2)
	counts := map[string]int{}
	for i, p := range people {
		p = normalizePerson(p)
		if len(p.Username) > 128 || len(p.Email) > 320 || len(p.Name) > 256 || len(p.Department) > 256 || len(p.Role) > 64 || strings.ContainsRune(p.Username+p.Email+p.Name+p.Department+p.Role, 0) {
			return nil, invalid("people", "invalid or oversized fields")
		}
		people[i] = p
		for _, key := range []string{p.Username, p.Email} {
			if key != "" {
				logins = append(logins, key)
				counts[key]++
			}
		}
	}
	users, err := lookupPeople(ctx, q, projectID, logins)
	if err != nil {
		return nil, err
	}
	departments := map[string][]uuid.UUID{}
	if g.CreateUsers && mode != "add" {
		deps, err := q.ListDepartments(ctx)
		if err != nil {
			return nil, err
		}
		for _, d := range deps {
			departments[d.Name] = append(departments[d.Name], d.ID)
		}
	}
	// A username and an email on separate lines can refer to the same person.
	matched := map[uuid.UUID]int{}
	for _, p := range people {
		if u, ok := users[accountLabel(p.Username, p.Email)]; ok {
			matched[u.ID]++
		}
	}
	plan := make([]plannedPerson, len(people))
	for i, p := range people {
		u, found := users[accountLabel(p.Username, p.Email)]
		line := plannedPerson{ImportLine: ImportLine{IntakePerson: p, Line: i + 1, CurrentRole: u.Role}, UserID: u.ID}
		switch {
		case p.Username != "" && !domain.ValidUsername(p.Username):
			line.Action = "invalid_username"
		case (p.Email != "" || p.Username == "") && !validEmail(p.Email):
			line.Action = "invalid_email"
		case p.Username != "" && p.Email != "" && users[p.Email].ID != users[p.Username].ID:
			line.Action = "identity_mismatch"
		case counts[p.Email] > 1 || counts[p.Username] > 1 || matched[u.ID] > 1:
			line.Action = "duplicate"
		case found && u.Status != "active" || u.MemberStatus == "disabled":
			line.Action = "disabled"
		case found && mode == "create":
			line.Action = "exists"
		case u.Role != "":
			line.Action = "member"
		case mode != "create" && (!domain.Role(p.Role).Valid() || p.Role == "manager"):
			line.Action = "invalid_role"
		case found && p.Name != "" && p.Name != u.Name:
			line.Action = "name_mismatch"
		case found:
			line.Action = "add"
		case mode == "add" || !g.CreateUsers:
			line.Action = "missing"
		case p.Name == "":
			line.Action = "missing_name"
		case p.Department != "" && len(departments[p.Department]) != 1:
			line.Action = "unknown_department"
		default:
			if p.Department != "" {
				line.DepartmentID = departments[p.Department][0]
			}
			line.Action = mode
		}
		plan[i] = line
	}
	return plan, nil
}

func callerID(actor Actor) uuid.UUID {
	if actor.Kind == KindAgent {
		return actor.AgentID
	}
	return actor.UserID
}

// ImportMembers previews exact rows, then commits only the latest unexpired preview
// for this caller, project and operation. Concurrent identity changes invalidate it.
func (s *Service) ImportMembers(ctx context.Context, actor Actor, project, mode string, people []IntakePerson, preview *uuid.UUID) (MemberImport, error) {
	if mode != "add" && mode != "create" && mode != "onboard" {
		return MemberImport{}, invalid("mode", "use create, add or onboard")
	}
	if preview != nil && len(people) > 0 {
		return MemberImport{}, invalid("people", "do not change a preview")
	}
	var result MemberImport
	err := s.tx(ctx, map[string]string{"user_username_key": "people", "user_email_key": "people", "member_human_key": "people"}, func(q *storedb.Queries) error {
		m, err := s.lockIntake(ctx, q, actor, project)
		if err != nil {
			return err
		}
		g, err := m.intakeGrants()
		if err != nil {
			return err
		}
		if v := g.AllowImport(mode); v != nil {
			return v
		}
		var previous []plannedPerson
		if preview != nil {
			raw, err := q.ReadMemberPreview(ctx, storedb.ReadMemberPreviewParams{ID: *preview, ProjectID: m.Project.ID, CallerKind: string(actor.Kind), CallerID: callerID(actor), Mode: mode, AsOf: s.Now()})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			if err = json.Unmarshal(raw, &previous); err != nil {
				return err
			}
			for _, p := range previous {
				people = append(people, p.IntakePerson)
			}
		}
		plan, err := planMemberImport(ctx, q, m.Project.ID, g, mode, people)
		if err != nil {
			return err
		}
		for _, p := range plan {
			result.Items = append(result.Items, p.ImportLine)
			if p.writes() {
				result.Count++
			}
		}
		if preview == nil {
			raw, err := json.Marshal(plan)
			if err != nil {
				return err
			}
			id, err := q.SaveMemberPreview(ctx, storedb.SaveMemberPreviewParams{ProjectID: m.Project.ID, CallerKind: string(actor.Kind), CallerID: callerID(actor), Mode: mode, Plan: raw, ExpiresAt: s.Now().Add(15 * time.Minute)})
			if err != nil {
				return err
			}
			result.PreviewID = &id
			return nil
		}
		if !slices.Equal(plan, previous) {
			return ErrConflict
		}
		for _, p := range plan {
			if !p.writes() {
				continue
			}
			if p.Action != "add" {
				result.Handoff = "/projects/" + project + "/settings?tab=members"
			}
			if err = s.applyPerson(ctx, q, actor, m.Project.ID, p); err != nil {
				return err
			}
		}
		result.Committed = true
		return q.ClearMemberPreview(ctx, storedb.ClearMemberPreviewParams{ID: *preview, ProjectID: m.Project.ID})
	})
	if err != nil {
		return MemberImport{}, err
	}
	return result, nil
}

func (s *Service) applyPerson(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, p plannedPerson) error {
	id := p.UserID
	if p.Action != "add" {
		var hash string
		var hashErr error
		if err := s.withPassword(ctx, func() { hash, hashErr = randomPasswordHash() }); err != nil {
			return err
		}
		if hashErr != nil {
			return hashErr
		}
		in := storedb.InsertIntakeUserParams{Username: p.Username, Name: p.Name, Email: p.Email, PasswordHash: hash, InitialProjectID: &projectID}
		if p.DepartmentID != uuid.Nil {
			in.DepartmentID = &p.DepartmentID
		}
		var err error
		id, err = q.InsertIntakeUser(ctx, in)
		if err != nil {
			return err
		}
		if err = s.record(ctx, q, actor, ActivityInput{Action: "user.created", ObjectType: "user", ObjectID: &id, Label: accountLabel(p.Username, p.Email), Detail: map[string]any{"projectId": projectID}}); err != nil {
			return err
		}
		if p.Action == "create" {
			return nil
		}
	}
	row, err := q.InsertMember(ctx, storedb.InsertMemberParams{ProjectID: projectID, Kind: "human", UserID: &id, Role: p.Role, Status: "active"})
	if err != nil {
		return err
	}
	label := p.Name
	if label == "" {
		user, err := q.GetUser(ctx, id)
		if err != nil {
			return err
		}
		label = user.Name
	}
	return s.record(ctx, q, actor, ActivityInput{ProjectID: &projectID, Action: "member.added", ObjectType: "member", ObjectID: &row.ID, Label: label, Detail: map[string]any{"role": p.Role}})
}
