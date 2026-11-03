package verify

import (
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/source"
)

func fptr(v float64) *float64 { return &v }

func baseDoc(spans ...doc.Span) doc.ReportDocument {
	return doc.ReportDocument{
		SchemaVersion: "1",
		Title:         "2026年第31期防止返贫监测分析报告",
		Metadata:      doc.Metadata{SourceFiles: []string{"数据材料一.xlsx"}},
		GeneratedAt:   "2026-11-02T17:30:00+08:00",
		Blocks: []doc.Block{
			{Type: doc.BlockHeading, Level: 1, Text: "总体情况"},
			{Type: doc.BlockParagraph, Spans: spans},
		},
	}
}

func sqlWithPool(v float64) *source.Ledger {
	l := source.NewLedger()
	_, err := l.AddEvidence(source.Evidence{
		Kind: source.EvidenceSQL, QueryID: "q1", SQL: "SELECT 12.35", Source: "a.xlsx", Value: &v,
	})
	if err != nil {
		panic(err)
	}
	return l
}

func TestVerifyKeepsBackedNumber(t *testing.T) {
	d := baseDoc(doc.Span{Text: "全省脱贫人口 12.35 万户。"})
	res := Verify(d, sqlWithPool(12.35))

	if res.Changed {
		t.Errorf("有出处的数字不应改动: %v", res.Problems)
	}
	if got := res.Document.Blocks[1].Spans[0].Text; got != "全省脱贫人口 12.35 万户。" {
		t.Errorf("正文被误改: %q", got)
	}
}

func TestVerifyRemovesUnbackedSpan(t *testing.T) {
	d := baseDoc(
		doc.Span{Text: "全省脱贫人口 12.35 万户。"},
		doc.Span{Text: "另外 99.99 万人。"},
	)
	res := Verify(d, sqlWithPool(12.35))

	if !res.Changed {
		t.Fatal("无出处的数字应触发删改")
	}
	spans := res.Document.Blocks[1].Spans
	if len(spans) != 1 || spans[0].Text != "全省脱贫人口 12.35 万户。" {
		t.Errorf("应只保留有出处的 span，实际: %+v", spans)
	}
	found := false
	for _, p := range res.Problems {
		if p.Code == ProblemUnbackedSpan {
			found = true
		}
	}
	if !found {
		t.Errorf("应记录 unbacked_span 问题: %+v", res.Problems)
	}
}

func TestVerifyReplacesEmptiedParagraph(t *testing.T) {
	d := baseDoc(doc.Span{Text: "另外 99.99 万人。"})
	res := Verify(d, sqlWithPool(12.35))

	b := res.Document.Blocks[1]
	if b.Type != doc.BlockCallout || b.Tone != doc.ToneMissing {
		t.Fatalf("段落被清空后应转为说明块，实际: %+v", b)
	}
	if !strings.Contains(b.Text, "无法溯源") {
		t.Errorf("说明文案应交代原因: %q", b.Text)
	}
}

func TestVerifyExemptionsPassThrough(t *testing.T) {
	d := baseDoc(doc.Span{Text: "2026 年以来，排名前第3位的县区涉及 6000-8900 元区间、3 月新增。"})
	res := Verify(d, source.NewLedger()) // 空台账：所有非豁免数字都应被删

	// 全部数字都属于豁免口径，段落应原样保留
	if res.Changed {
		t.Errorf("纯口径描述不应触发删改: %+v", res.Problems)
	}
}

func TestVerifyDemotesTableWithoutClaim(t *testing.T) {
	d := baseDoc(doc.Span{Text: "全省脱贫人口 12.35 万户。"})
	d.Blocks = append(d.Blocks, doc.Block{
		Type:    doc.BlockTable,
		Headers: []string{"市县", "户数"},
		Rows:    [][]string{{"海口市", "1234"}},
	})
	res := Verify(d, sqlWithPool(12.35))

	if len(res.Document.Blocks) != 2 {
		t.Errorf("无 claim 的表格应被移除，剩余块数 = %d", len(res.Document.Blocks))
	}
	found := false
	for _, p := range res.Problems {
		if p.Code == ProblemTableNoClaim {
			found = true
		}
	}
	if !found {
		t.Errorf("应记录 table_without_claim: %+v", res.Problems)
	}
}

