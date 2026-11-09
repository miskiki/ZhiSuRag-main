package verify

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/source"
)

// ProblemCode 标识一次核验改动的类别。报表侧用它在界面上说明"哪里改了、为什么改"。
type ProblemCode string

const (
	// ProblemUnbackedSpan 表示正文中删掉了无出处的数值片段。
	ProblemUnbackedSpan ProblemCode = "unbacked_span_removed"
	// ProblemParagraphEmptied 表示整段数值都被删掉后，段落转成了说明块。
	ProblemParagraphEmptied ProblemCode = "paragraph_replaced_by_callout"
	// ProblemTableNoClaim 表示表格没有声明证据来源，无法核验，整表移除。
	ProblemTableNoClaim ProblemCode = "table_without_claim"
	// ProblemTableDemoted 表示表格里有单元格数值对不上结果集，整表降级。
	ProblemTableDemoted ProblemCode = "table_demoted"
	// ProblemMissingDisclosed 表示补写了一条"材料未提供"的说明。
	ProblemMissingDisclosed ProblemCode = "missing_disclosure_added"
)

// Problem 是一条核验改动记录。
type Problem struct {
	Code       ProblemCode
	BlockIndex int // 改动发生在原文档中的块序号
	Detail     string
}

// Result 是核验后的产出：修正后的文档 + 改动清单。
type Result struct {
	Document doc.ReportDocument
	Problems []Problem
	Changed  bool
}

// Verify 对报告做数字对账与披露补全，返回修正后的文档。
//
// 对应契约 4.1 / 4.2 / 4.4 三条不变量：
//   - 4.1 正文数字必须有出处，找不到就删所在 span，段落空了转说明块；
//   - 4.2 表格单元格必须来自其 claim 的结果集，对不上整表降级；
//   - 4.4 未取到的指标必须有"材料未提供"说明，没有就自动补一条。
//
// 核验只删不改。改写意味着模型在无证据的情况下重新组织语言，
// 那正是我们防的编造路径。
func Verify(d doc.ReportDocument, ledger *source.Ledger) Result {
	if ledger == nil {
		ledger = source.NewLedger()
	}
	pool := ledger.ValuePool()
	claimValues := claimValueSets(ledger)

	problems := make([]Problem, 0)
	changed := false
	out := make([]doc.Block, 0, len(d.Blocks))

	for i, b := range d.Blocks {
		switch b.Type {
		case doc.BlockParagraph:
			kept, removed := verifySpans(b.Spans, pool, claimValues, ledger)
			if removed > 0 {
				changed = true
				problems = append(problems, Problem{
					Code: ProblemUnbackedSpan, BlockIndex: i,
					Detail: fmt.Sprintf("移除 %d 个无出处片段", removed),
				})
			}
			if len(kept) == 0 {
				out = append(out, doc.Block{
					Type: doc.BlockCallout, Tone: doc.ToneMissing,
					Text: "本段包含无法溯源的数值，已按规范移除，待补充数据后重新生成。",
				})
				problems = append(problems, Problem{
					Code: ProblemParagraphEmptied, BlockIndex: i,
					Detail: "整段数值均无出处",
				})
				continue
			}
			b.Spans = kept
			out = append(out, b)

		case doc.BlockTable:
			if len(b.RowEvidence) > 0 {
				if row, ok := unbackedMetricRow(b, ledger); ok {
					changed = true
					problems = append(problems, Problem{
						Code: ProblemTableDemoted, BlockIndex: i,
						Detail: fmt.Sprintf("指标表第 %d 行与标量证据不一致", row+1),
					})
					continue
				}
				out = append(out, b)
				continue
			}
			if strings.TrimSpace(b.ClaimKey) == "" {
				changed = true
				problems = append(problems, Problem{
					Code: ProblemTableNoClaim, BlockIndex: i,
					Detail: fmt.Sprintf("表格 %q 未声明证据来源", b.Caption),
				})
				continue
			}
			values := claimValues[b.ClaimKey]
			if badCell, ok := tableCellUnbacked(b, values); ok {
				changed = true
				problems = append(problems, Problem{
					Code: ProblemTableDemoted, BlockIndex: i,
					Detail: fmt.Sprintf("单元格 %q 的数值不在来源 %s 的结果集内", badCell, b.ClaimKey),
				})
				continue
			}
			out = append(out, b)

		default:
			out = append(out, b)
		}
	}

	// 4.4 缺失必须显式：未取到的指标若全文没有说明，文末补一条。
	for _, ind := range d.Indicators {
		if ind.Status == doc.StatusValued {
			continue
		}
		if discloses(out, ind.Label) {
			continue
		}
		out = append(out, doc.Block{
			Type: doc.BlockCallout, Tone: doc.ToneMissing,
			Text: fmt.Sprintf("本次材料未提供「%s」，相关内容按规范不作推断。", ind.Label),
		})
		changed = true
		problems = append(problems, Problem{
			Code:   ProblemMissingDisclosed,
			Detail: fmt.Sprintf("指标 %s 未取到值且原文无说明，已自动补披露", ind.Label),
		})
	}

	d.Blocks = out
	return Result{Document: d, Problems: problems, Changed: changed}
}

