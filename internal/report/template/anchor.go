package template

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// AnchorSet 是全部数据锚点的定义。
//
// 锚点解决的问题：模板的 writing_guidelines 里写着「已消除、未消除、帮扶消除、
// 自然消除规模与占比」，但「占比」是谁比谁、单位是户还是人，只有取数的人知道。
// 锚点把这份隐含约定显式化——每个锚点声明它需要哪些字段、单位是什么、
// 字段是直接查得还是算出来的。
//
// 字段名沿用参考项目的实际取值口径（如「四类人员户占比」），因为那是业务
// 方审核过的表述；换成自造的名字会让报告和存量材料对不上。
type AnchorSet struct {
	Version string                `yaml:"version"`
	Groups  map[string]FieldGroup `yaml:"groups"`
	Anchors map[string]Anchor     `yaml:"anchors"`
}

// FieldGroup 是一组可被多个锚点复用的字段。
//
// 两种形态：
//   - 普通组：直接给 Fields 列表
//   - 分类组：给 Categories + PerCategory，表示「对每个类别都要这几个数」，
//     如 11 类致贫风险 × (户数, 人数, 户占比)
type FieldGroup struct {
	Label       string        `yaml:"label"`
	Fields      []AnchorField `yaml:"fields,omitempty"`
	Categories  []string      `yaml:"categories,omitempty"`
	PerCategory []AnchorField `yaml:"per_category,omitempty"`
}

// Anchor 是一个数据锚点。
type Anchor struct {
	Label  string        `yaml:"label"`
	Group  string        `yaml:"group,omitempty"`
	Fields []AnchorField `yaml:"fields,omitempty"`
	// Base 是分类组占比的分母，写作 {锚点名.字段名} 或 {字段名}。
	// 分类组的 per_category 里用 {base} 占位，展开时替换。
	// 11 类风险、14 类措施在「全部对象 / 未消除 / 新识别」三个锚点里
	// 分母各不相同，只能由锚点自己声明。
	Base string `yaml:"base,omitempty"`
}

// AnchorField 是锚点中的一个字段。
type AnchorField struct {
	Key  string `yaml:"key" json:"key"`
	Unit string `yaml:"unit" json:"unit"`
	Hint string `yaml:"hint" json:"hint,omitempty"`
	// Derived 表示该字段不能直接查得，需由其他字段计算。
	Derived bool `yaml:"derived" json:"derived,omitempty"`
	// Expr 是派生字段的计算式，字段引用用花括号包裹：
	//   {四类人员涉及户数} / {总户数} * 100
	// 花括号是必需的——中文字段名没有词边界，不加定界符无法判断名称到哪结束。
	Expr string `yaml:"expr" json:"expr,omitempty"`
}

// ResolvedAnchor 是合并了字段组之后的锚点。
type ResolvedAnchor struct {
	Key         string
	Label       string
	Fields      []AnchorField
	Categories  []string
	PerCategory []AnchorField
	Base        string
}

// LoadAnchors 读取并校验锚点定义。
//
// 与 Load 分开，是因为锚点文件与模板目录同构但语义不同：
// 放在模板目录里会被当成模板解析，所以独立成文件。
func LoadAnchors(path string) (*AnchorSet, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("anchor: 读取 %s 失败: %w", path, err)
	}
	var set AnchorSet
	if err := yaml.Unmarshal(raw, &set); err != nil {
		return nil, fmt.Errorf("anchor: 解析 %s 失败: %w", path, err)
	}
	if err := set.validate(); err != nil {
		return nil, fmt.Errorf("anchor: %s 不合法: %w", path, err)
	}
	return &set, nil
}

