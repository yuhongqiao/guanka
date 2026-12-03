package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestRejectVoteNeedsAComment(t *testing.T) {
	handler, admin := deskAdmin(t)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"首版"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"结账","version":"v1.0"}`)
	var me struct {
		ID string `json:"id"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/auth/me", ""), &me)
	callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/phases/requirement",
		fmt.Sprintf(`{"passRule":"all","criteria":[],"approverIds":[%q]}`, me.ID))
	raw := callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/reviews",
		`{"version":"v1.0","phase":"requirement","selfCheck":"已自查","items":[{"requirement":"REQ-001"}]}`)
	var opened struct {
		ID string `json:"id"`
	}
	mustJSON(t, raw, &opened)

	for _, body := range []string{`{"conclusion":"reject"}`, `{"conclusion":"reject","comment":"  "}`} {
		rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews/"+opened.ID+"/votes", body, admin))
		got := decodeError(t, rec)
		if rec.Code != http.StatusConflict || got.Code != "REASON_REQUIRED" {
			t.Fatalf("reject %d %s", rec.Code, rec.Body.String())
		}
		located := false
		for _, detail := range got.Details {
			if detail != nil && detail.Location == "body.comment" {
				located = true
			}
		}
		if !located {
			t.Fatalf("location %s", rec.Body.String())
		}
	}

	voted := string(callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/reviews/"+opened.ID+"/votes",
		`{"conclusion":"reject","comment":"验收标准写不清"}`))
	if !strings.Contains(voted, `"status":"rejected"`) || !strings.Contains(voted, "验收标准写不清") {
		t.Fatalf("voted %s", voted)
	}
}
