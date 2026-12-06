// Package httpapi wires every HTTP endpoint: the JSON API under /api and the web app.
package httpapi

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"guanka/internal/app"
	"guanka/internal/mcp"
	"guanka/internal/webui"
)

// Version is the API version reported in the OpenAPI description.
const Version = "0.1.0"

// module registers one group of API operations. Each module lives in its own file;
// adding a module means adding one line to modules.
type module func(api huma.API, deps Deps)

var modules = []module{registerHealth, registerMeta}

// New returns the server's HTTP handler. A nil logger uses slog.Default.
func New(deps Deps) http.Handler {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	mux, _ := newMux(webui.Files(deps.Config.WebDir), deps)
	return wrap(deps.Logger, exportGate(deps, mux))
}

// OpenAPI returns the API description. `guanka openapi` prints it, and the web app's
// TypeScript types are generated from that output.
func OpenAPI() *huma.OpenAPI {
	_, api := newMux(nil, Deps{})
	return api.OpenAPI()
}

func newMux(web fs.FS, deps Deps) (*http.ServeMux, huma.API) {
	// Register builds schemas. The flag is also set in init; repeat it here so a
	// caller that flipped it cannot make arrays nullable again.
	huma.DefaultArrayNullable = false
	mux := http.NewServeMux()
	api := humago.New(mux, apiConfig())
	for _, register := range modules {
		register(api, deps)
	}
	// Unknown routes under these prefixes stay a JSON 404. They must not fall
	// through to the web app: a missing /assets file is the only web 404, so a
	// path such as /hooks/foo.html would otherwise come back as index.html.
	// The exact /mcp handler and POST /hooks/{provider}/{repoId} are more specific
	// and still win.
	notFound := func(w http.ResponseWriter, r *http.Request) {
		writeError(w, newError(http.StatusNotFound, "route "+r.Method+" "+r.URL.Path+" not found"))
	}
	mux.HandleFunc("/api/", notFound)
	mux.Handle("/mcp", mcp.NewHandler(func() *app.Service { return deps.Service }))
	mux.HandleFunc("/mcp/", notFound)
	registerHooks(mux, deps)
	mux.HandleFunc("/hooks/", notFound)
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
