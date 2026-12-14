package httpapi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/store/storetest"
)

func TestDocAndAttachmentHTTP(t *testing.T) {
	pool := storetest.Pool(t)
	svc := app.New(pool)
	svc.SetFiles(t.TempDir(), 1<<20)
	if _, err := svc.BootstrapAdmin(t.Context(), "ada@example.com", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	handler := New(Deps{Service: svc, Config: config.Config{PublicURL: "http://localhost:3000"}})
	cookie := loginCookie(t, handler, "ada@example.com", "correct-horse-1", "192.0.2.80")

	rec := serve(handler, apiJSON(http.MethodPost, "/api/projects", `{"code":"shop","name":"门店"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("project %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodPost, "/api/projects/shop/docs", `{"path":"方案/接口","title":"接口","body":"见 REQ-001\n\n<script>alert(1)</script>"}`, cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("doc %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID   string `json:"id"`
		HTML string `json:"html"`
		Body string `json:"body"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("id: %v %s", err, rec.Body.String())
	}
	if strings.Contains(strings.ToLower(created.HTML), "<script") || strings.Contains(created.HTML, "alert") || !strings.Contains(created.Body, "<script>") {
		t.Fatalf("html %s", created.HTML)
	}

	rec = serve(handler, attachmentRequest(t, created.ID, cookie, false))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing header %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, attachmentRequest(t, created.ID, cookie, true))
	if rec.Code != http.StatusOK {
		t.Fatalf("upload %d %s", rec.Code, rec.Body.String())
	}
	var file struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &file); err != nil || file.ID == "" {
		t.Fatal(rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/attachments/"+file.ID, "", cookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("download %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Security-Policy") != "sandbox" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers: %v", rec.Header())
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "note.txt") || rec.Body.String() != "hello" {
		t.Fatalf("file %q %s", rec.Header().Get("Content-Disposition"), rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/attachments/"+file.ID, "", nil))
	if rec.Code != http.StatusUnauthorized || decodeError(t, rec).Code != "UNAUTHENTICATED" {
		t.Fatalf("anonymous download %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(handler, apiJSON(http.MethodGet, "/api/projects/shop/attachments/"+file.ID+"?thumbnail=true", "", cookie))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("text thumbnail: %d", rec.Code)
	}
	var source bytes.Buffer
	if err := png.Encode(&source, image.NewRGBA(image.Rect(0, 0, 640, 320))); err != nil {
		t.Fatal(err)
	}
	rec = serve(handler, uploadDocFile(t, created.ID, cookie, true, "sample.png", source.Bytes()))
	if err := json.Unmarshal(rec.Body.Bytes(), &file); err != nil || rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	path := "/api/projects/shop/attachments/" + file.ID + "?thumbnail=true"
	for range 2 {
		rec = serve(handler, apiJSON(http.MethodGet, path, "", cookie))
		cfg, err := jpeg.DecodeConfig(rec.Body)
		if rec.Code != http.StatusOK || err != nil || cfg.Width != 192 || cfg.Height != 96 || rec.Header().Get("Content-Type") != "image/jpeg" {
			t.Fatalf("thumbnail: %d %+v %v", rec.Code, cfg, err)
		}
	}
	if r := serve(handler, apiJSON(http.MethodGet, path, "", nil)); r.Code != http.StatusUnauthorized {
		t.Fatalf("thumbnail without viewer: %d", r.Code)
	}
	if r := serve(handler, apiJSON(http.MethodGet, strings.Replace(path, "/shop/", "/other/", 1), "", cookie)); r.Code != http.StatusNotFound {
		t.Fatalf("wrong project: %d", r.Code)
	}
	if r := serve(handler, apiJSON(http.MethodDelete, "/api/projects/shop/attachments/"+file.ID, "{}", cookie)); r.Code != http.StatusNoContent {
		t.Fatalf("delete %d %s", r.Code, r.Body.String())
	}
	if r := serve(handler, apiJSON(http.MethodGet, path, "", cookie)); r.Code != http.StatusNotFound {
		t.Fatalf("deleted thumbnail: %d", r.Code)
	}
}

func attachmentRequest(t *testing.T, docID string, cookie *http.Cookie, header bool) *http.Request {
	t.Helper()
	return uploadDocFile(t, docID, cookie, header, "note.txt", []byte("hello"))
}

func uploadDocFile(t *testing.T, docID string, cookie *http.Cookie, header bool, name string, data []byte) *http.Request {
	t.Helper()
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	if err := form.WriteField("objectType", "doc"); err != nil {
		t.Fatal(err)
	}
	if err := form.WriteField("objectId", docID); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/projects/shop/attachments", body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	if header {
		req.Header.Set("X-Guanka-Upload", "1")
	}
	req.AddCookie(cookie)
	req.RemoteAddr = "192.0.2.80:9"
	return req
}
