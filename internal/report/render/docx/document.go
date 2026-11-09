package docx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/render"
)

// Render 用默认版式渲染报告。
func Render(d doc.ReportDocument) ([]byte, error) {
	return RenderWith(d, DefaultStyle)
}

// RenderWith 用指定版式渲染报告。
//
// 零依赖直接生成 OOXML（S3-1 可行性验证通过后的正式实现）。只覆盖报告需要
// 的四种块与页码页脚；图表、目录、分节等留到后续。
func RenderWith(d doc.ReportDocument, s Style) ([]byte, error) {
	if err := d.Validate(); err != nil {
		return nil, fmt.Errorf("docx: 文档未通过校验: %w", err)
	}
	if s.BodyFont == "" || s.BodySizeHalfPt <= 0 {
		return nil, fmt.Errorf("docx: 版式参数不完整")
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// [Content_Types].xml 必须是包内第一个条目。
	writePart(zw, "[Content_Types].xml", contentTypesXML())
	writePart(zw, "_rels/.rels", rootRelsXML())
	writePart(zw, "word/document.xml", documentXML(d, s))
	writePart(zw, "word/styles.xml", stylesXML(s))
	writePart(zw, "word/footer1.xml", footerXML(s))
	writePart(zw, "word/_rels/document.xml.rels", documentRelsXML())
	writePart(zw, "docProps/core.xml", coreXML(d))
	writePart(zw, "docProps/app.xml", appXML())

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("docx: 关闭包失败: %w", err)
	}
	return buf.Bytes(), nil
}

func writePart(zw *zip.Writer, name, body string) {
	w, _ := zw.Create(name)
	_, _ = w.Write([]byte(body))
}

// —— 正文 ——

func documentXML(d doc.ReportDocument, s Style) string {
	var b strings.Builder
	b.WriteString(xmlDecl)
	// xmlns:r 必须声明：sectPr 里的 r:id 引用页脚关系，前缀未绑定会让
	// LibreOffice 直接拒绝加载整个文档（Word 较宽容，但 WPS 与 LO 都会报错）。
	b.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" ` +
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><w:body>`)

	// 报告标题：居中，字重与字号由版式决定。
	b.WriteString(`<w:p><w:pPr><w:jc w:val="center"/><w:spacing w:before="240" w:after="240" w:line="360" w:lineRule="auto"/></w:pPr>`)
	b.WriteString(runStyled(esc(d.Title)))
	b.WriteString(`</w:p>`)

	var c1, c2, c3 int
	for _, blk := range d.Blocks {
		switch blk.Type {
		case doc.BlockHeading:
			switch blk.Level {
			case 1:
				c1++
				c2, c3 = 0, 0
				b.WriteString(headingP("Heading1", render.HeadingOrdinal(1, c1)+blk.Text))
			case 2:
				c2++
				c3 = 0
				b.WriteString(headingP("Heading2", render.HeadingOrdinal(2, c2)+blk.Text))
			default:
				c3++
				b.WriteString(headingP("Heading3", render.HeadingOrdinal(3, c3)+" "+blk.Text))
			}
		case doc.BlockParagraph:
			b.WriteString(paragraphXML(blk, s))
		case doc.BlockTable:
			b.WriteString(tableXML(blk, s))
		case doc.BlockCallout:
			b.WriteString(calloutXML(blk, s))
		}
	}

	b.WriteString(`<w:sectPr>` +
		`<w:footerReference w:type="default" r:id="rIdFooter"/>` +
		fmt.Sprintf(`<w:pgSz w:w="%d" w:h="%d"/>`, s.PageWidth, s.PageHeight) +
		fmt.Sprintf(`<w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" w:header="%d" w:footer="%d" w:gutter="0"/>`,
			s.MarginTop, s.MarginRight, s.MarginBot, s.MarginLeft, s.HeaderDist, s.FooterDist) +
		`</w:sectPr>`)

	b.WriteString(`</w:body></w:document>`)
	return b.String()
}

