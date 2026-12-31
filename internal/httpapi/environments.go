package httpapi

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"guanka/internal/app"
)

func registerEnvironments(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "list-environments", Method: http.MethodGet, Path: "/api/projects/{project}/environments", Tags: []string{"environments"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
		}) (*body[app.Page[app.Environment]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListEnvironments(ctx, who, in.Project)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-environment", Method: http.MethodPost, Path: "/api/projects/{project}/environments", Tags: []string{"environments"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    environmentBody
		}) (*body[app.Environment], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			owner, err := ownerFromBody(in.Body.OwnerID)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.CreateEnvironment(ctx, who, in.Project, app.EnvironmentInput{
				Name: in.Body.Name, Purpose: in.Body.Purpose, URL: in.Body.URL, Note: in.Body.Note, OwnerID: owner,
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-environment", Method: http.MethodPatch, Path: "/api/projects/{project}/environments/{environmentId}", Tags: []string{"environments"}},
		func(ctx context.Context, in *struct {
			Project       string `path:"project"`
			EnvironmentID string `path:"environmentId"`
			Body          environmentPatchBody
		}) (*body[app.Environment], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.EnvironmentID, "path.environmentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			patch, err := environmentUpdate(in.Body)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.UpdateEnvironment(ctx, who, in.Project, id, patch)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "list-deployments", Method: http.MethodGet, Path: "/api/projects/{project}/deployments", Tags: []string{"environments"}},
		func(ctx context.Context, in *deploymentListQuery) (*body[app.Page[app.Deployment]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			environmentID, err := parseOptionalID(in.EnvironmentID, "query.environmentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			limit, err := queryInt(in.Limit, "query.limit")
			if err != nil {
				return nil, fail(ctx, err)
			}
			offset, err := queryInt(in.Offset, "query.offset")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ListDeployments(ctx, who, in.Project, app.DeploymentFilter{
				EnvironmentID: environmentID, Version: in.Version, Purpose: in.Purpose,
				Search: in.Search, Sort: in.Sort, Order: in.Order, Limit: limit, Offset: offset,
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "record-deployment", Method: http.MethodPost, Path: "/api/projects/{project}/deployments", Tags: []string{"environments"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    deploymentBody
		}) (*body[app.Deployment], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			environmentID, err := parseID(in.Body.EnvironmentID, "body.environmentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.RecordDeployment(ctx, who, in.Project, app.DeploymentInput{
				EnvironmentID: environmentID, Version: in.Body.Version, Commit: in.Body.Commit,
				Result: in.Body.Result, Note: in.Body.Note, DeployedAt: in.Body.DeployedAt,
				Requirements: in.Body.Requirements, Bugs: in.Body.Bugs,
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "list-credentials", Method: http.MethodGet, Path: "/api/projects/{project}/credentials", Tags: []string{"environments"}},
		func(ctx context.Context, in *credentialListQuery) (*body[app.Page[app.Credential]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			environmentID, err := parseOptionalID(in.EnvironmentID, "query.environmentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			dependencyID, err := parseOptionalID(in.DependencyID, "query.dependencyId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			limit, err := queryInt(in.Limit, "query.limit")
			if err != nil {
				return nil, fail(ctx, err)
			}
			offset, err := queryInt(in.Offset, "query.offset")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ListCredentials(ctx, who, in.Project, app.CredentialFilter{
				EnvironmentID: environmentID, DependencyID: dependencyID, Limit: limit, Offset: offset,
			})
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-credential", Method: http.MethodPost, Path: "/api/projects/{project}/credentials", Tags: []string{"environments"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    credentialBody
		}) (*body[app.Credential], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			input, err := credentialCreate(in.Body)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.CreateCredential(ctx, who, in.Project, input)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-credential", Method: http.MethodPatch, Path: "/api/projects/{project}/credentials/{credentialId}", Tags: []string{"environments"}},
		func(ctx context.Context, in *struct {
			Project      string `path:"project"`
			CredentialID string `path:"credentialId"`
			Body         credentialPatchBody
		}) (*body[app.Credential], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.CredentialID, "path.credentialId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			patch, err := credentialUpdate(in.Body)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.UpdateCredential(ctx, who, in.Project, id, patch)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "reveal-credential", Method: http.MethodPost, Path: "/api/projects/{project}/credentials/{credentialId}/reveal", Tags: []string{"environments"}},
		func(ctx context.Context, in *struct {
			Project      string `path:"project"`
			CredentialID string `path:"credentialId"`
		}) (*body[app.RevealedCredential], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.CredentialID, "path.credentialId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.RevealCredential(ctx, who, in.Project, id)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "replace-credential-grants", Method: http.MethodPut, Path: "/api/projects/{project}/credentials/{credentialId}/grants", Tags: []string{"environments"}},
		func(ctx context.Context, in *struct {
			Project      string `path:"project"`
			CredentialID string `path:"credentialId"`
			Body         grantBody
		}) (*body[app.Credential], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.CredentialID, "path.credentialId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			ids, err := grantIDs(in.Body.UserIDs)
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ReplaceCredentialGrants(ctx, who, in.Project, id, ids)
			return result(ctx, value, err)
		})
}

type environmentBody struct {
	Name    string  `json:"name"`
	Purpose string  `json:"purpose" doc:"development, test, acceptance, or production."`
	URL     string  `json:"url,omitempty" doc:"An http or https address. Empty is allowed. Do not put a password here."`
	Note    string  `json:"note,omitempty" doc:"How to sign in, without the password."`
	OwnerID *string `json:"ownerId,omitempty"`
}

type environmentPatchBody struct {
	Name       *string `json:"name,omitempty"`
	Purpose    *string `json:"purpose,omitempty"`
	URL        *string `json:"url,omitempty"`
	Note       *string `json:"note,omitempty"`
	OwnerID    *string `json:"ownerId,omitempty" doc:"Empty string clears the owner."`
	RowVersion int     `json:"rowVersion"`
}

type deploymentListQuery struct {
	Project       string `path:"project"`
	EnvironmentID string `query:"environmentId"`
	Version       string `query:"version"`
	Purpose       string `query:"purpose"`
	Search        string `query:"search"`
	Sort          string `query:"sort"`
	Order         string `query:"order"`
	Limit         string `query:"limit"`
	Offset        string `query:"offset"`
}

type deploymentBody struct {
	EnvironmentID string          `json:"environmentId"`
	Version       string          `json:"version,omitempty" doc:"Version code. Empty records a release with no version. A closed version is still accepted."`
	Commit        string          `json:"commit,omitempty" doc:"Commit or package. Optional for bug-only records."`
	Bugs          []app.BugChange `json:"bugs,omitempty" minItems:"1" maxItems:"100" doc:"Fixed bugs with current row versions. Without explicit requirements, records fixes only and leaves the live build unchanged."`
	Result        string          `json:"result" doc:"success, failed, or rolled_back."`
	Note          string          `json:"note,omitempty"`
	DeployedAt    string          `json:"deployedAt,omitempty" doc:"When the release happened. Omit to use now. A date or an RFC3339 time. A time without a zone is read in the server timezone. It cannot be later than now."`
	Requirements  []string        `json:"requirements,omitempty" doc:"Requirement codes. Omit with bugs to record only those fixes. Omit without bugs to include testing-passed requirements on production or development-passed requirements otherwise. An empty list includes none."`
}

type credentialListQuery struct {
	Project       string `path:"project"`
	EnvironmentID string `query:"environmentId"`
	DependencyID  string `query:"dependencyId"`
	Limit         string `query:"limit"`
	Offset        string `query:"offset"`
}

type credentialBody struct {
	Name          string  `json:"name"`
	Kind          string  `json:"kind" doc:"password, certificate, or key."`
	Purpose       string  `json:"purpose" doc:"test or production."`
	AllowAI       bool    `json:"allowAi,omitempty" doc:"Only a test secret may allow an AI to read it."`
	Secret        string  `json:"secret,omitempty" doc:"Text secret. Do not send this together with a file."`
	FileName      string  `json:"fileName,omitempty"`
	File          string  `json:"file,omitempty" doc:"Base64 file. Stored encrypted. Not returned by the list."`
	EnvironmentID *string `json:"environmentId,omitempty"`
	DependencyID  *string `json:"dependencyId,omitempty"`
}

type credentialPatchBody struct {
	Name       *string `json:"name,omitempty"`
	Kind       *string `json:"kind,omitempty"`
	Purpose    *string `json:"purpose,omitempty"`
	AllowAI    *bool   `json:"allowAi,omitempty"`
	Secret     *string `json:"secret,omitempty"`
	FileName   string  `json:"fileName,omitempty"`
	File       string  `json:"file,omitempty"`
	RowVersion int     `json:"rowVersion"`
}

type grantBody struct {
	UserIDs []string `json:"userIds" doc:"Replaces grants. Empty leaves only the project manager. Duplicates are ignored."`
}

func environmentUpdate(body environmentPatchBody) (app.EnvironmentPatch, error) {
	patch := app.EnvironmentPatch{
		Name: body.Name, Purpose: body.Purpose, URL: body.URL, Note: body.Note, RowVersion: body.RowVersion,
	}
	if body.OwnerID != nil && strings.TrimSpace(*body.OwnerID) == "" {
		patch.ClearOwner = true
		return patch, nil
	}
	owner, err := ownerFromBody(body.OwnerID)
	if err != nil {
		return app.EnvironmentPatch{}, err
	}
	patch.OwnerID = owner
	return patch, nil
}

func credentialCreate(body credentialBody) (app.CredentialInput, error) {
	fileName, file, _, err := decodeCredentialFile(body.FileName, body.File)
	if err != nil {
		return app.CredentialInput{}, err
	}
	environmentID, err := optionalBodyID(body.EnvironmentID, "body.environmentId")
	if err != nil {
		return app.CredentialInput{}, err
	}
	dependencyID, err := optionalBodyID(body.DependencyID, "body.dependencyId")
	if err != nil {
		return app.CredentialInput{}, err
	}
	return app.CredentialInput{
		Name: body.Name, Kind: body.Kind, Purpose: body.Purpose, AllowAI: body.AllowAI,
		Secret: body.Secret, FileName: fileName, File: file, EnvironmentID: environmentID, DependencyID: dependencyID,
	}, nil
}

func credentialUpdate(body credentialPatchBody) (app.CredentialPatch, error) {
	patch := app.CredentialPatch{
		Name: body.Name, Kind: body.Kind, Purpose: body.Purpose, AllowAI: body.AllowAI,
		Secret: body.Secret, RowVersion: body.RowVersion,
	}
	if strings.TrimSpace(body.File) == "" && strings.TrimSpace(body.FileName) == "" {
		return patch, nil
	}
	fileName, file, ok, err := decodeCredentialFile(body.FileName, body.File)
	if err != nil {
		return app.CredentialPatch{}, err
	}
	patch.FileName = fileName
	patch.File = file
	patch.HasFile = ok
	return patch, nil
}

func decodeCredentialFile(name, raw string) (string, []byte, bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil, false, nil
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(raw)
	}
	if err != nil {
		return "", nil, false, &app.ValidationError{Fields: []app.FieldError{{Location: "body.file", Message: "enter a file"}}}
	}
	return name, decoded, true, nil
}

func optionalBodyID(value *string, location string) (*uuid.UUID, error) {
	if value == nil {
		return nil, nil
	}
	return parseOptionalID(*value, location)
}

func grantIDs(values []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		id, err := parseID(value, "body.userIds")
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}
