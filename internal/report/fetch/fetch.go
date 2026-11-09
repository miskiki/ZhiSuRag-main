// Package fetch 执行取数计划，把 SQL 变成带证据的数值。
//
// 一条原则：单个字段失败不中断整体。报告是「能写多少写多少」，
// 某个指标取不到应当成为一处缺失披露，而不是让整份报告生成失败。
// 但失败必须被记录——静默吞掉会让报告看起来完整，实际缺了数据。
package fetch

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/plan"
	"github.com/Tencent/WeKnora/internal/report/source"
	"github.com/Tencent/WeKnora/internal/report/source/tabular"
)

// Executor 按取数计划执行 SQL。
type Executor struct {
	collector *tabular.Collector
	ref       tabular.Ref
	refs      map[string]tabular.Ref
}

// New 构造取数执行器。ref 指定数据来自哪份知识库文件的库文件。
func New(collector *tabular.Collector, ref tabular.Ref) *Executor {
	return &Executor{collector: collector, ref: ref}
}

func NewForSources(collector *tabular.Collector, refs map[string]tabular.Ref) *Executor {
	return &Executor{collector: collector, refs: refs}
}

// Failure 是一个取数失败的字段。
type Failure struct {
	Field  string
	SQL    string
	Reason string
}

// Result 是一次取数的结果。
type Result struct {
	// Values 以「锚点.字段」为键。必须带锚点前缀——「总户数」在
	// 脱贫户、监测对象、去重后等 5 个锚点里指不同人群，只用字段名
	// 会互相覆盖，算出来的占比就全部失真。
	Values      map[string]float64
	EvidenceIDs map[string]string
	Tables      map[string]ReportTable
	// Ledger 收集全部证据，供后续核验使用。
	Ledger *source.Ledger
	// Failures 记录执行失败的字段。
	Failures []Failure
	// Skipped 是计划中不需执行 SQL 的字段（材料未提供）。
	Skipped []plan.FieldPlan
}

type ReportTable struct {
	Headers []string
	Rows    [][]string
}

// key 返回字段在结果中的存储键。
func key(anchor, field string) string { return anchor + "." + field }

// Get 取指定锚点下的字段值。
func (r Result) Get(anchor, field string) (float64, bool) {
	v, ok := r.Values[key(anchor, field)]
	return v, ok
}

// Run 执行计划中的全部 SQL 字段。
//
// 返回的 error 只表示「整体无法进行」（如 ctx 取消）。单个字段的问题
// 都记在 Failures 里，不影响其余字段。
func (e *Executor) Run(ctx context.Context, p plan.Plan) (Result, error) {
	res := Result{
		Values:      make(map[string]float64),
		EvidenceIDs: make(map[string]string),
		Tables:      make(map[string]ReportTable),
		Ledger:      source.NewLedger(),
	}

	var derived []plan.FieldPlan

	for i, f := range p.Fields {
		if err := ctx.Err(); err != nil {
			return res, fmt.Errorf("fetch: 取数被中断: %w", err)
		}
		switch f.Method {
		case plan.MethodSQL:
			e.runOne(ctx, i, f, &res)
		case plan.MethodDerived:
			// 派生字段依赖 SQL 取回的基础数值，必须等全部查询结束后再算
			derived = append(derived, f)
		default:
			res.Skipped = append(res.Skipped, f)
		}
	}
	e.runDerived(derived, &res)
	return res, nil
}

// runDerived 按计算式求出派生字段。
//
// 分多轮而非一遍过：派生字段可能引用另一个派生字段，一轮之内的处理顺序
// 不保证依赖先行。某一轮完全没有进展时，说明剩余字段互相依赖成环或
// 依赖的基础字段缺失，此时逐条给出失败原因。
//
// 计算式里的 {字段} 默认解析为本锚点内的字段；需要跨锚点引用时写成
// {锚点名.字段名}，例如 {overview_bundle.监测对象总人数}。
func (e *Executor) runDerived(fields []plan.FieldPlan, res *Result) {
	pending := fields
	for len(pending) > 0 {
		var next []plan.FieldPlan
		for _, f := range pending {
			if f.Expr == "" {
				res.Failures = append(res.Failures, Failure{
					Field: f.Key, Reason: "派生字段缺少计算式",
				})
				continue
			}
			resolve := resolverFor(f.Anchor, res)
			v, err := evalExpr(f.Expr, resolve)
			if err != nil {
				next = append(next, f)
				continue
			}
			// 派生值也要进台账，否则核验会把它当作无出处的数字删掉
			id, err := res.Ledger.AddDerived(f.Anchor+"."+f.Key, f.Expr, v)
			if err != nil {
				res.Failures = append(res.Failures, Failure{
					Field: f.Key, Reason: "派生值写入台账失败: " + err.Error(),
				})
				continue
			}
			res.Values[key(f.Anchor, f.Key)] = v
			res.EvidenceIDs[key(f.Anchor, f.Key)] = id
		}

		if len(next) == len(pending) {
			for _, f := range next {
				_, err := evalExpr(f.Expr, resolverFor(f.Anchor, res))
				reason := "计算式无法求值"
				if err != nil {
					reason = err.Error()
				}
				res.Failures = append(res.Failures, Failure{Field: f.Key, Reason: reason})
			}
			return
		}
		pending = next
	}
}

