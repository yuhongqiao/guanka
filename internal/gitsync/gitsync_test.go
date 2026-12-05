package gitsync

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestFailureReason(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"fatal: Authentication failed for 'https://example.com/shop.git'", "auth"},
		{"AUTHENTICATION FAILED", "auth"},
		{"could not read Username for 'https://example.com': terminal prompts disabled", "auth"},
		{"Permission denied (publickey).", "auth"},
		{"remote: Repository not found.", "not_found"},
		{"Remote branch main not found", "not_found"},
		{"fatal: couldn't find remote ref refs/heads/main", "not_found"},
		{"fatal: could not find remote ref refs/heads/main", "not_found"},
		{"fatal: Could not resolve host: git.example", "network"},
		{"Connection timed out", "network"},
		{"Failed to connect to 10.0.0.1 port 443", "network"},
		{"Connection refused", "network"},
		{"SSL certificate problem: unable to get local issuer certificate", "network"},
		{"tls: failed to verify certificate: x509: certificate signed by unknown authority", "network"},
		{"fatal: pack file is corrupt", "other"},
		{"", "other"},
	}
	for _, tt := range cases {
		got := FailureReason(tt.in)
		if got != tt.want {
			t.Errorf("%q → %q, want %q", tt.in, got, tt.want)
		}
		if tt.in != "" && strings.Contains(got, tt.in) {
			t.Errorf("echoed %q", tt.in)
		}
	}
}

