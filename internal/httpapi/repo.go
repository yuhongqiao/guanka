package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
	"guanka/internal/files"
)

func registerRepo(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{
		OperationID: "get-repo", Method: http.MethodGet, Path: "/api/projects/{project}/repo",
		Tags: []string{"repo"}, Summary: "Repository binding",
		Description: "Returns the bound repository. bound is false when none is saved. The credential and the webhook secret are not included.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
	}) (*body[app.RepoView], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.GetRepo(ctx, who, in.Project)
		return result(ctx, value, err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "put-repo", Method: http.MethodPut, Path: "/api/projects/{project}/repo",
		Tags: []string{"repo"}, Summary: "Bind or update the repository",
		Description: "Saves the address, branch, document directory, and convention. An empty credential keeps the stored one. The webhook secret is returned only when it is created or rotated.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Body    repoBody
	}) (*body[app.RepoView], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.SaveRepo(ctx, who, in.Project, in.Body.input())
		return result(ctx, value, err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "sync-repo", Method: http.MethodPost, Path: "/api/projects/{project}/repo/sync",
		Tags: []string{"repo"}, Summary: "Sync the repository now",
		Description: "Fetches the configured branch, indexes changed documents, and refreshes the spec check. A guest cannot call it. Nothing is synced when the project is paused.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
	}) (*body[app.RepoSync], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.SyncRepo(ctx, who, in.Project, false)
		return result(ctx, value, err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "list-repo-docs", Method: http.MethodGet, Path: "/api/projects/{project}/repo-docs",
		Tags: []string{"repo"}, Summary: "Repository documents",
		Description: "Lists indexed files and open spec findings. Findings for a path that is not a file are returned separately.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
	}) (*body[app.RepoDocList], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.ListRepoDocs(ctx, who, in.Project)
		return result(ctx, value, err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "get-repo-doc", Method: http.MethodGet, Path: "/api/projects/{project}/repo-docs/file",
		Tags: []string{"repo"}, Summary: "One repository document",
		Description: "Markdown is returned as sanitized HTML. An HTML prototype is not returned as HTML; use previewUrl when prototype preview is configured, or downloadUrl.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Path    string `query:"path"`
	}) (*body[app.RepoDoc], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.GetRepoDoc(ctx, who, in.Project, in.Path)
		return result(ctx, value, err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "download-repo-doc", Method: http.MethodGet, Path: "/api/projects/{project}/repo-docs/raw",
		Tags: []string{"repo"}, Summary: "Download a repository file",
		Description: "Images other than SVG are shown inline. HTML and other files are downloads. A certificate or password file is refused.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Path    string `query:"path"`
	}) (*huma.StreamResponse, error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		file, err := svc.OpenRepoFile(ctx, who, in.Project, in.Path)
		if err != nil {
			return nil, fail(ctx, err)
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			header := http.Header{}
			files.DownloadHeaders(header, file.Name, file.Media)
			for key, values := range header {
				for _, value := range values {
					hctx.SetHeader(key, value)
				}
			}
			_, _ = hctx.BodyWriter().Write(file.Data)
		}}, nil
	})
}

type repoBody struct {
	URL           string `json:"url" maxLength:"500" doc:"http, https, or ssh address. Put a token in credential, not here."`
	Branch        string `json:"branch,omitempty" maxLength:"200" doc:"Branch to fetch. Defaults to main."`
	DocDir        string `json:"docDir,omitempty" maxLength:"200" doc:"Document directory inside the repository. Defaults to docs."`
	Convention    string `json:"convention" enum:"zh,en" doc:"Directory convention, zh or en."`
	Credential    string `json:"credential,omitempty" maxLength:"8000" doc:"Token or deploy key. Empty on update keeps the stored value. It is encrypted and never returned."`
	RotateWebhook bool   `json:"rotateWebhook,omitempty" doc:"Create a new webhook secret and return it once."`
}

func (b repoBody) input() app.RepoInput {
	return app.RepoInput{
		URL: b.URL, Branch: b.Branch, DocDir: b.DocDir, Convention: b.Convention,
		Credential: b.Credential, RotateWebhook: b.RotateWebhook,
	}
}
