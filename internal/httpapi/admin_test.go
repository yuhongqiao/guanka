package httpapi

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/jobs"
	"guanka/internal/secret"
	"guanka/internal/store/storetest"
)

func TestAdminSettingsMailAndSystem(t *testing.T) {
	handler, _, admin := adminHandler(t)
	anon := serve(handler, httptest.NewRequest(http.MethodGet, "/api/admin/settings/general", nil))
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("anon %d", anon.Code)
	}
	member := account(t, handler, admin, "min@example.com", "敏", "user")
	denied := serve(handler, apiJSON(http.MethodGet, "/api/admin/settings/general", "", member))
	if denied.Code != http.StatusForbidden || decodeError(t, denied).Code != "FORBIDDEN" {
		t.Fatalf("member %d %s", denied.Code, denied.Body.String())
	}
	bad := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/mail", `{"host":"","port":0,"encryption":"none","from":"bot@example.com"}`, admin))
	if bad.Code != http.StatusUnprocessableEntity || decodeError(t, bad).Code != "VALIDATION_FAILED" {
		t.Fatalf("bad mail %d %s", bad.Code, bad.Body.String())
	}
	missing := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/access", `{}`, admin))
	if missing.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing access %d %s", missing.Code, missing.Body.String())
	}

	smtp, port := listenSMTP(t)
	body := fmt.Sprintf(`{"host":"127.0.0.1","port":%d,"encryption":"none","username":"mailer","from":"bot@example.com","password":"s3cret-value"}`, port)
	saved := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/mail", body, admin))
	if saved.Code != http.StatusOK || strings.Contains(saved.Body.String(), "s3cret-value") || !strings.Contains(saved.Body.String(), `"passwordSet":true`) {
		t.Fatalf("save mail %d %s", saved.Code, saved.Body.String())
	}
	got := serve(handler, apiJSON(http.MethodGet, "/api/admin/settings/mail", "", admin))
	if strings.Contains(got.Body.String(), "s3cret-value") || !strings.Contains(got.Body.String(), `"passwordSet":true`) {
		t.Fatalf("get mail %s", got.Body.String())
	}
	sent := serve(handler, apiJSON(http.MethodPost, "/api/admin/settings/mail/test", `{"to":"ada@example.com"}`, admin))
	if sent.Code != http.StatusOK || !smtp.sawAuth() || !strings.Contains(smtp.body(), "Guanka test") {
		t.Fatalf("send %d %s auth=%v", sent.Code, sent.Body.String(), smtp.sawAuth())
	}
	again := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/mail", fmt.Sprintf(
		`{"host":"127.0.0.1","port":%d,"encryption":"none","username":"mailer","from":"bot@example.com"}`, port), admin))
	if again.Code != http.StatusOK {
		t.Fatalf("keep password %d %s", again.Code, again.Body.String())
	}
	smtp.reset()
	sent = serve(handler, apiJSON(http.MethodPost, "/api/admin/settings/mail/test", `{"to":"ada@example.com"}`, admin))
	if sent.Code != http.StatusOK || !smtp.sawAuth() {
		t.Fatalf("second send %d auth=%v %s", sent.Code, smtp.sawAuth(), sent.Body.String())
	}
	smtp.reject = true
	smtp.reset()
	failed := serve(handler, apiJSON(http.MethodPost, "/api/admin/settings/mail/test", `{"to":"ada@example.com"}`, admin))
	if failed.Code != http.StatusUnprocessableEntity || decodeError(t, failed).Code != "SMTP_FAILED" || !strings.Contains(failed.Body.String(), "no such user") || strings.Contains(failed.Body.String(), "s3cret-value") {
		t.Fatalf("smtp fail %d %s", failed.Code, failed.Body.String())
	}

	general := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/general", `{"systemName":"关卡","companyName":"示例公司"}`, admin))
	if general.Code != http.StatusOK || !strings.Contains(general.Body.String(), "示例公司") {
		t.Fatalf("general %d %s", general.Code, general.Body.String())
	}
	sys := serve(handler, apiJSON(http.MethodGet, "/api/admin/system", "", admin))
	if sys.Code != http.StatusOK || !strings.Contains(sys.Body.String(), `"version":"0.1.0"`) || !strings.Contains(sys.Body.String(), `"migrationVersion":`) || !strings.Contains(sys.Body.String(), `"queued":0`) || !strings.Contains(sys.Body.String(), `"recentFailures":[]`) {
		t.Fatalf("system %d %s", sys.Code, sys.Body.String())
	}
	if serve(handler, apiJSON(http.MethodGet, "/api/admin/system", "", member)).Code != http.StatusForbidden {
		t.Fatal("member saw system info")
	}
}

