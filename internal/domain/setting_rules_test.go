package domain

import (
	"testing"
)

func TestCreateProjectPermission(t *testing.T) {
	cases := []struct {
		role     GlobalRole
		everyone bool
		allowed  bool
	}{
		{GlobalAdmin, false, true},
		{GlobalManager, false, true},
		{GlobalUser, false, false},
		{GlobalUser, true, true},
		{GlobalAdmin, true, true},
		{GlobalManager, true, true},
	}
	for _, tc := range cases {
		got := AllowGlobal(tc.role, GlobalCreateProject, tc.everyone)
		if tc.allowed && got != nil {
			t.Errorf("AllowGlobal(%s, create, %v) = %v", tc.role, tc.everyone, got)
		}
		if !tc.allowed && (got == nil || got.Code != CodeForbidden) {
			t.Errorf("AllowGlobal(%s, create, %v) = %v, want forbidden", tc.role, tc.everyone, got)
		}
	}
}

func TestProjectCriteriaCopies(t *testing.T) {
	first := ProjectCriteria(nil)
	first[string(PhaseRequirement)][0] = "changed"
	second := ProjectCriteria(nil)
	if second[string(PhaseRequirement)][0] == "changed" {
		t.Fatal("editing a copy changed the defaults")
	}
	if second[string(PhaseDevelopment)][2] != "代码已评审" || second[string(PhaseRelease)][1] != "回滚方案演练过" {
		t.Fatalf("defaults = %#v", second)
	}

	stored := map[string][]string{string(PhaseTesting): {"严重缺陷清零"}}
	copied := ProjectCriteria(stored)
	stored[string(PhaseTesting)][0] = "later"
	if copied[string(PhaseTesting)][0] != "严重缺陷清零" {
		t.Fatal("the copy still points at the stored slice")
	}
	if copied[string(PhaseRequirement)][0] == "" {
		t.Fatal("a missing phase should keep the default")
	}
	empty := ProjectCriteria(map[string][]string{string(PhaseRelease): {}})
	if len(empty[string(PhaseRelease)]) != 2 {
		t.Fatal("an empty phase should keep the default")
	}
}

func TestSignupOpen(t *testing.T) {
	cases := []struct {
		env, setting, open bool
	}{
		{false, false, false},
		{true, false, true},
		{false, true, true},
		{true, true, true},
	}
	for _, tc := range cases {
		if got := SignupOpen(tc.env, tc.setting); got != tc.open {
			t.Errorf("SignupOpen(%v, %v) = %v", tc.env, tc.setting, got)
		}
	}
}

func TestEmailDomainAllowed(t *testing.T) {
	cases := []struct {
		email       string
		domains     []string
		emptyAllows bool
		want        bool
	}{
		{"ada@shop.example", nil, true, true},
		{"ada@shop.example", nil, false, false},
		{"ada@shop.example", []string{"shop.example"}, false, true},
		{"Ada@Shop.Example", []string{"shop.example"}, false, true},
		{"ada@a.shop.example", []string{"shop.example"}, false, false},
		{"ada@other.example", []string{"shop.example"}, true, false},
		{"ada@shop.example", []string{"  Shop.Example "}, false, true},
		{"not-an-email", []string{"shop.example"}, false, false},
		{"ada@shop.example", []string{"bad domain"}, false, false},
	}
	for _, tc := range cases {
		got := EmailDomainAllowed(tc.email, tc.domains, tc.emptyAllows)
		if got != tc.want {
			t.Errorf("EmailDomainAllowed(%q, %v, %v) = %v", tc.email, tc.domains, tc.emptyAllows, got)
		}
	}
}

func TestDecideOIDC(t *testing.T) {
	shop := []string{"shop.example"}
	cases := []struct {
		email, want string
		domains     []string
		exists      bool
		active      bool
		auto        bool
	}{
		{"ada@shop.example", "", shop, true, true, false},
		{"ada@other.example", string(CodeOIDCDomainDenied), shop, true, true, true},
		{"ada@shop.example", string(CodeOIDCDomainDenied), nil, true, true, true},
		{"new@shop.example", string(CodeOIDCUserUnknown), shop, false, false, false},
		{"new@shop.example", "", shop, false, false, true},
		{"ada@shop.example", string(CodeOIDCAccountDisabled), shop, true, false, true},
	}
	for _, tc := range cases {
		got := DecideOIDC(tc.email, tc.domains, tc.exists, tc.active, tc.auto)
		code := ""
		if got != nil {
			code = string(got.Code)
		}
		if code != tc.want {
			t.Errorf("DecideOIDC(%s exists=%v active=%v auto=%v) = %s, want %s", tc.email, tc.exists, tc.active, tc.auto, code, tc.want)
		}
	}
}

func TestSettingFieldChecks(t *testing.T) {
	if loc, _ := InvalidMail("smtp.example.com", 25, "none", "bot@example.com"); loc != "" {
		t.Fatal(loc)
	}
	if loc, _ := InvalidMail("", 25, "none", "bot@example.com"); loc != "body.host" {
		t.Fatal(loc)
	}
	if loc, _ := InvalidMail("smtp.example.com", 0, "none", "bot@example.com"); loc != "body.port" {
		t.Fatal(loc)
	}
	if loc, _ := InvalidMail("smtp.example.com", 25, "ssl", "bot@example.com"); loc != "body.encryption" {
		t.Fatal(loc)
	}
	if loc, _ := InvalidIssuer("https://login.example.com", true); loc != "" {
		t.Fatal(loc)
	}
	if loc, _ := InvalidIssuer("javascript:alert(1)", true); loc == "" {
		t.Fatal("a script issuer was accepted")
	}
	if loc, _ := InvalidIssuer("", false); loc != "" {
		t.Fatal(loc)
	}
	gates := map[string][]string{}
	for _, phase := range AllPhases() {
		gates[string(phase)] = []string{"ready"}
	}
	if loc, _ := InvalidGates(gates); loc != "" {
		t.Fatal(loc)
	}
	gates[string(PhaseRelease)] = []string{" "}
	if loc, _ := InvalidGates(gates); loc != "body.phases" {
		t.Fatal(loc)
	}
}
