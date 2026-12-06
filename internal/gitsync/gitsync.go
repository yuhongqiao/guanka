// Package gitsync fetches one branch of a repository into a local directory.
// It only reads. The address, branch, and credential are arguments to git,
// never a shell command.
package gitsync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

const fetchTimeout = 60 * time.Second

// ErrEscape means the path leaves the document directory or is a symlink.
var ErrEscape = errors.New("path escapes the repository")

// ErrSecret means the path is a certificate, a password file, or node_modules.
var ErrSecret = errors.New("secret file")

// ErrTooLarge means one file is over the read limit.
var ErrTooLarge = errors.New("file is too large")

// Request is one fetch. Dir is the mirror directory. Previous is the last
// commit we already indexed; empty means this is the first fetch.
type Request struct {
	URL        string
	Branch     string
	Credential string
	Dir        string
	Previous   string
}

// Result is the work tree after a fetch.
// Blobs maps a path from the repository root to its git object id.
// An empty map means the tree has no files. A nil map means the caller
// did not ask git, so the indexer must not treat every file as unchanged.
type Result struct {
	Dir     string
	Commit  string
	Changed int
	Author  string
	When    time.Time
	Blobs   map[string]string
}

// Fetch clones or updates Branch and checks that commit out. A failed first
// clone removes Dir when its base name is a repository id.
func Fetch(ctx context.Context, req Request) (Result, error) {
	if strings.TrimSpace(req.Dir) == "" || strings.TrimSpace(req.URL) == "" || strings.TrimSpace(req.Branch) == "" {
		return Result{}, errors.New("git fetch needs an address, a branch, and a directory")
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	env, cleanup, err := gitEnv(req.Credential)
	if err != nil {
		return Result{}, err
	}
	defer cleanup()

	if err := os.MkdirAll(req.Dir, 0o750); err != nil {
		return Result{}, scrubErr(err, req.Credential)
	}
	if err := syncMirror(ctx, req, env); err != nil {
		return Result{}, err
	}

	commitOut, err := runGitOutput(ctx, req.Dir, env, "-c", "safe.directory=*", "rev-parse", "HEAD")
	if err != nil {
		return Result{}, err
	}
	changed, err := changedCount(ctx, req.Dir, env, strings.TrimSpace(req.Previous))
	if err != nil {
		return Result{}, err
	}
	author, when := headAuthor(ctx, req.Dir, env)
	blobs, err := fileBlobs(ctx, req.Dir, env)
	if err != nil {
		return Result{}, err
	}
	return Result{
		Dir:     req.Dir,
		Commit:  strings.TrimSpace(string(commitOut)),
		Changed: changed,
		Author:  author,
		When:    when,
		Blobs:   blobs,
	}, nil
}

// Read returns one file under the document directory. Symlinks and secret-like
// paths are refused. max is the most bytes it will read.
func Read(root, docDir, rel string, max int64) ([]byte, error) {
	rel, ok := domain.SafeRel(rel)
	if !ok {
		return nil, ErrEscape
	}
	if domain.SecretPath(rel) {
		return nil, ErrSecret
	}
	parts := splitParts(docDir)
	parts = append(parts, splitParts(rel)...)
	full, info, err := walkSafe(root, parts)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, os.ErrNotExist
	}
	if max > 0 && info.Size() > max {
		return nil, ErrTooLarge
	}
	file, err := os.Open(full)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	limit := info.Size()
	if max > 0 && limit > max {
		limit = max
	}
	buf := make([]byte, limit)
	n, err := file.Read(buf)
	if err != nil && n == 0 {
		return nil, err
	}
	return buf[:n], nil
}

// Scrub removes a credential from text git or a proxy might have echoed.
func Scrub(text, secret string) string {
	if secret == "" || text == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "[redacted]")
}

// Quoted text, raw URLs, and git@host:path are addresses. A repository name
// such as openssl must not decide the category, so they are removed first.
// A quote starts only at the beginning or after a non-letter, non-digit, and
// does not cross a line. An apostrophe in don't or couldn't is not a quote.
var (
	quotedAddress = regexp.MustCompile(`(^|[^\pL\pN])'[^'\n]*'`)
	urlAddress    = regexp.MustCompile(`(?i)\b(?:https?|ssh)://\S+`)
	scpAddress    = regexp.MustCompile(`\bgit@[^:\s]+:\S+`)
	extraSpace    = regexp.MustCompile(`\s+`)
)