func TestSystemReportsDiscardedJob(t *testing.T) {
	pool := storetest.Pool(t)
	ctx := t.Context()
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO river_job (kind, max_attempts, state, finalized_at, errors, args, metadata)
		VALUES (
			'repo_sync', 1, 'discarded', now(),
			ARRAY['{"error":"first try","attempt":1}','{"error":"the remote refused","attempt":2}']::jsonb[],
			'{}'::jsonb, '{}'::jsonb
		)`); err != nil {
		t.Fatal(err)
	}
	svc := app.New(pool)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(box)
	svc.SetPublicURL("http://localhost:3000")
	if _, err := svc.BootstrapAdmin(ctx, "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	admin := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.85")
	rec := serve(handler, apiJSON(http.MethodGet, "/api/admin/system", "", admin))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `"failed":1`) || !strings.Contains(body, `"kind":"repo_sync"`) || !strings.Contains(body, "the remote refused") || strings.Contains(body, "first try") {
		t.Fatalf("system %d %s", rec.Code, body)
	}
}

func TestCreatePermissionAndGateSnapshot(t *testing.T) {
	handler, _, admin := adminHandler(t)
	person := account(t, handler, admin, "p@example.com", "普", "user")
	manager := account(t, handler, admin, "m@example.com", "管", "manager")
	if rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`, person)); rec.Code != http.StatusForbidden {
		t.Fatalf("user create %d %s", rec.Code, rec.Body.String())
	}
	if rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"mgr","name":"经理的"}`, manager)); rec.Code != http.StatusOK {
		t.Fatalf("manager create %d %s", rec.Code, rec.Body.String())
	}
	if rec := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/access", `{"allowEveryone":true}`, admin)); rec.Code != http.StatusOK {
		t.Fatalf("open create %d %s", rec.Code, rec.Body.String())
	}
	if rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`, person)); rec.Code != http.StatusOK {
		t.Fatalf("user create when open %d %s", rec.Code, rec.Body.String())
	}
	if rec := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/access", `{"allowEveryone":false}`, admin)); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	if rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"other","name":"别的"}`, person)); rec.Code != http.StatusForbidden {
		t.Fatalf("user create closed again %d %s", rec.Code, rec.Body.String())
	}

	phases := `{"phases":[
		{"phase":"requirement","criteria":["自定义需求"]},
		{"phase":"prototype","criteria":["自定义原型"]},
		{"phase":"design","criteria":["自定义设计"]},
		{"phase":"development","criteria":["自定义开发"]},
		{"phase":"testing","criteria":["自定义测试"]},
		{"phase":"release","criteria":["自定义发布"]}
	]}`
	if rec := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/gates", phases, admin)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "自定义需求") {
		t.Fatalf("gates %d %s", rec.Code, rec.Body.String())
	}
	if rec := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/access", `{"allowEveryone":true}`, admin)); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	if rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"copy","name":"复制"}`, person)); rec.Code != http.StatusOK {
		t.Fatalf("copy project %d %s", rec.Code, rec.Body.String())
	}
	listed := serve(handler, apiJSON(http.MethodGet, "/api/projects/copy/phases", "", person))
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), "自定义测试") {
		t.Fatalf("copied phases %d %s", listed.Code, listed.Body.String())
	}
	if rec := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/gates", strings.ReplaceAll(phases, "自定义", "以后"), admin)); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	again := serve(handler, apiJSON(http.MethodGet, "/api/projects/copy/phases", "", person))
	if strings.Contains(again.Body.String(), "以后测试") || !strings.Contains(again.Body.String(), "自定义测试") {
		t.Fatalf("existing project followed the new default: %s", again.Body.String())
	}
	old := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/phases", "", person))
	if strings.Contains(old.Body.String(), "自定义") {
		t.Fatalf("project created before the default changed: %s", old.Body.String())
	}
}

func TestSignupOptions(t *testing.T) {
	handler, _, admin := adminHandler(t)
	options := serve(handler, httptest.NewRequest(http.MethodGet, "/api/auth/options", nil))
	if options.Code != http.StatusOK || !strings.Contains(options.Body.String(), `"allowSignup":false`) || !strings.Contains(options.Body.String(), `"oidcEnabled":false`) {
		t.Fatalf("options %s", options.Body.String())
	}
	closed := serve(handler, apiJSON(http.MethodPost, "/api/auth/register", `{"name":"林","email":"lin@example.com","password":"correct-horse-9"}`, nil))
	if closed.Code != http.StatusForbidden || decodeError(t, closed).Code != "FORBIDDEN" {
		t.Fatalf("closed %d %s", closed.Code, closed.Body.String())
	}
	if rec := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/signup", `{"allowSignup":true,"emailDomains":["example.com"]}`, admin)); rec.Code != http.StatusOK {
		t.Fatalf("save signup %d %s", rec.Code, rec.Body.String())
	}
	options = serve(handler, httptest.NewRequest(http.MethodGet, "/api/auth/options", nil))
	if !strings.Contains(options.Body.String(), `"allowSignup":true`) {
		t.Fatalf("open options %s", options.Body.String())
	}
	denied := serve(handler, apiJSON(http.MethodPost, "/api/auth/register", `{"name":"外人","email":"lin@other.test","password":"correct-horse-9"}`, nil))
	if denied.Code != http.StatusForbidden || decodeError(t, denied).Code != "SIGNUP_DOMAIN_DENIED" {
		t.Fatalf("domain %d %s", denied.Code, denied.Body.String())
	}
	ok := serve(handler, apiJSON(http.MethodPost, "/api/auth/register", `{"name":"林","email":"lin@example.com","password":"correct-horse-9"}`, nil))
	if ok.Code != http.StatusOK {
		t.Fatalf("register %d %s", ok.Code, ok.Body.String())
	}
}

