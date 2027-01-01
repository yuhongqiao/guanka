package httpapi

import (
	"fmt"
	"net/http"
	"testing"

	"guanka/internal/app"
)

func TestWorkbenchFixCycles(t *testing.T) {
	h, qa := shopHandler(t, "192.0.2.85")
	dev := account(t, h, qa, "worker@example.com", "工匠", "user")
	const base = "/api/projects/shop"
	const bug = base + "/bugs/BUG-1"
	post := func(who *http.Cookie, path, data string) []byte {
		t.Helper()
		return callOK(t, h, who, "POST", path, data)
	}
	list := func(who *http.Cookie, kind string) []app.WorkItem {
		t.Helper()
		var result app.Desk
		mustJSON(t, callOK(t, h, who, "GET", "/api/my?kind="+kind, ""), &result)
		var items []app.WorkItem
		for _, g := range result.Groups {
			items = append(items, g.Items...)
		}
		return items
	}
	check := func(who *http.Cookie, want string) {
		t.Helper()
		rows := list(who, "todos")
		if want == "" && len(rows) == 0 {
			return
		}
		if len(rows) != 1 || rows[0].Code != "BUG-1" || rows[0].Status != want {
			t.Fatalf("want %q, got %+v", want, rows)
		}
	}
	post(qa, base+"/members", `{"email":"worker@example.com","role":"developer"}`)
	testEnv := decodeID(t, post(qa, base+"/environments", `{"name":"QA","purpose":"test"}`))
	devEnv := decodeID(t, post(qa, base+"/environments", `{"name":"Dev","purpose":"development"}`))
	uatEnv := decodeID(t, post(qa, base+"/environments", `{"name":"UAT","purpose":"acceptance"}`))
	release := func(env, result string, version int) {
		post(dev, base+"/deployments", fmt.Sprintf(`{"environmentId":%q,"result":%q,"bugs":[{"code":"BUG-1","rowVersion":%d}]}`, env, result, version))
	}
	worker := meID(t, h, dev)
	post(qa, base+"/bugs", fmt.Sprintf(`{"title":"找零异常","userId":%q}`, worker))
	check(dev, "active")
	check(qa, "")
	// Project and search filters scope the counters. Category only filters the list.
	for filter, want := range map[string]int{"project=elsewhere": 0, "q=absent": 0, "category=task&q=找零": 1} {
		var desk app.Desk
		mustJSON(t, callOK(t, h, dev, "GET", "/api/my?kind=todos&"+filter, ""), &desk)
		if desk.Total != 0 || desk.Counts.Todos != want || desk.Counts.Bugs != want || len(desk.Projects) != 1 || desk.Projects[0].MyTodoCount != 1 {
			t.Fatalf("scope %s: %+v", filter, desk)
		}
	}
	post(qa, bug+"/assign", fmt.Sprintf(`{"userId":%q,"rowVersion":1}`, worker))
	check(dev, "active")
	post(dev, bug+"/resolve", `{"resolution":"fixed","rowVersion":1}`)
	if rows := list(qa, "created"); len(rows) != 1 || rows[0].Handler != "工匠" || rows[0].Status != "release" || rows[0].Environment != "" {
		t.Fatalf("unpublished fix: %+v", rows)
	}
	check(dev, "release")
	check(qa, "")
	release(testEnv, "failed", 2)
	release(devEnv, "success", 3)
	check(dev, "release")
	check(qa, "")
	release(testEnv, "success", 4)
	check(dev, "")
	check(qa, "verify")
	var inbox app.Inbox
	mustJSON(t, callOK(t, h, qa, "GET", "/api/notifications", ""), &inbox)
	if len(inbox.Items) == 0 || inbox.Items[0].Event != "bug.verifiable" {
		t.Fatalf("missing verification notice: %+v", inbox)
	}
	post(qa, "/api/notifications/read", `{"id":"all"}`)
	check(qa, "verify")
	release(uatEnv, "success", 5)
	release(testEnv, "rolled_back", 6)
	if rows := list(qa, "todos"); len(rows) != 1 || rows[0].Environment != "UAT" {
		t.Fatalf("partial rollback: %+v", rows)
	}
	if rows := list(dev, "done"); len(rows) != 1 || rows[0].Handler != "ada" || rows[0].Status != "verify" || rows[0].Environment != "UAT" || rows[0].Outcome != "bug.resolved" {
		t.Fatalf("current handler vs my last action: %+v", rows)
	}
	mustJSON(t, callOK(t, h, qa, "GET", "/api/notifications", ""), &inbox)
	if inbox.Unread != 0 {
		t.Fatalf("still verifiable, duplicate notice: %+v", inbox)
	}
	release(uatEnv, "rolled_back", 7)
	check(dev, "release")
	check(qa, "")
	release(testEnv, "success", 8)
	post(qa, bug+"/reactivate", `{"reason":"复测未通过","rowVersion":9}`)
	check(dev, "active")
	check(qa, "")
	post(dev, bug+"/resolve", `{"resolution":"fixed","rowVersion":10}`)
	check(dev, "release")
	release(testEnv, "success", 11)
	check(qa, "verify")
	post(qa, bug+"/close", `{"rowVersion":12}`)
	check(qa, "")
	check(dev, "")
	if rows := list(dev, "done"); len(rows) != 1 || rows[0].Count != 2 || rows[0].Status != "closed" || rows[0].Handler != "" {
		t.Fatalf("one history row per original: %+v", rows)
	}
	if len(list(qa, "created")) != 1 || len(list(dev, "created")) != 0 || len(list(dev, "done&q=absent")) != 0 {
		t.Fatal("personal history mixed")
	}
	post(qa, base+"/bugs", `{"title":"无需修改"}`)
	post(dev, base+"/bugs/BUG-2/resolve", `{"resolution":"by_design","rowVersion":1}`)
	if rows := list(qa, "bugs"); len(rows) != 1 || rows[0].Status != "confirm" {
		t.Fatalf("non-fix should not require release: %+v", rows)
	}
	if rows := list(qa, "created&limit=1&offset=1&category=bug"); len(rows) != 1 || rows[0].Code != "BUG-1" {
		t.Fatalf("created page: %+v", rows)
	}
	var past app.Desk
	mustJSON(t, callOK(t, h, qa, "GET", "/api/my?kind=created&limit=1&offset=2", ""), &past)
	if len(past.Groups) != 0 || past.Total != 2 {
		t.Fatalf("out-of-range history lost total: %+v", past)
	}
	expectStatus(t, h, qa, "DELETE", base+"/bugs/BUG-2?rowVersion=2", "{}", 204)
	if len(list(qa, "bugs")) != 0 || len(list(qa, "created")) != 1 {
		t.Fatal("deleted item still visible")
	}
	expectStatus(t, h, qa, "GET", "/api/my?kind=done&limit=201", "", 422)
	expectStatus(t, h, qa, "GET", "/api/my?kind=todos&category=other", "", 422)
}
