package domain

import (
	"math"
	"path"
	"strings"
	"unicode/utf8"
)

// Master document kinds and formats. 模块设计 §21.
const (
	DocRequirements = "requirements"
	DocPrototype    = "prototype"
	DocDesign       = "design"
	DocTestPlan     = "test_plan"

	FormatMarkdown = "markdown"
	FormatHTML     = "html"
	FormatZip      = "zip"
	FormatPDF      = "pdf"
	FormatImage    = "image"
	FormatFile     = "file"

	BaselineDesignPassed  = "design_passed"
	BaselineVersionClosed = "version_closed"
	BaselineManual        = "manual"

	AffectedNone = "none"

	HintUpdated = "updated"
	HintMissing = "missing"

	// MaxZipFiles is the most files a prototype zip may contain. Directories do not count.
	MaxZipFiles = 500
	// MaxBaselineName is the longest baseline name, in runes.
	MaxBaselineName = 80
)

// DocKinds returns the four master documents in display order.
func DocKinds() []string {
	return []string{DocRequirements, DocPrototype, DocDesign, DocTestPlan}
}

// ValidDocKind reports whether kind is one of the four master documents.
func ValidDocKind(kind string) bool {
	for _, known := range DocKinds() {
		if kind == known {
			return true
		}
	}
	return false
}

// DocKindForPhase maps a gate to the master document it reminds about.
// Development and release have no master document.
func DocKindForPhase(phase Phase) (string, bool) {
	switch phase {
	case PhaseRequirement:
		return DocRequirements, true
	case PhasePrototype:
		return DocPrototype, true
	case PhaseDesign:
		return DocDesign, true
	case PhaseTesting:
		return DocTestPlan, true
	default:
		return "", false
	}
}

// NextDocVersion is the next append-only number. current 0 means there is no version yet.
func NextDocVersion(current int) (int, *Violation) {
	if current < 0 {
		return 0, &Violation{Code: CodeStatusNotAllowed, Message: "version number cannot go backwards"}
	}
	if current >= math.MaxInt-1 {
		return 0, &Violation{Code: CodeStatusNotAllowed, Message: "version number cannot go higher"}
	}
	return current + 1, nil
}

// RefuseDocChange refuses an update or a delete. Versions are append-only.
func RefuseDocChange(update bool) *Violation {
	if update {
		return &Violation{Code: CodeStatusNotAllowed, Message: "a master document version cannot be changed"}
	}
	return &Violation{Code: CodeStatusNotAllowed, Message: "a master document version cannot be deleted"}
}

// ValidateDocSubmit checks a new version. known is the set of requirement codes in the project.
// linked may be empty. Exactly one of hasBody and hasFile must be set.
func ValidateDocSubmit(note string, linked []string, known map[string]struct{}, hasBody, hasFile bool) *Violation {
	if strings.TrimSpace(note) == "" {
		return &Violation{Code: CodeNoteRequired, Message: "a master document version needs a note"}
	}
	if hasBody == hasFile {
		if hasBody {
			return &Violation{Code: CodeStatusNotAllowed, Message: "send markdown or a file, not both"}
		}
		return &Violation{Code: CodeStatusNotAllowed, Message: "send markdown or a file"}
	}
	seen := map[string]struct{}{}
	for _, code := range linked {
		code = strings.TrimSpace(code)
		if code == "" {
			return &Violation{Code: CodeStatusNotAllowed, Message: "requirement code is blank"}
		}
		if _, ok := seen[code]; ok {
			return &Violation{Code: CodeStatusNotAllowed, Message: "requirement code is listed twice"}
		}
		seen[code] = struct{}{}
		if _, ok := known[code]; !ok {
			return &Violation{Code: CodeStatusNotAllowed, Message: "requirement is not in this project"}
		}
	}
	return nil
}

// ClassifyUpload picks the stored format from the kind and the file name.
// Markdown, PDF and common images keep their format. HTML and zip are executable
// only for a prototype; any other kind stores them as a plain file. SVG is a file.
func ClassifyUpload(kind, fileName string) string {
	switch strings.ToLower(path.Ext(fileName)) {
	case ".md", ".markdown":
		return FormatMarkdown
	case ".pdf":
		return FormatPDF
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return FormatImage
	case ".html", ".htm":
		if kind == DocPrototype {
			return FormatHTML
		}
		return FormatFile
	case ".zip":
		if kind == DocPrototype {
			return FormatZip
		}
		return FormatFile
	default:
		return FormatFile
	}
}

