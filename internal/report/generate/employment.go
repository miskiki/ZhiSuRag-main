package generate

import (
	"strings"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/fetch"
	"github.com/Tencent/WeKnora/internal/report/plan"
	"github.com/Tencent/WeKnora/internal/report/template"
)

func employmentParagraph(text string) doc.Block {
	return doc.Block{Type: doc.BlockParagraph, Spans: []doc.Span{{Text: text}}}
}

// employmentSection writes checked workbook results directly into the prose.
// The weekly coverage measures and the quarterly employment measures have
// different populations and are presented in separate paragraphs.
func employmentSection(s template.Section, p plan.Plan, fr fetch.Result) []doc.Block {
	var blocks []doc.Block
	subheading := func(title string) {
		blocks = append(blocks, doc.Block{Type: doc.BlockHeading, Level: 2, Text: title})
	}
	prose := func(text string) {
		blocks = append(blocks, employmentParagraph(text))
	}
	metrics := func(prefix string, keys ...string) {
		var facts []string
		for _, key := range keys {
			for _, field := range p.Fields {
				if field.Section != s.ID || field.Key != key {
					continue
				}
				if value, ok := fr.Get(field.Anchor, field.Key); ok {
					facts = append(facts, key+"为"+metricNumber(value, field.Unit)+field.Unit)
				}
				break
			}
		}
		if len(facts) > 0 {
			prose(prefix + strings.Join(facts, "，") + "。")
		}
	}
	rank := func(key string) {
		for _, anchor := range s.Anchors {
			claim := anchor + "." + key
			table, ok := fr.Tables[claim]
			if !ok {
				continue
			}
			var entries []string
			for _, row := range table.Rows[:min(3, len(table.Rows))] {
				entries = append(entries, row[0]+row[1]+"户")
			}
			if len(entries) > 0 {
				b := employmentParagraph("按帮扶户数排序，靠前的设区市依次为" + strings.Join(entries, "、") + "。")
				b.Spans[0].EvidenceRef = claim
				blocks = append(blocks, b)
			}
		}
	}

	switch s.ID {
	case "sec_labor_employment":
		subheading("总体情况")
		metrics("按本期周监测表口径，", "脱贫户数", "脱贫人数", "监测对象总户数", "监测对象总人数")
		metrics("按两类对象去重口径，", "脱贫户和监测对象去重户数", "脱贫户和监测对象去重人数")
		subheading("就业帮扶落实及地区分布")
		metrics("在监测对象中，", "享受帮扶措施总户数", "享受帮扶措施户占比")
		metrics("其中就业帮扶方面，", "就业帮扶户数", "就业帮扶人数", "就业帮扶户占比", "就业帮扶人占比")
		metrics("分组看，", "未消除风险对象就业帮扶户数", "未消除风险对象就业帮扶人数", "未消除风险对象就业帮扶户占比", "未消除风险对象就业帮扶人占比")
		metrics("", "新识别对象就业帮扶户数", "新识别对象就业帮扶人数", "新识别对象就业帮扶户占比", "新识别对象就业帮扶人占比")
		metrics("", "实际外出务工人数")
		rank("设区市就业帮扶排名")
		subheading("与上期及上年末比较")
		prose("本次材料缺少可比期间的就业监测数据，实际就业规模及就业率变化待核验。")
		subheading("未就业人员情况")
		prose("未就业原因、就业意愿及岗位需求须依据就业监测明细核实。")
		subheading("务工回流人员情况")
		prose("返乡回流规模、回流后再就业及就业意愿待回流人员台账核验。")
		prose("工作提示：逐人核实未就业和回流人员的就业意愿、务工去向及帮扶需求，及时更新就业监测信息。")
	case "sec_employment_forms":
		subheading("就业形式及帮扶措施")
		prose("本期周监测表反映帮扶措施覆盖情况。单位录用、灵活就业、个体经营等实际就业形式及其变化，须按就业监测明细核实。")
		metrics("按监测对象户统计，", "就业帮扶户数", "就业帮扶户占比", "产业帮扶户数", "产业帮扶户占比")
		metrics("公益性岗位方面，", "公益岗位帮扶户数", "公益岗位帮扶户占比")
		prose("各项帮扶措施可覆盖同一对象，分项覆盖比例分别反映措施落实情况。")
		subheading("务工就业不稳风险")
		metrics("按周监测表记录，", "总对象因务工就业不稳户数", "总对象因务工就业不稳人数", "总对象因务工就业不稳户占比")
		metrics("分组看，", "未消除对象因务工就业不稳户数", "未消除对象因务工就业不稳人数", "未消除对象因务工就业不稳户占比")
		metrics("", "新识别对象因务工就业不稳户数", "新识别对象因务工就业不稳人数", "新识别对象因务工就业不稳户占比")
		metrics("风险再标注方面，", "累计因务工就业不稳再标注户数", "累计因务工就业不稳再标注人数")
		metrics("按今年口径，", "今年因务工就业不稳再标注户数", "今年因务工就业不稳再标注人数")
	case "sec_public_welfare_jobs":
		subheading("公益性岗位帮扶覆盖")
		metrics("按监测对象帮扶覆盖口径，", "公益岗位帮扶户数", "公益岗位帮扶人数", "公益岗位帮扶户占比", "公益岗位帮扶人占比")
		metrics("在未消除风险对象中，", "未消除公益岗位户数", "未消除公益岗位人数", "未消除公益岗位户占比")
		metrics("在新识别对象中，", "新识别公益岗位户数", "新识别公益岗位人数", "新识别公益岗位户占比")
		subheading("设区市分布")
		rank("设区市公益岗位排名")
		prose("工作提醒：对照公益性岗位台账核实实际在岗人数、签约和工资发放情况，优先安置符合条件且就业困难的对象。")
	case "sec_recommendations":
		prose("围绕务工就业不稳的监测对象，逐户核实失业原因、就业意愿和帮扶落实情况，按需提供岗位推荐、技能培训或劳务协作服务。")
		prose("结合各地公益岗位帮扶分布，复核岗位适配、协议签订和工资发放情况，并持续跟踪返乡回流人员再就业。")
	default:
		var keys []string
		for _, field := range p.Fields {
			if field.Section == s.ID {
				keys = append(keys, field.Key)
			}
		}
		metrics("根据本期专项台账，", keys...)
	}
	return blocks
}
