package domain

import (
	"strings"
	"testing"
)

func TestRepoBindingRules(t *testing.T) {
	pem := "-----BEGIN PRIVATE KEY-----\nline\n-----END PRIVATE KEY-----"
	cases := []struct {
		name       string
		url        string
		branch     string
		dir        string
		convention string
		credential string
		location   string
	}{
		{"https", "https://example.com/shop.git", "main", "docs", "zh", "shop-token", ""},
		{"http without a token in the address", "http://git.example.com/shop.git", "feature/pay", "", "en", "", ""},
		{"scp", "git@git.example.com:shop/shop.git", "main", "docs", "zh", pem, ""},
		{"ssh", "ssh://git@git.example.com/shop.git", "main", "docs", "en", pem, ""},
		{"empty document directory", "https://example.com/shop.git", "main", "", "zh", "", ""},
		{"dot document directory", "https://example.com/shop.git", "main", ".", "zh", "", ""},
		{"blank address", "  ", "main", "docs", "zh", "", "body.url"},
		{"file address", "file:///tmp/shop.git", "main", "docs", "zh", "", "body.url"},
		{"token in the address", "https://user:secret@example.com/shop.git", "main", "docs", "zh", "", "body.url"},
		{"spaces", "https://example.com/my shop.git", "main", "docs", "zh", "", "body.url"},
		{"branch option", "https://example.com/shop.git", "--upload-pack=touch", "docs", "zh", "", "body.branch"},
		{"branch dots", "https://example.com/shop.git", "release/../main", "docs", "zh", "", "body.branch"},
		{"document directory escapes", "https://example.com/shop.git", "main", "../etc", "zh", "", "body.docDir"},
		{"convention", "https://example.com/shop.git", "main", "docs", "fr", "", "body.convention"},
		{"newline token", "https://example.com/shop.git", "main", "docs", "zh", "tok\nen", "body.credential"},
		{"deploy key on https", "https://example.com/shop.git", "main", "docs", "zh", pem, "body.credential"},
		{"ssh without a key", "git@git.example.com:shop/shop.git", "main", "docs", "zh", "not-a-key", "body.credential"},
		{"nul", "https://example.com/shop.git", "main", "docs", "zh", "tok\x00en", "body.credential"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			problems := RepoProblems(tc.url, tc.branch, tc.dir, tc.convention, tc.credential)
			if tc.location == "" {
				if len(problems) != 0 {
					t.Fatalf("problems = %v", problems)
				}
				return
			}
			if _, ok := problems[tc.location]; !ok {
				t.Fatalf("problems = %v, want %s", problems, tc.location)
			}
		})
	}

	if codeOf(CanSyncRepo(RoleDeveloper)) != "" || codeOf(CanSyncRepo(RoleTester)) != "" || codeOf(CanSyncRepo(RoleManager)) != "" {
		t.Fatal("members other than guests can sync")
	}
	if codeOf(CanSyncRepo(RoleGuest)) != CodeForbidden || codeOf(CanSyncRepo(Role("nope"))) != CodeForbidden {
		t.Fatal("guest")
	}
}

func TestSafeRelAndCodes(t *testing.T) {
	if got, ok := SafeRel("1_需求/REQ-001.md"); !ok || got != "1_需求/REQ-001.md" {
		t.Fatalf("safe %q %v", got, ok)
	}
	for _, raw := range []string{"", "../etc/passwd", "/etc/passwd", "docs/../../etc", `docs\secret`, "a\x00b", "~/.ssh"} {
		if _, ok := SafeRel(raw); ok {
			t.Fatalf("accepted %q", raw)
		}
	}
	if got, ok := SafeRel("docs/sub"); !ok || got != "docs/sub" {
		t.Fatalf("nested %q %v", got, ok)
	}

	body := "标题\n需求：REQ-003、REQ-001\n" + strings.Repeat("REQ-009\n", 40)
	got := RequirementCodes("REQ-001-收银.md", body)
	if strings.Join(got, ",") != "REQ-001,REQ-003" {
		t.Fatalf("codes %v", got)
	}
	english := RequirementCodes("notes.md", "Requirements: REQ-004, REQ-005\n")
	if strings.Join(english, ",") != "REQ-004,REQ-005" {
		t.Fatalf("english %v", english)
	}
	if JoinCodes(nil) != "" || strings.Join(SplitCodes(""), ",") != "" {
		t.Fatal("empty codes")
	}
	if JoinCodes([]string{"REQ-003", "REQ-001"}) != "REQ-001,REQ-003" {
		t.Fatal(JoinCodes([]string{"REQ-003", "REQ-001"}))
	}
	if strings.Join(SplitCodes(" REQ-001, ,REQ-003 "), ",") != "REQ-001,REQ-003" {
		t.Fatal(SplitCodes(" REQ-001, ,REQ-003 "))
	}
	if !SecretPath("docs/password.txt") || !SecretPath("证书.pfx") || !SecretPath("vendor/node_modules/left-pad/index.js") || !SecretPath("id_rsa.key") {
		t.Fatal("secret")
	}
	if SecretPath("1_需求/REQ-001.md") {
		t.Fatal("requirement is not a secret")
	}
	if Classify("zh", "2_原型/REQ-001.html") != "prototype" || Classify("zh", "1_需求/REQ-001.md") != "doc" {
		t.Fatal("classify")
	}
	if Classify("zh", "1_需求/a.png") != "image" || Classify("zh", "4_开发/notes.html") != "other" || Classify("zh", "6_上线/check.txt") != "other" {
		t.Fatal("other kinds")
	}
	if TitleFromMarkdown("1_需求/REQ-001.md", "# 收银\n正文") != "收银" {
		t.Fatal(TitleFromMarkdown("1_需求/REQ-001.md", "# 收银\n正文"))
	}
}

