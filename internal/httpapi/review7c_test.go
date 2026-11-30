package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestCompleteTaskRejectsMissingEvidence(t *testing.T) {
	handler, cookie := shopHandler(t, "192.0.2.91")
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("version %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货","version":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("requirement %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/tasks", `{"phase":"requirement","name":"写标准"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("task %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &created)
	me := meID(t, handler, cookie)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/tasks/"+created.ID+"/assign", `{"userId":"`+me+`"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("assign %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/tasks/"+created.ID+"/complete", `{}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" {
		t.Fatalf("missing evidence %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/tasks/"+created.ID+"/complete", `{"evidence":" "}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "EVIDENCE_REQUIRED" {
		t.Fatalf("blank evidence %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/tasks/"+created.ID+"/complete", `{"evidence":"go test ./... 通过；提交 abc1234"}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"pending_review"`) {
		t.Fatalf("complete %d %s", rec.Code, rec.Body.String())
	}
}

func TestPatchRequirementClearsOwnerAndRestoresDocPath(t *testing.T) {
	handler, cookie := shopHandler(t, "192.0.2.92")
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("version %d %s", rec.Code, rec.Body.String())
	}
	owner := meID(t, handler, cookie)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货","version":"v1.0","docPath":"docs/custom.md","ownerId":"`+owner+`"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/requirements/REQ-001", `{"name":"换货"}`, cookie))
	got := requirementPatch(t, rec)
	if got.Name != "换货" || got.DocPath != "docs/custom.md" || got.OwnerID == nil || *got.OwnerID != owner {
		t.Fatalf("omit leaves owner and path: %+v", got)
	}

	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/requirements/REQ-001", `{"ownerId":""}`, cookie))
	got = requirementPatch(t, rec)
	if got.OwnerID != nil || got.DocPath != "docs/custom.md" || got.Name != "换货" {
		t.Fatalf("clear owner: %+v", got)
	}

	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/requirements/REQ-001", `{"docPath":""}`, cookie))
	got = requirementPatch(t, rec)
	if got.DocPath != "docs/1_需求/REQ-001-换货.md" || got.OwnerID != nil {
		t.Fatalf("restore path: %+v", got)
	}

	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/requirements/REQ-001", `{"ownerId":"`+owner+`","docPath":"docs/other.md"}`, cookie))
	got = requirementPatch(t, rec)
	if got.DocPath != "docs/other.md" || got.OwnerID == nil || *got.OwnerID != owner {
		t.Fatalf("set again: %+v", got)
	}
}

func TestRequirementBodyHTMLIsSanitized(t *testing.T) {
	handler, cookie := shopHandler(t, "192.0.2.93")
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("version %d %s", rec.Code, rec.Body.String())
	}
	body := `{"name":"退货","body":"# 标题\n\n见 <script>alert(1)</script>\n\n<p onclick=\"alert(1)\">正文</p>","acceptance":"能退\n库存回滚"}`
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements", body, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements/REQ-001", "", cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("get %d %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Body       string `json:"body"`
		BodyHTML   string `json:"bodyHtml"`
		Acceptance string `json:"acceptance"`
	}
	mustJSON(t, rec.Body.Bytes(), &got)
	if !strings.Contains(got.Body, "<script>") || !strings.Contains(got.Body, "onclick") {
		t.Fatalf("source was rewritten: %s", got.Body)
	}
	html := strings.ToLower(got.BodyHTML)
	if strings.Contains(html, "<script") || strings.Contains(html, "onclick") || strings.Contains(got.BodyHTML, "alert(1)") {
		t.Fatalf("html kept a script or an event attribute: %s", got.BodyHTML)
	}
	if !strings.Contains(got.BodyHTML, "标题") || !strings.Contains(got.BodyHTML, "正文") {
		t.Fatalf("html dropped the text: %s", got.BodyHTML)
	}
	if got.Acceptance != "能退\n库存回滚" {
		t.Fatalf("acceptance %q", got.Acceptance)
	}
}

func TestProjectListHasOwnerAndCurrentPhase(t *testing.T) {
	handler, cookie := shopHandler(t, "192.0.2.94")
	var me struct {
		Name string `json:"name"`
	}
	mustJSON(t, serve(handler, apiJSON(http.MethodGet, "/api/auth/me", "", cookie)).Body.Bytes(), &me)

	listed := projectList(t, handler, cookie)
	if listed.OwnerName != me.Name || listed.CurrentPhase != "" {
		t.Fatalf("before a version: %+v", listed)
	}

	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("version %d %s", rec.Code, rec.Body.String())
	}
	if got, board := projectList(t, handler, cookie), boardPhase(t, handler, cookie); got.CurrentPhase != "requirement" || board != "requirement" {
		t.Fatalf("empty version list %q board %q", got.CurrentPhase, board)
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货","version":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("requirement %d %s", rec.Code, rec.Body.String())
	}
	var req struct {
		Phases []struct {
			Phase      string `json:"phase"`
			RowVersion int    `json:"rowVersion"`
		} `json:"phases"`
	}
	mustJSON(t, rec.Body.Bytes(), &req)
	version := 0
	for _, phase := range req.Phases {
		if phase.Phase == "requirement" {
			version = phase.RowVersion
		}
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/requirement/skip", `{"rowVersion":`+strconv.Itoa(version)+`,"reason":"不做"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("skip %d %s", rec.Code, rec.Body.String())
	}
	if got, board := projectList(t, handler, cookie), boardPhase(t, handler, cookie); got.CurrentPhase != "prototype" || board != "prototype" || got.OwnerName != me.Name {
		t.Fatalf("after skip list %+v board %q", got, board)
	}
}

