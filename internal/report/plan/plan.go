// Package plan 把模板的锚点字段翻译成可执行的取数方案。
//
// 它解决的问题：模板说「这一节要脱贫人口户数」，而材料里是一张叫
// 「脱贫户和监测对象情况」的表、列名叫「截至目前脱贫户数」。中间这层
// 对应关系此前只存在于取数实现者的脑子里。
//
// 本包只做确定性的部分——按字段语义在已知列里找匹配、生成 SQL。
// 匹配不上时给出明确原因，而不是猜一个列了事；猜错列产生的错误数字
// 比缺一个数字危险得多。
package plan

import (
	"fmt"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/template"
)

// Column 是取数可见的列。
type Column struct {
	Name string
	// Kind 为 integer / number / percent / date / text，
	// 只有数值列可以参与聚合。
	Kind string
}

// Table 是一张可取的物理表。
type Table struct {
	Table   string
	Sheet   string
	Columns []Column
	// TotalRegion opts into reading the named region's explicit source total.
	TotalRegion  string
	TotalRegions []string
}

// 取值方式。
const (
	// MethodSQL 表示可由生成的 SQL 直接取得。
	MethodSQL = "sql"
	// MethodDerived 表示派生字段，需由其他字段计算。
	MethodDerived = "derived"
	// MethodMissing 表示在本批材料中取不到。
	MethodMissing = "missing"
)

// FieldPlan 是单个锚点字段的取数方案。
type FieldPlan struct {
	Anchor  string
	Section string
	Key     string
	Unit    string
	Method  string
	SQL     string
	// Expr 是派生字段的计算式，由 fetch 包求值。
	Expr            string
	Table           string
	Column          string
	TableResult     bool
	OptionalAbsence bool
	// Reason 说明取不到的原因，会进入报告的「材料未提供」披露。
	Reason string
}

// Plan 是一份报告的完整取数计划。
type Plan struct {
	Template string
	Fields   []FieldPlan
}

// expandCategoryExpr 把分类组的计算式模板展开成具体字段。
//
// 模板形如 {户数} / {base} * 100：
//   - {base} 替换为锚点声明的分母（可以是跨锚点引用）
//   - 其余 {字段名} 加上类别前缀，因为展开后字段名变成「因病户数」
func expandCategoryExpr(expr, category string, r template.ResolvedAnchor) string {
	if expr == "" || category == "" {
		return expr
	}
	out := expr
	if r.Base != "" {
		out = strings.ReplaceAll(out, "{base}", r.Base)
	}
	for _, pc := range r.PerCategory {
		out = strings.ReplaceAll(out, "{"+pc.Key+"}", "{"+category+pc.Key+"}")
	}
	return out
}

// ByMethod 返回指定取值方式的字段。
func (p Plan) ByMethod(method string) []FieldPlan {
	var out []FieldPlan
	for _, f := range p.Fields {
		if f.Method == method {
			out = append(out, f)
		}
	}
	return out
}

// MissingReasons 汇总取不到的字段，按原因分组，用于生成缺失披露。
func (p Plan) MissingReasons() map[string][]string {
	out := map[string][]string{}
	for _, f := range p.Fields {
		if f.Method == MethodMissing {
			out[f.Reason] = append(out[f.Reason], f.Key)
		}
	}
	return out
}

// Build 按模板章节顺序生成取数计划。
//
// 只处理模板声明了锚点的章节——没有锚点的章节靠检索证据撰写，
// 不参与表格取数。
func Build(tpl *template.Template, anchors *template.AnchorSet, tables []Table) Plan {
	p := Plan{Template: tpl.ID}
	m := Matcher{}
	bind := m.plan
	if len(tables) > 0 && tables[0].TotalRegion != "" {
		switch tpl.ID {
		case "monitoring":
			bind = planMonitoringTotal
		case "employment":
			bind = planEmploymentTotal
		case "bottom_line":
			bind = planBottomLineTotal
		}
	}

	for _, s := range tpl.Sections {
		for _, anchorName := range s.Anchors {
			r, ok := anchors.Resolve(anchorName)
			if !ok {
				continue
			}
			// 分类组的每个类别各自展开成字段
			for _, f := range r.Fields {
				p.Fields = append(p.Fields, bind(anchorName, s.ID, f, tables))
			}
			for _, cat := range r.Categories {
				for _, f := range r.PerCategory {
					named := template.AnchorField{
						Key:     cat + f.Key,
						Unit:    f.Unit,
						Hint:    f.Hint,
						Derived: f.Derived,
						Expr:    expandCategoryExpr(f.Expr, cat, r),
					}
					p.Fields = append(p.Fields, bind(anchorName, s.ID, named, tables))
				}
			}
		}
	}
	return p
}

