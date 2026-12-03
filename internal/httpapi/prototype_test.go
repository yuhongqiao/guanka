package httpapi

import (
	"net/http"
	"net/http/httptest"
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
