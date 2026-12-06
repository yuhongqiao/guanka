package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/gitsync"
	"guanka/internal/secret"
	"guanka/internal/store/storetest"
)

func TestRepoBindSyncAndHooks(t *testing.T) {
	handler, svc, pool, admin := repoAdmin(t)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"结账","version":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"quiet","name":"静室"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"late","name":"晚班"}`)

	var unbound struct {
		Bound          bool     `json:"bound"`
		AllowedActions []string `json:"allowedActions"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/repo", ""), &unbound)
	if unbound.Bound || !hasAction(unbound.AllowedActions, "edit") {
		t.Fatalf("unbound %+v", unbound)
	}
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/quiet/repo/sync", `{}`, http.StatusConflict, "REPO_NOT_BOUND")
	expectCode(t, handler, admin, http.MethodPut, "/api/projects/shop/repo", `{"url":"file:///tmp/shop.git","convention":"zh"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	expectCode(t, handler, admin, http.MethodPut, "/api/projects/shop/repo", `{"url":"https://example.com/shop.git","convention":"fr"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")

	dev := account(t, handler, admin, "dev@example.com", "开发", "user")
	guest := account(t, handler, admin, "guest@example.com", "访客", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"dev@example.com","role":"developer"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"guest@example.com","role":"guest"}`)
	body := `{"url":"https://example.com/shop.git","branch":"main","docDir":"docs","convention":"zh","credential":"shop-token-not-real"}`
	expectCode(t, handler, dev, http.MethodPut, "/api/projects/shop/repo", body, http.StatusForbidden, "FORBIDDEN")
	expectCode(t, handler, guest, http.MethodPut, "/api/projects/shop/repo", body, http.StatusForbidden, "FORBIDDEN")
	expectCode(t, handler, guest, http.MethodPost, "/api/projects/shop/repo/sync", `{}`, http.StatusForbidden, "FORBIDDEN")

	var saved repoJSON
	mustJSON(t, callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/repo", body), &saved)
	if !saved.Bound || !saved.CredentialSet || saved.WebhookSecret == "" || strings.Contains(mustString(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/repo", "")), saved.WebhookSecret) {
		t.Fatalf("saved %+v", saved)
	}
	if strings.Contains(string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/repo", "")), "shop-token-not-real") {
		t.Fatal("the credential came back")
	}
	assertEncrypted(t, pool, "shop-token-not-real")

	var calls int
	svc.SetRepoFetcher(func(_ context.Context, req gitsync.Request) (gitsync.Result, error) {
		calls++
		if req.Credential != "shop-token-not-real" || req.URL != "https://example.com/shop.git" {
			t.Fatalf("fetch %+v", req)
		}
		writeShopTree(t, req.Dir)
		return gitsync.Result{Dir: req.Dir, Commit: "abc123", Changed: 6, Author: "Ada", When: time.Now()}, nil
	})
	var synced app.RepoSync
	mustJSON(t, callOK(t, handler, dev, http.MethodPost, "/api/projects/shop/repo/sync", `{}`), &synced)
	if !synced.OK || synced.Commit != "abc123" || synced.Changed != 6 || synced.Issues != 4 {
		t.Fatalf("sync %+v", synced)
	}
	var board struct {
		RepoBound bool `json:"repoBound"`
		LintOpen  int  `json:"lintOpen"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/board", ""), &board)
	if !board.RepoBound || board.LintOpen != 4 {
		t.Fatalf("board %+v", board)
	}
	doc := callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/repo-docs/file?path="+urlQuery("1_需求/REQ-001-收银.md"), "")
	if !strings.Contains(string(doc), "验收标准") || !strings.Contains(string(doc), "repo-docs/raw?path=") || strings.Contains(string(doc), "<script") {
		t.Fatalf("doc %s", doc)
	}
	expectCode(t, handler, admin, http.MethodGet, "/api/projects/shop/repo-docs/file?path="+urlQuery("../secret.txt"), "", http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	expectCode(t, handler, admin, http.MethodGet, "/api/projects/shop/repo-docs/file?path="+urlQuery("password.txt"), "", http.StatusForbidden, "FORBIDDEN")

	raw := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/repo-docs/raw?path="+urlQuery("2_原型/REQ-001-收银.html"), "", admin))
	if raw.Code != http.StatusOK || !strings.Contains(raw.Header().Get("Content-Disposition"), "attachment") || !strings.Contains(raw.Body.String(), "收银原型") {
		t.Fatalf("raw %d %s %s", raw.Code, raw.Header().Get("Content-Disposition"), raw.Body.String())
	}
	var preview struct {
		PreviewURL string `json:"previewUrl"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/repo-docs/file?path="+urlQuery("2_原型/REQ-001-收银.html"), ""), &preview)
	if preview.PreviewURL != "" {
		t.Fatal(preview.PreviewURL)
	}

	secret := strings.Repeat("p", 32)
	openedAt := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	svc.SetNow(func() time.Time { return openedAt })
	proto := httptest.NewServer(PrototypeHandler(svc, "http://localhost:3000", "", secret))
	t.Cleanup(proto.Close)
	svc.SetPrototype(proto.URL, secret)
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/repo-docs/file?path="+urlQuery("2_原型/REQ-001-收银.html"), ""), &preview)
	if !strings.HasPrefix(preview.PreviewURL, proto.URL+"/p/") {
		t.Fatal(preview.PreviewURL)
	}
	req, err := http.NewRequest(http.MethodGet, preview.PreviewURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", "guanka_session=not-the-main-session")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	page, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || res.Header.Get("Set-Cookie") != "" || res.Header.Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox allow-scripts") || !strings.Contains(res.Header.Get("Content-Security-Policy"), "connect-src 'none'") || !strings.Contains(string(page), "收银原型") {
		t.Fatalf("preview %d cookie %q csp %q body %s", res.StatusCode, res.Header.Get("Set-Cookie"), res.Header.Get("Content-Security-Policy"), page)
	}
	mainPage := serve(handler, apiJSON(http.MethodGet, "/p/not-a-token/2_原型/REQ-001-收银.html", "", admin))
	if strings.Contains(mainPage.Body.String(), "收银原型") {
		t.Fatal("the main site served the prototype")
	}
	svc.SetNow(func() time.Time { return openedAt.Add(59 * time.Minute) })
	still, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	still.Body.Close()
	if still.StatusCode != http.StatusOK {
		t.Fatalf("preview inside the hour: %d", still.StatusCode)
	}
	svc.SetNow(func() time.Time { return openedAt.Add(time.Hour + time.Second) })
	expired, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	expiredBody, _ := io.ReadAll(expired.Body)
	expired.Body.Close()
	if expired.StatusCode != http.StatusUnauthorized || expired.Header.Get("Access-Control-Allow-Origin") != "" || !strings.Contains(string(expiredBody), "预览已过期。回到关卡重新打开原型。") || !strings.Contains(string(expiredBody), "This preview has expired. Go back to Guanka and open the prototype again.") {
		t.Fatalf("expired preview %d %s", expired.StatusCode, expiredBody)
	}
	svc.SetNow(func() time.Time { return openedAt })
	slash := strings.LastIndex(preview.PreviewURL, "/")
	missingReq, err := http.NewRequest(http.MethodGet, preview.PreviewURL[:slash+1]+"missing.html", nil)
	if err != nil {
		t.Fatal(err)
	}
	missing, err := http.DefaultClient.Do(missingReq)
	if err != nil {
		t.Fatal(err)
	}
	missingBody, _ := io.ReadAll(missing.Body)
	missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound || missing.Header.Get("Access-Control-Allow-Origin") != "" || !strings.Contains(string(missingBody), "原型里没有这个文件。") || !strings.Contains(string(missingBody), "This file is not in the prototype.") {
		t.Fatalf("missing file %d %s", missing.StatusCode, missingBody)
	}

	svc.SetRepoFetcher(func(context.Context, gitsync.Request) (gitsync.Result, error) {
		return gitsync.Result{}, fmt.Errorf("authentication failed for shop-token-not-real")
	})
	failed := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/repo/sync", `{}`, admin))
	if failed.Code != http.StatusConflict || decodeError(t, failed).Code != "SYNC_FAILED" || !strings.Contains(failed.Body.String(), "the repository could not be fetched (auth)") || strings.Contains(failed.Body.String(), "shop-token-not-real") || strings.Contains(failed.Body.String(), "authentication failed") {
		t.Fatalf("failure %d %s", failed.Code, failed.Body.String())
	}

	before := calls
	svc.SetRepoFetcher(func(_ context.Context, req gitsync.Request) (gitsync.Result, error) {
		calls++
		writeShopTree(t, req.Dir)
		return gitsync.Result{Dir: req.Dir, Commit: "abc123", Changed: 0, Author: "Ada", When: time.Now()}, nil
	})
	hook(t, handler, saved.Webhooks.GitHub, saved.WebhookSecret, "", "", http.StatusUnauthorized)
	hook(t, handler, saved.Webhooks.GitHub, saved.WebhookSecret, `{}`, "github", http.StatusNoContent)
	hook(t, handler, saved.Webhooks.GitHub, saved.WebhookSecret, `{"ref":"refs/heads/other"}`, "github", http.StatusNoContent)
	if calls != before {
		t.Fatalf("ignored webhook fetched: %d %d", before, calls)
	}
	hook(t, handler, saved.Webhooks.GitHub, saved.WebhookSecret, `{"ref":"refs/heads/main"}`, "github", http.StatusNoContent)
	hook(t, handler, saved.Webhooks.Gitea, saved.WebhookSecret, `{"ref":"refs/heads/main"}`, "gitea", http.StatusNoContent)
	hook(t, handler, saved.Webhooks.GitLab, saved.WebhookSecret, `{"ref":"refs/heads/main"}`, "gitlab", http.StatusNoContent)
	if calls != before+3 {
		t.Fatalf("webhook calls %d, want %d", calls, before+3)
	}
	unknown := strings.Replace(saved.Webhooks.GitHub, saved.repoID(t), "00000000-0000-0000-0000-000000000000", 1)
	hook(t, handler, unknown, saved.WebhookSecret, `{"ref":"refs/heads/main"}`, "github", http.StatusUnauthorized)

	callOK(t, handler, admin, http.MethodPatch, "/api/projects/late", `{"status":"paused"}`)
	expectCode(t, handler, admin, http.MethodPut, "/api/projects/late/repo", body, http.StatusConflict, "PROJECT_NOT_ACTIVE")
	pausedCalls := calls
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/late/repo/sync", `{}`, http.StatusConflict, "PROJECT_NOT_ACTIVE")
	if calls != pausedCalls {
		t.Fatal("paused sync fetched")
	}
}

type repoJSON struct {
	Bound            bool   `json:"bound"`
	CredentialSet    bool   `json:"credentialSet"`
	WebhookSecret    string `json:"webhookSecret"`
	WebhookSecretSet bool   `json:"webhookSecretSet"`
	Webhooks         struct {
		GitHub string `json:"github"`
		Gitea  string `json:"gitea"`
		GitLab string `json:"gitlab"`
	} `json:"webhooks"`
}

func (r repoJSON) repoID(t *testing.T) string {
	t.Helper()
	id := r.Webhooks.GitHub[strings.LastIndex(r.Webhooks.GitHub, "/")+1:]
	if id == "" {
		t.Fatal(r.Webhooks.GitHub)
	}
	return id
}

func repoAdmin(t *testing.T) (http.Handler, *app.Service, *pgxpool.Pool, *http.Cookie) {
	t.Helper()
	pool := storetest.Pool(t)
	svc := app.New(pool)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(box)
	svc.SetFiles(t.TempDir(), 8<<20)
	svc.SetPublicURL("http://localhost:3000")
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000", AppSecret: strings.Repeat("k", 32)}})
	return handler, svc, pool, loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.81")
}

func assertEncrypted(t *testing.T, pool *pgxpool.Pool, token string) {
	t.Helper()
	var stored string
	if err := pool.QueryRow(t.Context(), `select credential from repo r join project p on p.id = r.project_id where p.code = 'shop'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, "enc:v1:") || strings.Contains(stored, token) {
		t.Fatalf("stored credential %q", stored)
	}
}

func writeShopTree(t *testing.T, root string) {
	t.Helper()
	files := map[string]string{
		"docs/1_需求/REQ-001-收银.md":   "# 收银\n\n需求：REQ-001\n\n验收标准\n能结账\n\n![柜台](counter.png)\n",
		"docs/1_需求/counter.png":     "png",
		"docs/2_原型/REQ-001-收银.html": "<!doctype html><h1 data-prototype=\"shop\">收银原型</h1><script>document.domain</script>\n",
		"docs/3_方案/方案.md":           "没有编号\n",
		"docs/password.txt":         "hidden\n",
		"docs/README.md":            "hi\n",
	}
	for rel, body := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
}

func hook(t *testing.T, handler http.Handler, rawURL, secret, body, provider string, status int) {
	t.Helper()
	path := rawURL[strings.Index(rawURL, "/hooks/"):]
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "192.0.2.40:9"
	switch provider {
	case "github":
		req.Header.Set("X-Hub-Signature-256", "sha256="+sign(secret, body))
	case "gitea":
		req.Header.Set("X-Gitea-Signature", sign(secret, body))
	case "gitlab":
		req.Header.Set("X-Gitlab-Token", secret)
	default:
		req.Header.Set("X-Hub-Signature-256", "sha256="+sign("wrong", body))
	}
	rec := serve(handler, req)
	if rec.Code != status {
		t.Fatalf("hook %s %d %s, want %d", provider, rec.Code, rec.Body.String(), status)
	}
}

func sign(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func urlQuery(path string) string {
	return strings.ReplaceAll(path, "/", "%2F")
}

func mustString(raw []byte) string { return string(raw) }
