package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"guanka/internal/gitsync"
	"guanka/internal/secret"
)

func TestFailedSyncRecordsOnlyTheReason(t *testing.T) {
	svc := newTestService(t)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(box)
	svc.SetFiles(t.TempDir(), 32)
	const token = "shop-token-not-real"
	var saw string
	svc.SetRepoFetcher(func(_ context.Context, req gitsync.Request) (gitsync.Result, error) {
		saw = req.Credential
		return gitsync.Result{}, fmt.Errorf("fatal: Authentication failed for 'https://%s@example.com/shop.git'", req.Credential)
	})
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveRepo(ctx, admin, "shop", RepoInput{
		URL: "https://example.com/shop.git", Branch: "main", DocDir: "docs", Convention: "zh", Credential: token,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncRepo(ctx, admin, "shop", false); err == nil {
		t.Fatal("sync succeeded")
	}
	if saw != token {
		t.Fatalf("fetcher saw credential %q", saw)
	}
	view, err := svc.GetRepo(ctx, admin, "shop")
	if err != nil || view.LastSync == nil || view.LastSync.OK || view.LastSync.Reason != "auth" {
		t.Fatalf("last sync %+v %v", view.LastSync, err)
	}
	docs, err := svc.ListRepoDocs(ctx, admin, "shop")
	if err != nil || docs.SyncOK || docs.SyncReason != "auth" {
		t.Fatalf("docs reason %q ok %v err %v", docs.SyncReason, docs.SyncOK, err)
	}
	var detail string
	if err := svc.pool.QueryRow(ctx, `
		SELECT detail::text FROM activity
		WHERE action = 'repo.synced' AND project_id = (SELECT id FROM project WHERE code = 'shop')
	`).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(detail, `"reason": "auth"`) || strings.Contains(detail, "Authentication failed") || strings.Contains(detail, token) {
		t.Fatalf("detail %s", detail)
	}
}
