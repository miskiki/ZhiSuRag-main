// Package pdf 把报告文档直接渲染为 PDF。
//
// 不走「docx → 转换引擎」：报告服务运行在 debian-slim 容器里，既没有
// LibreOffice 也没有中文字体，任何依赖外部转换引擎的方案在部署形态下
// 都会失效。这里从 doc.Block 直接绘制，与 docx 渲染器共用同一份
// render.Style，保证两种格式版式一致。
package pdf

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/signintech/gopdf"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/render"
)

// 页码字号与页脚高度（pt）。
const (
	footerSize = 10.5
	footerBox  = 14.0
)

// Render 用指定版式把报告渲染为 PDF 字节。
func Render(d doc.ReportDocument, st render.Style, f Fonts) ([]byte, error) {
	p, err := newPainter(st, f)
	if err != nil {
		return nil, err
	}
	return p.draw(d)
}

type painter struct {
	pdf   *gopdf.GoPdf
	st    render.Style
	fonts Fonts

	// 页面几何（pt）
	pageW, pageH float64
	left, top    float64
	bottom       float64
	width        float64
	footerY      float64

	// 字号（pt）
	bodyPt, headPt, tablePt, linePt, titlePt float64

	y      float64
	pageNo int
}

func newPainter(st render.Style, f Fonts) (*painter, error) {
	fonts, err := ResolveFonts(f)
	if err != nil {
		return nil, err
	}

	p := &painter{
		pdf:     &gopdf.GoPdf{},
		st:      st,
		fonts:   fonts,
		pageW:   float64(st.PageWidth) / 20,
		pageH:   float64(st.PageHeight) / 20,
		left:    float64(st.MarginLeft) / 20,
		top:     float64(st.MarginTop) / 20,
		bodyPt:  st.BodySizePt(),
		headPt:  st.BodySizePt(),
		tablePt: st.TableSizePt(),
		linePt:  st.LineHeightPt(),
		titlePt: st.TitleSizePt(),
	}
	p.bottom = p.pageH - float64(st.MarginBot)/20
	p.width = float64(st.UsableWidth()) / 20
	p.footerY = p.pageH - float64(st.FooterDist)/20

	p.pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: p.pageW, H: p.pageH}})
	p.pdf.AddPage()
	p.pageNo = 1
	p.y = p.top

	if err := p.pdf.AddTTFFont("body", fonts.Body); err != nil {
		return nil, fmt.Errorf("pdf: 加载正文字体失败: %w", err)
	}
	if err := p.pdf.AddTTFFont("head", fonts.Head); err != nil {
		return nil, fmt.Errorf("pdf: 加载标题字体失败: %w", err)
	}
	return p, nil
}

func (p *painter) draw(d doc.ReportDocument) ([]byte, error) {
	p.pdf.SetInfo(gopdf.PdfInfo{
		Title:  d.Title,
		Author: d.Metadata.Publisher,
		Subject: func() string {
			if d.Metadata.Period != "" {
				return d.Metadata.Period
			}
			return d.Metadata.Region
		}(),
	})

	p.masthead(d)

	var c1, c2, c3 int
	for _, blk := range d.Blocks {
		switch blk.Type {
		case doc.BlockHeading:
			switch blk.Level {
			case 1:
				c1++
				c2, c3 = 0, 0
				p.heading(1, c1, blk.Text)
			case 2:
				c2++
				c3 = 0
				p.heading(2, c2, blk.Text)
			default:
				c3++
				p.heading(3, c3, blk.Text)
			}
		case doc.BlockParagraph:
			p.paragraph(blk)
		case doc.BlockTable:
			if err := p.table(blk); err != nil {
				return nil, err
			}
		case doc.BlockCallout:
			p.callout(blk)
		}
	}

	p.pageFooter()

	var buf bytes.Buffer
	if err := p.pdf.Write(&buf); err != nil {
		return nil, fmt.Errorf("pdf: 输出失败: %w", err)
	}
	return buf.Bytes(), nil
}

// masthead 渲染报头：标题 + 期号/地区。
func (p *painter) masthead(d doc.ReportDocument) {
	p.setFont("head", p.titlePt)
	for _, ln := range p.wrapTitle(d.Title) {
		p.ensure(p.titlePt * 1.4)
		w := p.measure(ln)
		p.pdf.SetXY((p.pageW-w)/2, p.y)
		p.pdf.CellWithOption(&gopdf.Rect{W: w, H: p.titlePt * 1.4}, ln, gopdf.CellOption{})
		p.y += p.titlePt * 1.4
	}

	sub := d.Metadata.Period
	if sub == "" {
		sub = d.Metadata.Region
	}
	if sub != "" {
		p.setFont("body", 12)
		w := p.measure(sub)
		p.pdf.SetXY((p.pageW-w)/2, p.y)
		p.pdf.CellWithOption(&gopdf.Rect{W: w, H: 18}, sub, gopdf.CellOption{})
		p.y += 18
	}
	p.y += p.linePt
}

// wrapTitle 对标题做平衡断行。
//
// 贪心断行会让 30pt 长标题变成「首行塞满、末行只剩两三个字」。
// 这里先按版心算出需要几行，再按总宽度均分，使各行长度接近。
func (p *painter) wrapTitle(text string) []string {
	if text == "" {
		return nil
	}
	lines := wrap(p.measure, text, p.width)
	if len(lines) <= 1 {
		return lines
	}

	total := p.measure(text)
	target := total/float64(len(lines)) + p.titlePt*0.5
	if target > p.width {
		target = p.width
	}
	balanced := wrap(p.measure, text, target)
	// 均分后行数反而变多，说明宽度收得过紧，退回原结果
	if len(balanced) > len(lines) {
		return lines
	}
	return balanced
}

