// Package webui serves the built web app. Release builds embed it in the binary;
// during development WEB_DIR can point at a folder on disk instead.
package webui

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

// dist holds the web app that `make build` copies in. A fresh checkout only has
// .gitkeep here, and the handler answers 503 until the web app is built.
//
//go:embed all:dist
var dist embed.FS

// Files returns the web app's files: from dir when set, otherwise the embedded copy.
func Files(dir string) fs.FS {
	if dir != "" {
		return os.DirFS(dir)
	}
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		// "dist" is embedded at compile time, so this cannot fail at run time.
		panic(err)
	}
	return files
}

// Handler serves real files and falls back to index.html for every other path,
// so the web app's own router handles deep links. Repository documents end in
// .md or .html; refreshing one of those addresses is still the web app.
// A missing file under assets/ is a 404: after a deploy, an old page must not
// treat index.html as the script it asked for.
func Handler(files fs.FS) http.Handler {
	fileServer := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]string{"code": "METHOD_NOT_ALLOWED", "message": "method not allowed"},
			})
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" || name == "." {
			serveIndex(w, files)
			return
		}
		// FileServer redirects /index.html to /. Serve the file ourselves so the
		// response is the page, with the same no-cache header as the fallback.
		if name == "index.html" {
			serveIndex(w, files)
			return
		}
		info, err := fs.Stat(files, name)
		if err == nil && !info.IsDir() {
			// Vite fingerprints files under /assets/, so a year of immutable caching is safe.
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		// Only hashed assets stay a hard 404. Every other missing path is the app.
		if strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		serveIndex(w, files)
	})
}

func serveIndex(w http.ResponseWriter, files fs.FS) {
	page, err := fs.ReadFile(files, "index.html")
	if err != nil {
		http.Error(w, "The web app is not built yet: run `make build`, or set WEB_DIR.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	// A failed write means the client went away; there is nothing left to do.
	_, _ = w.Write(page)
}
