package docx

import (
	"fmt"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/doc"
)

const xmlDecl = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// esc 转义 XML 文本中的保留字符。& 必须最先替换，避免二次转义。
func esc(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// contentTypesXML 声明包内部件类型。
func contentTypesXML() string {
	return xmlDecl + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
		`<Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>` +
		`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
		`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>` +
		`</Types>`
}

// rootRelsXML 包根关系。
func rootRelsXML() string {
	const relNS = "http://schemas.openxmlformats.org/package/2006/relationships"
	const officeDoc = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument"
	return xmlDecl + `<Relationships xmlns="` + relNS + `">` +
		`<Relationship Id="rId1" Type="` + officeDoc + `" Target="word/document.xml"/>` +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
		`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>` +
		`</Relationships>`
}

// documentRelsXML 正文部件的关系：样式与页脚。
func documentRelsXML() string {
	const relNS = "http://schemas.openxmlformats.org/package/2006/relationships"
	return xmlDecl + `<Relationships xmlns="` + relNS + `">` +
		`<Relationship Id="rIdStyle" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
		`<Relationship Id="rIdFooter" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>` +
		`</Relationships>`
}

// stylesXML 定义段落样式。
//
// 标题的字体、字号、行距、缩进全部放在样式里，正文 run 只声明字体不声明
// 段落属性——这样"改版式"只改 Style 一处，不用追着每个 run 改。
func stylesXML(s Style) string {
	return xmlDecl + `<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:docDefaults><w:rPrDefault><w:rPr>` +
		`<w:rFonts w:ascii="` + s.BodyFont + `" w:eastAsia="` + s.BodyFont + `" w:hAnsi="` + s.BodyFont + `"/>` +
		fmt.Sprintf(`<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, s.BodySizeHalfPt, s.BodySizeHalfPt) +
		`<w:lang w:val="en-US" w:eastAsia="zh-CN"/>` +
		`</w:rPr></w:rPrDefault>` +
		fmt.Sprintf(`<w:pPrDefault><w:pPr><w:spacing w:line="%d" w:lineRule="exact"/></w:pPr></w:pPrDefault>`, s.LineTwips) +
		`</w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>` +
		headingStyle("Heading1", "heading 1", s.HeadingFont, s.BodySizeHalfPt, false, s, 160, 0) +
		headingStyle("Heading2", "heading 2", s.BodyFont, s.BodySizeHalfPt, true, s, 0, 1) +
		headingStyle("Heading3", "heading 3", s.BodyFont, s.BodySizeHalfPt, true, s, 0, 2) +
		`</w:styles>`
}

// headingStyle 生成一条标题样式。
//
// heading1 用黑体不加粗（黑体本身已足够醒目，加粗会发糊）；
// 二三级用仿宋加粗——参考模板里二三级与正文同字重，层次不可辨，这里补上字重。
func headingStyle(id, name, font string, sizeHalfPt int, bold bool, s Style, afterTwips, outline int) string {
	var rpr strings.Builder
	rpr.WriteString(`<w:rFonts w:ascii="` + font + `" w:eastAsia="` + font + `" w:hAnsi="` + font + `"/>`)
	if bold {
		rpr.WriteString(`<w:b/><w:bCs/>`)
	}
	rpr.WriteString(fmt.Sprintf(`<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, sizeHalfPt, sizeHalfPt))

	return fmt.Sprintf(
		`<w:style w:type="paragraph" w:styleId="%s">`+
			`<w:name w:val="%s"/><w:basedOn w:val="Normal"/><w:qFormat/>`+
			`<w:pPr><w:keepNext/>`+
			`<w:spacing w:before="0" w:after="%d" w:line="%d" w:lineRule="exact"/>`+
			`<w:ind w:firstLine="%d" w:firstLineChars="200"/>`+
			`<w:outlineLvl w:val="%d"/></w:pPr>`+
			`<w:rPr>%s</w:rPr>`+
			`</w:style>`,
		id, name, afterTwips, s.LineTwips, s.FirstLineTwips(), outline, rpr.String())
}

// footerXML 页脚：居中页码（PAGE 域）。
func footerXML(s Style) string {
	return xmlDecl + `<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:p><w:pPr><w:jc w:val="center"/></w:pPr>` +
		`<w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:eastAsia="宋体" w:hAnsi="Times New Roman"/>` +
		fmt.Sprintf(`<w:sz w:val="%d"/></w:rPr>`, 28) +
		`<w:fldChar w:fldCharType="begin"/></w:r>` +
		`<w:r><w:instrText xml:space="preserve"> PAGE </w:instrText></w:r>` +
		`<w:r><w:fldChar w:fldCharType="end"/></w:r>` +
		`</w:p></w:ftr>`
}

// coreXML 文档元信息。
func coreXML(d doc.ReportDocument) string {
	var props strings.Builder
	props.WriteString(xmlDecl)
	props.WriteString(`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" `)
	props.WriteString(`xmlns:dc="http://purl.org/dc/elements/1.1/">`)
	props.WriteString(`<dc:title>` + esc(d.Title) + `</dc:title>`)
	props.WriteString(`<dc:creator>智枢文渊</dc:creator>`)
	if d.Metadata.Period != "" {
		props.WriteString(`<dc:subject>` + esc(d.Metadata.Period) + `</dc:subject>`)
	}
	props.WriteString(`</cp:coreProperties>`)
	return props.String()
}

// appXML 扩展元信息（Word 打开时需要存在）。
func appXML() string {
	return xmlDecl + `<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties" ` +
		`xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes">` +
		`<Application>智枢文渊</Application>` +
		`</Properties>`
}
