package webui

import (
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
	files := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><title>app</title>")},
		"assets/app.js": {Data: []byte("console.log('app')")},
	}
	h := Handler(files)

	tests := []struct {
		name, method, path string
		wantStatus         int
		wantBody           string
		wantType           string
	}{
		{"root is the web app", http.MethodGet, "/", 200, "<title>app</title>", "text/html"},
		{"deep link is the web app", http.MethodGet, "/projects/1/board", 200, "<title>app</title>", "text/html"},
		{"existing file is served", http.MethodGet, "/assets/app.js", 200, "console.log", "javascript"},
		{"missing asset falls back to the web app", http.MethodGet, "/assets/missing.js", 200, "<title>app</title>", "text/html"},
		{"only GET and HEAD", http.MethodPost, "/", 405, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(t, h, tt.method, tt.path)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %q, want it to contain %q", rec.Body.String(), tt.wantBody)
			}
			if !strings.Contains(rec.Header().Get("Content-Type"), tt.wantType) {
				t.Errorf("Content-Type = %q, want %q", rec.Header().Get("Content-Type"), tt.wantType)
			}
		})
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
	if _, err := Files("").Open("."); err != nil {
		t.Fatalf("embedded files: %v", err)
	}
}
