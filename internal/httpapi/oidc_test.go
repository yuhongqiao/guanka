package httpapi

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/secret"
	"guanka/internal/store/storetest"
)

func TestOIDCLogin(t *testing.T) {
	fake := newFakeOIDC(t)
	handler, _, admin := adminHandler(t)
	account(t, handler, admin, "ada@shop.example", "Ada", "user")
	offID := createUser(t, handler, admin, "off@shop.example", "停")
	disabled := serve(handler, apiJSON(http.MethodPatch, "/api/users/"+offID, `{"status":"disabled"}`, admin))
	if disabled.Code != http.StatusOK {
		t.Fatalf("disable %d %s", disabled.Code, disabled.Body.String())
	}
	save := fmtOIDC(fake.URL(), true, false)
	if rec := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/oidc", save, admin)); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "shop-secret") || !strings.Contains(rec.Body.String(), `"clientSecretSet":true`) || !strings.Contains(rec.Body.String(), "/api/auth/oidc/callback") {
		t.Fatalf("save oidc %d %s", rec.Code, rec.Body.String())
	}
	kept := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/oidc", fmtOIDC(fake.URL(), false, false), admin))
	if kept.Code != http.StatusOK || !strings.Contains(kept.Body.String(), `"clientSecretSet":true`) {
		t.Fatalf("omit secret %d %s", kept.Code, kept.Body.String())
	}

	cookie, state, nonce, challenge, location := oidcStart(t, handler)
	if location.Query().Get("redirect_uri") != "http://localhost:3000/api/auth/oidc/callback" {
		t.Fatalf("redirect_uri = %s", location.Query().Get("redirect_uri"))
	}
	if location.Query().Get("code_challenge_method") != "S256" || challenge == "" || nonce == "" || state == "" {
		t.Fatalf("authorize = %s", location)
	}
	if !cookie.HttpOnly || cookie.Path != "/api/auth/oidc" {
		t.Fatalf("cookie = %+v", cookie)
	}

	fake.bind("ok", challenge, nonce, "ada@shop.example", "Ada", false)
	rec := oidcCallback(t, handler, cookie, "ok", state, "192.0.2.90")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/my" {
		t.Fatalf("success %d %s", rec.Code, rec.Header().Get("Location"))
	}
	session := cookieNamed(rec, "guanka_session")
	if session == nil {
		t.Fatal("no session")
	}
	me := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	me.AddCookie(session)
	got := serve(handler, me)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "ada@shop.example") {
		t.Fatalf("me %d %s", got.Code, got.Body.String())
	}

	cookie, _, _, _, _ = oidcStart(t, handler)
	rec = oidcCallback(t, handler, cookie, "ok", "not-the-state", "192.0.2.91")
	expectOIDC(t, rec, "OIDC_STATE_INVALID")

	cookie, state, _, challenge, _ = oidcStart(t, handler)
	fake.bind("nonce", challenge, "not-the-nonce", "ada@shop.example", "Ada", false)
	rec = oidcCallback(t, handler, cookie, "nonce", state, "192.0.2.92")
	expectOIDC(t, rec, "OIDC_NONCE_INVALID")

	cookie, state, nonce, challenge, _ = oidcStart(t, handler)
	fake.bind("issuer", challenge, nonce, "ada@shop.example", "Ada", true)
	rec = oidcCallback(t, handler, cookie, "issuer", state, "192.0.2.93")
	expectOIDC(t, rec, "OIDC_TOKEN_INVALID")

	cookie, state, nonce, challenge, _ = oidcStart(t, handler)
	fake.bind("domain", challenge, nonce, "ada@other.example", "Ada", false)
	rec = oidcCallback(t, handler, cookie, "domain", state, "192.0.2.94")
	expectOIDC(t, rec, "OIDC_DOMAIN_DENIED")

	cookie, state, nonce, challenge, _ = oidcStart(t, handler)
	fake.bind("missing", challenge, nonce, "new@shop.example", "新", false)
	rec = oidcCallback(t, handler, cookie, "missing", state, "192.0.2.95")
	expectOIDC(t, rec, "OIDC_USER_UNKNOWN")

	cookie, state, nonce, challenge, _ = oidcStart(t, handler)
	fake.bind("off", challenge, nonce, "off@shop.example", "停", false)
	rec = oidcCallback(t, handler, cookie, "off", state, "192.0.2.96")
	expectOIDC(t, rec, "OIDC_ACCOUNT_DISABLED")

	if rec := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/oidc", fmtOIDC(fake.URL(), false, true), admin)); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	cookie, state, nonce, challenge, _ = oidcStart(t, handler)
	fake.bind("fresh", challenge, nonce, "fresh@shop.example", "新同事", false)
	rec = oidcCallback(t, handler, cookie, "fresh", state, "192.0.2.97")
	if rec.Code != http.StatusFound {
		t.Fatalf("create %d %s", rec.Code, rec.Header().Get("Location"))
	}
	me = httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	me.AddCookie(cookieNamed(rec, "guanka_session"))
	got = serve(handler, me)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "fresh@shop.example") || strings.Contains(got.Body.String(), `"isAdmin":true`) {
		t.Fatalf("created %d %s", got.Code, got.Body.String())
	}
}

