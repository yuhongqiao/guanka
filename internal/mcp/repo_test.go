package mcp_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/gitsync"
	"guanka/internal/mcp"
	"guanka/internal/secret"
	"guanka/internal/store/storetest"
)

func TestSyncRepoIsLimitedAndGuestCannot(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(box)
	svc.SetFiles(t.TempDir(), 1<<20)
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.Local)
	svc.SetNow(func() time.Time { return now })
	svc.SetRepoFetcher(func(_ context.Context, req gitsync.Request) (gitsync.Result, error) {
		writeDoc(t, req.Dir)
		return gitsync.Result{Dir: req.Dir, Commit: "abc", Changed: 1, Author: "Ada", When: now}, nil
	})
	ctx := context.Background()
	if _, err := svc.BootstrapAdmin(ctx, "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	logged, err := svc.Login(ctx, "ada@example.com", "correct-horse-1", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	who := app.Human(logged.User.ID, app.SourceWeb)
	if _, err := svc.CreateProject(ctx, who, "shop", "门店收银"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, who, "shop", app.VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, who, "shop", app.RequirementInput{Version: "v1.0", Name: "结账"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveRepo(ctx, who, "shop", app.RepoInput{
		URL: "https://example.com/shop.git", Branch: "main", DocDir: "docs", Convention: "zh", Credential: "shop-token-not-real",
	}); err != nil {
		t.Fatal(err)
	}
	developer, err := svc.CreateAgent(ctx, who, "shop", app.AgentInput{Name: "店员", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	guest, err := svc.CreateAgent(ctx, who, "shop", app.AgentInput{Name: "旁观", Role: "guest"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)
	devSession := connectMCP(t, ctx, server.URL, developer.Token)
	guestSession := connectMCP(t, ctx, server.URL, guest.Token)
	refused, err := guestSession.CallTool(ctx, &sdkmcp.CallToolParams{Name: "sync_repo", Arguments: map[string]any{}})
	if err != nil || !refused.IsError || !strings.Contains(toolText(refused), "FORBIDDEN") {
		t.Fatalf("guest sync: %v %s", err, toolText(refused))
	}
	first := toolValue[app.RepoSync](t, ctx, devSession, "sync_repo", map[string]any{})
	if !first.OK || first.Changed != 1 {
		t.Fatalf("first %+v", first)
	}
	limited, err := devSession.CallTool(ctx, &sdkmcp.CallToolParams{Name: "sync_repo", Arguments: map[string]any{}})
	if err != nil || !limited.IsError || !strings.Contains(toolText(limited), "RATE_LIMITED") {
		t.Fatalf("second sync: %v %s", err, toolText(limited))
	}
	now = now.Add(time.Minute)
	third := toolValue[app.RepoSync](t, ctx, devSession, "sync_repo", map[string]any{})
	if !third.OK {
		t.Fatalf("third %+v", third)
	}
	doc := toolValue[struct {
		Body string `json:"body"`
	}](t, ctx, devSession, "get_doc", map[string]any{"path": "1_需求/REQ-001-收银.md"})
	if !strings.Contains(doc.Body, "验收标准") {
		t.Fatalf("get_doc %q", doc.Body)
	}
	piece := toolValue[args](t, ctx, devSession, "download_repo_doc", args{"path": "1_需求/REQ-001-收银.md", "offset": 0, "limit": 2})
	if piece["base64"] != "IyA=" || piece["nextOffset"] != float64(2) {
		t.Fatalf("mirror byte range: %v", piece)
	}
	svc.SetRepoFetcher(func(context.Context, gitsync.Request) (gitsync.Result, error) {
		return gitsync.Result{}, fmt.Errorf("fatal: Authentication failed for 'https://example.com/shop.git'")
	})
	now = now.Add(time.Minute)
	failed, err := devSession.CallTool(ctx, &sdkmcp.CallToolParams{Name: "sync_repo", Arguments: map[string]any{}})
	text := toolText(failed)
	if err != nil || failed == nil || !failed.IsError || !strings.Contains(text, "SYNC_FAILED") || !strings.Contains(text, "(auth)") || !strings.Contains(text, "Next: check the credential and that it can read the repository") || strings.Contains(text, "Authentication failed") {
		t.Fatalf("failed sync: %v %s", err, text)
	}
}

func connectMCP(t *testing.T, ctx context.Context, endpoint, token string) *sdkmcp.ClientSession {
	t.Helper()
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint:   endpoint,
		HTTPClient: &http.Client{Transport: bearerTrip{base: http.DefaultTransport, token: token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func writeDoc(t *testing.T, root string) {
	t.Helper()
	full := filepath.Join(root, "docs", "1_需求", "REQ-001-收银.md")
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	body := "# 收银\n\n需求：REQ-001\n\n验收标准\n能结账\n"
	if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
		t.Fatal(err)
	}
}
