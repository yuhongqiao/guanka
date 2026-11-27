package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
	"guanka/internal/secret"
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
	if err := svc.PutSettings(ctx, actor, SettingMail, map[string]any{
		"host": "smtp.example.com", "password": "s3cret-value",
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
	got, err := svc.GetSettings(ctx, actor, SettingMail)
	if err != nil {
		t.Fatal(err)
	}
	if got["password"] != "s3cret-value" || got["host"] != "smtp.example.com" {
		t.Fatalf("round trip = %#v", got)
	}
	other, err := secret.New(strings.Repeat("z", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(other)
	_, err = svc.GetSettings(ctx, actor, SettingMail)
	if !errors.Is(err, secret.ErrCannotDecrypt) {
		t.Fatalf("wrong secret: %v", err)
	}

	var member uuid.UUID
	if err := svc.pool.QueryRow(ctx, `
		INSERT INTO "user" (email, name, password_hash, status)
		VALUES ('min@example.com', 'min', 'x', 'active') RETURNING id`).Scan(&member); err != nil {
		t.Fatal(err)
	}
	_, err = svc.GetSettings(ctx, Human(member, SourceWeb), SettingMail)
	var denied *domain.Violation
	if !errors.As(err, &denied) || denied.Code != domain.CodeForbidden {
		t.Fatalf("member read: %v", err)
	}
	_, err = svc.GetSettings(ctx, actor, "nope")
	if !errors.As(err, new(*ValidationError)) {
		t.Fatalf("unknown group: %v", err)
	}
}
