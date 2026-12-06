package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestPasswordNeedsEightCharacters(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	if _, err := svc.BootstrapAdmin(context.Background(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000", AllowSignup: true}})
	admin := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.80")

	short := `{"name":"林夏","email":"lin@example.com","password":"1234567"}`
	ok := `{"name":"林夏","email":"lin@example.com","password":"12345678"}`
	rec := serve(handler, atIP(apiJSON(http.MethodPost, "/api/auth/register", short, nil), "192.0.2.81"))
	assertShortPassword(t, rec)
	rec = serve(handler, atIP(apiJSON(http.MethodPost, "/api/auth/register", ok, nil), "192.0.2.82"))
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) == 0 {
		t.Fatalf("register %d %s", rec.Code, rec.Body.String())
	}
	loginCookie(t, handler, "lin@example.com", "12345678", "192.0.2.83")

	rec = serve(handler, apiJSON(http.MethodPost, "/api/users", `{"email":"jia@example.com","name":"甲","password":"1234567"}`, admin))
	assertShortPassword(t, rec)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/users", `{"email":"jia@example.com","name":"甲","password":"12345678"}`, admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	loginCookie(t, handler, "jia@example.com", "12345678", "192.0.2.84")

	rec = serve(handler, apiJSON(http.MethodPost, "/api/users/batch", `{"password":"1234567","text":"乙,yi@example.com"}`, admin))
	assertShortPassword(t, rec)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/users/batch", `{"password":"12345678","text":"乙,yi@example.com"}`, admin))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("batch %d %s", rec.Code, rec.Body.String())
	}
	loginCookie(t, handler, "yi@example.com", "12345678", "192.0.2.85")

	rec = serve(handler, apiJSON(http.MethodPost, "/api/users", `{"email":"mei@example.com","name":"梅","password":"12345678"}`, admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("create mei %d %s", rec.Code, rec.Body.String())
	}
	mei := loginCookie(t, handler, "mei@example.com", "12345678", "192.0.2.86")
	rec = serve(handler, apiJSON(http.MethodPost, "/api/me/password", `{"oldPassword":"12345678","password":"1234567"}`, mei))
	assertShortPassword(t, rec)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/me/password", `{"oldPassword":"12345678","password":"abcdefgh"}`, mei))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("change %d %s", rec.Code, rec.Body.String())
	}
	loginCookie(t, handler, "mei@example.com", "abcdefgh", "192.0.2.87")

	rec = serve(handler, apiJSON(http.MethodPost, "/api/users", `{"email":"ning@example.com","name":"宁","password":"12345678"}`, admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("create ning %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &created)
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/users/"+created.ID, `{"password":"1234567"}`, admin))
	assertShortPassword(t, rec)
	rec = serve(handler, apiJSON(http.MethodPatch, "/api/users/"+created.ID, `{"password":"abcdefgh"}`, admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("reset %d %s", rec.Code, rec.Body.String())
	}
	loginCookie(t, handler, "ning@example.com", "abcdefgh", "192.0.2.88")
}

func atIP(req *http.Request, ip string) *http.Request {
	req.RemoteAddr = ip + ":9"
	return req
}

func assertShortPassword(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	got := decodeError(t, rec)
	if rec.Code != http.StatusUnprocessableEntity || got.Code != "VALIDATION_FAILED" || len(got.Details) != 1 ||
		got.Details[0].Location != "body.password" || got.Details[0].Message != "use at least 8 characters" {
		t.Fatalf("short password %d %+v %s", rec.Code, got, rec.Body.String())
	}
}
