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
		Status: "有条件通过", Applicant: "张三", RequestedAt: "2026-12-03 09:00",
		Items: []ReviewItemDoc{{Code: "REQ-001", Name: "结账", Links: []string{"javascript:alert(1)", "https://example.com/doc"}}},
		Criteria: []ReviewCriterionRow{
			{Text: "能结账", Cells: []string{"通过"}},
			{Text: "REQ-001: 能打出小票", Cells: []string{"不通过"}},
		},
		Votes: []ReviewVoteDoc{{
			Name: "林夏", Conclusion: "有条件通过", Comment: "先上线", VotedAt: "2026-12-03 10:42",
			ShowLeftover: true, Issues: "小票抬头以后再改", Deadline: "2026-12-31",
		}},
		ShowLeftovers: true, Issues: "小票抬头以后再改", Deadline: "2026-12-31",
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
	if strings.Count(html, "能结账") != 1 || strings.Count(html, "能打出小票") != 1 {
		t.Fatalf("criteria repeated: %s", html)
	}
	if !strings.Contains(html, "background:#fff") || !strings.Contains(html, "color-scheme:light") {
		t.Fatalf("page is not a light sheet: %s", html)
	}
	if !strings.Contains(html, "<th>林夏") || !strings.Contains(html, "2026-12-03 10:42") || !strings.Contains(html, "张三") {
		t.Fatalf("header %s", html)
	}
	if !strings.Contains(html, "投票时间 / Voted：林夏 2026-12-03 10:42") {
		t.Fatalf("vote time %s", html)
	}
}