func TestLintRules(t *testing.T) {
	registered := []string{"REQ-001", "REQ-002"}
	files := []RepoFile{
		{Path: "README.md", Body: "hello", Text: true},
		{Path: "1_需求/REQ-001-收银.md", Body: "# 收银\n\n验收标准\n能结账\n", Text: true},
		{Path: "1_需求/REQ-009-退货.md", Body: "Acceptance criteria\n可以退\n", Text: true},
		{Path: "1_需求/无标准.md", Body: "# 只有标题\n", Text: true},
		{Path: "2_原型/收银.html", Body: "<h1>收银</h1>", Text: true},
		{Path: "2_原型/REQ-001-copy.html", Body: "需求：REQ-001", Text: true},
		{Path: "3_方案/方案.md", Body: "没有编号\n[缺](没有.md)\n[外](https://example.com/a)\n", Text: true},
		{Path: "3_方案/copyright.md", Body: "需求：REQ-001\n[图](../1_需求/REQ-001-收银.md)\n", Text: true},
		{Path: "4_开发/记录_v2.md", Body: "Requirements: REQ-001", Text: true},
		{Path: "4_开发/画面.png", Text: false},
		{Path: "5_测试/用例_最终.md", Body: "需求：REQ-001", Text: true},
		{Path: "6_上线/password.txt", Body: "secret", Text: true},
		{Path: "node_modules", Text: false},
		{Path: "1_需求/逃出.md", Body: "验收标准\n不能跑出去\n[跑](../../etc/passwd)", Text: true},
	}
	got := issuesByRule(LintRepo("zh", files, registered))

	want := map[string]string{
		"README.md|outside_convention":              "outside_convention",
		"1_需求/REQ-009-退货.md|unknown_requirement":    "unknown_requirement",
		"1_需求/无标准.md|missing_acceptance":            "missing_acceptance",
		"2_原型/收银.html|missing_requirement_code":     "missing_requirement_code",
		"2_原型/REQ-001-copy.html|versioned_filename": "versioned_filename",
		"3_方案/方案.md|missing_requirement_code":       "missing_requirement_code",
		"3_方案/方案.md|broken_link":                    "broken_link",
		"4_开发/记录_v2.md|versioned_filename":          "versioned_filename",
		"5_测试/用例_最终.md|versioned_filename":          "versioned_filename",
		"6_上线/password.txt|secret_file":             "secret_file",
		"node_modules|outside_convention":           "outside_convention",
		"node_modules|secret_file":                  "secret_file",
		"1_需求/逃出.md|broken_link":                    "broken_link",
		"1_需求/REQ-002.md|missing_requirement_file":  "missing_requirement_file",
	}
	for key := range want {
		if _, ok := got[key]; !ok {
			t.Errorf("missing %s", key)
		}
	}
	for key := range got {
		if _, ok := want[key]; !ok {
			t.Errorf("unexpected %s", key)
		}
	}
	if _, ok := got["3_方案/copyright.md|versioned_filename"]; ok {
		t.Fatal("copyright is not a copy")
	}
	if _, ok := got["4_开发/画面.png|missing_requirement_code"]; ok {
		t.Fatal("images do not need a requirement code")
	}
	if _, ok := got["1_需求/REQ-001-收银.md|missing_requirement_code"]; ok {
		t.Fatal("a requirement file does not need a second code check")
	}
	if _, ok := got["1_需求/REQ-001-收银.md|missing_acceptance"]; ok {
		t.Fatal("the requirement file has acceptance criteria")
	}
	if strings.Contains(got["6_上线/password.txt|secret_file"].Message, "project credentials") == false {
		t.Fatal(got["6_上线/password.txt|secret_file"].Message)
	}

	fixed := []RepoFile{
		{Path: "1_需求/REQ-001-收银.md", Body: "# 收银\n\n验收标准\n能结账\n", Text: true},
		{Path: "1_需求/REQ-002-退货.md", Body: "需求：REQ-002\n\n验收标准\n可以退\n", Text: true},
		{Path: "3_方案/REQ-001-方案.md", Body: "需求：REQ-001\n", Text: true},
	}
	if len(LintRepo("zh", fixed, registered)) != 0 {
		t.Fatalf("fixed tree still has %v", LintRepo("zh", fixed, registered))
	}

	english := LintRepo("en", []RepoFile{
		{Path: "1-requirements/REQ-001.md", Body: "Acceptance criteria\nok\n", Text: true},
		{Path: "2-prototypes/screen.html", Body: "<p>screen</p>", Text: true},
	}, []string{"REQ-001"})
	rules := issuesByRule(english)
	if _, ok := rules["2-prototypes/screen.html|missing_requirement_code"]; !ok {
		t.Fatalf("english %v", english)
	}
	if _, ok := rules["1-requirements/REQ-001.md|missing_acceptance"]; ok {
		t.Fatal("english acceptance")
	}
}

func issuesByRule(issues []LintIssue) map[string]LintIssue {
	out := map[string]LintIssue{}
	var previous string
	for _, issue := range issues {
		key := issue.Path + "|" + issue.Rule
		if _, ok := out[key]; ok {
			panic("duplicate " + key)
		}
		if key < previous {
			panic("unsorted " + key)
		}
		previous = key
		out[key] = issue
	}
	return out
}