func TestOIDCVoidsInitialPassword(t *testing.T) {
	fake := newFakeOIDC(t)
	handler, _, admin := adminHandler(t)
	createUser(t, handler, admin, "new@shop.example", "新同事")
	stuck := loginCookie(t, handler, "new@shop.example", "correct-horse-2", "192.0.2.40")
	blocked := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	blocked.AddCookie(stuck)
	if rec := serve(handler, blocked); rec.Code != http.StatusForbidden || decodeError(t, rec).Code != "PASSWORD_CHANGE_REQUIRED" {
		t.Fatalf("before oidc %d %s", rec.Code, rec.Body.String())
	}
	account(t, handler, admin, "kept@shop.example", "可", "user")
	if rec := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/oidc", fmtOIDC(fake.URL(), true, false), admin)); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}

	cookie, state, nonce, challenge, _ := oidcStart(t, handler)
	fake.bind("fresh-flag", challenge, nonce, "new@shop.example", "新同事", false)
	rec := oidcCallback(t, handler, cookie, "fresh-flag", state, "192.0.2.41")
	if rec.Code != http.StatusFound {
		t.Fatalf("oidc %d %s", rec.Code, rec.Header().Get("Location"))
	}
	me := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	me.AddCookie(cookieNamed(rec, "guanka_session"))
	got := serve(handler, me)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "new@shop.example") || strings.Contains(got.Body.String(), `"mustChangePassword":true`) {
		t.Fatalf("me %d %s", got.Code, got.Body.String())
	}
	req := apiJSON(http.MethodPost, "/api/auth/login", `{"email":"new@shop.example","password":"correct-horse-2"}`, nil)
	req.RemoteAddr = "192.0.2.42:9"
	failed := serve(handler, req)
	if failed.Code != http.StatusUnauthorized || decodeError(t, failed).Code != "INVALID_CREDENTIALS" {
		t.Fatalf("old password %d %s", failed.Code, failed.Body.String())
	}

	cookie, state, nonce, challenge, _ = oidcStart(t, handler)
	fake.bind("kept", challenge, nonce, "kept@shop.example", "可", false)
	rec = oidcCallback(t, handler, cookie, "kept", state, "192.0.2.43")
	if rec.Code != http.StatusFound {
		t.Fatalf("kept oidc %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if loginCookie(t, handler, "kept@shop.example", "correct-horse-3", "192.0.2.44") == nil {
		t.Fatal("password login after oidc")
	}

	feed := serve(handler, apiJSON(http.MethodGet, "/api/activity", "", admin))
	if feed.Code != http.StatusOK || strings.Count(feed.Body.String(), `"action":"user.password_voided"`) != 1 || !strings.Contains(feed.Body.String(), "new@shop.example") || strings.Contains(feed.Body.String(), "correct-horse-2") {
		t.Fatalf("activity %d %s", feed.Code, feed.Body.String())
	}
}

