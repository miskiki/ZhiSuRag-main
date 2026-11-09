package plan

import (
	"strings"

	"github.com/Tencent/WeKnora/internal/report/template"
)

var reliefPopulation = map[string]string{
	"poverty_population_bundle": "脱贫户",
	"monitor_objects_bundle":    "监测对象",
	"deduplicated_bundle":       "脱贫户和监测对象去重",
	"new_identified_bundle":     "新识别监测对象",
	"uneliminated_bundle":       "未消除风险监测对象",
}

var reliefAliases = map[string]string{
	"四类人员涉及户数": "涉及户数", "四类人员户内人口数": "户内人口数", "四类人员涉及人数": "涉及人数",
	"低保户数": "低保户", "低保人数": "低保人口", "低保户内人口": "低保户内人口",
	"特困户数": "特困户", "特困人数": "特困人口", "特困户内人口": "特困户内人口",
	"整户低保户数": "整户低保户", "整户低保人数": "整户低保户人口",
	"整户特困户数": "整户特困户", "整户特困人数": "整户特困户人口",
	"残疾人涉及户数": "涉及户数",
}

func planBottomLineTotal(anchor, section string, f template.AnchorField, tables []Table) FieldPlan {
	p := FieldPlan{Anchor: anchor, Section: section, Key: f.Key, Unit: f.Unit, Method: MethodMissing}
	if f.Derived {
		p.Method, p.Expr = MethodDerived, f.Expr
		return p
	}
	col := f.Key
	var candidates []Table
	for _, t := range tables {
		name := strings.TrimSpace(t.Sheet)
		switch anchor {
		case "bottom_line_overview_bundle":
			switch f.Key {
			case "全省低保户数", "全省特困户数", "全省低保边缘家庭户数", "全省支出型困难家庭户数":
				if name != "统计" {
					continue
				}
			case "全省低保人数", "全省特困人数", "全省低保边缘家庭人数", "全省支出型困难家庭人数":
				if name != "统计" {
					continue
				}
				col = map[string]string{"全省低保人数": "低保合计", "全省特困人数": "特困合计", "全省低保边缘家庭人数": "低保边缘家庭合计", "全省支出型困难家庭人数": "支出型困难家庭合计"}[f.Key]
			case "脱贫户和监测对象去重户数", "脱贫户和监测对象去重人数":
				if !reliefSheet(name, reliefPopulation["deduplicated_bundle"], "four") {
					continue
				}
				col = map[string]string{"脱贫户和监测对象去重户数": "总户数", "脱贫户和监测对象去重人数": "总人数"}[f.Key]
			default:
				continue
			}
		case "added_low_income_bundle":
			if name != "新增农村低保纳入防贫对象情况" {
				continue
			}
			col = map[string]string{"新增农村低保总户数": "新增农村低保总户数", "新增农村低保总人数": "总人数", "其中纳入防贫对象户数": "其中防贫对象总户数", "其中纳入防贫对象人数": "总人数_2"}[f.Key]
		default:
			group := "four"
			switch {
			case strings.Contains(f.Key, "残疾"):
				group = "disability"
			case strings.HasPrefix(f.Key, "低保边缘") || strings.HasPrefix(f.Key, "支出型"):
				group = "edge"
			case strings.Contains(f.Key, "低保") || strings.Contains(f.Key, "特困"):
				group = "relief"
			}
			if anchor == "registered_relief_bundle" && strings.HasPrefix(f.Key, "建档立卡兜底") {
				if !strings.HasSuffix(name, "年兜底户统计") {
					continue
				}
				col = map[string]string{"建档立卡兜底户数": "兜底户", "建档立卡兜底人数": "兜底人数"}[f.Key]
			} else {
				if !reliefSheet(name, reliefPopulation[anchor], group) {
					continue
				}
				if alias := reliefAliases[f.Key]; alias != "" {
					col = alias
				}
			}
		}
		t.Sheet = "民政比对来源"
		candidates = append(candidates, t)
	}
	p = planSourceTotal(p, "民政比对来源", col, candidates)
	if p.Method == MethodMissing && anchor == "bottom_line_overview_bundle" &&
		strings.HasPrefix(f.Key, "全省") && strings.HasSuffix(f.Key, "户数") &&
		len(candidates) == 1 && hasColumns(candidates[0], "低保合计", "特困合计", "低保边缘家庭合计", "支出型困难家庭合计") &&
		!hasColumns(candidates[0], col) {
		p.OptionalAbsence = true
		p.Reason = "统计表提供对应人数，未提供同口径户数"
	}
	return p
}

func reliefSheet(name, population, group string) bool {
	if population == "" {
		return false
	}
	match := strings.HasPrefix(name, population)
	if population == "监测对象" && group == "four" {
		match = match || strings.HasPrefix(name, "监测对民政")
	}
	if !match {
		return false
	}
	switch group {
	case "four":
		return strings.Contains(name, "低保、特困、低保边缘家庭") &&
			(population != "脱贫户" || !strings.HasPrefix(name, "脱贫户和"))
	case "relief":
		return strings.HasPrefix(name, population+"与低保、特困户")
	case "edge":
		return strings.HasPrefix(name, population+"与低保边缘家庭、支出型困难家庭")
	case "disability":
		return strings.HasPrefix(name, population+"与残疾人")
	}
	return false
}
