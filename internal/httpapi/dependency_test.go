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

	"guanka/internal/app"
	"guanka/internal/config"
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

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/dependencies", `{"name":"收款接口","party":"北境银行","contact":"钱程","kind":"payment","needed":"测试商户号和报文样例","requirements":["REQ-001"]}`, cookie))
	if rec.Code != http.StatusOK {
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
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/board", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"收款接口"`) {
		t.Fatalf("board %d %s", rec.Code, rec.Body.String())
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
