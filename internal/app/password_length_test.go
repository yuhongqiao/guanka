package app

import (
	"context"
	"errors"
	"testing"
)

func TestBootstrapPasswordNeedsEightCharacters(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	_, err := svc.BootstrapAdmin(ctx, "ada@example.com", "1234567")
	var invalid *ValidationError
	if !errors.As(err, &invalid) || len(invalid.Fields) != 1 ||
		invalid.Fields[0].Location != "env.ADMIN_EMAIL" ||
		invalid.Fields[0].Message != "ADMIN_EMAIL must be an email and ADMIN_PASSWORD must be at least 8 characters" {
		t.Fatalf("short admin: %v", err)
	}
	if _, err := svc.BootstrapAdmin(ctx, "ada@example.com", "12345678"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, "ada@example.com", "12345678", "10.70.0.1"); err != nil {
		t.Fatal(err)
	}
}

func TestCreateUserPasswordNeedsEightCharacters(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	_, err := svc.CreateUser(ctx, admin, "lin@example.com", "林夏", "1234567", false)
	var invalid *ValidationError
	if !errors.As(err, &invalid) || len(invalid.Fields) != 1 ||
		invalid.Fields[0].Location != "body.password" ||
		invalid.Fields[0].Message != "use at least 8 characters" {
		t.Fatalf("short password: %v", err)
	}
	created, err := svc.CreateUser(ctx, admin, "lin@example.com", "林夏", "12345678", false)
	if err != nil || created.Email != "lin@example.com" {
		t.Fatalf("create: %+v %v", created, err)
	}
	if _, err := svc.Login(ctx, "lin@example.com", "12345678", "10.70.0.2"); err != nil {
		t.Fatal(err)
	}
}
