package domain

import (
	"testing"
	"time"
)

func TestEnvironmentAndCredentialRules(t *testing.T) {
	t.Run("purpose and result", func(t *testing.T) {
		if !EnvironmentPurpose("test").Valid() || EnvironmentPurpose("staging").Valid() {
			t.Fatal("purpose")
		}
		if !DeploymentResult("rolled_back").Valid() || DeploymentResult("cancelled").Valid() {
			t.Fatal("result")
		}
		if !CredentialKind("key").Valid() || CredentialKind("token").Valid() {
			t.Fatal("kind")
		}
		if !CredentialPurpose("production").Valid() || CredentialPurpose("dev").Valid() {
			t.Fatal("credential purpose")
		}
	})

	cases := []struct {
		name string
		got  *Violation
		want RuleCode
	}{
		{"manager creates an environment", CanManageEnvironment(RoleManager, false), ""},
		{"developer cannot create an environment", CanManageEnvironment(RoleDeveloper, false), CodeForbidden},
		{"manager AI cannot manage an environment", CanManageEnvironment(RoleManager, true), CodeForbidden},
		{"developer records a release", CanRecordDeployment(RoleDeveloper, false), ""},
		{"developer AI records a release", CanRecordDeployment(RoleDeveloper, true), ""},
		{"guest cannot record a release", CanRecordDeployment(RoleGuest, false), CodeForbidden},
		{"business cannot record a release", CanRecordDeployment(RoleBusiness, false), CodeForbidden},
		{"manager keeps a secret", CanManageCredential(RoleManager, false), ""},
		{"tester cannot keep a secret", CanManageCredential(RoleTester, false), CodeForbidden},
		{"manager views a secret", CanRevealCredential(RoleManager, false, false), ""},
		{"granted developer views a secret", CanRevealCredential(RoleDeveloper, false, true), ""},
		{"developer without a grant", CanRevealCredential(RoleDeveloper, false, false), CodeForbidden},
		{"agent does not use the reveal route", CanRevealCredential(RoleManager, true, true), CodeForbidden},
		{"production cannot allow an AI", CanAllowAI(CredentialProduction, true), CodeAIReadNotAllowed},
		{"production without the flag", CanAllowAI(CredentialProduction, false), ""},
		{"test may allow an AI", CanAllowAI(CredentialTest, true), ""},
		{"AI reads a marked test secret", CanReadTestCredential(CredentialTest, true, true), ""},
		{"AI cannot read production", CanReadTestCredential(CredentialProduction, false, true), CodeAIReadNotAllowed},
		{"AI cannot read an unmarked test secret", CanReadTestCredential(CredentialTest, false, true), CodeAIReadNotAllowed},
		{"a person does not call get_test_credential", CanReadTestCredential(CredentialTest, true, false), CodeForbidden},
		{"secret needs one parent", CredentialParent(false, false), CodeStatusNotAllowed},
		{"secret has one environment", CredentialParent(true, false), ""},
		{"secret cannot have both parents", CredentialParent(true, true), CodeStatusNotAllowed},
		{"text and a file together", CredentialPayload(true, true), CodeStatusNotAllowed},
		{"text alone", CredentialPayload(true, false), ""},
		{"javascript address", AcceptEnvironmentURL("javascript:alert(1)"), CodeStatusNotAllowed},
		{"https address", AcceptEnvironmentURL("https://test.example.com"), ""},
		{"empty address", AcceptEnvironmentURL("  "), ""},
		{"grant needs a person on the project", CanGrantCredential(false), CodeStatusNotAllowed},
		{"grant an active person", CanGrantCredential(true), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := codeOf(tc.got); got != tc.want {
				t.Fatalf("code = %s, want %s (%v)", got, tc.want, tc.got)
			}
		})
	}
}

func TestDeploymentDefaultPhase(t *testing.T) {
	if DeploymentDefaultPhase(PurposeProduction) != PhaseTesting {
		t.Fatal("production")
	}
	for _, purpose := range []EnvironmentPurpose{PurposeDevelopment, PurposeTest, PurposeAcceptance, ""} {
		if DeploymentDefaultPhase(purpose) != PhaseDevelopment {
			t.Fatalf("%s", purpose)
		}
	}
}

func TestDefaultDeploymentRequirements(t *testing.T) {
	inVersion := []DevelopmentRequirement{
		{Code: "REQ-001", Status: StatusPassed},
		{Code: "REQ-002", Status: StatusSkipped},
		{Code: "REQ-003", Status: StatusInProgress},
		{Code: "REQ-004", Status: StatusPassed},
	}
	got := DefaultDeploymentRequirements(inVersion, nil)
	if len(got) != 2 || got[0] != "REQ-001" || got[1] != "REQ-004" {
		t.Fatalf("default %v", got)
	}
	explicit := []string{}
	got = DefaultDeploymentRequirements(inVersion, explicit)
	if len(got) != 0 {
		t.Fatalf("empty explicit %v", got)
	}
	got = DefaultDeploymentRequirements(inVersion, []string{"REQ-002"})
	if len(got) != 1 || got[0] != "REQ-002" {
		t.Fatalf("explicit %v", got)
	}
	if v := DeploymentRequirements([]string{"REQ-009"}, map[string]bool{"REQ-001": true}, true); codeOf(v) != CodeStatusNotAllowed {
		t.Fatalf("outside the version: %v", v)
	}
	if v := DeploymentRequirements([]string{"REQ-001"}, map[string]bool{"REQ-001": true}, false); v != nil {
		t.Fatalf("in the project: %v", v)
	}
}

func TestDeploymentTime(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 1, 12, 59, 0, 0, loc)
	if DeploymentTime(now, now) != nil {
		t.Fatal("the same instant is allowed")
	}
	if DeploymentTime(now.Add(-time.Minute), now) != nil {
		t.Fatal("a past instant is allowed")
	}
	if got := codeOf(DeploymentTime(now.Add(time.Second), now)); got != CodeStatusNotAllowed {
		t.Fatalf("future = %s", got)
	}
}

func TestLiveAfterDeployment(t *testing.T) {
	cases := []struct {
		name     string
		live     string
		deployed string
		result   DeploymentResult
		want     LiveChange
	}{
		{"success replaces", "old", "abc", ResultSuccess, LiveReplace},
		{"failure keeps", "old", "abc", ResultFailed, LiveKeep},
		{"rollback of the live commit clears", "abc", "abc", ResultRolledBack, LiveClear},
		{"rollback of another commit keeps", "old", "abc", ResultRolledBack, LiveKeep},
		{"rollback with nothing live keeps", "", "abc", ResultRolledBack, LiveKeep},
		{"unknown result keeps", "old", "abc", DeploymentResult("later"), LiveKeep},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := LiveAfterDeployment(tc.live, tc.deployed, tc.result); got != tc.want {
				t.Fatalf("change = %d, want %d", got, tc.want)
			}
		})
	}
}
