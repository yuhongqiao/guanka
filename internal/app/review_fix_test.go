package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"guanka/internal/domain"
)

func TestPasswordCountsRunes(t *testing.T) {
	cases := []struct {
		name     string
		password string
		ok       bool
	}{
		{name: "seven letters", password: "1234567", ok: false},
		{name: "eight letters", password: "12345678", ok: true},
		{name: "seven han", password: strings.Repeat("密", 7), ok: false},
		{name: "eight han", password: strings.Repeat("密", 8), ok: true},
		{name: "space counts", password: "abcdefg ", ok: true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := validPassword(tt.password); got != tt.ok {
				t.Fatalf("validPassword(%q) = %v, want %v", tt.password, got, tt.ok)
			}
		})
	}
}

func TestLoginLimiterForgetsExpiredKeys(t *testing.T) {
	now := time.Unix(0, 0)
	w := newWindow(func() time.Time { return now }, 10, time.Minute)
	for i := 0; i < 300; i++ {
		if !w.allow("203.0.113." + strings.Repeat("1", 0) + itoa(i)) {
			t.Fatalf("key %d was limited immediately", i)
		}
	}
	now = now.Add(time.Hour)
	if !w.allow("192.0.2.1") {
		t.Fatal("a fresh address was limited")
	}
	if len(w.hits) != 1 {
		t.Fatalf("keys kept after the window = %d, want 1", len(w.hits))
	}
}

func TestLoginLimitKeyUsesIPv6Prefix(t *testing.T) {
	if loginLimitKey("not-an-ip") != "unknown" {
		t.Fatal(loginLimitKey("not-an-ip"))
	}
	if loginLimitKey("192.0.2.1") != "192.0.2.1" {
		t.Fatal(loginLimitKey("192.0.2.1"))
	}
	if loginLimitKey("2001:db8:1:2::1") != loginLimitKey("2001:db8:1:2::ffff") {
		t.Fatal("two addresses in one /64 counted separately")
	}
}

func TestExpiredSessionIsDeleted(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	bootAdmin(t, svc)
	session := mustLogin(t, svc, adminEmail, adminPass, "10.60.0.1")
	svc.SetNow(func() time.Time { return time.Now().Add(31 * 24 * time.Hour) })
	if _, err := svc.CurrentUser(ctx, session.Token); err == nil || err.Error() == "" {
		t.Fatal(err)
	}
	var n int
	if err := svc.pool.QueryRow(ctx, "SELECT count(*) FROM session WHERE token_hash = $1", hashToken(session.Token)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("expired session rows = %d", n)
	}
}

func TestEarlierPhaseBlocksStart(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "收银"})
	if err != nil {
		t.Fatal(err)
	}
	proto := phaseOf(req, "prototype")
	if _, err := svc.SkipPhase(ctx, admin, "shop", req.Code, "prototype", PhaseChange{RowVersion: &proto.RowVersion, Reason: "不做原型"}); err != nil {
		t.Fatal(err)
	}
	_, err = svc.StartPhase(ctx, admin, "shop", req.Code, "design", PhaseChange{})
	if !isCode(err, domain.CodePreviousPhaseNotPassed) {
		t.Fatalf("design while requirement is still in progress: %v", err)
	}
}

func TestClosedVersionHidesCreateTask(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "收银"})
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range domain.AllPhases() {
		row := phaseOf(req, string(phase))
		req, err = svc.SkipPhase(ctx, admin, "shop", req.Code, string(phase), PhaseChange{RowVersion: &row.RowVersion, Reason: "这版不做"})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.UpdateVersion(ctx, admin, "shop", "v1.0", VersionInput{Status: "closed"}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetRequirement(ctx, admin, "shop", req.Code)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range phaseOf(got, "requirement").AllowedActions {
		if action == "create_task" {
			t.Fatal("a closed version still offers create_task")
		}
	}
}

func TestStartPhaseOmitsRowVersionAndSkipDoesNot(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "收银"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.pool.Exec(ctx, `UPDATE requirement_phase SET status = 'passed' WHERE requirement_id = $1 AND phase = 'requirement'`, req.ID); err != nil {
		t.Fatal(err)
	}
	started, err := svc.StartPhase(ctx, admin, "shop", req.Code, "prototype", PhaseChange{})
	if err != nil {
		t.Fatalf("start without rowVersion: %v", err)
	}
	if phaseOf(started, "prototype").Status != string(domain.StatusInProgress) {
		t.Fatalf("status = %s", phaseOf(started, "prototype").Status)
	}
	_, err = svc.SkipPhase(ctx, admin, "shop", req.Code, "prototype", PhaseChange{Reason: "不做"})
	var invalid *ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("skip without rowVersion: %v", err)
	}
	if len(invalid.Fields) != 1 || invalid.Fields[0].Location != "body.rowVersion" {
		t.Fatalf("fields %+v", invalid.Fields)
	}
}

