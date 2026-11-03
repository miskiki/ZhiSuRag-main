package verify

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"unicode/utf8"
)

// Number 是从正文里抽出的一个数字。
type Number struct {
	// Raw 是归一化后的数字文本（半角、无千分位、无括号）。
	Raw string
	// Value 是不带单位换算的数值。括号负数与前置负号已计入。
	Value float64
	// Unit 是单位后缀：% / 万元 / 亿元 / 万户 / 万人 / 万 / 人 / 户 / 元 / ""
	Unit string
	// Exempt 为 true 表示这是口径描述（年份、序数、区间、分档边界），
	// 不参与"数字必须有出处"的核验。
	Exempt bool
}

// numberTokenRe 匹配"数字 + 可选单位"。已先做全角归一化，所以这里只有半角。
var numberTokenRe = regexp.MustCompile(
	`[（(]?-?[0-9][0-9,]*(?:\.[0-9]+)?[)）]?\s*(?:%|％|万元|亿元|万户|万人|亿|万|人|户|元)?`)

// rangeTokenRe 匹配 "6000-8900" 这类区间描述。分档区间是政策口径，
// 不是本次数据算出来的值，不应要求它在证据里。必须先于普通数字匹配，
// 否则会被拆成 "6000" 和 "-8900" 两个独立 token。
var rangeTokenRe = regexp.MustCompile(
	`[（(]?[0-9][0-9,]*(?:\.[0-9]+)?[-—~][0-9][0-9,]*(?:\.[0-9]+)?[）)]?\s*(?:元|%)?`)

// bracketBoundRe 匹配 "6000 元以下" "8900 元（含）" 这类分档边界。
var bracketBoundRe = regexp.MustCompile(`^元?(以下|以上|以内|（含）|\(含\))`)

// ExtractNumbers 抽出文本中的数字及其单位。
//
// 抽取之前先做全角归一化：全角数字、全角逗号、全角括号、全角百分号在
// 业务报表里与半角混用，不归一化就会漏抽。
//
// 注意正则给出的是字节偏移，而前后字符的判断必须按 rune 取——
// 含中文时两者不一致，直接用字节下标会把"第3"的"第"读成别的字。
func ExtractNumbers(text string) []Number {
	normalized := normalizeWidth(text)

	var out []Number
	ranges := rangeTokenRe.FindAllStringSubmatchIndex(normalized, -1)

	// 先登记区间 token。
	for _, loc := range ranges {
		tok := normalized[loc[0]:loc[1]]
		m := regexp.MustCompile(`^([0-9][0-9,]*(?:\.[0-9]+)?)[-—~]([0-9][0-9,]*(?:\.[0-9]+)?)\s*(.*)$`).
			FindStringSubmatch(strings.TrimSpace(tok))
		if m == nil {
			continue
		}
		out = append(out, Number{
			Raw:    m[1] + "-" + m[2],
			Unit:   longestUnit(strings.TrimSpace(m[3])),
			Exempt: true,
		})
	}

	overlapsRange := func(start, end int) bool {
		for _, loc := range ranges {
			if start < loc[1] && end > loc[0] {
				return true
			}
		}
		return false
	}

	for _, loc := range numberTokenRe.FindAllStringIndex(normalized, -1) {
		start, end := loc[0], loc[1]
		if overlapsRange(start, end) {
			continue
		}
		tok := normalized[start:end]

		m := regexp.MustCompile(`^([（(]?)(-?[0-9][0-9,]*(?:\.[0-9]+)?)([)）]?)\s*(.*)$`).FindStringSubmatch(tok)
		if m == nil {
			continue
		}
		open, digits, close_, unit := m[1], m[2], m[3], strings.TrimSpace(m[4])

		num, err := strconv.ParseFloat(strings.ReplaceAll(digits, ",", ""), 64)
		if err != nil {
			continue
		}

		// 单位取最长匹配，避免 "12万元" 被切成 "12万" + "元"。
		if unit != "" {
			unit = longestUnit(unit)
		}

		// 括号负数是财务惯用负值写法：(123) 表示 -123，Raw 不带符号。
		if open != "" && close_ != "" {
			num = -math.Abs(num)
			digits = strings.TrimPrefix(digits, "-")
		}

		n := Number{Raw: digits, Value: num, Unit: unit}
		n.Exempt = isExempt(normalized, start, end, n)
		out = append(out, n)
	}
	return out
}