// ZipByteLimit is five times the single-file upload limit.
func ZipByteLimit(maxUpload int64) int64 {
	if maxUpload < 1 {
		return 0
	}
	if maxUpload > math.MaxInt64/5 {
		return math.MaxInt64
	}
	return maxUpload * 5
}

// ZipEntry is one zip header. The rule does not open the file.
type ZipEntry struct {
	Name string
	Size int64
	Dir  bool
	Link bool
}

// PlannedZip is one archive entry after cleaning. Skip is set for __MACOSX,
// .DS_Store, and the wrapper directory itself. Stored is the path to keep.
type PlannedZip struct {
	Stored string
	Size   int64
	Dir    bool
	Link   bool
	Skip   bool
}

// PlanZip cleans every name. When every kept entry lives in one top-level
// directory and that directory contains index.html, Stored drops that directory.
// __MACOSX and .DS_Store do not count toward that decision and are skipped.
// An unsafe path is refused before anything is skipped.
func PlanZip(entries []ZipEntry) ([]PlannedZip, *Violation) {
	items := make([]zipItem, len(entries))
	for i, entry := range entries {
		cleaned, dirName, v := CleanZipName(entry.Name)
		if v != nil {
			return nil, v
		}
		items[i] = zipItem{cleaned: cleaned, size: entry.Size, dir: entry.Dir || dirName, link: entry.Link}
	}
	prefix := zipWrapper(items)
	out := make([]PlannedZip, len(items))
	for i, item := range items {
		planned := PlannedZip{Stored: item.cleaned, Size: item.size, Dir: item.dir, Link: item.link}
		if item.cleaned != "" && zipNoise(item.cleaned) {
			planned.Skip = true
			planned.Stored = ""
		} else if prefix != "" && item.cleaned == prefix {
			planned.Skip = true
			planned.Stored = ""
		} else if prefix != "" && strings.HasPrefix(item.cleaned, prefix+"/") {
			planned.Stored = strings.TrimPrefix(item.cleaned, prefix+"/")
		}
		out[i] = planned
	}
	return out, nil
}

// zipItem is a cleaned archive entry used while deciding the wrapper folder.
type zipItem struct {
	cleaned string
	size    int64
	dir     bool
	link    bool
}

func zipNoise(cleaned string) bool {
	if cleaned == "__MACOSX" || strings.HasPrefix(cleaned, "__MACOSX/") {
		return true
	}
	return path.Base(cleaned) == ".DS_Store"
}

// zipWrapper is the single top-level directory to drop, or "" when the archive
// is already rooted or the folder does not contain index.html directly.
func zipWrapper(items []zipItem) string {
	root := ""
	hasIndex := false
	for _, item := range items {
		if item.cleaned == "" || zipNoise(item.cleaned) {
			continue
		}
		top, rest, nested := strings.Cut(item.cleaned, "/")
		if !nested && !item.dir {
			return ""
		}
		if root == "" {
			root = top
		} else if root != top {
			return ""
		}
		if !item.dir && rest == "index.html" {
			hasIndex = true
		}
	}
	if root != "" && hasIndex {
		return root
	}
	return ""
}

