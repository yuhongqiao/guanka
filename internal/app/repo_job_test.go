package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"guanka/internal/gitsync"
	"guanka/internal/secret"
)

func TestSyncAllReposSkipsAPausedProject(t *testing.T) {
	svc := newTestService(t)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(box)
	svc.SetFiles(t.TempDir(), 32)
	var fetched []string
	svc.SetRepoFetcher(func(_ context.Context, req gitsync.Request) (gitsync.Result, error) {
		fetched = append(fetched, req.URL)
		return gitsync.Result{}, errors.New("stop after the call")
	})
	ctx := t.Context()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, admin, "old", "旧店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveRepo(ctx, admin, "shop", RepoInput{
		URL: "https://example.com/shop.git", Branch: "main", DocDir: "docs", Convention: "zh", Credential: "shop-token-not-real",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveRepo(ctx, admin, "old", RepoInput{
		URL: "https://example.com/old.git", Branch: "main", DocDir: "docs", Convention: "zh", Credential: "old-token-not-real",
	}); err != nil {
		t.Fatal(err)
	}
	paused := "paused"
	if _, err := svc.PatchProject(ctx, admin, "old", ProjectPatch{Status: &paused}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SyncAllRepos(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fetched) != 1 || fetched[0] != "https://example.com/shop.git" {
		t.Fatalf("fetched %v", fetched)
	}
	var shopSync, oldSync int
	if err := svc.pool.QueryRow(ctx, `
		SELECT count(*) FROM activity
		WHERE action = 'repo.synced' AND project_id = (SELECT id FROM project WHERE code = 'shop')
	`).Scan(&shopSync); err != nil || shopSync != 1 {
		t.Fatalf("shop sync rows %d %v", shopSync, err)
	}
	if err := svc.pool.QueryRow(ctx, `
		SELECT count(*) FROM activity
		WHERE action = 'repo.synced' AND project_id = (SELECT id FROM project WHERE code = 'old')
	`).Scan(&oldSync); err != nil || oldSync != 0 {
		t.Fatalf("paused sync rows %d %v", oldSync, err)
	}
	var bound int
	if err := svc.pool.QueryRow(ctx, `SELECT count(*) FROM activity WHERE action = 'repo.bound'`).Scan(&bound); err != nil || bound != 2 {
		t.Fatalf("bound %d %v", bound, err)
	}
}
