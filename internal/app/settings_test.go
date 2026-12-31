package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
	"guanka/internal/secret"
	"guanka/templates"
)

func TestSettingsEncryptAndRejectNonAdmins(t *testing.T) {
	svc := newTestService(t)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(box)
	ctx := context.Background()
	actor := bootAdmin(t, svc)
	if err := svc.SaveMail(ctx, actor, MailInput{
		Host: "smtp.example.com", Port: 25, Encryption: "none", Username: "mailer",
		From: "bot@example.com", Password: "s3cret-value",
	}); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := svc.pool.QueryRow(ctx, `SELECT value::text FROM system_setting WHERE key = 'group:mail'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "s3cret-value") || !strings.Contains(stored, "enc:v1:") {
		t.Fatalf("stored value is not encrypted: %s", stored)
	}
	got, err := svc.ReadMail(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if !got.PasswordSet || got.Host != "smtp.example.com" || got.PasswordSet && strings.Contains(stored, "s3cret-value") {
		t.Fatalf("view = %#v", got)
	}
	var detail string
	if err := svc.pool.QueryRow(ctx, `SELECT detail::text FROM activity WHERE action = 'setting.updated' ORDER BY created_at DESC LIMIT 1`).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(detail, "s3cret-value") || !strings.Contains(detail, `"passwordChanged": true`) && !strings.Contains(detail, `"passwordChanged":true`) {
		t.Fatalf("activity = %s", detail)
	}
	if err := svc.SaveMail(ctx, actor, MailInput{
		Host: "smtp.example.com", Port: 25, Encryption: "none", Username: "mailer", From: "bot@example.com",
	}); err != nil {
		t.Fatal(err)
	}
	var again string
	if err := svc.pool.QueryRow(ctx, `SELECT value::text FROM system_setting WHERE key = 'group:mail'`).Scan(&again); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(again, "enc:v1:") || strings.Contains(again, "s3cret-value") {
		t.Fatalf("omitted password replaced the secret: %s", again)
	}

	other, err := secret.New(strings.Repeat("z", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(other)
	err = svc.SendTestMail(ctx, actor, "ada@example.com")
	if err == nil || strings.Contains(err.Error(), "s3cret-value") {
		t.Fatalf("wrong secret: %v", err)
	}
	var denied *domain.Violation
	if !errors.As(err, &denied) || denied.Code != domain.CodeSMTPFailed {
		t.Fatalf("wrong secret code: %v", err)
	}

	var member uuid.UUID
	if err := svc.pool.QueryRow(ctx, `
		INSERT INTO "user" (email, name, password_hash, status)
		VALUES ('min@example.com', 'min', 'x', 'active') RETURNING id`).Scan(&member); err != nil {
		t.Fatal(err)
	}
	_, err = svc.ReadMail(ctx, Human(member, SourceWeb))
	if !errors.As(err, &denied) || denied.Code != domain.CodeForbidden {
		t.Fatalf("member read: %v", err)
	}
	if err := svc.PutSettings(ctx, actor, "nope", map[string]any{}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("unknown group: %v", err)
	}
}

func TestNewProjectCopiesGateCriteria(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	actor := bootAdmin(t, svc)
	file, err := templates.Load(templates.DefaultID)
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range domain.AllPhases() {
		spec, ok := file.Phase(string(phase))
		if !ok || strings.Join(spec.Criteria, "|") != strings.Join(domain.DefaultCriteria()[string(phase)], "|") {
			t.Fatalf("template %s drifted from the default criteria", phase)
		}
	}
	first, err := svc.CreateProject(ctx, actor, "alpha", "甲")
	if err != nil {
		t.Fatal(err)
	}
	if got := criterionText(t, svc, first.ID, "requirement"); got != "每条需求有编号和可检验的验收标准" {
		t.Fatalf("unsaved default = %s", got)
	}
	custom := make([]GatePhase, 0, 6)
	for _, phase := range domain.AllPhases() {
		custom = append(custom, GatePhase{Phase: string(phase), Criteria: []string{"自定义" + string(phase)}})
	}
	if err := svc.SaveGates(ctx, actor, custom); err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateProject(ctx, actor, "beta", "乙")
	if err != nil {
		t.Fatal(err)
	}
	if got := criterionText(t, svc, first.ID, "testing"); got != "用例按需求编号覆盖" {
		t.Fatalf("old project changed to %s", got)
	}
	if got := criterionText(t, svc, second.ID, "testing"); got != "自定义testing" {
		t.Fatalf("new project = %s", got)
	}
	later := make([]GatePhase, 0, 6)
	for _, phase := range domain.AllPhases() {
		later = append(later, GatePhase{Phase: string(phase), Criteria: []string{"以后的标准"}})
	}
	if err := svc.SaveGates(ctx, actor, later); err != nil {
		t.Fatal(err)
	}
	if got := criterionText(t, svc, second.ID, "release"); got != "自定义release" {
		t.Fatalf("later default changed an existing project to %s", got)
	}
}

func TestSignupSettingAndEnv(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	actor := bootAdmin(t, svc)
	if _, err := svc.Register(ctx, RegistrationInput{Name: "林", Email: "lin@example.com", Password: "correct-horse-9"}, "10.4.0.1"); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("closed = %v", err)
	}
	if err := svc.SaveSignup(ctx, actor, SignupInput{AllowSignup: true, EmailDomains: []string{"example.com"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Register(ctx, RegistrationInput{Name: "林", Username: "lin", Password: "correct-horse-9"}, "10.4.0.2"); !isCode(err, domain.CodeSignupDomainDenied) {
		t.Fatalf("missing email: %v", err)
	}
	if _, err := svc.Register(ctx, RegistrationInput{Name: "外人", Email: "lin@other.test", Password: "correct-horse-9"}, "10.4.0.2"); !isCode(err, domain.CodeSignupDomainDenied) {
		t.Fatalf("domain = %v", err)
	}
	if _, err := svc.Register(ctx, RegistrationInput{Name: "林", Email: "lin@example.com", Password: "correct-horse-9"}, "10.4.0.3"); err != nil {
		t.Fatal(err)
	}
	svc.SetSignupFromEnv(true)
	if err := svc.SaveSignup(ctx, actor, SignupInput{AllowSignup: false}); !isCode(err, domain.CodeStatusNotAllowed) {
		t.Fatalf("env lock = %v", err)
	}
	view, err := svc.ReadSignup(ctx, actor)
	if err != nil || !view.AllowSignup || !view.ForcedByEnv {
		t.Fatalf("forced view = %#v %v", view, err)
	}
}

func criterionText(t *testing.T, svc *Service, projectID uuid.UUID, phase string) string {
	t.Helper()
	var text string
	err := svc.pool.QueryRow(context.Background(), `
		SELECT c.text FROM phase_criterion c
		JOIN phase_config p ON p.id = c.phase_config_id
		WHERE p.project_id = $1 AND p.phase = $2
		ORDER BY c.position LIMIT 1`, projectID, phase).Scan(&text)
	if err != nil {
		t.Fatal(err)
	}
	return text
}
