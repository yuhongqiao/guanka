package lint

import (
	"os"
	"path/filepath"
	"testing"

	"guanka/internal/domain"
)

func TestScanSkipsSymlinksAndNodeModules(t *testing.T) {
	root := t.TempDir()
	write(t, root, "docs/1_需求/REQ-001.md", "# 收银\n\n验收标准\n能结账\n")
	write(t, root, "docs/node_modules/left/index.js", "module.exports = 1\n")
	outside := filepath.Join(root, "outside.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "docs", "2_原型"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "docs", "2_原型", "link.html")); err != nil {
		t.Fatal(err)
	}

	files, err := Scan(root, "docs", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]domain.RepoFile{}
	for _, file := range files {
		got[file.Path] = file
	}
	if _, ok := got["1_需求/REQ-001.md"]; !ok {
		t.Fatalf("files %+v", files)
	}
	if !got["1_需求/REQ-001.md"].Text || !contains(got["1_需求/REQ-001.md"].Body, "验收标准") {
		t.Fatal(got["1_需求/REQ-001.md"])
	}
	if _, ok := got["node_modules"]; !ok {
		t.Fatal("node_modules missing", files)
	}
	if _, ok := got["node_modules/left/index.js"]; ok {
		t.Fatal("walked node_modules")
	}
	if _, ok := got["2_原型/link.html"]; ok {
		t.Fatal("followed a symlink")
	}
	issues := Check("zh", files, []string{"REQ-001"})
	if !hasRule(issues, "node_modules", "secret_file") {
		t.Fatal(issues)
	}
}

func TestScanCapsTheTree(t *testing.T) {
	root := t.TempDir()
	write(t, root, "docs/1_需求/a.md", "12345")
	write(t, root, "docs/1_需求/b.md", "12345")
	_, err := Scan(root, "docs", Limits{MaxBytes: 8, MaxFile: 100, MaxFiles: 10})
	if err != ErrTooLarge {
		t.Fatal(err)
	}
	_, err = Scan(root, "docs", Limits{MaxBytes: 1000, MaxFile: 100, MaxFiles: 1})
	if err != ErrTooLarge {
		t.Fatal(err)
	}
	files, err := Scan(root, "missing", DefaultLimits())
	if err != nil || len(files) != 0 {
		t.Fatal(err, files)
	}
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o640); err != nil {
		t.Fatal(err)
	}
}

func contains(body, part string) bool {
	return len(body) >= len(part) && (body == part || len(part) == 0 || (len(body) > 0 && (stringIndex(body, part) >= 0)))
}

func stringIndex(body, part string) int {
	for i := 0; i+len(part) <= len(body); i++ {
		if body[i:i+len(part)] == part {
			return i
		}
	}
	return -1
}

func hasRule(issues []domain.LintIssue, path, rule string) bool {
	for _, issue := range issues {
		if issue.Path == path && issue.Rule == rule {
			return true
		}
	}
	return false
}
