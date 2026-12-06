package app

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

func TestDocsVersionsLinksAndAttachments(t *testing.T) {
	svc := newTestService(t)
	svc.SetFiles(t.TempDir(), 32)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "首版"}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "退货"})
	if err != nil {
		t.Fatal(err)
	}

	guestUser, err := svc.CreateUser(ctx, admin, "guest@example.com", "访客", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "guest@example.com", "guest"); err != nil {
		t.Fatal(err)
	}
	guest := Human(guestUser.ID, SourceWeb)
	if _, err := svc.CreateDoc(ctx, guest, "shop", DocInput{Path: "方案/接口", Title: "接口", Body: "说明"}); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("guest create: %v", err)
	}

	businessUser, err := svc.CreateUser(ctx, admin, "biz@example.com", "业务", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "biz@example.com", "business"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateDoc(ctx, admin, "shop", DocInput{Path: "../secret", Title: "不行", Body: "x"}); err == nil {
		t.Fatal("a path with .. was accepted")
	}
	doc, err := svc.CreateDoc(ctx, Human(businessUser.ID, SourceWeb), "shop", DocInput{
		Path: "方案/接口", Title: "接口", Body: "见 REQ-001，还有 REQ-404。\n\n<script>alert(1)</script>",
	})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Path != "方案/接口" || doc.RowVersion != 1 || strings.Contains(strings.ToLower(doc.HTML), "<script") || strings.Contains(doc.HTML, "alert(1)") {
		t.Fatalf("created: %+v html %s", doc, doc.HTML)
	}
	if len(doc.Requirements) != 1 || doc.Requirements[0].Code != "REQ-001" {
		t.Fatalf("links: %+v", doc.Requirements)
	}

	if _, err := svc.UpdateDoc(ctx, admin, "shop", doc.ID, DocInput{Path: doc.Path, Title: "接口", Body: doc.Body, RowVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateDoc(ctx, admin, "shop", doc.ID, DocInput{Path: doc.Path, Title: "接口", Body: "旧的", RowVersion: 1}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale save: %v", err)
	}
	versions, err := svc.ListDocVersions(ctx, admin, "shop", doc.ID)
	if err != nil || len(versions) != 2 || versions[0].Number != 1 || versions[1].EditorName == "" {
		t.Fatalf("versions: %+v %v", versions, err)
	}
	compared, err := svc.CompareDocs(ctx, admin, "shop", doc.ID, 1, 2)
	if err != nil || !strings.Contains(compared.Left.HTML, "REQ-001") || compared.Right.Number != 2 {
		t.Fatalf("compare: %+v %v", compared, err)
	}
	preview, err := svc.PreviewDoc(ctx, admin, "shop", "预览 <script>alert(1)</script>")
	if err != nil || strings.Contains(strings.ToLower(preview.HTML), "<script") || !strings.Contains(preview.HTML, "预览") {
		t.Fatalf("preview: %+v %v", preview, err)
	}

	comment, err := svc.AddComment(ctx, admin, "shop", CommentInput{Target: "requirement:REQ-001", Body: "看附件"})
	if err != nil {
		t.Fatal(err)
	}
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	file, err := svc.UploadAttachment(ctx, admin, "shop", "requirement", req.ID, `..\shot.png`, "", bytes.NewReader(png))
	if err != nil {
		t.Fatal(err)
	}
	if file.Filename != "shot.png" || file.ContentType != "image/png" || file.UploaderName == "" || file.ObjectType != "requirement" {
		t.Fatalf("upload: %+v", file)
	}
	task, err := svc.CreateRequirementTask(ctx, admin, "shop", req.Code, TaskInput{Phase: "requirement", Name: "写退货说明", DoneWhen: "能验收"})
	if err != nil {
		t.Fatal(err)
	}
	taskFile, err := svc.UploadAttachment(ctx, admin, "shop", "task", task.ID, "task.txt", "text/plain", bytes.NewReader([]byte("task")))
	if err != nil || taskFile.ObjectType != "task" {
		t.Fatalf("task upload: %+v %v", taskFile, err)
	}
	caseRow, err := svc.CreateCase(ctx, admin, "shop", CaseInput{
		Title: "能退货", Requirement: req.Code, Steps: []CaseStep{{Action: "点退货", Expected: "出现表单"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	caseFile, err := svc.UploadAttachment(ctx, admin, "shop", "test_case", caseRow.ID, "case.txt", "text/plain", bytes.NewReader([]byte("case")))
	if err != nil || caseFile.ObjectType != "test_case" {
		t.Fatalf("case upload: %+v %v", caseFile, err)
	}
	outsider, err := svc.CreateUser(ctx, admin, "out@example.com", "外人", otherPass, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.OpenAttachment(ctx, Human(outsider.ID, SourceWeb), "shop", file.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outsider download: %v", err)
	}
	if _, err := svc.UploadAttachment(ctx, guest, "shop", "requirement", req.ID, "a.txt", "text/plain", bytes.NewReader([]byte("no"))); !isCode(err, domain.CodeForbidden) {
		t.Fatalf("guest upload: %v", err)
	}
	note, err := svc.UploadAttachment(ctx, admin, "shop", "comment", comment.ID, "note.txt", "text/plain", bytes.NewReader([]byte("hello")))
	if err != nil {
		t.Fatal(err)
	}
	listed, err := svc.ListAttachments(ctx, guest, "shop", "requirement", req.ID)
	if err != nil || listed.Total != 1 || listed.Items[0].ID != file.ID {
		t.Fatalf("list: %+v %v", listed, err)
	}
	meta, data, err := svc.OpenAttachment(ctx, guest, "shop", file.ID)
	if err != nil || meta.ContentType != "image/png" || !bytes.Equal(data, png) {
		t.Fatalf("open: %s %v %v", meta.ContentType, data, err)
	}
	if err := svc.DeleteAttachment(ctx, admin, "shop", note.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.OpenAttachment(ctx, admin, "shop", note.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted download: %v", err)
	}
	if _, err := svc.UploadAttachment(ctx, admin, "shop", "requirement", req.ID, "big.bin", "application/octet-stream", bytes.NewReader(bytes.Repeat([]byte("x"), 33))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("too large: %v", err)
	}

	created, err := svc.CreateAgent(ctx, admin, "shop", AgentInput{Name: "助手", Kind: "claude", Role: "developer"}, "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	agent := Agent(created.Agent.ID, admin.UserID, SourceMCP)
	saved, err := svc.SaveDoc(ctx, agent, "shop", DocInput{Path: "方案/记录", Title: "记录", Body: "AI 写的"})
	if err != nil || saved.RowVersion != 1 || !strings.Contains(saved.Body, "AI 写的") {
		t.Fatalf("agent doc: %+v %v", saved, err)
	}
	got, err := svc.GetDocByPath(ctx, agent, "shop", "方案/记录")
	if err != nil || got.ID != saved.ID {
		t.Fatalf("get by path: %+v %v", got, err)
	}
	if _, err := svc.UploadAttachment(ctx, agent, "shop", "task", uuid.New(), "x.txt", "text/plain", bytes.NewReader([]byte("x"))); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing task: %v", err)
	}
	var docActions string
	if err := svc.pool.QueryRow(ctx, `
		SELECT coalesce(string_agg(DISTINCT action, ','), '') FROM activity
		WHERE project_id = (SELECT id FROM project WHERE code = 'shop')
		  AND action IN ('doc.created', 'doc.updated', 'attachment.uploaded', 'attachment.deleted')
	`).Scan(&docActions); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"doc.created", "doc.updated", "attachment.uploaded", "attachment.deleted"} {
		if !strings.Contains(docActions, action) {
			t.Fatalf("missing %s in %s", action, docActions)
		}
	}
}
