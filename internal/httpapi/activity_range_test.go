package httpapi

import (
	"net/http"
	"testing"
)

func TestActivityRejectsABadDate(t *testing.T) {
	handler, cookie := shopHandler(t, "10.20.13.1")
	for _, path := range []struct{ url, location string }{
		{"/api/projects/shop/activity?from=2026-13-01", "query.from"},
		{"/api/projects/shop/activity?to=yesterday", "query.to"},
		{"/api/activity?to=yesterday", "query.to"},
		{"/api/activity?from=2026-13-01", "query.from"},
	} {
		rec := serve(handler, apiJSON(http.MethodGet, path.url, "", cookie))
		got := decodeError(t, rec)
		if rec.Code != http.StatusUnprocessableEntity || got.Code != "VALIDATION_FAILED" {
			t.Fatalf("%s %d %s", path.url, rec.Code, rec.Body.String())
		}
		located := false
		for _, detail := range got.Details {
			if detail != nil && detail.Location == path.location {
				located = true
			}
		}
		if !located {
			t.Fatalf("%s details %s", path.url, rec.Body.String())
		}
	}
}
