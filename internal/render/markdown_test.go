package render

import (
	"strings"
	"testing"

	"guanka/internal/domain"
)

func TestFailureTextRendersAsAnOrderedList(t *testing.T) {
	text := domain.FailureText("", []domain.Step{{Action: "打开页面", Expected: "看到标题"}, {Action: "点保存", Expected: "出现成功"}}, "没有反应")
	html, err := HTML(text)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "<ol>") || strings.Count(html, "<li>") != 2 {
		t.Fatalf("steps were not an ordered list: %s", html)
	}
	list := html[strings.Index(html, "<ol>"):]
	list = list[:strings.Index(list, "</ol>")]
	for _, item := range strings.Split(list, "<li>")[1:] {
		if strings.Count(item, "<p>") != 2 || !strings.Contains(item, "预期：") {
			t.Fatalf("step and expected result are not two paragraphs: %s", item)
		}
	}
}

func TestHTMLDropsScriptEventHandlersAndJavaScriptLinks(t *testing.T) {
	got, err := HTML("说明 <script>alert(1)</script>")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(got), "<script") || strings.Contains(got, "alert(1)") {
		t.Fatalf("script stayed: %s", got)
	}
	if !strings.Contains(got, "说明") {
		t.Fatalf("text dropped: %s", got)
	}

	got, err = HTML(`<p onclick="alert(1)">正文</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(got), "onclick") || strings.Contains(got, "alert(1)") {
		t.Fatalf("event handler stayed: %s", got)
	}
	if !strings.Contains(got, "正文") {
		t.Fatalf("paragraph dropped: %s", got)
	}

	got, err = HTML(`[点我](javascript:alert(1))`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(got), "javascript:") {
		t.Fatalf("javascript link stayed: %s", got)
	}

	got, err = HTML("**加粗**")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "<strong>加粗</strong>") {
		t.Fatalf("markdown: %s", got)
	}
}
