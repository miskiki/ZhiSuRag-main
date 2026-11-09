package plan

import (
	"fmt"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/template"
)

var monitoringSheets = map[string]string{
	"overview_bundle":            "表1",
	"population_bundle":          "表2",
	"identification_bundle":      "表3",
	"elimination_bundle":         "表4.1（4.3）",
	"uneliminated_time_dist":     "表4.4",
	"high_uneliminated_villages": "表4.5",
	"risks_total":                "表5.1",
	"risks_uneliminated":         "表5.2",
	"risks_newly_identified":     "表5.3",
	"measures_total_all":         "表6.1",
	"unelim_assistance":          "表6.2",
	"new_assistance":             "表6.3",
	"income_distribution":        "表7",
}

var monitoringAliases = map[string]map[string]string{
	"overview_bundle": {
		"脱贫人口户数": "脱贫户户数", "脱贫人口人数": "脱贫户人数",
		"监测对象总户数": "防止返贫致贫对象合计户数", "监测对象总人数": "防止返贫致贫对象合计人数",
		"由脱贫户纳入户数": "防止返贫致贫对象由脱贫户纳入户数", "由脱贫户纳入人数": "防止返贫致贫对象由脱贫户纳入人数",
		"由普通农户纳入户数": "防止返贫致贫对象由普通农户纳入户数", "由普通农户纳入人数": "防止返贫致贫对象由普通农户纳入人数",
		"已消除风险户数": "防止返贫致贫对象已消除风险户数", "已消除风险人数": "防止返贫致贫对象已消除风险人数",
		"未消除风险户数": "防止返贫致贫对象未消除风险户数", "未消除风险人数": "防止返贫致贫对象未消除风险人数",
		"含兜底保障已消除风险户数": "防止返贫致贫对象已消除风险(含兜底保障户)户数",
		"含兜底保障已消除风险人数": "防止返贫致贫对象已消除风险(含兜底保障户)人数",
		"脱贫户和监测对象去重户数": "脱贫户+防止返贫致贫对象（去重）户数",
		"脱贫户和监测对象去重人数": "脱贫户+防止返贫致贫对象（去重）人数",
		"今年新识别户数":      "防止返贫致贫对象今年新识别户数", "今年新识别人数": "防止返贫致贫对象今年新识别人数",
	},
	"population_bundle": {
		"上年末脱贫人口户数": "年底脱贫人口户数",
		"上年末脱贫人口人数": "年底脱贫人口人数",
	},
	"identification_bundle": {
		"今年新识别总户数": "今年防止返贫致贫对象新识别新识别户数", "今年新识别总人数": "今年防止返贫致贫对象新识别新识别人数",
		"边缘易致贫户数": "今年防止返贫致贫对象新识别边缘易致贫户新识别户数", "边缘易致贫人数": "今年防止返贫致贫对象新识别边缘易致贫户新识别人数",
		"脱贫不稳定户数": "今年防止返贫致贫对象新识别脱贫不稳定户新识别户数", "脱贫不稳定人数": "今年防止返贫致贫对象新识别脱贫不稳定户新识别人数",
		"突发严重困难户数": "今年防止返贫致贫对象新识别突发严重困难户新识别户数", "突发严重困难人数": "今年防止返贫致贫对象新识别突发严重困难户新识别人数",
		"累计风险再标注户数": "风险再标注防止返贫致贫对象户数", "累计风险再标注人数": "风险再标注防止返贫致贫对象人数",
		"当年风险再标注户数": "今年风险再标注防止返贫致贫对象户数", "当年风险再标注人数": "今年风险再标注防止返贫致贫对象人数",
		"有脱贫或监测对象乡镇数": "有脱贫人或防止返贫致贫对象乡镇数", "无监测对象乡镇数": "无防止返贫致贫对象乡镇数",
		"今年无新识别乡镇数": "今年无新识别防止返贫致贫对象乡镇数",
		"有对象行政村数":   "有脱贫人或防止返贫致贫对象村数", "无对象行政村数": "无防止返贫致贫对象村数",
		"今年无新识别对象行政村数": "今年无新识别防止返贫致贫对象村数",
	},
	"elimination_bundle": {
		"已消除风险户数": "防止返贫致贫对象已消除户数", "已消除风险人数": "防止返贫致贫对象已消除人数",
		"未消除风险户数": "防止返贫致贫对象未消除户数", "未消除风险人数": "防止返贫致贫对象未消除人数",
		"帮扶消除户数": "防止返贫致贫对象帮扶消除户数", "帮扶消除人数": "防止返贫致贫对象帮扶消除人数",
		"自然消除户数": "防止返贫致贫对象自然消除户数", "自然消除人数": "防止返贫致贫对象自然消除人数",
		"今年消除风险户数": "今年防止返贫致贫对象已消除风险户数",
		"今年消除风险人数": "今年防止返贫致贫对象已消除风险人数",
	},
	"uneliminated_time_dist": {
		"未消除总户数": "未消除风险防止返贫致贫对象户数", "未消除总人数": "未消除风险防止返贫致贫对象人数",
		"6个月以内户数": "其中识别时间在6个月(含)内户数", "6个月以内人数": "其中识别时间在6个月(含)内人数",
		"6个月至1年户数": "其中识别时间在6个月(不含)-1年(含)户数", "6个月至1年人数": "其中识别时间在6个月(不含)-1年(含)人数",
		"1年至2年户数": "其中识别时间在1年(不含)-2年(含)户数", "1年至2年人数": "其中识别时间在1年(不含)-2年(含)人数",
		"2年以上户数": "其中识别时间在2年(不含)以上户数", "2年以上人数": "其中识别时间在2年(不含)以上人数",
		"标注兜底保障户数": "其中兜底保障户户数", "标注兜底保障人数": "其中兜底保障户人数",
		"可研判风险消除户数": "其中可研判风险消除户数", "可研判风险消除人数": "其中可研判风险消除人数",
	},
	"measures_total_all": {
		"享受帮扶措施总户数": "享受帮扶措施户数", "享受帮扶措施户占比": "享受帮扶措施户数户占比",
		"户均享受帮扶措施数": "户均享受帮扶措施个数",
	},
	"unelim_assistance": {"未消除享受帮扶户数": "享受帮扶措施户数", "未消除享受帮扶户占比": "享受帮扶措施户数户占比"},
	"new_assistance":    {"新识别享受帮扶户数": "享受帮扶措施户数", "新识别享受帮扶户占比": "享受帮扶措施户数户占比"},
	"income_distribution": {
		"新识别总户数": "新识别防止返贫致贫对象户数", "新识别总人数": "新识别防止返贫致贫对象人数",
		"6000元及以下户数": "6000元(含)以下户数", "6000至8900元户数": "6000(不含)-8900(含)元户数",
		"8900至10000元户数": "8900(不含)-10000(含)元户数", "10000至13770元户数": "10000(不含)-13770(含)元户数",
		"13770至18000元户数": "13770(不含)-18000(含)元户数", "18000元以上户数": "18000(不含)元以上户数",
	},
}

