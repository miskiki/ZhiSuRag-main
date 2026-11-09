package plan

import (
	"fmt"
	"slices"
	"strings"
)

type monitoringDetail struct {
	sheet string
	rows  bool
	sql   func(Table) string
}

func monitoringDetailPlan(p FieldPlan, tables []Table) (FieldPlan, bool) {
	spec, ok := monitoringDetails[p.Anchor+"."+p.Key]
	if !ok {
		return p, false
	}
	for _, table := range tables {
		if table.Sheet != spec.sheet {
			continue
		}
		query := spec.sql(table)
		if query == "" {
			continue
		}
		if p.Table != "" {
			p.Method, p.Table, p.SQL = MethodMissing, "", ""
			p.Reason = "同一指标存在多个候选来源，需确认文件版本或统计期"
			return p, true
		}
		p.Method, p.Table, p.SQL, p.TableResult = MethodSQL, table.Table, query, spec.rows
	}
	if p.Method == MethodMissing {
		p.Reason = "指定工作表、地区层级或字段无法确认，待核验"
	}
	return p, true
}

var monitoringDetails = map[string]monitoringDetail{
	"identification_bundle.各月新识别明细":           {"表3", true, monthRows("今年防止返贫致贫对象新识别", "新识别新识别", "新识别人占比")},
	"identification_bundle.无新识别且无自然增减县区数":     {"表3.2", false, unchangedCount},
	"identification_bundle.累计再标注前3县区":         {"表3.1", true, relabelRank},
	"elimination_bundle.今年各月消除风险明细":           {"表4.2", true, monthRows("今年防止返贫致贫对象已消除风险", "消除风险", "消除风险人占比")},
	"elimination_bundle.消除率65以下县区数":           {"表4.1（4.3）", false, riskBand(0, 65)},
	"elimination_bundle.消除率65至70县区数":          {"表4.1（4.3）", false, riskBand(65, 70)},
	"elimination_bundle.消除率70至75县区数":          {"表4.1（4.3）", false, riskBand(70, 75)},
	"elimination_bundle.消除率75以上县区数":           {"表4.1（4.3）", false, riskBand(75, 101)},
	"elimination_bundle.消除率最低县区":              {"表4.1（4.3）", true, riskRank(false, false)},
	"elimination_bundle.消除率最高县区":              {"表4.1（4.3）", true, riskRank(false, true)},
	"elimination_bundle.消除率前3设区市":             {"表4.1（4.3）", true, riskRank(true, true)},
	"elimination_bundle.消除率后3设区市":             {"表4.1（4.3）", true, riskRank(true, false)},
	"high_uneliminated_villages.未消除占比最高村":     {"表4.5", true, villageRank("未消除风险防止返贫致贫对象人数")},
	"high_uneliminated_villages.剔除兜底未消除占比最高村": {"表4.5", true, villageRank("未消除风险防止返贫致贫对象（剔除兜底保障户）人数")},
}

func sourceRegion(t Table) string {
	return "'" + strings.ReplaceAll(t.TotalRegion, "'", "''") + "'"
}

func provinceTotal(t Table) string {
	r := sourceRegion(t)
	return fmt.Sprintf(`TRIM("市") = %[1]s AND TRIM("县") IN (%[1]s || '（合计）', %[1]s || '(合计)')`, r)
}

func hasColumns(t Table, names ...string) bool {
	for _, name := range names {
		if !slices.ContainsFunc(t.Columns, func(c Column) bool { return c.Name == name }) {
			return false
		}
	}
	return true
}

func districtRows(t Table, city bool) string {
	if !hasRegionColumns(t) || len(t.TotalRegions) != 1 || t.TotalRegions[0] != t.TotalRegion {
		return ""
	}
	expr := `TRIM("市") <> ` + sourceRegion(t) + ` AND TRIM("市") <> '' AND TRIM("县") <> '' AND "县" NOT LIKE '%小计%' AND "县" NOT LIKE '%总计%'`
	if city {
		return expr + ` AND TRIM("县") IN (TRIM("市") || '（合计）', TRIM("市") || '(合计)')`
	}
	return expr + ` AND "县" NOT LIKE '%合计%'`
}

