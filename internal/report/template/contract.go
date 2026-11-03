package template

import (
	"fmt"
	"regexp"
	"strings"
)

// MaterialFile 描述一份参与分析的表格材料的可见特征。
//
// 契约只看"表面"：文件标题、工作表名、列名。它不读数据——判断的是
// "这份材料有没有这个指标"，不是"这个指标等于多少"。后者属于取数阶段。
type MaterialFile struct {
	Title  string
	Tables []MaterialTable
}

// MaterialTable 是一份材料里的一张表。
type MaterialTable struct {
	Name    string
	Columns []string
}

// IndicatorStatus 是单个指标的判定结果。
type IndicatorStatus struct {
	Key     string
	Label   string
	Section string
	Present bool
	Matched string // 命中的文本片段，排查"为什么判它在"时用
}

// SectionDecision 是单个章节的契约决策。
type SectionDecision struct {
	SectionID     string
	Omitted       bool     // true 表示整节跳过
	Disclosure    string   // Omitted 时的披露文案
	MissingLabels []string // 未整节跳过时记录的缺失指标
}

// ContractResult 是一次契约评估的完整结果。
type ContractResult struct {
	// HasTableMaterial 表示材料里是否存在任何表格。
	// 没有表格时契约不做任何跳过判断（fail open）：此时无法区分
	// "指标在文档里"和"指标根本没给"，宁可交给后续阶段处理。
	HasTableMaterial bool
	// Indicators 按模板声明顺序返回。
	Indicators []IndicatorStatus
	// Sections 按章节 ID 索引，只包含有指标契约的章节。
	Sections map[string]SectionDecision
	// GlobalNotes 是整体覆盖率的说明。
	GlobalNotes []string
	// Absent / Total 是缺失与总指标数。
	Absent, Total int
}

// Indicator 按 key 取单个指标的判定。
func (r ContractResult) Indicator(key string) (IndicatorStatus, bool) {
	for _, st := range r.Indicators {
		if st.Key == key {
			return st, true
		}
	}
	return IndicatorStatus{}, false
}

// Coverage 返回指标覆盖率（0-1）。无指标时返回 1。
func (r ContractResult) Coverage() float64 {
	if r.Total == 0 {
		return 1
	}
	return float64(r.Total-r.Absent) / float64(r.Total)
}

// Evaluate 用材料特征评估模板的指标契约。
//
// 核心规则（源自参考项目 contract.py，语义保持一致）：
//   - 某节全部必需指标都不在材料里 → 整节跳过并给出披露文案；
//   - 部分缺失 → 不跳过，记录缺失项，写作阶段不得对缺失口径作推断；
//   - 缺失过半 → 追加一条全局说明；
//   - 没有任何表格材料 → 不做任何跳过（无法判断就先不判）。
//
// 这样做的意义在于把"材料里没有"从生成阶段提前到规划阶段：
// 不浪费 token 去写注定要删的内容，也不给模型留下编造的空间。
func Evaluate(tpl *Template, files []MaterialFile) ContractResult {
	res := ContractResult{Sections: map[string]SectionDecision{}}
	if tpl == nil {
		return res
	}

	profile := buildProfile(files)
	res.HasTableMaterial = anyTableMaterial(files)

	bySection := map[string][]int{}
	for i, ind := range tpl.Indicators {
		var found string
		if res.HasTableMaterial {
			for _, p := range ind.Patterns {
				re, err := regexp.Compile(p)
				if err != nil {
					continue
				}
				if loc := re.FindStringIndex(profile); loc != nil {
					found = profile[loc[0]:loc[1]]
					break
				}
			}
		}
		st := IndicatorStatus{
			Key: ind.Key, Label: ind.Label, Section: ind.Section,
			Present: found != "", Matched: found,
		}
		res.Indicators = append(res.Indicators, st)
		res.Total++
		if !st.Present {
			res.Absent++
		}
		bySection[ind.Section] = append(bySection[ind.Section], i)
	}

	sectionByID := make(map[string]Section, len(tpl.Sections))
	for _, s := range tpl.Sections {
		sectionByID[s.ID] = s
	}

	for _, s := range tpl.Sections {
		idx, ok := bySection[s.ID]
		if !ok {
			continue // 没有契约指标的章节不受影响
		}
		// 没有表格材料时不做任何跳过：无法区分"指标在文档里"与"指标没给"。
		if !res.HasTableMaterial {
			continue
		}
		var missing []string
		for _, i := range idx {
			if !res.Indicators[i].Present {
				missing = append(missing, tpl.Indicators[i].Label)
			}
		}
		if len(missing) == 0 {
			continue
		}

		if len(missing) == len(idx) {
			res.Sections[s.ID] = SectionDecision{
				SectionID:  s.ID,
				Omitted:    true,
				Disclosure: sectionDisclosure(s, missing),
			}
		} else {
			res.Sections[s.ID] = SectionDecision{
				SectionID:     s.ID,
				MissingLabels: missing,
			}
		}
	}

	// 缺失过半时追加全局说明，让读者对整份报告的覆盖范围有预期。
	if res.HasTableMaterial && res.Total >= 2 && res.Absent*2 >= res.Total {
		res.GlobalNotes = append(res.GlobalNotes, fmt.Sprintf(
			"当前材料仅覆盖本模板部分必需指标（缺失 %d/%d），报告按可核验范围生成，缺失口径不作推断。",
			res.Absent, res.Total))
	}
	return res
}

// buildProfile 拼出用于匹配的文本：文件标题 + 工作表名 + 列名。
// 表名承载业务语义（"新增低保表"本身就说明指标存在），只看列名会漏判。
func buildProfile(files []MaterialFile) string {
	var parts []string
	for _, f := range files {
		if strings.TrimSpace(f.Title) != "" {
			parts = append(parts, f.Title)
		}
		for _, tb := range f.Tables {
			if strings.TrimSpace(tb.Name) != "" {
				parts = append(parts, tb.Name)
			}
			for _, c := range tb.Columns {
				if strings.TrimSpace(c) != "" {
					parts = append(parts, c)
				}
			}
		}
	}
	return strings.Join(parts, " ")
}

// anyTableMaterial 判断材料里是否存在真正的表格。
//
// 不能用"拼出的文本非空"来判定：一份纯文档也有标题，但它的标题不该
// 让系统误以为"存在表格材料"进而开始做跳章判断。
func anyTableMaterial(files []MaterialFile) bool {
	for _, f := range files {
		for _, tb := range f.Tables {
			if len(tb.Columns) > 0 {
				return true
			}
		}
	}
	return false
}

// sectionDisclosure 优先使用章节自带文案，没有时生成默认文案。
func sectionDisclosure(s Section, missing []string) string {
	if strings.TrimSpace(s.OmissionDisclosure) != "" {
		return s.OmissionDisclosure
	}
	return fmt.Sprintf(
		"本次材料未提供以下必需指标：%s。按规范跳过本节细分统计并如实说明，不以其他口径替代或估算。",
		strings.Join(missing, "、"))
}
