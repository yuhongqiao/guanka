package domain

import (
	"strings"
	"time"
)

// Environment, deployment, and credential rules are 模块设计 §20.3.

// EnvironmentPurpose is what an environment is for.
type EnvironmentPurpose string

const (
	PurposeDevelopment EnvironmentPurpose = "development"
	PurposeTest        EnvironmentPurpose = "test"
	PurposeAcceptance  EnvironmentPurpose = "acceptance"
	PurposeProduction  EnvironmentPurpose = "production"
)

// Valid reports whether p is one of the four purposes.
func (p EnvironmentPurpose) Valid() bool {
	switch p {
	case PurposeDevelopment, PurposeTest, PurposeAcceptance, PurposeProduction:
		return true
	default:
		return false
	}
}

// DeploymentResult is how a release ended.
type DeploymentResult string

const (
	ResultSuccess    DeploymentResult = "success"
	ResultFailed     DeploymentResult = "failed"
	ResultRolledBack DeploymentResult = "rolled_back"
)

// Valid reports whether r is a known result.
func (r DeploymentResult) Valid() bool {
	switch r {
	case ResultSuccess, ResultFailed, ResultRolledBack:
		return true
	default:
		return false
	}
}

// CredentialKind is a password, a certificate, or a key.
type CredentialKind string

const (
	CredentialPassword    CredentialKind = "password"
	CredentialCertificate CredentialKind = "certificate"
	CredentialKey         CredentialKind = "key"
)

// Valid reports whether k is a known kind.
func (k CredentialKind) Valid() bool {
	switch k {
	case CredentialPassword, CredentialCertificate, CredentialKey:
		return true
	default:
		return false
	}
}

// CredentialPurpose is test or production. Only test may be marked for an AI.
type CredentialPurpose string

const (
	CredentialTest       CredentialPurpose = "test"
	CredentialProduction CredentialPurpose = "production"
)

// Valid reports whether p is test or production.
func (p CredentialPurpose) Valid() bool {
	switch p {
	case CredentialTest, CredentialProduction:
		return true
	default:
		return false
	}
}

// LiveChange is what a deployment does to the environment's current pointer.
type LiveChange int

const (
	// LiveKeep leaves the current version and commit alone.
	LiveKeep LiveChange = iota
	// LiveReplace points the environment at this deployment.
	LiveReplace
	// LiveClear forgets the current version and commit.
	LiveClear
)

// CanManageEnvironment is §20.3. Creating and editing an environment is project management.
func CanManageEnvironment(role Role, agent bool) *Violation {
	return Allow(role, agent, false, ActionManage)
}

// CanRecordDeployment is §20.3. A manager, a developer, a tester, or their AI may record a release.
func CanRecordDeployment(role Role, agent bool) *Violation {
	return Allow(role, agent, false, ActionWorkTask)
}

// DeploymentTime refuses a release whose occurrence is later than now. The same instant is allowed.
func DeploymentTime(when, now time.Time) *Violation {
	if when.After(now) {
		return &Violation{Code: CodeStatusNotAllowed, Message: "a release cannot be recorded later than now"}
	}
	return nil
}

// CanManageCredential is §20.3. Creating, editing, and granting a secret is project management.
func CanManageCredential(role Role, agent bool) *Violation {
	return Allow(role, agent, false, ActionManage)
}

// CanRevealCredential is §20.3. A human project manager can always view a secret.
// Another human can view it only after a grant. An AI uses get_test_credential instead.
func CanRevealCredential(role Role, agent, granted bool) *Violation {
	if agent {
		return &Violation{Code: CodeForbidden, Message: "an AI reads a test secret with get_test_credential"}
	}
	if role == RoleManager || granted {
		return nil
	}
	return &Violation{Code: CodeForbidden, Message: "only a project manager or a person granted access can view this secret"}
}

// CanAllowAI is §20.3. A production secret cannot be marked for an AI.
func CanAllowAI(purpose CredentialPurpose, allow bool) *Violation {
	if purpose == CredentialProduction && allow {
		return &Violation{Code: CodeAIReadNotAllowed, Message: "a production secret cannot be read by an AI"}
	}
	return nil
}

