package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"guanka/internal/gitsync"
)

// TestRepoFlow walks 产品全貌 §3 steps 2 and 6: a requirement from the register
// is linked by the repository, the board shows the spec check, a fix clears it,
// and a prototype preview address is refused as an artifact link.
func TestRepoFlow(t *testing.T) {
	handler, svc, _, admin := repoAdmin(t)
	me := decodeID(t, callOK(t, handler, admin, http.MethodGet, "/api/auth/me", ""))
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银","summary":"虚构门店"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"结账","version":"v1.0"}`)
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
	writeFlow(t, src, "docs/1_需求/REQ-001-收银.md", "# 收银\n\n需求：REQ-001\n\n验收标准\n能结账\n")
	writeFlow(t, src, "docs/2_原型/REQ-001-收银.html", "<!doctype html><h1>收银原型</h1>\n")
	writeFlow(t, src, "docs/3_方案/方案.md", "还没有编号\n")
	writeFlow(t, src, "docs/password.txt", "hidden\n")
	writeFlow(t, src, "docs/README.md", "说明\n")
	flowCommit(t, src, "first")

	svc.SetRepoFetcher(func(ctx context.Context, req gitsync.Request) (gitsync.Result, error) {
		if req.Credential != "shop-token-not-real" || strings.Contains(req.URL, "shop-token-not-real") {
			t.Fatalf("credential leaked into the fetch: %+v", req)
		}
		req.URL = src
		req.Credential = ""
		return gitsync.Fetch(ctx, req)
	})
	var saved repoJSON
	mustJSON(t, callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/repo",
		`{"url":"https://example.com/shop.git","branch":"main","docDir":"docs","convention":"zh","credential":"shop-token-not-real"}`), &saved)
	var synced struct {
		OK     bool `json:"ok"`
		Issues int  `json:"issues"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/repo/sync", `{}`), &synced)
	if !synced.OK || synced.Issues < 3 {
		t.Fatalf("first sync %+v", synced)
	}
	var board struct {
		RepoBound bool `json:"repoBound"`
		LintOpen  int  `json:"lintOpen"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/board", ""), &board)
	if !board.RepoBound || board.LintOpen != synced.Issues {
		t.Fatalf("board %+v sync %+v", board, synced)
	}
	doc := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/repo-docs/file?path="+urlQuery("1_需求/REQ-001-收银.md"), ""))
	if !strings.Contains(doc, "验收标准") || !strings.Contains(doc, "REQ-001") {
		t.Fatalf("requirement doc %s", doc)
	}

	secret := strings.Repeat("p", 32)
	proto := httptest.NewServer(PrototypeHandler(svc, "http://localhost:3000", "", secret))
	t.Cleanup(proto.Close)
	svc.SetPrototype(proto.URL, secret)
	var preview struct {
		PreviewURL string `json:"previewUrl"`
		Body       string `json:"body"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/repo-docs/file?path="+urlQuery("2_原型/REQ-001-收银.html"), ""), &preview)
	if !strings.HasPrefix(preview.PreviewURL, "http") || !strings.Contains(preview.Body, "收银原型") {
		t.Fatalf("preview %+v", preview)
	}

	os.Remove(filepath.Join(src, "docs", "password.txt"))
	os.Remove(filepath.Join(src, "docs", "README.md"))
	writeFlow(t, src, "docs/3_方案/方案.md", "需求：REQ-001\n\n方案正文\n")
	flowCommit(t, src, "fixed")
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/repo/sync", `{}`), &synced)
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/board", ""), &board)
	if !synced.OK || synced.Issues != 0 || board.LintOpen != 0 {
		t.Fatalf("after the fix sync %+v board %+v", synced, board)
	}

	rejected := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews", fmt.Sprintf(
		`{"version":"v1.0","phase":"requirement","selfCheck":"对照了仓库里的原型","items":[{"requirement":"REQ-001","links":[%q]}]}`, preview.PreviewURL), admin))
	if rejected.Code != http.StatusUnprocessableEntity || !strings.Contains(rejected.Body.String(), "原型预览地址会过期") {
		t.Fatalf("preview link %d %s", rejected.Code, rejected.Body.String())
	}
	const kept = "https://files.example/cashier.html"
	review := callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/reviews", fmt.Sprintf(
		`{"version":"v1.0","phase":"requirement","selfCheck":"对照了仓库里的原型","items":[{"requirement":"REQ-001","links":[%q]}]}`, kept))
	if !strings.Contains(string(review), kept) {
		t.Fatalf("review did not keep the document link: %s", review)
	}
}

func flowGit(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	flowRun(t, dir, "init")
	flowRun(t, dir, "checkout", "-b", "main")
	flowRun(t, dir, "config", "user.email", "dev@example.com")
	flowRun(t, dir, "config", "user.name", "Dev")
	return dir
}

func flowCommit(t *testing.T, dir, message string) {
	t.Helper()
	flowRun(t, dir, "add", "-A")
	flowRun(t, dir, "commit", "-m", message)
}

func flowRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v %s", strings.Join(args, " "), err, out)
	}
}

func writeFlow(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
		t.Fatal(err)
	}
}