func TestDocPathRejectsJavascript(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "收银", DocPath: "javascript:alert(1)"})
	var invalid *ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("javascript doc path: %v", err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "收银", DocPath: "docs/1_需求/收银.md"})
	if err != nil {
		t.Fatal(err)
	}
	if req.DocPath != "docs/1_需求/收银.md" {
		t.Fatalf("doc path = %q", req.DocPath)
	}
}

func TestRevokedAgentCannotBeRestored(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "Claude", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RevokeAgent(ctx, admin, "shop", created.Agent.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateMember(ctx, admin, "shop", created.Agent.MemberID, "developer", "active"); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("restore revoked agent: %v", err)
	}
}

func TestAgentTokenLimitAndLastUsed(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "Claude", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 120 {
		if _, _, err := svc.AuthenticateAgent(ctx, created.Token); err != nil {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if _, _, err := svc.AuthenticateAgent(ctx, created.Token); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("over the minute: %v", err)
	}

	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	svc.SetNow(func() time.Time { return now })
	if err := svc.NoteAgentUse(ctx, created.Agent.ID); err != nil {
		t.Fatal(err)
	}
	first := listedAgentUsed(t, svc, admin)
	svc.SetNow(func() time.Time { return now.Add(30 * time.Second) })
	if err := svc.NoteAgentUse(ctx, created.Agent.ID); err != nil {
		t.Fatal(err)
	}
	if got := listedAgentUsed(t, svc, admin); got == nil || first == nil || !got.Equal(*first) {
		t.Fatalf("rewrote last used inside a minute: %v want %v", got, first)
	}
	svc.SetNow(func() time.Time { return now.Add(time.Minute + time.Second) })
	if err := svc.NoteAgentUse(ctx, created.Agent.ID); err != nil {
		t.Fatal(err)
	}
	if got := listedAgentUsed(t, svc, admin); got == nil || !got.After(*first) {
		t.Fatalf("last used stayed %v", got)
	}
}

func listedAgentUsed(t *testing.T, svc *Service, admin Actor) *time.Time {
	t.Helper()
	agents, err := svc.ListAgents(context.Background(), admin, "shop")
	if err != nil || len(agents.Items) != 1 {
		t.Fatalf("agents %+v %v", agents.Items, err)
	}
	return agents.Items[0].LastUsedAt
}

func TestAgentCannotCreateAgent(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "Claude", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	var before int
	if err := svc.pool.QueryRow(ctx, "SELECT count(*) FROM agent").Scan(&before); err != nil {
		t.Fatal(err)
	}
	_, err = svc.CreateAgent(ctx, Agent(created.Agent.ID, admin.UserID, SourceMCP), "shop", AgentInput{Name: "Other", Kind: "claude"}, "http://localhost:3000")
	if !isCode(err, domain.CodeForbidden) {
		t.Fatalf("agent create agent: %v", err)
	}
	var after int
	if err := svc.pool.QueryRow(ctx, "SELECT count(*) FROM agent").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("agent rows %d -> %d", before, after)
	}
}

func TestNewestCommentsComeFirst(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "收银"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if _, err := svc.AddComment(ctx, admin, "shop", CommentInput{Target: "requirement:" + req.Code, Body: "note " + itoa(i)}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := svc.ListComments(ctx, admin, "shop", "requirement:"+req.Code, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].Body != "note 3" || page.Items[1].Body != "note 2" {
		t.Fatalf("comments = %+v", page.Items)
	}
}

func TestMemberAddedUsesTheName(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	page, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, item := range page.Items {
		if item.Action == "member.added" {
			found = true
			if item.Label != "ada" || item.ObjectID == "" {
				t.Fatalf("member.added = %+v", item)
			}
		}
	}
	if !found {
		t.Fatalf("activity = %+v", page.Items)
	}
}

func phaseOf(req Requirement, phase string) PhaseState {
	for _, item := range req.Phases {
		if item.Phase == phase {
			return item
		}
	}
	return PhaseState{}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
