package gitsync

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestFailureReason(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"git: fatal: Authentication failed for 'https://example.com/shop.git'", "auth"},
		{"git: AUTHENTICATION FAILED", "auth"},
		{"git: fatal: could not read Username for 'http://127.0.0.1:3199/': terminal prompts disabled", "auth"},
		{"git: fatal: unable to access 'http://127.0.0.1:3199/x.git/': The requested URL returned error: 401", "auth"},
		{"git: fatal: unable to access 'http://127.0.0.1:3199/x.git/': The requested URL returned error: 403", "auth"},
		{"git: Permission denied (publickey).", "auth"},
		{"git: Permission denied, please try again.", "auth"},
		{"git: fatal: could not create work tree dir '/tmp/not-allowed': Permission denied", "other"},
		{"git: fatal: repository 'http://127.0.0.1:3199/nope.git/' not found", "not_found"},
		{"git: fatal: repository 'http://127.0.0.1:3199/openssl-tools.git/' not found", "not_found"},
		{"git: fatal: unable to access 'http://127.0.0.1:3199/x.git/': The requested URL returned error: 404", "not_found"},
		{"git: fatal: '/tmp/empty' does not appear to be a git repository", "not_found"},
		{"git: warning: Could not find remote branch nope to clone.\nfatal: Remote branch nope not found in upstream origin", "not_found"},
		{"git: fatal: couldn't find remote ref refs/heads/main", "not_found"},
		{"git: fatal: could not find remote ref refs/heads/main", "not_found"},
		{"git: fatal: Could not resolve host: git.example", "network"},
		{"git: fatal: unable to access 'http://127.0.0.1:1/x.git/': Failed to connect to 127.0.0.1 port 1 after 0 ms: Couldn't connect to server", "network"},
		{"git: fatal: unable to access 'https://127.0.0.1:9/demo.git/': error:0A00010B:SSL routines::wrong version number", "network"},
		{"git: ssh: connect to host 127.0.0.1 port 1: Connection refused", "network"},
		{"git: fatal: Could not resolve proxy: proxy.example", "network"},
		{"git: fatal: unable to access 'http://127.0.0.1:9/x.git/': Operation timed out", "network"},
		{"git: fatal: the remote end hung up unexpectedly", "network"},
		{"git: fatal: unable to access 'http://127.0.0.1:9/x.git/': Recv failure: Connection reset by peer", "network"},
		{"git: timed out: Cloning into '/tmp/mirrors/11111111-1111-1111-1111-111111111111'...", "network"},
		{"git: SSL certificate problem: unable to get local issuer certificate", "network"},
		{"git: tls: failed to verify certificate: x509: certificate signed by unknown authority", "network"},
		{"git: fatal: pack file is corrupt", "other"},
		{"git: remote: The project you were looking for could not be found or you don't have permission to view it.\nfatal: repository 'https://gitlab.example.com/group/project.git/' not found", "not_found"},
		{"git: remote: we couldn't find it\nfatal: repository 'https://git.example.com/x.git/' not found", "not_found"},
		{"git: remote: Repository not found.\nfatal: repository 'https://github.example.com/x/y.git/' not found", "not_found"},
		{"git: remote: [session-1f2] 404 not found!\nfatal: repository 'https://gitee.example.com/x/y.git/' not found", "not_found"},
		{"git: remote: You are not allowed to download code from this project.\nfatal: unable to access 'https://gitlab.example.com/x/y.git/': The requested URL returned error: 403", "auth"},
		{"git: remote: [session-1f2] Incorrect username or password (access token)\nfatal: Authentication failed for 'https://gitee.example.com/x/y.git/'", "auth"},
		{"git: git@gitee.example.com: Permission denied (publickey).\nfatal: Could not read from remote repository.", "auth"},
		{"git: fatal: unable to access 'http://127.0.0.1:1/x.git/': Failed to connect to 127.0.0.1 port 1 after 0 ms: Couldn't connect to server", "network"},
		{"git: ", "other"},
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
	if strings.Contains(err.Error(), "timed out") {
		t.Fatalf("cancel looked like a timeout: %s", err)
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

func TestFetchClassifiesGitItself(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{http.StatusNotFound, http.StatusUnauthorized, http.StatusForbidden} {
		want := "not_found"
		if status != http.StatusNotFound {
			want = "auth"
		}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "no", status)
		}))
		got, text := fetchReason(t, context.Background(), server.URL+"/nope.git", "main")
		server.Close()
		if got != want {
			t.Fatalf("HTTP %d → %s (%s)", status, got, text)
		}
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	if got, text := fetchReason(t, context.Background(), "http://"+closed+"/x.git", "main"); got != "network" {
		t.Fatalf("closed port → %s (%s)", got, text)
	}

	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer plain.Close()
	httpsURL := "https://" + strings.TrimPrefix(plain.URL, "http://") + "/demo.git"
	if got, text := fetchReason(t, context.Background(), httpsURL, "main"); got != "network" {
		t.Fatalf("https on http → %s (%s)", got, text)
	}

	src := gitRepo(t)
	write(t, src, "README.md", "hi\n")
	gitCommit(t, src, "one")
	if got, text := fetchReason(t, context.Background(), src, "nope"); got != "not_found" {
		t.Fatalf("missing branch → %s (%s)", got, text)
	}

	hang, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var held []net.Conn
	go func() {
		for {
			conn, acceptErr := hang.Accept()
			if acceptErr != nil {
				return
			}
			mu.Lock()
			held = append(held, conn)
			mu.Unlock()
		}
	}()
	defer func() {
		_ = hang.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range held {
			_ = conn.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	got, text := fetchReason(t, ctx, "http://"+hang.Addr().String()+"/x.git", "main")
	if got != "network" || !strings.Contains(text, "timed out") {
		t.Fatalf("timeout → %s (%s)", got, text)
	}
}

func TestFetchReclonesWhenTheAddressChanges(t *testing.T) {
	a := gitRepo(t)
	write(t, a, "README.md", "from-a\n")
	gitCommit(t, a, "a")
	b := gitRepo(t)
	write(t, b, "README.md", "from-b\n")
	gitCommit(t, b, "b")

	dir := filepath.Join(t.TempDir(), uuid.NewString())
	first, err := Fetch(context.Background(), Request{URL: a, Branch: "main", Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if first.Commit != gitHead(t, a) {
		t.Fatalf("first HEAD %s, source %s", first.Commit, gitHead(t, a))
	}
	marker := filepath.Join(dir, ".git", "guanka-keep")
	if err := os.WriteFile(marker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := Fetch(context.Background(), Request{URL: a, Branch: "main", Dir: dir, Previous: first.Commit})
	if err != nil {
		t.Fatal(err)
	}
	if again.Commit != first.Commit {
		t.Fatalf("same address moved HEAD to %s", again.Commit)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("same address recloned")
	}

	gitRun(t, a, "checkout", "-b", "other")
	write(t, a, "other.txt", "other\n")
	gitCommit(t, a, "other")
	gitRun(t, a, "checkout", "main")
	if _, err := Fetch(context.Background(), Request{URL: a, Branch: "other", Dir: dir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("a new branch recloned")
	}
	other, err := os.ReadFile(filepath.Join(dir, "other.txt"))
	if err != nil || !strings.Contains(string(other), "other") {
		t.Fatal(err, string(other))
	}

	second, err := Fetch(context.Background(), Request{URL: b, Branch: "main", Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if second.Commit != gitHead(t, b) {
		t.Fatalf("second HEAD %s, source %s", second.Commit, gitHead(t, b))
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("old mirror kept after the address changed")
	}
	body, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil || string(body) != "from-b\n" {
		t.Fatal(err, string(body))
	}

	missing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusNotFound)
	}))
	defer missing.Close()
	_, err = Fetch(context.Background(), Request{URL: missing.URL + "/nope.git", Branch: "main", Dir: dir})
	if err == nil || FailureReason(err.Error()) != "not_found" {
		t.Fatalf("missing address → %v", err)
	}
}

func TestFetchWillNotDeleteAMirrorThatIsNotARepositoryID(t *testing.T) {
	a := gitRepo(t)
	write(t, a, "README.md", "from-a\n")
	gitCommit(t, a, "a")
	b := gitRepo(t)
	write(t, b, "README.md", "from-b\n")
	gitCommit(t, b, "b")
	dir := filepath.Join(t.TempDir(), "not-a-repo-id")
	if _, err := Fetch(context.Background(), Request{URL: a, Branch: "main", Dir: dir}); err != nil {
		t.Fatal(err)
	}
	if _, err := Fetch(context.Background(), Request{URL: b, Branch: "main", Dir: dir}); err == nil {
		t.Fatal("replaced a directory that is not a repository id")
	}
	body, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil || string(body) != "from-a\n" {
		t.Fatal(err, string(body))
	}
}

func fetchReason(t *testing.T, ctx context.Context, rawURL, branch string) (string, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), uuid.NewString())
	_, err := Fetch(ctx, Request{URL: rawURL, Branch: branch, Dir: dir})
	if err == nil {
		t.Fatalf("fetch %s succeeded", rawURL)
	}
	return FailureReason(err.Error()), err.Error()
}

func gitHead(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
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
