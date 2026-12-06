package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/domain"
)

func newTestServer(t *testing.T) (http.Handler, huma.API) {
	t.Helper()
	return newTestServerWithLogger(t, slog.New(slog.DiscardHandler))
}

func newTestServerWithLogger(t *testing.T, logger *slog.Logger) (http.Handler, huma.API) {
	t.Helper()
	web := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><title>Guanka</title>")},
		"assets/app.js": {Data: []byte("console.log('app')")},
	}
	mux, api := newMux(web, Deps{})
	return wrap(logger, mux), api
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) ErrorInfo {
	t.Helper()
	var body ErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body is not JSON: %v\n%s", err, rec.Body.String())
	}
	return body.Err
}

func TestHealth(t *testing.T) {
	mux, _ := newTestServer(t)
	rec := get(t, mux, "/api/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	// Exactly the declared body: no extra fields such as "$schema".
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok"}` {
		t.Fatalf("body = %s", got)
	}
}

func TestPhasesComeFromTheDomain(t *testing.T) {
	mux, _ := newTestServer(t)
	rec := get(t, mux, "/api/meta/phases")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body PhasesBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	phases := domain.AllPhases()
	if len(body.Phases) != len(phases) {
		t.Fatalf("got %d phases, want %d", len(body.Phases), len(phases))
	}
	for i, p := range phases {
		if body.Phases[i].Key != PhaseName(p) || body.Phases[i].Order != i {
			t.Errorf("phase %d = %+v, want %s", i, body.Phases[i], p)
		}
	}
	if len(body.Statuses) != len(domain.AllStatuses()) {
		t.Errorf("got %d statuses, want %d", len(body.Statuses), len(domain.AllStatuses()))
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("null")) {
		t.Fatalf("list response contains null: %s", rec.Body.String())
	}
}

func TestUnknownAPIRouteIsAJSONNotFound(t *testing.T) {
	mux, _ := newTestServer(t)
	rec := get(t, mux, "/api/nope")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := decodeError(t, rec); got.Code != "NOT_FOUND" {
		t.Fatalf("code = %q, want NOT_FOUND", got.Code)
	}
}

func TestRuleViolationsMapToConflictOrForbidden(t *testing.T) {
	mux, api := newTestServer(t)
	register := func(path string, v *domain.Violation) {
		huma.Register(api, huma.Operation{OperationID: "test" + strings.ReplaceAll(path, "/", "-"), Method: http.MethodGet, Path: path},
			func(context.Context, *struct{}) (*struct{}, error) { return nil, ViolationError(v) })
	}
	register("/api/meta/state", &domain.Violation{Code: domain.CodePreviousPhaseNotPassed, Message: "design has not passed"})
	register("/api/meta/permission", &domain.Violation{Code: domain.CodeNotAnApprover, Message: "only approvers can vote"})

	rec := get(t, mux, "/api/meta/state")
	if rec.Code != http.StatusConflict {
		t.Fatalf("state violation status = %d, want 409", rec.Code)
	}
	if got := decodeError(t, rec); got.Code != "PREVIOUS_PHASE_NOT_PASSED" || got.Message != "design has not passed" {
		t.Fatalf("state violation body = %+v", got)
	}

	rec = get(t, mux, "/api/meta/permission")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("permission violation status = %d, want 403", rec.Code)
	}
}

func TestValidationErrorsUseTheSameShape(t *testing.T) {
	mux, api := newTestServer(t)
	type input struct {
		Limit int `query:"limit" minimum:"1" maximum:"200"`
	}
	huma.Register(api, huma.Operation{OperationID: "test-validate", Method: http.MethodGet, Path: "/api/meta/validate"},
		func(context.Context, *input) (*struct{}, error) { return nil, nil })

	rec := get(t, mux, "/api/meta/validate?limit=0")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	got := decodeError(t, rec)
	if got.Code != "VALIDATION_FAILED" || len(got.Details) == 0 {
		t.Fatalf("validation error = %+v, want code VALIDATION_FAILED with details", got)
	}
}

