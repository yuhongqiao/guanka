package templates

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func TestChineseTemplateMatchesTheDefaultGates(t *testing.T) {
	file, err := Load(DefaultID)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Validate(); err != nil {
		t.Fatal(err)
	}
	if file.Name != "标准六阶段（中文）" || file.Directory != "zh" {
		t.Fatalf("template %+v", file)
	}
	want := map[string][]string{
		"requirement": {"每条需求有编号和可检验的验收标准", "不做的事写明"},
		"prototype":   {"每条需求都能在原型里找到对应页面", "关键流程能走通"},
		"design":      {"每条需求都落到模块、接口和表", "方案里拆好了开发任务，每个任务能独立认领、有完成标准"},
		"development": {"任务全部完成", "自测和单元测试通过", "代码已评审"},
		"testing":     {"用例按需求编号覆盖", "严重缺陷清零", "遗留问题有结论"},
		"release":     {"生产部署完成并核验", "回滚方案演练过"},
	}
	if len(file.Phases) != len(want) {
		t.Fatalf("phases %d", len(file.Phases))
	}
	for name, criteria := range want {
		phase, ok := file.Phase(name)
		if !ok || phase.PassRule != "all" || strings.Join(phase.Criteria, "|") != strings.Join(criteria, "|") {
			t.Fatalf("%s %+v", name, phase)
		}
	}
	listed, err := List()
	if err != nil || len(listed) != 1 || listed[0].ID != DefaultID {
		t.Fatalf("list %+v %v", listed, err)
	}
	if _, err := Load("en"); err != ErrUnknown {
		t.Fatalf("unknown template: %v", err)
	}
}

func TestZipFillsTheProjectAndLeavesTheToken(t *testing.T) {
	raw, err := Zip(DefaultID, "shop", "http://localhost:3000")
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, file := range reader.File {
		if strings.HasSuffix(file.Name, "template.json") {
			t.Fatalf("template.json was packed: %s", file.Name)
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		buf := new(bytes.Buffer)
		_, err = buf.ReadFrom(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[file.Name] = buf.String()
	}
	agents := files["AGENTS.md"]
	if !strings.Contains(agents, "进度与验收（本项目由 Guanka 管理）") || !strings.Contains(agents, "1_需求") {
		t.Fatalf("AGENTS %s", agents)
	}
	mcp := files[".mcp.json"]
	if !strings.Contains(mcp, "http://localhost:3000/mcp") || !strings.Contains(mcp, "${GUANKA_TOKEN}") || strings.Contains(mcp, "gk_") {
		t.Fatalf("mcp %s", mcp)
	}
	board := files["docs/README.md"]
	if !strings.Contains(board, "http://localhost:3000/projects/shop") {
		t.Fatalf("board %s", board)
	}
	for _, dir := range []string{"0_管理", "1_需求", "2_原型", "3_方案", "4_开发", "5_测试", "6_上线"} {
		if _, ok := files["docs/"+dir+"/README.md"]; !ok {
			t.Fatalf("missing docs/%s", dir)
		}
	}
}
