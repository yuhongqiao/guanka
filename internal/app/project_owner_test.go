package app

import (
	"context"
	"errors"
	"testing"

	"guanka/internal/domain"
)

func TestProjectOwnerCanBeChosenAndChanged(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	other, err := svc.CreateUser(ctx, admin, "ning@example.com", "周宁", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	dev, err := svc.CreateUser(ctx, admin, "dev@example.com", "开发", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	created, err := svc.OpenProject(ctx, admin, ProjectInput{Code: "shop", Name: "门店", OwnerID: other.ID.String()})
	if err != nil {
		t.Fatal(err)
	}
	if created.OwnerID != other.ID || created.OwnerName != "周宁" {
		t.Fatalf("owner = %s %s", created.OwnerID, created.OwnerName)
	}
	members, err := svc.ListMembers(ctx, admin, "shop")
	if err != nil {
		t.Fatal(err)
	}
	managers := map[string]bool{}
	for _, member := range members.Items {
		if member.Role == string(domain.RoleManager) && member.Kind == "human" {
			managers[member.Name] = true
		}
	}
	if !managers["ada"] || !managers["周宁"] {
		t.Fatalf("managers = %v", members.Items)
	}
	feed, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if !activityLabel(feed.Items, "member.added", "周宁") {
		t.Fatalf("create activity = %+v", feed.Items)
	}

	if _, err := svc.AddMember(ctx, admin, "shop", "dev@example.com", "developer"); err != nil {
		t.Fatal(err)
	}
	feed, err = svc.ListActivity(ctx, admin, "shop", ActivityFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if !activityLabel(feed.Items, "member.added", "开发") {
		t.Fatalf("email add label = %+v", feed.Items)
	}
	_, err = svc.PatchProject(ctx, admin, "shop", ProjectPatch{OwnerID: strPtr(dev.ID.String())})
	var invalid *ValidationError
	if !errors.As(err, &invalid) || len(invalid.Fields) == 0 || invalid.Fields[0].Location != "body.ownerId" {
		t.Fatalf("non-manager owner: %v", err)
	}
	changed, err := svc.PatchProject(ctx, admin, "shop", ProjectPatch{OwnerID: strPtr(admin.UserID.String())})
	if err != nil {
		t.Fatal(err)
	}
	if changed.OwnerID != admin.UserID || changed.OwnerName != "ada" {
		t.Fatalf("new owner = %s %s", changed.OwnerID, changed.OwnerName)
	}
	feed, err = svc.ListActivity(ctx, admin, "shop", ActivityFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if !activityLabel(feed.Items, "project.owner_changed", "ada") {
		t.Fatalf("owner activity = %+v", feed.Items)
	}
	updated := false
	for _, item := range feed.Items {
		if item.Action == "project.updated" {
			updated = true
		}
	}
	if updated {
		t.Fatal("changing only the owner also wrote project.updated")
	}
}

func activityLabel(items []Activity, action, label string) bool {
	for _, item := range items {
		if item.Action == action && item.Label == label {
			return true
		}
	}
	return false
}