// headingP 渲染标题。字体、字号、行距、缩进全部由段落样式提供，
// run 上不再声明字体——重复声明会覆盖样式里的黑体。
func headingP(styleID, text string) string {
	return `<w:p><w:pPr><w:pStyle w:val="` + styleID + `"/></w:pPr>` + runStyled(esc(text)) + `</w:p>`
}

// runStyled 生成继承段落样式的 run。
func runStyled(text string) string {
	return `<w:r><w:t xml:space="preserve">` + text + `</w:t></w:r>`
}

// paragraphXML 渲染正文段落。
func paragraphXML(blk doc.Block, s Style) string {
	var b strings.Builder
	b.WriteString(`<w:p><w:pPr><w:jc w:val="both"/>`)
	b.WriteString(fmt.Sprintf(`<w:ind w:firstLine="%d" w:firstLineChars="200"/>`, s.FirstLineTwips()))
	b.WriteString(fmt.Sprintf(`<w:spacing w:line="%d" w:lineRule="exact"/>`, s.LineTwips))
	b.WriteString(`</w:pPr>`)
	if blk.Lead != "" {
		b.WriteString(runText(esc(blk.Lead), true, s.BodyFont, s.BodySizeHalfPt, ""))
	}
	for _, sp := range blk.Spans {
		b.WriteString(runText(esc(sp.Text), sp.Bold, s.BodyFont, s.BodySizeHalfPt, ""))
	}
	b.WriteString(`</w:p>`)
	return b.String()
}

// calloutXML 渲染说明块。公文体裁不用彩色，靠「【说明】」前缀加粗区分。
func calloutXML(blk doc.Block, s Style) string {
	prefix := "【说明】"
	if blk.Tone == doc.ToneWarning {
		prefix = "【注意】"
	}
	var b strings.Builder
	b.WriteString(`<w:p><w:pPr><w:jc w:val="both"/>`)
	b.WriteString(fmt.Sprintf(`<w:ind w:firstLine="%d" w:firstLineChars="200"/>`, s.FirstLineTwips()))
	b.WriteString(fmt.Sprintf(`<w:spacing w:line="%d" w:lineRule="exact"/>`, s.LineTwips))
	b.WriteString(`</w:pPr>`)
	b.WriteString(runText(esc(prefix), true, s.BodyFont, s.BodySizeHalfPt, ""))
	b.WriteString(runText(esc(blk.Text), false, s.BodyFont, s.BodySizeHalfPt, ""))
	b.WriteString(`</w:p>`)
	return b.String()
}

