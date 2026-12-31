package mcp

import (
	"bytes"
	"context"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
)

type attachmentListIn struct {
	ObjectType string    `json:"objectType" jsonschema:"requirement, task, bug, test_case, comment, doc, review or dependency"`
	ObjectID   uuid.UUID `json:"objectId"`
}

type compareMasterIn struct {
	Left         string `json:"left,omitempty"`
	Right        string `json:"right,omitempty"`
	Kind         string `json:"kind,omitempty"`
	LeftVersion  int    `json:"leftVersion,omitempty"`
	RightVersion int    `json:"rightVersion,omitempty"`
}

const downloadLimit = 1 << 20
const downloadHelp = " For files over 1 MiB start with offset=0. Decode each base64 chunk separately, then pass nextOffset as offset until absent."

type downloadIn struct {
	Offset *int64 `json:"offset,omitempty" jsonschema:"Zero-based byte offset"`
	Limit  *int64 `json:"limit,omitempty" jsonschema:"Bytes to read, 1 to 1048576"`
}

type downloadOut struct {
	Filename   string `json:"filename"`
	Media      string `json:"media"`
	Data       []byte `json:"base64"`
	SizeBytes  int64  `json:"sizeBytes,omitempty"`
	NextOffset int64  `json:"nextOffset,omitempty"`
}

func (in downloadIn) window() (app.FileRange, error) {
	part := app.FileRange{Limit: downloadLimit}
	if in.Offset != nil {
		part.Offset = *in.Offset
	}
	if in.Limit != nil {
		part.Limit = *in.Limit
	}
	if part.Limit < 1 || part.Limit > downloadLimit {
		return part, &app.ValidationError{Fields: []app.FieldError{{Location: "limit", Message: "must be from 1 to 1048576 bytes"}}}
	}
	return part, nil
}

func (in downloadIn) result(name, media string, data []byte, size int64, err error) (downloadOut, error) {
	if err != nil {
		return downloadOut{}, err
	}
	out := downloadOut{Filename: name, Media: media, Data: data}
	if in.Offset == nil && in.Limit == nil {
		// Old clients expect a whole file. Never return a partial file as complete.
		if size > downloadLimit {
			return downloadOut{}, &app.ValidationError{Fields: []app.FieldError{{Location: "offset", Message: "file exceeds 1 MiB; retry with offset=0 and follow nextOffset"}}}
		}
		return out, nil
	}
	out.SizeBytes = size
	next := int64(len(data))
	if in.Offset != nil {
		next += *in.Offset
	}
	if next < size {
		out.NextOffset = next
	}
	return out, nil
}

type deliveryExportIn struct {
	Version string `json:"version"`
	Format  string `json:"format" jsonschema:"csv or html"`
}

