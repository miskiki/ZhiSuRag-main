// Package template 加载并校验报告模板。
//
// 模板是纯数据资产（YAML）：章节结构、指标清单、写作规范。把它从代码里
// 拆出来是为了让业务方改口径、加章节时不需要研发排期——但如果加载时不做
// 校验，模板写错只会在生成到一半时以莫名其妙的方式失败，所以这里把
// 模板规范里的 T1-T9 全部做成启动期校验。
package template

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Template 是一份报告模板。
type Template struct {
	ID             string            `yaml:"id" json:"id"`
	Name           string            `yaml:"name" json:"name"`
	DocumentTitle  string            `yaml:"document_title" json:"document_title,omitempty"`
	Version        int               `yaml:"version" json:"version"`
	ExportTemplate string            `yaml:"export_template" json:"export_template"`
	SourceTemplate string            `yaml:"source_template" json:"source_template,omitempty"`
	TargetDocx     string            `yaml:"target_docx" json:"target_docx"`
	Vars           map[string]string `yaml:"vars" json:"vars,omitempty"`
	Sections       []Section         `yaml:"sections" json:"sections"`
	Indicators     []Indicator       `yaml:"indicators" json:"indicators"`
}

// Section 是模板中的一个章节。
type Section struct {
	ID                 string   `yaml:"id" json:"id"`
	Title              string   `yaml:"title" json:"title"`
	Level              int      `yaml:"level" json:"level"`
	StyleRole          string   `yaml:"style_role" json:"style_role"`
	Evidence           string   `yaml:"evidence" json:"evidence"`
	RequiredMetrics    []string `yaml:"required_metrics" json:"required_metrics,omitempty"`
	Optional           bool     `yaml:"optional" json:"optional,omitempty"`
	OmissionDisclosure string   `yaml:"omission_disclosure" json:"omission_disclosure,omitempty"`
	Guideline          string   `yaml:"guideline" json:"guideline"`
	Anchors            []string `yaml:"anchors" json:"anchors,omitempty"`
}

// Indicator 是模板声明的一个必需指标。
type Indicator struct {
	Key      string   `yaml:"key" json:"key"`
	Label    string   `yaml:"label" json:"label"`
	Section  string   `yaml:"section" json:"section"`
	Patterns []string `yaml:"patterns" json:"patterns"`
}

// varPlaceholder 匹配 {{year}} 形式的变量引用。
var varPlaceholder = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_]+)\s*\}\}`)

// Load 读取目录下全部 .yaml / .yml 模板。
//
// 任何一个模板校验失败都会让整个 Load 失败：宁可拒绝启动，也不要带着
// 一份有问题的模板生成出"看起来正常"的报告。
func Load(dir string) (map[string]*Template, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("template: 读取模板目录失败: %w", err)
	}

	out := make(map[string]*Template)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".yaml" && ext != ".yml" {
			continue
		}
		name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))

		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("template: 读取 %s 失败: %w", e.Name(), err)
		}
		var tpl Template
		if err := yaml.Unmarshal(raw, &tpl); err != nil {
			return nil, fmt.Errorf("template: 解析 %s 失败: %w", e.Name(), err)
		}
		if err := tpl.validate(name); err != nil {
			return nil, fmt.Errorf("template: %s 不合法: %w", e.Name(), err)
		}
		tpl.resolveVars()
		out[tpl.ID] = &tpl
	}
	return out, nil
}

// validate 执行模板规范的 T1-T9。
func (t *Template) validate(fileBase string) error {
	if t.ID == "" || t.Name == "" {
		return fmt.Errorf("缺少 id 或 name")
	}
	if t.ID != fileBase {
		return fmt.Errorf("id %q 与文件名 %q 不一致（T1）", t.ID, fileBase)
	}
	if t.ExportTemplate == "" || t.TargetDocx == "" {
		return fmt.Errorf("缺少 export_template 或 target_docx")
	}
	if len(t.Sections) == 0 {
		return fmt.Errorf("没有任何章节")
	}

	seen := make(map[string]bool, len(t.Sections))
	for i, s := range t.Sections {
		if s.ID == "" {
			return fmt.Errorf("第 %d 个章节缺少 id", i+1)
		}
		if seen[s.ID] {
			return fmt.Errorf("章节 id %q 重复（T2）", s.ID)
		}
		seen[s.ID] = true
		if s.Level < 1 || s.Level > 3 {
			return fmt.Errorf("章节 %s 的 level=%d，必须在 1-3（T3）", s.ID, s.Level)
		}
		if i == 0 && s.Level != 1 {
			return fmt.Errorf("首个章节 level 必须为 1（T4）")
		}
		if hasManualOrdinal(s.Title) {
			return fmt.Errorf("章节 %s 标题 %q 含手写序号，序号由渲染器生成（T5）", s.ID, s.Title)
		}
		if strings.TrimSpace(s.Guideline) == "" {
			return fmt.Errorf("章节 %s 缺少写作规范（T6）", s.ID)
		}
		if s.Optional && strings.TrimSpace(s.OmissionDisclosure) == "" {
			return fmt.Errorf("可选章节 %s 必须提供披露文案（T9）", s.ID)
		}
	}

	for _, ind := range t.Indicators {
		if !seen[ind.Section] {
			return fmt.Errorf("指标 %s 指向不存在的章节 %q（T7）", ind.Key, ind.Section)
		}
		if ind.Key == "" || ind.Label == "" {
			return fmt.Errorf("指标缺少 key 或 label")
		}
		if len(ind.Patterns) == 0 {
			return fmt.Errorf("指标 %s 没有匹配模式（T8）", ind.Key)
		}
		for _, p := range ind.Patterns {
			if _, err := regexp.Compile(p); err != nil {
				return fmt.Errorf("指标 %s 的正则 %q 无法编译（T8）: %w", ind.Key, p, err)
			}
		}
	}

	// 变量引用必须能在 vars 里找到，否则 {{year}} 会原样出现在报告标题里。
	for _, s := range t.Sections {
		for _, field := range []string{s.Title, s.Guideline} {
			for _, m := range varPlaceholder.FindAllStringSubmatch(field, -1) {
				if _, ok := t.Vars[m[1]]; !ok {
					return fmt.Errorf("章节 %s 引用了未定义的变量 {{%s}}", s.ID, m[1])
				}
			}
		}
	}
	return nil
}

// resolveVars 把 {{key}} 替换成 vars 里的值。
func (t *Template) resolveVars() {
	if len(t.Vars) == 0 {
		return
	}
	replace := func(s string) string {
		return varPlaceholder.ReplaceAllStringFunc(s, func(m string) string {
			key := varPlaceholder.FindStringSubmatch(m)[1]
			if v, ok := t.Vars[key]; ok {
				return v
			}
			return m
		})
	}
	for i := range t.Sections {
		t.Sections[i].Title = replace(t.Sections[i].Title)
		t.Sections[i].Guideline = replace(t.Sections[i].Guideline)
	}
}

// hasManualOrdinal 检查标题是否以「一、」这类手写序号开头。
func hasManualOrdinal(title string) bool {
	runes := []rune(strings.TrimSpace(title))
	if len(runes) < 2 {
		return false
	}
	return strings.ContainsRune("一二三四五六七八九十", runes[0]) && runes[1] == '、'
}
