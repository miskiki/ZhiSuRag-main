package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repoTemplates 指向仓库里真实的三份模板。
// 测试真实资产而不是只测合成样例：模板是业务资产，写错了契约就跟着错。
func repoTemplates(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", "config", "report_templates"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("模板目录不存在: %v", err)
	}
	return dir
}

func TestLoadRealTemplates(t *testing.T) {
	templates, err := Load(repoTemplates(t))
	if err != nil {
		t.Fatalf("Load 失败: %v", err)
	}

	want := map[string]struct {
		sections   int
		indicators int
		optional   int
	}{
		"monitoring":  {9, 8, 1},
		"employment":  {7, 5, 2},
		"bottom_line": {7, 8, 0},
	}
	if len(templates) != len(want) {
		t.Fatalf("模板数量 = %d, want %d", len(templates), len(want))
	}
	for id, w := range want {
		tpl, ok := templates[id]
		if !ok {
			t.Fatalf("缺少模板 %s", id)
		}
		if len(tpl.Sections) != w.sections {
			t.Errorf("%s 章节数 = %d, want %d", id, len(tpl.Sections), w.sections)
		}
		if len(tpl.Indicators) != w.indicators {
			t.Errorf("%s 指标数 = %d, want %d", id, len(tpl.Indicators), w.indicators)
		}
		opt := 0
		for _, s := range tpl.Sections {
			if s.Optional {
				opt++
			}
		}
		if opt != w.optional {
			t.Errorf("%s 可选节数 = %d, want %d", id, opt, w.optional)
		}
	}
}

func TestLoadValidatesIDMatchesFilename(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "alpha.yaml", "id: beta\nname: 测试\nversion: 1\nexport_template: periodic\ntarget_docx: periodic.docx\nsections:\n  - id: s1\n    title: 总体\n    level: 1\n    style_role: heading1\n    evidence: mixed\n    guideline: 写作\nindicators: []\n")
	if _, err := Load(dir); err == nil {
		t.Fatal("id 与文件名不一致应被拒绝（T1）")
	}
}

func TestLoadValidatesSections(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"章节 id 重复", "sections:\n  - id: s1\n    title: A\n    level: 1\n    style_role: heading1\n    evidence: mixed\n    guideline: g\n  - id: s1\n    title: B\n    level: 1\n    style_role: heading1\n    evidence: mixed\n    guideline: g\n", "重复"},
		{"level 非法", "sections:\n  - id: s1\n    title: A\n    level: 4\n    style_role: heading1\n    evidence: mixed\n    guideline: g\n", "level"},
		{"标题带手写序号", "sections:\n  - id: s1\n    title: 一、总体情况\n    level: 1\n    style_role: heading1\n    evidence: mixed\n    guideline: g\n", "序号"},
		{"guideline 为空", "sections:\n  - id: s1\n    title: A\n    level: 1\n    style_role: heading1\n    evidence: mixed\n    guideline: \"\"\n", "写作规范"},
		{"可选节缺披露文案", "sections:\n  - id: s1\n    title: A\n    level: 1\n    style_role: heading1\n    evidence: mixed\n    guideline: g\n    optional: true\n", "披露"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTemplate(t, dir, "alpha.yaml", validHead()+tc.body)
			_, err := Load(dir)
			if err == nil {
				t.Fatalf("应被拒绝: %s", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("错误信息应包含 %q，实际: %v", tc.want, err)
			}
		})
	}
}

func TestLoadValidatesIndicators(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"指标指向不存在的章节", "indicators:\n  - key: a\n    label: 甲\n    section: nope\n    patterns: [\"x\"]\n", "章节"},
		{"正则非法", "indicators:\n  - key: a\n    label: 甲\n    section: s1\n    patterns: [\"[\"]\n", "正则"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTemplate(t, dir, "alpha.yaml",
				validHead()+"sections:\n  - id: s1\n    title: A\n    level: 1\n    style_role: heading1\n    evidence: mixed\n    guideline: g\n"+tc.body)
			_, err := Load(dir)
			if err == nil {
				t.Fatalf("应被拒绝: %s", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("错误信息应包含 %q，实际: %v", tc.want, err)
			}
		})
	}
}

// TestLoadRejectsBadYAML 语法错误的文件必须给出文件名，
// 否则三个模板里排查一个坏文件无从下手。
func TestLoadRejectsBadYAML(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "broken.yaml", "id: [unclosed\n")
	_, err := Load(dir)
	if err == nil {
		t.Fatal("非法 YAML 应被拒绝")
	}
	if !strings.Contains(err.Error(), "broken.yaml") {
		t.Errorf("错误信息应包含文件名，实际: %v", err)
	}
}

// TestLoadSkipsNonYAML 目录里的无关文件不应导致加载失败。
func TestLoadSkipsNonYAML(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "alpha.yaml", validTemplate())
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("说明"), 0o600); err != nil {
		t.Fatal(err)
	}
	templates, err := Load(dir)
	if err != nil {
		t.Fatalf("无关文件不应导致失败: %v", err)
	}
	if len(templates) != 1 {
		t.Errorf("模板数 = %d, want 1", len(templates))
	}
}

// TestTemplateResolvesVars 验证 {{var}} 替换。兜底模板的年份字段若不替换，
// 第二年就会生成"2026 年以来"的错误标题。
func TestTemplateResolvesVars(t *testing.T) {
	templates, err := Load(repoTemplates(t))
	if err != nil {
		t.Fatal(err)
	}
	tpl := templates["bottom_line"]
	found := false
	for _, s := range tpl.Sections {
		if s.ID == "sec_new_identified_comparison" {
			found = true
			if strings.Contains(s.Title, "{{") {
				t.Errorf("标题未完成变量替换: %q", s.Title)
			}
			if !strings.Contains(s.Title, "2026") {
				t.Errorf("标题应含默认年份，实际: %q", s.Title)
			}
		}
	}
	if !found {
		t.Fatal("兜底模板缺少第五节")
	}
}

func writeTemplate(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatalf("写模板失败: %v", err)
	}
}

func validHead() string {
	return "id: alpha\nname: 测试模板\nversion: 1\nexport_template: periodic\ntarget_docx: periodic.docx\n"
}

func validTemplate() string {
	return validHead() + "sections:\n  - id: s1\n    title: 总体\n    level: 1\n    style_role: heading1\n    evidence: mixed\n    guideline: 按公文表述\nindicators: []\n"
}