func registerDocumentTools(s *sdkmcp.Server) {
	projectRead(s, "list_docs", "List online documents with paths and UUIDs.", (*app.Service).ListDocs)
	projectTool(s, "preview_doc", "Preview a Markdown document without saving it.", func(ctx context.Context, w caller, in struct {
		Body string `json:"body"`
	}) (any, error) {
		return w.svc.PreviewDoc(ctx, w.actor, w.project, in.Body)
	})
	projectTool(s, "list_doc_versions", "List versions of an online document by UUID.", func(ctx context.Context, w caller, in idIn) (any, error) {
		rows, err := w.svc.ListDocVersions(ctx, w.actor, w.project, in.ID)
		return map[string]any{"items": rows}, err
	})
	projectTool(s, "compare_docs", "Compare two version numbers of an online document by UUID.", func(ctx context.Context, w caller, in struct {
		idIn
		From int `json:"from"`
		To   int `json:"to"`
	}) (any, error) {
		return w.svc.CompareDocs(ctx, w.actor, w.project, in.ID, in.From, in.To)
	})
	projectTool(s, "get_master_docs", "Read all master documents and testing facts for the current project or a baseline.", func(ctx context.Context, w caller, in struct {
		Baseline string `json:"baseline,omitempty"`
	}) (any, error) {
		return w.svc.MasterPage(ctx, w.actor, w.project, in.Baseline)
	})
	projectTool(s, "compare_master_docs", "Compare baseline names or IDs in left and right (current for live), or use kind with leftVersion and rightVersion.", func(ctx context.Context, w caller, in compareMasterIn) (any, error) {
		return w.svc.CompareMasterDocs(ctx, w.actor, w.project, app.CompareQuery{Left: in.Left, Right: in.Right, Kind: in.Kind, LeftVersion: in.LeftVersion, RightVersion: in.RightVersion})
	})
	projectTool(s, "download_master_doc", "Read the base64 file for a master document version."+downloadHelp, func(ctx context.Context, w caller, in struct {
		downloadIn
		Kind    string `json:"kind"`
		Version int    `json:"version"`
	}) (any, error) {
		part, err := in.window()
		if err != nil {
			return nil, err
		}
		file, err := w.svc.OpenMasterFileRange(ctx, w.actor, w.project, in.Kind, in.Version, part)
		return in.result(file.Name, file.Media, file.Data, file.SizeBytes, err)
	})
	projectTool(s, "list_attachments", "List attachments for a project object by UUID.", func(ctx context.Context, w caller, in attachmentListIn) (any, error) {
		return w.svc.ListAttachments(ctx, w.actor, w.project, in.ObjectType, in.ObjectID)
	})
	projectTool(s, "download_attachment", "Read an attachment as base64. Set thumbnail for a smaller image."+downloadHelp, func(ctx context.Context, w caller, in struct {
		downloadIn
		idIn
		Thumbnail bool `json:"thumbnail,omitempty"`
	}) (any, error) {
		part, err := in.window()
		if err != nil {
			return nil, err
		}
		meta, data, err := w.svc.OpenAttachmentRange(ctx, w.actor, w.project, in.ID, in.Thumbnail, part)
		return in.result(meta.Filename, meta.ContentType, data, meta.SizeBytes, err)
	})
	projectTool(s, "delete_attachment", "Requires deleteAttachments. Confirm the target with list_attachments before deletion.", func(ctx context.Context, w caller, in deleteIn) (any, error) {
		if err := in.check(); err != nil {
			return nil, err
		}
		return deleted(w.svc.DeleteAttachment(ctx, w.actor, w.project, in.ID))
	})
	projectTool(s, "get_repo", "Inspect repository binding, branch and sync health.", func(ctx context.Context, w caller, _ struct{}) (any, error) {
		repo, err := w.svc.GetRepo(ctx, w.actor, w.project)
		repo.WebhookSecret = ""
		return repo, err
	})
	projectRead(s, "list_repo_docs", "List synchronized repository documents and spec checks.", (*app.Service).ListRepoDocs)
	projectTool(s, "get_repo_doc", "Inspect a synchronized repository document, its checks and preview, even if shadowed by an online document.", func(ctx context.Context, w caller, in docPathIn) (any, error) {
		doc, err := w.svc.GetRepoDoc(ctx, w.actor, w.project, in.Path)
		doc.HTML = ""
		return doc, err
	})
	projectTool(s, "download_repo_doc", "Read a repository document file as base64."+downloadHelp, func(ctx context.Context, w caller, in struct {
		docPathIn
		downloadIn
	}) (any, error) {
		part, err := in.window()
		if err != nil {
			return nil, err
		}
		file, err := w.svc.OpenRepoFile(ctx, w.actor, w.project, in.Path)
		if err != nil {
			return nil, err
		}
		size := int64(len(file.Data))
		data, err := part.Read(bytes.NewReader(file.Data), size)
		return in.result(file.Name, file.Media, data, size, err)
	})
	projectTool(s, "download_repo_template", "Download the repository template as a base64 archive.", func(ctx context.Context, w caller, _ struct{}) (any, error) {
		file, err := w.svc.RepoTemplate(ctx, w.actor, w.project)
		return downloadOut{Filename: "template.zip", Media: file.ContentType, Data: file.Body}, err
	})
	projectTool(s, "export_plan", "Export the version's progress plan.", func(ctx context.Context, w caller, in versionIn) (any, error) {
		file, err := w.svc.ExportPlan(ctx, w.actor, w.project, in.Version)
		return map[string]string{"filename": file.Filename, "body": file.Body}, err
	})
	projectTool(s, "export_delivery", "Export the delivery checklist as CSV or HTML.", func(ctx context.Context, w caller, in deliveryExportIn) (any, error) {
		file, err := w.svc.ExportDelivery(ctx, w.actor, w.project, in.Version, in.Format)
		return map[string]string{"media": file.ContentType, "body": string(file.Body)}, err
	})
	projectTool(s, "get_review_report", "Read a review report by review UUID.", func(ctx context.Context, w caller, in idIn) (any, error) {
		file, err := w.svc.ReviewReport(ctx, w.actor, w.project, in.ID)
		return map[string]string{"media": file.ContentType, "body": string(file.Body)}, err
	})
}