// CanReadTestCredential is §20.3. get_test_credential reads only a test secret marked for an AI, and only an AI calls it.
func CanReadTestCredential(purpose CredentialPurpose, allowAI, agent bool) *Violation {
	if purpose != CredentialTest || !allowAI {
		return &Violation{Code: CodeAIReadNotAllowed, Message: "only a test secret marked for an AI can be read this way"}
	}
	if !agent {
		return &Violation{Code: CodeForbidden, Message: "get_test_credential is for an AI"}
	}
	return nil
}

// CredentialParent is §20.3. A secret hangs on one environment or one dependency, not both and not neither.
func CredentialParent(environment, dependency bool) *Violation {
	if environment == dependency {
		return &Violation{Code: CodeStatusNotAllowed, Message: "a secret hangs on one environment or one dependency"}
	}
	return nil
}

// CredentialPayload refuses a secret that is both text and a file.
// The caller treats a missing payload as validation, not this rule.
func CredentialPayload(text, file bool) *Violation {
	if text && file {
		return &Violation{Code: CodeStatusNotAllowed, Message: "a secret is either text or one file"}
	}
	return nil
}

// AcceptEnvironmentURL allows an empty address or an http(s) link.
func AcceptEnvironmentURL(raw string) *Violation {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if !AcceptArtifactLink(raw) {
		return &Violation{Code: CodeStatusNotAllowed, Message: "an environment address must be an http or https link"}
	}
	return nil
}

// DevelopmentRequirement is one requirement and the status of the phase used as the default.
type DevelopmentRequirement struct {
	Code   string
	Status Status
}

// DeploymentDefaultPhase is §20.3. A production environment defaults to requirements
// whose testing phase passed. Every other purpose uses the development phase.
func DeploymentDefaultPhase(purpose EnvironmentPurpose) Phase {
	if purpose == PurposeProduction {
		return PhaseTesting
	}
	return PhaseDevelopment
}

// DefaultDeploymentRequirements is §20.3. A nil explicit list means the caller omitted the field:
// include requirements whose development phase is passed. Skipped is not passed.
// A non-nil list, including an empty one, is kept as given.
func DefaultDeploymentRequirements(inVersion []DevelopmentRequirement, explicit []string) []string {
	if explicit != nil {
		out := make([]string, len(explicit))
		copy(out, explicit)
		return out
	}
	out := make([]string, 0)
	for _, row := range inVersion {
		if row.Status == StatusPassed {
			out = append(out, row.Code)
		}
	}
	return out
}

// DeploymentRequirements refuses a code that is not in the allowed set.
// versionSet chooses the message: the version, or the project when no version was given.
func DeploymentRequirements(codes []string, allowed map[string]bool, versionSet bool) *Violation {
	for _, code := range codes {
		if !allowed[code] {
			message := "a deployment can include only requirements in this project"
			if versionSet {
				message = "a deployment can include only requirements in this version"
			}
			return &Violation{Code: CodeStatusNotAllowed, Message: message}
		}
	}
	return nil
}

// CanGrantCredential refuses a grant that is not an active human member of the project.
func CanGrantCredential(activeHuman bool) *Violation {
	if !activeHuman {
		return &Violation{Code: CodeStatusNotAllowed, Message: "a grant is only for an active person on this project"}
	}
	return nil
}

// LiveAfterDeployment is §20.3. Success points the environment at this release.
// Failure leaves the current pointer. A rollback clears it only when the live commit
// is non-empty and equals this release's commit.
func LiveAfterDeployment(liveCommit, deployedCommit string, result DeploymentResult) LiveChange {
	switch result {
	case ResultSuccess:
		return LiveReplace
	case ResultRolledBack:
		if liveCommit != "" && liveCommit == deployedCommit {
			return LiveClear
		}
		return LiveKeep
	default:
		return LiveKeep
	}
}