// FailureReason classifies a git error. It returns only auth, not_found,
// network, or other, never the original text. Call it on scrubbed text.
func FailureReason(text string) string {
	lower := strings.ToLower(stripAddresses(text))
	switch {
	case hasAny(lower,
		"authentication failed",
		"could not read username",
		"permission denied (publickey",
		"permission denied, please try again",
		"publickey",
		"access denied",
		"terminal prompts disabled",
		"returned error: 401",
		"returned error: 403",
	):
		return "auth"
	case hasAny(lower,
		"repository not found",
		"returned error: 404",
		"does not appear to be a git repository",
		"couldn't find remote ref",
		"could not find remote ref",
	) || (strings.Contains(lower, "remote branch") && strings.Contains(lower, "not found")):
		return "not_found"
	case hasAny(lower,
		"could not resolve host",
		"could not resolve proxy",
		"couldn't connect to server",
		"connection timed out",
		"operation timed out",
		"timed out",
		"failed to connect",
		"connection refused",
		"connection reset",
		"the remote end hung up unexpectedly",
		"ssl",
		"tls",
		"certificate",
		"x509",
	):
		return "network"
	default:
		return "other"
	}
}

func stripAddresses(text string) string {
	text = quotedAddress.ReplaceAllString(text, "${1} ")
	text = urlAddress.ReplaceAllString(text, " ")
	text = scpAddress.ReplaceAllString(text, " ")
	return strings.TrimSpace(extraSpace.ReplaceAllString(text, " "))
}

