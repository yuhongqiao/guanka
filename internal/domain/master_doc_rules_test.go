package domain

import (
	"strings"
	"testing"
)

func ruleCode(v *Violation) RuleCode {
	if v == nil {
		return ""
	}
	return v.Code
}

func TestNextDocVersionAndImmutable(t *testing.T) {
	cases := []struct {
		name    string
		current int
		want    int
		code    RuleCode
	}{
		{name: "first version", current: 0, want: 1},
		{name: "next version", current: 4, want: 5},
		{name: "negative", current: -1, code: CodeStatusNotAllowed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, v := NextDocVersion(tc.current)
			if ruleCode(v) != tc.code || (v == nil && got != tc.want) {
				t.Fatalf("NextDocVersion(%d) = %d, %v", tc.current, got, v)
			}
		})
	}
	if ruleCode(RefuseDocChange(true)) != CodeStatusNotAllowed {
		t.Fatal("update must be refused")
	}
	if ruleCode(RefuseDocChange(false)) != CodeStatusNotAllowed {
		t.Fatal("delete must be refused")
	}
}

func TestValidateDocSubmit(t *testing.T) {
	known := map[string]struct{}{"REQ-001": {}, "REQ-002": {}}
	cases := []struct {
		name   string
		note   string
		linked []string
		body   bool
		file   bool
		code   RuleCode
	}{
		{name: "note and known codes", note: "补充小票", linked: []string{"REQ-001", " REQ-002 "}, body: true},
		{name: "file without codes", note: "第一版", file: true},
		{name: "blank note", note: "  ", body: true, code: CodeNoteRequired},
		{name: "unknown code", note: "说明", linked: []string{"REQ-9"}, body: true, code: CodeStatusNotAllowed},
		{name: "blank code", note: "说明", linked: []string{" "}, body: true, code: CodeStatusNotAllowed},
		{name: "duplicate code", note: "说明", linked: []string{"REQ-001", "REQ-001"}, body: true, code: CodeStatusNotAllowed},
		{name: "both body and file", note: "说明", body: true, file: true, code: CodeStatusNotAllowed},
		{name: "neither body nor file", note: "说明", code: CodeStatusNotAllowed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ruleCode(ValidateDocSubmit(tc.note, tc.linked, known, tc.body, tc.file)); got != tc.code {
				t.Fatalf("code = %s, want %s", got, tc.code)
			}
		})
	}
}

func TestClassifyUpload(t *testing.T) {
	cases := []struct {
		kind, name, want string
	}{
		{DocRequirements, "说明.md", FormatMarkdown},
		{DocRequirements, "说明.markdown", FormatMarkdown},
		{DocPrototype, "index.html", FormatHTML},
		{DocPrototype, "page.htm", FormatHTML},
		{DocPrototype, "proto.zip", FormatZip},
		{DocDesign, "page.html", FormatFile},
		{DocDesign, "bundle.zip", FormatFile},
		{DocTestPlan, "方案.pdf", FormatPDF},
		{DocDesign, "shot.PNG", FormatImage},
		{DocDesign, "shot.jpeg", FormatImage},
		{DocDesign, "shot.gif", FormatImage},
		{DocDesign, "shot.webp", FormatImage},
		{DocDesign, "icon.svg", FormatFile},
		{DocRequirements, "说明.docx", FormatFile},
		{DocPrototype, "readme.md", FormatMarkdown},
	}
	for _, tc := range cases {
		if got := ClassifyUpload(tc.kind, tc.name); got != tc.want {
			t.Fatalf("ClassifyUpload(%s, %s) = %s, want %s", tc.kind, tc.name, got, tc.want)
		}
	}
}