func TestAuthOptionsNamesTheProduct(t *testing.T) {
	handler, _, admin := adminHandler(t)
	before := serve(handler, httptest.NewRequest(http.MethodGet, "/api/auth/options", nil))
	if before.Code != http.StatusOK || !strings.Contains(before.Body.String(), `"systemName":""`) || strings.Contains(before.Body.String(), "companyName") || strings.Contains(before.Body.String(), "南栈") {
		t.Fatalf("before %s", before.Body.String())
	}
	if rec := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/general", `{"systemName":"南栈","companyName":"南栈市集"}`, admin)); rec.Code != http.StatusOK {
		t.Fatalf("save %d %s", rec.Code, rec.Body.String())
	}
	after := serve(handler, httptest.NewRequest(http.MethodGet, "/api/auth/options", nil))
	body := after.Body.String()
	if after.Code != http.StatusOK || !strings.Contains(body, `"systemName":"南栈"`) || strings.Contains(body, "companyName") || strings.Contains(body, "南栈市集") {
		t.Fatalf("after %s", body)
	}
}

func TestSignupForcedByEnv(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(box)
	svc.SetPublicURL("http://localhost:3000")
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000", AllowSignup: true}})
	admin := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.83")
	view := serve(handler, apiJSON(http.MethodGet, "/api/admin/settings/signup", "", admin))
	if view.Code != http.StatusOK || !strings.Contains(view.Body.String(), `"forcedByEnv":true`) || !strings.Contains(view.Body.String(), `"allowSignup":true`) {
		t.Fatalf("forced view %d %s", view.Code, view.Body.String())
	}
	off := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/signup", `{"allowSignup":false,"emailDomains":["example.com"]}`, admin))
	if off.Code != http.StatusConflict || decodeError(t, off).Code != "STATUS_NOT_ALLOWED" {
		t.Fatalf("force off %d %s", off.Code, off.Body.String())
	}
	options := serve(handler, httptest.NewRequest(http.MethodGet, "/api/auth/options", nil))
	if !strings.Contains(options.Body.String(), `"allowSignup":true`) {
		t.Fatalf("env options %s", options.Body.String())
	}
}

func adminHandler(t *testing.T) (http.Handler, *app.Service, *http.Cookie) {
	t.Helper()
	pool := storetest.Pool(t)
	svc := app.New(pool)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(box)
	svc.SetPublicURL("http://localhost:3000")
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	return handler, svc, loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.84")
}

type smtpCapture struct {
	mu      sync.Mutex
	auth    string
	message string
	reject  bool
}

func (s *smtpCapture) sawAuth() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Contains(strings.ToUpper(s.auth), "AUTH")
}

func (s *smtpCapture) body() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.message
}

func (s *smtpCapture) reset() {
	s.mu.Lock()
	s.auth, s.message = "", ""
	s.mu.Unlock()
}

func listenSMTP(t *testing.T) (*smtpCapture, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	cap := &smtpCapture{}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveSMTP(conn, cap)
		}
	}()
	return cap, ln.Addr().(*net.TCPAddr).Port
}

func serveSMTP(conn net.Conn, cap *smtpCapture) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	_, _ = fmt.Fprintf(conn, "220 localhost ESMTP\r\n")
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			_, _ = fmt.Fprintf(conn, "250-localhost\r\n250 AUTH PLAIN\r\n")
		case strings.HasPrefix(upper, "AUTH"):
			cap.mu.Lock()
			cap.auth = line
			cap.mu.Unlock()
			_, _ = fmt.Fprintf(conn, "235 ok\r\n")
		case strings.HasPrefix(upper, "MAIL"):
			_, _ = fmt.Fprintf(conn, "250 ok\r\n")
		case strings.HasPrefix(upper, "RCPT"):
			cap.mu.Lock()
			reject := cap.reject
			cap.mu.Unlock()
			if reject {
				_, _ = fmt.Fprintf(conn, "550 no such user\r\n")
				return
			}
			_, _ = fmt.Fprintf(conn, "250 ok\r\n")
		case strings.HasPrefix(upper, "DATA"):
			_, _ = fmt.Fprintf(conn, "354 go\r\n")
			var b strings.Builder
			for {
				part, err := reader.ReadString('\n')
				if err != nil {
					return
				}
				if part == ".\r\n" || part == ".\n" {
					break
				}
				b.WriteString(part)
			}
			cap.mu.Lock()
			cap.message = b.String()
			cap.mu.Unlock()
			_, _ = fmt.Fprintf(conn, "250 queued\r\n")
		case strings.HasPrefix(upper, "QUIT"):
			_, _ = fmt.Fprintf(conn, "221 bye\r\n")
			return
		default:
			_, _ = fmt.Fprintf(conn, "250 ok\r\n")
		}
	}
}
