package export

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"

	pdfrender "github.com/Tencent/WeKnora/internal/report/render/pdf"
	"github.com/signintech/gopdf"
)

type pdfWriter struct {
	p                                       *gopdf.GoPdf
	left, top, bottom, width, pageHeight, y float64
	page                                    int
	err                                     error
	layout                                  layout
}

func renderPDF(d document) ([]byte, error) {
	fonts, err := pdfrender.ResolveFonts(pdfrender.Fonts{})
	if err != nil {
		return nil, err
	}
	s := d.layout
	w := &pdfWriter{p: &gopdf.GoPdf{}, layout: s, left: float64(s.MarginLeft) / 20, top: float64(s.MarginTop) / 20, width: float64(s.UsableWidth()) / 20, pageHeight: float64(s.PageHeight) / 20}
	w.bottom = w.pageHeight - float64(s.MarginBot)/20
	w.p.Start(gopdf.Config{PageSize: gopdf.Rect{W: float64(s.PageWidth) / 20, H: w.pageHeight}})
	// Separate faces retain mixed inline formatting in each wrapped line. The
	// heading face is the deployment's chosen Chinese emphasis face.
	faces := []struct {
		name, path string
		style      int
	}{
		{"body", fonts.Body, gopdf.Regular}, {"body", fonts.Body, gopdf.Italic},
		{"body", fonts.Head, gopdf.Bold}, {"body", fonts.Head, gopdf.Bold | gopdf.Italic},
	}
	if s.formal {
		title := fonts.Head
		subheading := fonts.Body
		if !s.title.red {
			title = optionalPDFFont("REPORT_FONT_TITLE", "simsun.ttf", fonts.Head)
			if s.title.font == "方正小标宋_GBK" {
				title = optionalPDFFont("REPORT_FONT_PERIODIC_TITLE", "", title)
			}
			subheading = optionalPDFFont("REPORT_FONT_SUBHEADING", "simkai.ttf", fonts.Body)
		}
		for _, face := range []struct{ name, path string }{
			{"title", title}, {"heading", fonts.Head}, {"subheading", subheading},
		} {
			for _, style := range []int{gopdf.Regular, gopdf.Bold, gopdf.Italic, gopdf.Bold | gopdf.Italic} {
				faces = append(faces, struct {
					name, path string
					style      int
				}{face.name, face.path, style})
			}
		}
	}
	for _, face := range faces {
		if err = w.p.AddTTFFontWithOption(face.name, face.path, gopdf.TtfOption{Style: face.style, OnGlyphNotFound: func(r rune) {
			if w.err == nil {
				w.err = fmt.Errorf("PDF 字体不支持字符 %q，请配置包含该字符的字体", r)
			}
		}}); err != nil {
			return nil, fmt.Errorf("加载 PDF 字体失败：%w", err)
		}
	}
	w.p.SetInfo(gopdf.PdfInfo{Title: d.Title})
	w.newPage()
	w.paragraph(block{Kind: "title", Runs: []run{{Text: d.Title}}})
	for _, b := range d.Blocks {
		if b.Kind == "table" {
			w.table(b)
		} else {
			w.paragraph(b)
		}
		if w.err != nil {
			return nil, w.err
		}
	}
	w.footer()
	if w.err != nil {
		return nil, w.err
	}
	var out bytes.Buffer
	if err = w.p.Write(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func optionalPDFFont(env, windowsFile, fallback string) string {
	if path := os.Getenv(env); path != "" {
		return path
	}
	if windows := os.Getenv("WINDIR"); windows != "" && windowsFile != "" {
		path := filepath.Join(windows, "Fonts", windowsFile)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return fallback
}

func (w *pdfWriter) face(r run, size float64) {
	style := ""
	if r.Bold {
		style += "B"
	}
	if r.Italic {
		style += "I"
	}
	name := r.face
	if name == "" {
		name = "body"
	}
	if err := w.p.SetFont(name, style, size); err != nil && w.err == nil {
		w.err = err
	}
}

func (w *pdfWriter) newPage() { w.p.AddPage(); w.page++; w.y = w.top }
func (w *pdfWriter) footer() {
	w.face(run{}, 10)
	y := w.pageHeight - 40
	if w.layout.formal {
		y = w.pageHeight - float64(w.layout.FooterDist)/20 - 14
	}
	w.p.SetXY(w.left, y)
	if err := w.p.CellWithOption(&gopdf.Rect{W: w.width, H: 14}, fmt.Sprintf("%d", w.page), gopdf.CellOption{Align: gopdf.Center}); err != nil && w.err == nil {
		w.err = err
	}
}
func (w *pdfWriter) ensure(height float64) {
	if w.y+height > w.bottom {
		w.footer()
		w.newPage()
	}
}

func (w *pdfWriter) measure(r run, size float64) float64 {
	w.face(r, size)
	value, err := w.p.MeasureTextWidth(r.Text)
	if err != nil && w.err == nil {
		w.err = err
	}
	return value
}

// wrap preserves run styles and links while splitting on Unicode characters,
// including long Chinese text and unbroken identifiers in narrow table cells.
func (w *pdfWriter) wrap(runs []run, size, width float64) [][]run {
	return w.wrapWithIndent(runs, size, width, 0)
}

func (w *pdfWriter) wrapWithIndent(runs []run, size, width, indent float64) [][]run {
	var lines [][]run
	var line []run
	used := indent
	appendChar := func(r run) {
		if len(line) > 0 {
			prev := &line[len(line)-1]
			a, b := *prev, r
			a.Text = ""
			b.Text = ""
			if a == b {
				prev.Text += r.Text
				return
			}
		}
		line = append(line, r)
	}
	for _, r := range runs {
		for _, c := range r.Text {
			if c == '\r' {
				continue
			}
			if c == '\n' {
				lines = append(lines, line)
				line = nil
				used = 0
				continue
			}
			runeRun := r
			runeRun.Text = string(c)
			if c == '\t' {
				runeRun.Text = "    "
			}
			cw := w.measure(runeRun, size)
			if used+cw > width && len(line) > 0 {
				lines = append(lines, line)
				line = nil
				used = 0
			}
			appendChar(runeRun)
			used += cw
		}
	}
	if len(line) > 0 || len(lines) == 0 {
		lines = append(lines, line)
	}
	return lines
}

func (w *pdfWriter) line(runs []run, x, y, size, height float64) {
	for _, r := range runs {
		w.face(r, size)
		width := w.measure(r, size)
		w.p.SetTextColor(31, 41, 55)
		if r.red {
			w.p.SetTextColor(255, 0, 0)
		}
		if r.Link != "" {
			w.p.SetTextColor(37, 99, 235)
		}
		w.p.SetXY(x, y)
		if err := w.p.CellWithOption(&gopdf.Rect{W: width + 0.5, H: height}, r.Text, gopdf.CellOption{}); err != nil && w.err == nil {
			w.err = err
		}
		if r.Strike {
			w.p.SetLineWidth(0.5)
			w.p.Line(x, y+height*0.65, x+width, y+height*0.65)
		}
		if r.Link != "" {
			w.p.AddExternalLink(r.Link, x, y, width, height)
			w.p.SetLineWidth(0.4)
			w.p.Line(x, y+height-1, x+width, y+height-1)
		}
		x += width
	}
}

func (w *pdfWriter) paragraph(b block) {
	size, height := 16.0, 27.0
	if b.Kind == "heading" {
		size = 20 - float64(b.Level-1)
		height = size * 1.55
	}
	if b.Kind == "title" {
		size = 26
		height = 37
	}
	if b.Kind == "code" {
		size = 11
		height = 17
	}
	p := w.layout.paragraph(b)
	if w.layout.formal {
		size, height = float64(p.size)/2, float64(p.line)/20
	}
	if b.Kind == "rule" {
		w.ensure(16)
		w.p.SetLineWidth(0.5)
		w.p.Line(w.left, w.y+7, w.left+w.width, w.y+7)
		w.y += 16
		return
	}
	indent := float64(b.Indent) * 16
	if b.Quote {
		indent += 16
	}
	for i := range b.Runs {
		if w.layout.formal {
			switch b.Kind {
			case "title":
				b.Runs[i].face, b.Runs[i].red = "title", p.red
			case "heading":
				b.Runs[i].face = "heading"
				if b.Level > 2 {
					b.Runs[i].face = "subheading"
				}
			}
		} else if b.Kind == "heading" || b.Kind == "title" {
			b.Runs[i].Bold = true
		}
	}
	firstLine := 0.0
	if w.layout.formal && b.Indent == 0 && !b.Quote {
		firstLine = float64(p.firstLine) / 20
	}
	lines := w.wrapWithIndent(b.Runs, size, math.Max(40, w.width-indent), firstLine)
	if b.Kind == "heading" {
		w.ensure(height * 2)
	}
	for i, line := range lines {
		w.ensure(height)
		x := w.left + indent
		if i == 0 {
			x += firstLine
		}
		if b.Kind == "title" {
			used := 0.0
			for _, r := range line {
				used += w.measure(r, size)
			}
			x = w.left + (w.width-used)/2
		}
		if b.Quote {
			w.p.SetLineWidth(2)
			w.p.SetStrokeColor(156, 163, 175)
			w.p.Line(w.left+8, w.y, w.left+8, w.y+height)
			w.p.SetStrokeColor(0, 0, 0)
		}
		if b.Kind == "code" {
			w.p.SetFillColor(243, 244, 246)
			w.p.RectFromUpperLeftWithStyle(x-3, w.y, w.width-indent+6, height, "F")
		}
		w.line(line, x, w.y, size, height)
		w.y += height
	}
	if w.layout.formal {
		w.y += float64(p.after) / 20
	} else {
		w.y += 8
	}
}

// table repeats headers and splits oversized rows between pages, avoiding the
// legacy renderer's single-line cells that clipped edited multiline content.
func (w *pdfWriter) table(b block) {
	if len(b.Rows) == 0 || len(b.Rows[0]) == 0 {
		return
	}
	cols := len(b.Rows[0])
	width := w.width / float64(cols)
	size := w.layout.TableSizePt()
	lineHeight := 16.0
	if width < 24 {
		w.err = fmt.Errorf("表格列过多，PDF 无法在页面内清晰展示，请拆分表格")
		return
	}
	wrapRow := func(row [][]run, bold bool) [][][]run {
		wrapped := make([][][]run, cols)
		for j := 0; j < cols; j++ {
			var runs []run
			if j < len(row) {
				runs = append(runs, row[j]...)
			}
			if bold {
				for k := range runs {
					runs[k].Bold = true
				}
			}
			wrapped[j] = w.wrap(runs, size, width-8)
		}
		return wrapped
	}
	header := wrapRow(b.Rows[0], true)
	rowsCount := func(row [][][]run) int {
		max := 1
		for _, cell := range row {
			if len(cell) > max {
				max = len(cell)
			}
		}
		return max
	}
	headerCount := rowsCount(header)
	if float64(headerCount+1)*lineHeight+12 > w.bottom-w.top {
		w.err = fmt.Errorf("表格表头过长，请精简表头后导出 PDF")
		return
	}
	drawPart := func(row [][][]run, source [][]run, start, count int, isHeader bool) {
		height := float64(count)*lineHeight + 6
		if isHeader {
			w.p.SetFillColor(243, 244, 246)
			w.p.RectFromUpperLeftWithStyle(w.left, w.y, w.width, height, "F")
		}
		w.p.SetStrokeColor(156, 163, 175)
		w.p.SetLineWidth(0.5)
		if !w.layout.formal || isHeader {
			if w.layout.formal {
				w.p.SetLineWidth(1.5)
			}
			w.p.Line(w.left, w.y, w.left+w.width, w.y)
		}
		for j := 0; j < cols; j++ {
			x := w.left + float64(j)*width
			if !w.layout.formal {
				w.p.Line(x, w.y, x, w.y+height)
			}
			for k := 0; k < count; k++ {
				if start+k < len(row[j]) {
					line := row[j][start+k]
					inset := 4.0
					if w.layout.formal && j < len(source) {
						alignment := cellAlignment(source[j], isHeader)
						if alignment != "left" {
							var textWidth float64
							for _, run := range line {
								textWidth += w.measure(run, size)
							}
							extra := math.Max(0, width-8-textWidth)
							if alignment == "center" {
								extra /= 2
							}
							inset += extra
						}
					}
					w.line(line, x+inset, w.y+3+float64(k)*lineHeight, size, lineHeight)
				}
			}
		}
		if !w.layout.formal {
			w.p.Line(w.left+w.width, w.y, w.left+w.width, w.y+height)
		}
		if !w.layout.formal || isHeader {
			w.p.SetLineWidth(0.75)
			w.p.Line(w.left, w.y+height, w.left+w.width, w.y+height)
		}
		w.p.SetStrokeColor(0, 0, 0)
		w.y += height
	}
	bottomRule := func() {
		if w.layout.formal {
			w.p.SetLineWidth(1.5)
			w.p.Line(w.left, w.y, w.left+w.width, w.y)
		}
	}
	w.ensure(float64(headerCount+1)*lineHeight + 12)
	drawPart(header, b.Rows[0], 0, headerCount, true)
	for _, row := range b.Rows[1:] {
		wrapped := wrapRow(row, false)
		remaining := rowsCount(wrapped)
		offset := 0
		for remaining > 0 {
			available := int((w.bottom - w.y - 6) / lineHeight)
			if available < 1 {
				bottomRule()
				w.footer()
				w.newPage()
				drawPart(header, b.Rows[0], 0, headerCount, true)
				available = int((w.bottom - w.y - 6) / lineHeight)
			}
			count := remaining
			if count > available {
				count = available
			}
			drawPart(wrapped, row, offset, count, false)
			offset += count
			remaining -= count
		}
	}
	bottomRule()
	w.y += 12
}