func TestInspectZip(t *testing.T) {
	limit := int64(1000)
	file := func(name string, size int64) ZipEntry { return ZipEntry{Name: name, Size: size} }
	good := []ZipEntry{file("index.html", 10), file("css/app.css", 10), {Name: "img/", Dir: true}}
	many := make([]ZipEntry, 0, 501)
	many = append(many, file("index.html", 1))
	for i := 0; i < 499; i++ {
		many = append(many, file("f/"+strings.Repeat("a", 0)+string(rune('a'+i%26))+strings.Repeat("x", i%3)+itoa(i)+".txt", 1))
	}
	tooMany := append([]ZipEntry{}, many...)
	tooMany = append(tooMany, file("extra.txt", 1))
	exact := []ZipEntry{file("index.html", limit)}
	over := []ZipEntry{file("index.html", limit+1)}
	cases := []struct {
		name    string
		entries []ZipEntry
		limit   int64
		code    RuleCode
	}{
		{name: "root index", entries: good, limit: limit},
		{name: "exactly 500 files", entries: many, limit: 5000},
		{name: "size equals the limit", entries: exact, limit: limit},
		{name: "one folder holds index", entries: []ZipEntry{file("原型/index.html", 1), file("原型/css/app.css", 1), {Name: "原型/", Dir: true}}, limit: limit},
		{name: "macos junk around one folder", entries: []ZipEntry{file("原型/index.html", 1), file("__MACOSX/原型/._index.html", 80), file(".DS_Store", 80), file("原型/.DS_Store", 80)}, limit: 10},
		{name: "junk does not count toward 500", entries: append(append([]ZipEntry{}, many...), file(".DS_Store", 1), file("__MACOSX/x", 1)), limit: 5000},
		{name: "missing index", entries: []ZipEntry{file("home.html", 1)}, limit: limit, code: CodeZipRejected},
		{name: "two top folders", entries: []ZipEntry{file("site/index.html", 1), file("other/readme.txt", 1)}, limit: limit, code: CodeZipRejected},
		{name: "index nested two levels", entries: []ZipEntry{file("site/www/index.html", 1)}, limit: limit, code: CodeZipRejected},
		{name: "folder plus a root file", entries: []ZipEntry{file("site/index.html", 1), file("readme.txt", 1)}, limit: limit, code: CodeZipRejected},
		{name: "parent path", entries: []ZipEntry{file("../index.html", 1)}, limit: limit, code: CodeZipRejected},
		{name: "absolute path", entries: []ZipEntry{file("/index.html", 1)}, limit: limit, code: CodeZipRejected},
		{name: "backslash", entries: []ZipEntry{file(`index.html`, 1), file(`css\a.css`, 1)}, limit: limit, code: CodeZipRejected},
		{name: "drive letter", entries: []ZipEntry{file("C:/index.html", 1)}, limit: limit, code: CodeZipRejected},
		{name: "nul", entries: []ZipEntry{file("index.html\x00", 1)}, limit: limit, code: CodeZipRejected},
		{name: "symlink", entries: []ZipEntry{{Name: "index.html", Size: 1, Link: true}}, limit: limit, code: CodeZipRejected},
		{name: "501 files", entries: tooMany, limit: 5000, code: CodeZipRejected},
		{name: "over the size limit", entries: over, limit: limit, code: CodeZipRejected},
		{name: "duplicate path", entries: []ZipEntry{file("index.html", 1), file("./index.html", 1)}, limit: limit, code: CodeZipRejected},
		{name: "duplicate after the wrapper drops", entries: []ZipEntry{file("site/index.html", 1), file("site/./index.html", 1)}, limit: limit, code: CodeZipRejected},
		{name: "unsafe path inside macosx", entries: []ZipEntry{file("site/index.html", 1), file("__MACOSX/../index.html", 1)}, limit: limit, code: CodeZipRejected},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ruleCode(InspectZip(tc.entries, tc.limit)); got != tc.code {
				t.Fatalf("code = %s, want %s", got, tc.code)
			}
		})
	}
	if ZipByteLimit(32) != 160 {
		t.Fatalf("limit = %d", ZipByteLimit(32))
	}
	planned, v := PlanZip([]ZipEntry{
		file("原型/index.html", 1),
		file("原型/css/app.css", 2),
		{Name: "原型/", Dir: true},
		file("__MACOSX/原型/._index.html", 3),
		file(".DS_Store", 4),
		file("原型/.DS_Store", 5),
	})
	if v != nil {
		t.Fatal(v)
	}
	var kept []string
	for _, item := range planned {
		if item.Skip {
			continue
		}
		kept = append(kept, item.Stored)
	}
	if strings.Join(kept, ",") != "index.html,css/app.css" {
		t.Fatalf("stored paths %v", kept)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func TestDesignBaselineAndManualName(t *testing.T) {
	passed := []Status{StatusPassed, StatusSkipped}
	open := []Status{StatusPassed, StatusInProgress}
	if !DesignBaselineDue(passed, false) {
		t.Fatal("settled gates should take a baseline")
	}
	if DesignBaselineDue(open, false) || DesignBaselineDue(nil, false) || DesignBaselineDue(passed, true) {
		t.Fatal("open, empty, or already taken must not take another baseline")
	}
	if DesignSignedName("v1.0") != "v1.0 方案签字" || VersionClosedName("v1.0") != "v1.0 关闭" {
		t.Fatal("automatic names")
	}
	if _, v := CheckBaselineName("v1.1", false); v != nil {
		t.Fatal(v)
	}
	if _, v := CheckBaselineName("  ", false); ruleCode(v) != CodeStatusNotAllowed {
		t.Fatal("blank name")
	}
	if _, v := CheckBaselineName(strings.Repeat("名", 81), false); ruleCode(v) != CodeStatusNotAllowed {
		t.Fatal("long name")
	}
	if _, v := CheckBaselineName("v1.1", true); ruleCode(v) != CodeStatusNotAllowed {
		t.Fatal("duplicate name")
	}
}

func TestAffectedDocsAndHint(t *testing.T) {
	cases := []struct {
		name     string
		relation RequirementRelation
		docs     []string
		want     string
		code     RuleCode
	}{
		{name: "one document", relation: RelationChange, docs: []string{"design"}, want: "design"},
		{name: "several documents", relation: RelationSupplement, docs: []string{"test_plan", "design"}, want: "design,test_plan"},
		{name: "none", relation: RelationChange, docs: []string{"none"}, want: "none"},
		{name: "ordinary requirement ignores docs", relation: RelationNone, docs: []string{"design"}, want: ""},
		{name: "empty declaration", relation: RelationChange, docs: nil, code: CodeStatusNotAllowed},
		{name: "none combined", relation: RelationSupplement, docs: []string{"none", "design"}, code: CodeStatusNotAllowed},
		{name: "unknown document", relation: RelationChange, docs: []string{"budget"}, code: CodeStatusNotAllowed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, v := NormalizeAffectedDocs(tc.relation, tc.docs)
			if ruleCode(v) != tc.code {
				t.Fatalf("code = %s, want %s (%v)", ruleCode(v), tc.code, v)
			}
			if v == nil && strings.Join(got, ",") != tc.want {
				t.Fatalf("docs = %v, want %s", got, tc.want)
			}
		})
	}
	hintCases := []struct {
		name     string
		declared []string
		phase    Phase
		before   int
		later    int
		ok       bool
		state    string
		from, to int
	}{
		{name: "updated", declared: []string{"design"}, phase: PhaseDesign, before: 1, later: 2, ok: true, state: HintUpdated, from: 1, to: 2},
		{name: "missing", declared: []string{"design"}, phase: PhaseDesign, before: 1, ok: true, state: HintMissing, from: 1},
		{name: "none does not apply", declared: []string{"none"}, phase: PhaseDesign},
		{name: "other gate does not apply", declared: []string{"design"}, phase: PhaseRequirement},
		{name: "development has no document", declared: []string{"design"}, phase: PhaseDevelopment},
		{name: "unlinked later version stays missing", declared: []string{"prototype"}, phase: PhasePrototype, before: 3, ok: true, state: HintMissing, from: 3},
	}
	for _, tc := range hintCases {
		t.Run(tc.name, func(t *testing.T) {
			hint, ok := MasterDocHint(tc.declared, tc.phase, tc.before, tc.later)
			if ok != tc.ok || hint.State != tc.state || hint.From != tc.from || hint.To != tc.to {
				t.Fatalf("hint %+v ok=%v", hint, ok)
			}
		})
	}
}

