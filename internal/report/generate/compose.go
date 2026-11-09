// Package generate 按模板把取数结果写成报告正文。
//
// 它是整条链路的收口：模板章节 → 锚点取数 → 写作规范注入 → 模型成文 →
// 核验 → ReportDocument。上游各步都已独立可测，这里只做编排，
// 不引入新的判断逻辑。
package generate

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/fetch"
	"github.com/Tencent/WeKnora/internal/report/plan"
	"github.com/Tencent/WeKnora/internal/report/template"
)

// systemPrompt 是所有章节共用的角色与红线说明。
const systemPrompt = `你是一名政府公文写作助手，负责撰写防止返贫监测分析报告的章节正文。

必须遵守：
1. 只能使用「本节可用数据」中给出的数字。不得引入任何其他数值，不得做加减乘除推算出新数字。
2. 「待核验数据」只表示尚未核实。不得写成材料未提供，不得估算或以其他口径替代。
3. 只输出正文段落，不要输出章节标题、不要加序号、不要用 Markdown 标记。
4. 使用公文语体：客观陈述、数据先行、结论从数据中来。
5. 数据引用带单位，户与人不可混用。百分比保留一位小数。

表述准确性（真实材料上出现过的问题，务必避免）：
6. 户占比与人占比必须分开表述、各自写明口径，写成「（户占比）」「（人占比）」。
   但如果数据里只提供了其中一个口径，就只陈述那一个——不得把同一个百分比
   同时标成户占比和人占比。两者数值恰好相同时，也只在确实算过两个口径时才并列。
7. 「其中」只能引出子集。若后者口径更大或口径不同（如「含兜底保障已消除风险对象」
   相对于「已消除风险对象」），不得用「其中」，应写成「若将……计入，则为……」。
8. 同一段里不要连续罗列超过 5 个数字而不加判断，读者无法从数据堆里看出结论。`

// sectionInput 是某一节的写作素材。
type sectionInput struct {
	Title     string
	Level     int
	Guideline string
	Available []string
	Missing   []string
	Absent    []string
	// Disclosure 是可选章节缺失时的标准披露文案。
	Disclosure    string
	NarrativeOnly bool
}

// compose 把章节与取数结果组装成写作提示词。
//
// writing_guidelines 原样嵌入，不做变量替换：它是业务方维护的纯文本资产，
// 一旦掺入运行时数据，业务人员就再也改不动了。数据从单独的段落注入。
func compose(s template.Section, p plan.Plan, fr fetch.Result) sectionInput {
	in := sectionInput{
		Title:      s.Title,
		Level:      s.Level,
		Guideline:  s.Guideline,
		Disclosure: s.OmissionDisclosure,
	}

	seen := make(map[string]bool)
	for _, f := range p.Fields {
		if f.Section != s.ID {
			continue
		}
		// 同一指标可能在多个锚点出现，正文里只列一次
		label := f.Key
		if seen[label] {
			continue
		}
		seen[label] = true

		if v, ok := fr.Get(f.Anchor, f.Key); ok {
			in.Available = append(in.Available, formatValue(label, v, f.Unit))
			continue
		}
		if table, ok := fr.Tables[f.Anchor+"."+f.Key]; ok {
			in.Available = append(in.Available, fmt.Sprintf("%s：已核验的明细表，共 %d 行", label, len(table.Rows)))
			continue
		}
		note := f.Reason
		if f.OptionalAbsence {
			in.Absent = append(in.Absent, label+"（"+note+"）")
			continue
		}
		if note == "" {
			note = "查询或计算尚未取得可核验值"
		}
		in.Missing = append(in.Missing, label+"（"+note+"）")
	}
	return in
}

// prompt 生成该节的用户提示词。
func (in sectionInput) prompt() string {
	var b strings.Builder

	b.WriteString("## 章节：" + in.Title + "\n\n")
	b.WriteString("### 写作规范（必须遵守）\n")
	b.WriteString(in.Guideline + "\n")

	if len(in.Available) > 0 {
		b.WriteString("\n### 本节可用数据（已核验，只能使用这些数字）\n")
		for _, a := range in.Available {
			b.WriteString("- " + a + "\n")
		}
	} else {
		b.WriteString("\n### 本节可用数据\n本节没有任何可取的数据。\n")
	}

	if len(in.Missing) > 0 {
		b.WriteString("\n### 待核验数据（不等同于材料缺失）\n")
		for _, m := range in.Missing {
			b.WriteString("- " + m + "\n")
		}
	}

	b.WriteString("\n### 输出要求\n直接输出正文，不要标题、不要序号、不要 Markdown。\n")
	if in.NarrativeOnly {
		b.WriteString("已核验的数字及缺项说明由程序写入后续段落。正文只归纳可由本节证据支持的趋势与口径，不复述具体数字，不判断资料是否缺失或待核验，也不要声称数据待核验。\n")
	}
	return b.String()
}

// hasData 判断该节是否有任何可取数据。没有任何数据的章节整节跳过，
// 由模板的披露文案说明——这比让模型对着空数据硬写要安全。
func hasData(s template.Section, p plan.Plan, fr fetch.Result) bool {
	for _, f := range p.Fields {
		if f.Section != s.ID {
			continue
		}
		if _, ok := fr.Get(f.Anchor, f.Key); ok {
			return true
		}
		if _, ok := fr.Tables[f.Anchor+"."+f.Key]; ok {
			return true
		}
	}
	return false
}

// formatValue 把数值与单位拼成正文可直接引用的形式。
func formatValue(label string, v float64, unit string) string {
	if strings.Contains(unit, "%") {
		return fmt.Sprintf("%s：%s%%", label, metricNumber(v, unit))
	}
	return fmt.Sprintf("%s：%s %s", label, metricNumber(v, unit), unit)
}

func metricNumber(value float64, unit string) string {
	precision := -1
	if unit == "%" {
		precision = 1
	}
	return strconv.FormatFloat(value, 'f', precision, 64)
}
