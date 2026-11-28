package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestOrgHTTP(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	ctx := context.Background()
	if _, err := svc.BootstrapAdmin(ctx, "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	admin := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.40")

	blank := apiJSON(http.MethodPost, "/api/departments", `{"name":"  "}`, admin)
	rec := serve(handler, blank)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank department %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/departments", `{"name":"研发"}`, admin))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"name":"研发"`)) {
		t.Fatalf("create department %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &created)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/departments", `{"name":"前端","parentId":"`+created.ID+`"}`, admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("child %d %s", rec.Code, rec.Body.String())
	}
	del := httptest.NewRequest(http.MethodDelete, "/api/departments/"+created.ID, nil)
	del.Header.Set("Content-Type", "application/json")
	del.AddCookie(admin)
	rec = serve(handler, del)
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "STATUS_NOT_ALLOWED" {
		t.Fatalf("delete parent %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/users", `{"email":"nope","name":"甲","password":"correct-horse-1"}`, admin))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad email %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/users?role=intern", "", admin))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad role %d %s", rec.Code, rec.Body.String())
	}
	anon := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	rec = serve(handler, anon)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anon %d", rec.Code)
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/users", `{"email":"m@example.com","name":"管","password":"correct-horse-1","globalRole":"manager","departmentId":"`+created.ID+`"}`, admin))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"mustChangePassword":true`)) {
		t.Fatalf("create manager %d %s", rec.Code, rec.Body.String())
	}
	var createdUser struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &createdUser)
	rec = serve(handler, withCookie(httptest.NewRequest(http.MethodGet, "/api/users/"+createdUser.ID, nil), admin))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"email":"m@example.com"`)) {
		t.Fatalf("get user %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, withCookie(httptest.NewRequest(http.MethodGet, "/api/users/"+createdUser.ID+"/projects", nil), admin))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"items":[]`)) {
		t.Fatalf("user projects %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, withCookie(httptest.NewRequest(http.MethodGet, "/api/users/00000000-0000-0000-0000-000000000099", nil), admin))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing user %d %s", rec.Code, rec.Body.String())
	}
	manager := loginCookie(t, handler, "m@example.com", "correct-horse-1", "192.0.2.41")
	rec = serve(handler, withCookie(httptest.NewRequest(http.MethodGet, "/api/projects", nil), manager))
	if rec.Code != http.StatusForbidden || decodeError(t, rec).Code != "PASSWORD_CHANGE_REQUIRED" {
		t.Fatalf("must change %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/me/password", `{"oldPassword":"correct-horse-1","password":"battery-staple"}`, manager))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("change password %d %s", rec.Code, rec.Body.String())
	}
	manager = loginCookie(t, handler, "m@example.com", "battery-staple", "192.0.2.42")
	rec = serve(handler, withCookie(httptest.NewRequest(http.MethodGet, "/api/activity", nil), manager))
	if rec.Code != http.StatusOK {
		t.Fatalf("company activity %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/departments", `{"name":"不许"}`, manager))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("manager create department %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/users/batch", `{"password":"short","text":"甲,a@example.com,研发"}`, admin))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("short batch password %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/users/batch", `{"password":"correct-horse-1","text":"甲,jia@example.com,研发\n坏,nope,研发"}`, admin))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"ok":true`)) || !bytes.Contains(rec.Body.Bytes(), []byte(`VALIDATION_FAILED`)) {
		t.Fatalf("batch %d %s", rec.Code, rec.Body.String())
	}

	var me struct {
		ID string `json:"id"`
	}
	rec = serve(handler, withCookie(httptest.NewRequest(http.MethodGet, "/api/auth/me", nil), admin))
	mustJSON(t, rec.Body.Bytes(), &me)
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/users/"+me.ID, `{"status":"disabled"}`, admin))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "LAST_ADMIN" {
		t.Fatalf("last admin %d %s", rec.Code, rec.Body.String())
	}

	for i := 0; i < 4; i++ {
		rec = serve(handler, apiJSON(http.MethodPost, "/api/auth/login", `{"email":"ada@example.com","password":"wrong-password-1"}`, nil))
		if rec.Code != http.StatusUnauthorized || decodeError(t, rec).Code != "INVALID_CREDENTIALS" {
			t.Fatalf("login %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/auth/login", `{"email":"ada@example.com","password":"wrong-password-1"}`, nil))
	if rec.Code != http.StatusUnauthorized || decodeError(t, rec).Code != "ACCOUNT_LOCKED" {
		t.Fatalf("locked %d %s", rec.Code, rec.Body.String())
	}
}

func loginCookie(t *testing.T, handler http.Handler, email, password, ip string) *http.Cookie {
	t.Helper()
	req := apiJSON(http.MethodPost, "/api/auth/login", `{"email":"`+email+`","password":"`+password+`"}`, nil)
	req.RemoteAddr = ip + ":9"
	rec := serve(handler, req)
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) == 0 {
		t.Fatalf("login %s %d %s", email, rec.Code, rec.Body.String())
	}
	return rec.Result().Cookies()[0]
}

func apiJSON(method, path, body string, cookie *http.Cookie) *http.Request {
	var reader *bytes.Reader
	if body == "" {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader([]byte(body))
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	req.RemoteAddr = "192.0.2.50:9"
	return req
}

func withCookie(req *http.Request, cookie *http.Cookie) *http.Request {
	req.AddCookie(cookie)
	return req
}

func serve(handler http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func mustJSON(t *testing.T, raw []byte, dest any) {
	t.Helper()
	if err := json.Unmarshal(raw, dest); err != nil {
		t.Fatalf("json: %v body %s", err, raw)
	}
}
