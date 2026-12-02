package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/mcp"
	"guanka/internal/store/storetest"
)

func TestDependencyHTTP(t *testing.T) {
	handler, cookie := dependencyShop(t)
	guest := memberCookie(t, handler, cookie, "guest@example.com", "访客", "guest", "192.0.2.90")

	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"","party":"北境银行","kind":"payment"}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" {
		t.Fatalf("blank name %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"收款接口","party":"北境银行","kind":"later"}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" {
		t.Fatalf("bad kind %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"收款接口","party":"北境银行","kind":"payment"}`, guest))
	if rec.Code != http.StatusForbidden || decodeError(t, rec).Code != "FORBIDDEN" {
		t.Fatalf("guest %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"收款接口","party":"北境银行","kind":"payment","status":"done"}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "EVIDENCE_REQUIRED" {
		t.Fatalf("done without a check %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"收款接口","party":"北境银行","kind":"payment","needed":"测试商户号","requirements":["REQ-001"]}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID         string `json:"id"`
		Status     string `json:"status"`
		RowVersion int    `json:"rowVersion"`
	}
	mustJSON(t, rec.Body.Bytes(), &created)
	if created.Status != "waiting" || created.RowVersion != 1 || created.ID == "" {
		t.Fatalf("created %+v", created)
	}

	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/dependencies?open=1&search=商户", "", guest))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("list %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/dependencies?sort=later", "", cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" {
		t.Fatalf("bad sort %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/dependencies/"+created.ID, "", guest))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "测试商户号") {
		t.Fatalf("get %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/dependencies/not-an-id", "", cookie))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad id %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/dependencies/"+created.ID, `{"status":"done","rowVersion":1}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "EVIDENCE_REQUIRED" {
		t.Fatalf("patch done %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/dependencies/"+created.ID, `{"status":"wont","rowVersion":1}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "REASON_REQUIRED" {
		t.Fatalf("patch wont %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/dependencies/"+created.ID, `{"progress":"资料已到","rowVersion":9}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "CONFLICT" {
		t.Fatalf("conflict %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/dependencies/"+created.ID, `{"status":"done","verifyNote":"测试商户号收款成功","rowVersion":1}`, guest))
	if rec.Code != http.StatusForbidden || decodeError(t, rec).Code != "FORBIDDEN" {
		t.Fatalf("guest patch %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/dependencies/"+created.ID, `{"progress":"资料已到","rowVersion":1}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"rowVersion":2`) {
		t.Fatalf("patch %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"发票接口","party":"北境税局","kind":"invoice","agreedOn":"later"}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" {
		t.Fatalf("bad date %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"发票接口","party":"北境税局","kind":"invoice","agreedOn":"2000-01-01"}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"agreedOn":"2000-01-01"`) || !strings.Contains(rec.Body.String(), `"overdue":true`) {
		t.Fatalf("overdue create %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"硬件读卡器","party":"北境设备","kind":"hardware","agreedOn":"2999-01-01"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("future %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/dependencies/"+created.ID, `{"agreedOn":"2999-02-02","rowVersion":2}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"agreedOn":"2999-02-02"`) || strings.Contains(rec.Body.String(), `"overdue":true`) {
		t.Fatalf("patch date %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/dependencies/"+created.ID, `{"agreedOn":"","rowVersion":3}`, cookie))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"agreedOn"`) {
		t.Fatalf("clear date %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/dependencies", "", cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("ordered list %d %s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Items []struct {
			Name    string `json:"name"`
			Overdue bool   `json:"overdue"`
		} `json:"items"`
	}
	mustJSON(t, rec.Body.Bytes(), &listed)
	if len(listed.Items) < 3 || listed.Items[0].Name != "发票接口" || !listed.Items[0].Overdue || listed.Items[1].Overdue || listed.Items[2].Overdue {
		t.Fatalf("overdue first %+v", listed.Items)
	}
}

func TestExternalDependencyFlow(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	svc.SetFiles(t.TempDir(), 64)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	cookie := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.91")
	for _, call := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`},
		{http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"首版"}`},
		{http.MethodPost, "/api/projects/shop/requirements", `{"name":"银行卡收款","version":"v1.0"}`},
	} {
		rec := serve(handler, apiJSON(call.method, call.path, call.body, cookie))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s %d %s", call.method, call.path, rec.Code, rec.Body.String())
		}
	}

	rec := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements/REQ-001", "", cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("requirement %d %s", rec.Code, rec.Body.String())
	}
	for _, phase := range []string{"requirement", "prototype", "design"} {
		version := phaseVersion(t, rec.Body.Bytes(), phase)
		body := fmt.Sprintf(`{"rowVersion":%d,"reason":"这一步已经在项目外做过"}`, version)
		rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/"+phase+"/skip", body, cookie))
		if rec.Code != http.StatusOK || phaseStatusOf(t, rec.Body.Bytes(), phase) != "skipped" {
			t.Fatalf("skip %s %d %s", phase, rec.Code, rec.Body.String())
		}
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/development/start", `{}`, cookie))
	if rec.Code != http.StatusOK || phaseStatusOf(t, rec.Body.Bytes(), "development") != "in_progress" {
		t.Fatalf("start development %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/tasks", `{"phase":"development","name":"接银行接口","doneWhen":"能用测试商户号收款"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("task %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements/REQ-001", "", cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("before dependency %d %s", rec.Code, rec.Body.String())
	}
	development := rec.Body.Bytes()

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"收款接口","party":"北境银行","contact":"钱程","kind":"payment","needed":"测试商户号和报文样例","agreedOn":"2000-01-01","requirements":["REQ-001"]}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"agreedOn":"2000-01-01"`) || !strings.Contains(rec.Body.String(), `"overdue":true`) {
		t.Fatalf("dependency %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID         string `json:"id"`
		RowVersion int    `json:"rowVersion"`
	}
	mustJSON(t, rec.Body.Bytes(), &created)
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements/REQ-001", "", cookie))
	if rec.Code != http.StatusOK || phaseStatusOf(t, rec.Body.Bytes(), "development") != "in_progress" ||
		phaseVersion(t, rec.Body.Bytes(), "development") != phaseVersion(t, development, "development") ||
		!strings.Contains(rec.Body.String(), "测试商户号和报文样例") {
		t.Fatalf("phase stayed %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"发票接口","party":"北境税局","kind":"invoice","agreedOn":"2999-01-01"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("later dependency %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/board", "", cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("board %d %s", rec.Code, rec.Body.String())
	}
	var board struct {
		Dependencies []struct {
			Name        string `json:"name"`
			Overdue     bool   `json:"overdue"`
			OverdueDays int    `json:"overdueDays"`
		} `json:"dependencies"`
	}
	mustJSON(t, rec.Body.Bytes(), &board)
	if len(board.Dependencies) < 2 || board.Dependencies[0].Name != "收款接口" || !board.Dependencies[0].Overdue || board.Dependencies[0].OverdueDays < 1 || board.Dependencies[1].Name != "发票接口" || board.Dependencies[1].Overdue {
		t.Fatalf("overdue first on the board %+v", board.Dependencies)
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/dependencies?sort=updated&order=desc", "", cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("list %d %s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Items []struct {
			Name    string `json:"name"`
			Overdue bool   `json:"overdue"`
		} `json:"items"`
	}
	mustJSON(t, rec.Body.Bytes(), &listed)
	if len(listed.Items) < 2 || listed.Items[0].Name != "收款接口" || !listed.Items[0].Overdue || listed.Items[1].Overdue {
		t.Fatalf("overdue first on the list %+v", listed.Items)
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/comments", fmt.Sprintf(`{"target":"dependency:%s","body":"联调记录：先对报文"}`, created.ID), cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("comment %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, dependencyUpload(t, created.ID, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"objectType":"dependency"`) {
		t.Fatalf("upload %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/blockers", fmt.Sprintf(`{"summary":"等银行测试账号","waitingOn":"北境银行","requirements":["REQ-001"],"dependencyId":%q}`, created.ID), cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), created.ID) {
		t.Fatalf("blocker %d %s", rec.Code, rec.Body.String())
	}
	var blocker struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &blocker)
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements/REQ-001", "", cookie))
	if phaseStatusOf(t, rec.Body.Bytes(), "development") != "blocked" {
		t.Fatalf("blocked by the linked blocker %s", rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/blockers/"+blocker.ID+"/clear", `{}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("clear %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements/REQ-001", "", cookie))
	if phaseStatusOf(t, rec.Body.Bytes(), "development") != "in_progress" {
		t.Fatalf("unblocked %s", rec.Body.String())
	}

	body := fmt.Sprintf(`{"status":"done","verifyNote":"测试商户号收款成功","rowVersion":%d}`, created.RowVersion)
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/dependencies/"+created.ID, body, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"done"`) {
		t.Fatalf("done %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/board", "", cookie))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "收款接口") {
		t.Fatalf("board hid the finished dependency %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements/REQ-001", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"done"`) || !strings.Contains(rec.Body.String(), "测试商户号和报文样例") {
		t.Fatalf("requirement keeps the boundary %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"旧报文","party":"北境银行","kind":"system","needed":"旧接口"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("second %d %s", rec.Code, rec.Body.String())
	}
	var second struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &second)
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/dependencies/"+second.ID, `{"status":"wont","skipReason":"对方取消了这套接口","rowVersion":1}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("wont %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/decisions", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "外部依赖不做：旧报文") {
		t.Fatalf("decision %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/activity?limit=200", "", cookie))
	feed := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(feed, "dependency.created") || !strings.Contains(feed, "dependency.completed") || !strings.Contains(feed, "dependency.skipped") {
		t.Fatalf("activity %d %s", rec.Code, feed)
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/agents", `{"name":"助手","kind":"claude","role":"developer"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("agent %d %s", rec.Code, rec.Body.String())
	}
	var createdAgent struct {
		Token string `json:"token"`
	}
	mustJSON(t, rec.Body.Bytes(), &createdAgent)
	mcpServer := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(mcpServer.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(t.Context(), &sdkmcp.StreamableClientTransport{
		Endpoint:   mcpServer.URL,
		HTTPClient: &http.Client{Transport: dependencyBearer{base: http.DefaultTransport, token: createdAgent.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	registered, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name: "create_dependency",
		Arguments: map[string]any{
			"name": "税控接口", "party": "北境税局", "kind": "invoice", "needed": "测试税号", "agreedOn": "2999-06-01",
		},
	})
	if err != nil || registered.IsError {
		t.Fatalf("mcp create %v %+v", err, registered)
	}
	var aiDep app.Dependency
	raw, err := json.Marshal(registered.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &aiDep); err != nil || aiDep.Name != "税控接口" || aiDep.AgreedOn != "2999-06-01" {
		t.Fatalf("mcp dependency %s %v", raw, err)
	}
	progress := "资料已到"
	updated, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "update_dependency",
		Arguments: map[string]any{"id": aiDep.ID.String(), "progress": progress},
	})
	if err != nil || updated.IsError {
		t.Fatalf("mcp update %v %+v", err, updated)
	}
	for _, call := range []struct {
		name string
		args map[string]any
	}{
		{"done", map[string]any{"id": aiDep.ID.String(), "status": "done", "verifyNote": "测试税号开票成功"}},
		{"wont", map[string]any{"id": aiDep.ID.String(), "status": "wont", "skipReason": "对方取消了"}},
	} {
		refused, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{Name: "update_dependency", Arguments: call.args})
		body, _ := json.Marshal(refused)
		if err != nil || refused == nil || !refused.IsError || !strings.Contains(string(body), "FORBIDDEN") {
			t.Fatalf("mcp %s %v %s", call.name, err, body)
		}
	}
	human := fmt.Sprintf(`{"status":"done","verifyNote":"测试税号开票成功","rowVersion":%d}`, aiDep.RowVersion+1)
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/dependencies/"+aiDep.ID.String(), human, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"done"`) {
		t.Fatalf("person finishes %d %s", rec.Code, rec.Body.String())
	}
}

func TestDependencyArrivalKeepsBlockerOpen(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	cookie := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.93")
	for _, call := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`},
		{http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"首版"}`},
		{http.MethodPost, "/api/projects/shop/requirements", `{"name":"银行卡收款","version":"v1.0"}`},
	} {
		rec := serve(handler, apiJSON(call.method, call.path, call.body, cookie))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s %d %s", call.method, call.path, rec.Code, rec.Body.String())
		}
	}
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"收款接口","party":"北境银行","kind":"payment","needed":"测试商户号","agreedOn":"2026-12-20","requirements":["REQ-001"]}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("dependency %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &created)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/blockers", fmt.Sprintf(`{"summary":"等银行测试账号","waitingOn":"北境银行","requirements":["REQ-001"],"dependencyId":%q}`, created.ID), cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("blocker %d %s", rec.Code, rec.Body.String())
	}
	var blocker struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &blocker)

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/agents", `{"name":"助手","kind":"claude","role":"developer"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("agent %d %s", rec.Code, rec.Body.String())
	}
	var createdAgent struct {
		Token string `json:"token"`
	}
	mustJSON(t, rec.Body.Bytes(), &createdAgent)
	mcpServer := httptest.NewServer(mcp.NewHandler(func() *app.Service { return svc }))
	t.Cleanup(mcpServer.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(t.Context(), &sdkmcp.StreamableClientTransport{
		Endpoint:   mcpServer.URL,
		HTTPClient: &http.Client{Transport: dependencyBearer{base: http.DefaultTransport, token: createdAgent.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	updated, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "update_dependency",
		Arguments: map[string]any{"id": created.ID, "status": "received"},
	})
	if err != nil || updated.IsError {
		t.Fatalf("mcp update %v %+v", err, updated)
	}
	raw, err := json.Marshal(updated.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var arrived app.Dependency
	if err := json.Unmarshal(raw, &arrived); err != nil {
		t.Fatal(err)
	}
	if arrived.Status != "received" || len(arrived.Blockers) != 1 || arrived.Blockers[0].ID.String() != blocker.ID || arrived.Blockers[0].Status != "open" || arrived.Blockers[0].Summary != "等银行测试账号" || len(arrived.Blockers[0].Requirements) != 1 || arrived.Blockers[0].Requirements[0].Code != "REQ-001" {
		t.Fatalf("arrival still lists the blocker %s", raw)
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements/REQ-001", "", cookie))
	if phaseStatusOf(t, rec.Body.Bytes(), "requirement") != "blocked" {
		t.Fatalf("leaving the blocker open changed the requirement %s", rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/blockers", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"dependencyStatus":"received"`) || !strings.Contains(rec.Body.String(), `"dependencyAgreedOn":"2026-12-20"`) || !strings.Contains(rec.Body.String(), `"dependencyArrived":true`) {
		t.Fatalf("blocker card %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/blockers/"+blocker.ID+"/clear", `{}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("clear %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements/REQ-001", "", cookie))
	if phaseStatusOf(t, rec.Body.Bytes(), "requirement") != "in_progress" {
		t.Fatalf("cleared requirement %s", rec.Body.String())
	}
}

type dependencyBearer struct {
	base  http.RoundTripper
	token string
}

func (b dependencyBearer) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(clone)
}

func dependencyShop(t *testing.T) (http.Handler, *http.Cookie) {
	t.Helper()
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	cookie := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.92")
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("project %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"首版"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("version %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements", `{"name":"银行卡收款","version":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("requirement %d %s", rec.Code, rec.Body.String())
	}
	return handler, cookie
}

func dependencyUpload(t *testing.T, id string, cookie *http.Cookie) *http.Request {
	t.Helper()
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	if err := form.WriteField("objectType", "dependency"); err != nil {
		t.Fatal(err)
	}
	if err := form.WriteField("objectId", id); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("file", "接口说明.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("虚构的接口说明")); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/projects/shop/attachments", body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("X-Guanka-Upload", "1")
	req.AddCookie(cookie)
	req.RemoteAddr = "192.0.2.91:9"
	return req
}

func phaseVersion(t *testing.T, raw []byte, phase string) int {
	t.Helper()
	return readPhase(t, raw, phase).RowVersion
}

func phaseStatusOf(t *testing.T, raw []byte, phase string) string {
	t.Helper()
	return readPhase(t, raw, phase).Status
}

func readPhase(t *testing.T, raw []byte, phase string) struct {
	Status     string
	RowVersion int
} {
	t.Helper()
	var body struct {
		Phases []struct {
			Phase      string `json:"phase"`
			Status     string `json:"status"`
			RowVersion int    `json:"rowVersion"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	for _, item := range body.Phases {
		if item.Phase == phase {
			return struct {
				Status     string
				RowVersion int
			}{item.Status, item.RowVersion}
		}
	}
	t.Fatalf("missing phase %s in %s", phase, raw)
	return struct {
		Status     string
		RowVersion int
	}{}
}
