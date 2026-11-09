package generate

import (
	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/fetch"
)

func monitoringFocus(fr fetch.Result) []doc.Block {
	withFact := func(anchor, field, unit, subject, action string) doc.Block {
		if value, ok := fr.Get(anchor, field); ok {
			action = subject + metricNumber(value, unit) + unit + "。" + action
		}
		return evidenceParagraph(action, "")
	}
	return []doc.Block{
		withFact("overview_bundle", "今年新识别户数", "户", "今年新识别监测对象", "对照新识别对象及风险再标注明细，逐户核对识别时点和风险类型。"),
		evidenceParagraph("结合新识别对象人均纯收入分组，对低收入对象核查收入构成及变化，及时复核收入异常记录。", ""),
		evidenceParagraph("对照主要风险分类和帮扶措施记录，分别核实住房、饮水、义务教育和基本医疗保障情况。", ""),
		withFact("measures_total_all", "享受帮扶措施总户数", "户", "已享受帮扶措施的监测对象共", "对照帮扶措施清单核查未覆盖对象和措施落实进度，区分已登记与已落实。"),
		withFact("overview_bundle", "未消除风险户数", "户", "未消除风险的监测对象共", "对照风险消除率靠后地区和未消除风险时间分布，核查帮扶措施是否与实际风险相匹配。"),
	}
}
