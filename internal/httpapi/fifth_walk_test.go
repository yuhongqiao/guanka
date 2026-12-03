package httpapi

import (
	"fmt"
	"net/http"
	"testing"
)

func TestReviewRequestSaysWhy(t *testing.T) {
	handler, admin := deskAdmin(t)
	callOK(t, handler, admin, http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0"}`)
	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements", `{"name":"退货"}`)

	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews", `{"phase":"requirement","items":[{"requirement":"REQ-001"}]}`, admin))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "NO_APPROVER" {
		t.Fatalf("no approver %d %s", rec.Code, rec.Body.String())
	}

	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/requirements/REQ-001/tasks", `{"phase":"requirement","name":"写标准"}`)
	var me struct {
		ID string `json:"id"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/auth/me", ""), &me)
	callOK(t, handler, admin, http.MethodPut, "/api/projects/shop/phases/requirement", fmt.Sprintf(`{"passRule":"all","criteria":[],"approverIds":[%q]}`, me.ID))

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews", `{"phase":"requirement","items":[{"requirement":"REQ-001"}]}`, admin))
	got := decodeError(t, rec)
	if rec.Code != http.StatusConflict || got.Code != "REVIEW_SCOPE_NOT_READY" {
		t.Fatalf("unfinished %d %s", rec.Code, rec.Body.String())
	}
	found := false
	for _, detail := range got.Details {
		if detail != nil && detail.Location == "REQ-001/T1" && detail.Message == "task_unfinished" {
			found = true
		}
	}
	if !found {
		t.Fatalf("details %s", rec.Body.String())
	}
}

func TestProjectOwnerOnTheAPI(t *testing.T) {
	handler, admin := deskAdmin(t)
	var me struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/auth/me", ""), &me)
	ning := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/users", `{"email":"ning@example.com","name":"周宁","password":"correct-horse-2"}`))
	dev := decodeID(t, callOK(t, handler, admin, http.MethodPost, "/api/users", `{"email":"dev@example.com","name":"开发","password":"correct-horse-2"}`))

	var created struct {
		OwnerID   string `json:"ownerId"`
		OwnerName string `json:"ownerName"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodPost, "/api/projects", fmt.Sprintf(
		`{"code":"shop","name":"门店","ownerId":%q}`, ning)), &created)
	if created.OwnerID != ning || created.OwnerName != "周宁" {
		t.Fatalf("created owner %+v", created)
	}
	var members struct {
		Items []struct {
			Name string `json:"name"`
			Role string `json:"role"`
			Kind string `json:"kind"`
		} `json:"items"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodGet, "/api/projects/shop/members", ""), &members)
	managers := map[string]bool{}
	for _, item := range members.Items {
		if item.Kind == "human" && item.Role == "manager" {
			managers[item.Name] = true
		}
	}
	if !managers[me.Name] || !managers["周宁"] {
		t.Fatalf("managers %+v", members.Items)
	}

	callOK(t, handler, admin, http.MethodPost, "/api/projects/shop/members", `{"email":"dev@example.com","role":"developer"}`)
	rec := serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop", fmt.Sprintf(`{"ownerId":%q}`, dev), admin))
	invalid := decodeError(t, rec)
	if rec.Code != http.StatusUnprocessableEntity || invalid.Code != "VALIDATION_FAILED" {
		t.Fatalf("non-manager %d %s", rec.Code, rec.Body.String())
	}
	located := false
	for _, detail := range invalid.Details {
		if detail != nil && detail.Location == "body.ownerId" {
			located = true
		}
	}
	if !located {
		t.Fatalf("owner details %s", rec.Body.String())
	}

	var changed struct {
		OwnerID   string `json:"ownerId"`
		OwnerName string `json:"ownerName"`
	}
	mustJSON(t, callOK(t, handler, admin, http.MethodPatch, "/api/projects/shop", fmt.Sprintf(`{"ownerId":%q}`, me.ID)), &changed)
	if changed.OwnerID != me.ID || changed.OwnerName != me.Name {
		t.Fatalf("changed owner %+v", changed)
	}
}
