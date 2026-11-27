package files_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"guanka/internal/files"
)

func TestSaveOnceAndRejectOversize(t *testing.T) {
	dir := t.TempDir()
	store := files.Store{Dir: dir, MaxBytes: 4}
	first, n, err := store.Save(strings.NewReader("abcd"))
	if err != nil || n != 4 || len(first) != 64 {
		t.Fatalf("save = %s %d %v", first, n, err)
	}
	second, _, err := store.Save(strings.NewReader("abcd"))
	if err != nil || second != first {
		t.Fatalf("second = %s %v", second, err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "*", "*"))
	if len(matches) != 1 {
		t.Fatalf("copies = %d", len(matches))
	}
	_, _, err = store.Save(strings.NewReader("abcde"))
	if !errors.Is(err, files.ErrTooLarge) || files.HTTPStatus(err) != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize: %v", err)
	}
	f, err := store.Open(first)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	body, _ := io.ReadAll(f)
	if !bytes.Equal(body, []byte("abcd")) {
		t.Fatalf("body = %q", body)
	}
}

func TestDownloadHeaders(t *testing.T) {
	h := http.Header{}
	files.DownloadHeaders(h, "shot.png", "image/png")
	if h.Get("Content-Type") != "image/png" || h.Get("Content-Disposition") != "" {
		t.Fatalf("image headers: %v", h)
	}
	if h.Get("Content-Security-Policy") != "sandbox" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("safety headers: %v", h)
	}
	h = http.Header{}
	files.DownloadHeaders(h, `plan".md`, "text/markdown")
	if !strings.Contains(h.Get("Content-Disposition"), "attachment") || !strings.Contains(h.Get("Content-Disposition"), `plan\".md`) {
		t.Fatalf("download headers: %v", h)
	}
}

func TestMissingDirectoryIsCreated(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	store := files.Store{Dir: dir, MaxBytes: 10}
	if _, _, err := store.Save(strings.NewReader("hi")); err != nil {
		t.Fatal(err)
	}
}