func monthRows(prefix, countSuffix, rateSuffix string) func(Table) string {
	return func(t Table) string {
		if !hasRegionColumns(t) {
			return ""
		}
		var queries []string
		for month := 1; month <= 12; month++ {
			base := fmt.Sprintf("%s%d月", prefix, month)
			hh, pp, rate := base+countSuffix+"户数", base+countSuffix+"人数", base+rateSuffix
			if !hasColumns(t, hh, pp, rate) {
				continue
			}
			rateExpr := quoteIdent(rate)
			for _, col := range t.Columns {
				if col.Name == rate && col.Kind == "percent" {
					rateExpr += " * 100"
					break
				}
			}
			queries = append(queries, fmt.Sprintf(`SELECT %d AS "月份", MAX(%s) AS "户数", MAX(%s) AS "人数", MAX(%s) AS "人占比（%%）" FROM %s WHERE %s HAVING COUNT(*) = 1`,
				month, quoteIdent(hh), quoteIdent(pp), rateExpr, quoteIdent(t.Table), provinceTotal(t)))
		}
		if len(queries) == 0 {
			return ""
		}
		return strings.Join(queries, " UNION ALL ") + ` ORDER BY "月份"`
	}
}

func unchangedCount(t Table) string {
	where := districtRows(t, false)
	cols := []string{"防止返贫致贫对象新识别户数", "防止返贫致贫对象新识别人数", "防止返贫致贫对象自然增加变化户数", "防止返贫致贫对象自然增加变化人数", "防止返贫致贫对象自然减少变化户数", "防止返贫致贫对象自然减少变化人数"}
	if where == "" || !hasColumns(t, cols...) {
		return ""
	}
	for i := range cols {
		cols[i] = quoteIdent(cols[i]) + " = 0"
	}
	return countDistricts(t, where, strings.Join(cols, " AND "))
}

func countDistricts(t Table, where, condition string) string {
	return fmt.Sprintf(`SELECT CASE WHEN COUNT(*) > 0 AND COUNT(*) = COUNT(DISTINCT ("市","县")) AND COUNT(CASE WHEN (%s) IS NULL THEN 1 END) = 0 THEN COUNT(CASE WHEN %s THEN 1 END) END AS value FROM %s WHERE %s`,
		condition, condition, quoteIdent(t.Table), where)
}

const (
	riskNumerator   = `"防止返贫致贫对象已消除人数"`
	riskDenominator = `"防止返贫致贫对象人数"`
	riskRate        = riskNumerator + " * 100.0 / " + riskDenominator
)

func riskBand(low, high int) func(Table) string {
	return func(t Table) string {
		where := districtRows(t, false)
		if where == "" || !hasColumns(t, strings.Trim(riskNumerator, `"`), strings.Trim(riskDenominator, `"`)) {
			return ""
		}
		return countDistricts(t, where+" AND "+riskDenominator+" > 0", fmt.Sprintf("%s * 100 >= %s * %d AND %s * 100 < %s * %d", riskNumerator, riskDenominator, low, riskNumerator, riskDenominator, high))
	}
}

func riskRank(city, descending bool) func(Table) string {
	return func(t Table) string {
		where := districtRows(t, city)
		if where == "" || !hasColumns(t, strings.Trim(riskNumerator, `"`), strings.Trim(riskDenominator, `"`)) {
			return ""
		}
		order, limit := "ASC", 1
		if descending {
			order = "DESC"
		}
		if city {
			limit = 3
		}
		return fmt.Sprintf(`SELECT "市", "县", ROUND(%s, 2) AS "风险消除率（%%）" FROM %s WHERE %s AND %s > 0 AND %s IS NOT NULL ORDER BY %s %s, "市", "县" LIMIT %d`,
			riskRate, quoteIdent(t.Table), where, riskDenominator, riskNumerator, riskRate, order, limit)
	}
}

func relabelRank(t Table) string {
	where := districtRows(t, false)
	const count = "风险再标注防止返贫致贫对象户数"
	if where == "" || !hasColumns(t, count) {
		return ""
	}
	return fmt.Sprintf(`SELECT "市", "县", %[1]s AS "累计再标注户数" FROM %[2]s WHERE %[3]s AND %[1]s IS NOT NULL ORDER BY %[1]s DESC, "市", "县" LIMIT 3`,
		quoteIdent(count), quoteIdent(t.Table), where)
}

func villageRank(numerator string) func(Table) string {
	return func(t Table) string {
		prefix := monitoringRegionCode(t.TotalRegion)
		const denominator = "乡村建设系统户籍人口（人数）"
		if prefix == "" || !hasColumns(t, "区划码", "市", "县", "乡", "村", numerator, denominator) {
			return ""
		}
		return fmt.Sprintf(`SELECT "市", "县", "乡", "村", ROUND(%[1]s * 100.0 / %[2]s, 2) AS "占户籍人口比例（%%）" FROM %[3]s WHERE CAST("区划码" AS VARCHAR) LIKE '%[4]s%%' AND %[2]s > 0 AND %[1]s IS NOT NULL ORDER BY %[1]s * 100.0 / %[2]s DESC, "区划码" LIMIT 1`,
			quoteIdent(numerator), quoteIdent(denominator), quoteIdent(t.Table), prefix)
	}
}