func TestOIDCSecretUnreadableHidesTheButton(t *testing.T) {
	pool := storetest.Pool(t)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc := app.New(pool)
	svc.SetBox(box)
	svc.SetPublicURL("http://localhost:3000")
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	admin := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.50")
	fake := newFakeOIDC(t)
	saved := serve(handler, apiJSON(http.MethodPut, "/api/admin/settings/oidc", fmtOIDC(fake.URL(), true, false), admin))
	if saved.Code != http.StatusOK || strings.Contains(saved.Body.String(), `"secretUnreadable":true`) || strings.Contains(saved.Body.String(), "shop-secret") {
		t.Fatalf("save %d %s", saved.Code, saved.Body.String())
	}
	options := serve(handler, httptest.NewRequest(http.MethodGet, "/api/auth/options", nil))
	if options.Code != http.StatusOK || !strings.Contains(options.Body.String(), `"oidcEnabled":true`) {
		t.Fatalf("options %d %s", options.Code, options.Body.String())
	}

	other, err := secret.New(strings.Repeat("m", 32))
	if err != nil {
		t.Fatal(err)
	}
	second := app.New(pool)
	second.SetBox(other)
	second.SetPublicURL("http://localhost:3000")
	opened := New(Deps{Service: second, Config: config.Config{PublicURL: "http://localhost:3000"}})
	options = serve(opened, httptest.NewRequest(http.MethodGet, "/api/auth/options", nil))
	if options.Code != http.StatusOK || !strings.Contains(options.Body.String(), `"oidcEnabled":false`) {
		t.Fatalf("unreadable options %d %s", options.Code, options.Body.String())
	}
	view := serve(opened, apiJSON(http.MethodGet, "/api/admin/settings/oidc", "", admin))
	if view.Code != http.StatusOK || !strings.Contains(view.Body.String(), `"secretUnreadable":true`) || strings.Contains(view.Body.String(), "shop-secret") {
		t.Fatalf("unreadable settings %d %s", view.Code, view.Body.String())
	}
}

func TestOIDCNotConfigured(t *testing.T) {
	handler, _, _ := adminHandler(t)
	rec := serve(handler, httptest.NewRequest(http.MethodGet, "/api/auth/oidc/start", nil))
	expectOIDC(t, rec, "OIDC_NOT_CONFIGURED")
}

func oidcStart(t *testing.T, handler http.Handler) (*http.Cookie, string, string, string, *url.URL) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/start?redirect_uri=https://evil.example/steal", nil)
	req.RemoteAddr = "192.0.2.70:9"
	rec := serve(handler, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("start %d %s", rec.Code, rec.Body.String())
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	cookie := cookieNamed(rec, "guanka_oidc")
	if cookie == nil {
		t.Fatal("no oidc cookie")
	}
	q := loc.Query()
	return cookie, q.Get("state"), q.Get("nonce"), q.Get("code_challenge"), loc
}

func oidcCallback(t *testing.T, handler http.Handler, cookie *http.Cookie, code, state, ip string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/callback?code="+url.QueryEscape(code)+"&state="+url.QueryEscape(state), nil)
	req.AddCookie(cookie)
	req.RemoteAddr = ip + ":9"
	return serve(handler, req)
}