func TestFetchReadsOnlyTheBranch(t *testing.T) {
	src := gitRepo(t)
	write(t, src, "docs/1_需求/REQ-001.md", "# 收银\n")
	gitCommit(t, src, "first")
	gitRun(t, src, "checkout", "-b", "other")
	write(t, src, "docs/other.md", "other")
	gitCommit(t, src, "other")
	gitRun(t, src, "checkout", "main")

	mirror := filepath.Join(t.TempDir(), uuid.NewString())
	first, err := Fetch(context.Background(), Request{URL: src, Branch: "main", Dir: mirror, Credential: "shop-token-not-real"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Commit == "" || first.Changed != 1 || first.Author == "" || first.When.IsZero() {
		t.Fatalf("first %+v", first)
	}
	if _, err := os.Stat(filepath.Join(mirror, "docs", "other.md")); !os.IsNotExist(err) {
		t.Fatal("fetched the other branch")
	}
	if body, err := os.ReadFile(filepath.Join(mirror, "docs", "1_需求", "REQ-001.md")); err != nil || !strings.Contains(string(body), "收银") {
		t.Fatal(err, string(body))
	}
	assertNoToken(t, mirror, "shop-token-not-real")

	write(t, src, "docs/1_需求/REQ-002.md", "# 退货\n")
	gitCommit(t, src, "second")
	second, err := Fetch(context.Background(), Request{URL: src, Branch: "main", Dir: mirror, Previous: first.Commit})
	if err != nil {
		t.Fatal(err)
	}
	if second.Changed != 1 || second.Commit == first.Commit {
		t.Fatalf("second %+v", second)
	}
}

func TestBlobsFollowFileContent(t *testing.T) {
	src := gitRepo(t)
	write(t, src, "docs/1_需求/REQ-001.md", "# 收银\n")
	write(t, src, "docs/keep.txt", "same\n")
	gitCommit(t, src, "first")

	mirror := filepath.Join(t.TempDir(), uuid.NewString())
	first, err := Fetch(context.Background(), Request{URL: src, Branch: "main", Dir: mirror})
	if err != nil {
		t.Fatal(err)
	}
	reqBlob := first.Blobs["docs/1_需求/REQ-001.md"]
	keepBlob := first.Blobs["docs/keep.txt"]
	if len(reqBlob) != 40 || len(keepBlob) != 40 || reqBlob == keepBlob {
		t.Fatalf("blobs %+v", first.Blobs)
	}

	write(t, src, "docs/keep.txt", "changed\n")
	gitCommit(t, src, "second")
	second, err := Fetch(context.Background(), Request{URL: src, Branch: "main", Dir: mirror, Previous: first.Commit})
	if err != nil {
		t.Fatal(err)
	}
	if second.Blobs["docs/1_需求/REQ-001.md"] != reqBlob {
		t.Fatalf("untouched file changed object id: %s", second.Blobs["docs/1_需求/REQ-001.md"])
	}
	if second.Blobs["docs/keep.txt"] == keepBlob || len(second.Blobs["docs/keep.txt"]) != 40 {
		t.Fatalf("edited file kept object id %s", second.Blobs["docs/keep.txt"])
	}

	write(t, src, "docs/keep.txt", "same\n")
	gitCommit(t, src, "restored")
	third, err := Fetch(context.Background(), Request{URL: src, Branch: "main", Dir: mirror, Previous: second.Commit})
	if err != nil {
		t.Fatal(err)
	}
	if third.Blobs["docs/keep.txt"] != keepBlob || third.Blobs["docs/1_需求/REQ-001.md"] != reqBlob {
		t.Fatalf("restored blobs %+v, want %s and %s", third.Blobs, reqBlob, keepBlob)
	}
}

func TestFailedCloneScrubsTheCredential(t *testing.T) {
	token := "shop-token-not-real"
	dir := filepath.Join(t.TempDir(), uuid.NewString())
	_, err := Fetch(context.Background(), Request{
		URL: "https://example.invalid/no-such-shop.git", Branch: "main", Credential: token, Dir: dir,
	})
	if err == nil || strings.Contains(err.Error(), token) {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(dir); !os.IsNotExist(statErr) {
		t.Fatal("failed clone left the mirror")
	}
}

func TestCancelledFetch(t *testing.T) {
	src := gitRepo(t)
	write(t, src, "README.md", "hi")
	gitCommit(t, src, "one")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	dir := filepath.Join(t.TempDir(), uuid.NewString())
	_, err := Fetch(ctx, Request{URL: src, Branch: "main", Dir: dir})
	if err == nil {
		t.Fatal("cancelled fetch succeeded")
	}
}

func TestReadRejectsEscapeSymlinkAndSecret(t *testing.T) {
	root := t.TempDir()
	write(t, root, "docs/1_需求/a.md", "hello")
	write(t, root, "secret.txt", "no")
	write(t, root, "docs/password.txt", "hidden")
	if err := os.Symlink(filepath.Join(root, "secret.txt"), filepath.Join(root, "docs", "link.md")); err != nil {
		t.Fatal(err)
	}
	body, err := Read(root, "docs", "1_需求/a.md", 100)
	if err != nil || string(body) != "hello" {
		t.Fatal(err, string(body))
	}
	if _, err := Read(root, "docs", "../secret.txt", 100); err != ErrEscape {
		t.Fatal(err)
	}
	if _, err := Read(root, "docs", "link.md", 100); err != ErrEscape {
		t.Fatal(err)
	}
	if _, err := Read(root, "docs", "password.txt", 100); err != ErrSecret {
		t.Fatal(err)
	}
	write(t, root, "docs/big.txt", "0123456789")
	if _, err := Read(root, "docs", "big.txt", 4); err != ErrTooLarge {
		t.Fatal(err)
	}
}

func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	gitRun(t, dir, "init")
	gitRun(t, dir, "checkout", "-b", "main")
	gitRun(t, dir, "config", "user.email", "dev@example.com")
	gitRun(t, dir, "config", "user.name", "Dev")
	return dir
}

func gitCommit(t *testing.T, dir, message string) {
	t.Helper()
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-m", message)
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v %s", strings.Join(args, " "), err, out)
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

func assertNoToken(t *testing.T, root, token string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(body), token) {
			t.Fatalf("credential stored in %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