func TestReviewHTMLOmitsEmptyLeftovers(t *testing.T) {
	page, err := ReviewHTML(ReviewDoc{
		Project: "shop", ProjectName: "门店收银", Version: "v1.0", Phase: "需求",
		Status: "不通过", Applicant: "张三", RequestedAt: "2026-12-03 09:00",
		Criteria: []ReviewCriterionRow{{Text: "能结账", Cells: []string{"不通过", "—"}}},
		Votes: []ReviewVoteDoc{
			{Name: "林夏", Conclusion: "不通过", Comment: "改标准", VotedAt: "2026-12-03 10:42"},
			{Name: "王五", Conclusion: "待投票"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(page)
	if strings.Contains(html, "本次遗留") || strings.Contains(html, "遗留 / Issues") {
		t.Fatalf("empty leftovers were printed: %s", html)
	}
	if strings.Count(html, "能结账") != 1 {
		t.Fatalf("criterion count %s", html)
	}
	if !strings.Contains(html, "<th>林夏") || !strings.Contains(html, "<th>王五") || !strings.Contains(html, "不通过") || !strings.Contains(html, "—") {
		t.Fatalf("columns %s", html)
	}
	if !strings.Contains(html, "投票时间 / Voted：林夏 2026-12-03 10:42；王五 —") {
		t.Fatalf("vote times %s", html)
	}
	if !strings.Contains(html, "background:#fff") || !strings.Contains(html, "color-scheme:light") {
		t.Fatal(html)
	}
}

func TestReviewHTMLOmitsVoteTimesWhenNobodyIsAsked(t *testing.T) {
	page, err := ReviewHTML(ReviewDoc{
		Project: "shop", ProjectName: "门店收银", Version: "v1.0", Phase: "需求",
		Status: "待审", Applicant: "张三",
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "投票时间 / Voted") {
		t.Fatalf("printed a vote line with no approvers: %s", page)
	}
}

func TestReviewHTMLNamesFilesChangedAfterTheRequest(t *testing.T) {
	page, err := ReviewHTML(ReviewDoc{
		Project: "shop", ProjectName: "门店收银", Version: "v1.0", Phase: "需求",
		Status: "待审", Applicant: "张三",
		Items: []ReviewItemDoc{{
			Code: "REQ-001", Name: "收银", Links: []string{"https://example.com/doc"},
			Files: []ReviewFileDoc{
				{Label: "收银", Commit: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
				{Label: "说明", Commit: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Note: "申请后又改过 / Changed after the request（现在 / now cccccccccccccccccccccccccccccccccccccccc）"},
				{Label: "旧说明", Commit: "dddddddddddddddddddddddddddddddddddddddd", Note: "已删除 / Deleted"},
				{Label: "新的", Note: "申请后新增 / Added after the request"},
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(page)
	for _, want := range []string{
		"https://example.com/doc",
		"收银 aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"说明 bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb 申请后又改过 / Changed after the request（现在 / now cccccccccccccccccccccccccccccccccccccccc）",
		"旧说明 dddddddddddddddddddddddddddddddddddddddd 已删除 / Deleted",
		"新的 申请后新增 / Added after the request",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %s in %s", want, html)
		}
	}
	if strings.Contains(html, "收银 aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa 申请后又改过") {
		t.Fatalf("unchanged file was marked: %s", html)
	}
	if strings.Contains(html, "文件状态按") || strings.Contains(html, "A later sync") {
		t.Fatalf("named a sync when none was given: %s", html)
	}
}

func TestReviewHTMLNamesTheSyncItCompared(t *testing.T) {
	page, err := ReviewHTML(ReviewDoc{
		Project: "shop", ProjectName: "门店收银", Version: "v1.0", Phase: "需求",
		Status: "待审", Applicant: "张三",
		ShowFileSync: true, FileSyncAt: "2026-12-04 09:15", SyncFailedAt: "2026-12-04 09:20",
		Items: []ReviewItemDoc{
			{Code: "REQ-001", Name: "收银", Files: []ReviewFileDoc{{Label: "收银", Commit: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}},
			{Code: "REQ-002", Name: "退货", Files: []ReviewFileDoc{{Label: "退货", Commit: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(page)
	compared := "文件状态按 2026-12-04 09:15 的同步比较 / File status compared with the sync at 2026-12-04 09:15"
	failed := "之后 2026-12-04 09:20 的同步失败 / A later sync at 2026-12-04 09:20 failed"
	if strings.Count(html, compared) != 1 || strings.Count(html, failed) != 1 {
		t.Fatalf("sync lines in %s", html)
	}

	quiet, err := ReviewHTML(ReviewDoc{
		Project: "shop", ProjectName: "门店收银", Version: "v1.0", Phase: "需求",
		Status: "待审", Applicant: "张三",
		ShowFileSync: true, FileSyncAt: "2026-12-04 09:15",
		Items: []ReviewItemDoc{{Code: "REQ-001", Name: "收银", Files: []ReviewFileDoc{{Label: "收银"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(quiet)
	if strings.Count(text, "文件状态按 2026-12-04 09:15 的同步比较 / File status compared with the sync at 2026-12-04 09:15") != 1 {
		t.Fatalf("comparison line in %s", text)
	}
	if strings.Contains(text, "的同步失败") || strings.Contains(text, "A later sync") {
		t.Fatalf("a later failure was not recorded: %s", text)
	}
}

func TestPrintHeaderPrintsTheCompanyName(t *testing.T) {
	withName, err := DeliveryHTML(DeliveryDoc{
		Project: "shop", ProjectName: "门店", Version: "v1.0", CompanyName: "南栈市集",
		Plan: []string{"需求"}, LeftoverLines: []string{"无"},
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(withName)
	if !strings.Contains(html, "<p>南栈市集</p>") || strings.Index(html, "<p>南栈市集</p>") > strings.Index(html, "<h1>") {
		t.Fatalf("delivery header %s", html)
	}
	plain, err := DeliveryHTML(DeliveryDoc{
		Project: "shop", ProjectName: "门店", Version: "v1.0",
		Plan: []string{"需求"}, LeftoverLines: []string{"无"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "南栈") || strings.Contains(string(plain), "<p></p>") {
		t.Fatalf("empty company was printed: %s", plain)
	}
	escaped, err := ReviewHTML(ReviewDoc{
		Project: "shop", ProjectName: "门店", Version: "v1.0", Phase: "需求",
		CompanyName: "<南栈>",
	})
	if err != nil {
		t.Fatal(err)
	}
	page := string(escaped)
	if strings.Contains(page, "<南栈>") || !strings.Contains(page, "<p>&lt;南栈&gt;</p>") || strings.Index(page, "<p>&lt;南栈&gt;</p>") > strings.Index(page, "<h1>") {
		t.Fatalf("review header %s", page)
	}
	quiet, err := ReviewHTML(ReviewDoc{Project: "shop", ProjectName: "门店", Version: "v1.0", Phase: "需求"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(quiet), "南栈") {
		t.Fatalf("empty review header %s", quiet)
	}
}
