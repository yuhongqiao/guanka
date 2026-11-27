package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/domain"
)

func newTestServer(t *testing.T) (*http.ServeMux, huma.API) {
	t.Helper()
	web := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>Guanka</title>")}}
	return newMux(web)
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
	register("/api/test/state", &domain.Violation{Code: domain.CodePreviousPhaseNotPassed, Message: "design has not passed"})
	register("/api/test/permission", &domain.Violation{Code: domain.CodeNotAnApprover, Message: "only approvers can vote"})

	rec := get(t, mux, "/api/test/state")
	if rec.Code != http.StatusConflict {
		t.Fatalf("state violation status = %d, want 409", rec.Code)
	}
	if got := decodeError(t, rec); got.Code != "PREVIOUS_PHASE_NOT_PASSED" || got.Message != "design has not passed" {
		t.Fatalf("state violation body = %+v", got)
	}

	rec = get(t, mux, "/api/test/permission")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("permission violation status = %d, want 403", rec.Code)
	}
}

func TestValidationErrorsUseTheSameShape(t *testing.T) {
	mux, api := newTestServer(t)
	type input struct {
		Limit int `query:"limit" minimum:"1" maximum:"200"`
	}
	huma.Register(api, huma.Operation{OperationID: "test-validate", Method: http.MethodGet, Path: "/api/test/validate"},
		func(context.Context, *input) (*struct{}, error) { return nil, nil })

	rec := get(t, mux, "/api/test/validate?limit=0")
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
	rec := get(t, mux, "/projects/1/board")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>Guanka</title>") {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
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
}
