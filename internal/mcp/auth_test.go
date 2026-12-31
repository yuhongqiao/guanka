package mcp_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/app"
	"guanka/internal/mcp"
	"guanka/internal/store/storetest"
)

// A session cookie is a real login. /mcp must ignore it and accept only a bearer token.
func TestMCPRejectsASessionCookie(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	ctx := context.Background()
	if _, err := svc.BootstrapAdmin(ctx, "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	logged, err := svc.Login(ctx, "ada@example.com", "correct-horse-1", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CurrentUser(ctx, logged.Token); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)

	response := postMCP(t, server.URL, "", &http.Cookie{Name: "guanka_session", Value: logged.Token})
	if response.StatusCode != http.StatusUnauthorized || !strings.Contains(response.Body, "UNAUTHENTICATED") {
		t.Fatalf("cookie only: %d %s", response.StatusCode, response.Body)
	}
}

func TestMCPRejectsADisabledAgentMember(t *testing.T) {
	svc, who, created, server := mcpShop(t, nil)
	ctx := context.Background()
	if got := postMCP(t, server.URL, created.Token, nil); got.StatusCode == http.StatusUnauthorized {
		t.Fatalf("token before disable: %d %s", got.StatusCode, got.Body)
	}
	if _, err := svc.UpdateMember(ctx, who, "shop", created.Agent.MemberID, "developer", "disabled"); err != nil {
		t.Fatal(err)
	}
	if got := postMCP(t, server.URL, created.Token, nil); got.StatusCode != http.StatusUnauthorized || !strings.Contains(got.Body, "UNAUTHENTICATED") {
		t.Fatalf("disabled member: %d %s", got.StatusCode, got.Body)
	}
}

func TestMCPRejectsADisabledOwnerAccount(t *testing.T) {
	owner := uuid.New()
	svc, who, created, server := mcpShop(t, &owner)
	ctx := context.Background()
	if got := postMCP(t, server.URL, created.Token, nil); got.StatusCode == http.StatusUnauthorized {
		t.Fatalf("token before disable: %d %s", got.StatusCode, got.Body)
	}
	disabled := "disabled"
	if _, err := svc.UpdateUser(ctx, who, owner, app.UserPatch{Status: &disabled}); err != nil {
		t.Fatal(err)
	}
	if got := postMCP(t, server.URL, created.Token, nil); got.StatusCode != http.StatusUnauthorized || !strings.Contains(got.Body, "UNAUTHENTICATED") {
		t.Fatalf("disabled owner: %d %s", got.StatusCode, got.Body)
	}
}

func TestMCPRejectsADisabledOwnerMembership(t *testing.T) {
	owner := uuid.New()
	svc, who, created, server := mcpShop(t, &owner)
	ctx := context.Background()
	if got := postMCP(t, server.URL, created.Token, nil); got.StatusCode == http.StatusUnauthorized {
		t.Fatalf("token before disable: %d %s", got.StatusCode, got.Body)
	}
	members, err := svc.ListMembers(ctx, who, "shop")
	if err != nil {
		t.Fatal(err)
	}
	var memberID uuid.UUID
	for _, member := range members.Items {
		if member.UserID != nil && *member.UserID == owner {
			memberID = member.ID
		}
	}
	if memberID == uuid.Nil {
		t.Fatal("owner is not a member")
	}
	if _, err := svc.UpdateMember(ctx, who, "shop", memberID, "developer", "disabled"); err != nil {
		t.Fatal(err)
	}
	if got := postMCP(t, server.URL, created.Token, nil); got.StatusCode != http.StatusUnauthorized || !strings.Contains(got.Body, "UNAUTHENTICATED") {
		t.Fatalf("disabled owner membership: %d %s", got.StatusCode, got.Body)
	}
}

// mcpShop signs in an administrator, opens a project, and creates an agent.
// owner, when set, is a developer on the project and the agent's owner.
// The placeholder is replaced with the created user id.
func mcpShop(t *testing.T, owner *uuid.UUID) (*app.Service, app.Actor, app.CreatedAgent, *httptest.Server) {
	t.Helper()
	svc := app.New(storetest.Pool(t))
	who, agent, server := setupMCPShop(t, svc, owner)
	return svc, who, agent, server
}

func setupMCPShop(t *testing.T, svc *app.Service, owner *uuid.UUID) (app.Actor, app.CreatedAgent, *httptest.Server) {
	t.Helper()
	ctx := t.Context()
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
	var ownerID *uuid.UUID
	if owner != nil {
		person, err := svc.CreateUser(ctx, who, "dev@example.com", "开发", "battery-staple", false)
		if err != nil {
			t.Fatal(err)
		}
		*owner = person.ID
		ownerID = &person.ID
		if _, err := svc.AddMember(ctx, who, "shop", "dev@example.com", "developer"); err != nil {
			t.Fatal(err)
		}
	}
	created, err := svc.CreateAgent(ctx, who, "shop", app.AgentInput{Name: "Claude", Kind: "claude", Role: "developer", OwnerID: ownerID}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(server.Close)
	return who, created, server
}

type mcpResponse struct {
	StatusCode int
	Body       string
}

func postMCP(t *testing.T, url, token string, cookie *http.Cookie) mcpResponse {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return mcpResponse{StatusCode: res.StatusCode, Body: string(raw)}
}