// InspectZip accepts a prototype archive. index.html must sit at the root after
// a single wrapper folder is removed. Absolute paths, parent paths, backslashes,
// NUL, drive letters and links are refused. At most MaxZipFiles kept files, and
// their declared uncompressed size stays within limit. __MACOSX and .DS_Store
// are not counted.
func InspectZip(entries []ZipEntry, limit int64) *Violation {
	planned, v := PlanZip(entries)
	if v != nil {
		return v
	}
	seen := map[string]bool{}
	files := 0
	var total int64
	hasIndex := false
	for _, entry := range planned {
		if entry.Link {
			return &Violation{Code: CodeZipRejected, Message: "zip entry is a link"}
		}
		if entry.Skip {
			continue
		}
		if entry.Stored == "" {
			return &Violation{Code: CodeZipRejected, Message: "zip entry has an unsafe path"}
		}
		if seen[entry.Stored] {
			return &Violation{Code: CodeZipRejected, Message: "zip has a duplicate path"}
		}
		seen[entry.Stored] = true
		if entry.Dir {
			continue
		}
		if entry.Size < 0 || entry.Size > limit || total > limit-entry.Size {
			return &Violation{Code: CodeZipRejected, Message: "zip expands past the size limit"}
		}
		total += entry.Size
		files++
		if entry.Stored == "index.html" {
			hasIndex = true
		}
	}
	if files > MaxZipFiles {
		return &Violation{Code: CodeZipRejected, Message: "zip has too many files"}
	}
	if !hasIndex {
		return &Violation{Code: CodeZipRejected, Message: "zip needs index.html at the top"}
	}
	return nil
}