// validate 执行锚点规范的 A1-A6。
func (a *AnchorSet) validate() error {
	if strings.TrimSpace(a.Version) == "" {
		return fmt.Errorf("缺少 version（A1）")
	}
	if len(a.Anchors) == 0 {
		return fmt.Errorf("没有任何锚点定义（A2）")
	}

	for name, g := range a.Groups {
		if g.Label == "" {
			return fmt.Errorf("字段组 %q 缺少 label（A3）", name)
		}
		hasFields := len(g.Fields) > 0
		hasCats := len(g.Categories) > 0 || len(g.PerCategory) > 0
		switch {
		case hasFields && hasCats:
			return fmt.Errorf("字段组 %q 不能同时定义 fields 与 categories（A3）", name)
		case !hasFields && !hasCats:
			return fmt.Errorf("字段组 %q 既没有 fields 也没有 categories（A3）", name)
		case hasCats && (len(g.Categories) == 0 || len(g.PerCategory) == 0):
			return fmt.Errorf("字段组 %q 的 categories 与 per_category 必须成对出现（A3）", name)
		}
		if err := checkFields(g.Fields, "字段组 "+name); err != nil {
			return err
		}
		if err := checkFields(g.PerCategory, "字段组 "+name+" 的 per_category"); err != nil {
			return err
		}
	}

	for key, an := range a.Anchors {
		if an.Label == "" {
			return fmt.Errorf("锚点 %q 缺少 label（A4）", key)
		}
		if an.Group != "" {
			if _, ok := a.Groups[an.Group]; !ok {
				return fmt.Errorf("锚点 %q 引用了不存在的字段组 %q（A5）", key, an.Group)
			}
		}
		if len(an.Fields) == 0 && an.Group == "" {
			return fmt.Errorf("锚点 %q 没有任何字段（A4）", key)
		}
		if err := checkFields(an.Fields, "锚点 "+key); err != nil {
			return err
		}
	}
	return nil
}

func checkFields(fields []AnchorField, where string) error {
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		if strings.TrimSpace(f.Key) == "" {
			return fmt.Errorf("%s 存在空字段名（A6）", where)
		}
		if seen[f.Key] {
			return fmt.Errorf("%s 的字段 %q 重复（A6）", where, f.Key)
		}
		seen[f.Key] = true
		if strings.TrimSpace(f.Unit) == "" {
			return fmt.Errorf("%s 的字段 %q 缺少单位（A6）——户/人混淆是这类报告最常见的事故", where, f.Key)
		}
	}
	return nil
}

// Resolve 返回合并了字段组之后的锚点定义。
func (a *AnchorSet) Resolve(key string) (ResolvedAnchor, bool) {
	an, ok := a.Anchors[key]
	if !ok {
		return ResolvedAnchor{}, false
	}
	out := ResolvedAnchor{Key: key, Label: an.Label, Fields: an.Fields, Base: an.Base}

	if an.Group != "" {
		g := a.Groups[an.Group]
		out.Fields = append(append([]AnchorField{}, g.Fields...), an.Fields...)
		out.Categories = g.Categories
		out.PerCategory = g.PerCategory
	}
	return out, true
}

// ValidateTemplates 校验模板引用的锚点都已定义。
//
// 这是模板规范 T10 的延伸：锚点名写错（elimination_bundel）在运行时
// 只表现为「数据没注入」，极难排查，必须在加载期拦住。
func (a *AnchorSet) ValidateTemplates(tpls map[string]*Template) error {
	for id, tpl := range tpls {
		for _, s := range tpl.Sections {
			for _, name := range s.Anchors {
				if _, ok := a.Anchors[name]; !ok {
					return fmt.Errorf("模板 %s 的章节 %s 引用了未定义的锚点 %q", id, s.ID, name)
				}
			}
		}
	}
	return nil
}

// AnchorKeys 返回全部锚点名，便于生成文档与测试。
func (a *AnchorSet) AnchorKeys() []string {
	out := make([]string, 0, len(a.Anchors))
	for k := range a.Anchors {
		out = append(out, k)
	}
	return out
}

// FieldCount 统计锚点声明的字段总数（含分类展开）。
func (r ResolvedAnchor) FieldCount() int {
	return len(r.Fields) + len(r.Categories)*len(r.PerCategory)
}