func expectOIDC(t *testing.T, rec *httptest.ResponseRecorder, code string) {
	t.Helper()
	if rec.Code != http.StatusFound || !strings.Contains(rec.Header().Get("Location"), "oidc="+code) {
		t.Fatalf("want %s, got %d %s body %s", code, rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if cookieNamed(rec, "guanka_session") != nil {
		t.Fatalf("%s set a session", code)
	}
}

func cookieNamed(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name && cookie.Value != "" {
			return cookie
		}
	}
	return nil
}

func fmtOIDC(issuer string, withSecret, auto bool) string {
	secret := ""
	if withSecret {
		secret = `,"clientSecret":"shop-secret"`
	}
	return fmt.Sprintf(`{"enabled":true,"issuer":%q,"clientId":"shop-client"%s,"buttonText":"用门店账号登录","emailDomains":["shop.example"],"autoCreate":%t}`, issuer, secret, auto)
}

func createUser(t *testing.T, handler http.Handler, admin *http.Cookie, email, name string) string {
	t.Helper()
	rec := serve(handler, apiJSON(http.MethodPost, "/api/users", fmt.Sprintf(`{"email":%q,"name":%q,"password":"correct-horse-2","globalRole":"user"}`, email, name), admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("create %s %d %s", email, rec.Code, rec.Body.String())
	}
	var body struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &body)
	return body.ID
}

type oidcGrant struct {
	challenge string
	nonce     string
	email     string
	name      string
	badIssuer bool
}

type fakeOIDC struct {
	url    string
	key    *rsa.PrivateKey
	mu     sync.Mutex
	grants map[string]oidcGrant
}

func newFakeOIDC(t *testing.T) *fakeOIDC {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeOIDC{key: key, grants: map[string]oidcGrant{}}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)
	fake.url = server.URL
	return fake
}

func (f *fakeOIDC) URL() string { return f.url }

func (f *fakeOIDC) bind(code, challenge, nonce, email, name string, badIssuer bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.grants[code] = oidcGrant{challenge: challenge, nonce: nonce, email: email, name: name, badIssuer: badIssuer}
}

func (f *fakeOIDC) serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		writeJSON(w, map[string]any{
			"issuer": f.url, "authorization_endpoint": f.url + "/authorize",
			"token_endpoint": f.url + "/token", "jwks_uri": f.url + "/keys",
			"response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
			"token_endpoint_auth_methods_supported": []string{"client_secret_post", "client_secret_basic"},
		})
	case "/keys":
		writeJSON(w, map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "test", "use": "sig", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(f.key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(f.key.E)).Bytes()),
		}}})
	case "/token":
		f.token(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeOIDC) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	secret := r.Form.Get("client_secret")
	if _, password, ok := r.BasicAuth(); ok && secret == "" {
		secret = password
	}
	if secret != "shop-secret" || r.Form.Get("redirect_uri") != "http://localhost:3000/api/auth/oidc/callback" {
		http.Error(w, "rejected", http.StatusBadRequest)
		return
	}
	sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
	f.mu.Lock()
	grant, ok := f.grants[r.Form.Get("code")]
	f.mu.Unlock()
	if !ok || base64.RawURLEncoding.EncodeToString(sum[:]) != grant.challenge {
		http.Error(w, "pkce", http.StatusBadRequest)
		return
	}
	iss := f.url
	if grant.badIssuer {
		iss = "https://evil.example"
	}
	now := time.Now()
	token := f.sign(map[string]any{
		"iss": iss, "sub": "person-1", "aud": "shop-client",
		"exp": now.Add(time.Hour).Unix(), "iat": now.Add(-time.Minute).Unix(),
		"nonce": grant.nonce, "email": grant.email, "email_verified": true, "name": grant.name,
	})
	writeJSON(w, map[string]any{"access_token": "access-token", "token_type": "Bearer", "id_token": token})
}

func (f *fakeOIDC) sign(claims map[string]any) string {
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": "test"})
	payload, _ := json.Marshal(claims)
	encoded := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	sum := sha256.Sum256([]byte(encoded))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, sum[:])
	if err != nil {
		return ""
	}
	return encoded + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func writeJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}
