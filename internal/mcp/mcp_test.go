package mcp_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/mcp"
	"guanka/internal/store/storetest"
)

func TestToolsAreExactlyTheTwentyOne(t *testing.T) {
	names := mcp.ToolNames()
	want := []string{
		"get_board", "get_requirement", "list_tasks", "get_rules",
		"create_requirement", "update_requirement", "start_phase", "create_task", "claim_task",
		"complete_task", "release_task", "log_effort", "get_doc", "save_doc", "upload_attachment",
		"request_review", "add_comment", "report_blocker",
		"list_bugs", "report_bug", "resolve_bug",
	}
	if !slices.Equal(names, want) {
		t.Fatalf("tools = %v", names)
	}
}

func TestAgentCanReadTheBoard(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	ctx := context.Background()
	if err := svc.BootstrapAdmin(ctx, "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	logged, err := svc.Login(ctx, "ada@example.com", "correct-horse-1", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	who := app.Human(logged.User.ID, app.SourceWeb)
	if _, err := svc.CreateProject(ctx, who, "shop", "Shop"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, who, "shop", app.VersionInput{Code: "v1.0", Scope: "first"}); err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateAgent(ctx, who, "shop", app.AgentInput{Name: "Claude", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint:   server.URL,
		HTTPClient: &http.Client{Transport: bearerTrip{base: http.DefaultTransport, token: created.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		got = append(got, tool.Name)
	}
	slices.Sort(got)
	want := append([]string(nil), mcp.ToolNames()...)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("listed %v, want %v", got, want)
	}

	result, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "get_board", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("get_board error: %+v", result)
	}
	reported, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "report_bug", Arguments: map[string]any{"title": "打不开", "severity": 2},
	})
	if err != nil || reported.IsError {
		t.Fatalf("report_bug: %v %+v", err, reported)
	}
	resolved, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "resolve_bug", Arguments: map[string]any{"bug": "BUG-1", "resolution": "fixed", "rowVersion": 1},
	})
	if err != nil || resolved.IsError {
		t.Fatalf("resolve_bug: %v %+v", err, resolved)
	}

	missing, err := http.NewRequest(http.MethodPost, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	missing.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(missing)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d body = %s", response.StatusCode, body)
	}

	// A forged session id and a non-local Host are both accepted: the endpoint is stateless and token-only.
	initBody := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`)
	forged, err := http.NewRequest(http.MethodPost, server.URL, bytes.NewReader(initBody))
	if err != nil {
		t.Fatal(err)
	}
	forged.Host = "evil.example"
	forged.Header.Set("Content-Type", "application/json")
	forged.Header.Set("Accept", "application/json, text/event-stream")
	forged.Header.Set("Authorization", "Bearer "+created.Token)
	forged.Header.Set("Mcp-Session-Id", "forged-session")
	response, err = http.DefaultClient.Do(forged)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ = io.ReadAll(response.Body)
	if response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusNotFound {
		t.Fatalf("stateless mcp status = %d body = %s", response.StatusCode, body)
	}
}

type bearerTrip struct {
	base  http.RoundTripper
	token string
}

func (b bearerTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(clone)
}
