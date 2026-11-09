package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
)

const wordNamespace = `http://schemas.openxmlformats.org/wordprocessingml/2006/main`

type docxWriter struct {
	body       strings.Builder
	links      []string
	layout     layout
	linkPrefix string
}

func escape(value string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(value))
	return b.String()
}

func renderDOCX(d document) ([]byte, error) {
	w := &docxWriter{layout: d.layout, linkPrefix: "rId"}
	w.paragraph(block{Kind: "title", Runs: []run{{Text: d.Title}}})
	for _, b := range d.Blocks {
		if b.Kind == "table" {
			w.table(b)
		} else {
			w.paragraph(b)
		}
	}
	s := d.layout
	w.body.WriteString(`<w:sectPr>`)
	var footerType string
	if s.formal {
		w.body.WriteString(`<w:footerReference w:type="default" r:id="rIdFooter"/>`)
		footerType = `<Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>`
	}
	fmt.Fprintf(&w.body, `<w:pgSz w:w="%d" w:h="%d"/><w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" w:header="%d" w:footer="%d"/></w:sectPr>`, s.PageWidth, s.PageHeight, s.MarginTop, s.MarginRight, s.MarginBot, s.MarginLeft, s.HeaderDist, s.FooterDist)
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="` + wordNamespace + `" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><w:body>` + w.body.String() + `</w:body></w:document>`
	var rel strings.Builder
	rel.WriteString(`<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i, link := range w.links {
		fmt.Fprintf(&rel, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="%s" TargetMode="External"/>`, i+1, escape(link))
	}
	if s.formal {
		rel.WriteString(`<Relationship Id="rIdFooter" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>`)
	}
	rel.WriteString(`</Relationships>`)
	parts := []struct{ name, body string }{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` + footerType + `</Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		{"word/document.xml", doc},
		{"word/_rels/document.xml.rels", rel.String()},
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, part := range parts {
		file, err := z.Create(part.name)
		if err != nil {
			return nil, err
		}
		if _, err = file.Write([]byte(part.body)); err != nil {
			return nil, err
		}
	}
	if s.formal {
		file, err := z.Create("word/footer1.xml")
		if err != nil {
			return nil, err
		}
		if _, err := fmt.Fprint(file, `<w:ftr xmlns:w="`+wordNamespace+`"><w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:fldSimple w:instr="PAGE"><w:r><w:rPr><w:sz w:val="20"/></w:rPr><w:t>1</w:t></w:r></w:fldSimple></w:p></w:ftr>`); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (w *docxWriter) paragraph(b block) {
	s := w.layout
	w.body.WriteString(`<w:p><w:pPr>`)
	if b.Kind == "title" {
		w.body.WriteString(`<w:jc w:val="center"/><w:keepNext/>`)
	}
	if b.Kind == "heading" {
		fmt.Fprintf(&w.body, `<w:outlineLvl w:val="%d"/><w:keepNext/>`, b.Level-1)
	}
	if b.Kind == "rule" {
		w.body.WriteString(`<w:pBdr><w:bottom w:val="single" w:sz="4" w:color="D1D5DB"/></w:pBdr>`)
	}
	if b.Indent > 0 || b.Quote {
		indent := b.Indent * 360
		if b.Quote {
			indent += 360
		}
		fmt.Fprintf(&w.body, `<w:ind w:left="%d"/>`, indent)
	}
	if b.Quote {
		w.body.WriteString(`<w:pBdr><w:left w:val="single" w:sz="12" w:space="8" w:color="9CA3AF"/></w:pBdr>`)
	}
	if b.Kind == "code" {
		w.body.WriteString(`<w:shd w:fill="F3F4F6"/>`)
	}
	p := s.paragraph(b)
	if s.formal {
		fmt.Fprintf(&w.body, `<w:spacing w:after="%d" w:line="%d" w:lineRule="exact"/>`, p.after, p.line)
		if b.Indent == 0 && !b.Quote && p.firstLine > 0 {
			fmt.Fprintf(&w.body, `<w:ind w:firstLine="%d"/>`, p.firstLine)
		}
		if b.Kind == "paragraph" && !strings.Contains(plain(b.Runs), "\n") {
			w.body.WriteString(`<w:jc w:val="both"/>`)
		}
	} else {
		w.body.WriteString(`<w:spacing w:after="120" w:line="360" w:lineRule="auto"/>`)
	}
	w.body.WriteString(`</w:pPr>`)
	size, font := s.BodySizeHalfPt, s.BodyFont
	if b.Kind == "title" {
		size, font = s.TitleSizeHalfPt, s.HeadingFont
	}
	if b.Kind == "heading" {
		size = s.BodySizeHalfPt + 8 - (b.Level-1)*2
		font = s.HeadingFont
	}
	if b.Kind == "code" {
		size = 22
		font = "Consolas"
	}
	if s.formal {
		size, font = p.size, p.font
	}
	for _, r := range b.Runs {
		if !s.formal && (b.Kind == "heading" || b.Kind == "title") {
			r.Bold = true
		}
		r.red = p.red
		w.writeRun(r, font, size)
	}
	w.body.WriteString(`</w:p>`)
}

func (w *docxWriter) writeRun(r run, font string, size int) {
	if r.Code {
		font = "Consolas"
	}
	base := fmt.Sprintf(`<w:rFonts w:ascii="%s" w:hAnsi="%s" w:eastAsia="%s"/><w:sz w:val="%d"/>`, escape(font), escape(font), escape(font), size)
	w.writeStyledRun(r, base)
}

func (w *docxWriter) writeStyledRun(r run, base string) {
	if r.Link != "" {
		w.links = append(w.links, r.Link)
		fmt.Fprintf(&w.body, `<w:hyperlink r:id="%s%d">`, w.linkPrefix, len(w.links))
	}
	w.body.WriteString(`<w:r><w:rPr>`)
	w.body.WriteString(base)
	if r.Bold {
		w.body.WriteString(`<w:b/>`)
	}
	if r.red {
		w.body.WriteString(`<w:color w:val="FF0000"/>`)
	}
	if r.Italic {
		w.body.WriteString(`<w:i/>`)
	}
	if r.Strike {
		w.body.WriteString(`<w:strike/>`)
	}
	if r.Link != "" {
		w.body.WriteString(`<w:color w:val="2563EB"/><w:u w:val="single"/>`)
	}
	if r.Code {
		w.body.WriteString(`<w:shd w:fill="F3F4F6"/>`)
	}
	w.body.WriteString(`</w:rPr>`)
	for i, line := range strings.Split(r.Text, "\n") {
		if i > 0 {
			w.body.WriteString(`<w:br/>`)
		}
		fmt.Fprintf(&w.body, `<w:t xml:space="preserve">%s</w:t>`, escape(line))
	}
	w.body.WriteString(`</w:r>`)
	if r.Link != "" {
		w.body.WriteString(`</w:hyperlink>`)
	}
}

func (w *docxWriter) table(b block) {
	s := w.layout
	if len(b.Rows) == 0 || len(b.Rows[0]) == 0 {
		return
	}
	cols := len(b.Rows[0])
	width := s.UsableWidth() / cols
	w.body.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/><w:tblLayout w:type="fixed"/><w:tblBorders>`)
	if s.formal {
		w.body.WriteString(`<w:top w:val="single" w:sz="12"/><w:bottom w:val="single" w:sz="12"/>`)
	} else {
		w.body.WriteString(`<w:top w:val="single" w:sz="8"/><w:left w:val="single" w:sz="4"/><w:bottom w:val="single" w:sz="8"/><w:right w:val="single" w:sz="4"/><w:insideH w:val="single" w:sz="4"/><w:insideV w:val="single" w:sz="4"/>`)
	}
	w.body.WriteString(`</w:tblBorders></w:tblPr><w:tblGrid>`)
	for i := 0; i < cols; i++ {
		fmt.Fprintf(&w.body, `<w:gridCol w:w="%d"/>`, width)
	}
	w.body.WriteString(`</w:tblGrid>`)
	for i, row := range b.Rows {
		w.body.WriteString(`<w:tr><w:trPr>`)
		if i == 0 {
			w.body.WriteString(`<w:tblHeader/>`)
		}
		w.body.WriteString(`</w:trPr>`)
		for j := 0; j < cols; j++ {
			fmt.Fprintf(&w.body, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/>`, width)
			if i == 0 {
				if s.formal {
					w.body.WriteString(`<w:tcBorders><w:bottom w:val="single" w:sz="6"/></w:tcBorders>`)
				}
				fmt.Fprintf(&w.body, `<w:shd w:fill="%s"/>`, s.HeaderFill)
			}
			w.body.WriteString(`</w:tcPr><w:p><w:pPr><w:spacing w:after="80" w:before="80"/>`)
			if s.formal && j < len(row) {
				fmt.Fprintf(&w.body, `<w:jc w:val="%s"/>`, cellAlignment(row[j], i == 0))
			}
			w.body.WriteString(`</w:pPr>`)
			if j < len(row) {
				for _, r := range row[j] {
					if i == 0 {
						r.Bold = true
					}
					font := s.BodyFont
					if i == 0 && s.formal {
						font = s.HeadingFont
					}
					w.writeRun(r, font, s.TableSizeHalfPt)
				}
			}
			w.body.WriteString(`</w:p></w:tc>`)
		}
		w.body.WriteString(`</w:tr>`)
	}
	w.body.WriteString(`</w:tbl><w:p/>`)
}
