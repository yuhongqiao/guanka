package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/domain"
	"guanka/internal/store/storetest"
)

func TestMasterDocFlow(t *testing.T) {
	handler, svc, admin, _ := masterAdmin(t, 1<<20)
	me := decodeID(t, callOK(t, handler, admin, http.MethodGet, "/api/auth/me", ""))
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银","summary":"虚构门店"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"收银上线"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"结账","version":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货","version":"v1.0"}`)

	guest := account(t, handler, admin, "guest@example.com", "访客", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"guest@example.com","role":"guest"}`)
	expectCode(t, handler, guest, http.MethodPost, "/api/projects/shop/master-docs/design", `{"note":"客人改方案","body":"# 不行"}`, http.StatusForbidden, "FORBIDDEN")
	business := account(t, handler, admin, "biz@example.com", "业务", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"biz@example.com","role":"business"}`)
	expectCode(t, handler, business, http.MethodPost, "/api/projects/shop/master-docs/design", `{"note":"业务改方案","body":"# 不行"}`, http.StatusForbidden, "FORBIDDEN")
	developer := account(t, handler, admin, "dev@example.com", "开发", "user")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"dev@example.com","role":"developer"}`)

	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/master-docs/design", `{"note":"","body":"# 空"}`, http.StatusConflict, "NOTE_REQUIRED")
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/master-docs/nope", `{"note":"未知","body":"# x"}`, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	expectCode(t, handler, admin, http.MethodGet, "/api/projects/shop/master-docs/compare", "", http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	expectCode(t, handler, nil, http.MethodGet, "/api/projects/shop/master-docs", "", http.StatusUnauthorized, "UNAUTHENTICATED")

	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/master-docs/requirements", `{"note":"第一版需求","body":"# 需求\n结账要打小票\n","requirements":["REQ-001"]}`)
	posted := serve(handler, masterUpload(t, "/api/projects/shop/master-docs/prototype/file", "第一版原型", "REQ-001", "proto.zip", "application/zip", zipOf(t, "index.html", []byte("<!doctype html><p>门店原型</p>")), admin))
	if posted.Code != http.StatusOK {
		t.Fatalf("prototype %d %s", posted.Code, posted.Body.String())
	}
	callOK(t, handler, developer, http.MethodPost, "/api/projects/shop/master-docs/design", `{"note":"第一版方案","body":"# 方案\n先做收银\n","requirements":["REQ-001","REQ-002"]}`)
	posted = serve(handler, masterUpload(t, "/api/projects/shop/master-docs/test_plan/file", "第一版测试方案", "", "plan.pdf", "application/pdf", []byte("%PDF-1.1\n% fictional\n"), admin))
	if posted.Code != http.StatusOK || !strings.Contains(posted.Body.String(), `"version":1`) {
		t.Fatalf("test plan %d %s", posted.Code, posted.Body.String())
	}
	expectCode(t, handler, developer, http.MethodPost, "/api/projects/shop/baselines", `{"name":"开发不能打"}`, http.StatusForbidden, "FORBIDDEN")

	readyDesign(t, handler, admin, me, "REQ-001")
	readyDesign(t, handler, admin, me, "REQ-002")
	callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/phases/design", fmt.Sprintf(`{"passRule":"all","criteria":["方案说得清"],"approverIds":[%q]}`, me))
	passReview(t, handler, admin, "design", "REQ-001", "REQ-002")

	page := masterPage(t, handler, admin, "")
	if page.Viewing != "current" || !hasAction(page.AllowedActions, "submit") || !hasAction(page.AllowedActions, "baseline") {
		t.Fatalf("page actions %+v", page)
	}
	signed := baselineNamed(t, page.Baselines, "v1.0 方案签字")
	if signed.Trigger != "design_passed" || signed.Version != "v1.0" || docVersion(signed.Docs, "requirements") != 1 || docVersion(signed.Docs, "prototype") != 1 || docVersion(signed.Docs, "design") != 1 || docVersion(signed.Docs, "test_plan") != 1 {
		t.Fatalf("signed baseline %+v", signed)
	}
	if kindOf(page, "design").Current == nil || kindOf(page, "design").Current.Version != 1 || !strings.Contains(kindOf(page, "design").Current.HTML, "先做收银") || strings.Contains(kindOf(page, "design").Current.HTML, "<script") {
		t.Fatalf("design preview %+v", kindOf(page, "design").Current)
	}

	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop/requirements/REQ-003", `{"related":"REQ-001","relation":"change"}`, http.StatusNotFound, "NOT_FOUND")
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"改小票","version":"v1.0"}`)
	expectCode(t, handler, admin, http.MethodPatch, "/api/projects/shop/requirements/REQ-003", `{"related":"REQ-001","relation":"change"}`, http.StatusConflict, "STATUS_NOT_ALLOWED")
	callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop/requirements/REQ-003", `{"related":"REQ-001","relation":"change","affectedDocs":["design"]}`)
	readyDesign(t, handler, admin, me, "REQ-003")
	reviewID := passReviewOpen(t, handler, admin, "design", "REQ-003")
	hint := reviewHint(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/reviews/"+reviewID, ""))
	if hint.Kind != "design" || hint.State != "missing" || hint.From != 1 || hint.To != 0 {
		t.Fatalf("missing hint %+v", hint)
	}

	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/master-docs/design", `{"note":"按变更改了方案","body":"# 方案\n先做收银\n再做退货\n","requirements":["REQ-003"]}`)
	hint = reviewHint(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/reviews/"+reviewID, ""))
	if hint.State != "updated" || hint.From != 1 || hint.To != 2 {
		t.Fatalf("updated hint %+v", hint)
	}
	var compared app.MasterCompare
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/master-docs/compare?kind=design&leftVersion=1&rightVersion=2", ""), &compared)
	if !diffHas(compared.Docs, "design", "add", "再做退货") {
		t.Fatalf("version diff %+v", compared.Docs)
	}
	votePass(t, handler, admin, reviewID)
	var concluded struct {
		ApprovedDocs []app.MasterRef `json:"approvedDocs"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/reviews/"+reviewID, ""), &concluded)
	if docVersion(concluded.ApprovedDocs, "design") != 2 || docVersion(concluded.ApprovedDocs, "requirements") != 1 || docVersion(concluded.ApprovedDocs, "prototype") != 1 || docVersion(concluded.ApprovedDocs, "test_plan") != 1 {
		t.Fatalf("approved %+v", concluded.ApprovedDocs)
	}

	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/baselines", `{"name":" "}`, http.StatusConflict, "STATUS_NOT_ALLOWED")
	var manual app.BaselineView
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/baselines", `{"name":"v1.1"}`), &manual)
	if manual.Name != "v1.1" || manual.Trigger != "manual" || docVersion(manual.Docs, "design") != 2 {
		t.Fatalf("manual %+v", manual)
	}
	expectCode(t, handler, admin, http.MethodPost, "/api/projects/shop/baselines", `{"name":"v1.1"}`, http.StatusConflict, "ALREADY_EXISTS")

	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/master-docs/compare?left="+signed.ID+"&right="+manual.ID, ""), &compared)
	if !diffHas(compared.Docs, "design", "add", "再做退货") || !reqChange(compared.Requirements, "REQ-003", "added") {
		t.Fatalf("baseline compare %+v docs %+v", compared.Requirements, compared.Docs)
	}
	byName := url.Values{}
	byName.Set("left", signed.Name)
	byName.Set("right", manual.Name)
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/master-docs/compare?"+byName.Encode(), ""), &compared)
	if compared.LeftLabel != signed.Name || compared.RightLabel != manual.Name || !diffHas(compared.Docs, "design", "add", "再做退货") || !reqChange(compared.Requirements, "REQ-003", "added") {
		t.Fatalf("compare by name %+v docs %+v", compared, compared.Docs)
	}
	byName.Set("right", "current")
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/master-docs/compare?"+byName.Encode(), ""), &compared)
	if compared.LeftLabel != signed.Name || compared.RightLabel != "current" || !diffHas(compared.Docs, "design", "add", "再做退货") {
		t.Fatalf("compare name and current %+v", compared)
	}
	expectCode(t, handler, admin, http.MethodGet, "/api/projects/shop/master-docs/compare?left="+url.QueryEscape("没有这条基线")+"&right=current", "", http.StatusNotFound, "NOT_FOUND")
	expectCode(t, handler, admin, http.MethodGet, "/api/projects/shop/master-docs/compare?left="+signed.ID, "", http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	var delivery struct {
		Baseline *struct {
			Name string          `json:"name"`
			Docs []app.MasterRef `json:"docs"`
		} `json:"baseline"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery", ""), &delivery)
	if delivery.Baseline == nil || delivery.Baseline.Name != "v1.1" || docVersion(delivery.Baseline.Docs, "design") != 2 {
		t.Fatalf("delivery baseline %+v", delivery.Baseline)
	}
	html := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=html", "", admin))
	if !strings.Contains(html.Body.String(), "v1.1") {
		t.Fatalf("delivery html %s", html.Body.String())
	}

	created := struct {
		Token string `json:"token"`
	}{}
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/agents", `{"name":"店员","kind":"other","role":"developer"}`), &created)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(t.Context(), &sdkmcp.StreamableClientTransport{
		Endpoint:   server.URL + "/mcp",
		HTTPClient: &http.Client{Transport: masterBearer{base: http.DefaultTransport, token: created.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	denied, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{Name: "create_baseline", Arguments: map[string]any{"name": "未授权"}})
	if err != nil || !denied.IsError || !strings.Contains(masterToolText(denied), "FORBIDDEN") {
		t.Fatalf("baseline without grant: %v %+v", err, denied)
	}
	third := masterTool[app.MasterDocView](t, session, "submit_master_doc", map[string]any{
		"kind": "design", "note": "AI 补充退货说明", "body": "# 方案\n先做收银\n再做退货\nAI 补了一句\n", "requirements": []string{"REQ-003"},
	})
	if third.Version != 3 || third.HTML != "" || !strings.Contains(third.Body, "AI 补了一句") {
		t.Fatalf("mcp submit %+v", third)
	}
	current := masterTool[app.MasterDocView](t, session, "get_master_doc", map[string]any{"kind": "design"})
	if current.Version != 3 || current.HTML != "" || !strings.Contains(current.Body, "AI 补了一句") {
		t.Fatalf("get current %+v", current)
	}
	listedBaselines := masterTool[[]app.BaselineView](t, session, "list_baselines", nil)
	if baselineNamed(t, listedBaselines, "v1.1").Name != "v1.1" {
		t.Fatal("list_baselines missed v1.1")
	}
	refused, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name: "submit_master_doc", Arguments: map[string]any{"kind": "design", "note": "", "body": "# 没说明"},
	})
	if err != nil || !refused.IsError || !strings.Contains(masterToolText(refused), "NOTE_REQUIRED") {
		t.Fatalf("mcp note: %v %s", err, masterToolText(refused))
	}
	actor, project, err := svc.AuthenticateAgent(t.Context(), created.Token)
	if err != nil || project != "shop" {
		t.Fatal(err)
	}
	_, err = svc.CreateBaseline(t.Context(), actor, project, "AI 基线", "")
	var violation *domain.Violation
	if !errors.As(err, &violation) || violation.Code != domain.CodeForbidden {
		t.Fatalf("agent baseline %v", err)
	}
	feed := string(callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/activity?limit=200", ""))
	if !strings.Contains(feed, "master_doc.submitted") || !strings.Contains(feed, "baseline.created") {
		t.Fatalf("activity %s", feed)
	}
}

func TestMasterDocSafety(t *testing.T) {
	handler, svc, admin, dir := masterAdmin(t, 1<<20)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店收银"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"首版"}`)

	scripted := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/master-docs/requirements", `{"note":"含脚本","body":"你好\n\n<script>alert(1)</script>\n"}`, admin))
	var previewed app.MasterDocView
	mustJSON(t, scripted.Body.Bytes(), &previewed)
	if scripted.Code != http.StatusOK || strings.Contains(previewed.HTML, "<script") || !strings.Contains(previewed.HTML, "你好") || !strings.Contains(previewed.Body, "<script>alert(1)</script>") {
		t.Fatalf("markdown %d html %q", scripted.Code, previewed.HTML)
	}
	md := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/master-docs/requirements/versions/1/file", "", admin))
	if md.Code != http.StatusOK || !strings.Contains(md.Header().Get("Content-Type"), "text/markdown") || md.Header().Get("Content-Type") == "text/html" || !strings.Contains(md.Header().Get("Content-Disposition"), "attachment") || !strings.Contains(md.Header().Get("Content-Security-Policy"), "sandbox") || md.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("markdown download %d %v", md.Code, md.Header())
	}

	pageHTML := []byte("<!doctype html><html><body>门店原型<script>alert(1)</script></body></html>")
	bad := []struct {
		name string
		body []byte
	}{
		{"no index", zipOf(t, "readme.txt", []byte("x"))},
		{"parent", zipOf(t, "../index.html", pageHTML)},
		{"absolute", zipOf(t, "/index.html", pageHTML)},
		{"link", zipWithLink(t, pageHTML)},
		{"too many", zipMany(t, 501)},
		{"bomb", zipOf(t, "index.html", bytes.Repeat([]byte{'a'}, 6<<20))},
		{"two folders", zipFiles(t, []zipPart{{"site/index.html", pageHTML}, {"other/readme.txt", []byte("x")}})},
		{"nested index", zipFiles(t, []zipPart{{"site/www/index.html", pageHTML}})},
	}
	for _, tc := range bad {
		got := serve(handler, masterUpload(t, "/api/projects/shop/master-docs/prototype/file", tc.name, "", "proto.zip", "application/zip", tc.body, admin))
		if got.Code != http.StatusConflict || decodeError(t, got).Code != "ZIP_REJECTED" {
			t.Fatalf("%s %d %s", tc.name, got.Code, got.Body.String())
		}
	}
	if leftovers := dataFiles(t, dir); len(leftovers) != 0 {
		t.Fatalf("rejected zip left %v", leftovers)
	}
	goodZip := zipOf(t, "index.html", pageHTML)
	good := serve(handler, masterUpload(t, "/api/projects/shop/master-docs/prototype/file", "可用原型", "", "proto.zip", "application/zip", goodZip, admin))
	if good.Code != http.StatusOK || strings.Contains(good.Body.String(), "<script") || strings.Contains(good.Body.String(), "门店原型") {
		t.Fatalf("zip json %d %s", good.Code, good.Body.String())
	}
	raw := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/master-docs/prototype/versions/1/file", "", admin))
	if raw.Code != http.StatusOK || raw.Header().Get("Content-Type") != "application/octet-stream" || !strings.Contains(raw.Header().Get("Content-Disposition"), "attachment") || !strings.Contains(raw.Header().Get("Content-Security-Policy"), "sandbox") || !strings.Contains(raw.Body.String(), "门店原型") {
		t.Fatalf("zip download %d %v %s", raw.Code, raw.Header(), raw.Body.String())
	}
	single := serve(handler, masterUpload(t, "/api/projects/shop/master-docs/prototype/file", "单页", "", "index.html", "text/html", pageHTML, admin))
	if single.Code != http.StatusOK {
		t.Fatalf("html upload %d %s", single.Code, single.Body.String())
	}
	htmlFile := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/master-docs/prototype/versions/2/file", "", admin))
	if htmlFile.Header().Get("Content-Type") != "application/octet-stream" || strings.Contains(htmlFile.Header().Get("Content-Type"), "text/html") || !strings.Contains(htmlFile.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("html download %v", htmlFile.Header())
	}
	shot := serve(handler, masterUpload(t, "/api/projects/shop/master-docs/prototype/file", "截图", "", "shot.png", "image/png", []byte{0x89, 'P', 'N', 'G'}, admin))
	if shot.Code != http.StatusOK {
		t.Fatalf("png %d %s", shot.Code, shot.Body.String())
	}
	image := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/master-docs/prototype/versions/3/file", "", admin))
	if image.Header().Get("Content-Type") != "image/png" || image.Header().Get("Content-Disposition") != "" || image.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(image.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("image headers %v", image.Header())
	}
	pdf := serve(handler, masterUpload(t, "/api/projects/shop/master-docs/test_plan/file", "测试方案", "", "plan.pdf", "application/pdf", []byte("%PDF-1.1\n"), admin))
	if pdf.Code != http.StatusOK {
		t.Fatalf("pdf %d %s", pdf.Code, pdf.Body.String())
	}
	pdfFile := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/master-docs/test_plan/versions/1/file", "", admin))
	if pdfFile.Header().Get("Content-Type") != "application/pdf" || !strings.Contains(pdfFile.Header().Get("Content-Disposition"), "inline") || strings.Contains(pdfFile.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("pdf headers %v", pdfFile.Header())
	}
	kept := dataFiles(t, dir)
	if len(kept) == 0 {
		t.Fatal("stored files missing")
	}
	rejected := []struct {
		name string
		req  *http.Request
	}{
		{"zip check", masterUpload(t, "/api/projects/shop/master-docs/prototype/file", "又缺首页", "", "proto.zip", "application/zip", zipOf(t, "readme.txt", []byte("x")), admin)},
		{"extract", masterUpload(t, "/api/projects/shop/master-docs/prototype/file", "名字太长", "", "proto.zip", "application/zip", zipFiles(t, []zipPart{{"原型/index.html", pageHTML}, {"原型/" + strings.Repeat("a", 300) + ".txt", []byte("x")}}), admin)},
		{"save", masterUpload(t, "/api/projects/shop/master-docs/test_plan/file", "说明\x00坏了", "", "other.pdf", "application/pdf", []byte("%PDF-1.1\nrejected\n"), admin)},
		{"same bytes", masterUpload(t, "/api/projects/shop/master-docs/prototype/file", "说明\x00再传", "", "proto.zip", "application/zip", goodZip, admin)},
	}
	for _, tc := range rejected {
		got := serve(handler, tc.req)
		if got.Code == http.StatusOK {
			t.Fatalf("%s was stored: %s", tc.name, got.Body.String())
		}
		if gotFiles := dataFiles(t, dir); !sameStrings(kept, gotFiles) {
			t.Fatalf("%s left %v, had %v", tc.name, gotFiles, kept)
		}
	}
	again := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/master-docs/prototype/versions/1/file", "", admin))
	if again.Code != http.StatusOK || !strings.Contains(again.Body.String(), "门店原型") {
		t.Fatalf("stored zip removed %d %s", again.Code, again.Body.String())
	}

	var preview struct {
		PreviewURL string `json:"previewUrl"`
	}
	live := masterPage(t, handler, admin, "")
	if kindOf(live, "prototype").Current == nil || kindOf(live, "prototype").Current.PreviewURL != "" || live.PrototypePreview {
		t.Fatalf("preview without sandbox %+v", kindOf(live, "prototype").Current)
	}
	secret := strings.Repeat("p", 32)
	proto := httptest.NewServer(PrototypeHandler(svc, "http://localhost:3000", "", secret))
	t.Cleanup(proto.Close)
	svc.SetPrototype(proto.URL, secret)
	live = masterPage(t, handler, admin, "")
	preview.PreviewURL = prototypePreview(live)
	if !live.PrototypePreview || !strings.HasPrefix(preview.PreviewURL, proto.URL+"/p/") {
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
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || res.Header.Get("Set-Cookie") != "" || !strings.Contains(res.Header.Get("Content-Type"), "text/html") || !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox allow-scripts") || !strings.Contains(string(body), "门店原型") {
		t.Fatalf("sandbox %d %s %s", res.StatusCode, res.Header.Get("Content-Type"), body)
	}
	main := serve(handler, apiJSON(http.MethodGet, previewPath(preview.PreviewURL), "", admin))
	if strings.Contains(main.Body.String(), "门店原型") {
		t.Fatal("the main site served the prototype")
	}
	wrapped := serve(handler, masterUpload(t, "/api/projects/shop/master-docs/prototype/file", "文件夹打包", "", "proto.zip", "application/zip", zipFiles(t, []zipPart{
		{"原型/index.html", pageHTML},
		{"原型/css/app.css", []byte("body{color:red}")},
		{"__MACOSX/原型/._index.html", []byte("junk")},
		{".DS_Store", []byte("junk")},
		{"原型/.DS_Store", []byte("junk")},
	}), admin))
	if wrapped.Code != http.StatusOK {
		t.Fatalf("wrapped zip %d %s", wrapped.Code, wrapped.Body.String())
	}
	var wrappedView app.MasterDocView
	mustJSON(t, wrapped.Body.Bytes(), &wrappedView)
	if wrappedView.Version < 2 || !strings.HasSuffix(wrappedView.PreviewURL, "/index.html") {
		t.Fatalf("wrapped preview %+v", wrappedView)
	}
	cssReq, err := http.NewRequest(http.MethodGet, strings.TrimSuffix(wrappedView.PreviewURL, "index.html")+"css/app.css", nil)
	if err != nil {
		t.Fatal(err)
	}
	cssRes, err := http.DefaultClient.Do(cssReq)
	if err != nil {
		t.Fatal(err)
	}
	defer cssRes.Body.Close()
	cssBody, _ := io.ReadAll(cssRes.Body)
	if cssRes.StatusCode != http.StatusOK || !strings.Contains(string(cssBody), "color:red") {
		t.Fatalf("unwrapped css %d %s", cssRes.StatusCode, cssBody)
	}
	junkReq, err := http.NewRequest(http.MethodGet, strings.TrimSuffix(wrappedView.PreviewURL, "index.html")+"__MACOSX/原型/._index.html", nil)
	if err != nil {
		t.Fatal(err)
	}
	junkRes, err := http.DefaultClient.Do(junkReq)
	if err != nil {
		t.Fatal(err)
	}
	defer junkRes.Body.Close()
	if junkRes.StatusCode != http.StatusNotFound {
		t.Fatalf("macos junk served %d", junkRes.StatusCode)
	}
}

