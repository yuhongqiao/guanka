package httpapi

import (
	"fmt"
	"net/http"
	"testing"

	"guanka/internal/app"
)

func TestMemberIntakeAPI(t *testing.T) {
	h, admin := deskAdmin(t)
	const post = http.MethodPost
	const base = "/api/projects/shop"
	callOK(t, h, admin, post, "/api/projects", `{"code":"shop","name":"店铺"}`)
	manager := account(t, h, admin, "pm@example.com", "经理", "user")
	callOK(t, h, admin, post, base+"/members", `{"email":"pm@example.com","role":"manager"}`)
	dev := account(t, h, admin, "dev@example.com", "开发", "user")
	callOK(t, h, admin, post, base+"/members", `{"email":"dev@example.com","role":"developer"}`)
	var agent app.CreatedAgent
	mustJSON(t, callOK(t, h, admin, post, base+"/agents", `{"name":"助手"}`), &agent)
	grants := base + "/agents/" + agent.Agent.ID.String() + "/grants"
	expectStatus(t, h, manager, http.MethodPatch, grants, `{"createUsers":true}`, 403)
	expectStatus(t, h, dev, http.MethodPatch, grants, `{"addMembers":true}`, 403)
	expectStatus(t, h, admin, http.MethodPatch, grants, `{}`, 422)
	expectStatus(t, h, dev, http.MethodPatch, grants, `{"cancelTasks":true}`, 403)
	expectStatus(t, h, dev, http.MethodPatch, grants, `{"closeBugs":true}`, 403)
	expectStatus(t, h, dev, http.MethodPatch, grants, `{"importBugs":true}`, 403)
	callOK(t, h, manager, http.MethodPatch, grants, `{"importBugs":true}`)
	expectStatus(t, h, manager, http.MethodPatch, grants, `{"closeBugs":"yes"}`, 422)
	callOK(t, h, manager, http.MethodPatch, grants, `{"cancelTasks":true,"closeBugs":true}`)
	callOK(t, h, manager, http.MethodPatch, grants, `{"closeBugs":false}`)
	callOK(t, h, admin, http.MethodPatch, grants, `{"createUsers":true}`)
	callOK(t, h, manager, http.MethodPatch, grants, `{"addMembers":true}`)
	var result app.Page[app.AIAgent]
	mustJSON(t, callOK(t, h, admin, "GET", base+"/agents", ""), &result)
	if len(result.Items) != 1 || !result.Items[0].Grants.AddMembers || !result.Items[0].Grants.CreateUsers || !result.Items[0].Grants.CancelTasks || result.Items[0].Grants.CloseBugs || !result.Items[0].Grants.ImportBugs {
		t.Fatal("grants not independent")
	}
	for _, key := range []string{"disableUsers", "editUsers", "deleteDepartments", "editDepartments"} {
		expectStatus(t, h, manager, http.MethodPatch, grants, fmt.Sprintf(`{"%s":true,"deleteBugs":true}`, key), 403)
	}
	expectStatus(t, h, dev, http.MethodPatch, grants, `{"deleteBugModules":true}`, 403)
	expectStatus(t, h, admin, http.MethodPatch, grants, `{"deleteDepartments":"yes"}`, 422)
	callOK(t, h, admin, http.MethodPatch, grants, `{"disableUsers":true}`)
	callOK(t, h, manager, http.MethodPatch, grants, `{"deleteBugModules":true,"deleteAttachments":true}`)
	callOK(t, h, manager, http.MethodPatch, grants, `{"deleteAttachments":false}`)
	mustJSON(t, callOK(t, h, admin, "GET", base+"/agents", ""), &result)
	if g := result.Items[0].Grants; !g.DisableUsers || !g.DeleteBugModules || g.DeleteAttachments || g.DeleteBugs || !g.ImportBugs || !g.CreateUsers || g.DeleteDepartments {
		t.Fatalf("patch leaked across grant scopes: %+v", g)
	}
	if live := result.Items[0].EffectiveGrants; live == nil || *live != *result.Items[0].Grants {
		t.Fatalf("live grants missing or incorrect: %+v", live)
	}
	const members = base + "/members/"
	const sheet = `{"defaultRole":"guest","text":"姓名,邮箱,部门,角色\n李梅\tmei@example.com\t\t测试\n\"Chen, Tom\",tom@example.com,,开发\n开发,dev@example.com\n小美,broken"}`
	expectStatus(t, h, dev, post, members+"preview", sheet, 403)
	expectStatus(t, h, admin, post, members+"preview", `{"defaultRole":"manager","text":"name,email"}`, 422)
	var plan app.MemberImport
	mustJSON(t, callOK(t, h, manager, post, members+"preview", sheet), &plan)
	if plan.Count != 0 || plan.Items[0].Action != "missing" {
		t.Fatalf("manager created users %+v", plan)
	}
	mustJSON(t, callOK(t, h, admin, post, members+"preview", sheet), &plan)
	if len(plan.Items) != 4 || plan.Count != 2 || plan.Items[0].Role != "tester" || plan.Items[1].Name != "Chen, Tom" || plan.Items[2].Action != "member" || plan.Items[3].Action != "invalid_email" {
		t.Fatalf("plan %+v", plan)
	}
	body := fmt.Sprintf(`{"previewId":%q}`, plan.PreviewID)
	expectStatus(t, h, dev, post, members+"import", body, 403)
	callOK(t, h, admin, post, members+"import", body)
	expectStatus(t, h, admin, post, members+"import", body, 409)
	expectStatus(t, h, dev, "GET", members+"setup", "", 403)
	var tasks app.MemberSetup
	mustJSON(t, callOK(t, h, manager, "GET", members+"setup", ""), &tasks)
	if len(tasks.Initial) != 0 {
		t.Fatal("manager saw credential handoff")
	}
	mustJSON(t, callOK(t, h, admin, "GET", members+"setup", ""), &tasks)
	if len(tasks.Initial) != 2 {
		t.Fatal("missing initial accounts")
	}
	ids := fmt.Sprintf(`{"ids":[%q]}`, tasks.Initial[0].ID)
	expectStatus(t, h, manager, post, members+"initial-passwords", ids, 403)
	rec := serve(h, apiJSON(post, members+"initial-passwords", ids, admin))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("handoff %d", rec.Code)
	}
	expectStatus(t, h, admin, post, members+"initial-passwords", ids, 409)
	expectStatus(t, h, admin, post, members+"requests/invalid", `{"approve":true}`, 422)
	expectStatus(t, h, dev, post, members+"requests/"+agent.Agent.ID.String(), `{"approve":true}`, 403)
}