// isExempt 判定该数字是否属于口径描述。
//
// 逐条说明为什么豁免——这些不是放水，是"它们本来就不是本次数据算出来的值"：
//   - 年份：2026 年、2026年第31期
//   - 序数：第3位、前第2名
//   - 月份：1 月、3 月（时间标记，不是数值）
//   - 分档边界：6000 元以下、13770 元（含）
func isExempt(s string, start, end int, n Number) bool {
	before := prevRune(s, start)
	after := nextRune(s, end)

	// 月份标记："1 月""3月"。月份数字来自报告周期，不在任何结果集里。
	if n.Unit == "" && after == '月' {
		return true
	}

	// 年份：无单位的 1900-2100 四位数
	if n.Unit == "" && len(n.Raw) == 4 {
		if v, err := strconv.Atoi(n.Raw); err == nil && v >= 1900 && v <= 2100 {
			return true
		}
	}

	// 序数：前一个字符是「第」
	if before == '第' {
		return true
	}

	// 分档边界：后面紧跟「元以下 / 元（含）」等
	if n.Unit == "元" || n.Unit == "" {
		tail := s[end:]
		if idx := strings.Index(tail, "\n"); idx >= 0 {
			tail = tail[:idx]
		}
		if bracketBoundRe.MatchString(tail) {
			return true
		}
	}
	return false
}

// prevRune 取字节位置前一个字符。位置越界返回 0。
func prevRune(s string, byteIdx int) rune {
	if byteIdx <= 0 {
		return 0
	}
	r, _ := utf8.DecodeLastRuneInString(s[:byteIdx])
	return r
}

// nextRune 取字节位置处的字符。位置越界返回 0。
func nextRune(s string, byteIdx int) rune {
	if byteIdx < 0 || byteIdx >= len(s) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(s[byteIdx:])
	return r
}

// longestUnit 从尾巴里取最长的单位后缀。
func longestUnit(tail string) string {
	for _, u := range []string{"万元", "亿元", "万户", "万人", "％", "%", "亿", "万", "人", "户", "元"} {
		if strings.HasSuffix(tail, u) {
			if u == "％" {
				return "%"
			}
			return u
		}
	}
	return ""
}

// normalizeWidth 把全角数字、逗号、括号、百分号转成半角。
func normalizeWidth(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '０' && r <= '９':
			return r - '０' + '0'
		case r == '，':
			return ','
		case r == '（':
			return '('
		case r == '）':
			return ')'
		case r == '％':
			return '%'
		default:
			return r
		}
	}, s)
}

// tolerance 是数字对账的相对误差上限（契约 3.5：0.5%）。
// 正文常对数值做四舍五入显示，0.5% 足以覆盖正常舍入，
// 又不足以放过真正的错误。
const tolerance = 0.005

// MatchesAny 判断一个数字能否在证据值池里找到出处。
//
// 匹配时同时尝试原始值与单位换算值：同一个指标在列里可能以"万元"为单位
// 存 1250.5，正文写"1,250.5 万元"；也可能库里就是元。只按一种口径比对
// 会把正确的数字误删。
func MatchesAny(n Number, pool []float64) bool {
	if n.Exempt {
		return true
	}
	for _, cand := range candidates(n) {
		for _, p := range pool {
			if math.Abs(cand-p) <= tolerance*max64(math.Abs(p), 1) {
				return true
			}
		}
	}
	return false
}

// candidates 返回该数字所有可接受的数值口径。
func candidates(n Number) []float64 {
	switch n.Unit {
	case "%":
		return []float64{n.Value / 100, n.Value}
	case "万元", "万户", "万人", "万":
		return []float64{n.Value * 10000, n.Value}
	case "亿元", "亿":
		return []float64{n.Value * 100000000, n.Value}
	default:
		return []float64{n.Value}
	}
}

func max64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