var monitoringSheetOverrides = map[string]map[string]string{
	"identification_bundle": {
		"累计风险再标注户数": "表3.1", "累计风险再标注人数": "表3.1",
		"当年风险再标注户数": "表3.1", "当年风险再标注人数": "表3.1",
		"有脱贫或监测对象乡镇数": "表3.3", "无监测对象乡镇数": "表3.3", "今年无新识别乡镇数": "表3.3",
		"有对象行政村数": "表3.3", "无对象行政村数": "表3.3", "今年无新识别对象行政村数": "表3.3",
	},
	"elimination_bundle": {"今年消除风险户数": "表4.2", "今年消除风险人数": "表4.2"},
}

func monitoringSourceSheet(anchor, key string) string {
	if sheet := monitoringSheetOverrides[anchor][key]; sheet != "" {
		return sheet
	}
	return monitoringSheets[anchor]
}

// The first scoped plan intentionally accepts only known source sheets and
// compatible columns. A missing binding never falls through to unscoped SUM.
func planMonitoringTotal(anchor, section string, f template.AnchorField, tables []Table) FieldPlan {
	p := FieldPlan{Anchor: anchor, Section: section, Key: f.Key, Unit: f.Unit, Method: MethodMissing}
	if detail, ok := monitoringDetailPlan(p, tables); ok {
		return detail
	}
	if anchor == "high_uneliminated_villages" {
		return planMonitoringVillageCount(p, tables)
	}
	column := monitoringAliases[anchor][f.Key]
	preferSource := column != "" || strings.HasPrefix(anchor, "risks_") ||
		anchor == "measures_total_all" || anchor == "unelim_assistance" || anchor == "new_assistance"
	if f.Derived && !preferSource {
		p.Method, p.Expr = MethodDerived, f.Expr
		return p
	}
	if column == "" {
		column = f.Key
	}
	sheet := monitoringSourceSheet(anchor, f.Key)
	return planSourceTotal(p, sheet, column, tables)
}

