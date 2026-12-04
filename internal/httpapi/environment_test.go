package httpapi

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/secret"
	"guanka/internal/store/storetest"
)

const testSecret = "north-test-password"

func TestEnvironmentHTTP(t *testing.T) {
	handler, cookie, pool, dir, _ := environmentShop(t)
	guest := memberCookie(t, handler, cookie, "guest@example.com", "访客", "guest", "192.0.2.141")
	business := memberCookie(t, handler, cookie, "lee@example.com", "业务", "business", "192.0.2.142")
	developer := memberCookie(t, handler, cookie, "dev@example.com", "开发", "developer", "192.0.2.143")

	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/environments", `{"name":"","purpose":"test"}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" {
		t.Fatalf("blank name %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/deployments?sort=later", "", cookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "query.sort") {
		t.Fatalf("deployment sort %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/environments", `{"name":"测试环境","purpose":"test","url":"https://test.example.com"}`, guest))
	if rec.Code != http.StatusForbidden || decodeError(t, rec).Code != "FORBIDDEN" {
		t.Fatalf("guest environment %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/environments", `{"name":"测试环境","purpose":"test","url":"javascript:alert(1)"}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "STATUS_NOT_ALLOWED" {
		t.Fatalf("javascript url %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/environments", `{"name":"测试环境","purpose":"test","url":"https://test.example.com","note":"用测试账号登录"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("create environment %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		ID         string `json:"id"`
		RowVersion int    `json:"rowVersion"`
	}
	mustJSON(t, rec.Body.Bytes(), &env)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/environments", `{"name":"测试环境","purpose":"test"}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "ALREADY_EXISTS" {
		t.Fatalf("duplicate name %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(`{"environmentId":%q,"commit":"","result":"success"}`, env.ID), cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" {
		t.Fatalf("blank commit %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(`{"environmentId":%q,"commit":"abc1234","result":"success","version":"v1.0"}`, env.ID), business))
	if rec.Code != http.StatusForbidden || decodeError(t, rec).Code != "FORBIDDEN" {
		t.Fatalf("business deploy %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(`{"environmentId":%q,"commit":"abc1234","result":"success","version":"v1.0","requirements":["REQ-999"]}`, env.ID), cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "STATUS_NOT_ALLOWED" {
		t.Fatalf("requirement outside the version %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(`{"environmentId":%q,"commit":"abc1234","result":"failed","version":"v1.0","requirements":[]}`, env.ID), developer))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"deployedCommit":"abc1234"`) {
		t.Fatalf("failed deploy %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/environments", "", cookie))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"deployedCommit":"abc1234"`) {
		t.Fatalf("failed deploy changed the pointer %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"lastResult":"failed"`) {
		t.Fatalf("last result %s", rec.Body.String())
	}

	body := fmt.Sprintf(`{"name":"","kind":"password","purpose":"test","secret":%q,"environmentId":%q}`, testSecret, env.ID)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/credentials", body, cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" {
		t.Fatalf("blank credential %d %s", rec.Code, rec.Body.String())
	}
	body = fmt.Sprintf(`{"name":"测试账号","kind":"password","purpose":"test","secret":%q,"environmentId":%q}`, testSecret, env.ID)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/credentials", body, developer))
	if rec.Code != http.StatusForbidden || decodeError(t, rec).Code != "FORBIDDEN" {
		t.Fatalf("developer credential %d %s", rec.Code, rec.Body.String())
	}
	body = fmt.Sprintf(`{"name":"生产账号","kind":"password","purpose":"production","allowAi":true,"secret":%q,"environmentId":%q}`, testSecret, env.ID)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/credentials", body, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "AI_READ_NOT_ALLOWED" {
		t.Fatalf("production ai %d %s", rec.Code, rec.Body.String())
	}
	body = fmt.Sprintf(`{"name":"测试账号","kind":"password","purpose":"test","allowAi":true,"secret":%q,"environmentId":%q}`, testSecret, env.ID)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/credentials", body, cookie))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), testSecret) {
		t.Fatalf("create credential %d %s", rec.Code, rec.Body.String())
	}
	var cred struct {
		ID         string `json:"id"`
		Storage    string `json:"storage"`
		RowVersion int    `json:"rowVersion"`
	}
	mustJSON(t, rec.Body.Bytes(), &cred)
	if cred.Storage != "text" || cred.ID == "" {
		t.Fatalf("credential %+v", cred)
	}
	assertCiphertext(t, pool, cred.ID, testSecret)

	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/credentials", "", guest))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), testSecret) || !strings.Contains(rec.Body.String(), "测试账号") {
		t.Fatalf("list credentials %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/credentials/not-an-id/reveal", `{}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad reveal %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/credentials/"+cred.ID+"/reveal", `{}`, developer))
	if rec.Code != http.StatusForbidden || decodeError(t, rec).Code != "FORBIDDEN" {
		t.Fatalf("developer reveal %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/credentials/"+cred.ID+"/reveal", `{}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), testSecret) {
		t.Fatalf("reveal %d %s", rec.Code, rec.Body.String())
	}

	me := serve(handler, apiJSON(http.MethodGet, "/api/auth/me", "", developer))
	var person struct {
		ID string `json:"id"`
	}
	mustJSON(t, me.Body.Bytes(), &person)
	rec = serve(handler, apiJSON(http.MethodPut, "/api/projects/shop/credentials/"+cred.ID+"/grants", `{"userIds":["not-an-id"]}`, cookie))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad grant %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPut, "/api/projects/shop/credentials/"+cred.ID+"/grants", fmt.Sprintf(`{"userIds":[%q]}`, person.ID), developer))
	if rec.Code != http.StatusForbidden || decodeError(t, rec).Code != "FORBIDDEN" {
		t.Fatalf("developer grant %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPut, "/api/projects/shop/credentials/"+cred.ID+"/grants", `{"userIds":["00000000-0000-4000-8000-000000000099"]}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "STATUS_NOT_ALLOWED" {
		t.Fatalf("outsider grant %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPut, "/api/projects/shop/credentials/"+cred.ID+"/grants", fmt.Sprintf(`{"userIds":[%q,%q]}`, person.ID, person.ID), cookie))
	if rec.Code != http.StatusOK || strings.Count(rec.Body.String(), person.ID) != 1 {
		t.Fatalf("grant %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/credentials/"+cred.ID+"/reveal", `{}`, developer))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), testSecret) {
		t.Fatalf("granted reveal %d %s", rec.Code, rec.Body.String())
	}

	fileBody := fmt.Sprintf(`{"name":"测试证书","kind":"certificate","purpose":"test","fileName":"cert.pem","file":"%s","environmentId":%q}`, "bm9ydGgtY2VydA==", env.ID)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/credentials", fileBody, cookie))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "north-cert") {
		t.Fatalf("file credential %d %s", rec.Code, rec.Body.String())
	}
	var fileCred struct {
		ID       string `json:"id"`
		Storage  string `json:"storage"`
		FileName string `json:"fileName"`
	}
	mustJSON(t, rec.Body.Bytes(), &fileCred)
	if fileCred.Storage != "file" || fileCred.FileName != "cert.pem" {
		t.Fatalf("file meta %+v", fileCred)
	}
	var hash string
	if err := pool.QueryRow(t.Context(), `SELECT file_hash FROM credential WHERE id = $1`, fileCred.ID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(filepath.Join(dir, hash[:2], hash))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, []byte("north-cert")) {
		t.Fatal("plaintext file on disk")
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/credentials/"+fileCred.ID+"/reveal", `{}`, cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "bm9ydGgtY2VydA==") {
		t.Fatalf("reveal file %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/activity?limit=200", "", cookie))
	activity := rec.Body.String()
	for _, action := range []string{"environment.created", "deployment.recorded", "credential.created", "credential.revealed"} {
		if rec.Code != http.StatusOK || !strings.Contains(activity, action) {
			t.Fatalf("activity %s %d %s", action, rec.Code, activity)
		}
	}
	if strings.Contains(activity, testSecret) || strings.Contains(activity, "north-cert") {
		t.Fatalf("activity kept a secret %s", activity)
	}
}

func TestEnvironmentReleaseFlow(t *testing.T) {
	handler, cookie, _, _, svc := environmentShop(t)
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 1, 12, 59, 0, 0, loc)
	svc.SetNow(func() time.Time { return now })
	me := serve(handler, apiJSON(http.MethodGet, "/api/auth/me", "", cookie))
	var user struct {
		ID string `json:"id"`
	}
	mustJSON(t, me.Body.Bytes(), &user)
	phases := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/phases", "", cookie))
	var configs []struct {
		Phase    string `json:"phase"`
		PassRule string `json:"passRule"`
	}
	mustJSON(t, phases.Body.Bytes(), &configs)
	for _, cfg := range configs {
		body := fmt.Sprintf(`{"passRule":%q,"criteria":[],"approverIds":[%q]}`, cfg.PassRule, user.ID)
		rec := serve(handler, apiJSON(http.MethodPut, "/api/projects/shop/phases/"+cfg.Phase, body, cookie))
		if rec.Code != http.StatusOK {
			t.Fatalf("phase %s %d %s", cfg.Phase, rec.Code, rec.Body.String())
		}
	}
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements", `{"name":"还没开发完","version":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("second requirement %d %s", rec.Code, rec.Body.String())
	}
	for _, phase := range []string{"requirement", "prototype", "design", "development"} {
		if phase != "requirement" {
			rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/"+phase+"/start", `{}`, cookie))
			if rec.Code != http.StatusOK {
				t.Fatalf("start %s %d %s", phase, rec.Code, rec.Body.String())
			}
		}
		rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews", fmt.Sprintf(`{"version":"v1.0","phase":%q,"selfCheck":"已自查","items":[{"requirement":"REQ-001"}]}`, phase), cookie))
		if rec.Code != http.StatusOK {
			t.Fatalf("review %s %d %s", phase, rec.Code, rec.Body.String())
		}
		var review struct {
			ID string `json:"id"`
		}
		mustJSON(t, rec.Body.Bytes(), &review)
		rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews/"+review.ID+"/votes", `{"conclusion":"pass"}`, cookie))
		if rec.Code != http.StatusOK {
			t.Fatalf("vote %s %d %s", phase, rec.Code, rec.Body.String())
		}
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/environments", `{"name":"测试环境","purpose":"test","url":"https://test.example.com"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("test env %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &env)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(`{"environmentId":%q,"version":"v1.0","commit":"too-soon","result":"success","deployedAt":"2099-01-01T00:00"}`, env.ID), cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "STATUS_NOT_ALLOWED" {
		t.Fatalf("future release %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(`{"environmentId":%q,"version":"v1.0","commit":"bad-time","result":"success","deployedAt":"later"}`, env.ID), cookie))
	if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec).Code != "VALIDATION_FAILED" {
		t.Fatalf("bad release time %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(`{"environmentId":%q,"version":"v1.0","commit":"abc1234","result":"success"}`, env.ID), cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "REQ-001") || strings.Contains(rec.Body.String(), "REQ-002") || !strings.Contains(rec.Body.String(), "2026-12-01T12:59:00+08:00") {
		t.Fatalf("default requirements %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements/REQ-001", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "测试环境") || !strings.Contains(rec.Body.String(), "2026-12-01T12:59:00+08:00") {
		t.Fatalf("requirement deployed %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/versions/v1.0/delivery", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "2026-12-01 12:59") || strings.Contains(rec.Body.String(), "04:59") {
		t.Fatalf("delivery clock %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/requirements/REQ-002", "", cookie))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "测试环境") {
		t.Fatalf("other requirement %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/board?version=v1.0", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "abc1234") {
		t.Fatalf("board %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/testing/start", `{}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("start testing %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/cases", `{"title":"能看余额","requirement":"REQ-001","precondition":"已登录","steps":[{"action":"打开首页","expected":"看到余额"}]}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("case %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs", `{"name":"发布前","version":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("run %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/cases", `{"cases":["C-1"]}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("add case %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/results", `{"items":[{"case":"C-1","result":"pass"}]}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("result %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/test-runs/TR-1/complete", `{}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("complete run %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews", `{"version":"v1.0","phase":"testing","selfCheck":"已自查","items":[{"requirement":"REQ-001"}]}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("testing review %d %s", rec.Code, rec.Body.String())
	}
	var testing struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &testing)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews/"+testing.ID+"/votes", `{"conclusion":"pass"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("testing vote %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/release/start", `{}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("start release %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/environments", `{"name":"生产环境","purpose":"production","url":"https://shop.example.com"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("prod env %d %s", rec.Code, rec.Body.String())
	}
	var prod struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &prod)
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(`{"environmentId":%q,"version":"v1.0","commit":"def5678","result":"success","requirements":["REQ-001"],"deployedAt":"2026-11-27T09:30"}`, prod.ID), cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "2026-11-27T09:30:00+08:00") {
		t.Fatalf("prod deploy %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/reviews", `{"version":"v1.0","phase":"release","selfCheck":"已上线","items":[{"requirement":"REQ-001"}]}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("release review %d %s", rec.Code, rec.Body.String())
	}
	var release struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &release)
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/reviews/"+release.ID, "", cookie))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "生产环境") || !strings.Contains(body, "def5678") || !strings.Contains(body, "2026-11-27T09:30:00+08:00") {
		t.Fatalf("release deployments %d %s", rec.Code, body)
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/board?version=v1.0", "", cookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "2026-11-27T09:30:00+08:00") || strings.Contains(rec.Body.String(), "04:59") {
		t.Fatalf("board occurrence %d %s", rec.Code, rec.Body.String())
	}
}

func TestProductionReleaseDefaultsToTesting(t *testing.T) {
	handler, cookie, _, _, _ := environmentShop(t)
	me := serve(handler, apiJSON(http.MethodGet, "/api/auth/me", "", cookie))
	var user struct {
		ID string `json:"id"`
	}
	mustJSON(t, me.Body.Bytes(), &user)
	var configs []struct {
		Phase    string `json:"phase"`
		PassRule string `json:"passRule"`
	}
	mustJSON(t, callOK(t, handler, cookie, http.MethodGet, "/api/projects/shop/phases", ""), &configs)
	for _, cfg := range configs {
		body := fmt.Sprintf(`{"passRule":%q,"criteria":[],"approverIds":[%q]}`, cfg.PassRule, user.ID)
		callOK(t, handler, cookie, http.MethodPut, "/api/projects/shop/phases/"+cfg.Phase, body)
	}
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements", `{"name":"测试被挡住","version":"v1.0"}`)
	for _, phase := range []string{"requirement", "prototype", "design", "development"} {
		if phase != "requirement" {
			callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/"+phase+"/start", `{}`)
			callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements/REQ-002/phases/"+phase+"/start", `{}`)
		}
		review := callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/reviews", fmt.Sprintf(
			`{"version":"v1.0","phase":%q,"selfCheck":"已自查","items":[{"requirement":"REQ-001"},{"requirement":"REQ-002"}]}`, phase))
		var opened struct {
			ID string `json:"id"`
		}
		mustJSON(t, review, &opened)
		callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/reviews/"+opened.ID+"/votes", `{"conclusion":"pass"}`)
	}
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/testing/start", `{}`)
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements/REQ-002/phases/testing/start", `{}`)
	review := callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/reviews", `{"version":"v1.0","phase":"testing","selfCheck":"已自查","items":[{"requirement":"REQ-001"}]}`)
	var testing struct {
		ID string `json:"id"`
	}
	mustJSON(t, review, &testing)
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/reviews/"+testing.ID+"/votes", `{"conclusion":"pass"}`)
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/blockers", `{"summary":"测试环境没账号","waitingOn":"对方","requirements":["REQ-002"]}`)
	if phaseStatusOf(t, callOK(t, handler, cookie, http.MethodGet, "/api/projects/shop/requirements/REQ-002", ""), "testing") != "blocked" {
		t.Fatal("REQ-002 testing was not blocked")
	}

	testEnv := decodeID(t, callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/environments", `{"name":"测试环境","purpose":"test","url":"https://test.example.com"}`))
	prodEnv := decodeID(t, callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/environments", `{"name":"生产环境","purpose":"production","url":"https://shop.example.com"}`))
	testRelease := string(callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(
		`{"environmentId":%q,"version":"v1.0","commit":"test1","result":"success"}`, testEnv)))
	if !strings.Contains(testRelease, "REQ-001") || !strings.Contains(testRelease, "REQ-002") {
		t.Fatalf("test release %s", testRelease)
	}
	prodRelease := string(callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/deployments", fmt.Sprintf(
		`{"environmentId":%q,"version":"v1.0","commit":"prod1","result":"success"}`, prodEnv)))
	if !strings.Contains(prodRelease, "REQ-001") || strings.Contains(prodRelease, "REQ-002") {
		t.Fatalf("production release %s", prodRelease)
	}
}

func environmentShop(t *testing.T) (http.Handler, *http.Cookie, *pgxpool.Pool, string, *app.Service) {
	t.Helper()
	pool := storetest.Pool(t)
	svc := app.New(pool)
	box, err := secret.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetBox(box)
	dir := t.TempDir()
	svc.SetFiles(dir, 1<<20)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	cookie := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.140")
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("project %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/versions", `{"code":"v1.0","scope":"首版"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("version %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/requirements", `{"name":"银行卡收款","version":"v1.0"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("requirement %d %s", rec.Code, rec.Body.String())
	}
	return handler, cookie, pool, dir, svc
}

func assertCiphertext(t *testing.T, pool *pgxpool.Pool, id, plain string) {
	t.Helper()
	var stored []byte
	if err := pool.QueryRow(t.Context(), `SELECT secret FROM credential WHERE id = $1`, id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, []byte(plain)) || len(stored) == 0 {
		t.Fatal("secret column is not ciphertext")
	}
}
