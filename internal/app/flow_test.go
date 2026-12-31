package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"guanka/internal/domain"
	"guanka/internal/store/storetest"
)

const (
	adminEmail = "ada@example.com"
	adminPass  = "correct-horse"
	otherPass  = "battery-staple"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	return New(storetest.Pool(t))
}

func TestBootstrapAndLogin(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	if _, err := svc.BootstrapAdmin(ctx, "not-an-email", "short"); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("invalid admin: %v", err)
	}
	if _, err := svc.BootstrapAdmin(ctx, adminEmail, adminPass); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BootstrapAdmin(ctx, "other@example.com", adminPass); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, adminEmail, "wrong-password-1", "10.0.0.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("bad password: %v", err)
	}
	if _, err := svc.Login(ctx, "missing@example.com", adminPass, "10.0.0.9"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("missing account: %v", err)
	}
	disabled, err := svc.CreateUser(ctx, mustLogin(t, svc, adminEmail, adminPass, "10.0.0.2").UserActor(), "bea@example.com", "Bea", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	admin := mustLogin(t, svc, adminEmail, adminPass, "10.0.0.3")
	if _, err := svc.UpdateUser(ctx, admin.UserActor(), disabled.ID, UserPatch{Status: strPtr("disabled")}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, "bea@example.com", otherPass, "10.0.0.4"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("disabled login: %v", err)
	}
	session := mustLogin(t, svc, adminEmail, adminPass, "10.0.0.5")
	svc.SetNow(func() time.Time { return time.Now().Add(31 * 24 * time.Hour) })
	if _, err := svc.CurrentUser(ctx, session.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expired session: %v", err)
	}
}

func TestLoginRateLimit(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	if _, err := svc.BootstrapAdmin(ctx, adminEmail, adminPass); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		_, err := svc.Login(ctx, adminEmail, "wrong-password-1", "10.1.0.1")
		want := ErrInvalidCredentials
		if i >= 4 {
			want = ErrAccountLocked
		}
		if !errors.Is(err, want) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if _, err := svc.Login(ctx, adminEmail, adminPass, "10.1.0.1"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("limit: %v", err)
	}
}

func TestProjectMembersAndLastManager(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	project, err := svc.CreateProject(ctx, admin, "shop", "门店")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, admin, "shop", "另一个"); !errors.As(err, new(*AlreadyExistsError)) {
		t.Fatalf("duplicate code: %v", err)
	}
	if _, err := svc.GetProject(ctx, Human(uuid.New(), SourceWeb), "shop"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stranger: %v", err)
	}
	devUser, err := svc.CreateUser(ctx, admin, "dev@example.com", "开发", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "dev@example.com", "developer"); err != nil {
		t.Fatal(err)
	}
	members, err := svc.ListMembers(ctx, admin, "shop")
	if err != nil || members.Total != 2 {
		t.Fatalf("members: %+v %v", members, err)
	}
	if _, err := svc.UpdateMember(ctx, admin, "shop", managerID(t, members.Items), "developer", "active"); !isCode(err, domain.CodeLastManager) {
		t.Fatalf("last manager: %v", err)
	}
	_ = project
	_ = devUser
}