// resolverFor 构造字段解析函数：裸字段名限定在本锚点内，
// 带点的全名视为跨锚点引用。
func resolverFor(anchor string, res *Result) func(string) (float64, bool) {
	return func(name string) (float64, bool) {
		if strings.Contains(name, ".") {
			v, ok := res.Values[name]
			return v, ok
		}
		v, ok := res.Values[key(anchor, name)]
		return v, ok
	}
}

func (e *Executor) runOne(ctx context.Context, idx int, f plan.FieldPlan, res *Result) {
	if f.SQL == "" {
		res.Failures = append(res.Failures, Failure{
			Field: f.Key, Reason: "取数方案缺少 SQL",
		})
		return
	}

	// 查询编号带序号：同一指标名可能出现在多个锚点里，编号必须唯一，
	// 否则核验回溯时会指向错误的查询。
	queryID := fmt.Sprintf("q%d_%s", idx+1, f.Key)

	ref := e.ref
	if e.refs != nil {
		var ok bool
		ref, ok = e.refs[f.Table]
		if !ok {
			res.Failures = append(res.Failures, Failure{Field: f.Key, SQL: f.SQL, Reason: "查询缺少来源文件绑定"})
			return
		}
	}
	qres, ev, err := e.collector.Collect(ctx, ref, queryID, f.SQL, tabular.QueryOptions{})
	if err != nil {
		res.Failures = append(res.Failures, Failure{Field: f.Key, SQL: f.SQL, Reason: err.Error()})
		return
	}
	if f.TableResult {
		recordTable(f, qres, ev, res)
		return
	}

	value, ok := scalarOf(qres, ev)
	if !ok {
		res.Failures = append(res.Failures, Failure{
			Field: f.Key, SQL: f.SQL,
			Reason: "结果不是单值，聚合需写进 SQL",
		})
		return
	}

	// 同名指标在不同锚点取到不同值，说明列匹配前后不一致，
	// 这类矛盾必须暴露，不能后写覆盖先写。
	if prev, dup := res.Values[key(f.Anchor, f.Key)]; dup && !almostEqual(prev, value) {
		res.Failures = append(res.Failures, Failure{
			Field: f.Key, SQL: f.SQL,
			Reason: fmt.Sprintf("同名指标取到不同值（%.4f vs %.4f），取数口径不一致", prev, value),
		})
		return
	}

	id, err := res.Ledger.AddEvidence(ev)
	if err != nil {
		res.Failures = append(res.Failures, Failure{Field: f.Key, SQL: f.SQL, Reason: err.Error()})
		return
	}
	res.Values[key(f.Anchor, f.Key)] = value
	res.EvidenceIDs[key(f.Anchor, f.Key)] = id
}

func recordTable(f plan.FieldPlan, qres tabular.QueryResult, ev source.Evidence, res *Result) {
	if qres.Truncated || len(qres.Rows) == 0 {
		res.Failures = append(res.Failures, Failure{Field: f.Key, SQL: f.SQL, Reason: "明细为空或未完整返回"})
		return
	}
	table := ReportTable{Headers: qres.Columns}
	for _, row := range qres.Rows {
		cells := make([]string, 0, len(row))
		for _, cell := range row {
			if cell == nil {
				res.Failures = append(res.Failures, Failure{Field: f.Key, SQL: f.SQL, Reason: "明细存在空值，待核验"})
				return
			}
			if number, ok := tabular.ToFloat(cell); ok {
				cells = append(cells, strconv.FormatFloat(number, 'f', -1, 64))
			} else {
				cells = append(cells, fmt.Sprint(cell))
			}
		}
		table.Rows = append(table.Rows, cells)
	}
	id, err := res.Ledger.AddEvidence(ev)
	k := key(f.Anchor, f.Key)
	if err == nil {
		err = res.Ledger.AddClaim(source.Claim{Key: k, Section: f.Section, Text: f.Key, Evidence: []source.Evidence{{ID: id, Kind: source.EvidenceSQL}}})
	}
	if err != nil {
		res.Failures = append(res.Failures, Failure{Field: f.Key, SQL: f.SQL, Reason: err.Error()})
		return
	}
	res.Tables[k] = table
}

// scalarOf 从查询结果中取单一数值。
func scalarOf(res tabular.QueryResult, ev source.Evidence) (float64, bool) {
	if ev.Value != nil {
		return *ev.Value, true
	}
	if len(res.Rows) == 1 && len(res.Columns) == 1 {
		if v, ok := tabular.ToFloat(res.Rows[0][0]); ok {
			return v, true
		}
	}
	return 0, false
}

func almostEqual(a, b float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	scale := 1.0
	if m := abs(a); m > scale {
		scale = m
	}
	return d/scale < 1e-9
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
