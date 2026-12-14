package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"guanka/internal/app"
	"guanka/internal/files"
)

func registerDocs(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "list-docs", Method: http.MethodGet, Path: "/api/projects/{project}/docs", Tags: []string{"docs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
		}) (*body[app.Page[app.DocSummary]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListDocs(ctx, who, in.Project)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "create-doc", Method: http.MethodPost, Path: "/api/projects/{project}/docs", Tags: []string{"docs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    docBody
		}) (*body[app.Doc], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.CreateDoc(ctx, who, in.Project, in.Body.input())
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "preview-doc", Method: http.MethodPost, Path: "/api/projects/{project}/docs/preview", Tags: []string{"docs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			Body    struct {
				Text string `json:"text"`
			}
		}) (*body[app.DocPreview], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.PreviewDoc(ctx, who, in.Project, in.Body.Text)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "get-doc", Method: http.MethodGet, Path: "/api/projects/{project}/docs/{docId}", Tags: []string{"docs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			DocID   string `path:"docId"`
		}) (*body[app.Doc], error) {
			who, svc, id, err := docActor(ctx, deps, in.Project, in.DocID)
			if err != nil {
				return nil, err
			}
			value, err := svc.GetDoc(ctx, who, in.Project, id)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "update-doc", Method: http.MethodPatch, Path: "/api/projects/{project}/docs/{docId}", Tags: []string{"docs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			DocID   string `path:"docId"`
			Body    docPatch
		}) (*body[app.Doc], error) {
			who, svc, id, err := docActor(ctx, deps, in.Project, in.DocID)
			if err != nil {
				return nil, err
			}
			value, err := svc.UpdateDoc(ctx, who, in.Project, id, in.Body.input())
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "list-doc-versions", Method: http.MethodGet, Path: "/api/projects/{project}/docs/{docId}/versions", Tags: []string{"docs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			DocID   string `path:"docId"`
		}) (*body[[]app.DocVersion], error) {
			who, svc, id, err := docActor(ctx, deps, in.Project, in.DocID)
			if err != nil {
				return nil, err
			}
			value, err := svc.ListDocVersions(ctx, who, in.Project, id)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "compare-docs", Method: http.MethodGet, Path: "/api/projects/{project}/docs/{docId}/compare", Tags: []string{"docs"}},
		func(ctx context.Context, in *struct {
			Project string `path:"project"`
			DocID   string `path:"docId"`
			From    int    `query:"from"`
			To      int    `query:"to"`
		}) (*body[app.DocCompare], error) {
			who, svc, id, err := docActor(ctx, deps, in.Project, in.DocID)
			if err != nil {
				return nil, err
			}
			value, err := svc.CompareDocs(ctx, who, in.Project, id, in.From, in.To)
			return result(ctx, value, err)
		})
}

func docActor(ctx context.Context, deps Deps, project, raw string) (app.Actor, *app.Service, uuid.UUID, error) {
	who, svc, err := actorService(ctx, deps)
	if err != nil {
		return app.Actor{}, nil, uuid.UUID{}, err
	}
	id, err := parseID(raw, "path.docId")
	if err != nil {
		return app.Actor{}, nil, uuid.UUID{}, fail(ctx, err)
	}
	return who, svc, id, nil
}

type docBody struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (b docBody) input() app.DocInput {
	return app.DocInput{Path: b.Path, Title: b.Title, Body: b.Body}
}

