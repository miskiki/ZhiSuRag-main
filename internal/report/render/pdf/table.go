package pdf

import (
	"fmt"
	"github.com/signintech/gopdf"
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/doc"
)

// 表格线条宽度（pt）。与 docx 渲染器的 twips 值对应：
// 12/8 twips 约等于 1.5/0.75 pt。
const (
	tableTopLine  = 1.5
	tableMidLine  = 0.75
	tableCellPadX = 3.0
)

// table 渲染三线表。跨页时在每页重复表头，并在每页片段上补齐顶线与底线，
// 使每页都是完整可读的三线表——公文里被切断的半张表是硬伤。
func (p *painter) table(blk doc.Block) error {
	if len(blk.Headers) == 0 {
		return nil
	}

	rowH := p.tablePt * 1.9
	cols := spreadWidths(p.columnWeights(blk), p.width)

	// 表头按列宽预分行
	p.setFont("head", p.tablePt)
	headerLines := make([][]string, len(blk.Headers))
	maxHeaderRows := 1
	for i, h := range blk.Headers {
		ls := wrap(p.measure, h, cols[i]-tableCellPadX*2)
		if len(ls) == 0 {
			ls = []string{""}
		}
		headerLines[i] = ls
		if len(ls) > maxHeaderRows {
			maxHeaderRows = len(ls)
		}
	}
	headerH := rowH*float64(maxHeaderRows) + 4
	if headerH+rowH > p.bottom-p.top {
		return fmt.Errorf("PDF 表头过高，无法与数据行放在同一页")
	}

	if blk.Caption != "" {
		p.setFont("body", p.tablePt)
		p.ensure(rowH + headerH + rowH)
		w := p.measure(blk.Caption)
		p.pdf.SetXY((p.pageW-w)/2, p.y)
		p.pdf.CellWithOption(&gopdf.Rect{W: w, H: rowH}, blk.Caption, gopdf.CellOption{})
		p.y += rowH
	}

	// 表头 + 至少一行要能同页，否则整表挪到下一页
	p.ensure(headerH + rowH)
	p.drawHeader(cols, headerLines, rowH)

	for _, row := range blk.Rows {
		p.setFont("body", p.tablePt)
		lines := make([][]string, len(cols))
		maxLines := 1
		for i, cell := range row {
			lines[i] = wrap(p.measure, cell, cols[i]-tableCellPadX*2)
			maxLines = max(maxLines, len(lines[i]))
		}
		for offset := 0; offset < maxLines; offset++ {
			if p.y+rowH > p.bottom {
				p.line(p.y, tableTopLine)
				p.pageFooter()
				p.pdf.AddPage()
				p.pageNo++
				p.y = p.top
				p.drawHeader(cols, headerLines, rowH)
			}
			p.drawRowLine(cols, row, lines, offset, rowH)
		}
	}

	p.line(p.y, tableTopLine)
	p.y += p.linePt * 0.5
	return nil
}

// columnWeights 按显示宽度给每列加权：汉字计 2，ASCII 计 1。
func (p *painter) columnWeights(blk doc.Block) []float64 {
	n := len(blk.Headers)
	w := make([]float64, n)
	for i, h := range blk.Headers {
		w[i] = textUnits(h)
	}
	for _, row := range blk.Rows {
		for i, c := range row {
			if i < n {
				if u := textUnits(c); u > w[i] {
					w[i] = u
				}
			}
		}
	}
	for i := range w {
		if w[i] <= 0 {
			w[i] = 1
		}
	}
	return w
}

// drawHeader 画表格顶线、表头与表头下线。
//
// 顶线下方与表头下线上方各留 2pt：Cell 的文本基线贴着 rect 底部，
// 不留内边距会让线和字粘在一起。
func (p *painter) drawHeader(cols []float64, headerLines [][]string, rowH float64) {
	p.line(p.y, tableTopLine)
	p.y += 2

	p.setFont("head", p.tablePt)
	maxRows := 1
	for _, ls := range headerLines {
		if len(ls) > maxRows {
			maxRows = len(ls)
		}
	}
	for r := 0; r < maxRows; r++ {
		x := p.left
		for i := range cols {
			txt := ""
			if r < len(headerLines[i]) {
				txt = headerLines[i][r]
			}
			p.pdf.SetXY(x+tableCellPadX, p.y)
			p.pdf.CellWithOption(&gopdf.Rect{W: cols[i] - tableCellPadX*2, H: rowH},
				txt, gopdf.CellOption{Align: gopdf.Center})
			x += cols[i]
		}
		p.y += rowH
	}
	p.y += 2
	p.line(p.y, tableMidLine)
}

func (p *painter) drawRowLine(cols []float64, row []string, lines [][]string, offset int, rowH float64) {
	const vPad = 2.0
	p.setFont("body", p.tablePt)
	x := p.left
	for i := range cols {
		txt := ""
		if offset < len(lines[i]) {
			txt = lines[i][offset]
		}
		align := gopdf.Left
		if i > 0 && i < len(row) {
			if _, err := strconv.ParseFloat(strings.TrimSuffix(row[i], "%"), 64); err == nil {
				align = gopdf.Right
			}
		}
		p.pdf.SetXY(x+tableCellPadX, p.y+vPad)
		p.pdf.CellWithOption(&gopdf.Rect{W: cols[i] - tableCellPadX*2, H: rowH - vPad},
			txt, gopdf.CellOption{Align: align})
		x += cols[i]
	}
	p.y += rowH
}

func (p *painter) line(y, width float64) {
	p.pdf.SetLineWidth(width)
	p.pdf.Line(p.left, y, p.left+p.width, y)
}

// textUnits 估算显示宽度：汉字等全角字符计 2，ASCII 计 1。
func textUnits(s string) float64 {
	var u float64
	for _, r := range s {
		if r < 128 {
			u++
		} else {
			u += 2
		}
	}
	if u <= 0 {
		return 1
	}
	return u
}

// spreadWidths 按权重把版心宽度分配给各列。
//
// 下限保护的目的是防止中文列被压成竖排：低于约 17pt（0.6cm）时
// 一个汉字都放不下。列数多时下限下调，否则下限之和会超过版心宽度。
func spreadWidths(weights []float64, total float64) []float64 {
	n := len(weights)
	if n == 0 {
		return nil
	}
	out := make([]float64, n)

	minW := 17.0
	if n > 6 {
		minW = 13.0
	}
	if minW*float64(n) >= total {
		for i := range out {
			out[i] = total / float64(n)
		}
		return out
	}

	fixed := make([]bool, n)
	remain := total

	for {
		var sum float64
		for i := 0; i < n; i++ {
			if !fixed[i] {
				sum += weights[i]
			}
		}
		if sum <= 0 {
			break
		}
		changed := false
		for i := 0; i < n; i++ {
			if fixed[i] {
				continue
			}
			if remain*weights[i]/sum < minW {
				out[i] = minW
				fixed[i] = true
				remain -= minW
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	var sum float64
	for i := 0; i < n; i++ {
		if !fixed[i] {
			sum += weights[i]
		}
	}
	if sum > 0 {
		for i := 0; i < n; i++ {
			if !fixed[i] {
				out[i] = remain * weights[i] / sum
			}
		}
	}

	// 消除浮点累计误差，保证合计严格等于版心宽度
	var got float64
	for _, w := range out {
		got += w
	}
	out[0] += total - got
	return out
}
