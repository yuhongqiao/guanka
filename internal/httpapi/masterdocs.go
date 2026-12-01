package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
	"guanka/internal/domain"
)

func registerMasterDocs(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{
		OperationID: "get-master-docs", Method: http.MethodGet, Path: "/api/projects/{project}/master-docs",
		Tags:        []string{"master-docs"},
		Description: "The master-document screen. Omit baseline for the live page. Pass a baseline id to see that snapshot.",
	}, func(ctx context.Context, in *struct {
		Project  string `path:"project"`
		Baseline string `query:"baseline" doc:"Baseline id. Omit for the current page."`
	}) (*body[app.MasterPage], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.MasterPage(ctx, who, in.Project, in.Baseline)
		return result(ctx, value, err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "compare-master-docs", Method: http.MethodGet, Path: "/api/projects/{project}/master-docs/compare",
		Tags:        []string{"master-docs"},
		Description: "Compare two baselines (left and right are a baseline id or a baseline name, or current) or two versions of one kind (kind, leftVersion, rightVersion). An id is tried first, then the name.",
	}, func(ctx context.Context, in *struct {
		Project      string `path:"project"`
		Left         string `query:"left" doc:"Baseline id, baseline name, or current. An id is tried first."`
		Right        string `query:"right" doc:"Baseline id, baseline name, or current. An id is tried first."`
		Kind         string `query:"kind" doc:"requirements, prototype, design, or test_plan. Set with the version numbers."`
		LeftVersion  int    `query:"leftVersion" doc:"Version number of kind. Set with rightVersion."`
		RightVersion int    `query:"rightVersion"`
	}) (*body[app.MasterCompare], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.CompareMasterDocs(ctx, who, in.Project, app.CompareQuery{
			Left: in.Left, Right: in.Right, Kind: in.Kind,
			LeftVersion: in.LeftVersion, RightVersion: in.RightVersion,
		})
		return result(ctx, value, err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "submit-master-doc", Method: http.MethodPost, Path: "/api/projects/{project}/master-docs/{kind}",
		Tags:        []string{"master-docs"},
		Description: "Submit a markdown master-document version. A file uses the upload operation.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Kind    string `path:"kind"`
		Body    masterDocBody
	}) (*body[app.MasterDocView], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.SubmitMasterDoc(ctx, who, in.Project, app.MasterSubmit{
			Kind: in.Kind, Note: in.Body.Note, Requirements: in.Body.Requirements, Body: in.Body.Body,
		})
		return result(ctx, value, err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "upload-master-doc", Method: http.MethodPost, Path: "/api/projects/{project}/master-docs/{kind}/file",
		MaxBodyBytes: (1024 << 20) + (1 << 20), Tags: []string{"master-docs"},
		Description: "Send header X-Guanka-Upload: 1 and a multipart form with file, note, and requirements. A request without that header is rejected with 403 before this schema is checked.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Kind    string `path:"kind"`
		Upload  string `header:"X-Guanka-Upload" required:"true" doc:"Must be 1. Missing or any other value is rejected with 403." enum:"1"`
		RawBody huma.MultipartFormFiles[masterUploadForm]
	}) (*body[app.MasterDocView], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		form := in.RawBody.Data()
		if form == nil || !form.File.IsSet {
			return nil, fail(ctx, &app.ValidationError{Fields: []app.FieldError{{Location: "body.file", Message: "choose one file"}}})
		}
		defer form.File.Close()
		value, err := svc.SubmitMasterDoc(ctx, who, in.Project, app.MasterSubmit{
			Kind: in.Kind, Note: form.Note, Requirements: splitCodes(form.Requirements),
			FileName: form.File.Filename, Media: form.File.ContentType, File: form.File,
		})
		return result(ctx, value, err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "download-master-doc", Method: http.MethodGet,
		Path:        "/api/projects/{project}/master-docs/{kind}/versions/{number}/file",
		Tags:        []string{"master-docs"},
		Description: "Download one master-document version. HTML is an attachment and is not executed on this site. Images and PDF open inline.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Kind    string `path:"kind"`
		Number  int    `path:"number"`
	}) (*huma.StreamResponse, error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		file, err := svc.OpenMasterFile(ctx, who, in.Project, in.Kind, in.Number)
		if err != nil {
			return nil, fail(ctx, err)
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			header := http.Header{}
			masterFileHeaders(header, file)
			for key, values := range header {
				for _, value := range values {
					hctx.SetHeader(key, value)
				}
			}
			_, _ = hctx.BodyWriter().Write(file.Data)
		}}, nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "create-baseline", Method: http.MethodPost, Path: "/api/projects/{project}/baselines",
		Tags:        []string{"master-docs"},
		Description: "Take a manual baseline of the latest open version. Only a human project manager can do this.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Body    baselineBody
	}) (*body[app.BaselineView], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		value, err := svc.CreateBaseline(ctx, who, in.Project, in.Body.Name, in.Body.Version)
		return result(ctx, value, err)
	})
}

type masterDocBody struct {
	Note         string   `json:"note" doc:"What changed. Required."`
	Requirements []string `json:"requirements,omitempty" doc:"Requirement codes this version covers."`
	Body         string   `json:"body" doc:"Markdown source."`
}

type baselineBody struct {
	Name    string `json:"name" doc:"Baseline name, unique in the project."`
	Version string `json:"version,omitempty" doc:"Version code. Omit to use the latest open version."`
}

type masterUploadForm struct {
	Note         string        `form:"note" required:"true" doc:"What changed."`
	Requirements string        `form:"requirements" required:"false" doc:"Comma-separated requirement codes."`
	File         huma.FormFile `form:"file" contentType:"application/octet-stream" required:"true" doc:"The file. Any media type is accepted."`
}

func splitCodes(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func masterFileHeaders(h http.Header, file app.MasterFile) {
	h.Set("X-Content-Type-Options", "nosniff")
	name := file.Name
	if name == "" {
		name = "download"
	}
	quoted := quoteHeaderName(name)
	switch file.Format {
	case domain.FormatImage:
		media := file.Media
		if !strings.HasPrefix(strings.ToLower(media), "image/") {
			media = "application/octet-stream"
		}
		h.Set("Content-Type", media)
		h.Set("Content-Security-Policy", "sandbox")
	case domain.FormatPDF:
		h.Set("Content-Type", "application/pdf")
		h.Set("Content-Disposition", "inline; filename="+quoted)
	case domain.FormatMarkdown:
		h.Set("Content-Type", "text/markdown; charset=utf-8")
		h.Set("Content-Disposition", "attachment; filename="+quoted)
		h.Set("Content-Security-Policy", "sandbox")
	default:
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", "attachment; filename="+quoted)
		h.Set("Content-Security-Policy", "sandbox")
	}
}

func quoteHeaderName(name string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "").Replace(name) + `"`
}
