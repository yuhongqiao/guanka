package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/domain"
	"guanka/internal/store/storetest"
)

func TestBugHTTP(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	cookie := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.81")
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("project %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/bugs", `{"title":"打不开","steps":"见 <script>alert(1)</script>","severity":2,"priority":1,"kind":"code"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("report %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Code      string `json:"code"`
		Steps     string `json:"steps"`
		StepsHTML string `json:"stepsHtml"`
		Version   int    `json:"rowVersion"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Code != "BUG-1" {
		t.Fatalf("created %s", rec.Body.String())
	}
	if strings.Contains(strings.ToLower(created.StepsHTML), "<script") || !strings.Contains(created.Steps, "<script>") {
		t.Fatalf("html %s", created.StepsHTML)
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/bugs?search=打不开", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "BUG-1") {
		t.Fatalf("list %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"steps"`) {
		t.Fatal("normal list should not include the body")
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/bugs?ledger=true&search=ALERT", "", cookie))
	var ledger app.Page[app.Bug]
	if err := json.Unmarshal(rec.Body.Bytes(), &ledger); err != nil || rec.Code != http.StatusOK || ledger.Total != 1 || len(ledger.Items) != 1 || ledger.Items[0].Steps != created.Steps || ledger.Items[0].StepsHTML != "" {
		t.Fatalf("ledger %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/bugs-export", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "BUG-1") {
		t.Fatalf("export %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/bugs/BUG-1", `{"title":"改了","steps":"","severity":2,"priority":1,"kind":"code","rowVersion":9}`, cookie))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "CONFLICT") {
		t.Fatalf("conflict %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/bugs/BUG-1/resolve", `{"resolution":"fixed","rowVersion":1}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve %d %s", rec.Code, rec.Body.String())
	}
}

func TestBugTrashHTTP(t *testing.T) {
	handler, cookie := shopHandler(t, "192.0.2.82")
	const base = "/api/projects/shop/bugs"
	const path = base + "/BUG-1"
	if rec := serve(handler, apiJSON(http.MethodPost, base, `{"title":"重复提交"}`, cookie)); rec.Code != http.StatusOK {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	for _, tc := range []struct {
		method, url, body string
		status            int
	}{
		{"DELETE", path, "{}", 422},
		{"DELETE", path + "?rowVersion=2", "{}", 409},
		{"POST", path + "/restore", `{"rowVersion":1}`, 409},
		{"DELETE", path + "?rowVersion=1", "{}", 204},
		{"GET", path, "", 404},
		{"POST", path + "/restore", `{"rowVersion":0}`, 422},
		{"POST", path + "/restore", `{"rowVersion":1}`, 409},
		{"POST", path + "/restore", `{"rowVersion":2}`, 204},
		{"GET", path, "", 200},
	} {
		if tc.status == http.StatusNoContent {
			if anon := serve(handler, apiJSON(tc.method, tc.url, tc.body, nil)); anon.Code != http.StatusUnauthorized {
				t.Fatalf("anonymous %s %s: %d", tc.method, tc.url, anon.Code)
			}
		}
		rec := serve(handler, apiJSON(tc.method, tc.url, tc.body, cookie))
		if rec.Code != tc.status {
			t.Fatalf("%s %s: %d %s", tc.method, tc.url, rec.Code, rec.Body.String())
		}
	}
}

func TestOpenSevereBugsIsConflict(t *testing.T) {
	err := fail(t.Context(), &domain.Violation{Code: domain.CodeOpenSevereBugs, Message: "BUG-1, BUG-2"})
	body, ok := err.(*ErrorBody)
	if !ok || body.status != http.StatusConflict || body.Err.Code != "OPEN_SEVERE_BUGS" || !strings.Contains(body.Err.Message, "BUG-1") {
		t.Fatalf("%#v", err)
	}
}
