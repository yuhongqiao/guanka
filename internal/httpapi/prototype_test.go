package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"guanka/internal/app"
	"guanka/internal/store/storetest"
)

func TestPrototypeCSPAllowsThePrototypeOrigin(t *testing.T) {
	policy := prototypeCSP("https://guanka.example", "https://preview.example")
	for _, part := range []string{
		"script-src 'unsafe-inline' 'unsafe-eval' https://preview.example",
		"style-src 'unsafe-inline' https://preview.example",
		"img-src 'self' https://preview.example data: blob:",
		"font-src 'self' https://preview.example data:",
		"connect-src 'none'",
		"form-action 'none'",
		"frame-ancestors https://guanka.example",
		"sandbox allow-scripts",
	} {
		if !strings.Contains(policy, part) {
			t.Fatalf("missing %q in %s", part, policy)
		}
	}
	if strings.Contains(policy, "allow-same-origin") {
		t.Fatalf("sandbox gained same origin: %s", policy)
	}
}

func TestPrototypeCSPRejectsABrokenOrigin(t *testing.T) {
	for _, raw := range []string{
		"https://preview.example;script-src *",
		"https://preview.example'evil",
		"https://preview .example",
		"not a url",
		"",
	} {
		policy := prototypeCSP("https://guanka.example", raw)
		if !strings.Contains(policy, "script-src 'unsafe-inline' 'unsafe-eval' 'none'") || !strings.Contains(policy, "style-src 'unsafe-inline' 'none'") {
			t.Fatalf("%q did not fall back: %s", raw, policy)
		}
		if strings.Contains(policy, "preview.example") && !strings.Contains(raw, " ") && raw != "" {
			// A broken origin must not be copied into the policy.
			if strings.Contains(policy, "https://preview") {
				t.Fatalf("%q leaked into %s", raw, policy)
			}
		}
	}
	if frame := prototypeCSP("http://guanka.example;x", "https://preview.example"); !strings.Contains(frame, "frame-ancestors 'none'") {
		t.Fatalf("frame ancestor: %s", frame)
	}
}

func TestPreviewUsesThePublicURLBehindAnotherListenAddress(t *testing.T) {
	svc := app.New(storetest.Pool(t))
	const secret = "preview-secret"
	const preview = "https://preview.guanka.example.com"
	svc.SetPrototype(preview, secret)
	link := svc.PreviewURL("prototype", "shop", "index.html")
	if !strings.HasPrefix(link, preview+"/p/") {
		t.Fatalf("link = %s", link)
	}
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	// The handler does not look at Host. A proxy that forwards the public name
	// still gets the file check, and the policy names the public origin.
	handler := PrototypeHandler(svc, "https://guanka.example", preview, secret)
	req := httptest.NewRequest(http.MethodGet, parsed.RequestURI(), nil)
	req.Host = "preview.guanka.example.com"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "原型里没有这个文件") {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	policy := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(policy, "script-src 'unsafe-inline' 'unsafe-eval' https://preview.guanka.example.com") || !strings.Contains(policy, "style-src 'unsafe-inline' https://preview.guanka.example.com") {
		t.Fatalf("csp %s", policy)
	}
}

func TestPreviewRejectsABadTokenWithANote(t *testing.T) {
	svc := app.New(storetest.Pool(t))
	handler := PrototypeHandler(svc, "https://guanka.example", "https://preview.example", "secret")
	req := httptest.NewRequest(http.MethodGet, "/p/not-a-token/index.html", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "预览已过期。回到关卡重新打开原型。") || !strings.Contains(rec.Body.String(), "This preview has expired. Go back to Guanka and open the prototype again.") {
		t.Fatalf("expired %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "<script") {
		t.Fatal(rec.Body.String())
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal(rec.Header().Get("Access-Control-Allow-Origin"))
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "connect-src 'none'") {
		t.Fatal(rec.Header().Get("Content-Security-Policy"))
	}
}

func TestExpiredPreviewUsesTheSystemName(t *testing.T) {
	svc := app.New(storetest.Pool(t))
	ctx := t.Context()
	if _, err := svc.BootstrapAdmin(ctx, "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	logged, err := svc.Login(ctx, "ada@example.com", "correct-horse-1", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	who := app.Human(logged.User.ID, app.SourceWeb)
	handler := PrototypeHandler(svc, "https://guanka.example", "https://preview.example", "secret")
	ask := func() string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/p/not-a-token/index.html", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status %d %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	unset := ask()
	if !strings.Contains(unset, "预览已过期。回到关卡重新打开原型。") || !strings.Contains(unset, "This preview has expired. Go back to Guanka and open the prototype again.") {
		t.Fatalf("unset %s", unset)
	}
	if err := svc.SaveGeneral(ctx, who, app.GeneralInput{SystemName: "南&<栈", CompanyName: "南栈"}); err != nil {
		t.Fatal(err)
	}
	named := ask()
	if !strings.Contains(named, "预览已过期。回到南&amp;&lt;栈重新打开原型。") || !strings.Contains(named, "This preview has expired. Go back to 南&amp;&lt;栈 and open the prototype again.") {
		t.Fatalf("named %s", named)
	}
	if strings.Contains(named, "南&<栈") || strings.Contains(named, "<script") {
		t.Fatalf("name was not escaped: %s", named)
	}
	if err := svc.SaveGeneral(ctx, who, app.GeneralInput{SystemName: "  ", CompanyName: "南栈"}); err != nil {
		t.Fatal(err)
	}
	blank := ask()
	if !strings.Contains(blank, "预览已过期。回到关卡重新打开原型。") || !strings.Contains(blank, "Go back to Guanka") {
		t.Fatalf("blank %s", blank)
	}
}
