package docx

import (
	"regexp"
	"strings"
)

// minColumnWidth 是列宽下限。低于约 0.6 cm 时中文会挤成竖排，
// 这是实测的可读性临界值，不是随手取的数。
const minColumnWidth = 900

// maxColumnWidth 是列宽上限占版心的比例。避免某一列内容极长时
// 把其它列压到下限以下。
const maxColumnRatio = 0.45

var numericCellRe = regexp.MustCompile(`^-?\d+(\.\d+)?%?$`)

// columnWidths 按内容显示宽度加权分配列宽。
//
// 平均分配会让"市县"这种两字列和"防止返贫致贫对象累计识别户数"这种长列
// 一样宽，长列被迫折行、短列大量留白。按内容加权是唯一能让大多数表格
// 一屏可读的做法。
func columnWidths(headers []string, rows [][]string, usable int) []int {
	n := len(headers)
	if n == 0 {
		return nil
	}
	if usable <= 0 {
		usable = 8306
	}

	// 列数过多时下限降到 700，否则 下限之和 会超过版心，表格溢出页边距。
	minW := minColumnWidth
	if n > 8 {
		minW = 700
	}
	if n*minW > usable {
		return equalWidths(n, usable)
	}

	weights := make([]int, n)
	total := 0
	for i := range headers {
		w := displayWidth(headers[i])
		for _, row := range rows {
			if i < len(row) {
				if cw := displayWidth(row[i]); cw > w {
					w = cw
				}
			}
		}
		if w < 2 {
			w = 2 // 空列也留一点权重，避免宽度为 0
		}
		weights[i] = w
		total += w
	}

	// 单列内容极长时压一下权重，避免其它列被压到下限以下。
	capW := int(float64(usable) * maxColumnRatio)
	out := make([]int, n)
	fixed := make([]bool, n)
	remain := usable
	active := n

	for active > 0 {
		wsum := 0
		for i := 0; i < n; i++ {
			if !fixed[i] {
				wsum += weights[i]
			}
		}
		if wsum == 0 {
			break
		}
		clamped := false
		for i := 0; i < n; i++ {
			if fixed[i] {
				continue
			}
			w := remain * weights[i] / wsum
			if w > capW && capW >= minW {
				w = capW
			}
			if w < minW {
				out[i] = minW
				fixed[i] = true
				remain -= minW
				active--
				clamped = true
			}
		}
		if !clamped {
			used := 0
			for i := 0; i < n; i++ {
				if fixed[i] {
					continue
				}
				w := remain * weights[i] / wsum
				if w > capW && capW >= minW {
					w = capW
				}
				out[i] = w
				used += w
			}
			// 取整余数与封顶腾出的空间给内容最宽的一列，保证总宽严格等于版心。
			remainder := remain - used
			if remainder != 0 {
				widest := 0
				for i := 1; i < n; i++ {
					if weights[i] > weights[widest] {
						widest = i
					}
				}
				out[widest] += remainder
				if out[widest] < minW {
					out[widest] = minW
				}
			}
			break
		}
	}

	// 极端情况下（多次封顶）仍可能超出，兜底做一次等比压缩。
	sum := 0
	for _, w := range out {
		sum += w
	}
	if sum > usable {
		for i := range out {
			out[i] = out[i] * usable / sum
		}
	}
	return out
}

func equalWidths(n, usable int) []int {
	out := make([]int, n)
	base := usable / n
	for i := range out {
		out[i] = base
	}
	out[n-1] += usable - base*n
	return out
}

// displayWidth 估算字符串的显示宽度：汉字与全角符号计 2，ASCII 计 1。
func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		if r < 128 {
			w++
		} else {
			w += 2
		}
	}
	return w
}

// cellAlign 按参考模板的规则决定单元格对齐方式。
func cellAlign(text string, header bool) string {
	if header {
		return "center"
	}
	trimmed := strings.TrimSpace(text)
	if numericCellRe.MatchString(strings.ReplaceAll(trimmed, ",", "")) {
		return "right"
	}
	if displayWidth(trimmed) > 12 { // 约 6 个汉字
		return "left"
	}
	return "center"
}