func TestOtherPathsServeTheWebApp(t *testing.T) {
	mux, _ := newTestServer(t)
	for _, path := range []string{
		"/projects/1/board",
		"/projects/beilu/repo-docs/1_需求/REQ-001-会员积分.md",
		"/projects/beilu/repo-docs/2_原型/会员首页.html",
	} {
		rec := get(t, mux, path)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>Guanka</title>") {
			t.Fatalf("%s status = %d, body = %s", path, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s Cache-Control = %q", path, rec.Header().Get("Cache-Control"))
		}
	}
	asset := get(t, mux, "/assets/app.js")
	if asset.Code != http.StatusOK || asset.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("asset status = %d, cache = %q", asset.Code, asset.Header().Get("Cache-Control"))
	}
	missing := get(t, mux, "/assets/不存在.js")
	if missing.Code != http.StatusNotFound || strings.Contains(missing.Body.String(), "<title>Guanka</title>") {
		t.Fatalf("missing asset status = %d, body = %s", missing.Code, missing.Body.String())
	}
}

func TestServicePrefixesDoNotServeTheWebApp(t *testing.T) {
	mux, _ := newTestServer(t)
	for _, path := range []string{
		"/api/nope",
		"/api/nope.js",
		"/mcp/foo",
		"/mcp/foo.js",
		"/mcp/",
		"/hooks/foo",
		"/hooks/foo.html",
		"/hooks/github/11111111-1111-1111-1111-111111111111",
	} {
		rec := get(t, mux, path)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, body = %s", path, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "<title>Guanka</title>") {
			t.Fatalf("%s returned index.html: %s", path, rec.Body.String())
		}
		if got := decodeError(t, rec); got.Code != "NOT_FOUND" {
			t.Fatalf("%s code = %q, want NOT_FOUND", path, got.Code)
		}
	}
}

// The web app's TypeScript types are generated from api/openapi.yaml, so the file must
// always match the server.
func TestOpenAPIFileIsCurrent(t *testing.T) {
	want, err := OpenAPI().YAML()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatalf("read api/openapi.yaml: %v (run `make api`)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("api/openapi.yaml is out of date: run `make api` and commit the result")
	}
	if bytes.Contains(want, []byte(`"null"`)) {
		t.Fatal("OpenAPI still marks an array as nullable")
	}
}

func TestUploadDocumentsHeaderAndFields(t *testing.T) {
	spec := OpenAPI()
	item := spec.Paths["/api/projects/{project}/attachments"]
	if item == nil || item.Post == nil {
		t.Fatal("missing upload operation")
	}
	var header *huma.Param
	for _, param := range item.Post.Parameters {
		if param != nil && param.In == "header" && param.Name == "X-Guanka-Upload" {
			header = param
		}
	}
	if header == nil || !header.Required || !strings.Contains(header.Description, "1") {
		t.Fatalf("upload header = %+v", header)
	}
	media := item.Post.RequestBody.Content["multipart/form-data"]
	if media == nil || media.Schema == nil {
		t.Fatal("multipart schema missing")
	}
	for _, name := range []string{"objectType", "objectId", "file"} {
		if media.Schema.Properties[name] == nil {
			t.Errorf("upload form missing %s", name)
		}
	}
	if item.Post.Description == "" || !strings.Contains(item.Post.Description, "X-Guanka-Upload: 1") {
		t.Fatalf("description = %q", item.Post.Description)
	}
}

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	h, _ := newTestServer(t)
	for _, path := range []string{"/api/health", "/", "/api/nope", "/assets/app.js"} {
		t.Run(path, func(t *testing.T) {
			assertSecurityHeaders(t, get(t, h, path))
		})
	}
}

func TestServerErrorHidesTheCause(t *testing.T) {
	secret := "leak-db-password"
	var log bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&log, nil))
	h, api := newTestServerWithLogger(t, logger)
	// /api/meta/ is public, so this exercises the handler rather than the login gate.
	huma.Register(api, huma.Operation{OperationID: "test-boom", Method: http.MethodGet, Path: "/api/meta/boom"},
		func(context.Context, *struct{}) (*struct{}, error) {
			return nil, fmt.Errorf("dial tcp db.internal:5432: %s", secret)
		})

	rec := get(t, h, "/api/meta/boom")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500\n%s", rec.Code, rec.Body.String())
	}
	got := decodeError(t, rec)
	if got.Code != "INTERNAL" || got.Message != "internal server error" || len(got.Details) != 0 {
		t.Fatalf("body = %+v", got)
	}
	if strings.Contains(rec.Body.String(), secret) || strings.Contains(rec.Body.String(), "db.internal") {
		t.Fatalf("response leaked the cause: %s", rec.Body.String())
	}
	logged := log.String()
	if !strings.Contains(logged, secret) || !strings.Contains(logged, "GET") || !strings.Contains(logged, "/api/meta/boom") {
		t.Fatalf("log = %s", logged)
	}
	assertSecurityHeaders(t, rec)
}

