package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pdfrender "github.com/Tencent/WeKnora/internal/report/render/pdf"
	"github.com/stretchr/testify/require"
)

func documentXML(t *testing.T, data []byte) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	for _, f := range z.File {
		if f.Name == "word/document.xml" {
			r, err := f.Open()
			require.NoError(t, err)
			defer r.Close()
			b, err := io.ReadAll(r)
			require.NoError(t, err)
			decoder := xml.NewDecoder(bytes.NewReader(b))
			for {
				_, err := decoder.Token()
				if err == io.EOF {
					break
				}
				require.NoError(t, err)
			}
			return string(b)
		}
	}
	t.Fatal("document.xml missing")
	return ""
}

func TestExportDOCXPreservesEditedMarkdownWithoutEvidence(t *testing.T) {
	md := "# 就业分析报告\n\n## 一、现状\n\n基于调查数据，**就业稳定**，*重点关注*~~旧口径~~。\n\n- 第一项\n- 第二项\n\n> 来源：调查\n\n[资料链接](https://example.com/data?a=1&b=2)\n\n| 地区 | 人数 |\n| --- | ---: |\n| 城区 | 123 |\n"
	data, err := Render("就业分析报告", md, "docx")
	require.NoError(t, err)
	x := documentXML(t, data)
	for _, expected := range []string{"一、现状", "就业稳定", "重点关注", "第一项", "第二项", "来源：调查", "城区", "123", "<w:b/>", "<w:i/>", "<w:strike/>", "<w:tbl>", "<w:hyperlink"} {
		require.Contains(t, x, expected)
	}
	require.Equal(t, 1, strings.Count(x, ">就业分析报告<"), "title must not be duplicated")
	require.NotContains(t, x, "一、一、")
}

func TestExportIgnoresInternalCitationMarkup(t *testing.T) {
	data, err := Render("就业分析报告", "就业帮扶户数为 61,518。<ref id=\"c2\"/>", "docx")
	require.NoError(t, err)
	xml := documentXML(t, data)
	require.Contains(t, xml, "61,518")
	require.NotContains(t, xml, "&lt;ref")
	_, err = Render("就业分析报告", "正文<span>原始 HTML</span>", "docx")
	require.Error(t, err)
}

func TestExportDOCXUsesReferenceLayoutForEachReportType(t *testing.T) {
	for _, tc := range []struct {
		id, titleFont, subheadingFont, margin, titleSpacing string
	}{
		{"monitoring", "黑体", "仿宋_GB2312", "1440", "800"},
		{"bottom_line", "方正小标宋简体", "楷体_GB2312", "2098", "600"},
		{"employment", "方正小标宋_GBK", "楷体_GB2312", "2098", "600"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			data, err := RenderTemplate("报告", "## 总体情况\n\n### 指标\n\n| 指标 | 数值 |\n| --- | --- |\n| 户数 | 100 |", "docx", tc.id)
			require.NoError(t, err)
			doc := documentXML(t, data)
			for _, fragment := range []string{
				`w:eastAsia="` + tc.titleFont + `"`,
				`w:eastAsia="` + tc.subheadingFont + `"`,
				`w:top="` + tc.margin + `"`,
				`w:line="` + tc.titleSpacing + `" w:lineRule="exact"`,
				`w:val="right"`, `<w:footerReference`, `<w:tcBorders>`,
			} {
				require.Contains(t, doc, fragment)
			}
			require.NotContains(t, doc, `<w:insideV`)
		})
	}
}

func TestExportRejectsUnsupportedContentExplicitly(t *testing.T) {
	for _, md := range []string{"![图](https://example.com/a.png)", "```mermaid\ngraph TD\nA-->B\n```", "$$x^2$$", "计算 $x+y$", "<script>alert(1)</script>"} {
		for _, format := range []string{"docx", "pdf"} {
			_, err := Render("报告", md, format)
			require.Error(t, err, md)
		}
	}
}

// 报告正文常带有前端渲染引用角标用的 <kb/>、<web/> 展示标签。它们必须和 <ref/>
// 一样按内部引用忽略，否则任何带引用角标的报告都无法导出 Word。
func TestExportToleratesSourceCitationTags(t *testing.T) {
	for _, md := range []string{
		`结论见文献<kb doc="02_筋斗云.docx" chunk_id="chunk-1" kb_id="kb-1" />。`,
		`结论见文献<kb doc="02_筋斗云.docx" chunk_id="chunk-1" />。`,
		`来源<web url="https://example.com/a" />。`,
	} {
		data, err := Render("报告", md, "docx")
		require.NoError(t, err, md)
		require.NotEmpty(t, data)
		require.NotContains(t, documentXML(t, data), "chunk_id", "引用标签不应作为正文文字输出")
	}
}

func TestExportCodeIsLiteralAndFormatValidation(t *testing.T) {
	data, err := Render("报告", "```text\n# 不是章节\n$x+y$\n```", "docx")
	require.NoError(t, err)
	require.Contains(t, documentXML(t, data), "$x+y$")
	_, err = Render("报告", "正文", "html")
	require.Error(t, err)
	_, err = Render("报告", "  ", "docx")
	require.Error(t, err)
}

func TestExportEscapedMarkdownAndLinkEntities(t *testing.T) {
	data, err := Render("报告", `正文 \*星号\* &amp; 内容 [资料](https://example.com?a=1&amp;b=2)`, "docx")
	require.NoError(t, err)
	x := documentXML(t, data)
	require.Contains(t, x, `正文 *星号* &amp; 内容 `)
	require.NotContains(t, x, `\*`)
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	for _, f := range z.File {
		if f.Name == "word/_rels/document.xml.rels" {
			r, err := f.Open()
			require.NoError(t, err)
			b, err := io.ReadAll(r)
			require.NoError(t, err)
			require.NoError(t, r.Close())
			require.Contains(t, string(b), `https://example.com?a=1&amp;b=2`)
			require.NotContains(t, string(b), `&amp;amp;`)
		}
	}
}

func TestExportPDFChineseLongTables(t *testing.T) {
	if _, err := pdfrender.ResolveFonts(pdfrender.Fonts{}); err != nil {
		t.Skip(err)
	}
	md := "# 就业分析报告\n\n## 一、总体情况\n\n基于调查数据，**人数增加**，*趋势向好*。\n\n- **跟踪咨询量**\n- 比较解决率\n\n| 地区 | 情况 |\n| --- | --- |\n"
	for i := 0; i < 90; i++ {
		md += "| 长中文地区名称 | " + strings.Repeat("跟踪就业变化情况", 7) + " |\n"
	}
	data, err := Render("就业分析报告", md, "pdf")
	require.NoError(t, err)
	require.True(t, bytes.HasPrefix(data, []byte("%PDF-")))
	require.Contains(t, string(data), "/Type /Page")
	if out := os.Getenv("REPORT_EXPORT_FIXTURE_DIR"); out != "" {
		require.NoError(t, os.MkdirAll(out, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(out, "edited-report.pdf"), data, 0644))
		docx, err := Render("就业分析报告", md, "docx")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(out, "edited-report.docx"), docx, 0644))
	}
}