// CleanZipName returns the slash-separated path and whether the name is a directory.
// It refuses absolute paths, "..", backslashes, NUL and drive letters. "." parts are dropped.
func CleanZipName(name string) (string, bool, *Violation) {
	if strings.ContainsRune(name, 0) || strings.Contains(name, `\`) {
		return "", false, &Violation{Code: CodeZipRejected, Message: "zip entry has an unsafe path"}
	}
	if strings.HasPrefix(name, "/") || strings.HasPrefix(name, "~") {
		return "", false, &Violation{Code: CodeZipRejected, Message: "zip entry has an unsafe path"}
	}
	if len(name) >= 2 && name[1] == ':' && isASCIILetter(name[0]) {
		return "", false, &Violation{Code: CodeZipRejected, Message: "zip entry has an unsafe path"}
	}
	dir := strings.HasSuffix(name, "/")
	name = strings.TrimSuffix(name, "/")
	var parts []string
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return "", false, &Violation{Code: CodeZipRejected, Message: "zip entry has an unsafe path"}
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, "/"), dir, nil
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// DesignBaselineDue is true when every design gate on the version is passed or skipped,
// the version has at least one requirement, and this baseline has not been taken.
func DesignBaselineDue(statuses []Status, already bool) bool {
	if already || len(statuses) == 0 {
		return false
	}
	for _, status := range statuses {
		if status != StatusPassed && status != StatusSkipped {
			return false
		}
	}
	return true
}

// DesignSignedName is the automatic baseline taken when the design gate is settled.
func DesignSignedName(versionCode string) string { return versionCode + " 方案签字" }

// VersionClosedName is the automatic baseline taken when a version closes.
func VersionClosedName(versionCode string) string { return versionCode + " 关闭" }

// CanSubmitMasterDoc allows a project manager, developer or tester, including an AI with that role.
func CanSubmitMasterDoc(role Role, _ bool) *Violation {
	switch role {
	case RoleManager, RoleDeveloper, RoleTester:
		return nil
	default:
		return &Violation{Code: CodeForbidden, Message: "this role cannot submit a master document"}
	}
}

// CanCreateBaseline allows only a human project manager.
func CanCreateBaseline(role Role, agent bool) *Violation {
	if role == RoleManager && !agent {
		return nil
	}
	return &Violation{Code: CodeForbidden, Message: "only a project manager can take a baseline"}
}

// CheckBaselineName trims the name and refuses a blank, a long, or an already used name.
func CheckBaselineName(name string, taken bool) (string, *Violation) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", &Violation{Code: CodeStatusNotAllowed, Message: "a baseline needs a name"}
	}
	if utf8.RuneCountInString(name) > MaxBaselineName {
		return "", &Violation{Code: CodeStatusNotAllowed, Message: "a baseline name is at most 80 characters"}
	}
	if taken {
		return "", &Violation{Code: CodeStatusNotAllowed, Message: "this baseline name is already used"}
	}
	return name, nil
}

// NormalizeAffectedDocs stores the declaration for a supplement or a change.
// Any other relation stores nothing. "none" cannot be combined with a document.
func NormalizeAffectedDocs(relation RequirementRelation, docs []string) ([]string, *Violation) {
	if relation != RelationSupplement && relation != RelationChange {
		return []string{}, nil
	}
	seen := map[string]bool{}
	var picked []string
	none := false
	for _, doc := range docs {
		doc = strings.TrimSpace(doc)
		if doc == "" {
			return nil, &Violation{Code: CodeStatusNotAllowed, Message: "unknown master document"}
		}
		if doc == AffectedNone {
			none = true
			continue
		}
		if !ValidDocKind(doc) {
			return nil, &Violation{Code: CodeStatusNotAllowed, Message: "unknown master document"}
		}
		if seen[doc] {
			continue
		}
		seen[doc] = true
		picked = append(picked, doc)
	}
	if none && len(picked) > 0 {
		return nil, &Violation{Code: CodeStatusNotAllowed, Message: "none cannot be combined with a master document"}
	}
	if none {
		return []string{AffectedNone}, nil
	}
	if len(picked) == 0 {
		return nil, &Violation{Code: CodeStatusNotAllowed, Message: "a supplement or a change names the master documents it affects"}
	}
	ordered := make([]string, 0, len(picked))
	for _, kind := range DocKinds() {
		if seen[kind] {
			ordered = append(ordered, kind)
		}
	}
	return ordered, nil
}

// DocHint is the reminder on a review. From is the latest version at registration, or 0.
// To is the later version that links this requirement.
type DocHint struct {
	Kind  string
	State string
	From  int
	To    int
}

// MasterDocHint reports the reminder for one gate. later is the newest version created
// after registration that links this requirement, or 0 when there is none.
// A declaration of none, or a gate with no master document, does not apply.
func MasterDocHint(declared []string, phase Phase, before, later int) (DocHint, bool) {
	kind, ok := DocKindForPhase(phase)
	if !ok {
		return DocHint{}, false
	}
	declaredKind := false
	for _, item := range declared {
		if item == kind {
			declaredKind = true
		}
	}
	if !declaredKind {
		return DocHint{}, false
	}
	if later > 0 {
		return DocHint{Kind: kind, State: HintUpdated, From: before, To: later}, true
	}
	return DocHint{Kind: kind, State: HintMissing, From: before, To: 0}, true
}

// DiffLine is one line of a markdown comparison. Op is same, add or del.
type DiffLine struct {
	Op   string
	Text string
}

const (
	diffSame = "same"
	diffAdd  = "add"
	diffDel  = "del"
	// lineDiffProduct is the largest len(left)*len(right) that still uses a line-by-line diff.
	lineDiffProduct = 250000
	lineDiffCap     = 2000
)

// LineDiff compares two markdown texts line by line. CRLF and CR become LF.
// A text that is too large to align becomes a full replacement, capped at 2000 lines.
func LineDiff(left, right string) []DiffLine {
	a := splitLines(left)
	b := splitLines(right)
	if len(a)*len(b) > lineDiffProduct {
		return replaceDiff(a, b)
	}
	lines := lcsDiff(a, b)
	if len(lines) > lineDiffCap {
		return replaceDiff(a, b)
	}
	return lines
}

func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	if strings.HasSuffix(text, "\n") && len(lines) > 0 {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func lcsDiff(a, b []string) []DiffLine {
	n, m := len(a), len(b)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	lines := make([]DiffLine, 0)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			lines = append(lines, DiffLine{Op: diffSame, Text: a[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			lines = append(lines, DiffLine{Op: diffDel, Text: a[i]})
			i++
		default:
			lines = append(lines, DiffLine{Op: diffAdd, Text: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		lines = append(lines, DiffLine{Op: diffDel, Text: a[i]})
	}
	for ; j < m; j++ {
		lines = append(lines, DiffLine{Op: diffAdd, Text: b[j]})
	}
	return lines
}

func replaceDiff(a, b []string) []DiffLine {
	lines := make([]DiffLine, 0, min(len(a)+len(b), lineDiffCap))
	for _, line := range a {
		if len(lines) >= lineDiffCap {
			return lines
		}
		lines = append(lines, DiffLine{Op: diffDel, Text: line})
	}
	for _, line := range b {
		if len(lines) >= lineDiffCap {
			return lines
		}
		lines = append(lines, DiffLine{Op: diffAdd, Text: line})
	}
	return lines
}
