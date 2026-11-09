package docx

import (
	"encoding/xml"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/doc"
)

// sampleDoc 覆盖四种块与中文、特殊字符的样例报告。
func sampleDoc() doc.ReportDocument {
	return doc.ReportDocument{
		SchemaVersion: "1",
		Title:         "2026年第31期防止返贫监测分析报告",
		Metadata:      doc.Metadata{SourceFiles: []string{"数据材料一.xlsx"}, Region: "海南省"},
		GeneratedAt:   "2026-11-02T17:30:00+08:00",
		Blocks: []doc.Block{
			{Type: doc.BlockHeading, Level: 1, Text: "总体情况"},
			{Type: doc.BlockParagraph, Spans: []doc.Span{
				{Text: "截至本期，全省脱贫人口 "},
				{Text: "12.35 万户 28.71 万人", Bold: true, MetricRef: "population_scale"},
				{Text: "，防止返贫致贫对象累计识别 1.02 万户。"},
			}},
			{Type: doc.BlockHeading, Level: 2, Text: "已消除风险对象"},
			{Type: doc.BlockTable, Caption: "分市县脱贫人口规模", ClaimKey: "c1",
				Headers: []string{"市县", "户数", "占比"},
				Rows: [][]string{
					{"海口市", "12345", "12.3%"},
					{"三亚市", "8765", "8.8%"},
				}},
			{Type: doc.BlockCallout, Tone: doc.ToneMissing,
				Text: "本次材料未提供「三线预警」，按规范不作推断。"},
			{Type: doc.BlockHeading, Level: 1, Text: "脱贫人口情况"},
			{Type: doc.BlockParagraph, Spans: []doc.Span{
				{Text: "特殊字符：<数据> & \"引号\" 应被转义。"},
			}},
		},
		Indicators: []doc.Indicator{
			{Key: "population_scale", Label: "脱贫人口户数与人数", Status: doc.StatusValued, Value: fptr(12.35)},
		},
	}
}

func fptr(v float64) *float64 { return &v }

func mustRender(t *testing.T, d doc.ReportDocument) []byte {
	t.Helper()
	data, err := Render(d)
	if err != nil {
		t.Fatalf("Render 失败: %v", err)
	}
	return data
}

// zipEntry 读取包内指定文件。
func zipEntry(t *testing.T, data []byte, name string) string {
	t.Helper()
	for _, f := range zipFiles(t, data) {
		if f.Name == name {
			return readZipEntry(t, f)
		}
	}
	t.Fatalf("缺少包内文件 %s", name)
	return ""
}

func TestRenderProducesRequiredParts(t *testing.T) {
	names := map[string]bool{}
	for _, f := range zipFiles(t, mustRender(t, sampleDoc())) {
		names[f.Name] = true
	}
	for _, want := range []string{
		"[Content_Types].xml",
		"_rels/.rels",
		"word/document.xml",
		"word/styles.xml",
		"word/_rels/document.xml.rels",
		"word/footer1.xml",
	} {
		if !names[want] {
			t.Errorf("缺少必需部件 %s", want)
		}
	}
}

// TestXMLWellFormed 所有 XML 部件必须能被解析。
// 手拼 XML 最容易在这里出问题：一个未转义的 & 会让 Word 判定文件损坏。
func TestXMLWellFormed(t *testing.T) {
	for _, f := range zipFiles(t, mustRender(t, sampleDoc())) {
		if !strings.HasSuffix(f.Name, ".xml") && !strings.HasSuffix(f.Name, ".rels") {
			continue
		}
		b := readZipEntry(t, f)
		dec := xml.NewDecoder(strings.NewReader(b))
		for {
			_, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Errorf("%s 不是合法 XML: %v", f.Name, err)
				break
			}
		}
	}
}

func TestChineseTextAndFontsPreserved(t *testing.T) {
	docXML := zipEntry(t, mustRender(t, sampleDoc()), "word/document.xml")
	for _, want := range []string{
		"2026年第31期防止返贫监测分析报告",
		"总体情况",
		"12.35 万户 28.71 万人",
		"海口市",
		"仿宋_GB2312",
	} {
		if !strings.Contains(docXML, want) {
			t.Errorf("document.xml 应包含 %q", want)
		}
	}
	stylesXML := zipEntry(t, mustRender(t, sampleDoc()), "word/styles.xml")
	if !strings.Contains(stylesXML, "黑体") {
		t.Error("styles.xml 应定义黑体标题字体")
	}
}