func planSourceTotal(p FieldPlan, sheet, column string, tables []Table) FieldPlan {
	if sheet == "" {
		p.Reason = "指标尚未建立核验规则"
		return p
	}
	for _, table := range tables {
		if table.Sheet != sheet || table.TotalRegion == "" {
			continue
		}
		where := ""
		if hasRegionColumns(table) {
			where = provinceTotal(table)
		} else {
			for _, label := range []string{"区划", "行政区划"} {
				if hasColumns(table, label) {
					region := sourceRegion(table)
					where = fmt.Sprintf("TRIM(%s) IN (%s, %s || '（合计）', %s || '(合计)')", quoteIdent(label), region, region, region)
					break
				}
			}
		}
		if where == "" {
			continue
		}
		for _, col := range table.Columns {
			matches := col.Name == column || (p.Anchor == "population_bundle" && strings.HasSuffix(col.Name, column))
			if !matches || !isNumeric(col.Kind) {
				continue
			}
			if p.Table != "" {
				p.Method, p.Table, p.Column, p.SQL = MethodMissing, "", "", ""
				p.Reason = "同一指标存在多个候选来源，需确认文件版本或统计期"
				return p
			}
			p.Method, p.Table, p.Column = MethodSQL, table.Table, col.Name
			expr := quoteIdent(col.Name)
			if p.Unit == "%" && col.Kind == "percent" {
				expr += " * 100"
			}
			p.SQL = fmt.Sprintf(
				`SELECT CASE WHEN COUNT(*) = 1 THEN MAX(%s) END AS value FROM %s WHERE %s`,
				expr, quoteIdent(table.Table), where,
			)
		}
	}
	if p.Method == MethodMissing {
		p.Reason = "未匹配到指定工作表的同口径字段，待核验"
	}
	return p
}

func planMonitoringVillageCount(p FieldPlan, tables []Table) FieldPlan {
	numerator := "未消除风险防止返贫致贫对象人数"
	switch p.Key {
	case "未消除占比大于等于2percent村数":
	case "剔除兜底未消除占比大于等于2percent村数":
		numerator = "未消除风险防止返贫致贫对象（剔除兜底保障户）人数"
	default:
		p.Reason = "村级排名尚未建立核验规则"
		return p
	}
	const code = "区划码"
	const denominator = "乡村建设系统户籍人口（人数）"
	for _, t := range tables {
		prefix := monitoringRegionCode(t.TotalRegion)
		if t.Sheet != monitoringSheets[p.Anchor] || prefix == "" {
			continue
		}
		columns := indexColumns([]Table{t})[t.Table]
		if !columns[code] || !columns[numerator] || !columns[denominator] {
			continue
		}
		if p.Table != "" {
			p.Method, p.Table, p.Column, p.SQL = MethodMissing, "", "", ""
			p.Reason = "同一指标存在多个候选来源，需确认文件版本或统计期"
			return p
		}
		p.Method, p.Table, p.Column = MethodSQL, t.Table, numerator
		// Repeated village IDs or missing measures make the source ambiguous.
		p.SQL = fmt.Sprintf(`SELECT CASE WHEN COUNT(*) > 0 AND COUNT(DISTINCT %[1]s) = COUNT(*) AND COUNT(%[2]s) = COUNT(*) AND COUNT(%[3]s) = COUNT(*) THEN COUNT(CASE WHEN %[3]s > 0 AND %[2]s * 100 >= %[3]s * 2 THEN 1 END) END AS value FROM %[4]s WHERE CAST(%[1]s AS VARCHAR) LIKE '%[5]s%%'`,
			quoteIdent(code), quoteIdent(numerator), quoteIdent(denominator), quoteIdent(t.Table), prefix)
	}
	if p.Method == MethodMissing {
		p.Reason = "未匹配到可核验的省级区划和村级字段"
	}
	return p
}

func monitoringRegionCode(region string) string {
	switch region {
	case "江西省":
		return "36"
	case "海南省":
		return "46"
	}
	return ""
}

func hasRegionColumns(t Table) bool {
	var city, county bool
	for _, c := range t.Columns {
		city = city || c.Name == "市" && c.Kind == "text"
		county = county || c.Name == "县" && c.Kind == "text"
	}
	return city && county
}