func TestMasterDocPermissions(t *testing.T) {
	roles := []Role{RoleManager, RoleDeveloper, RoleTester, RoleBusiness, RoleGuest, ""}
	for _, role := range roles {
		for _, agent := range []bool{false, true} {
			submit := ruleCode(CanSubmitMasterDoc(role, agent))
			base := ruleCode(CanCreateBaseline(role, agent))
			maySubmit := role == RoleManager || role == RoleDeveloper || role == RoleTester
			wantSubmit := RuleCode("")
			if !maySubmit {
				wantSubmit = CodeForbidden
			}
			wantBase := CodeForbidden
			if role == RoleManager && !agent {
				wantBase = ""
			}
			if submit != wantSubmit || base != wantBase {
				t.Fatalf("role %q agent %v submit %s baseline %s", role, agent, submit, base)
			}
		}
	}
}

func TestLineDiff(t *testing.T) {
	lines := LineDiff("a\r\nb\nc\n", "a\nc\nd")
	want := []DiffLine{{diffSame, "a"}, {diffDel, "b"}, {diffSame, "c"}, {diffAdd, "d"}}
	if len(lines) != len(want) {
		t.Fatalf("lines %+v", lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("line %d = %+v, want %+v", i, lines[i], want[i])
		}
	}
	if len(LineDiff("", "")) != 0 {
		t.Fatal("empty diff")
	}
	left := strings.Repeat("old\n", 600)
	right := strings.Repeat("new\n", 600)
	capped := LineDiff(left, right)
	if len(capped) == 0 || len(capped) > lineDiffCap || capped[0].Op != diffDel {
		t.Fatalf("capped diff len %d first %+v", len(capped), capped)
	}
}
