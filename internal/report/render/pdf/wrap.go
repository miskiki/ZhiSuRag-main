package pdf

import "strings"

// noLineStart 行首禁则：这些字符不得出现在行首。
const noLineStart = "，。、；：？！）】」』》”’%‰℃·"

// noLineEnd 行尾禁则：开括号与开引号不得留在行末。
const noLineEnd = "（【「『《“‘"

// unitRunes 是紧跟数字的量词。与数字合并为一个 token，
// 避免「103226」在行尾、「户」被挤到下一行——真实材料里的六位数
// 指标名很容易触发这种断裂。
const unitRunes = "户人个元万亿%家所条项亩吨年月日期天"

func isUnitRune(r rune) bool {
	return strings.ContainsRune(unitRunes, r)
}

// tokenize 把文本切成断行的最小单位。
//
// 连续的数字（含小数点、千分位、百分号）连同其后的量词合成一个 token，
// 保证 "12.35" 不会被腰斩成 "12." 与 "35"，"103226户" 也不会分居两行。
func tokenize(text string) []string {
	var toks []string
	var num []rune
	inNum := false
	flush := func() {
		if len(num) > 0 {
			toks = append(toks, string(num))
			num = num[:0]
		}
		inNum = false
	}
	for _, r := range text {
		if isDigitish(r) || (inNum && isUnitRune(r)) {
			num = append(num, r)
			inNum = true
			continue
		}
		flush()
		toks = append(toks, string(r))
	}
	flush()
	return toks
}

func isDigitish(r rune) bool {
	return (r >= '0' && r <= '9') || r == '.' || r == ',' || r == '%'
}

func isSpaceToken(s string) bool {
	return s == " " || s == "\u3000"
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

func lastRune(s string) rune {
	var last rune
	for _, r := range s {
		last = r
	}
	return last
}

// wrap 按最大宽度断行，遵守中文避头尾与数字不拆分。
//
// 不用 gopdf.SplitText：它按空格切 token，中文正文无空格会被当作超长
// token，断点完全失控。这里的切分单位是「数字串 / 单个字符」。
func wrap(measure func(string) float64, text string, maxW float64) []string {
	if text == "" || maxW <= 0 {
		return nil
	}

	var lines []string
	var cur []string
	curW := 0.0

	flush := func() {
		if len(cur) == 0 {
			return
		}
		lines = append(lines, strings.Join(cur, ""))
		cur = nil
		curW = 0
	}

	for _, tok := range tokenize(text) {
		// 行首不留空格
		if len(cur) == 0 && isSpaceToken(tok) {
			continue
		}

		tw := measure(tok)

		if curW+tw <= maxW {
			cur = append(cur, tok)
			curW += tw
			continue
		}

		// 单个 token 超过整行宽度（超长数字串、URL）：按字符强拆，
		// 此时不做禁则判断，否则可能永远断不开而死循环。
		if tw > maxW {
			for _, r := range tok {
				rw := measure(string(r))
				if curW+rw > maxW && len(cur) > 0 {
					flush()
				}
				cur = append(cur, string(r))
				curW += rw
			}
			continue
		}

		if len(cur) > 0 {
			cut := len(cur)

			// 行首禁则：断点后的第一个字符若是禁则，把前一个 token 一并带下去。
			for cut > 1 {
				next := tok
				if cut < len(cur) {
					next = cur[cut]
				}
				if !strings.ContainsRune(noLineStart, firstRune(next)) {
					break
				}
				cut--
			}

			// 行尾禁则：开括号不能留在行末。
			for cut > 1 && strings.ContainsRune(noLineEnd, lastRune(cur[cut-1])) {
				cut--
			}

			if cut < 1 {
				cut = 1
			}

			lines = append(lines, strings.Join(cur[:cut], ""))
			cur = append([]string{}, cur[cut:]...)
			curW = measure(strings.Join(cur, ""))
		}

		// 断行后新一轮仍可能是空格开头
		if len(cur) == 0 && isSpaceToken(tok) {
			continue
		}

		cur = append(cur, tok)
		curW += tw
	}

	flush()
	return lines
}