// runText 生成一个显式声明字体的 run。
//
// ascii/hAnsi 与 eastAsia 同时声明：只设 eastAsia 会让数字与拉丁字母
// 落进 Word 的默认字体，公文里"12.35 万户"的数字与汉字不同源。
func runText(text string, bold bool, font string, sizeHalfPt int, color string) string {
	var b strings.Builder
	b.WriteString(`<w:r><w:rPr>`)
	b.WriteString(`<w:rFonts w:hint="eastAsia" w:ascii="` + font + `" w:hAnsi="` + font + `" w:eastAsia="` + font + `"/>`)
	if bold {
		b.WriteString(`<w:b/><w:bCs/>`)
	}
	if color != "" {
		b.WriteString(`<w:color w:val="` + color + `"/>`)
	}
	b.WriteString(fmt.Sprintf(`<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, sizeHalfPt, sizeHalfPt))
	b.WriteString(`</w:rPr><w:t xml:space="preserve">` + text + `</w:t></w:r>`)
	return b.String()
}

// tableXML 渲染三线表。
func tableXML(blk doc.Block, s Style) string {
	n := len(blk.Headers)
	if n == 0 {
		return ""
	}
	usable := s.UsableWidth()
	widths := columnWidths(blk.Headers, blk.Rows, usable)

	var b strings.Builder
	if blk.Caption != "" {
		b.WriteString(`<w:p><w:pPr><w:jc w:val="center"/>`)
		b.WriteString(fmt.Sprintf(`<w:spacing w:before="60" w:after="60" w:line="240" w:lineRule="auto"/>`))
		b.WriteString(`</w:pPr>`)
		b.WriteString(runText(esc(blk.Caption), true, s.BodyFont, s.BodySizeHalfPt, ""))
		b.WriteString(`</w:p>`)
	}

	b.WriteString(`<w:tbl><w:tblPr>`)
	b.WriteString(fmt.Sprintf(`<w:tblW w:w="%d" w:type="dxa"/>`, usable))
	b.WriteString(`<w:jc w:val="center"/>`)
	b.WriteString(`<w:tblBorders>`)
	b.WriteString(`<w:top w:val="single" w:sz="12" w:space="0" w:color="000000"/>`)
	b.WriteString(`<w:left w:val="none" w:sz="0" w:space="0" w:color="auto"/>`)
	b.WriteString(`<w:bottom w:val="single" w:sz="12" w:space="0" w:color="000000"/>`)
	b.WriteString(`<w:right w:val="none" w:sz="0" w:space="0" w:color="auto"/>`)
	b.WriteString(`<w:insideH w:val="none" w:sz="0" w:space="0" w:color="auto"/>`)
	b.WriteString(`<w:insideV w:val="none" w:sz="0" w:space="0" w:color="auto"/>`)
	b.WriteString(`</w:tblBorders>`)
	b.WriteString(`<w:tblCellMar><w:top w:w="30" w:type="dxa"/><w:bottom w:w="30" w:type="dxa"/></w:tblCellMar>`)
	b.WriteString(`</w:tblPr><w:tblGrid>`)
	for _, w := range widths {
		b.WriteString(fmt.Sprintf(`<w:gridCol w:w="%d"/>`, w))
	}
	b.WriteString(`</w:tblGrid>`)

	// 表头行：加粗居中、灰底、底边 0.75pt、跨页重复。
	b.WriteString(`<w:tr><w:trPr><w:tblHeader/></w:trPr>`)
	for i, h := range blk.Headers {
		b.WriteString(cellXML(h, true, widths[i], s, s.HeaderFill))
	}
	b.WriteString(`</w:tr>`)

	for r, row := range blk.Rows {
		fill := ""
		if r%2 == 1 {
			fill = s.EvenRowFill
		}
		b.WriteString(`<w:tr>`)
		for i := 0; i < n && i < len(row); i++ {
			b.WriteString(cellXML(row[i], false, widths[i], s, fill))
		}
		b.WriteString(`</w:tr>`)
	}
	b.WriteString(`</w:tbl>`)
	b.WriteString(`<w:p/>`) // 表后空段，避免表格紧贴后续标题
	return b.String()
}

func cellXML(text string, header bool, width int, s Style, fill string) string {
	var b strings.Builder
	b.WriteString(`<w:tc><w:tcPr>`)
	b.WriteString(fmt.Sprintf(`<w:tcW w:w="%d" w:type="dxa"/>`, width))
	if header {
		b.WriteString(`<w:tcBorders><w:bottom w:val="single" w:sz="6" w:space="0" w:color="000000"/></w:tcBorders>`)
	}
	if fill != "" {
		b.WriteString(`<w:shd w:val="clear" w:color="auto" w:fill="` + fill + `"/>`)
	}
	b.WriteString(`<w:vAlign w:val="center"/></w:tcPr>`)
	b.WriteString(`<w:p><w:pPr>`)
	b.WriteString(`<w:jc w:val="` + cellAlign(text, header) + `"/>`)
	b.WriteString(`<w:spacing w:line="240" w:lineRule="auto"/>`)
	b.WriteString(`</w:pPr>`)
	b.WriteString(runText(esc(text), header, s.BodyFont, s.TableSizeHalfPt, ""))
	b.WriteString(`</w:p></w:tc>`)
	return b.String()
}

// —— 中文序号 ——
// 序号算法已提取到 render.ChineseNumeral / render.HeadingOrdinal，
// 与 PDF 渲染器共用，避免两种格式的标题编号出现差异。
