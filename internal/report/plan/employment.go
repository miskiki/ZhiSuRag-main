package plan

import (
	"fmt"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/template"
)

// The weekly workbook measures the monitoring population's benefit coverage.
// Its rates cannot substitute for labor-outflow rates or other populations.
func planEmploymentTotal(anchor, section string, f template.AnchorField, tables []Table) FieldPlan {
	p := FieldPlan{Anchor: anchor, Section: section, Key: f.Key, Unit: f.Unit, Method: MethodMissing}
	sheet, col := "表6.1", f.Key
	switch anchor {
	case "labor_employment_bundle":
		for _, group := range []struct{ prefix, sheet string }{{"未消除风险对象", "表6.2"}, {"新识别对象", "表6.3"}} {
			if column, ok := strings.CutPrefix(f.Key, group.prefix); ok {
				return planSourceTotal(p, group.sheet, column, tables)
			}
		}
		switch f.Key {
		case "实际外出务工人数":
			p.Reason = "现有监测表的就业帮扶人数不能替代外出务工人数，需核验就业专项台账"
			return p
		case "脱贫户数", "脱贫人数":
			sheet, col = "表1", map[string]string{"脱贫户数": "脱贫户户数", "脱贫人数": "脱贫户人数"}[f.Key]
		case "监测对象总户数", "监测对象总人数", "脱贫户和监测对象去重户数", "脱贫户和监测对象去重人数":
			sheet, col = "表1", monitoringAliases["overview_bundle"][f.Key]
		case "享受帮扶措施总户数":
			col = "享受帮扶措施户数"
		case "享受帮扶措施户占比":
			col = "享受帮扶措施户数户占比"
		case "设区市就业帮扶排名":
			return planEmploymentRank(p, tables, "就业帮扶户数")
		}
	case "employment_risk_bundle":
		switch f.Key {
		case "累计因务工就业不稳再标注户数", "累计因务工就业不稳再标注人数":
			col = "因务工就业不稳" + strings.TrimPrefix(f.Key, "累计因务工就业不稳再标注")
			return planSourceTotal(p, "表3.1", col, tables)
		case "今年因务工就业不稳再标注户数", "今年因务工就业不稳再标注人数":
			col = "因务工就业不稳" + strings.TrimPrefix(f.Key, "今年因务工就业不稳再标注") + "_2"
			return planSourceTotal(p, "表3.1", col, tables)
		}
		for _, group := range []struct{ prefix, sheet string }{{"总对象", "表5.1"}, {"未消除对象", "表5.2"}, {"新识别对象", "表5.3"}} {
			if rest, ok := strings.CutPrefix(f.Key, group.prefix); ok {
				sheet, col = group.sheet, rest
				break
			}
		}
	case "public_post_bundle":
		if f.Key == "设区市公益岗位排名" {
			return planEmploymentRank(p, tables, "公益岗位帮扶户数")
		}
		for _, group := range []struct{ prefix, sheet string }{{"未消除公益岗位", "表6.2"}, {"新识别公益岗位", "表6.3"}} {
			if rest, ok := strings.CutPrefix(f.Key, group.prefix); ok {
				sheet, col = group.sheet, "公益岗位帮扶"+rest
				break
			}
		}
	case "workshop_bundle", "yulu_bundle":
		sheetNeedle := "帮扶车间"
		if anchor == "yulu_bundle" {
			sheetNeedle = "雨露计划"
		}
		var ledgers []Table
		for _, t := range tables {
			if strings.Contains(t.Sheet, sheetNeedle) {
				t.Sheet = sheetNeedle
				ledgers = append(ledgers, t)
			}
		}
		if len(ledgers) == 0 {
			p.OptionalAbsence = true
			p.Reason = "本次材料未发现对应专项台账"
			return p
		}
		if f.Derived {
			p.Method, p.Expr = MethodDerived, f.Expr
			return p
		}
		return planSourceTotal(p, sheetNeedle, f.Key, ledgers)
	default:
		p.Reason = "指标尚未建立核验规则"
		return p
	}
	return planSourceTotal(p, sheet, col, tables)
}

func planEmploymentRank(p FieldPlan, tables []Table, col string) FieldPlan {
	for _, t := range tables {
		where := districtRows(t, true)
		if t.Sheet != "表6.1" || where == "" || !hasColumns(t, col) {
			continue
		}
		if p.Table != "" {
			p.Method, p.Table, p.SQL = MethodMissing, "", ""
			p.Reason = "存在多个就业帮扶数据来源，待核验"
			return p
		}
		p.Method, p.Table, p.TableResult = MethodSQL, t.Table, true
		p.SQL = fmt.Sprintf(`SELECT "市", %[1]s FROM %[2]s WHERE %[3]s AND %[1]s IS NOT NULL ORDER BY %[1]s DESC, "市"`,
			quoteIdent(col), quoteIdent(t.Table), where)
	}
	if p.Method == MethodMissing {
		p.Reason = "缺少可核验的设区市汇总行"
	}
	return p
}
