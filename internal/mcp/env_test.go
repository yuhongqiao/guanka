package mcp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/mcp"
	"guanka/internal/secret"
	"guanka/internal/store/storetest"
)

func TestAgentRecordsAReleaseAndReadsATestSecret(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(box)
	svc.SetFiles(t.TempDir(), 1<<20)
	loc := time.FixedZone("CST", 8*3600)
	svc.SetNow(func() time.Time { return time.Date(2026, 12, 1, 12, 59, 0, 0, loc) })
	ctx := context.Background()
	if _, err := svc.BootstrapAdmin(ctx, "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	logged, err := svc.Login(ctx, "ada@example.com", "correct-horse-1", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	who := app.Human(logged.User.ID, app.SourceWeb)
	if _, err := svc.CreateProject(ctx, who, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, who, "shop", app.VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RegisterRequirement(ctx, who, "shop", app.RequirementInput{Version: "v1.0", Name: "银行卡收款"}); err != nil {
		t.Fatal(err)
	}
	env, err := svc.CreateEnvironment(ctx, who, "shop", app.EnvironmentInput{Name: "测试环境", Purpose: "test", URL: "https://test.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := svc.CreateAgent(ctx, who, "shop", app.AgentInput{Name: "Claude", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint:   server.URL,
		HTTPClient: &http.Client{Transport: bearerTrip{base: http.DefaultTransport, token: agent.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	recorded, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "record_deployment", Arguments: map[string]any{
		"environment": env.ID.String(), "version": "v1.0", "commit": "abc1234", "result": "success",
		"requirements": []string{"REQ-001"}, "deployedAt": "2026-11-27T09:30",
	}})
	if err != nil || recorded.IsError || !structuredContains(t, recorded.StructuredContent, "abc1234") || !structuredContains(t, recorded.StructuredContent, "2026-11-27T09:30:00+08:00") {
		t.Fatalf("record %v %s", err, toolText(recorded))
	}
	future, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "record_deployment", Arguments: map[string]any{
		"environment": env.ID.String(), "version": "v1.0", "commit": "later", "result": "success", "deployedAt": "2099-01-01T00:00",
	}})
	if err != nil || future == nil || !future.IsError {
		t.Fatalf("future release %v %s", err, toolText(future))
	}
	secretText := "north-test-password"
	cred, err := svc.CreateCredential(ctx, who, "shop", app.CredentialInput{
		Name: "测试账号", Kind: "password", Purpose: "test", AllowAI: true, Secret: secretText, EnvironmentID: &env.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	read, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "get_test_credential", Arguments: map[string]any{"id": cred.ID.String()}})
	if err != nil || read.IsError || !structuredContains(t, read.StructuredContent, secretText) {
		t.Fatalf("read %v %s", err, toolText(read))
	}
	var detail string
	if err := pool.QueryRow(ctx, `SELECT detail::text FROM activity WHERE action = 'credential.revealed' ORDER BY created_at DESC LIMIT 1`).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(detail, secretText) {
		t.Fatalf("activity kept the secret: %s", detail)
	}
	prod, err := svc.CreateCredential(ctx, who, "shop", app.CredentialInput{
		Name: "生产账号", Kind: "password", Purpose: "production", Secret: secretText, EnvironmentID: &env.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	refused, err := session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "get_test_credential", Arguments: map[string]any{"id": prod.ID.String()}})
	if err != nil {
		t.Fatal(err)
	}
	if !refused.IsError || !strings.Contains(toolText(refused), "AI_READ_NOT_ALLOWED") {
		t.Fatalf("production read %s", toolText(refused))
	}
}
