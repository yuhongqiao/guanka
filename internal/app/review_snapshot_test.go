package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"guanka/internal/domain"
	"guanka/internal/gitsync"
	"guanka/internal/secret"
)

func TestReviewSnapshotNoticesFilesChangedAfterTheRequest(t *testing.T) {
	svc := newTestService(t)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(box)
	svc.SetFiles(t.TempDir(), 1<<20)
	src := snapshotGit(t)
	svc.SetRepoFetcher(func(ctx context.Context, req gitsync.Request) (gitsync.Result, error) {
		req.URL = src
		req.Credential = ""
		return gitsync.Fetch(ctx, req)
	})
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Version: "v1.0", Name: "收银"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", "requirement", "all", []string{"能结账"}, []uuid.UUID{admin.UserID}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveRepo(ctx, admin, "shop", RepoInput{
		URL: "https://example.com/shop.git", Branch: "main", DocDir: "docs", Convention: "zh", Credential: "shop-token-not-real",
	}); err != nil {
		t.Fatal(err)
	}

	writeSnapshot(t, src, "docs/1_需求/REQ-001-收银.md", "# 收银\n\n第一版\n")
	writeSnapshot(t, src, "docs/1_需求/REQ-001-说明.md", "# 说明\n")
	writeSnapshot(t, src, "docs/3_方案/方案.md", "# 方案\n\n需求：REQ-001\n\n正文\n")
	writeSnapshot(t, src, "docs/README.md", "说明\n")
	snapshotCommit(t, src, "first")
	first, err := svc.SyncRepo(ctx, admin, "shop", false)
	if err != nil || first.Commit == "" {
		t.Fatalf("first sync %s %v", first.Commit, err)
	}
	rows := snapshotArtifacts(t, svc, ctx)
	cashier, note, plan, readme := rows["1_需求/REQ-001-收银.md"], rows["1_需求/REQ-001-说明.md"], rows["3_方案/方案.md"], rows["README.md"]
	if cashier.commit != first.Commit || note.commit != first.Commit || plan.commit != first.Commit || readme.commit != first.Commit {
		t.Fatalf("first commits %+v head %s", rows, first.Commit)
	}
	if len(cashier.blob) != 40 || cashier.blob == note.blob {
		t.Fatalf("blobs %+v", rows)
	}

	writeSnapshot(t, src, "docs/README.md", "改了说明\n")
	snapshotCommit(t, src, "readme only")
	second, err := svc.SyncRepo(ctx, admin, "shop", false)
	if err != nil || second.Commit == first.Commit {
		t.Fatalf("second sync %s %v", second.Commit, err)
	}
	kept := snapshotArtifacts(t, svc, ctx)
	for _, path := range []string{"1_需求/REQ-001-收银.md", "1_需求/REQ-001-说明.md", "3_方案/方案.md"} {
		if kept[path].commit != first.Commit || kept[path].blob != rows[path].blob {
			t.Fatalf("%s changed when only the readme did: before %+v after %+v", path, rows[path], kept[path])
		}
	}
	if kept["README.md"].commit != second.Commit || kept["README.md"].blob == readme.blob {
		t.Fatalf("readme %+v second %s", kept["README.md"], second.Commit)
	}

	review, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "已对照仓库",
		Items: []ReviewRequestItem{{Requirement: "REQ-001", Links: []string{"https://example.com/cashier"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	stored := snapshotJSON(t, svc, ctx, "shop")
	var saved []storedFile
	if err := json.Unmarshal(stored, &saved); err != nil {
		t.Fatal(err)
	}
	byPath := map[string]storedFile{}
	for _, file := range saved {
		byPath[file.Path] = file
	}
	for _, path := range []string{"1_需求/REQ-001-收银.md", "1_需求/REQ-001-说明.md", "3_方案/方案.md"} {
		file, ok := byPath[path]
		if !ok || file.Blob == "" || file.Commit != first.Commit {
			t.Fatalf("snapshot %s %+v", path, saved)
		}
	}
	if _, ok := byPath["README.md"]; ok {
		t.Fatalf("readme is not linked to REQ-001: %+v", saved)
	}

	writeSnapshot(t, src, "docs/1_需求/REQ-001-收银.md", "# 收银\n\n申请后又改了\n")
	if err := os.Remove(filepath.Join(src, "docs", "1_需求", "REQ-001-说明.md")); err != nil {
		t.Fatal(err)
	}
	writeSnapshot(t, src, "docs/1_需求/REQ-001-新.md", "# 新的\n")
	snapshotCommit(t, src, "after the request")
	third, err := svc.SyncRepo(ctx, admin, "shop", false)
	if err != nil || third.Commit == second.Commit {
		t.Fatalf("third sync %s %v", third.Commit, err)
	}
	got, err := svc.GetReview(ctx, admin, "shop", review.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || len(got.Items[0].Links) != 1 || got.Items[0].Links[0] != "https://example.com/cashier" {
		t.Fatalf("links %+v", got.Items)
	}
	if got.Items[0].SyncedAt == nil || got.Items[0].SyncFailedAt != nil {
		t.Fatalf("sync times %+v", got.Items[0].SyncedAt)
	}
	status := map[string]ReviewFile{}
	for _, file := range got.Items[0].Files {
		status[file.Path] = file
	}
	changed := status["1_需求/REQ-001-收银.md"]
	if changed.Status != reviewFileChanged || changed.Commit != first.Commit || changed.CurrentCommit != third.Commit || changed.Title != "收银" {
		t.Fatalf("changed %+v", changed)
	}
	deleted := status["1_需求/REQ-001-说明.md"]
	if deleted.Status != reviewFileDeleted || deleted.Commit != first.Commit || deleted.Title != "说明" {
		t.Fatalf("deleted %+v", deleted)
	}
	added := status["1_需求/REQ-001-新.md"]
	if added.Status != reviewFileAdded || added.Commit != "" || added.Title != "新的" {
		t.Fatalf("added %+v", added)
	}
	same := status["3_方案/方案.md"]
	if same.Status != reviewFileUnchanged || same.Commit != first.Commit || same.CurrentCommit != "" || same.Title != "方案" {
		t.Fatalf("unchanged %+v", same)
	}
	if len(status) != 4 {
		t.Fatalf("files %+v", got.Items[0].Files)
	}
	if !containsAction(got.AllowedActions, "vote") {
		t.Fatalf("vote hidden after the files changed: %+v", got.AllowedActions)
	}
	report, err := svc.ReviewReport(ctx, admin, "shop", review.ID)
	if err != nil {
		t.Fatal(err)
	}
	html := string(report.Body)
	for _, want := range []string{
		"收银 " + first.Commit + " 申请后又改过 / Changed after the request（现在 / now " + third.Commit + "）",
		"说明 " + first.Commit + " 已删除 / Deleted",
		"新的 申请后新增 / Added after the request",
		"方案 " + first.Commit,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %s in %s", want, html)
		}
	}
	if !strings.Contains(html, snapshotSyncLine(*got.Items[0].SyncedAt)) || strings.Contains(html, "的同步失败") {
		t.Fatalf("sync line in %s", html)
	}
	checks := make([]Check, len(got.Criteria))
	for i, text := range got.Criteria {
		checks[i] = Check{Text: text, Result: "pass"}
	}
	voted, err := svc.Vote(ctx, admin, "shop", review.ID, VoteInput{Conclusion: "pass", Checks: checks, IP: "192.0.2.40"})
	if err != nil {
		t.Fatal(err)
	}
	if voted.Status != string(domain.OutcomePassed) {
		t.Fatalf("vote after a later edit: %s", voted.Status)
	}
}

func TestReviewWithoutARepositoryKeepsOnlyLinks(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "plain", "无仓库"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "plain", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "plain", RequirementInput{Version: "v1.0", Name: "退货"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePhaseConfig(ctx, admin, "plain", "requirement", "all", []string{"能退"}, []uuid.UUID{admin.UserID}); err != nil {
		t.Fatal(err)
	}
	review, err := svc.RequestReview(ctx, admin, "plain", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "没有仓库",
		Items: []ReviewRequestItem{{Requirement: "REQ-001", Links: []string{"https://example.com/return"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Items) != 1 || review.Items[0].Files != nil || review.Items[0].SyncedAt != nil || review.Items[0].SyncFailedAt != nil || len(review.Items[0].Links) != 1 {
		t.Fatalf("item %+v", review.Items)
	}
	var missing bool
	if err := svc.pool.QueryRow(ctx, `
		SELECT snapshot IS NULL
		FROM review_item ri
		JOIN review r ON r.id = ri.review_id
		JOIN version v ON v.id = r.version_id
		JOIN project p ON p.id = v.project_id
		WHERE p.code = 'plain'
	`).Scan(&missing); err != nil || !missing {
		t.Fatalf("snapshot null %v %v", missing, err)
	}
}

func TestReviewKeepsTheLastSuccessfulSyncWhenALaterSyncFails(t *testing.T) {
	svc := newTestService(t)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(box)
	svc.SetFiles(t.TempDir(), 1<<20)
	src := snapshotGit(t)
	fail := false
	svc.SetRepoFetcher(func(ctx context.Context, req gitsync.Request) (gitsync.Result, error) {
		if fail {
			return gitsync.Result{}, errors.New("repository is unreachable")
		}
		req.URL = src
		req.Credential = ""
		return gitsync.Fetch(ctx, req)
	})
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Version: "v1.0", Name: "收银"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePhaseConfig(ctx, admin, "shop", "requirement", "all", []string{"能结账"}, []uuid.UUID{admin.UserID}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveRepo(ctx, admin, "shop", RepoInput{
		URL: "https://example.com/shop.git", Branch: "main", DocDir: "docs", Convention: "zh", Credential: "shop-token-not-real",
	}); err != nil {
		t.Fatal(err)
	}
	writeSnapshot(t, src, "docs/1_需求/REQ-001-收银.md", "# 收银\n\n第一版\n")
	snapshotCommit(t, src, "first")
	if _, err := svc.SyncRepo(ctx, admin, "shop", false); err != nil {
		t.Fatal(err)
	}
	review, err := svc.RequestReview(ctx, admin, "shop", ReviewRequest{
		Version: "v1.0", Phase: "requirement", SelfCheck: "已对照仓库",
		Items: []ReviewRequestItem{{Requirement: "REQ-001", Links: []string{"https://example.com/cashier"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetReview(ctx, admin, "shop", review.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.Items[0].SyncedAt == nil || got.Items[0].SyncFailedAt != nil || len(got.Items[0].Files) != 1 {
		t.Fatalf("before the failure %+v", got.Items)
	}
	successAt := *got.Items[0].SyncedAt
	before := got.Items[0].Files[0]
	if before.Status != reviewFileUnchanged || before.Commit == "" {
		t.Fatalf("file before the failure %+v", before)
	}

	writeSnapshot(t, src, "docs/1_需求/REQ-001-收银.md", "# 收银\n\n申请后又改了\n")
	snapshotCommit(t, src, "after the request")
	fail = true
	if _, err := svc.SyncRepo(ctx, admin, "shop", false); !errors.Is(err, ErrSyncFailed) {
		t.Fatalf("failed sync: %v", err)
	}
	got, err = svc.GetReview(ctx, admin, "shop", review.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.Items[0].SyncedAt == nil || !got.Items[0].SyncedAt.Equal(successAt) {
		t.Fatalf("syncedAt moved after the failure: before %s after %+v", successAt, got.Items[0].SyncedAt)
	}
	if got.Items[0].SyncFailedAt == nil || !got.Items[0].SyncFailedAt.After(successAt) {
		t.Fatalf("syncFailedAt %+v success %s", got.Items[0].SyncFailedAt, successAt)
	}
	if len(got.Items[0].Files) != 1 || got.Items[0].Files[0] != before {
		t.Fatalf("file status changed on a failed sync: before %+v after %+v", before, got.Items[0].Files)
	}
	if !containsAction(got.AllowedActions, "vote") {
		t.Fatalf("vote hidden after a failed sync: %+v", got.AllowedActions)
	}
	report, err := svc.ReviewReport(ctx, admin, "shop", review.ID)
	if err != nil {
		t.Fatal(err)
	}
	html := string(report.Body)
	if !strings.Contains(html, snapshotSyncLine(successAt)) || !strings.Contains(html, snapshotSyncFailedLine(*got.Items[0].SyncFailedAt)) {
		t.Fatalf("acceptance form after the failure: %s", html)
	}

	fail = false
	if _, err := svc.SyncRepo(ctx, admin, "shop", false); err != nil {
		t.Fatal(err)
	}
	got, err = svc.GetReview(ctx, admin, "shop", review.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.Items[0].SyncFailedAt != nil || got.Items[0].SyncedAt == nil || !got.Items[0].SyncedAt.After(successAt) {
		t.Fatalf("after the later success %+v", got.Items[0])
	}
	changed := got.Items[0].Files[0]
	if changed.Status != reviewFileChanged || changed.Commit != before.Commit || changed.CurrentCommit == "" || changed.CurrentCommit == before.Commit {
		t.Fatalf("file after the later success %+v", changed)
	}
	report, err = svc.ReviewReport(ctx, admin, "shop", review.ID)
	if err != nil {
		t.Fatal(err)
	}
	html = string(report.Body)
	if !strings.Contains(html, snapshotSyncLine(*got.Items[0].SyncedAt)) || strings.Contains(html, "的同步失败") {
		t.Fatalf("acceptance form after the later success: %s", html)
	}
}

func snapshotSyncLine(at time.Time) string {
	text := at.Format("2006-01-02 15:04")
	return "文件状态按（" + text + "）的同步比较 / File status compared with the sync at (" + text + ")"
}

func snapshotSyncFailedLine(at time.Time) string {
	text := at.Format("2006-01-02 15:04")
	return "之后（" + text + "）的同步失败 / A later sync at (" + text + ") failed"
}

type snapshotArtifact struct {
	blob   string
	commit string
}

func snapshotArtifacts(t *testing.T, svc *Service, ctx context.Context) map[string]snapshotArtifact {
	t.Helper()
	rows, err := svc.pool.Query(ctx, `
		SELECT a.path, a.blob_id, a.commit_id
		FROM artifact a
		JOIN repo r ON r.id = a.repo_id
		JOIN project p ON p.id = r.project_id
		WHERE p.code = 'shop'
	`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]snapshotArtifact{}
	for rows.Next() {
		var path, blob, commit string
		if err := rows.Scan(&path, &blob, &commit); err != nil {
			t.Fatal(err)
		}
		out[path] = snapshotArtifact{blob: blob, commit: commit}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func snapshotJSON(t *testing.T, svc *Service, ctx context.Context, project string) []byte {
	t.Helper()
	var raw []byte
	if err := svc.pool.QueryRow(ctx, `
		SELECT ri.snapshot
		FROM review_item ri
		JOIN review r ON r.id = ri.review_id
		JOIN version v ON v.id = r.version_id
		JOIN project p ON p.id = v.project_id
		WHERE p.code = $1
	`, project).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("snapshot is null")
	}
	return raw
}

func snapshotGit(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	snapshotRun(t, dir, "init")
	snapshotRun(t, dir, "checkout", "-b", "main")
	snapshotRun(t, dir, "config", "user.email", "dev@example.com")
	snapshotRun(t, dir, "config", "user.name", "Dev")
	return dir
}

func snapshotCommit(t *testing.T, dir, message string) {
	t.Helper()
	snapshotRun(t, dir, "add", "-A")
	snapshotRun(t, dir, "commit", "-m", message)
}

func snapshotRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v %s", strings.Join(args, " "), err, out)
	}
}

func writeSnapshot(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
		t.Fatal(err)
	}
}
