package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestVersionCloseRefusesUnfinished(t *testing.T) {
	handler, cookie := caseShop(t)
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
		callOK(t, handler, cookie, http.MethodPut, "/api/projects/shop/phases/"+cfg.Phase,
			fmt.Sprintf(`{"passRule":%q,"criteria":[],"approverIds":[%q]}`, cfg.PassRule, user.ID))
	}
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/versions", `{"code":"v2.0","scope":"下一版"}`)
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/versions", `{"code":"v3.0","scope":"上线版"}`)

	review := callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/reviews",
		`{"version":"v1.0","phase":"requirement","selfCheck":"已自查","items":[{"requirement":"REQ-001"}]}`)
	var opened struct {
		ID string `json:"id"`
	}
	mustJSON(t, review, &opened)
	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/reviews/"+opened.ID+"/votes", `{"conclusion":"pass"}`)
	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/blockers", `{"summary":"原型还没给","waitingOn":"甲方","requirements":["REQ-001"]}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("blocker %d %s", rec.Code, rec.Body.String())
	}
	var blocker struct {
		ID string `json:"id"`
	}
	mustJSON(t, rec.Body.Bytes(), &blocker)

	rec = serve(handler, apiJSON(http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"status":"closed"}`, cookie))
	refused := decodeError(t, rec)
	if rec.Code != http.StatusConflict || refused.Code != "VERSION_HAS_UNFINISHED" || !strings.Contains(refused.Message, "REQ-001 prototype blocked") {
		t.Fatalf("close %d %s", rec.Code, rec.Body.String())
	}
	detail := map[string]string{}
	for _, item := range refused.Details {
		detail[item.Location] = item.Message
	}
	if detail["REQ-001"] != "退货|prototype|blocked" {
		t.Fatalf("details %+v", refused.Details)
	}

	delivery := string(callOK(t, handler, cookie, http.MethodGet, "/api/projects/shop/versions/v1.0/delivery", ""))
	if !strings.Contains(delivery, `"openRequirements"`) || !strings.Contains(delivery, `"code":"REQ-001"`) || !strings.Contains(delivery, `"phase":"prototype"`) || !strings.Contains(delivery, `"status":"blocked"`) {
		t.Fatalf("delivery json %s", delivery)
	}
	html := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=html", "", cookie))
	csv := serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/versions/v1.0/delivery?format=csv", "", cookie))
	for _, body := range []string{html.Body.String(), csv.Body.String()} {
		if !strings.Contains(body, "还没做完 REQ-001 退货（原型 阻塞）") {
			t.Fatalf("leftover export %s", body)
		}
	}

	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements/batch-move",
		`{"codes":["REQ-001"],"version":"v2.0","reason":"改排到下一版"}`)
	changes := string(callOK(t, handler, cookie, http.MethodGet, "/api/projects/shop/versions/v1.0/plan-changes", ""))
	if !strings.Contains(changes, `"kind":"scope"`) || !strings.Contains(changes, "改排到下一版") || !strings.Contains(changes, "REQ-001") {
		t.Fatalf("plan changes %s", changes)
	}
	closed := callOK(t, handler, cookie, http.MethodPatch, "/api/projects/shop/versions/v1.0", `{"status":"closed"}`)
	if !strings.Contains(string(closed), `"status":"closed"`) {
		t.Fatalf("closed %s", closed)
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/sprints", `{"version":"v1.0","name":"关掉以后"}`, cookie))
	if rec.Code != http.StatusConflict || decodeError(t, rec).Code != "VERSION_CLOSED" {
		t.Fatalf("sprint on a closed version %d %s", rec.Code, rec.Body.String())
	}

	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/blockers/"+blocker.ID+"/clear", `{}`)
	raw := callOK(t, handler, cookie, http.MethodGet, "/api/projects/shop/requirements/REQ-001", "")
	for _, phase := range []string{"prototype", "design", "development", "testing", "release"} {
		raw = callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements/REQ-001/phases/"+phase+"/skip",
			fmt.Sprintf(`{"rowVersion":%d,"reason":"这版不做"}`, phaseVersion(t, raw, phase)))
	}
	skipped := callOK(t, handler, cookie, http.MethodPatch, "/api/projects/shop/versions/v2.0", `{"status":"closed"}`)
	if !strings.Contains(string(skipped), `"status":"closed"`) {
		t.Fatalf("skipped close %s", skipped)
	}

	callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements", `{"name":"全部上线","version":"v3.0"}`)
	for _, phase := range []string{"requirement", "prototype", "design", "development", "testing", "release"} {
		if phase != "requirement" {
			callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/requirements/REQ-002/phases/"+phase+"/start", `{}`)
		}
		opened := callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/reviews", fmt.Sprintf(
			`{"version":"v3.0","phase":%q,"selfCheck":"已自查","items":[{"requirement":"REQ-002"}]}`, phase))
		var row struct {
			ID string `json:"id"`
		}
		mustJSON(t, opened, &row)
		callOK(t, handler, cookie, http.MethodPost, "/api/projects/shop/reviews/"+row.ID+"/votes", `{"conclusion":"pass"}`)
	}
	released := callOK(t, handler, cookie, http.MethodPatch, "/api/projects/shop/versions/v3.0", `{"status":"closed"}`)
	if !strings.Contains(string(released), `"status":"closed"`) {
		t.Fatalf("released close %s", released)
	}
}