type docPatch struct {
	Path       string `json:"path"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	RowVersion int    `json:"rowVersion"`
}

func (b docPatch) input() app.DocInput {
	return app.DocInput{Path: b.Path, Title: b.Title, Body: b.Body, RowVersion: b.RowVersion}
}

func registerAttachments(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "list-attachments", Method: http.MethodGet, Path: "/api/projects/{project}/attachments", Tags: []string{"attachments"}},
		func(ctx context.Context, in *struct {
			Project    string `path:"project"`
			ObjectType string `query:"objectType"`
			ObjectID   string `query:"objectId"`
		}) (*body[app.Page[app.Attachment]], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.ObjectID, "query.objectId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			value, err := svc.ListAttachments(ctx, who, in.Project, in.ObjectType, id)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{
		OperationID: "upload-attachment", Method: http.MethodPost, Path: "/api/projects/{project}/attachments",
		MaxBodyBytes: (1024 << 20) + (1 << 20), Tags: []string{"attachments"},
		Description: "Send header X-Guanka-Upload: 1 and a multipart form with objectType, objectId, and file. A request without that header is rejected with 403 before this schema is checked.",
	}, func(ctx context.Context, in *struct {
		Project string `path:"project"`
		Upload  string `header:"X-Guanka-Upload" required:"true" doc:"Must be 1. Missing or any other value is rejected with 403." enum:"1"`
		RawBody huma.MultipartFormFiles[uploadForm]
	}) (*body[app.Attachment], error) {
		who, svc, err := actorService(ctx, deps)
		if err != nil {
			return nil, err
		}
		form := in.RawBody.Data()
		if form == nil || !form.File.IsSet {
			return nil, fail(ctx, &app.ValidationError{Fields: []app.FieldError{{Location: "body.file", Message: "choose one file"}}})
		}
		defer form.File.Close()
		objectID, err := parseID(form.ObjectID, "body.objectId")
		if err != nil {
			return nil, fail(ctx, err)
		}
		value, err := svc.UploadAttachment(ctx, who, in.Project, form.ObjectType, objectID, form.File.Filename, form.File.ContentType, form.File)
		return result(ctx, value, err)
	})
	huma.Register(api, huma.Operation{OperationID: "download-attachment", Method: http.MethodGet, Path: "/api/projects/{project}/attachments/{attachmentId}", Tags: []string{"attachments"}},
		func(ctx context.Context, in *struct {
			Project      string `path:"project"`
			AttachmentID string `path:"attachmentId"`
			Thumbnail    bool   `query:"thumbnail"`
		}) (*huma.StreamResponse, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.AttachmentID, "path.attachmentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			open := svc.OpenAttachment
			if in.Thumbnail {
				open = svc.OpenThumbnail
			}
			meta, data, err := open(ctx, who, in.Project, id)
			if err != nil {
				return nil, fail(ctx, err)
			}
			return &huma.StreamResponse{Body: func(hctx huma.Context) {
				header := http.Header{}
				files.DownloadHeaders(header, meta.Filename, meta.ContentType)
				if in.Thumbnail {
					header.Set("Cache-Control", "private, no-cache")
				}
				for key, values := range header {
					for _, value := range values {
						hctx.SetHeader(key, value)
					}
				}
				_, _ = hctx.BodyWriter().Write(data)
			}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "delete-attachment", Method: http.MethodDelete, Path: "/api/projects/{project}/attachments/{attachmentId}", Tags: []string{"attachments"}},
		func(ctx context.Context, in *struct {
			Project      string `path:"project"`
			AttachmentID string `path:"attachmentId"`
		}) (*struct {
			Status int `json:"-"`
		}, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			id, err := parseID(in.AttachmentID, "path.attachmentId")
			if err != nil {
				return nil, fail(ctx, err)
			}
			if err := svc.DeleteAttachment(ctx, who, in.Project, id); err != nil {
				return nil, fail(ctx, err)
			}
			return &struct {
				Status int `json:"-"`
			}{Status: http.StatusNoContent}, nil
		})
}

type uploadForm struct {
	ObjectType string        `form:"objectType" doc:"requirement, task, bug, test_case, comment, doc, dependency, or review"`
	ObjectID   string        `form:"objectId" doc:"Id of the object this file belongs to"`
	File       huma.FormFile `form:"file" contentType:"application/octet-stream" required:"true" doc:"The file. Any media type is accepted."`
}
