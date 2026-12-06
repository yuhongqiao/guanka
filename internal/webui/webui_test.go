package webui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func serve(t *testing.T, h http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestHandler(t *testing.T) {
	memory := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><title>app</title>")},
		"assets/app.js": {Data: []byte("console.log('app')")},
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>app</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log('app')"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Embedded files and WEB_DIR both end up as an fs.FS passed to Handler.
	for _, h := range []http.Handler{Handler(memory), Handler(Files(dir))} {
		assertStaticRules(t, h)
	}
}

func assertStaticRules(t *testing.T, h http.Handler) {
	t.Helper()
	tests := []struct {
		name, method, path string
		wantStatus         int
		wantBody           string
		wantType           string
		wantCache          string
		wantAllow          string
	}{
		{"root is the web app", http.MethodGet, "/", 200, "<title>app</title>", "text/html", "no-cache", ""},
		{"deep link is the web app", http.MethodGet, "/projects/1/board", 200, "<title>app</title>", "text/html", "no-cache", ""},
		{"repository markdown refreshes as the web app", http.MethodGet, "/projects/beilu/repo-docs/1_需求/REQ-001-会员积分.md", 200, "<title>app</title>", "text/html", "no-cache", ""},
		{"repository prototype refreshes as the web app", http.MethodGet, "/projects/beilu/repo-docs/2_原型/会员首页.html", 200, "<title>app</title>", "text/html", "no-cache", ""},
		{"index itself is not cached", http.MethodGet, "/index.html", 200, "<title>app</title>", "text/html", "no-cache", ""},
		{"hashed asset is immutable", http.MethodGet, "/assets/app.js", 200, "console.log", "javascript", "public, max-age=31536000, immutable", ""},
		{"missing asset is not the web app", http.MethodGet, "/assets/missing.js", 404, "", "", "", ""},
		{"missing asset with a non-ascii name is not the web app", http.MethodGet, "/assets/不存在.js", 404, "", "", "", ""},
		{"only GET and HEAD", http.MethodPost, "/", 405, "METHOD_NOT_ALLOWED", "application/json", "", "GET, HEAD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(t, h, tt.method, tt.path)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantBody != "" && !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %q, want it to contain %q", rec.Body.String(), tt.wantBody)
			}
			if tt.wantStatus == http.StatusNotFound && strings.Contains(rec.Body.String(), "<title>app</title>") {
				t.Errorf("missing asset returned index.html: %s", rec.Body.String())
			}
			if tt.wantType != "" && !strings.Contains(rec.Header().Get("Content-Type"), tt.wantType) {
				t.Errorf("Content-Type = %q, want %q", rec.Header().Get("Content-Type"), tt.wantType)
			}
			if tt.wantCache != "" && rec.Header().Get("Cache-Control") != tt.wantCache {
				t.Errorf("Cache-Control = %q, want %q", rec.Header().Get("Cache-Control"), tt.wantCache)
			}
			if tt.wantAllow != "" && rec.Header().Get("Allow") != tt.wantAllow {
				t.Errorf("Allow = %q, want %q", rec.Header().Get("Allow"), tt.wantAllow)
			}
		})
	}
}

func TestFaviconAtDistRootIsNotImmutable(t *testing.T) {
	const body = `<svg xmlns="http://www.w3.org/2000/svg" id="favicon"></svg>`
	memory := fstest.MapFS{
		"favicon.svg": {Data: []byte(body)},
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "favicon.svg"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, h := range []http.Handler{Handler(memory), Handler(Files(dir))} {
		rec := serve(t, h, http.MethodGet, "/favicon.svg")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `id="favicon"`) {
			t.Errorf("body = %q, want the svg file", rec.Body.String())
		}
		if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "image/svg+xml") {
			t.Errorf("Content-Type = %q, want image/svg+xml", got)
		}
		if strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("Cache-Control = %q, want no immutable cache", rec.Header().Get("Cache-Control"))
		}
	}
}

func TestNotBuiltYet(t *testing.T) {
	rec := serve(t, Handler(fstest.MapFS{}), http.MethodGet, "/")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestFilesFromDisk(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("from disk"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := serve(t, Handler(Files(dir)), http.MethodGet, "/anything")
	if rec.Code != http.StatusOK || rec.Body.String() != "from disk" {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body.String())
	}
}

func TestEmbeddedFilesAreReadable(t *testing.T) {
	// A fresh checkout embeds only .gitkeep; Files must still work.
	files := Files("")
	if _, err := files.Open("."); err != nil {
		t.Fatalf("embedded files: %v", err)
	}
	// The real embed uses the same Handler. A name that is not in the tree must
	// not fall back to index.html.
	if _, err := fs.Stat(files, "assets/does-not-exist.js"); err == nil {
		t.Skip("a built copy of that asset is embedded")
	}
	rec := serve(t, Handler(files), http.MethodGet, "/assets/does-not-exist.js")
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "<title>") {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body.String())
	}
}
