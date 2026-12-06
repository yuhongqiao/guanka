package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"guanka/internal/gitsync"
)

func TestReviewDetailIncludesSnapshotFiles(t *testing.T) {
	handler, svc, _, admin := repoAdmin(t)
	me := decodeID(t, callOK(t, handler, admin, http.MethodGet, "/api/auth/me", ""))
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银","summary":"虚构门店"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"收银","version":"v1.0"}`)
	var phases []struct {
		Phase    string `json:"phase"`
		PassRule string `json:"passRule"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/phases", ""), &phases)
	for _, phase := range phases {
		if phase.Phase != "requirement" {
			continue
		}
		callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/phases/requirement", fmt.Sprintf(
			`{"passRule":%q,"criteria":["能结账"],"approverIds":[%q]}`, phase.PassRule, me))
	}

	src := flowGit(t)
	writeFlow(t, src, "docs/1_需求/REQ-001-收银.md", "# 收银\n\n第一版\n")
	flowCommit(t, src, "first")
	svc.SetRepoFetcher(func(ctx context.Context, req gitsync.Request) (gitsync.Result, error) {
		req.URL = src
		req.Credential = ""
		return gitsync.Fetch(ctx, req)
	})
	callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/repo",
		`{"url":"https://example.com/shop.git","branch":"main","docDir":"docs","convention":"zh","credential":"shop-token-not-real"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/repo/sync", `{}`)

	created := struct {
		ID string `json:"id"`
	}{}
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/reviews",
		`{"version":"v1.0","phase":"requirement","selfCheck":"已对照仓库","items":[{"requirement":"REQ-001","links":["https://example.com/cashier"]}]}`), &created)
	var detail struct {
		Items []struct {
			Links        []string `json:"links"`
			SyncedAt     string   `json:"syncedAt"`
			SyncFailedAt string   `json:"syncFailedAt"`
			Files        []struct {
				Path   string `json:"path"`
				Kind   string `json:"kind"`
				Title  string `json:"title"`
				Commit string `json:"commit"`
				Status string `json:"status"`
			} `json:"files"`
		} `json:"items"`
	}
	raw := callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/reviews/"+created.ID, "")
	mustJSON(t, raw, &detail)
	if len(detail.Items) != 1 || len(detail.Items[0].Links) != 1 || detail.Items[0].Links[0] != "https://example.com/cashier" {
		t.Fatalf("links %+v", detail.Items)
	}
	if detail.Items[0].SyncedAt == "" || len(detail.Items[0].Files) != 1 {
		t.Fatalf("detail %+v", detail.Items[0])
	}
	file := detail.Items[0].Files[0]
	if file.Path != "1_需求/REQ-001-收银.md" || file.Kind != "doc" || file.Title != "收银" || file.Status != "unchanged" || len(file.Commit) != 40 {
		t.Fatalf("file %+v", file)
	}
	if strings.Contains(string(raw), `"blob"`) || strings.Contains(string(raw), `"syncFailedAt"`) {
		t.Fatalf("review detail before a failed sync: %s", raw)
	}
	syncedAt := detail.Items[0].SyncedAt

	svc.SetRepoFetcher(func(context.Context, gitsync.Request) (gitsync.Result, error) {
		return gitsync.Result{}, errors.New("repository is unreachable")
	})
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/repo/sync", `{}`, http.StatusConflict, "SYNC_FAILED")
	raw = callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/reviews/"+created.ID, "")
	mustJSON(t, raw, &detail)
	if !strings.Contains(string(raw), `"syncFailedAt"`) || detail.Items[0].SyncFailedAt == "" || detail.Items[0].SyncedAt != syncedAt {
		t.Fatalf("after the failed sync: %s", raw)
	}
	success, err := time.Parse(time.RFC3339Nano, detail.Items[0].SyncedAt)
	if err != nil {
		t.Fatal(err)
	}
	failedAt, err := time.Parse(time.RFC3339Nano, detail.Items[0].SyncFailedAt)
	if err != nil {
		t.Fatal(err)
	}
	if !failedAt.After(success) || detail.Items[0].Files[0].Status != "unchanged" {
		t.Fatalf("failed sync moved the comparison: %s", raw)
	}

	svc.SetRepoFetcher(func(ctx context.Context, req gitsync.Request) (gitsync.Result, error) {
		req.URL = src
		req.Credential = ""
		return gitsync.Fetch(ctx, req)
	})
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/repo/sync", `{}`)
	raw = callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/reviews/"+created.ID, "")
	mustJSON(t, raw, &detail)
	if strings.Contains(string(raw), `"syncFailedAt"`) || detail.Items[0].SyncedAt == syncedAt {
		t.Fatalf("after the later success: %s", raw)
	}
}

func TestCancelTaskRejectsAStaleRowVersion(t *testing.T) {
	handler, cookie := shopHandler(t, "192.0.2.93")
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`)
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货","version":"v1.0"}`)
	var created struct {
		ID         string `json:"id"`
		RowVersion int    `json:"rowVersion"`
		Status     string `json:"status"`
	}
	mustJSON(t, callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements/REQ-001/tasks",
		`{"phase":"requirement","name":"写标准"}`), &created)
	if created.ID == "" || created.Status == "" {
		t.Fatalf("task %+v", created)
	}
	expectCode(t, handler, cookie, http.MethodPost, "/api/projects/shop/tasks/"+created.ID+"/cancel",
		fmt.Sprintf(`{"rowVersion":%d,"reason":"这版不做"}`, created.RowVersion+1), http.StatusConflict, "CONFLICT")
	var left struct {
		Status     string `json:"status"`
		RowVersion int    `json:"rowVersion"`
	}
	mustJSON(t, callOK(t, handler, cookie, http.MethodGet, "/api/projects/shop/tasks/"+created.ID, ""), &left)
	if left.Status != created.Status || left.RowVersion != created.RowVersion {
		t.Fatalf("task changed after the stale cancel: %+v", left)
	}
}