// Matcher 按字段名匹配到具体的表与列。
//
// 目前只实现确定性匹配。语义匹配（「脱贫人口户数」↔「脱贫户数」这类
// 同义改写）需要模型参与，接口预留在此结构上扩展。
type Matcher struct{}

func (m Matcher) plan(anchor, section string, f template.AnchorField, tables []Table) FieldPlan {
	fp := FieldPlan{
		Anchor:  anchor,
		Section: section,
		Key:     f.Key,
		Unit:    f.Unit,
	}

	if f.Derived {
		fp.Method = MethodDerived
		fp.Expr = f.Expr
		if f.Expr == "" {
			fp.Reason = "派生字段缺少计算式，无法求值"
		}
		return fp
	}

	best, ok := m.bestColumn(f.Key, tables)
	if !ok {
		fp.Method = MethodMissing
		fp.Reason = "材料中未找到与该指标对应的数值列"
		return fp
	}

	fp.Method = MethodSQL
	fp.Table = best.table
	fp.Column = best.column
	fp.SQL = fmt.Sprintf(`SELECT SUM(%s) AS value FROM %s`,
		quoteIdent(best.column), quoteIdent(best.table))
	return fp
}

type candidate struct {
	table  string
	column string
	exact  bool
}

// bestColumn 在全部数值列中找出与字段名可确定对应的一列。
//
// 只接受两种情形：列名与字段名完全相等，或两者存在完整的包含关系。
// 绝不接受「字符重合度高」这种模糊判断——实测它会把这些配错：
//
//	由脱贫户纳入户数       → 截至目前脱贫户数   （完全不同的人群）
//	边缘易致贫户数         → 截至目前脱贫户数   （边缘易致贫 ≠ 脱贫）
//	上年末脱贫人口户数      → 截至目前脱贫户数   （时间点不同）
//
// 中文指标名的同义改写（「脱贫人口户数」与「脱贫户数」）不是字符串规则
// 能处理的，那类字段一律标为缺失，由语义匹配环节处理。猜错列产出的
// 错误数字会被写进报告并盖上「已核验」的章，比缺一个数危险得多。
func (m Matcher) bestColumn(key string, tables []Table) (candidate, bool) {
	var found []candidate
	for _, t := range tables {
		for _, c := range t.Columns {
			if !isNumeric(c.Kind) {
				continue
			}
			switch {
			case c.Name == key:
				return candidate{table: t.Table, column: c.Name, exact: true}, true
			case strings.Contains(c.Name, key), strings.Contains(key, c.Name):
				// 限定词必须在列名里有落点：「含兜底保障已消除风险户数」
				// 包含「已消除风险户数」，但两者口径不同，不能算匹配。
				if violatesQualifier(key, c.Name) {
					continue
				}
				found = append(found, candidate{table: t.Table, column: c.Name})
			}
		}
	}

	if len(found) == 1 {
		return found[0], true
	}
	if len(found) > 1 {
		// 多个列都包含该字段名，说明字段过于笼统（如「户数」），
		// 无法确定归属，放弃。
		return candidate{}, false
	}
	return candidate{}, false
}

func isNumeric(kind string) bool {
	switch kind {
	case "integer", "number", "percent":
		return true
	default:
		return false
	}
}

// quoteIdent 给标识符加双引号并转义内部引号。
func quoteIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// qualifierWords 是必须与列名保持一致的口径限定词。
//
// 只靠提示词约束不住：实测加了两轮针对性说明后，模型仍把
// 「含兜底保障已消除风险户数」映射到「已消除风险户数」——两者口径不同，
// 前者含兜底保障户。这类错误必须由代码拦住，不能指望模型自觉。
var qualifierWords = []string{
	"含兜底", "剔除兜底", "去重",
	"今年", "当年", "上年末", "本月",
	// 年份+时点：真实材料里有「2025年底脱贫人口户数」这类列，
	// 它是变化前的基数，与「截至目前」不是一回事。漏掉「年底」
	// 会让当前值被取成上年底基数（实测差 3307 户）。
	"年底", "年初", "上年",
	"边缘易致贫", "脱贫不稳定", "突发严重困难", "整户",
}

// violatesQualifier 判断字段与列名的限定词是否对不上。
//
// 双向检查：一方有、另一方没有就算不一致。只查「字段有、列名没有」会漏掉
// 反过来的情形——「脱贫人口户数」被配到「2025年底脱贫人口户数」，
// 后者多了时间限定，取到的是上年底基数而非当前值。
//
// 宁可缺一个数：被拒的字段会进缺失披露，而配错的数会写进报告。
func violatesQualifier(field, column string) bool {
	for _, q := range qualifierWords {
		if strings.Contains(field, q) != strings.Contains(column, q) {
			return true
		}
	}
	return false
}
