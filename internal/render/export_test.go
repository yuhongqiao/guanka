package render

import (
	"strings"
	"testing"
)

func TestDeliveryHTMLEscapesAndDropsUnsafeLinks(t *testing.T) {
	body, err := DeliveryHTML(DeliveryDoc{
		Project: "shop", ProjectName: "门店收银", Version: "v1.0", Scope: "首版",
		Plan: []string{"开发：计划 2026-12-08 · 实际 —（基线 2026-12-01）"},
		Rows: []DeliveryRow{{
			Code: "REQ-001", Name: "<script>alert(1)</script>", Class: "进行中",
			Phases: []string{"已通过"}, DoneTasks: 1, Evidence: "见 javascript:alert(1)",
			Links:     []string{"javascript:alert(1)", "https://example.com/commit/abc"},
			CaseCount: 1, Rate: "100%", OpenBugs: 1,
			Deployments: "测试环境 2026-12-02 08:00",
			Boundaries:  "需要对方提供：测试商户号",
		}},
		Released: 0, InProgress: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(body)
	if strings.Contains(html, "<script>alert") {
		t.Fatalf("script was not escaped: %s", html)
	}
	if !strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("escaped name missing: %s", html)
	}
	if strings.Contains(html, `href="javascript:`) {
		t.Fatalf("unsafe href: %s", html)
	}
	if !strings.Contains(html, `href="https://example.com/commit/abc"`) {
		t.Fatalf("https link missing: %s", html)
	}
	if !strings.Contains(html, "已上线") || !strings.Contains(html, "门店收银") || !strings.Contains(html, "任务 1") || !strings.Contains(html, "开发：计划 2026-12-08 · 实际 —（基线 2026-12-01）") {
		t.Fatalf("header missing: %s", html)
	}
	backfilled, err := DeliveryHTML(DeliveryDoc{Rows: []DeliveryRow{{
		Code: "REQ-002", Built: "补录：2026-11-22，代码已在仓库",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(backfilled), "补录：2026-11-22，代码已在仓库") || strings.Contains(string(backfilled), "任务 0") {
		t.Fatalf("backfill html %s", backfilled)
	}
}

func TestDeliveryCSVQuotesAndReviewHTMLSigns(t *testing.T) {
	body, err := DeliveryCSV(DeliveryDoc{
		Plan: []string{"开发：计划 2026-12-08 · 实际 —（基线 2026-12-01）"},
		Rows: []DeliveryRow{{
			Code: "REQ-001", Name: "结账,含逗号", Class: "进行中",
			Phases: []string{"已通过", "不做", "未开始", "未开始", "未开始", "未开始"},
			Rate:   "—", Links: []string{"https://example.com/a"},
		}}})
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.HasPrefix(text, "\uFEFF需求编号,名称") {
		t.Fatalf("header %q", text[:40])
	}
	if !strings.Contains(text, `"结账,含逗号"`) || !strings.Contains(text, "REQ-001") || !strings.Contains(text, "开发：计划 2026-12-08 · 实际 —（基线 2026-12-01）") {
		t.Fatalf("row %s", text)
	}
	page, err := ReviewHTML(ReviewDoc{
		Project: "shop", ProjectName: "门店收银", Version: "v1.0", Phase: "需求",
		Items:    []ReviewItemDoc{{Code: "REQ-001", Name: "结账", Links: []string{"javascript:alert(1)", "https://example.com/doc"}}},
		Criteria: []string{"能结账", "REQ-001: 能打出小票"},
		Votes: []ReviewVoteDoc{{
			Name: "林夏", Conclusion: "有条件通过", Comment: "先上线",
			Checks: []ReviewCheckDoc{{Text: "能结账", Result: "通过"}},
			Issues: "小票抬头以后再改", Deadline: "2026-12-31",
		}},
		Issues: "小票抬头以后再改", Deadline: "2026-12-31",
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(page)
	for _, want := range []string{"门店收银", "v1.0", "需求", "REQ-001", "能结账", "能打出小票", "有条件通过", "小票抬头以后再改", "2026-12-31", "甲方签字", "日期"} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %s in %s", want, html)
		}
	}
	if strings.Contains(html, `href="javascript:`) {
		t.Fatal(html)
	}
}