func masterAdmin(t *testing.T, max int64) (http.Handler, *app.Service, *http.Cookie, string) {
	t.Helper()
	pool := storetest.Pool(t)
	svc := app.New(pool)
	dir := t.TempDir()
	svc.SetFiles(dir, max)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	return handler, svc, loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.81"), dir
}

func readyDesign(t *testing.T, handler http.Handler, admin *http.Cookie, me, code string) {
	t.Helper()
	raw := callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/requirements/"+code, "")
	raw = callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/"+code+"/phases/requirement/skip", fmt.Sprintf(`{"rowVersion":%d,"reason":"这版先看方案"}`, phaseVersion(t, raw, "requirement")))
	raw = callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/"+code+"/phases/prototype/skip", fmt.Sprintf(`{"rowVersion":%d,"reason":"这版不做原型"}`, phaseVersion(t, raw, "prototype")))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/"+code+"/phases/design/start", fmt.Sprintf(`{"rowVersion":%d}`, phaseVersion(t, raw, "design")))
	task := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/"+code+"/tasks", `{"phase":"design","name":"写方案"}`))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/tasks/"+task+"/assign", fmt.Sprintf(`{"userId":%q}`, me))
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/tasks/"+task+"/complete", `{"evidence":"方案已写在主文档"}`)
}