func shopHandler(t *testing.T, ip string) (http.Handler, *http.Cookie) {
	t.Helper()
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	cookie := loginCookie(t, handler, "ada@example.com", "correct-horse-1", ip)
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("project %d %s", rec.Code, rec.Body.String())
	}
	return handler, cookie
}

func meID(t *testing.T, handler http.Handler, cookie *http.Cookie) string {
	t.Helper()
	rec := serve(handler, apiJSON(http.MethodGet, "/api/auth/me", "", cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("me %d %s", rec.Code, rec.Body.String())
	}
	var me struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &me)
	return me.ID
}

type patchedRequirement struct {
	Name    string  `json:"name"`
	DocPath string  `json:"docPath"`
	OwnerID *string `json:"ownerId"`
}

func requirementPatch(t *testing.T, rec *httptest.ResponseRecorder) patchedRequirement {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("patch %d %s", rec.Code, rec.Body.String())
	}
	var got patchedRequirement
	mustJSON(t, rec.Body.Bytes(), &got)
	return got
}

type listedProject struct {
	Code         string `json:"code"`
	OwnerName    string `json:"ownerName"`
	CurrentPhase string `json:"currentPhase"`
}

func projectList(t *testing.T, handler http.Handler, cookie *http.Cookie) listedProject {
	t.Helper()
	rec := serve(handler, apiJSON(http.MethodGet, "/api/projects", "", cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("list %d %s", rec.Code, rec.Body.String())
	}
	var page struct {
		Items []listedProject `json:"items"`
	}
	mustJSON(t, rec.Body.Bytes(), &page)
	for _, item := range page.Items {
		if item.Code == "shop" {
			return item
		}
	}
	t.Fatalf("shop missing: %s", rec.Body.String())
	return listedProject{}
}

func boardPhase(t *testing.T, handler http.Handler, cookie *http.Cookie) string {
	t.Helper()
	rec := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/board", "", cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("board %d %s", rec.Code, rec.Body.String())
	}
	var board struct {
		CurrentPhase string `json:"currentPhase"`
	}
	mustJSON(t, rec.Body.Bytes(), &board)
	return board.CurrentPhase
}
