package domain

import "testing"

func TestMemberDelegation(t *testing.T) {
	for _, tc := range []struct {
		grants  MemberGrants
		mode    string
		allowed bool
	}{
		{MemberGrants{}, "add", false}, {MemberGrants{CreateUsers: true}, "create", true},
		{MemberGrants{CreateUsers: true}, "onboard", false}, {MemberGrants{AddMembers: true}, "add", true},
		{MemberGrants{AddMembers: true}, "create", false}, {MemberGrants{AddMembers: true}, "onboard", true},
	} {
		if (tc.grants.AllowImport(tc.mode) == nil) != tc.allowed {
			t.Errorf("mode %s %+v", tc.mode, tc.grants)
		}
	}
	edit := MemberGrants{EditRoles: true}
	remove := MemberGrants{RemoveMembers: true}
	for _, tc := range []struct {
		g                               MemberGrants
		from, to                        Role
		disable, protected, pending, ok bool
	}{
		{edit, RoleGuest, RoleDeveloper, false, false, false, true},
		{edit, RoleDeveloper, RoleManager, false, false, true, true},
		{edit, RoleManager, RoleDeveloper, false, false, true, true},
		{edit, RoleTester, RoleTester, true, false, false, false},
		{remove, RoleTester, RoleTester, true, false, true, true},
		{remove, RoleTester, RoleGuest, false, false, false, false},
		{edit, RoleGuest, RoleDeveloper, false, true, false, false},
		{remove, RoleGuest, RoleGuest, true, true, false, false},
	} {
		pending, v := tc.g.MemberChange(tc.from, tc.to, tc.disable, tc.protected)
		if pending != tc.pending || (v == nil) != tc.ok {
			t.Errorf("%+v: %v %v", tc, pending, v)
		}
	}
}

func TestDelegatedOperations(t *testing.T) {
	for _, role := range AllRoles() {
		allowed := role == RoleDeveloper || role == RoleTester || role == RoleManager
		if (AllowDelegation(role, true) == nil) != allowed || AllowDelegation(role, false) == nil {
			t.Errorf("role %s", role)
		}
	}
	for _, tc := range []struct {
		global                   GlobalRole
		role                     Role
		protected, exclusive, ok bool
	}{
		{GlobalUser, RoleTester, false, true, true}, {GlobalAdmin, RoleTester, false, true, false},
		{GlobalManager, RoleDeveloper, false, true, false}, {GlobalUser, RoleManager, false, true, false},
		{GlobalUser, RoleGuest, true, true, false}, {GlobalUser, RoleDeveloper, false, false, false},
	} {
		if (CanManageMemberAccount(tc.global, tc.role, tc.protected, tc.exclusive) == nil) != tc.ok {
			t.Errorf("%+v", tc)
		}
	}
}
