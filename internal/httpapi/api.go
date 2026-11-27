// Package httpapi wires every HTTP endpoint: the JSON API under /api and the web app.
package httpapi

import (
	"encoding/json"
	"io/fs"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"guanka/internal/config"
	"guanka/internal/webui"
)

// Version is the API version reported in the OpenAPI description.
const Version = "0.1.0"

// module registers one group of API operations. Each module lives in its own file;
// adding a module means adding one line to modules.
type module func(api huma.API)

var modules = []module{registerHealth, registerMeta}

// New returns the server's HTTP handler.
func New(cfg config.Config) http.Handler {
	mux, _ := newMux(webui.Files(cfg.WebDir))
	return mux
}

// OpenAPI returns the API description. `guanka openapi` prints it, and the web app's
// TypeScript types are generated from that output.
func OpenAPI() *huma.OpenAPI {
	_, api := newMux(nil)
	return api.OpenAPI()
}

func newMux(web fs.FS) (*http.ServeMux, huma.API) {
	mux := http.NewServeMux()
	api := humago.New(mux, apiConfig())
	for _, register := range modules {
		register(api)
	}
	// Unknown API routes get a JSON error rather than the web app.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, newError(http.StatusNotFound, "route "+r.Method+" "+r.URL.Path+" not found"))
	})
	if web != nil {
		mux.Handle("/", webui.Handler(web))
	}
	return mux, api
}

func apiConfig() huma.Config {
	cfg := huma.DefaultConfig("Guanka API", Version)
	cfg.OpenAPIPath = "/api/openapi"
	cfg.DocsPath = "/api/docs"
	cfg.SchemasPath = "/api/schemas"
	// Keep response bodies exactly as declared: huma would otherwise add "$schema" links.
	cfg.CreateHooks = nil
	return cfg
}

// writeError writes an error response from a plain http.Handler (outside huma).
func writeError(w http.ResponseWriter, err huma.StatusError) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(err.GetStatus())
	// A failed write means the client went away; there is nothing left to do.
	_ = json.NewEncoder(w).Encode(err)
}