func TestHeadingOrdinalsGenerated(t *testing.T) {
	docXML := zipEntry(t, mustRender(t, sampleDoc()), "word/document.xml")
	// 两个一级标题应分别得到 一、 和 二、
	if !strings.Contains(docXML, "一、总体情况") {
		t.Errorf("首个一级标题应带「一、」序号")
	}
	if !strings.Contains(docXML, "二、脱贫人口情况") {
		t.Errorf("第二个一级标题应带「二、」序号")
	}
	if !strings.Contains(docXML, "（一）已消除风险对象") {
		t.Errorf("二级标题应带「（一）」序号")
	}
}

func TestThreeLineTableBorders(t *testing.T) {
	docXML := zipEntry(t, mustRender(t, sampleDoc()), "word/document.xml")

	// 顶线与底线 1.5pt（sz=12），表头下线 0.75pt（sz=6）
	for _, want := range []string{
		`<w:top w:val="single" w:sz="12"`,
		`<w:bottom w:val="single" w:sz="12"`,
		`<w:bottom w:val="single" w:sz="6"`,
	} {
		if !strings.Contains(docXML, want) {
			t.Errorf("三线表缺少边框配置 %q", want)
		}
	}
	// 三线表不能有竖线
	if strings.Contains(docXML, `<w:insideV w:val="single"`) {
		t.Error("三线表不应有竖线")
	}
	if strings.Contains(docXML, `<w:insideH w:val="single"`) {
		t.Error("三线表除表头线外不应有内部横线")
	}
}

func TestSpecialCharsEscaped(t *testing.T) {
	docXML := zipEntry(t, mustRender(t, sampleDoc()), "word/document.xml")
	if strings.Contains(docXML, "<数据>") {
		t.Error("文本中的尖括号未被转义，会破坏 XML")
	}
	if !strings.Contains(docXML, "&lt;数据&gt;") {
		t.Error("尖括号应转义为实体")
	}
	if !strings.Contains(docXML, "&amp;") {
		t.Error("& 应转义为实体")
	}
}

func TestCalloutRenderedAsDistinctParagraph(t *testing.T) {
	docXML := zipEntry(t, mustRender(t, sampleDoc()), "word/document.xml")
	if !strings.Contains(docXML, "【说明】") {
		t.Error("missing 说明块应有「【说明】」前缀")
	}
}

func TestRenderRejectsInvalidDocument(t *testing.T) {
	d := sampleDoc()
	d.SchemaVersion = "9"
	if _, err := Render(d); err == nil {
		t.Fatal("非法文档应拒绝渲染")
	}
}

func TestPageNumberFooter(t *testing.T) {
	footer := zipEntry(t, mustRender(t, sampleDoc()), "word/footer1.xml")
	if !strings.Contains(footer, "PAGE") {
		t.Error("页脚应包含 PAGE 域")
	}
	if !strings.Contains(footer, "jc w:val=\"center\"") {
		t.Error("页码应居中")
	}
}

// TestRootDeclaresRelationshipsNamespace 锁住一个真实故障：
// sectPr 里用了 r:id 引用页脚，但根元素没声明 xmlns:r 时，
// Word 尚能容错打开，LibreOffice 与 WPS 会直接拒绝加载整份文档，
// PDF 导出随之失败。Go 的 XML 解码器不校验未绑定前缀，单元测试漏掉了它，
// 是 LibreOffice 转换的集成测试暴露出来的。
func TestRootDeclaresRelationshipsNamespace(t *testing.T) {
	docXML := zipEntry(t, mustRender(t, sampleDoc()), "word/document.xml")
	if !strings.Contains(docXML, `xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`) {
		t.Fatal("document.xml 根元素缺少 xmlns:r 声明")
	}
	if !strings.Contains(docXML, `r:id="rIdFooter"`) {
		t.Fatal("页脚引用丢失")
	}
}

// 序号算法测试已随实现移至 render 包（render/ordinal_test.go）。

// TestWriteSampleFile 输出一份真实样例供人工在 Word/WPS 中打开检查。
// 设置环境变量 REPORT_SAMPLE_OUT 才会执行，不影响常规测试。
func TestWriteSampleFile(t *testing.T) {
	out := os.Getenv("REPORT_SAMPLE_OUT")
	if out == "" {
		t.Skip("设置 REPORT_SAMPLE_OUT 后输出样例文件")
	}
	data := mustRender(t, sampleDoc())
	if err := os.WriteFile(out, data, 0o600); err != nil {
		t.Fatalf("写样例失败: %v", err)
	}
	t.Logf("样例已写入 %s（%d 字节）", out, len(data))
}
