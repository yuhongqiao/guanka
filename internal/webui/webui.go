// Package webui serves the built web app. Release builds embed it in the binary;
// during development WEB_DIR can point at a folder on disk instead.
package webui

import (
	"embed"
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

// Handler serves files as they are, and index.html for every other GET, so the web
// app's own router handles deep links such as /projects/1/board.
func Handler(files fs.FS) http.Handler {
	fileServer := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" {
			if info, err := fs.Stat(files, name); err == nil && !info.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}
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