func TestVerifyKeepsBackedTable(t *testing.T) {
	d := baseDoc(doc.Span{Text: "全省脱贫人口 12.35 万户。"})
	d.Blocks = append(d.Blocks, doc.Block{
		Type: doc.BlockTable, ClaimKey: "c1",
		Headers: []string{"市县", "户数"},
		Rows:    [][]string{{"海口市", "1234"}, {"三亚市", "45"}},
	})

	l := source.NewLedger()
	id, err := l.AddEvidence(source.Evidence{
		Kind: source.EvidenceSQL, QueryID: "q1", SQL: "SELECT 市县, 户数 FROM k_d1",
		Source:        "a.xlsx",
		ResultColumns: []string{"市县", "户数"},
		ResultRows: [][]interface{}{
			{"海口市", int64(1234)},
			{"三亚市", int64(45)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AddClaim(source.Claim{Key: "c1", Section: "sec_table", Text: "分市县脱贫人口",
		Evidence: []source.Evidence{{ID: id, Kind: source.EvidenceSQL}}}); err != nil {
		t.Fatal(err)
	}

	res := Verify(d, l)
	for _, p := range res.Problems {
		if p.Code == ProblemTableDemoted {
			t.Fatalf("有出处的表格不应降级: %+v", res.Problems)
		}
	}
	if len(res.Document.Blocks) != 3 {
		t.Errorf("表格应保留，块数 = %d", len(res.Document.Blocks))
	}
}

func TestVerifyDemotesTableWithBadCell(t *testing.T) {
	d := baseDoc(doc.Span{Text: "全省脱贫人口 12.35 万户。"})
	d.Blocks = append(d.Blocks, doc.Block{
		Type: doc.BlockTable, ClaimKey: "c1",
		Headers: []string{"市县", "户数"},
		Rows:    [][]string{{"海口市", "9999"}}, // 结果集里没有 9999
	})

	l := source.NewLedger()
	id, _ := l.AddEvidence(source.Evidence{
		Kind: source.EvidenceSQL, QueryID: "q1", SQL: "SELECT 市县, 户数 FROM k_d1",
		ResultColumns: []string{"市县", "户数"},
		ResultRows:    [][]interface{}{{"海口市", int64(1234)}},
	})
	if err := l.AddClaim(source.Claim{Key: "c1", Section: "s", Text: "x",
		Evidence: []source.Evidence{{ID: id, Kind: source.EvidenceSQL}}}); err != nil {
		t.Fatal(err)
	}

	res := Verify(d, l)
	found := false
	for _, p := range res.Problems {
		if p.Code == ProblemTableDemoted {
			found = true
		}
	}
	if !found {
		t.Fatal("单元格数值不在结果集内应整表降级")
	}
	if len(res.Document.Blocks) != 2 {
		t.Errorf("降级后块数 = %d, want 2", len(res.Document.Blocks))
	}
}

func TestVerifyAddsMissingDisclosure(t *testing.T) {
	d := baseDoc(doc.Span{Text: "全省脱贫人口 12.35 万户。"})
	d.Indicators = []doc.Indicator{
		{Key: "warning", Label: "三线预警情况", Status: doc.StatusMissing, Note: "材料未提供"},
	}
	res := Verify(d, sqlWithPool(12.35))

	var last doc.Block
	if len(res.Document.Blocks) < 2 {
		t.Fatal("块数异常")
	}
	last = res.Document.Blocks[len(res.Document.Blocks)-1]
	if last.Type != doc.BlockCallout || last.Tone != doc.ToneMissing {
		t.Fatalf("应在文末补披露说明块，实际: %+v", last)
	}
	if !strings.Contains(last.Text, "三线预警情况") {
		t.Errorf("披露应点名缺失指标: %q", last.Text)
	}
	found := false
	for _, p := range res.Problems {
		if p.Code == ProblemMissingDisclosed {
			found = true
		}
	}
	if !found {
		t.Errorf("应记录 missing_disclosure 问题: %+v", res.Problems)
	}
}

func TestVerifySkipsExistingDisclosure(t *testing.T) {
	d := baseDoc(doc.Span{Text: "全省脱贫人口 12.35 万户。"})
	d.Blocks = append(d.Blocks, doc.Block{
		Type: doc.BlockCallout, Tone: doc.ToneMissing,
		Text: "本次材料未提供「三线预警情况」，相关内容不作推断。",
	})
	d.Indicators = []doc.Indicator{
		{Key: "warning", Label: "三线预警情况", Status: doc.StatusMissing, Note: "材料未提供"},
	}
	res := Verify(d, sqlWithPool(12.35))

	for _, p := range res.Problems {
		if p.Code == ProblemMissingDisclosed {
			t.Errorf("已有披露不应重复追加: %+v", res.Problems)
		}
	}
	if len(res.Document.Blocks) != 3 {
		t.Errorf("不应新增块，块数 = %d", len(res.Document.Blocks))
	}
}

func TestVerifyEmptyPoolStripsNumbers(t *testing.T) {
	d := baseDoc(doc.Span{Text: "全省脱贫人口 12.35 万户。"})
	res := Verify(d, source.NewLedger())

	if !res.Changed {
		t.Fatal("空台账下任何数值都无出处，应删改")
	}
	if got := res.Document.Blocks[1].Type; got != doc.BlockCallout {
		t.Errorf("段落应转为说明块，实际 %q", got)
	}
}
