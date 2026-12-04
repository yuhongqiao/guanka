package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/domain"
)

func registerMasterTools(server *sdkmcp.Server) {
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "get_master_doc",
		Description: "Read one master document: requirements, prototype, design, or test_plan. Omit version and baseline for the current version. Pass a version number or a baseline name, not both. Markdown returns the source. A file returns its name, size, and an authenticated download path. previewUrl is valid for one hour, only for looking at it now, and must not be pasted into an acceptance request or a document.",
	}, getMasterDoc)
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "submit_master_doc",
		Description: "Submit a new master-document version. Send markdown in body, or a base64 file with fileName, not both. note says what changed. requirements are requirement codes in this project. This does not take a baseline. A prototype zip needs index.html. When every kept file is in one top-level folder that contains index.html, that folder is the root. __MACOSX and .DS_Store are ignored. previewUrl is valid for one hour, only for looking at it now, and must not be pasted into an acceptance request or a document.",
	}, submitMasterDoc)
	sdkmcp.AddTool(server, &sdkmcp.Tool{
		Name:        "list_baselines",
		Description: "List the project's baselines, oldest first. Each one records the four master-document version numbers at that time. An AI cannot take a baseline. There is no compare tool. HTTP compare accepts a baseline id or one of these names: an id is tried first, then the name. current is the live page.",
	}, listBaselines)
}

type getMasterDocIn struct {
	Kind     string `json:"kind" jsonschema:"requirements, prototype, design, or test_plan"`
	Version  int    `json:"version,omitempty" jsonschema:"version number; omit with baseline for the current version"`
	Baseline string `json:"baseline,omitempty" jsonschema:"baseline name; omit with version for the current version"`
}

func getMasterDoc(ctx context.Context, req *sdkmcp.CallToolRequest, in getMasterDocIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.MasterDocView{}, err
	}
	view, err := who.svc.ReadMasterDoc(ctx, who.actor, who.project, in.Kind, in.Version, in.Baseline)
	if err != nil {
		return nil, app.MasterDocView{}, done(ctx, req, who, err)
	}
	view.HTML = ""
	if view.Format != domain.FormatMarkdown {
		view.Body = ""
	}
	return nil, view, done(ctx, req, who, nil)
}

type submitMasterDocIn struct {
	Kind         string   `json:"kind" jsonschema:"requirements, prototype, design, or test_plan"`
	Note         string   `json:"note" jsonschema:"what changed"`
	Requirements []string `json:"requirements,omitempty" jsonschema:"requirement codes this version covers"`
	Body         string   `json:"body,omitempty" jsonschema:"markdown source; do not send with file"`
	File         string   `json:"file,omitempty" jsonschema:"base64 file bytes; do not send with body"`
	FileName     string   `json:"fileName,omitempty" jsonschema:"file name, required with file"`
}

func submitMasterDoc(ctx context.Context, req *sdkmcp.CallToolRequest, in submitMasterDocIn) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, app.MasterDocView{}, err
	}
	fail := func(err error) (*sdkmcp.CallToolResult, any, error) {
		return nil, app.MasterDocView{}, done(ctx, req, who, err)
	}
	hasBody := strings.TrimSpace(in.Body) != ""
	hasFile := strings.TrimSpace(in.File) != ""
	if hasBody == hasFile {
		message := "send markdown or a file"
		if hasBody {
			message = "send markdown or a file, not both"
		}
		return fail(&app.ValidationError{Fields: []app.FieldError{{Location: "body", Message: message}}})
	}
	submit := app.MasterSubmit{Kind: in.Kind, Note: in.Note, Requirements: in.Requirements, Body: in.Body}
	if hasFile {
		if len(in.File) > (1024<<20)/3*4+16 {
			return fail(app.ErrTooLarge)
		}
		raw, err := base64.StdEncoding.DecodeString(in.File)
		if err != nil {
			return fail(&app.ValidationError{Fields: []app.FieldError{{Location: "file", Message: "file must be base64"}}})
		}
		submit.Body = ""
		submit.File = bytes.NewReader(raw)
		submit.FileName = in.FileName
	}
	view, err := who.svc.SubmitMasterDoc(ctx, who.actor, who.project, submit)
	if err != nil {
		return nil, app.MasterDocView{}, done(ctx, req, who, err)
	}
	view.HTML = ""
	return nil, view, done(ctx, req, who, nil)
}

func listBaselines(ctx context.Context, req *sdkmcp.CallToolRequest, _ struct{}) (*sdkmcp.CallToolResult, any, error) {
	who, err := session(ctx)
	if err != nil {
		return nil, []app.BaselineView{}, err
	}
	rows, err := who.svc.ListBaselines(ctx, who.actor, who.project)
	return nil, rows, done(ctx, req, who, err)
}