func hasAny(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func splitParts(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "." {
		return nil
	}
	cleaned, ok := domain.SafeRel(raw)
	if !ok {
		return []string{".."}
	}
	return strings.Split(cleaned, "/")
}

func walkSafe(root string, parts []string) (string, os.FileInfo, error) {
	current := root
	info, err := os.Lstat(current)
	if err != nil {
		return "", nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", nil, ErrEscape
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, `/\`) {
			return "", nil, ErrEscape
		}
		current = filepath.Join(current, part)
		info, err = os.Lstat(current)
		if err != nil {
			return "", nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", nil, ErrEscape
		}
	}
	rel, err := filepath.Rel(root, current)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", nil, ErrEscape
	}
	return current, info, nil
}

func gitEnv(credential string) ([]string, func(), error) {
	home, err := os.MkdirTemp("", "guanka-git-")
	if err != nil {
		return nil, func() {}, err
	}
	cleanup := func() { _ = os.RemoveAll(home) }
	config := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(config, nil, 0o600); err != nil {
		cleanup()
		return nil, func() {}, err
	}
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"TMPDIR=" + home,
		"GIT_CONFIG_GLOBAL=" + config,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
	}
	if credential == "" {
		return env, cleanup, nil
	}
	if strings.Contains(credential, "PRIVATE KEY") {
		keyPath := filepath.Join(home, "deploy-key")
		if strings.ContainsAny(keyPath, "'\n\"") {
			cleanup()
			return nil, func() {}, errors.New("the key path is not usable")
		}
		if err := os.WriteFile(keyPath, []byte(credential), 0o600); err != nil {
			cleanup()
			return nil, func() {}, err
		}
		env = append(env, "GIT_SSH_COMMAND=ssh -i '"+keyPath+"' -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new")
		return env, cleanup, nil
	}
	if strings.ContainsAny(credential, "\r\n\x00") {
		cleanup()
		return nil, func() {}, errors.New("the credential is not usable")
	}
	env = append(env,
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=http.extraheader",
		"GIT_CONFIG_VALUE_0=Authorization: Bearer "+credential,
	)
	return env, cleanup, nil
}

func runGit(ctx context.Context, dir string, env []string, args ...string) error {
	_, err := runGitOutput(ctx, dir, env, args...)
	return err
}

func runGitOutput(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = env
	// git clone starts git-remote-http. Killing only the parent leaves that
	// child holding the pipes, so a timeout would never return.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		text := strings.TrimSpace(Scrub(string(out), credentialFrom(env)))
		// A deadline is the fetch timeout. A cancelled context, such as shutdown, is not.
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("git: timed out: %s", text)
		}
		return nil, fmt.Errorf("git: %s", text)
	}
	return out, nil
}

// syncMirror clones when the directory is new. An existing mirror is fetched
// only when origin is still this address. A different address is another
// repository, so the mirror is deleted and cloned again. removeNewMirror
// deletes only a directory named with a repository id.
func syncMirror(ctx context.Context, req Request, env []string) error {
	gitDir := filepath.Join(req.Dir, ".git")
	if _, err := os.Stat(gitDir); err != nil {
		return cloneMirror(ctx, req, env)
	}
	origin, err := runGitOutput(ctx, req.Dir, env, "-c", "safe.directory=*", "remote", "get-url", "origin")
	if err != nil {
		return err
	}
	if sameAddress(string(origin), req.URL) {
		if err := runGit(ctx, req.Dir, env, "-c", "safe.directory=*", "fetch", "--no-tags", "origin", req.Branch); err != nil {
			return err
		}
		return runGit(ctx, req.Dir, env, "-c", "safe.directory=*", "reset", "--hard", "FETCH_HEAD")
	}
	removeNewMirror(req.Dir)
	if _, statErr := os.Stat(req.Dir); !os.IsNotExist(statErr) {
		return errors.New("refusing to replace a mirror whose name is not a repository id")
	}
	if err := os.MkdirAll(req.Dir, 0o750); err != nil {
		return scrubErr(err, req.Credential)
	}
	return cloneMirror(ctx, req, env)
}

func cloneMirror(ctx context.Context, req Request, env []string) error {
	args := []string{"-c", "safe.directory=*", "clone", "--depth", "1", "--single-branch", "--branch", req.Branch, "--", req.URL, req.Dir}
	if err := runGit(ctx, "", env, args...); err != nil {
		removeNewMirror(req.Dir)
		return err
	}
	return nil
}

func sameAddress(origin, want string) bool {
	return strings.TrimSpace(origin) == strings.TrimSpace(want)
}

func credentialFrom(env []string) string {
	for _, item := range env {
		if value, ok := strings.CutPrefix(item, "GIT_CONFIG_VALUE_0=Authorization: Bearer "); ok {
			return value
		}
	}
	return ""
}

func scrubErr(err error, secret string) error {
	if err == nil {
		return nil
	}
	return errors.New(Scrub(err.Error(), secret))
}

func changedCount(ctx context.Context, dir string, env []string, previous string) (int, error) {
	if previous != "" {
		out, err := runGitOutput(ctx, dir, env, "-c", "safe.directory=*", "diff", "--name-status", previous, "HEAD")
		if err == nil {
			return countLines(out), nil
		}
	}
	out, err := runGitOutput(ctx, dir, env, "-c", "safe.directory=*", "ls-files")
	if err != nil {
		return 0, err
	}
	return countLines(out), nil
}

// fileBlobs reads `git ls-files -s`. quotepath is off so a Chinese path is
// the raw bytes, not an octal escape. The object id is the blob; the file
// itself is not hashed again.
func fileBlobs(ctx context.Context, dir string, env []string) (map[string]string, error) {
	out, err := runGitOutput(ctx, dir, env, "-c", "safe.directory=*", "-c", "core.quotepath=false", "ls-files", "-s")
	if err != nil {
		return nil, err
	}
	blobs := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if line == "" {
			continue
		}
		meta, rel, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) < 3 || fields[2] != "0" {
			continue
		}
		blobs[rel] = fields[1]
	}
	return blobs, nil
}

func countLines(raw []byte) int {
	n := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

func headAuthor(ctx context.Context, dir string, env []string) (string, time.Time) {
	out, err := runGitOutput(ctx, dir, env, "-c", "safe.directory=*", "log", "-1", "--format=%an%x1f%cI")
	if err != nil {
		return "", time.Time{}
	}
	name, stamp, ok := strings.Cut(strings.TrimSpace(string(out)), "\x1f")
	if !ok {
		return strings.TrimSpace(name), time.Time{}
	}
	when, err := time.Parse(time.RFC3339, strings.TrimSpace(stamp))
	if err != nil {
		return strings.TrimSpace(name), time.Time{}
	}
	return strings.TrimSpace(name), when
}

func removeNewMirror(dir string) {
	if _, err := uuid.Parse(filepath.Base(dir)); err != nil {
		return
	}
	_ = os.RemoveAll(dir)
}
