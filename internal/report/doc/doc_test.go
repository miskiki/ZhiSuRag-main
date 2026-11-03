package doc

import (
	"strings"
	"testing"
)

func validDoc() ReportDocument {
	return ReportDocument{
		SchemaVersion: "1",
		Title:         "2026年第31期防止返贫监测分析报告",
		Metadata:      Metadata{SourceFiles: []string{"数据材料一.xlsx"}},
		GeneratedAt:   "2026-11-02T17:30:00+08:00",
		Blocks: []Block{
			{Type: BlockHeading, Level: 1, Text: "总体情况"},
			{Type: BlockParagraph, Spans: []Span{{Text: "全省脱贫人口 12.35 万户。"}}},
		},
		Indicators: []Indicator{
			{Key: "population_scale", Label: "脱贫人口户数与人数", Status: StatusValued, Value: ptr(12.35)},
		},
	}
}

func ptr(v float64) *float64 { return &v }

func TestValidateHappyPath(t *testing.T) {
	if err := validDoc().Validate(); err != nil {
		t.Fatalf("合法文档不应报错: %v", err)
	}
}

func TestValidateRequiresBlocks(t *testing.T) {
	d := validDoc()
	d.Blocks = nil
	if err := d.Validate(); err == nil {
		t.Fatal("V1：无 blocks 应被拒绝")
	}
}

func TestValidateRequiresContentBlock(t *testing.T) {
	d := validDoc()
	d.Blocks = []Block{{Type: BlockHeading, Level: 1, Text: "只有标题"}}
	if err := d.Validate(); err == nil {
		t.Fatal("V1：只有标题没有正文/表格应被拒绝")
	}
}

func TestValidateHeadingRules(t *testing.T) {
	d := validDoc()
	d.Blocks[0].Level = 2
	if err := d.Validate(); err == nil {
		t.Fatal("V2：首个标题必须是一级")
	}

	d2 := validDoc()
	d2.Blocks[0].Level = 5
	if err := d2.Validate(); err == nil {
		t.Fatal("V2：level 超出 1-3 应被拒绝")
	}
}

func TestValidateSpanNotBlank(t *testing.T) {
	d := validDoc()
	d.Blocks[1].Spans = []Span{{Text: "  "}}
	if err := d.Validate(); err == nil {
		t.Fatal("V3：空白 span 应被拒绝")
	}
}

func TestValidateTableRowWidth(t *testing.T) {
	d := validDoc()
	d.Blocks = append(d.Blocks, Block{
		Type: BlockTable, Headers: []string{"市县", "户数"},
		Rows: [][]string{{"海口市", "123"}, {"三亚市"}},
	})
	if err := d.Validate(); err == nil {
		t.Fatal("V4：表格行宽与表头不符应被拒绝")
	}
}

func TestValidateTotalLength(t *testing.T) {
	d := validDoc()
	d.Blocks[1].Spans = []Span{{Text: strings.Repeat("长", 100001)}}
	if err := d.Validate(); err == nil {
		t.Fatal("V5：超长正文应被拒绝")
	}
}

func TestValidateMetricRefMustExist(t *testing.T) {
	d := validDoc()
	d.Blocks[1].Spans = []Span{{Text: "12.35 万户", MetricRef: "nope"}}
	if err := d.Validate(); err == nil {
		t.Fatal("V6：metric_ref 指向不存在的指标应被拒绝")
	}
}

func TestValidateValuedIndicatorNeedsValue(t *testing.T) {
	d := validDoc()
	d.Indicators[0].Value = nil
	if err := d.Validate(); err == nil {
		t.Fatal("V7：valued 指标必须有值")
	}
}

func TestValidateNoManualOrdinal(t *testing.T) {
	d := validDoc()
	d.Blocks[0].Text = "一、总体情况"
	if err := d.Validate(); err == nil {
		t.Fatal("V8：标题含手写序号应被拒绝")
	}

	d2 := validDoc()
	d2.Title = "一、分析报告"
	if err := d2.Validate(); err == nil {
		t.Fatal("V8：报告标题含手写序号应被拒绝")
	}
}

func TestValidateIndicatorStatus(t *testing.T) {
	d := validDoc()
	d.Indicators[0].Status = StatusMissing
	if err := d.Validate(); err == nil {
		t.Fatal("status=missing 时必须带说明")
	}
	d.Indicators[0].Note = "材料未提供"
	if err := d.Validate(); err != nil {
		t.Fatalf("missing + note 应合法: %v", err)
	}
}