func TestPanicIsAJSONInternalError(t *testing.T) {
	secret := "panic-secret-token"
	var log bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&log, nil))
	h, api := newTestServerWithLogger(t, logger)
	huma.Register(api, huma.Operation{OperationID: "test-panic", Method: http.MethodGet, Path: "/api/meta/panic"},
		func(context.Context, *struct{}) (*struct{}, error) {
			panic(secret)
		})

	rec := get(t, h, "/api/meta/panic")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500\n%s", rec.Code, rec.Body.String())
	}
	got := decodeError(t, rec)
	if got.Code != "INTERNAL" || strings.Contains(rec.Body.String(), secret) {
		t.Fatalf("body = %s", rec.Body.String())
	}
	logged := log.String()
	if !strings.Contains(logged, secret) || !strings.Contains(logged, "goroutine") {
		t.Fatalf("log = %s", logged)
	}
	assertSecurityHeaders(t, rec)
}

func TestPlainErrorsStayOutOfDetails(t *testing.T) {
	secret := "hidden-detail"
	err := newError(http.StatusBadRequest, "bad input", fmt.Errorf("%s", secret))
	body, ok := err.(*ErrorBody)
	if !ok {
		t.Fatalf("got %T", err)
	}
	if body.Err.Code != "VALIDATION_FAILED" || len(body.Err.Details) != 0 || strings.Contains(body.Error(), secret) {
		t.Fatalf("body = %+v", body.Err)
	}
}

func TestKnownStatusCodes(t *testing.T) {
	cases := []struct {
		status        int
		code, message string
		build         func(string, ...error) huma.StatusError
		incoming      string
	}{
		{http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed", huma.Error405MethodNotAllowed, "nope"},
		{http.StatusTooManyRequests, "RATE_LIMITED", "too many requests", huma.Error429TooManyRequests, "validation failed"},
	}
	for _, tt := range cases {
		t.Run(tt.code, func(t *testing.T) {
			err := tt.build(tt.incoming)
			body, ok := err.(*ErrorBody)
			if !ok {
				t.Fatalf("got %T", err)
			}
			if body.GetStatus() != tt.status || body.Err.Code != tt.code || body.Err.Message != tt.message {
				t.Fatalf("status %d body %+v", body.GetStatus(), body.Err)
			}
		})
	}
}

func TestPayloadAndMediaTypeErrors(t *testing.T) {
	h, api := newTestServer(t)
	type input struct {
		Body struct {
			Name string `json:"name"`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID:  "test-body",
		Method:       http.MethodPost,
		Path:         "/api/meta/body",
		MaxBodyBytes: 8,
	}, func(context.Context, *input) (*struct{}, error) { return &struct{}{}, nil })

	t.Run("unsupported media type", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/meta/body", strings.NewReader("hello"))
		req.Header.Set("Content-Type", "text/plain")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
		}
		got := decodeError(t, rec)
		if got.Code != "UNSUPPORTED_MEDIA_TYPE" || got.Message != "unsupported media type" {
			t.Fatalf("body = %+v", got)
		}
	})
	t.Run("payload too large", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/meta/body", strings.NewReader(`{"name":"too-long"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
		}
		got := decodeError(t, rec)
		if got.Code != "PAYLOAD_TOO_LARGE" || !strings.Contains(strings.ToLower(got.Message), "too large") {
			t.Fatalf("body = %+v", got)
		}
	})
}

func assertSecurityHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'self'" {
		t.Errorf("Content-Security-Policy = %q", got)
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("X-Frame-Options = %q", got)
	}
}