func unbackedMetricRow(b doc.Block, ledger *source.Ledger) (int, bool) {
	if len(b.RowEvidence) != len(b.Rows) {
		return 0, true
	}
	for i, row := range b.Rows {
		e, ok := ledger.Evidence(b.RowEvidence[i])
		if !ok || e.Value == nil || len(row) != 3 {
			return i, true
		}
		precision := -1
		if row[2] == "%" {
			precision = 1
		}
		if row[1] != strconv.FormatFloat(*e.Value, 'f', precision, 64) {
			return i, true
		}
	}
	return 0, false
}

// verifySpans 逐个 span 做数字对账，返回保留的 span 与删除数量。
//
// 锚定了证据的 span（EvidenceRef）只对该 claim 的数值负责；
// 未锚定的 span 用全台账值池兜底。
func verifySpans(spans []doc.Span, pool []float64, claimValues map[string][]float64, ledger *source.Ledger) (kept []doc.Span, removed int) {
	kept = make([]doc.Span, 0, len(spans))
	for _, sp := range spans {
		values := pool
		if ref := strings.TrimSpace(sp.EvidenceRef); ref != "" {
			if c, ok := ledger.Claim(ref); ok {
				values = claimValues[ref]
				if c.SourceKind == source.SourceChunk {
					// 纯文档断言没有数值证据，数字自然无从对账，
					// 与空池同样处理：有数字即删。
					values = nil
				}
			}
		}
		if spanUnbacked(sp.Text, values) {
			removed++
			continue
		}
		kept = append(kept, sp)
	}
	return kept, removed
}

// spanUnbacked 判断 span 里的数字是否存在台账对不上的。
func spanUnbacked(text string, values []float64) bool {
	for _, n := range ExtractNumbers(text) {
		if !MatchesAny(n, values) {
			return true
		}
	}
	return false
}

// tableCellUnbacked 检查表格单元格，返回第一个对不上号的单元格。
func tableCellUnbacked(b doc.Block, values []float64) (string, bool) {
	for _, row := range b.Rows {
		for _, cell := range row {
			for _, n := range ExtractNumbers(cell) {
				if !MatchesAny(n, values) {
					return cell, true
				}
			}
		}
	}
	return "", false
}

// claimValueSets 汇总每个断言可用的数值集合。
func claimValueSets(ledger *source.Ledger) map[string][]float64 {
	out := make(map[string][]float64)
	for _, c := range ledger.Claims() {
		values := make([]float64, 0, len(c.Evidence))
		for _, e := range c.Evidence {
			full, ok := ledger.Evidence(e.ID)
			if !ok {
				continue
			}
			if full.Value != nil {
				values = append(values, *full.Value)
			}
			for _, row := range full.ResultRows {
				for _, cell := range row {
					if f, ok := numeric(cell); ok {
						values = append(values, f)
					}
				}
			}
		}
		out[c.Key] = values
	}
	return out
}

// discloses 检查全文是否已有提及该指标的缺失说明。
func discloses(blocks []doc.Block, label string) bool {
	for _, b := range blocks {
		if b.Type == doc.BlockCallout && b.Tone == doc.ToneMissing && strings.Contains(b.Text, label) {
			return true
		}
	}
	return false
}

// numeric 把结果集单元格转成数值。
func numeric(v interface{}) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, true
	default:
		return 0, false
	}
}