func passReview(t *testing.T, handler http.Handler, admin *http.Cookie, phase string, codes ...string) {
	t.Helper()
	votePass(t, handler, admin, passReviewOpen(t, handler, admin, phase, codes...))
}

func passReviewOpen(t *testing.T, handler http.Handler, admin *http.Cookie, phase string, codes ...string) string {
	t.Helper()
	items := make([]string, 0, len(codes))
	for _, code := range codes {
		items = append(items, fmt.Sprintf(`{"requirement":%q}`, code))
	}
	raw := callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/reviews", fmt.Sprintf(
		`{"version":"v1.0","phase":%q,"selfCheck":"已自查","items":[%s]}`, phase, strings.Join(items, ",")))
	var review struct {
		ID string `json:"id"`
	}
	mustJSON(t, raw, &review)
	return review.ID
}

func votePass(t *testing.T, handler http.Handler, admin *http.Cookie, id string) {
	t.Helper()
	var review struct {
		Criteria []string `json:"criteria"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/reviews/"+id, ""), &review)
	checks := make([]string, 0, len(review.Criteria))
	for _, text := range review.Criteria {
		checks = append(checks, fmt.Sprintf(`{"text":%q,"result":"pass"}`, text))
	}
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/reviews/"+id+"/votes", fmt.Sprintf(
		`{"conclusion":"pass","comment":"方案可以","checks":[%s]}`, strings.Join(checks, ",")))
}

type masterHintBody struct {
	Kind  string `json:"kind"`
	State string `json:"state"`
	From  int    `json:"from"`
	To    int    `json:"to"`
}

func reviewHint(t *testing.T, raw []byte) masterHintBody {
	t.Helper()
	var review struct {
		Items []struct {
			Hint *masterHintBody `json:"masterDocHint"`
		} `json:"items"`
	}
	mustJSON(t, raw, &review)
	if len(review.Items) != 1 || review.Items[0].Hint == nil {
		t.Fatalf("hint %s", raw)
	}
	return *review.Items[0].Hint
}

func masterPage(t *testing.T, handler http.Handler, admin *http.Cookie, query string) app.MasterPage {
	t.Helper()
	path := "/api/projects/shop/master-docs"
	if query != "" {
		path += "?" + query
	}
	var page app.MasterPage
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, path, ""), &page)
	return page
}

func baselineNamed(t *testing.T, rows []app.BaselineView, name string) app.BaselineView {
	t.Helper()
	for _, row := range rows {
		if row.Name == name {
			return row
		}
	}
	t.Fatalf("missing baseline %s in %+v", name, rows)
	return app.BaselineView{}
}

func docVersion(docs []app.MasterRef, kind string) int {
	for _, doc := range docs {
		if doc.Kind == kind {
			return doc.Version
		}
	}
	return -1
}

func prototypePreview(page app.MasterPage) string {
	for _, item := range kindOf(page, "prototype").History {
		if item.PreviewURL != "" {
			return item.PreviewURL
		}
	}
	return ""
}

func kindOf(page app.MasterPage, kind string) app.MasterKindView {
	for _, doc := range page.Docs {
		if doc.Kind == kind {
			return doc
		}
	}
	return app.MasterKindView{}
}

func diffHas(docs []app.MasterCompareDoc, kind, op, text string) bool {
	for _, doc := range docs {
		if doc.Kind != kind {
			continue
		}
		for _, line := range doc.Lines {
			if line.Op == op && strings.Contains(line.Text, text) {
				return true
			}
		}
	}
	return false
}

func reqChange(rows []app.ReqChange, code, kind string) bool {
	for _, row := range rows {
		if row.Code == code && row.Kind == kind {
			return true
		}
	}
	return false
}

func masterUpload(t *testing.T, path, note, reqs, filename, media string, data []byte, cookie *http.Cookie) *http.Request {
	t.Helper()
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	if err := form.WriteField("note", note); err != nil {
		t.Fatal(err)
	}
	if reqs != "" {
		if err := form.WriteField("requirements", reqs); err != nil {
			t.Fatal(err)
		}
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, filename))
	header.Set("Content-Type", "application/octet-stream")
	_ = media
	part, err := form.CreatePart(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("X-Guanka-Upload", "1")
	req.AddCookie(cookie)
	req.RemoteAddr = "192.0.2.91:9"
	return req
}

func zipOf(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	return zipFiles(t, []zipPart{{name, data}})
}

type zipPart struct {
	name string
	data []byte
}

func zipFiles(t *testing.T, parts []zipPart) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, part := range parts {
		file, err := w.Create(part.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(part.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func dataFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == dir {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			rel += "/"
		}
		out = append(out, rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

func sameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func zipWithLink(t *testing.T, index []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	file, err := w.Create("index.html")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(index); err != nil {
		t.Fatal(err)
	}
	header := &zip.FileHeader{Name: "link.html"}
	header.SetMode(os.ModeSymlink | 0o777)
	link, err := w.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := link.Write([]byte("index.html")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipMany(t *testing.T, n int) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for i := 0; i < n; i++ {
		file, err := w.Create(fmt.Sprintf("f%d.txt", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func previewPath(raw string) string {
	if i := strings.Index(raw, "/p/"); i >= 0 {
		return raw[i:]
	}
	return raw
}

type masterBearer struct {
	base  http.RoundTripper
	token string
}

func (b masterBearer) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(clone)
}

func masterTool[T any](t *testing.T, session *sdkmcp.ClientSession, name string, args map[string]any) T {
	t.Helper()
	result, err := session.CallTool(context.Background(), &sdkmcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || result.IsError {
		t.Fatalf("%s: %v %s", name, err, masterToolText(result))
	}
	var out T
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s payload %s: %v", name, raw, err)
	}
	return out
}

func masterToolText(result *sdkmcp.CallToolResult) string {
	if result == nil {
		return ""
	}
	raw, _ := json.Marshal(result)
	return string(raw)
}
