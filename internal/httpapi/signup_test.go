package httpapi

import (
	"strings"
	"testing"

	"guanka/internal/app"
)

func TestUsernameSignupSignsInImmediately(t *testing.T) {
	h, _, admin := adminHandler(t)
	account(t, h, admin, "team@example.com", "成员", "user")
	callOK(t, h, admin, "PUT", "/api/admin/settings/signup", `{"allowSignup":true,"emailDomains":[]}`)
	const register = "/api/auth/register"
	const apply = `{"name":"林夏","username":" Lin.XIA ","password":"correct-horse-9"}`
	const login = `{"username":"LIN.xia","password":"correct-horse-9"}`
	expectStatus(t, h, nil, "POST", register, `{"name":"林夏","password":"correct-horse-9"}`, 422)
	expectStatus(t, h, nil, "POST", register, `{"name":"林夏","username":"bad name","password":"correct-horse-9"}`, 422)
	expectStatus(t, h, nil, "POST", register, `{"name":"林夏","username":"lin","email":"team@example.com","password":"correct-horse-9"}`, 409)
	rec := serve(h, apiJSON("POST", register, apply, nil))
	var u app.User
	mustJSON(t, rec.Body.Bytes(), &u)
	if rec.Code != 200 || len(rec.Result().Cookies()) != 1 || u.IsAdmin || u.Email != "" || u.EmailNotify || u.MustChangePassword || u.GlobalRole != "user" || u.Username != "lin.xia" {
		t.Fatalf("signup: %#v", u)
	}
	var me app.User
	mustJSON(t, callOK(t, h, rec.Result().Cookies()[0], "GET", "/api/auth/me", ""), &me)
	if me.Username != u.Username {
		t.Fatal("session lost username")
	}
	callOK(t, h, nil, "POST", "/api/auth/login", login)
	expectStatus(t, h, nil, "POST", register, strings.Replace(apply, "Lin.XIA", "lin.xia", 1), 409)
	var members app.Page[app.User]
	mustJSON(t, callOK(t, h, admin, "GET", "/api/users?q=LIN.X", ""), &members)
	if members.Total != 1 || members.Items[0].ID != u.ID {
		t.Fatal("username search")
	}
	expectStatus(t, h, admin, "POST", "/api/users", apply, 409)
	callOK(t, h, admin, "POST", "/api/projects", `{"code":"shop","name":"青禾"}`)
	callOK(t, h, admin, "POST", "/api/projects/shop/members", `{"username":"Lin.Xia","role":"developer"}`)
}

func TestUsernameOnlyCreationAndImport(t *testing.T) {
	h, admin := deskAdmin(t)
	const create = "/api/users"
	callOK(t, h, admin, "POST", create, `{"name":"林","username":"lin","password":"correct-horse-1"}`)
	callOK(t, h, admin, "POST", create, `{"name":"梅","username":"mei","email":"mei@example.com","password":"correct-horse-2"}`)
	callOK(t, h, nil, "POST", "/api/auth/login", `{"username":"MEI","password":"correct-horse-2"}`)
	loginCookie(t, h, "mei@example.com", "correct-horse-2", "192.0.2.132")
	expectStatus(t, h, admin, "POST", create, `{"name":"李","password":"correct-horse-1"}`, 422)
	callOK(t, h, admin, "POST", create+"/batch", `{"text":"姓名,登录名,邮箱,部门\n小叶,ye01,,","password":"correct-horse-2"}`)
	callOK(t, h, nil, "POST", "/api/auth/login", `{"username":"ye01","password":"correct-horse-2"}`)
	callOK(t, h, admin, "POST", "/api/projects", `{"code":"shop","name":"店铺"}`)
	var plan app.MemberImport
	mustJSON(t, callOK(t, h, admin, "POST", "/api/projects/shop/members/preview", `{"text":"姓名,登录名,邮箱,部门,角色\n林,lin,,,开发\n梅,mei,,,测试\n梅,,mei@example.com,,测试\n王,wang,,,测试","defaultRole":"guest"}`), &plan)
	if plan.Count != 2 || plan.Items[0].Action != "add" || plan.Items[1].Action != "duplicate" || plan.Items[2].Action != "duplicate" || plan.Items[3].Action != "onboard" {
		t.Fatalf("preview %+v", plan)
	}
}
