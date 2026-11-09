package pdf

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/render"
)

// testFonts 返回本机可用字体；找不到时跳过——渲染测试依赖真实字体文件，
// 在没有中文字体的 CI 环境里应当跳过而不是失败。
func testFonts(t *testing.T) Fonts {
	t.Helper()
	f, err := ResolveFonts(Fonts{})
	if err != nil {
		t.Skipf("本机无可用中文字体: %v", err)
	}
	return f
}

func sampleDoc() doc.ReportDocument {
	return doc.ReportDocument{
		SchemaVersion: doc.SchemaVersion,
		Title:         "防止返贫致贫监测对象情况分析报告",
		Metadata: doc.Metadata{
			Period:      "（2026 年第 31 期）",
			Publisher:   "县乡村振兴局",
			SourceFiles: []string{"材料一.xlsx"},
		},
		Blocks: []doc.Block{
			{Type: doc.BlockHeading, Level: 1, Text: "总体情况"},
			{
				Type: doc.BlockParagraph,
				Lead: "截至 2026 年 8 月 26 日，",
				Spans: []doc.Span{
					{Text: "全县脱贫户和监测对象共 12.35 万户、31.42 万人，其中脱贫户 9.87 万户。"},
				},
			},
			{
				Type:    doc.BlockTable,
				Headers: []string{"市县", "脱贫户（户）", "脱贫人口（人）", "监测对象（户）"},
				Rows: [][]string{
					{"城关镇", "12,350", "31,420", "2,480"},
					{"龙泉乡", "8,905", "22,708", "1,733"},
				},
			},
			{Type: doc.BlockHeading, Level: 2, Text: "风险消除情况"},
			{Type: doc.BlockParagraph, Spans: []doc.Span{{Text: "本期已消除风险对象 92 户、261 人。"}}},
			{
				Type: doc.BlockCallout,
				Tone: doc.ToneMissing,
				Lead: "本期材料未提供雨露计划相关数据，按规范跳过，不以其他口径替代。",
			},
		},
	}
}

func renderWith(t *testing.T, d doc.ReportDocument) ([]byte, int) {
	t.Helper()
	p, err := newPainter(render.DefaultStyle, testFonts(t))
	if err != nil {
		t.Fatalf("初始化渲染器失败: %v", err)
	}
	data, err := p.draw(d)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	return data, p.pageNo
}

func TestRenderProducesValidPDF(t *testing.T) {
	data, pages := renderWith(t, sampleDoc())

	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Error("缺少 PDF 文件头")
	}
	if !bytes.Contains(data, []byte("%%EOF")) {
		t.Error("缺少 EOF 结尾标记")
	}
	if pages != 1 {
		t.Errorf("短文档应为 1 页，实际 %d 页", pages)
	}
	// 一页含表格与正文的 A4 报告，子集化后通常几十 KB
	if len(data) < 8000 {
		t.Errorf("PDF 体积 %d 字节，过小，疑似未绘制内容", len(data))
	}
	t.Logf("1 页 %d 字节", len(data))
}

// 空标题之外的空块不应导致崩溃或空文档。
func TestRenderEmptyBlocks(t *testing.T) {
	d := sampleDoc()
	d.Blocks = []doc.Block{{Type: doc.BlockParagraph, Spans: nil}, {Type: doc.BlockTable, Headers: nil}}
	data, _ := renderWith(t, d)
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Error("空块应仍产出合法 PDF")
	}
}

func TestRenderPaginates(t *testing.T) {
	d := sampleDoc()
	d.Blocks = nil
	// 每段约 3 行，60 段足以超过一页
	for i := 0; i < 60; i++ {
		d.Blocks = append(d.Blocks, doc.Block{
			Type:  doc.BlockParagraph,
			Spans: []doc.Span{{Text: "这里是用于验证分页的正文段落，内容重复以填满版面。"}},
		})
	}
	_, pages := renderWith(t, d)
	if pages < 2 {
		t.Errorf("长文档应产生多页，实际 %d 页", pages)
	}
	t.Logf("长文档 %d 页", pages)
}

// 大表格跨页时必须重新画表头，且不能丢行。
func TestRenderTableAcrossPages(t *testing.T) {
	d := sampleDoc()
	d.Blocks = nil
	rows := make([][]string, 0, 120)
	for i := 0; i < 120; i++ {
		rows = append(rows, []string{"城关镇", "12,350", "31,420", "2,480"})
	}
	d.Blocks = append(d.Blocks, doc.Block{
		Type:    doc.BlockTable,
		Headers: []string{"市县", "脱贫户（户）", "脱贫人口（人）", "监测对象（户）"},
		Rows:    rows,
	})
	data, pages := renderWith(t, d)
	if pages < 2 {
		t.Errorf("120 行表格应跨页，实际 %d 页", pages)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Error("跨页表格应产出合法 PDF")
	}
}

