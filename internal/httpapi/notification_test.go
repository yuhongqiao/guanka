package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestNotificationHTTP(t *testing.T) {
	svc := app.New(storetest.Pool(t))
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	shutdown := make(chan struct{})
	close(shutdown)
	h := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}, Shutdown: shutdown})
	cookie := loginCookie(t, h, "ada@example.com", "correct-horse-1", "192.0.2.81")
	for _, tc := range []struct {
		path, body string
		code       int
		contains   string
	}{
		{"", "", 200, `"unread":0`},
		{"?limit=201", "", 422, "VALIDATION_FAILED"},
		{"?offset=-1", "", 422, "VALIDATION_FAILED"},
		{"/read", `{"id":"all"}`, 200, "{}"},
		{"/read", `{"id":"invalid"}`, 422, "VALIDATION_FAILED"},
		{"/events", "", 200, "data: ready"},
	} {
		method := http.MethodGet
		if tc.body != "" {
			method = http.MethodPost
		}
		path := "/api/notifications" + tc.path
		if rec := serve(h, apiJSON(method, path, tc.body, nil)); rec.Code != 401 {
			t.Fatalf("anonymous %s: %d", path, rec.Code)
		}
		rec := serve(h, apiJSON(method, path, tc.body, cookie))
		if rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.contains) {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}
