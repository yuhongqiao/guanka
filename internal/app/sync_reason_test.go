package app

import (
	"context"
	"encoding/json"
	"errors"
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
	syncErr := error(nil)
	if _, syncErr = svc.SyncRepo(ctx, admin, "shop", false); syncErr == nil {
		t.Fatal("sync succeeded")
	}
	var failed *SyncFailedError
	if !errors.Is(syncErr, ErrSyncFailed) || !errors.As(syncErr, &failed) || failed.Reason != "auth" || strings.Contains(syncErr.Error(), "Authentication") || strings.Contains(syncErr.Error(), token) {
		t.Fatalf("sync error %v", syncErr)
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
	feed, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var note *ActivityNote
	for _, item := range feed.Items {
		if item.Action == "repo.synced" {
			note = item.Note
		}
	}
	if note == nil || note.OK == nil || *note.OK || note.Reason != "auth" {
		t.Fatalf("note %+v", note)
	}
}

func TestSyncActivityNoteKeepsAFailedFlag(t *testing.T) {
	_, success := activityLabelNote([]byte(`{"label":"shop","ok":true,"changed":3}`))
	if success != nil && success.OK != nil {
		t.Fatalf("success %+v", success)
	}
	_, failed := activityLabelNote([]byte(`{"label":"shop","ok":false,"reason":"not_found"}`))
	if failed == nil || failed.OK == nil || *failed.OK || failed.Reason != "not_found" {
		t.Fatalf("failed %+v", failed)
	}
	raw, err := json.Marshal(failed)
	if err != nil || !strings.Contains(string(raw), `"ok":false`) {
		t.Fatalf("encoded %s %v", raw, err)
	}
	_, plain := activityLabelNote([]byte(`{"label":"shop","ok":false}`))
	if plain == nil || plain.OK == nil || *plain.OK || plain.Reason != "" {
		t.Fatalf("plain %+v", plain)
	}
	_, skipped := activityLabelNote([]byte(`{"label":"REQ-021","phase":"prototype","reason":"先不做"}`))
	if skipped == nil || skipped.OK != nil || skipped.Reason != "先不做" {
		t.Fatalf("skip %+v", skipped)
	}
}