func TestMissingFontFailsLoudly(t *testing.T) {
	_, err := newPainter(render.DefaultStyle, Fonts{
		Body: "/definitely/not/here/body.ttf",
		Head: "/definitely/not/here/head.ttf",
	})
	if err == nil {
		t.Fatal("字体缺失必须报错，不能静默降级成无中文字形")
	}
	if !strings.Contains(err.Error(), "字体") {
		t.Errorf("错误信息应指明字体问题，实际: %v", err)
	}
}

func TestTTCRejected(t *testing.T) {
	_, err := newPainter(render.DefaultStyle, Fonts{Body: "/tmp/a.ttc", Head: "/tmp/b.ttc"})
	if err == nil {
		t.Fatal("TTC 应被拒绝并给出提示")
	}
}

func TestTextUnits(t *testing.T) {
	cases := map[string]float64{
		"市县":     4,
		"abc":    3,
		"脱贫户（户）": 12,
		"":       1, // 空串按 1 计，避免零权重导致除零
	}
	for s, want := range cases {
		if got := textUnits(s); got != want {
			t.Errorf("textUnits(%q) = %v, want %v", s, got, want)
		}
	}
}

// TestWriteSamplePDF 输出真实样例供人工与自动化检查。
// 设置环境变量 REPORT_PDF_SAMPLE_OUT 才执行，不影响常规测试。
func TestWriteSamplePDF(t *testing.T) {
	out := os.Getenv("REPORT_PDF_SAMPLE_OUT")
	if out == "" {
		t.Skip("未设置 REPORT_PDF_SAMPLE_OUT")
	}
	d := sampleDoc()
	// 补一个长段落与一张跨页表，覆盖分页路径
	d.Blocks = append(d.Blocks, doc.Block{
		Type: doc.BlockHeading, Level: 1, Text: "存在的主要问题",
	})
	long := "部分地区风险消除进度滞后，未消除风险占比超过 2% 的村有 7 个。从区域分布看，白河镇、龙泉乡的" +
		"未消除占比分别为 2.8% 与 2.3%，高于全县平均水平；从识别时间看，6 个月内新识别的对象占未消除总数的" +
		"41.2%，6 个月至 1 年的占 33.5%，超过 1 年的占 25.3%。建议对超过 1 年未消除的对象逐户核查帮扶措施" +
		"落实情况，并在下一期报告中单独列示整改进度。"
	d.Blocks = append(d.Blocks, doc.Block{Type: doc.BlockParagraph, Spans: []doc.Span{{Text: long}}})
	d.Blocks = append(d.Blocks, doc.Block{Type: doc.BlockHeading, Level: 2, Text: "分县区情况"})
	rows := make([][]string, 0, 40)
	for i := 0; i < 40; i++ {
		rows = append(rows, []string{"城关镇", "12,350", "31,420", "2,480"})
	}
	d.Blocks = append(d.Blocks, doc.Block{
		Type:    doc.BlockTable,
		Headers: []string{"市县", "脱贫户（户）", "脱贫人口（人）", "监测对象（户）"},
		Rows:    rows,
	})

	data, pages := renderWith(t, d)
	if err := os.WriteFile(out, data, 0o644); err != nil {
		t.Fatalf("写出样例失败: %v", err)
	}
	t.Logf("样例已写出: %s（%d 页，%d 字节）", out, pages, len(data))
}

func TestSpreadWidths(t *testing.T) {
	weights := []float64{2, 6, 6, 6}
	got := spreadWidths(weights, 415)

	var sum float64
	for _, w := range got {
		sum += w
	}
	if diff := sum - 415; diff > 0.01 || diff < -0.01 {
		t.Errorf("列宽合计 %.3f，应等于版心 415", sum)
	}
	// 权重小的列应更窄
	if got[0] >= got[1] {
		t.Errorf("权重 2 的列不应宽于权重 6 的列: %v", got)
	}
}

// 列数很多时，下限之和不能超过版心宽度，否则表格会溢出页边距。
func TestSpreadWidthsManyColumns(t *testing.T) {
	weights := make([]float64, 12)
	for i := range weights {
		weights[i] = 3
	}
	got := spreadWidths(weights, 415)
	var sum float64
	for _, w := range got {
		sum += w
	}
	if sum > 415.01 {
		t.Errorf("12 列合计 %.2f 超出版心", sum)
	}
}