func (p *painter) heading(level, n int, text string) {
	prefix := render.HeadingOrdinal(level, n)
	p.ensure(p.linePt * 2)
	p.setFont("head", p.bodyPt)

	indent := p.bodyPt * 2
	lines := wrap(p.measure, prefix+text, p.width-indent)
	for i, ln := range lines {
		p.ensure(p.linePt)
		x := p.left + indent
		if i > 0 {
			// 续行与首行正文对齐，序号不重复
			x = p.left + indent*2
		}
		p.pdf.SetXY(x, p.y)
		p.pdf.CellWithOption(&gopdf.Rect{W: p.width - (x - p.left), H: p.linePt}, ln, gopdf.CellOption{})
		p.y += p.linePt
	}
	if level == 1 {
		p.y += p.linePt * 0.2
	}
}

// paragraph 渲染正文段落：首行缩进两字符，固定行距。
//
// 段落内 Span 的 Bold 在 PDF 中不生效：仿宋无 Bold 字重，gopdf 也不提供
// 伪粗体渲染模式，混排还会使断行宽度失真。加粗强调目前只在 docx 中保留，
// 差异已记入 docs/superpowers/specs/2026-11-03-pdf-render-spike.md。
func (p *painter) paragraph(blk doc.Block) {
	var b strings.Builder
	b.WriteString(blk.Lead)
	for _, sp := range blk.Spans {
		b.WriteString(sp.Text)
	}
	text := strings.TrimSpace(b.String())
	if text == "" {
		return
	}

	p.setFont("body", p.bodyPt)
	indent := p.bodyPt * 2
	for i, ln := range wrap(p.measure, text, p.width-indent) {
		p.ensure(p.linePt)
		x, w := p.left, p.width
		if i == 0 {
			x += indent
			w -= indent
		}
		p.pdf.SetXY(x, p.y)
		p.pdf.CellWithOption(&gopdf.Rect{W: w, H: p.linePt}, ln, gopdf.CellOption{})
		p.y += p.linePt
	}
}

// callout 渲染说明块。missing 语气必须有明显视觉区分——它表达的是
// 「这部分因为材料未提供而没写」，与正文同等样式会让读者误以为是结论。
func (p *painter) callout(blk doc.Block) {
	// callout 的文本在 Text 字段（与 doc.Validate、docx 渲染器一致）。
	// 曾误按 paragraph 的 Lead+Spans 读取，导致同一文档 docx 有内容、
	// PDF 空白。
	text := strings.TrimSpace(blk.Text)
	if text == "" {
		return
	}

	const (
		padX = 8.0
		padY = 4.0
	)
	barW := 2.5
	// 说明块字号略小于正文，行距按自身字号计算——
	// 直接套用正文 30pt 固定行距会让两行之间出现明显空隙。
	size := p.bodyPt * 0.9
	lineH := size * 1.7

	p.setFont("body", size)
	inner := p.width - barW - padX*2
	lines := wrap(p.measure, text, inner)
	blockH := lineH*float64(len(lines)) + padY*2

	p.ensure(blockH + 6)
	startY := p.y

	// 左侧竖线：warn/missing 用深灰，info 用中灰。
	gray := uint8(120)
	if blk.Tone == doc.ToneWarning || blk.Tone == doc.ToneMissing {
		gray = 70
	}
	p.pdf.SetLineWidth(barW)
	p.pdf.SetStrokeColor(gray, gray, gray)
	p.pdf.Line(p.left, startY, p.left, startY+blockH)
	p.pdf.SetStrokeColor(0, 0, 0)

	p.pdf.SetTextColor(gray, gray, gray)
	for _, ln := range lines {
		p.pdf.SetXY(p.left+barW+padX, p.y+padY)
		p.pdf.CellWithOption(&gopdf.Rect{W: inner, H: lineH}, ln, gopdf.CellOption{})
		p.y += lineH
	}
	p.pdf.SetTextColor(0, 0, 0)

	p.y = startY + blockH + 6
}

func (p *painter) setFont(family string, size float64) {
	if err := p.pdf.SetFont(family, "", size); err != nil {
		// 字体在 newPainter 已加载，此处失败说明参数非法，按正文兜底
		_ = p.pdf.SetFont("body", "", p.bodyPt)
	}
}

func (p *painter) measure(s string) float64 {
	w, err := p.pdf.MeasureTextWidth(s)
	if err != nil {
		return 0
	}
	return w
}

// ensure 检查剩余高度，不足则补页码并换页。
func (p *painter) ensure(need float64) {
	if p.y+need > p.bottom {
		p.pageFooter()
		p.pdf.AddPage()
		p.pageNo++
		p.y = p.top
	}
}

func (p *painter) pageFooter() {
	p.setFont("body", footerSize)
	p.pdf.SetXY(p.left, p.footerY)
	p.pdf.CellWithOption(&gopdf.Rect{W: p.width, H: footerBox},
		fmt.Sprintf("— %d —", p.pageNo), gopdf.CellOption{Align: gopdf.Center})
}
