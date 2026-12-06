package domain

import (
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Repo binding and the seven document checks in 总体方案 §12. The checks are pure:
// the caller hands in the files it already read. Nothing here touches git or disk.

const (
	// CodeRepoNotBound refuses a sync before a repository is saved.
	CodeRepoNotBound RuleCode = "REPO_NOT_BOUND"
)

const (
	maxRepoURL        = 500
	maxRepoBranch     = 200
	maxRepoDir        = 200
	maxRepoCredential = 8000
)

// Folder is one directory the convention allows under the document root.
type Folder struct {
	Name string
	Kind string
}

// LintIssue is one open finding. Rule is stable; the web translates it.
type LintIssue struct {
	Path    string
	Rule    string
	Message string
}

// RepoFile is one file under the document root. Path uses forward slashes and
// is relative to that root. Body is empty when the file is not text.
type RepoFile struct {
	Path string
	Body string
	Text bool
}

var (
	zhFolders = []Folder{
		{Name: "0_管理", Kind: "management"},
		{Name: "1_需求", Kind: "requirement"},
		{Name: "2_原型", Kind: "prototype"},
		{Name: "3_方案", Kind: "design"},
		{Name: "4_开发", Kind: "development"},
		{Name: "5_测试", Kind: "test"},
		{Name: "6_上线", Kind: "release"},
	}
	enFolders = []Folder{
		{Name: "0-management", Kind: "management"},
		{Name: "1-requirements", Kind: "requirement"},
		{Name: "2-prototypes", Kind: "prototype"},
		{Name: "3-design", Kind: "design"},
		{Name: "4-development", Kind: "development"},
		{Name: "5-testing", Kind: "test"},
		{Name: "6-release", Kind: "release"},
	}
	requirementCode = regexp.MustCompile(`REQ-[0-9]{3,}`)
	headerLine      = regexp.MustCompile(`(?i)^\s*(需求|requirements)\s*[:：]\s*(.+)$`)
	markdownLink    = regexp.MustCompile(`\[[^\]]*\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	copyName        = regexp.MustCompile(`(?i)(^|[^a-z])copy([^a-z]|$)`)
)

// Folders returns the directory convention. An unknown convention is empty.
func Folders(convention string) []Folder {
	switch convention {
	case "zh":
		return zhFolders
	case "en":
		return enFolders
	default:
		return nil
	}
}

// CanSyncRepo allows every member except a guest. Binding stays with the manager.
func CanSyncRepo(role Role) *Violation {
	if role == RoleGuest || !role.Valid() {
		return &Violation{Code: CodeForbidden, Message: "a guest cannot sync the repository"}
	}
	return nil
}

// RepoProblems reports fields that cannot be stored. An empty map means the
// values are acceptable. Locations match the JSON body (body.url, …).
func RepoProblems(rawURL, branch, docDir, convention, credential string) map[string]string {
	problems := map[string]string{}
	if msg := repoURLProblem(rawURL); msg != "" {
		problems["body.url"] = msg
	}
	if msg := repoBranchProblem(branch); msg != "" {
		problems["body.branch"] = msg
	}
	if msg := repoDirProblem(docDir); msg != "" {
		problems["body.docDir"] = msg
	}
	if convention != "zh" && convention != "en" {
		problems["body.convention"] = "convention must be zh or en"
	}
	if msg := repoCredentialProblem(credential); msg != "" {
		problems["body.credential"] = msg
	}
	if strings.Contains(credential, "PRIVATE KEY") && !sshURL(rawURL) {
		problems["body.credential"] = "a deploy key needs an ssh address"
	}
	if sshURL(rawURL) && credential != "" && !strings.Contains(credential, "PRIVATE KEY") {
		problems["body.credential"] = "an ssh address needs a deploy key"
	}
	return problems
}

func repoURLProblem(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || utf8.RuneCountInString(raw) > maxRepoURL {
		return "enter an http, https, or ssh repository address"
	}
	if strings.ContainsAny(raw, " \t\r\n") || strings.Contains(raw, "\\") {
		return "the address cannot contain spaces"
	}
	if sshSCP(raw) {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "enter an http, https, or ssh repository address"
	}
	switch parsed.Scheme {
	case "http", "https":
		if parsed.User != nil {
			return "put the token in the credential, not in the address"
		}
	case "ssh":
		if parsed.User != nil {
			if _, has := parsed.User.Password(); has {
				return "put the key in the credential, not in the address"
			}
		}
	default:
		return "enter an http, https, or ssh repository address"
	}
	return ""
}

func sshURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	return sshSCP(raw) || strings.HasPrefix(raw, "ssh://")
}

func sshSCP(raw string) bool {
	at := strings.IndexByte(raw, '@')
	colon := strings.IndexByte(raw, ':')
	if at <= 0 || colon < at+2 || strings.Contains(raw, "://") {
		return false
	}
	return !strings.ContainsAny(raw[colon+1:], " \t")
}

func repoBranchProblem(branch string) string {
	branch = strings.TrimSpace(branch)
	if branch == "" || utf8.RuneCountInString(branch) > maxRepoBranch {
		return "enter a branch name"
	}
	if strings.HasPrefix(branch, "-") || strings.HasPrefix(branch, ".") || strings.Contains(branch, "..") {
		return "that branch name is not allowed"
	}
	if strings.ContainsAny(branch, " \t\r\n~^:\\?*[") || strings.Contains(branch, "@{") {
		return "that branch name is not allowed"
	}
	return ""
}

func repoDirProblem(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" || dir == "." {
		return ""
	}
	if utf8.RuneCountInString(dir) > maxRepoDir {
		return "the document directory is too long"
	}
	if _, ok := SafeRel(dir); !ok {
		return "the document directory must stay inside the repository"
	}
	return ""
}

func repoCredentialProblem(credential string) string {
	if credential == "" {
		return ""
	}
	if utf8.RuneCountInString(credential) > maxRepoCredential || strings.Contains(credential, "\x00") {
		return "the credential is not usable"
	}
	// A deploy key is a PEM block and has to keep its line breaks. A token must
	// stay on one line so it cannot break an HTTP header.
	if strings.Contains(credential, "PRIVATE KEY") {
		return ""
	}
	if strings.ContainsAny(credential, "\r\n") {
		return "the credential is not usable"
	}
	return ""
}

// SafeRel cleans a path relative to the document root. It refuses absolute
// paths, backslashes, and any ".." segment.
func SafeRel(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\\\x00") {
		return "", false
	}
	if strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "~") {
		return "", false
	}
	cleaned := path.Clean(raw)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || path.IsAbs(cleaned) {
		return "", false
	}
	return cleaned, true
}

// FolderKind reports the convention kind of the first directory, and whether
// that directory is one the convention names.
func FolderKind(convention, rel string) (string, bool) {
	rel, ok := SafeRel(rel)
	if !ok {
		return "", false
	}
	first, _, _ := strings.Cut(rel, "/")
	for _, folder := range Folders(convention) {
		if folder.Name == first {
			return folder.Kind, true
		}
	}
	return "", false
}

// RequirementCodes reads REQ codes from a file name and from a leading
// "需求：" / "Requirements:" line.
func RequirementCodes(name, body string) []string {
	seen := map[string]struct{}{}
	add := func(text string) {
		for _, code := range requirementCode.FindAllString(text, -1) {
			seen[code] = struct{}{}
		}
	}
	add(name)
	lines := strings.Split(body, "\n")
	limit := len(lines)
	if limit > 30 {
		limit = 30
	}
	for _, line := range lines[:limit] {
		if headerLine.MatchString(line) {
			add(line)
		}
	}
	out := make([]string, 0, len(seen))
	for code := range seen {
		out = append(out, code)
	}
	sort.Strings(out)
	return out
}

// JoinCodes stores several codes in the single column the table has.
func JoinCodes(codes []string) string {
	if len(codes) == 0 {
		return ""
	}
	cloned := append([]string(nil), codes...)
	sort.Strings(cloned)
	return strings.Join(cloned, ",")
}

// SplitCodes reverses JoinCodes. An empty column is an empty slice, not nil.
func SplitCodes(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	if len(out) == 0 {
		return []string{}
	}
	return out
}

// SecretPath reports a certificate, a password-like name, or node_modules.
func SecretPath(rel string) bool {
	lower := strings.ToLower(rel)
	base := path.Base(lower)
	switch path.Ext(base) {
	case ".pfx", ".p12", ".key":
		return true
	}
	if strings.Contains(base, "密码") || strings.Contains(base, "password") {
		return true
	}
	for _, segment := range strings.Split(lower, "/") {
		if segment == "node_modules" {
			return true
		}
	}
	return false
}

// LintRepo runs the seven checks. registered is the requirement codes that
// exist in the project. Issues are sorted and contain one row per path and rule.
func LintRepo(convention string, files []RepoFile, registered []string) []LintIssue {
	known := map[string]struct{}{}
	for _, code := range registered {
		if code != "" {
			known[code] = struct{}{}
		}
	}
	present := map[string]RepoFile{}
	for _, file := range files {
		present[file.Path] = file
	}
	var issues []LintIssue
	seen := map[string]struct{}{}
	add := func(path, rule, message string) {
		key := path + "\x00" + rule
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		issues = append(issues, LintIssue{Path: path, Rule: rule, Message: message})
	}
	for _, file := range files {
		if !knownFolder(convention, file.Path) {
			add(file.Path, "outside_convention", "the file is at the top of the document directory or outside the convention")
		}
		if needsRequirementCode(convention, file.Path) && len(RequirementCodes(path.Base(file.Path), file.Body)) == 0 {
			add(file.Path, "missing_requirement_code", "a prototype, design, development, or test document needs a requirement code in the name or the opening lines")
		}
		if versionedName(path.Base(file.Path)) {
			add(file.Path, "versioned_filename", "the file name looks like a copy or an old version")
		}
		if requirementFile(convention, file.Path) && file.Text && !hasAcceptance(file.Body) {
			add(file.Path, "missing_acceptance", "the requirement file has no acceptance criteria")
		}
		if SecretPath(file.Path) {
			add(file.Path, "secret_file", "move this certificate or password file into the project credentials")
		}
		for _, code := range RequirementCodes(path.Base(file.Path), file.Body) {
			if _, ok := known[code]; !ok {
				add(file.Path, "unknown_requirement", "a requirement code in the repository is not registered")
				break
			}
		}
		if file.Text {
			for _, target := range relativeLinks(file.Path, file.Body) {
				if _, ok := present[target]; !ok {
					add(file.Path, "broken_link", "a relative link points at a file that is not there")
					break
				}
			}
		}
	}
	reqDir := requirementDir(convention)
	if reqDir != "" {
		for code := range known {
			if !requirementFileMentions(convention, files, code) {
				add(reqDir+"/"+code+".md", "missing_requirement_file", "a registered requirement has no requirement file")
			}
		}
	}
	sort.Slice(issues, func(i, j int) bool {
		if issues[i].Path == issues[j].Path {
			return issues[i].Rule < issues[j].Rule
		}
		return issues[i].Path < issues[j].Path
	})
	return issues
}

func knownFolder(convention, rel string) bool {
	_, ok := FolderKind(convention, rel)
	return ok
}

func needsRequirementCode(convention, rel string) bool {
	kind, ok := FolderKind(convention, rel)
	if !ok {
		return false
	}
	switch kind {
	case "prototype", "design", "development", "test":
		return isDocName(rel)
	default:
		return false
	}
}

func requirementFile(convention, rel string) bool {
	kind, ok := FolderKind(convention, rel)
	return ok && kind == "requirement" && isDocName(rel)
}

func isDocName(rel string) bool {
	switch strings.ToLower(path.Ext(rel)) {
	case ".md", ".markdown", ".txt", ".html", ".htm":
		return true
	default:
		return false
	}
}

func requirementDir(convention string) string {
	for _, folder := range Folders(convention) {
		if folder.Kind == "requirement" {
			return folder.Name
		}
	}
	return ""
}

func requirementFileMentions(convention string, files []RepoFile, code string) bool {
	for _, file := range files {
		if !requirementFile(convention, file.Path) {
			continue
		}
		for _, found := range RequirementCodes(path.Base(file.Path), file.Body) {
			if found == code {
				return true
			}
		}
	}
	return false
}

func versionedName(name string) bool {
	if strings.Contains(name, "_v2") || strings.Contains(strings.ToLower(name), "_v2") {
		return true
	}
	if strings.Contains(name, "_最终") || strings.Contains(name, "_新") || strings.Contains(name, "副本") {
		return true
	}
	return copyName.MatchString(name)
}

func hasAcceptance(body string) bool {
	lower := strings.ToLower(body)
	return strings.Contains(body, "验收标准") || strings.Contains(lower, "acceptance criteria")
}

func relativeLinks(from, body string) []string {
	var out []string
	dir := path.Dir(from)
	if dir == "." {
		dir = ""
	}
	for _, match := range markdownLink.FindAllStringSubmatch(body, -1) {
		target := strings.TrimSpace(match[1])
		if target == "" || strings.HasPrefix(target, "#") {
			continue
		}
		lower := strings.ToLower(target)
		if strings.Contains(lower, "://") || strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "data:") {
			continue
		}
		target, _, _ = strings.Cut(target, "#")
		if target == "" {
			continue
		}
		joined := target
		if dir != "" && !strings.HasPrefix(target, "/") {
			joined = dir + "/" + target
		}
		cleaned, ok := SafeRel(joined)
		if !ok {
			out = append(out, "")
			continue
		}
		out = append(out, cleaned)
	}
	return out
}

// Classify reports the artifact kind stored for a file: doc, image, prototype, or other.
func Classify(convention, rel string) string {
	ext := strings.ToLower(path.Ext(rel))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
		return "image"
	case ".html", ".htm":
		if kind, ok := FolderKind(convention, rel); ok && kind == "prototype" {
			return "prototype"
		}
		return "other"
	case ".md", ".markdown":
		return "doc"
	default:
		return "other"
	}
}

// TitleFromMarkdown returns the first heading, or the file name when there is none.
func TitleFromMarkdown(rel, body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			return strings.TrimSpace(strings.TrimLeft(line, "#"))
		}
	}
	base := path.Base(rel)
	return strings.TrimSuffix(base, path.Ext(base))
}