func TestRequirementNumbersTasksAndReview(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errCh := make(chan error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "需求"})
			errCh <- err
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatal(err)
		}
	}
	listed, err := svc.ListRequirements(ctx, admin, "shop", RequirementFilter{Version: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}
	if listed.Total != 5 {
		t.Fatalf("requirements = %d", listed.Total)
	}
	seen := map[string]bool{}
	for _, item := range listed.Items {
		seen[item.Code] = true
		if item.Phases[0].Status != string(domain.StatusInProgress) {
			t.Fatalf("%s requirement phase %s", item.Code, item.Phases[0].Status)
		}
	}
	if len(seen) != 5 {
		t.Fatalf("numbers collided: %v", seen)
	}

	task, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-001", TaskInput{Phase: "requirement", Name: "写验收标准", DoneWhen: "标准可检验"})
	if err != nil {
		t.Fatal(err)
	}
	devUser, err := svc.CreateUser(ctx, admin, "dev@example.com", "开发", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "dev@example.com", "developer"); err != nil {
		t.Fatal(err)
	}
	dev := Human(devUser.ID, SourceWeb)
	var claimWg sync.WaitGroup
	claimErr := make(chan error, 2)
	for i := 0; i < 2; i++ {
		claimWg.Add(1)
		go func() {
			defer claimWg.Done()
			_, err := svc.ClaimTask(ctx, dev, "shop", task.Ref)
			claimErr <- err
		}()
	}
	claimWg.Wait()
	close(claimErr)
	wins := 0
	for err := range claimErr {
		if err == nil {
			wins++
			continue
		}
		if !isCode(err, domain.CodeTaskAlreadyClaimed) {
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatalf("claims won = %d", wins)
	}
	if _, err := svc.CompleteTask(ctx, dev, "shop", "REQ-001/T1", " "); !isCode(err, domain.CodeEvidenceRequired) {
		t.Fatalf("evidence: %v", err)
	}
	if _, err := svc.CompleteTask(ctx, dev, "shop", "REQ-001/T1", "go test ./..."); err != nil {
		t.Fatal(err)
	}

	approver, err := svc.CreateUser(ctx, admin, "lee@example.com", "李四", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "lee@example.com", "business"); err != nil {
		t.Fatal(err)
	}
	configs, err := svc.ListPhaseConfigs(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", "requirement", "all", configs[0].Criteria, []uuid.UUID{approver.ID}); err != nil {
		t.Fatal(err)
	}
	review, err := svc.RequestReview(ctx, dev, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "已自查",
		Items: []ReviewRequestItem{{Requirement: "REQ-001", Links: []string{"https://example.com/req"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	checks := make([]Check, len(review.Criteria))
	for i, text := range review.Criteria {
		checks[i] = Check{Text: text, Result: "pass"}
	}
	voted, err := svc.Vote(ctx, Human(approver.ID, SourceWeb), "shop", review.ID, VoteInput{Conclusion: "pass", Checks: checks})
	if err != nil {
		t.Fatal(err)
	}
	if voted.Status != string(domain.OutcomePassed) {
		t.Fatalf("review status %s", voted.Status)
	}
	got, err := svc.GetRequirement(ctx, admin, "shop", "REQ-001")
	if err != nil {
		t.Fatal(err)
	}
	if got.Phases[0].Status != string(domain.StatusPassed) {
		t.Fatalf("phase %s", got.Phases[0].Status)
	}
	tasks, err := svc.ListTasks(ctx, admin, "shop", TaskFilter{Requirement: "REQ-001"})
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks.Items) != 1 || tasks.Items[0].Status != string(domain.TaskStatusPassed) {
		t.Fatalf("task %+v", tasks.Items)
	}

	created, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "Claude", Kind: "claude"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	agent, code, err := svc.AuthenticateAgent(ctx, created.Token)
	if err != nil || code != "shop" {
		t.Fatalf("agent auth %s %v", code, err)
	}
	if _, err := svc.Vote(ctx, agent, "shop", review.ID, VoteInput{Conclusion: "reject"}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("agent vote: %v", err)
	}
	if _, err := svc.SkipPhase(ctx, agent, "shop", "REQ-002", "prototype", PhaseChange{Reason: "不做"}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("agent skip: %v", err)
	}
	extra, err := svc.CreateRequirementTask(ctx, admin, "shop", "REQ-002", TaskInput{Phase: "requirement", Name: "另一个"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CancelTask(ctx, agent, "shop", extra.Ref, extra.RowVersion, "取消"); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("agent cancel: %v", err)
	}
	if _, err := svc.AddMember(ctx, agent, "shop", "lee@example.com", "developer"); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("agent manage: %v", err)
	}
	if _, _, err := svc.AuthenticateAgent(ctx, created.Token); err != nil {
		t.Fatal(err)
	}
	if err := svc.RevokeAgent(ctx, admin, "shop", created.Agent.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.AuthenticateAgent(ctx, created.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("revoked: %v", err)
	}
}

func TestBlockerIsAtomic(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	first, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "甲"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "乙"})
	if err != nil {
		t.Fatal(err)
	}
	blocked, err := svc.ReportBlocker(ctx, admin, "shop", BlockerInput{Summary: "等客户", Requirements: []string{first.Code}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReportBlocker(ctx, admin, "shop", BlockerInput{Summary: "另一个", Requirements: []string{first.Code, second.Code}}); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("partial block: %v", err)
	}
	got, err := svc.GetRequirement(ctx, admin, "shop", second.Code)
	if err != nil {
		t.Fatal(err)
	}
	if got.Phases[0].Status != string(domain.StatusInProgress) {
		t.Fatalf("second phase changed to %s", got.Phases[0].Status)
	}
	if _, err := svc.ClearBlocker(ctx, admin, "shop", blocked.ID); err != nil {
		t.Fatal(err)
	}
	got, err = svc.GetRequirement(ctx, admin, "shop", first.Code)
	if err != nil {
		t.Fatal(err)
	}
	if got.Phases[0].Status != string(domain.StatusInProgress) {
		t.Fatalf("restored %s", got.Phases[0].Status)
	}
}

type session struct {
	Token string
	User  User
}

func (s session) UserActor() Actor { return Human(s.User.ID, SourceWeb) }

func TestEmptyBootstrapIssuesOneAdmin(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	issued, err := svc.BootstrapAdmin(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if issued.Email != "admin@guanka.local" || len([]rune(issued.Password)) < 12 {
		t.Fatalf("issued = %+v", issued)
	}
	logged, err := svc.Login(ctx, issued.Email, issued.Password, "10.1.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if !logged.User.IsAdmin || !logged.User.MustChangePassword || logged.User.Name != "管理员" || logged.User.GlobalRole != "admin" {
		t.Fatalf("user = %+v", logged.User)
	}
	again, err := svc.BootstrapAdmin(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if again != (IssuedAdmin{}) {
		t.Fatalf("second issue = %+v", again)
	}
}

func TestRegisterSignsInAnOrdinaryUser(t *testing.T) {
	svc := newTestService(t)
	svc.SetSignupFromEnv(true)
	ctx := context.Background()
	if _, err := svc.Register(ctx, RegistrationInput{Name: "", Email: "not-an-email", Password: "short"}, "10.2.0.1"); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("invalid register: %v", err)
	}
	created, err := svc.Register(ctx, RegistrationInput{Name: "林夏", Email: "lin@example.com", Password: "correct-horse-9"}, "10.2.0.2")
	if err != nil {
		t.Fatal(err)
	}
	if created.Token == "" || created.User.IsAdmin || created.User.MustChangePassword || created.User.GlobalRole != "user" || created.User.Name != "林夏" {
		t.Fatalf("user = %+v token empty = %v", created.User, created.Token == "")
	}
	if _, err := svc.Register(ctx, RegistrationInput{Name: "另一个", Email: "Lin@example.com", Password: "correct-horse-9"}, "10.2.0.3"); !errors.As(err, new(*AlreadyExistsError)) {
		t.Fatalf("duplicate = %v", err)
	}
	if _, err := svc.Login(ctx, "lin@example.com", "correct-horse-9", "10.2.0.4"); err != nil {
		t.Fatal(err)
	}
}

func bootAdmin(t *testing.T, svc *Service) Actor {
	t.Helper()
	if _, err := svc.BootstrapAdmin(context.Background(), adminEmail, adminPass); err != nil {
		t.Fatal(err)
	}
	return mustLogin(t, svc, adminEmail, adminPass, "10.9.0.1").UserActor()
}

func mustLogin(t *testing.T, svc *Service, email, password, ip string) session {
	t.Helper()
	result, err := svc.Login(context.Background(), email, password, ip)
	if err != nil {
		t.Fatal(err)
	}
	return session{Token: result.Token, User: result.User}
}

func managerID(t *testing.T, members []Member) uuid.UUID {
	t.Helper()
	for _, member := range members {
		if member.Role == "manager" {
			return member.ID
		}
	}
	t.Fatal("no manager")
	return uuid.Nil
}

func isCode(err error, code domain.RuleCode) bool {
	var v *domain.Violation
	return errors.As(err, &v) && v.Code == code
}

func strPtr(s string) *string { return &s }
